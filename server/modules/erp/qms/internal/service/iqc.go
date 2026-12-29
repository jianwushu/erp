package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/qms/internal/types"
	"base-admin/modules/erp/qms/model"
	purapi "base-admin/modules/erp/pur/api"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// Service QMS IQC 质量管理核心服务。
type Service struct {
	mdm mdmapi.Service
	pur purapi.Service
	tx  *pgdb.TxManager
}

func New(mdmSvc mdmapi.Service, purSvc purapi.Service) *Service {
	return &Service{
		mdm: mdmSvc,
		pur: purSvc,
	}
}

func (s *Service) BindKernel(k *boot.Kernel) {
	s.tx = k.Tx
	if s.pur != nil {
		s.pur.RegisterReceiptInspectGuard(s.ValidateReceiptInspection)
	}
}

func currentOper(ctx context.Context) string {
	if id, ok := auth.FromCtx(ctx); ok {
		if strings.TrimSpace(id.Nickname) != "" {
			return id.Nickname
		}
		return id.Username
	}
	return ""
}

// GetOptions 返回 QMS IQC 页面聚合精简只读下拉选项。
// 支持通过 includes 按需裁剪（可选值：suppliers,items,receipts），并使用并发查询降低延迟；
// 未传入 includes 时默认返回全量以保持向后兼容。
func (s *Service) GetOptions(ctx context.Context, includes ...string) (*types.IQCOptionsResp, error) {
	want := make(map[string]bool)
	for _, raw := range includes {
		for _, part := range strings.Split(raw, ",") {
			if k := strings.TrimSpace(part); k != "" {
				want[k] = true
			}
		}
	}
	all := len(want) == 0
	need := func(key string) bool { return all || want[key] }

	res := &types.IQCOptionsResp{
		Suppliers: make([]mdmapi.SupplierOption, 0),
		Items:     make([]mdmapi.ItemOption, 0),
		Receipts:  make([]purapi.ReceiptOption, 0),
	}

	var (
		wg       sync.WaitGroup
		errMu    sync.Mutex
		firstErr error
	)
	recordErr := func(err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		errMu.Unlock()
	}

	if s.mdm != nil {
		if need("suppliers") {
			wg.Add(1)
			go func() {
				defer wg.Done()
				v, err := s.mdm.ListActiveSuppliers(ctx)
				if err != nil {
					recordErr(err)
					return
				}
				res.Suppliers = v
			}()
		}
		if need("items") {
			wg.Add(1)
			go func() {
				defer wg.Done()
				v, err := s.mdm.ListActiveItems(ctx, "", 500)
				if err != nil {
					recordErr(err)
					return
				}
				res.Items = v
			}()
		}
	}
	if s.pur != nil && need("receipts") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := s.pur.ListReceiptOptions(ctx, "", 100)
			if err != nil {
				recordErr(err)
				return
			}
			res.Receipts = v
		}()
	}

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return res, nil
}

// PageSupplierOptions 分页检索启用中的供应商精简选项（供前端增量下拉加载与远程搜索）。
func (s *Service) PageSupplierOptions(ctx context.Context, keyword string, page, pageSize int) ([]mdmapi.SupplierOption, int64, error) {
	if s.mdm == nil {
		return make([]mdmapi.SupplierOption, 0), 0, nil
	}
	return s.mdm.PageActiveSuppliers(ctx, keyword, page, pageSize)
}

// PageItemOptions 分页检索启用中的物料精简选项（供前端增量下拉加载与远程搜索）。
func (s *Service) PageItemOptions(ctx context.Context, keyword string, page, pageSize int) ([]mdmapi.ItemOption, int64, error) {
	if s.mdm == nil {
		return make([]mdmapi.ItemOption, 0), 0, nil
	}
	return s.mdm.PageActiveItems(ctx, keyword, page, pageSize)
}

func (s *Service) GetReceiptOption(ctx context.Context, id uuid.UUID) (*purapi.ReceiptOption, error) {
	return s.pur.GetReceiptOption(ctx, id)
}

func (s *Service) CalculatePlan(req types.AQLCalcReq) (*types.AQLPlanResult, error) {
	res, err := CalculateAQLPlan(req)
	if err != nil {
		return nil, httpx.BadRequest(err.Error())
	}
	return res, nil
}

