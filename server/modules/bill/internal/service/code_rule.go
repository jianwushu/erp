package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"base-admin/modules/bill/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ResetDay   = "day"
	ResetMonth = "month"
	ResetYear  = "year"
	ResetNever = "never"

	// RuleCodeContract 合同编号独立编码规则键（不侵入 billtype.go）。
	RuleCodeContract = "bill_voucher_contract"
)

// excludedCodeRuleTypes 不参与自动编码发号的类型（主数据由人工编码、定标审批复用询价单号）。
var excludedCodeRuleTypes = map[string]bool{
	billtype.MdmItem:     true,
	billtype.MdmSupplier: true,
	billtype.MdmCustomer: true,
	billtype.MdmBom:      true,
	billtype.PurRFQAward: true,
}

// extraCodeRules 非业务单据类型的扩展编码规则默认配置。
var extraCodeRules = map[string]model.BillCodeRule{
	RuleCodeContract: {
		BillType:    RuleCodeContract,
		Name:        "合同编号",
		Prefix:      "ZCW",
		DateFmt:     "yyyyMMdd",
		SeqLen:      3,
		ResetPolicy: ResetDay,
		AllowGap:    true,
		Remark:      "合同编号默认规则：ZCW + 年月日 + 3位按日重置流水号",
	},
}

func isValidCodeRuleType(bt string) bool {
	if excludedCodeRuleTypes[bt] {
		return false
	}
	if billtype.IsValid(bt) {
		return true
	}
	_, ok := extraCodeRules[bt]
	return ok
}

// UpdateCodeRuleReq 更新编码规则入参。
type UpdateCodeRuleReq struct {
	Name        string `json:"name"`
	Prefix      string `json:"prefix"`
	DateFmt     string `json:"dateFmt"`
	SeqLen      int16  `json:"seqLen"`
	ResetPolicy string `json:"resetPolicy"`
	AllowGap    bool   `json:"allowGap"`
	Remark      string `json:"remark"`
	Version     int    `json:"version"`
}

// formatDatePattern 将规则的日期格式（yyyyMMdd / yyyyMM / yyyy / ""）按给定时间格式化。
func formatDatePattern(pattern string, now time.Time) string {
	switch strings.TrimSpace(pattern) {
	case "", "none":
		return ""
	case "yyyyMMdd":
		return now.Format("20060102")
	case "yyyyMM":
		return now.Format("200601")
	case "yyyy":
		return now.Format("2006")
	default:
		// 兼容自定义替换
		r := strings.NewReplacer(
			"yyyy", now.Format("2006"),
			"MM", now.Format("01"),
			"dd", now.Format("02"),
		)
		return r.Replace(pattern)
	}
}

// computeScopeKey 根据重置策略生成序列计数的作用域键。
func computeScopeKey(resetPolicy string, now time.Time) string {
	switch strings.TrimSpace(resetPolicy) {
	case ResetDay:
		return now.Format("20060102")
	case ResetMonth:
		return now.Format("200601")
	case ResetYear:
		return now.Format("2006")
	case ResetNever:
		return "ALL"
	default:
		return now.Format("20060102")
	}
}

// FormatBillCode 纯函数：根据规则、序号、时间与可选占位符变量生成最终单据编号。
func FormatBillCode(prefix, dateFmt string, seqLen int16, seq int64, now time.Time, vars map[string]string) string {
	if seqLen <= 0 {
		seqLen = 4
	}
	if seqLen > 12 {
		seqLen = 12
	}
	p := prefix
	for k, v := range vars {
		p = strings.ReplaceAll(p, "{"+k+"}", v)
	}
	datePart := formatDatePattern(dateFmt, now)
	return fmt.Sprintf("%s%s%0*d", p, datePart, int(seqLen), seq)
}

func defaultRuleForBillType(bt string) model.BillCodeRule {
	if extRule, ok := extraCodeRules[bt]; ok {
		return extRule
	}
	prefix := strings.ToUpper(bt)
	name := bt
	if m, ok := billtype.Lookup(bt); ok {
		prefix = m.Prefix
		name = m.Name
	}
	return model.BillCodeRule{
		BillType:    bt,
		Name:        name,
		Prefix:      prefix,
		DateFmt:     "yyyyMMdd",
		SeqLen:      4,
		ResetPolicy: ResetDay,
		AllowGap:    false,
	}
}

// NextCode 并发安全生成下一个单据编号。
// 默认在当前业务事务内执行（回滚不跳号）；当规则配置 allow_gap=true 且有独立 TxManager 时，在独立短事务中发号。
func (s *Service) NextCode(ctx context.Context, bt string, vars map[string]string) (string, error) {
	bt = strings.TrimSpace(bt)
	if bt == "" {
		return "", httpx.BadRequest("bill_type 不能为空")
	}

	db := pgdb.DB(ctx)
	var rule model.BillCodeRule
	err := db.Where("bill_type = ?", bt).First(&rule).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			rule = defaultRuleForBillType(bt)
		} else {
			return "", err
		}
	}

	now := time.Now()
	scopeKey := computeScopeKey(rule.ResetPolicy, now)

	incSeq := func(execDB *gorm.DB) (int64, error) {
		seed := model.BillCodeSeq{
			ID:        pgdb.NewID(),
			RuleCode:  bt,
			ScopeKey:  scopeKey,
			Seq:       0,
			UpdatedAt: now,
		}
		// 使用 GORM Create/Updates，确保注册 tenant 模块时经全局回调自动注入与过滤 tenant_id。
		if err := execDB.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
			return 0, err
		}
		var updated model.BillCodeSeq
		if err := execDB.Model(&updated).
			Clauses(clause.Returning{Columns: []clause.Column{{Name: "seq"}}}).
			Where("rule_code = ? AND scope_key = ?", bt, scopeKey).
			Updates(map[string]any{
				"seq":        gorm.Expr("seq + 1"),
				"updated_at": gorm.Expr("now()"),
			}).Error; err != nil {
			return 0, err
		}
		if updated.Seq <= 0 {
			return 0, httpx.Internal("生成单据编码序列失败", nil)
		}
		return updated.Seq, nil
	}

	var seq int64
	if rule.AllowGap && s.tx != nil && s.ext != nil {
		// 使用独立会话短事务发号，避免高并发回滚或长事务持有序列行锁
		gapCtx, release := s.ext.DBScope.Get().Enter(context.WithoutCancel(ctx))
		defer release()
		err = s.tx.InTx(gapCtx, func(txCtx context.Context) error {
			var innerErr error
			seq, innerErr = incSeq(pgdb.DB(txCtx))
			return innerErr
		})
	} else {
		seq, err = incSeq(db)
	}
	if err != nil {
		return "", err
	}
	return FormatBillCode(rule.Prefix, rule.DateFmt, rule.SeqLen, seq, now, vars), nil
}

