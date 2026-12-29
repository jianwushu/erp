package types

import (
	"time"

	"base-admin/modules/erp/qms/model"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

// RuleQuery IQC 转移策略分页查询参数。
type RuleQuery struct {
	SupplierID   *uuid.UUID
	ItemID       *uuid.UUID
	CurrentStage string
	Keyword      string
	Page         int
	PageSize     int
}

// SaveRuleReq 保存 IQC 转移策略请求。
type SaveRuleReq struct {
	ID                   *uuid.UUID `json:"id"`
	SupplierID           *uuid.UUID `json:"supplierId"`
	ItemID               uuid.UUID  `json:"itemId"`
	InspectionLevel      string     `json:"inspectionLevel"`
	AqlValue             string     `json:"aqlValue"`
	CurrentStage         string     `json:"currentStage"`
	ExemptEnabled        string     `json:"exemptEnabled"`
	ExemptThreshold      int        `json:"exemptThreshold"`
	TightenedRejectLimit int        `json:"tightenedRejectLimit"`
	Remark               string     `json:"remark"`
}

// OrderQuery IQC 检验单分页查询参数。
type OrderQuery struct {
	OrderNo    string
	ReceiptNo  string
	SupplierID *uuid.UUID
	ItemID     *uuid.UUID
	LotNo      string
	Strictness string
	Status     string
	Result     string
	Page       int
	PageSize   int
	NoLimit    bool
}

// CreateOrderReq 新建 IQC 检验单请求。
type CreateOrderReq struct {
	OrderNo         string          `json:"orderNo"`
	ReceiptID       *uuid.UUID      `json:"receiptId"`
	ReceiptNo       string          `json:"receiptNo"`
	SupplierID      *uuid.UUID      `json:"supplierId"`
	ItemID          uuid.UUID       `json:"itemId"`
	LotNo           string          `json:"lotNo"`
	LotQty          decimal.Decimal `json:"lotQty"`
	InspectionLevel string          `json:"inspectionLevel"`
	AqlValue        string          `json:"aqlValue"`
	Strictness      string          `json:"strictness"`
	Remark          string          `json:"remark"`
}

// InspectSubmitReq 提交 IQC 检验结果请求。
type InspectSubmitReq struct {
	ID              uuid.UUID             `json:"id"`
	InspectedQty    int                   `json:"inspectedQty"`
	DefectQty       int                   `json:"defectQty"`
	Result          string                `json:"result"`
	DefectDetails   []model.IQCDefectItem `json:"defectDetails"`
	SampleSerialNos []string              `json:"sampleSerialNos"`
	Inspector       string                `json:"inspector"`
	Remark          string                `json:"remark"`
}

// ==================== 出参 ====================

// IQCRuleView 抽样转移策略视图（附带供应商与物料展示字段）。
type IQCRuleView struct {
	ID                   uuid.UUID  `json:"id"`
	SupplierID           *uuid.UUID `json:"supplierId,omitempty"`
	SupplierCode         string     `json:"supplierCode"`
	SupplierName         string     `json:"supplierName"`
	ItemID               uuid.UUID  `json:"itemId"`
	ItemCode             string     `json:"itemCode"`
	ItemName             string     `json:"itemName"`
	InspectionLevel      string     `json:"inspectionLevel"`
	AqlValue             string     `json:"aqlValue"`
	CurrentStage         string     `json:"currentStage"`
	ConsecutivePass      int        `json:"consecutivePass"`
	ConsecutiveFail      int        `json:"consecutiveFail"`
	RecentResults        []string   `json:"recentResults"`
	ExemptEnabled        string     `json:"exemptEnabled"`
	ExemptThreshold      int        `json:"exemptThreshold"`
	TightenedRejectLimit int        `json:"tightenedRejectLimit"`
	StopReceivingAlert   bool       `json:"stopReceivingAlert"`
	Remark               string     `json:"remark"`
	CreateEmp            string     `json:"createEmp"`
	UpdateEmp            string     `json:"updateEmp"`
	CreatedAt            time.Time  `json:"createdAt"`
	UpdatedAt            time.Time  `json:"updatedAt"`
}

// IQCOrderView IQC 来料检验单视图（附带供应商与物料展示字段）。
type IQCOrderView struct {
	ID               uuid.UUID             `json:"id"`
	OrderNo          string                `json:"orderNo"`
	ReceiptID        *uuid.UUID            `json:"receiptId,omitempty"`
	ReceiptNo        string                `json:"receiptNo"`
	SupplierID       *uuid.UUID            `json:"supplierId,omitempty"`
	SupplierCode     string                `json:"supplierCode"`
	SupplierName     string                `json:"supplierName"`
	ItemID           uuid.UUID             `json:"itemId"`
	ItemCode         string                `json:"itemCode"`
	ItemName         string                `json:"itemName"`
	UnitName         string                `json:"unitName"`
	LotNo            string                `json:"lotNo"`
	LotQty           decimal.Decimal       `json:"lotQty"`
	InspectionLevel  string                `json:"inspectionLevel"`
	AqlValue         string                `json:"aqlValue"`
	Strictness       string                `json:"strictness"`
	SampleCodeLetter string                `json:"sampleCodeLetter"`
	SampleSize       int                   `json:"sampleSize"`
	AcQty            int                   `json:"acQty"`
	ReQty            int                   `json:"reQty"`
	InspectedQty     int                   `json:"inspectedQty"`
	DefectQty        int                   `json:"defectQty"`
	Status           string                `json:"status"`
	Result           string                `json:"result"`
	DefectDetails    []model.IQCDefectItem `json:"defectDetails"`
	SampleSerialNos  []string              `json:"sampleSerialNos"`
	SwitchingLog     string                `json:"switchingLog"`
	Inspector        string                `json:"inspector"`
	InspectTime      *time.Time            `json:"inspectTime,omitempty"`
	Remark           string                `json:"remark"`
	CreateEmp        string                `json:"createEmp"`
	UpdateEmp        string                `json:"updateEmp"`
	CreatedAt        time.Time             `json:"createdAt"`
	UpdatedAt        time.Time             `json:"updatedAt"`
}
