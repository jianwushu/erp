package service

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"

	"base-admin/modules/erp/bill/internal/types"
	"base-admin/modules/erp/bill/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/appkit/tenant"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const paramInvalidateChannel = "bill:param:invalidate"

// ParamDef 系统内置默认参数定义（对齐 docs/90-附录/91-术语与编码字典.md §9）。
type ParamDef struct {
	Key        string
	Module     string
	Name       string
	ValueType  string // bool | int | decimal | enum | string
	DefaultVal string
	Options    []string
	Remark     string
}

var builtinParams = []ParamDef{
	{Key: "bill.price.tax_included", Module: "bill", Name: "默认按含税单价录入", ValueType: "bool", DefaultVal: "true", Remark: "单据行默认以含税单价录入并反推未税单价"},
	{Key: "bill.push.over_tolerance", Module: "bill", Name: "下推超额容差(%)", ValueType: "decimal", DefaultVal: "0", Remark: "全局默认下推超额容差百分比，转换规则或物料可覆盖"},
	{Key: "bill.voucher.post_done_grace_days", Module: "bill", Name: "完结单据补传凭证宽限天数", ValueType: "int", DefaultVal: "0", Remark: "单据完结后允许普通用户一次性补传待归档文件的天数，0 表示完结即锁定"},
	{Key: "inv.cost.scope", Module: "inv", Name: "库存成本核算范围", ValueType: "enum", DefaultVal: "tenant", Options: []string{"tenant", "warehouse"}, Remark: "tenant 全局移动加权 / warehouse 按仓库移动加权"},
	{Key: "inv.allow_negative", Module: "inv", Name: "允许负库存出库", ValueType: "bool", DefaultVal: "false", Remark: "全局负库存开关（仓库级可覆盖为更严格）"},
	{Key: "pur.tax.deductible", Module: "pur", Name: "采购进项税可抵扣", ValueType: "bool", DefaultVal: "true", Remark: "true 时入库成本取未税金额，false 时取价税合计"},
	{Key: "pur.compare.weight_price", Module: "pur", Name: "采购比价价格权重", ValueType: "decimal", DefaultVal: "60", Remark: "候选供应商比价综合评分的价格权重"},
	{Key: "pur.compare.weight_lead", Module: "pur", Name: "采购比价交期权重", ValueType: "decimal", DefaultVal: "20", Remark: "候选供应商比价综合评分的交期权重"},
	{Key: "pur.compare.weight_credit", Module: "pur", Name: "采购比价信誉权重", ValueType: "decimal", DefaultVal: "20", Remark: "候选供应商比价综合评分的供应商信誉权重"},
	{Key: "sal.margin.min_rate", Module: "sal", Name: "销售最低毛利率红线(%)", ValueType: "decimal", DefaultVal: "10", Remark: "低于该毛利率时销售订单标记为低毛利（lowMargin）"},
	{Key: "sal.order.reserve_on_approve", Module: "sal", Name: "销售订单审核后自动锁库", ValueType: "bool", DefaultVal: "true", Remark: "true 时销售订单审核通过后自动执行库存硬预留"},
	{Key: "sal.order.reserve_partial", Module: "sal", Name: "销售锁库允许部分预留", ValueType: "bool", DefaultVal: "true", Remark: "现货不足时是否允许按可用量部分锁库"},
	{Key: "sal.delivery.sender_company", Module: "sal", Name: "送货单默认送货单位", ValueType: "string", DefaultVal: "", Remark: "销售出库/送货单打印默认送货单位（留空时自动取当前租户或顶级部门名称）"},
	{Key: "sal.delivery.sender_contact", Module: "sal", Name: "送货单默认送货联系人", ValueType: "string", DefaultVal: "", Remark: "销售出库/送货单打印默认送货联系人（留空时自动取发货仓库负责人、租户联系人或制单人）"},
	{Key: "sal.delivery.sender_phone", Module: "sal", Name: "送货单默认送货联系电话", ValueType: "string", DefaultVal: "", Remark: "销售出库/送货单打印默认送货联系电话（留空时自动取发货仓库负责人或租户联系电话）"},
	{Key: "sal.delivery.sender_address", Module: "sal", Name: "送货单默认送货联系地址", ValueType: "string", DefaultVal: "", Remark: "销售出库/送货单打印默认送货联系地址（留空时自动取发货仓库地址）"},
	{Key: "mfg.order.auto_release_on_approve", Module: "mfg", Name: "生产订单审核后自动下达预扣", ValueType: "bool", DefaultVal: "true", Remark: "true 时生产订单审批通过后自动执行下达并预扣库存"},
	{Key: "mfg.reserve.mode", Module: "mfg", Name: "生产预扣模式", ValueType: "enum", DefaultVal: "partial", Options: []string{"partial", "strict"}, Remark: "partial 有多少扣多少并触发缺料处理 / strict 齐套才允许下达"},
	{Key: "mfg.shortage.buffer_days", Module: "mfg", Name: "缺料采购提前缓冲天数", ValueType: "int", DefaultVal: "2", Remark: "人工触发缺料补采时，采购申请需求日期 = 工单开工日 - 缓冲天数"},
	{Key: "mfg.pick.allow_over", Module: "mfg", Name: "允许生产超领", ValueType: "bool", DefaultVal: "true", Remark: "允许超过工单BOM应领数量领料（超领触发审批条件 overPick=true）"},
}

