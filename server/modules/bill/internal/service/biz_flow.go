package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"base-admin/modules/bill/api"
	"base-admin/modules/bill/model"
	msgapi "base-admin/modules/message/api"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const topicBizFlowAction = "bill.biz_flow.action"

// RegisterActionExecutor 注册业务流程动作执行器（如 auto_push / auto_reserve / auto_draft_pr / emit_fin）。
func (s *Service) RegisterActionExecutor(actionType string, fn api.BizActionExecutor) {
	if strings.TrimSpace(actionType) == "" || fn == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.executors[actionType] = fn
}

func (s *Service) getActionExecutor(actionType string) (api.BizActionExecutor, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn, ok := s.executors[actionType]
	return fn, ok
}

func (s *Service) registerBuiltinExecutors() {
	// 内置 notify 动作：对接 message 模块发送站内信
	s.RegisterActionExecutor("notify", func(ctx context.Context, bt string, billID uuid.UUID, action api.BizAction, vars map[string]any) error {
		if s.msgSender == nil {
			return nil
		}
		title, _ := action.Params["title"].(string)
		if title == "" {
			title = fmt.Sprintf("单据状态通知 (%s)", bt)
		}
		content, _ := action.Params["content"].(string)
		if content == "" {
			if no, ok := vars["billNo"].(string); ok && no != "" {
				content = fmt.Sprintf("单据 %s 已触发流程事件", no)
			} else {
				content = fmt.Sprintf("单据 %s (%s) 已触发流程事件", bt, billID.String())
			}
		}
		var roleCodes []string
		if rawRoles, ok := action.Params["roleCodes"].([]any); ok {
			for _, r := range rawRoles {
				if rs, ok := r.(string); ok && rs != "" {
					roleCodes = append(roleCodes, rs)
				}
			}
		}
		var userIDs []uuid.UUID
		if ownerStr, ok := vars["ownerId"].(string); ok && ownerStr != "" {
			if uid, err := uuid.Parse(ownerStr); err == nil {
				userIDs = append(userIDs, uid)
			}
		}
		if len(roleCodes) == 0 && len(userIDs) == 0 {
			return nil
		}
		idCopy := billID
		return s.msgSender.Send(ctx, msgapi.SendReq{
			UserIDs:   userIDs,
			RoleCodes: roleCodes,
			Category:  msgapi.CategoryApproval,
			Level:     msgapi.LevelInfo,
			Title:     title,
			Content:   content,
			BizType:   bt,
			BizID:     &idCopy,
		})
	})

	// 订阅异步业务流程动作 Outbox 主题
	s.Subscribe(topicBizFlowAction, "bill.biz_flow.runner", func(ctx context.Context, _ uuid.UUID, _ string, payload []byte) error {
		var msg struct {
			BillType string         `json:"billType"`
			BillID   uuid.UUID      `json:"billId"`
			Action   api.BizAction  `json:"action"`
			Vars     map[string]any `json:"vars"`
		}
		if err := json.Unmarshal(payload, &msg); err != nil {
			return err
		}
		execFn, ok := s.getActionExecutor(msg.Action.Type)
		if !ok {
			return nil
		}
		return execFn(ctx, msg.BillType, msg.BillID, msg.Action, msg.Vars)
	})
}

// EvalBizCondition 轻量条件表达式求值器：支持空表达式（恒为 true）、AND（&&）、以及 `field op value`（==, !=, >=, <=, >, <）。
func EvalBizCondition(expr string, vars map[string]any) bool {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return true
	}
	parts := strings.Split(expr, "&&")
	for _, p := range parts {
		if !evalSingleCondition(strings.TrimSpace(p), vars) {
			return false
		}
	}
	return true
}