func (s *Service) GetReferenceTables() map[string]any {
	return GetAQLReferenceTables()
}

// ==================== IQC Switching Rules ====================

func (s *Service) ListRules(ctx context.Context, q types.RuleQuery) ([]types.IQCRuleView, int64, error) {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 || q.PageSize > 200 {
		q.PageSize = 50
	}
	db := pgdb.DB(ctx).Model(&model.QmsIqcRule{})
	if q.SupplierID != nil {
		db = db.Where("supplier_id = ?", *q.SupplierID)
	}
	if q.ItemID != nil {
		db = db.Where("item_id = ?", *q.ItemID)
	}
	if stage := strings.TrimSpace(q.CurrentStage); stage != "" {
		db = db.Where("current_stage = ?", strings.ToUpper(stage))
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.QmsIqcRule
	if err := db.Order("updated_at DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	views, err := s.enrichRules(ctx, rows)
	if err != nil {
		return nil, 0, err
	}
	return views, total, nil
}

func (s *Service) SaveRule(ctx context.Context, req types.SaveRuleReq) (*types.IQCRuleView, error) {
	if req.ItemID == uuid.Nil {
		return nil, httpx.BadRequestKey("qms.iqc.itemRequired")
	}
	itemMap, err := s.mdm.GetItems(ctx, []uuid.UUID{req.ItemID})
	if err != nil {
		return nil, err
	}
	if _, ok := itemMap[req.ItemID]; !ok {
		return nil, httpx.BadRequestKey("qms.iqc.itemNotFound")
	}

	level := strings.ToUpper(strings.TrimSpace(req.InspectionLevel))
	if level == "" {
		level = "GII"
	}
	aql := normalizeAQL(req.AqlValue)
	if aql == "" {
		aql = "1.0"
	}
	stage := strings.ToUpper(strings.TrimSpace(req.CurrentStage))
	if stage == "" {
		stage = "NORMAL"
	}
	exemptEnabled := "N"
	if strings.EqualFold(strings.TrimSpace(req.ExemptEnabled), "Y") {
		exemptEnabled = "Y"
	}
	exemptThreshold := req.ExemptThreshold
	if exemptThreshold <= 0 {
		exemptThreshold = 10
	}
	rejectLimit := req.TightenedRejectLimit
	if rejectLimit <= 0 {
		rejectLimit = 5
	}
	oper := currentOper(ctx)
	db := pgdb.DB(ctx)

	var entity model.QmsIqcRule
	if req.ID != nil && *req.ID != uuid.Nil {
		if err := db.Where("id = ?", *req.ID).First(&entity).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, httpx.NotFoundKey("qms.iqc.ruleNotFound")
			}
			return nil, err
		}
		entity.InspectionLevel = level
		entity.AqlValue = aql
		entity.CurrentStage = stage
		entity.ExemptEnabled = exemptEnabled
		entity.ExemptThreshold = exemptThreshold
		entity.TightenedRejectLimit = rejectLimit
		entity.Remark = req.Remark
		entity.UpdateEmp = oper
		if err := db.Save(&entity).Error; err != nil {
			return nil, err
		}
	} else {
		existing, err := s.findRuleBySupplierItem(ctx, db, req.SupplierID, req.ItemID)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			existing.InspectionLevel = level
			existing.AqlValue = aql
			existing.CurrentStage = stage
			existing.ExemptEnabled = exemptEnabled
			existing.ExemptThreshold = exemptThreshold
			existing.TightenedRejectLimit = rejectLimit
			existing.Remark = req.Remark
			existing.UpdateEmp = oper
			if err := db.Save(existing).Error; err != nil {
				return nil, err
			}
			entity = *existing
		} else {
			entity = model.QmsIqcRule{
				SupplierID:           req.SupplierID,
				ItemID:               req.ItemID,
				InspectionLevel:      level,
				AqlValue:             aql,
				CurrentStage:         stage,
				RecentResults:        []string{},
				ExemptEnabled:        exemptEnabled,
				ExemptThreshold:      exemptThreshold,
				TightenedRejectLimit: rejectLimit,
				Remark:               req.Remark,
				CreateEmp:            oper,
				UpdateEmp:            oper,
			}
			if err := db.Create(&entity).Error; err != nil {
				return nil, err
			}
		}
	}

	views, err := s.enrichRules(ctx, []model.QmsIqcRule{entity})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func (s *Service) DeleteRule(ctx context.Context, id uuid.UUID) error {
	return pgdb.DB(ctx).Where("id = ?", id).Delete(&model.QmsIqcRule{}).Error
}