// retiredParamKeys 已下线/未使用的历史参数键，禁止在界面展示或通过接口写入。
var retiredParamKeys = map[string]bool{
	"erp.mcp.max_sensitivity": true,
	"mfg.shortage.action":     true,
}

func lookupBuiltinParam(key string) (ParamDef, bool) {
	for _, d := range builtinParams {
		if d.Key == key {
			return d, true
		}
	}
	return ParamDef{}, false
}

// ValidateParamValue 校验参数值是否符合声明类型与枚举约束。
func ValidateParamValue(valueType, val string, options []string) error {
	val = strings.TrimSpace(val)
	switch valueType {
	case "bool":
		if val != "true" && val != "false" {
			return httpx.BadRequest("布尔参数仅支持 true 或 false")
		}
	case "int":
		if _, err := strconv.Atoi(val); err != nil {
			return httpx.BadRequest("整数参数格式错误")
		}
	case "decimal":
		if _, err := decimal.NewFromString(val); err != nil {
			return httpx.BadRequest("数值参数格式错误")
		}
	case "enum":
		if len(options) > 0 && !slices.Contains(options, val) {
			return httpx.BadRequest("枚举参数值不在允许范围内: " + strings.Join(options, "/"))
		}
	case "string", "":
	default:
		return httpx.BadRequest("不支持的参数类型: " + valueType)
	}
	return nil
}

func paramCacheKey(ctx context.Context, key string) string {
	tid, ok := tenant.IDFromCtx(ctx)
	if !ok || tid == uuid.Nil {
		return "default:" + key
	}
	return tid.String() + ":" + key
}

func (s *Service) clearParamCache() {
	s.paramCache.Range(func(k, _ any) bool {
		s.paramCache.Delete(k)
		return true
	})
}

// GetParam 读取业务参数值（先读进程内缓存 → 再查库 → 回退内置默认值）。
func (s *Service) GetParam(ctx context.Context, key string) (string, error) {
	key = strings.TrimSpace(key)
	ck := paramCacheKey(ctx, key)
	if v, ok := s.paramCache.Load(ck); ok {
		return v.(string), nil
	}

	var row model.BillParam
	err := pgdb.DB(ctx).Where("param_key = ?", key).First(&row).Error
	if err == nil {
		s.paramCache.Store(ck, row.ParamValue)
		return row.ParamValue, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", err
	}
	if def, ok := lookupBuiltinParam(key); ok {
		s.paramCache.Store(ck, def.DefaultVal)
		return def.DefaultVal, nil
	}
	return "", httpx.NotFound("业务参数不存在: " + key)
}

func (s *Service) GetBool(ctx context.Context, key string, def bool) bool {
	v, err := s.GetParam(ctx, key)
	if err != nil {
		return def
	}
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return b
}