func evalSingleCondition(cond string, vars map[string]any) bool {
	if cond == "" {
		return true
	}
	ops := []string{">=", "<=", "!=", "==", ">", "<"}
	for _, op := range ops {
		idx := strings.Index(cond, op)
		if idx <= 0 {
			continue
		}
		field := strings.TrimSpace(cond[:idx])
		wantRaw := strings.Trim(strings.TrimSpace(cond[idx+len(op):]), `"'`)
		actual, ok := vars[field]
		if !ok || actual == nil {
			return op == "!=" && wantRaw != ""
		}
		actualStr := fmt.Sprintf("%v", actual)
		// 优先尝试数值比较
		af, aErr := strconv.ParseFloat(actualStr, 64)
		wf, wErr := strconv.ParseFloat(wantRaw, 64)
		if aErr == nil && wErr == nil {
			switch op {
			case "==":
				return af == wf
			case "!=":
				return af != wf
			case ">=":
				return af >= wf
			case "<=":
				return af <= wf
			case ">":
				return af > wf
			case "<":
				return af < wf
			}
		}
		switch op {
		case "==":
			return actualStr == wantRaw
		case "!=":
			return actualStr != wantRaw
		case ">=":
			return actualStr >= wantRaw
		case "<=":
			return actualStr <= wantRaw
		case ">":
			return actualStr > wantRaw
		case "<":
			return actualStr < wantRaw
		}
	}
	return false
}

// isAsyncAction 判断某业务动作是否默认通过 Outbox 异步执行。
func isAsyncAction(a api.BizAction) bool {
	if a.BestEffort {
		return true
	}
	switch a.Type {
	case "notify", "emit_fin", "auto_draft_pr":
		return true
	default:
		return false
	}
}

// RunPostActions 执行指定单据与触发事件配置的业务流程动作（同事务动作立即执行，异步/best_effort 动作写入 Outbox）。
func (s *Service) RunPostActions(txCtx context.Context, bt string, billID uuid.UUID, triggerEvent string, vars map[string]any) error {
	var flow model.BillBizFlow
	err := pgdb.DB(txCtx).
		Where("bill_type = ? AND trigger_event = ? AND enabled = ?", bt, triggerEvent, true).
		First(&flow).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	for _, action := range flow.Actions {
		if !EvalBizCondition(action.Condition, vars) {
			continue
		}
		if isAsyncAction(action) {
			_, err := s.Emit(txCtx, topicBizFlowAction, map[string]any{
				"billType": bt,
				"billId":   billID,
				"action":   action,
				"vars":     vars,
			})
			if err != nil {
				return err
			}
			continue
		}
		execFn, ok := s.getActionExecutor(action.Type)
		if !ok {
			continue
		}
		if err := execFn(txCtx, bt, billID, action, vars); err != nil {
			return err
		}
	}
	return nil
}

// --- 业务流程编排 CRUD 与预置模板 ---

type UpsertBizFlowReq struct {
	BillType     string              `json:"billType"`
	TriggerEvent string              `json:"triggerEvent"`
	Name         string              `json:"name"`
	Actions      model.BizActionList `json:"actions"`
	Enabled      bool                `json:"enabled"`
	Remark       string              `json:"remark"`
	Version      int                 `json:"version"`
}

func (s *Service) ListBizFlows(ctx context.Context, bt string) ([]model.BillBizFlow, error) {
	q := pgdb.DB(ctx).Model(&model.BillBizFlow{}).Order("bill_type ASC, trigger_event ASC")
	if v := strings.TrimSpace(bt); v != "" {
		q = q.Where("bill_type = ?", v)
	}
	var rows []model.BillBizFlow
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Service) UpsertBizFlow(ctx context.Context, req UpsertBizFlowReq) (*model.BillBizFlow, error) {
	bt := strings.TrimSpace(req.BillType)
	ev := strings.TrimSpace(req.TriggerEvent)
	if !billtype.IsValid(bt) {
		return nil, httpx.BadRequest("未知单据类型: " + bt)
	}
	switch ev {
	case api.TriggerOnApprove, api.TriggerOnUnaudit, api.TriggerOnClose, api.TriggerOnShortage:
	default:
		return nil, httpx.BadRequest("triggerEvent 仅支持 on_approve/on_unaudit/on_close/on_shortage")
	}
	if req.Actions == nil {
		req.Actions = model.BizActionList{}
	}

	db := pgdb.DB(ctx)
	var existing model.BillBizFlow
	err := db.Where("bill_type = ? AND trigger_event = ?", bt, ev).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		item := model.BillBizFlow{
			BillType:     bt,
			TriggerEvent: ev,
			Name:         strings.TrimSpace(req.Name),
			Actions:      req.Actions,
			Enabled:      req.Enabled,
			Remark:       strings.TrimSpace(req.Remark),
			Version:      1,
		}
		if err := db.Create(&item).Error; err != nil {
			return nil, err
		}
		return &item, nil
	}
	if err != nil {
		return nil, err
	}
	if req.Version > 0 && req.Version != existing.Version {
		return nil, httpx.Conflict("业务流程配置版本冲突，请刷新后重试")
	}

	res := db.Model(&model.BillBizFlow{}).
		Where("id = ? AND version = ?", existing.ID, existing.Version).
		Updates(map[string]any{
			"name":    strings.TrimSpace(req.Name),
			"actions": req.Actions,
			"enabled": req.Enabled,
			"remark":  strings.TrimSpace(req.Remark),
			"version": existing.Version + 1,
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, httpx.Conflict("业务流程配置版本冲突，请刷新后重试")
	}
	if err := db.Where("id = ?", existing.ID).First(&existing).Error; err != nil {
		return nil, err
	}
	return &existing, nil
}