func (s *Service) findRuleBySupplierItem(ctx context.Context, db *gorm.DB, supplierID *uuid.UUID, itemID uuid.UUID) (*model.QmsIqcRule, error) {
	var entity model.QmsIqcRule
	q := db.Where("item_id = ?", itemID)
	if supplierID == nil || *supplierID == uuid.Nil {
		q = q.Where("supplier_id IS NULL")
	} else {
		q = q.Where("supplier_id = ?", *supplierID)
	}
	err := q.First(&entity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &entity, nil
}

func (s *Service) fetchItemsAndSuppliers(ctx context.Context, itemIDs, supIDs []uuid.UUID) (map[uuid.UUID]mdmapi.ItemInfo, map[uuid.UUID]mdmapi.PartnerInfo) {
	var (
		items map[uuid.UUID]mdmapi.ItemInfo
		sups  map[uuid.UUID]mdmapi.PartnerInfo
		wg    sync.WaitGroup
	)
	if s.mdm == nil {
		return items, sups
	}
	if len(itemIDs) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, _ = s.mdm.GetItems(ctx, itemIDs)
		}()
	}
	if len(supIDs) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sups, _ = s.mdm.GetPartners(ctx, mdmapi.PartnerTypeSupplier, supIDs)
		}()
	}
	wg.Wait()
	return items, sups
}