func (s *Service) GetInt(ctx context.Context, key string, def int) int {
	v, err := s.GetParam(ctx, key)
	if err != nil {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

func (s *Service) GetDecimal(ctx context.Context, key string, def decimal.Decimal) decimal.Decimal {
	v, err := s.GetParam(ctx, key)
	if err != nil {
		return def
	}
	d, err := decimal.NewFromString(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return d
}

// ListParams 返回全部业务参数（含未落库的系统默认值）。
func (s *Service) ListParams(ctx context.Context, module string) ([]model.BillParam, error) {
	var rows []model.BillParam
	q := pgdb.DB(ctx).Model(&model.BillParam{})
	if m := strings.TrimSpace(module); m != "" {
		q = q.Where("module = ?", m)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	byKey := make(map[string]model.BillParam, len(rows))
	for _, r := range rows {
		byKey[r.ParamKey] = r
	}

	out := make([]model.BillParam, 0, len(builtinParams)+len(rows))
	seen := make(map[string]struct{}, len(builtinParams))
	for _, d := range builtinParams {
		if m := strings.TrimSpace(module); m != "" && d.Module != m {
			continue
		}
		seen[d.Key] = struct{}{}
		if r, ok := byKey[d.Key]; ok {
			if len(r.Options) == 0 && len(d.Options) > 0 {
				r.Options = d.Options
			}
			out = append(out, r)
		} else {
			out = append(out, model.BillParam{
				ParamKey:   d.Key,
				Module:     d.Module,
				Name:       d.Name,
				ValueType:  d.ValueType,
				ParamValue: d.DefaultVal,
				Options:    d.Options,
				Remark:     d.Remark,
			})
		}
	}
	// 追加租户自定义的非内置参数（过滤已下线参数）
	for _, r := range rows {
		if retiredParamKeys[r.ParamKey] {
			continue
		}
		if _, ok := seen[r.ParamKey]; !ok {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Module != out[j].Module {
			return out[i].Module < out[j].Module
		}
		return out[i].ParamKey < out[j].ParamKey
	})
	return out, nil
}

// UpsertParam 更新业务参数并广播缓存失效。
func (s *Service) UpsertParam(ctx context.Context, key string, req types.UpdateParamReq) (*model.BillParam, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, httpx.BadRequest("paramKey 不能为空")
	}
	if retiredParamKeys[key] {
		return nil, httpx.NotFound("未定义的业务参数: " + key)
	}

	def, isBuiltin := lookupBuiltinParam(key)
	db := pgdb.DB(ctx)

	var existing model.BillParam
	err := db.Where("param_key = ?", key).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if !isBuiltin {
			return nil, httpx.NotFound("未定义的业务参数: " + key)
		}
		if err := ValidateParamValue(def.ValueType, req.ParamValue, def.Options); err != nil {
			return nil, err
		}
		remark := strings.TrimSpace(req.Remark)
		if remark == "" {
			remark = def.Remark
		}
		item := model.BillParam{
			ParamKey:   def.Key,
			Module:     def.Module,
			Name:       def.Name,
			ValueType:  def.ValueType,
			ParamValue: strings.TrimSpace(req.ParamValue),
			Options:    def.Options,
			Remark:     remark,
			Version:    1,
		}
		if err := db.Create(&item).Error; err != nil {
			return nil, err
		}
		s.invalidateParam(ctx, key)
		return &item, nil
	}
	if err != nil {
		return nil, err
	}

	opts := existing.Options
	if len(opts) == 0 && isBuiltin {
		opts = def.Options
	}
	if err := ValidateParamValue(existing.ValueType, req.ParamValue, opts); err != nil {
		return nil, err
	}

	updates := map[string]any{
		"param_value": strings.TrimSpace(req.ParamValue),
		"version":     existing.Version + 1,
	}
	if strings.TrimSpace(req.Remark) != "" {
		updates["remark"] = strings.TrimSpace(req.Remark)
	}
	if err := db.Model(&model.BillParam{}).Where("id = ?", existing.ID).Updates(updates).Error; err != nil {
		return nil, err
	}
	if err := db.Where("id = ?", existing.ID).First(&existing).Error; err != nil {
		return nil, err
	}
	s.invalidateParam(ctx, key)
	return &existing, nil
}

func (s *Service) invalidateParam(ctx context.Context, key string) {
	s.paramCache.Delete(paramCacheKey(ctx, key))
	if s.cache != nil && s.cache.PubSub != nil {
		_ = s.cache.PubSub.Publish(ctx, paramInvalidateChannel, key)
	}
}