// ListCodeRules 返回全部单据类型的编码规则（数据库中未自定义的自动按 91 §2 默认值补齐展示）。
func (s *Service) ListCodeRules(ctx context.Context, keyword string) ([]model.BillCodeRule, error) {
	var rows []model.BillCodeRule
	if err := pgdb.DB(ctx).Find(&rows).Error; err != nil {
		return nil, err
	}
	byType := make(map[string]model.BillCodeRule, len(rows))
	for _, r := range rows {
		byType[r.BillType] = r
	}

	allMeta := billtype.All()
	sort.Slice(allMeta, func(i, j int) bool { return allMeta[i].Code < allMeta[j].Code })

	kw := strings.ToLower(strings.TrimSpace(keyword))
	out := make([]model.BillCodeRule, 0, len(allMeta)+len(extraCodeRules))

	extraKeys := make([]string, 0, len(extraCodeRules))
	for k := range extraCodeRules {
		extraKeys = append(extraKeys, k)
	}
	sort.Strings(extraKeys)
	for _, k := range extraKeys {
		r, ok := byType[k]
		if !ok {
			r = defaultRuleForBillType(k)
		}
		if kw != "" &&
			!strings.Contains(strings.ToLower(r.BillType), kw) &&
			!strings.Contains(strings.ToLower(r.Name), kw) &&
			!strings.Contains(strings.ToLower(r.Prefix), kw) {
			continue
		}
		out = append(out, r)
	}

	for _, m := range allMeta {
		if excludedCodeRuleTypes[m.Code] {
			continue
		}
		r, ok := byType[m.Code]
		if !ok {
			r = defaultRuleForBillType(m.Code)
		}
		if kw != "" {
			if !strings.Contains(strings.ToLower(r.BillType), kw) &&
				!strings.Contains(strings.ToLower(r.Name), kw) &&
				!strings.Contains(strings.ToLower(r.Prefix), kw) {
				continue
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// UpsertCodeRule 创建或更新指定单据类型的编码规则。
func (s *Service) UpsertCodeRule(ctx context.Context, bt string, req UpdateCodeRuleReq) (*model.BillCodeRule, error) {
	bt = strings.TrimSpace(bt)
	if !isValidCodeRuleType(bt) {
		return nil, httpx.BadRequest("未知单据类型: " + bt)
	}
	prefix := strings.TrimSpace(req.Prefix)
	if prefix == "" || len(prefix) > 20 {
		return nil, httpx.BadRequest("编号前缀长度必须在 1~20 之间")
	}
	if req.SeqLen < 2 || req.SeqLen > 10 {
		return nil, httpx.BadRequest("流水号位数必须在 2~10 之间")
	}
	switch req.ResetPolicy {
	case ResetDay, ResetMonth, ResetYear, ResetNever:
	default:
		return nil, httpx.BadRequest("重置策略仅支持 day/month/year/never")
	}

	db := pgdb.DB(ctx)
	var existing model.BillCodeRule
	err := db.Where("bill_type = ?", bt).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		def := defaultRuleForBillType(bt)
		name := strings.TrimSpace(req.Name)
		if name == "" {
			name = def.Name
		}
		item := model.BillCodeRule{
			BillType:    bt,
			Name:        name,
			Prefix:      prefix,
			DateFmt:     strings.TrimSpace(req.DateFmt),
			SeqLen:      req.SeqLen,
			ResetPolicy: req.ResetPolicy,
			AllowGap:    req.AllowGap,
			Remark:      strings.TrimSpace(req.Remark),
			Version:     1,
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
		return nil, httpx.Conflict("编码规则已被他人修改，请刷新后重试")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = existing.Name
	}
	res := db.Model(&model.BillCodeRule{}).
		Where("id = ? AND version = ?", existing.ID, existing.Version).
		Updates(map[string]any{
			"name":         name,
			"prefix":       prefix,
			"date_fmt":     strings.TrimSpace(req.DateFmt),
			"seq_len":      req.SeqLen,
			"reset_policy": req.ResetPolicy,
			"allow_gap":    req.AllowGap,
			"remark":       strings.TrimSpace(req.Remark),
			"version":      existing.Version + 1,
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, httpx.Conflict("编码规则版本冲突，请刷新后重试")
	}
	if err := db.Where("id = ?", existing.ID).First(&existing).Error; err != nil {
		return nil, err
	}
	return &existing, nil
}