func (s *Service) enrichRules(ctx context.Context, rows []model.QmsIqcRule) ([]types.IQCRuleView, error) {
	if len(rows) == 0 {
		return []types.IQCRuleView{}, nil
	}
	itemIDs := make([]uuid.UUID, 0, len(rows))
	supIDs := make([]uuid.UUID, 0, len(rows))
	seenItems := make(map[uuid.UUID]struct{}, len(rows))
	seenSups := make(map[uuid.UUID]struct{}, len(rows))
	for _, r := range rows {
		if _, ok := seenItems[r.ItemID]; !ok {
			seenItems[r.ItemID] = struct{}{}
			itemIDs = append(itemIDs, r.ItemID)
		}
		if r.SupplierID != nil && *r.SupplierID != uuid.Nil {
			if _, ok := seenSups[*r.SupplierID]; !ok {
				seenSups[*r.SupplierID] = struct{}{}
				supIDs = append(supIDs, *r.SupplierID)
			}
		}
	}
	items, sups := s.fetchItemsAndSuppliers(ctx, itemIDs, supIDs)

	out := make([]types.IQCRuleView, 0, len(rows))
	for _, r := range rows {
		recent := r.RecentResults
		if recent == nil {
			recent = []string{}
		}
		v := types.IQCRuleView{
			ID:                   r.ID,
			SupplierID:           r.SupplierID,
			ItemID:               r.ItemID,
			InspectionLevel:      r.InspectionLevel,
			AqlValue:             r.AqlValue,
			CurrentStage:         r.CurrentStage,
			ConsecutivePass:      r.ConsecutivePass,
			ConsecutiveFail:      r.ConsecutiveFail,
			RecentResults:        recent,
			ExemptEnabled:        r.ExemptEnabled,
			ExemptThreshold:      r.ExemptThreshold,
			TightenedRejectLimit: r.TightenedRejectLimit,
			StopReceivingAlert:   r.CurrentStage == "TIGHTENED" && r.TightenedRejectLimit > 0 && r.ConsecutiveFail >= r.TightenedRejectLimit,
			Remark:               r.Remark,
			CreateEmp:            r.CreateEmp,
			UpdateEmp:            r.UpdateEmp,
			CreatedAt:            r.CreatedAt,
			UpdatedAt:            r.UpdatedAt,
		}
		if info, ok := items[r.ItemID]; ok {
			v.ItemCode = info.ItemCode
			v.ItemName = info.ItemName
		}
		if r.SupplierID != nil {
			if p, ok := sups[*r.SupplierID]; ok {
				v.SupplierCode = p.Code
				v.SupplierName = p.Name
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// ==================== IQC Orders ====================

func (s *Service) ListOrders(ctx context.Context, q types.OrderQuery) ([]types.IQCOrderView, int64, error) {
	if !q.NoLimit {
		if q.Page <= 0 {
			q.Page = 1
		}
		if q.PageSize <= 0 || q.PageSize > 200 {
			q.PageSize = 20
		}
	}
	db := pgdb.DB(ctx).Model(&model.QmsIqcOrder{})
	if s := strings.TrimSpace(q.OrderNo); s != "" {
		db = db.Where("order_no ILIKE ?", "%"+s+"%")
	}
	if s := strings.TrimSpace(q.ReceiptNo); s != "" {
		db = db.Where("receipt_no ILIKE ?", "%"+s+"%")
	}
	if q.SupplierID != nil {
		db = db.Where("supplier_id = ?", *q.SupplierID)
	}
	if q.ItemID != nil {
		db = db.Where("item_id = ?", *q.ItemID)
	}
	if s := strings.TrimSpace(q.LotNo); s != "" {
		db = db.Where("lot_no ILIKE ?", "%"+s+"%")
	}
	if s := strings.TrimSpace(q.Strictness); s != "" {
		db = db.Where("strictness = ?", strings.ToUpper(s))
	}
	if s := strings.TrimSpace(q.Status); s != "" {
		db = db.Where("status = ?", strings.ToUpper(s))
	}
	if s := strings.TrimSpace(q.Result); s != "" {
		db = db.Where("result = ?", strings.ToUpper(s))
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	query := db.Order("created_at DESC")
	if !q.NoLimit {
		query = query.Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize)
	}
	var rows []model.QmsIqcOrder
	if err := query.Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	views, err := s.enrichOrders(ctx, rows)
	if err != nil {
		return nil, 0, err
	}
	return views, total, nil
}

func (s *Service) GetOrder(ctx context.Context, id uuid.UUID) (*types.IQCOrderView, error) {
	var entity model.QmsIqcOrder
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&entity).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("qms.iqc.orderNotFound")
		}
		return nil, err
	}
	views, err := s.enrichOrders(ctx, []model.QmsIqcOrder{entity})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func (s *Service) CreateOrder(ctx context.Context, req types.CreateOrderReq) (*types.IQCOrderView, error) {
	if req.ItemID == uuid.Nil {
		return nil, httpx.BadRequestKey("qms.iqc.itemRequired")
	}
	if req.LotQty.LessThanOrEqual(decimal.Zero) {
		return nil, httpx.BadRequestKey("qms.iqc.lotQtyPositive")
	}

	itemMap, err := s.mdm.GetItems(ctx, []uuid.UUID{req.ItemID})
	if err != nil {
		return nil, err
	}
	itemInfo, ok := itemMap[req.ItemID]
	if !ok {
		return nil, httpx.BadRequestKey("qms.iqc.itemNotFound")
	}

	if req.ReceiptID != nil && *req.ReceiptID != uuid.Nil && s.pur != nil {
		recOpt, err := s.pur.GetReceiptOption(ctx, *req.ReceiptID)
		if err != nil {
			return nil, httpx.BadRequest("关联的采购入库单不存在")
		}
		if recOpt != nil {
			if recOpt.SupplierID != uuid.Nil && req.SupplierID != nil && *req.SupplierID != uuid.Nil && *req.SupplierID != recOpt.SupplierID {
				return nil, httpx.BadRequest("来料检验单供应商与关联采购入库单供应商不一致")
			}
			matchedItem := false
			for _, ln := range recOpt.Lines {
				if ln.ItemID == req.ItemID {
					matchedItem = true
					break
				}
			}
			if !matchedItem {
				return nil, httpx.BadRequest("来料检验单物料不在关联采购入库单明细中，禁止更换为其他物料")
			}
		}
	}

	lotNo := strings.TrimSpace(req.LotNo)
	if lotNo == "" {
		lotNo = "LOT-" + time.Now().Format("20060102150405")
	}

	db := pgdb.DB(ctx)
	rule, err := s.findRuleBySupplierItem(ctx, db, req.SupplierID, req.ItemID)
	if err != nil {
		return nil, err
	}
	if rule == nil && req.SupplierID != nil {
		rule, _ = s.findRuleBySupplierItem(ctx, db, nil, req.ItemID)
	}

	level := strings.TrimSpace(req.InspectionLevel)
	if level == "" {
		if rule != nil {
			level = rule.InspectionLevel
		} else {
			level = "GII"
		}
	}
	aql := strings.TrimSpace(req.AqlValue)
	if aql == "" {
		if rule != nil {
			aql = rule.AqlValue
		} else {
			aql = "1.0"
		}
	}
	strictness := strings.TrimSpace(req.Strictness)
	if strictness == "" {
		if rule != nil {
			strictness = rule.CurrentStage
		} else {
			strictness = "NORMAL"
		}
	}

	lotInt := int(math.Ceil(req.LotQty.InexactFloat64()))
	plan, err := CalculateAQLPlan(types.AQLCalcReq{
		LotQty:          lotInt,
		InspectionLevel: level,
		AqlValue:        aql,
		Strictness:      strictness,
	})
	if err != nil {
		return nil, httpx.BadRequest(err.Error())
	}

	// 自动带入该物料的 IQC 检验项模板
	defectDetails := []model.IQCDefectItem{}
	tpl, err := s.GetTemplateByItemCode(ctx, itemInfo.ItemCode)
	if err != nil {
		return nil, err
	}
	if tpl != nil {
		for _, it := range tpl.Items {
			defectDetails = append(defectDetails, model.IQCDefectItem{
				Category:            it.Category,
				Method:              it.Method,
				Tool:                it.Tool,
				SuggestedSampleSize: it.SuggestedSampleSize,
				ItemName:            it.ItemName,
				Standard:            it.Standard,
				LowerLimit:          it.LowerLimit,
				UpperLimit:          it.UpperLimit,
				FixedValue:          it.FixedValue,
				Severity:            it.Severity,
			})
		}
	}

	oper := currentOper(ctx)
	orderNo := strings.TrimSpace(req.OrderNo)
	if orderNo == "" {
		uid := uuid.Must(uuid.NewV7())
		orderNo = fmt.Sprintf("IQC%s%s", time.Now().Format("20060102150405"), strings.ToUpper(uid.String()[:4]))
	}

	entity := model.QmsIqcOrder{
		OrderNo:          orderNo,
		ReceiptID:        req.ReceiptID,
		ReceiptNo:        strings.TrimSpace(req.ReceiptNo),
		SupplierID:       req.SupplierID,
		ItemID:           req.ItemID,
		LotNo:            lotNo,
		LotQty:           req.LotQty,
		InspectionLevel:  plan.InspectionLevel,
		AqlValue:         plan.AqlValue,
		Strictness:       plan.Strictness,
		SampleCodeLetter: plan.EffectiveLetter,
		SampleSize:       plan.SampleSize,
		AcQty:            plan.AcQty,
		ReQty:            plan.ReQty,
		DefectDetails:    defectDetails,
		SampleSerialNos:  []string{},
		Remark:           req.Remark,
		CreateEmp:        oper,
		UpdateEmp:        oper,
	}

	if err := s.tx.InTx(ctx, func(txCtx context.Context) error {
		txDB := pgdb.DB(txCtx)
		if plan.Strictness == "EXEMPT" {
			now := time.Now()
			entity.Status = "COMPLETED"
			entity.Result = "EXEMPT_PASS"
			entity.InspectedQty = 0
			entity.DefectQty = 0
			entity.Inspector = oper
			entity.InspectTime = &now
			entity.SwitchingLog = "依据当前免检策略自动免检放行。"
			if rule != nil {
				entity.SwitchingLog = EvaluateSwitchingTransition(rule, "EXEMPT_PASS")
				rule.UpdateEmp = oper
				if err := txDB.Save(rule).Error; err != nil {
					return err
				}
			}
		} else {
			entity.Status = "PENDING"
			entity.Result = "PENDING"
			entity.SwitchingLog = plan.Explanation
		}
		return txDB.Create(&entity).Error
	}); err != nil {
		return nil, err
	}

	return s.GetOrder(ctx, entity.ID)
}

func (s *Service) SubmitInspection(ctx context.Context, req types.InspectSubmitReq) (*types.IQCOrderView, error) {
	if req.ID == uuid.Nil {
		return nil, httpx.BadRequestKey("qms.iqc.orderNotFound")
	}
	if req.InspectedQty < 0 || req.DefectQty < 0 {
		return nil, httpx.BadRequestKey("qms.iqc.qtyNonNegative")
	}

	oper := currentOper(ctx)
	if err := s.tx.InTx(ctx, func(txCtx context.Context) error {
		txDB := pgdb.DB(txCtx)
		var order model.QmsIqcOrder
		if err := txDB.Where("id = ?", req.ID).First(&order).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("qms.iqc.orderNotFound")
			}
			return err
		}

		inspectedQty := req.InspectedQty
		if inspectedQty == 0 && order.Strictness != "EXEMPT" {
			inspectedQty = order.SampleSize
		}

		sampleSerialNos, err := normalizeSampleSerialNos(req.SampleSerialNos, inspectedQty)
		if err != nil {
			return err
		}

		defectQty := req.DefectQty
		detailDefectSum := 0
		for _, d := range req.DefectDetails {
			if d.DefectCount > 0 {
				detailDefectSum += d.DefectCount
			}
		}
		if defectQty == 0 && detailDefectSum > 0 {
			defectQty = detailDefectSum
		}

		outcome := strings.ToUpper(strings.TrimSpace(req.Result))
		if outcome == "" || outcome == "AUTO" {
			if order.Strictness == "EXEMPT" {
				if defectQty == 0 {
					outcome = "EXEMPT_PASS"
				} else {
					outcome = "FAIL"
				}
			} else if defectQty <= order.AcQty {
				outcome = "PASS"
			} else {
				outcome = "FAIL"
			}
		}

		rule, err := s.findRuleBySupplierItem(txCtx, txDB, order.SupplierID, order.ItemID)
		if err != nil {
			return err
		}
		if rule == nil {
			rule = &model.QmsIqcRule{
				SupplierID:           order.SupplierID,
				ItemID:               order.ItemID,
				InspectionLevel:      order.InspectionLevel,
				AqlValue:             order.AqlValue,
				CurrentStage:         order.Strictness,
				RecentResults:        []string{},
				ExemptEnabled:        "N",
				ExemptThreshold:      10,
				TightenedRejectLimit: 5,
				CreateEmp:            oper,
				UpdateEmp:            oper,
			}
			if err := txDB.Create(rule).Error; err != nil {
				return err
			}
		}

		switchingLog := EvaluateSwitchingTransition(rule, outcome)
		rule.UpdateEmp = oper
		if err := txDB.Save(rule).Error; err != nil {
			return err
		}

		now := time.Now()
		order.InspectedQty = inspectedQty
		order.DefectQty = defectQty
		order.Status = "COMPLETED"
		order.Result = outcome
		if req.DefectDetails != nil {
			order.DefectDetails = req.DefectDetails
		} else {
			order.DefectDetails = []model.IQCDefectItem{}
		}
		order.SampleSerialNos = sampleSerialNos
		order.SwitchingLog = switchingLog
		if insp := strings.TrimSpace(req.Inspector); insp != "" {
			order.Inspector = insp
		} else {
			order.Inspector = oper
		}
		order.InspectTime = &now
		if strings.TrimSpace(req.Remark) != "" {
			order.Remark = req.Remark
		}
		order.UpdateEmp = oper

		return txDB.Save(&order).Error
	}); err != nil {
		return nil, err
	}

	return s.GetOrder(ctx, req.ID)
}