// ApplyBizFlowTemplate 一键应用预置流程模板（trade 标准贸易版 / lean_mfg 精益制造版，对齐 docs/12 §4.2）。
func (s *Service) ApplyBizFlowTemplate(ctx context.Context, tplCode string) ([]model.BillBizFlow, error) {
	var preset []UpsertBizFlowReq
	switch strings.TrimSpace(tplCode) {
	case "trade":
		preset = []UpsertBizFlowReq{
			{
				BillType: billtype.SalOrder, TriggerEvent: api.TriggerOnApprove,
				Name: "销售订单审核自动锁库与通知", Enabled: true,
				Actions: model.BizActionList{
					{Type: "auto_reserve"},
					{Type: "notify", Params: map[string]any{"title": "销售订单已审核，可安排出库"}},
				},
			},
			{
				BillType: billtype.SalOutbound, TriggerEvent: api.TriggerOnApprove,
				Name: "销售出库审核生成应收", Enabled: true,
				Actions: model.BizActionList{
					{Type: "emit_fin", Params: map[string]any{"target": billtype.FinAR}},
				},
			},
			{
				BillType: billtype.PurReceipt, TriggerEvent: api.TriggerOnApprove,
				Name: "采购入库审核生成应付", Enabled: true,
				Actions: model.BizActionList{
					{Type: "emit_fin", Params: map[string]any{"target": billtype.FinAP}},
					{Type: "notify", Params: map[string]any{"title": "采购入库已完成过账"}},
				},
			},
		}
	case "lean_mfg":
		preset = []UpsertBizFlowReq{
			{
				BillType: billtype.SalOrder, TriggerEvent: api.TriggerOnApprove,
				Name: "销售订单审核自动入需求池与锁库", Enabled: true,
				Actions: model.BizActionList{
					{Type: "auto_reserve"},
					{Type: "auto_push", RuleCode: "sal_order_to_demand", BestEffort: true},
				},
			},
			{
				BillType: billtype.PurCompare, TriggerEvent: api.TriggerOnApprove,
				Name: "比价定标审核自动生成采购订单草稿", Enabled: true,
				Actions: model.BizActionList{
					{Type: "auto_push", RuleCode: "pur_compare_to_po"},
				},
			},
			{
				BillType: billtype.MfgOrder, TriggerEvent: api.TriggerOnShortage,
				Name: "生产订单缺料自动建采购申请草稿", Enabled: true,
				Actions: model.BizActionList{
					{Type: "auto_draft_pr"},
					{Type: "notify", Params: map[string]any{"title": "生产订单发生缺料，已生成采购申请草稿"}},
				},
			},
			{
				BillType: billtype.PurReceipt, TriggerEvent: api.TriggerOnApprove,
				Name: "采购入库审核生成应付", Enabled: true,
				Actions: model.BizActionList{
					{Type: "emit_fin", Params: map[string]any{"target": billtype.FinAP}},
				},
			},
		}
	default:
		return nil, httpx.BadRequest("未知模板编码，仅支持 trade 或 lean_mfg")
	}

	out := make([]model.BillBizFlow, 0, len(preset))
	for _, req := range preset {
		item, err := s.UpsertBizFlow(ctx, req)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, nil
}
