package api

import (
	"context"
	"strings"

	"github.com/shopspring/decimal"
)

// TemplateType 模板类型常量。
const (
	TemplateTypeDoc     = "doc"     // 普通模板打印（A4/A5/241 单据）
	TemplateTypeOverlay = "overlay" // 套打（预印纸/针式联单，带底图与毫米级偏移校准）
	TemplateTypeLabel   = "label"   // 标签打印（热敏不干胶，条码/二维码/多排联打）
)

// PrintMode 打印输出方式常量。
const (
	PrintModeBrowser = "browser" // 浏览器直打
	PrintModeClient  = "client"  // 本地静默打印客户端
	PrintModePDF     = "pdf"     // 导出 PDF
)

// FieldType 字段数据类型（用于设计器左侧字段树分组与默认控件推荐）。
const (
	FieldTypeText    = "text"
	FieldTypeNumber  = "number"
	FieldTypeMoney   = "money"
	FieldTypeDate    = "date"
	FieldTypeBarcode = "barcode"
	FieldTypeQRCode  = "qrcode"
	FieldTypeImage   = "image"
)

// FieldDef 打印字段定义。
type FieldDef struct {
	Key     string `json:"key"`               // 字段键名（如 billNo、supplierName）
	Label   string `json:"label"`             // 中文展示名
	Type    string `json:"type"`              // text / number / money / date / barcode / qrcode / image
	Example string `json:"example,omitempty"` // 设计器预览用示例值
}

// TableDef 明细子表定义（如单据明细行）。
type TableDef struct {
	Key     string     `json:"key"`     // 明细数组键名（通常为 "items"）
	Label   string     `json:"label"`   // 明细表名（如 "采购明细"）
	Columns []FieldDef `json:"columns"` // 明细列定义
}

// BizMeta 业务打印类型元数据（供设计器字段树与模板创建下拉使用）。
type BizMeta struct {
	BizType        string     `json:"bizType"`                  // 唯一业务标识，如 pur.order / sal.outbound / mdm.item_label
	Name           string     `json:"name"`                     // 中文业务名称
	Module         string     `json:"module"`                   // 所属模块（如 pur / sal / mdm / inv）
	SupportedTypes []string   `json:"supportedTypes"`           // 支持的模板类型（doc / overlay / label）
	RequiredPerm   string     `json:"requiredPerm,omitempty"`   // 打印数据所需的业务读权限码（为空则登录即可）
	SupportSplit   bool       `json:"supportSplit,omitempty"`   // 是否支持按数量/包装规格自动拆标（标签类）
	HasTemplate    bool       `json:"hasTemplate"`              // 当前租户是否存在至少 1 个启用状态的可用打印模板（由 print 服务运行时回填）
	HeaderFields   []FieldDef `json:"headerFields"`             // 主表/标签字段
	Tables         []TableDef `json:"tables,omitempty"`         // 明细子表（单据/套打用）
	SampleData     any        `json:"sampleData,omitempty"`     // 设计器无真实单据时的默认预览示例数据
}

// DataReq 业务打印取数请求。
type DataReq struct {
	IDs    []string       `json:"ids"`              // 业务记录 ID 列表（支持批量）
	Params map[string]any `json:"params,omitempty"` // 扩展参数（如标签拆标参数）
}

// DataItem 单条打印渲染数据（已由业务 Provider 完成 DataScope 校验与 mask 脱敏）。
type DataItem struct {
	BizID string         `json:"bizId"`          // 业务记录 ID
	BizNo string         `json:"bizNo"`          // 单据号或业务编码（用于打印日志与标题）
	Data  map[string]any `json:"data"`           // 渲染上下文数据（含主表字段与明细表数组）
}

// Provider 业务模块实现的打印数据源契约。
// 实现方在 LoadData 中必须自行执行 authz.DataScope 数据权限与 erpkit/mask 字段脱敏。
type Provider interface {
	BizType() string
	Meta() BizMeta
	LoadData(ctx context.Context, req DataReq) ([]DataItem, error)
}

// Registry 打印数据源注册中心契约（由 print 模块提供并挂载至 k.Ext.PrintGateway，各业务模块在 Setup 中零耦合注册）。
type Registry interface {
	Enabled() bool
	Register(p Provider)
	Get(bizType string) (Provider, bool)
	List() []BizMeta
}

// ToChineseUpper 将金额转换为人民币中文大写（如 1234.56 -> 壹仟贰佰叁拾肆元伍角陆分）。
func ToChineseUpper(amount decimal.Decimal) string {
	neg := amount.IsNegative()
	val := amount.Abs().Round(2)
	cents := val.Mul(decimal.NewFromInt(100)).IntPart()
	if cents == 0 {
		return "零元整"
	}

	digits := []rune("零壹贰叁肆伍陆柒捌玖")
	smallUnits := []string{"", "拾", "佰", "仟"}
	bigUnits := []string{"", "万", "亿", "兆"}

	yuan := cents / 100
	jiao := (cents / 10) % 10
	fen := cents % 10

	var sb strings.Builder
	if neg {
		sb.WriteString("负")
	}

	if yuan > 0 {
		// 按 4 位分段转换整数部分
		var groups []int64
		for n := yuan; n > 0; n /= 10000 {
			groups = append(groups, n%10000)
		}
		needZero := false
		for i := len(groups) - 1; i >= 0; i-- {
			g := groups[i]
			if g == 0 {
				needZero = true
				continue
			}
			if needZero || (i < len(groups)-1 && g < 1000) {
				sb.WriteRune('零')
			}
			needZero = false
			subZero := false
			d := [4]int64{(g / 1000) % 10, (g / 100) % 10, (g / 10) % 10, g % 10}
			started := false
			for j := 0; j < 4; j++ {
				if d[j] == 0 {
					if started {
						subZero = true
					}
					continue
				}
				if subZero {
					sb.WriteRune('零')
					subZero = false
				}
				sb.WriteRune(digits[d[j]])
				sb.WriteString(smallUnits[3-j])
				started = true
			}
			if i < len(bigUnits) {
				sb.WriteString(bigUnits[i])
			}
		}
		sb.WriteString("元")
	}

	if jiao == 0 && fen == 0 {
		sb.WriteString("整")
	} else {
		if jiao > 0 {
			sb.WriteRune(digits[jiao])
			sb.WriteString("角")
		} else if yuan > 0 {
			sb.WriteRune('零')
		}
		if fen > 0 {
			sb.WriteRune(digits[fen])
			sb.WriteString("分")
		} else {
			sb.WriteString("整")
		}
	}
	return sb.String()
}