func normalizeSampleSerialNos(raw []string, inspectedQty int) ([]string, error) {
	if len(raw) == 0 {
		return []string{}, nil
	}
	hasAny := false
	for _, s := range raw {
		if strings.TrimSpace(s) != "" {
			hasAny = true
			break
		}
	}
	if !hasAny {
		return []string{}, nil
	}
	if inspectedQty <= 0 {
		return []string{}, nil
	}
	if len(raw) < inspectedQty {
		return nil, httpx.BadRequest(fmt.Sprintf("已启用产品序列号录入，请完整填写 %d 个样本的序列号", inspectedQty))
	}
	out := make([]string, inspectedQty)
	seen := make(map[string]struct{}, inspectedQty)
	for i := 0; i < inspectedQty; i++ {
		sn := strings.TrimSpace(raw[i])
		if sn == "" {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d# 样本的产品序列号未录入", i+1))
		}
		if len(sn) > 128 {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d# 样本的产品序列号长度不能超过 128 个字符", i+1))
		}
		if _, dup := seen[sn]; dup {
			return nil, httpx.BadRequest(fmt.Sprintf("产品序列号「%s」重复，请检查", sn))
		}
		seen[sn] = struct{}{}
		out[i] = sn
	}
	return out, nil
}

func (s *Service) DeleteOrder(ctx context.Context, id uuid.UUID) error {
	return pgdb.DB(ctx).Where("id = ?", id).Delete(&model.QmsIqcOrder{}).Error
}

var passedIQCResults = []string{"PASS", "EXEMPT_PASS", "CONCESSION"}

func isPassedIQCOrder(order model.QmsIqcOrder) bool {
	if !strings.EqualFold(strings.TrimSpace(order.Status), "COMPLETED") {
		return false
	}
	res := strings.ToUpper(strings.TrimSpace(order.Result))
	for _, okRes := range passedIQCResults {
		if res == okRes {
			return true
		}
	}
	return false
}

func findMissingInspectionLines(lines []purapi.ReceiptInspectLine, orders []model.QmsIqcOrder) []purapi.ReceiptInspectLine {
	if len(lines) == 0 {
		return nil
	}
	passedQtyByItem := make(map[uuid.UUID]decimal.Decimal, len(orders))
	passedQtyByLot := make(map[string]decimal.Decimal, len(orders))
	for _, ord := range orders {
		if !isPassedIQCOrder(ord) {
			continue
		}
		passedQtyByItem[ord.ItemID] = passedQtyByItem[ord.ItemID].Add(ord.LotQty)
		if lot := strings.TrimSpace(ord.LotNo); lot != "" {
			key := ord.ItemID.String() + "|" + lot
			passedQtyByLot[key] = passedQtyByLot[key].Add(ord.LotQty)
		}
	}
	needByItem := make(map[uuid.UUID]decimal.Decimal, len(lines))
	needByLot := make(map[string]decimal.Decimal, len(lines))
	for _, ln := range lines {
		batch := strings.TrimSpace(ln.BatchNo)
		if batch != "" {
			key := ln.ItemID.String() + "|" + batch
			needByLot[key] = needByLot[key].Add(ln.Qty)
		} else {
			needByItem[ln.ItemID] = needByItem[ln.ItemID].Add(ln.Qty)
		}
	}
	var missing []purapi.ReceiptInspectLine
	for _, ln := range lines {
		batch := strings.TrimSpace(ln.BatchNo)
		if batch != "" {
			key := ln.ItemID.String() + "|" + batch
			if passedQtyByLot[key].LessThan(needByLot[key]) || !passedQtyByLot[key].IsPositive() {
				missing = append(missing, ln)
			}
		} else {
			if passedQtyByItem[ln.ItemID].LessThan(needByItem[ln.ItemID]) || !passedQtyByItem[ln.ItemID].IsPositive() {
				missing = append(missing, ln)
			}
		}
	}
	return missing
}

// ValidateReceiptInspection 校验采购入库单中待检物料是否均已有通过的 IQC 检验单（PASS / EXEMPT_PASS / CONCESSION）。
func (s *Service) ValidateReceiptInspection(ctx context.Context, receiptID uuid.UUID, receiptNo string, lines []purapi.ReceiptInspectLine) error {
	if len(lines) == 0 {
		return nil
	}
	itemIDs := make([]uuid.UUID, 0, len(lines))
	seen := make(map[uuid.UUID]struct{}, len(lines))
	for _, ln := range lines {
		if _, ok := seen[ln.ItemID]; !ok {
			seen[ln.ItemID] = struct{}{}
			itemIDs = append(itemIDs, ln.ItemID)
		}
	}

	db := pgdb.DB(ctx).Model(&model.QmsIqcOrder{}).
		Where("item_id IN ?", itemIDs).
		Where("status = ? AND result IN ?", "COMPLETED", passedIQCResults)
	billNo := strings.TrimSpace(receiptNo)
	if billNo != "" {
		db = db.Where("(receipt_id = ? OR (receipt_id IS NULL AND receipt_no = ?))", receiptID, billNo)
	} else {
		db = db.Where("receipt_id = ?", receiptID)
	}

	var orders []model.QmsIqcOrder
	if err := db.Find(&orders).Error; err != nil {
		return err
	}

	missing := findMissingInspectionLines(lines, orders)
	if len(missing) == 0 {
		return nil
	}
	limit := len(missing)
	if limit > 5 {
		limit = 5
	}
	parts := make([]string, 0, limit)
	for i := 0; i < limit; i++ {
		ln := missing[i]
		label := strings.TrimSpace(strings.TrimSpace(ln.ItemCode) + " " + strings.TrimSpace(ln.ItemName))
		if label == "" {
			label = ln.ItemID.String()
		}
		if batch := strings.TrimSpace(ln.BatchNo); batch != "" {
			parts = append(parts, fmt.Sprintf("第%d行物料「%s」(批次 %s)", ln.LineNo, label, batch))
		} else {
			parts = append(parts, fmt.Sprintf("第%d行物料「%s」", ln.LineNo, label))
		}
	}
	msg := "待检物料缺少已通过的 IQC 检验单，无法审核入库：" + strings.Join(parts, "；")
	if len(missing) > limit {
		msg += fmt.Sprintf(" 等共 %d 行", len(missing))
	}
	return httpx.BadRequest(msg)
}

func (s *Service) enrichOrders(ctx context.Context, rows []model.QmsIqcOrder) ([]types.IQCOrderView, error) {
	if len(rows) == 0 {
		return []types.IQCOrderView{}, nil
	}
	itemIDs := make([]uuid.UUID, 0, len(rows))
	supIDs := make([]uuid.UUID, 0, len(rows))
	seenItems := make(map[uuid.UUID]struct{}, len(rows))
	seenSups := make(map[uuid.UUID]struct{}, len(rows))
	for _, r := range rows {
		if _, ok := seenItems[r.ItemID]; !ok {
			seenItems[r.ItemID] = struct{}{}
			itemIDs = append(itemIDs, r.ItemID)
		}
		if r.SupplierID != nil && *r.SupplierID != uuid.Nil {
			if _, ok := seenSups[*r.SupplierID]; !ok {
				seenSups[*r.SupplierID] = struct{}{}
				supIDs = append(supIDs, *r.SupplierID)
			}
		}
	}
	items, sups := s.fetchItemsAndSuppliers(ctx, itemIDs, supIDs)

	out := make([]types.IQCOrderView, 0, len(rows))
	for _, r := range rows {
		details := r.DefectDetails
		if details == nil {
			details = []model.IQCDefectItem{}
		}
		serialNos := r.SampleSerialNos
		if serialNos == nil {
			serialNos = []string{}
		}
		v := types.IQCOrderView{
			ID:               r.ID,
			OrderNo:          r.OrderNo,
			ReceiptID:        r.ReceiptID,
			ReceiptNo:        r.ReceiptNo,
			SupplierID:       r.SupplierID,
			ItemID:           r.ItemID,
			LotNo:            r.LotNo,
			LotQty:           r.LotQty,
			InspectionLevel:  r.InspectionLevel,
			AqlValue:         r.AqlValue,
			Strictness:       r.Strictness,
			SampleCodeLetter: r.SampleCodeLetter,
			SampleSize:       r.SampleSize,
			AcQty:            r.AcQty,
			ReQty:            r.ReQty,
			InspectedQty:     r.InspectedQty,
			DefectQty:        r.DefectQty,
			Status:           r.Status,
			Result:           r.Result,
			DefectDetails:    details,
			SampleSerialNos:  serialNos,
			SwitchingLog:     r.SwitchingLog,
			Inspector:        r.Inspector,
			InspectTime:      r.InspectTime,
			Remark:           r.Remark,
			CreateEmp:        r.CreateEmp,
			UpdateEmp:        r.UpdateEmp,
			CreatedAt:        r.CreatedAt,
			UpdatedAt:        r.UpdatedAt,
		}
		if info, ok := items[r.ItemID]; ok {
			v.ItemCode = info.ItemCode
			v.ItemName = info.ItemName
			v.UnitName = info.BaseUnitName
		}
		if r.SupplierID != nil {
			if p, ok := sups[*r.SupplierID]; ok {
				v.SupplierCode = p.Code
				v.SupplierName = p.Name
			}
		}
		out = append(out, v)
	}
	return out, nil
}
