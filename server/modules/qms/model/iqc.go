package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// IQCInspectionItem 单个 IQC 检验项配置。
type IQCInspectionItem struct {
	Category            string `json:"category"`
	Method              string `json:"method"`
	Tool                string `json:"tool"`
	SuggestedSampleSize string `json:"suggestedSampleSize"`
	ItemName            string `json:"itemName"`
	Standard            string `json:"standard"`
	LowerLimit          string `json:"lowerLimit"`
	UpperLimit          string `json:"upperLimit"`
	FixedValue          string `json:"fixedValue"`
	Severity            string `json:"severity"`
}

// QmsIqcInspectionTemplate 物料 IQC 检验项模板表（qms_iqc_inspection_template）。
type QmsIqcInspectionTemplate struct {
	pgdb.BaseModel
	ItemCode  string              `gorm:"column:item_code;size:128;not null" json:"itemCode"`
	Items     []IQCInspectionItem `gorm:"column:items;type:jsonb;serializer:json;not null" json:"items"`
	UpdateEmp string              `gorm:"column:update_emp;size:64;not null;default:''" json:"updateEmp"`
}

func (QmsIqcInspectionTemplate) TableName() string { return "qms_iqc_inspection_template" }

// IQCTemplateView IQC 检验项模板视图（兼容 IPN 字段名）。
type IQCTemplateView struct {
	ID         uuid.UUID           `json:"id"`
	ItemCode   string              `json:"itemCode"`
	ItemName   string              `json:"itemName"`
	Items      []IQCInspectionItem `json:"items"`
	UpdateEmp  string              `json:"updateEmp"`
	UpdatedAt  time.Time           `json:"updatedAt"`
}

// QmsIqcRule 供应商+物料 IQC 抽样与免检/加严转移策略表（qms_iqc_rule）。
type QmsIqcRule struct {
	pgdb.BaseModel
	SupplierID           *uuid.UUID `gorm:"column:supplier_id;type:uuid" json:"supplierId,omitempty"`
	ItemID               uuid.UUID  `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	InspectionLevel      string     `gorm:"column:inspection_level;size:16;not null;default:'GII'" json:"inspectionLevel"`
	AqlValue             string     `gorm:"column:aql_value;size:16;not null;default:'1.0'" json:"aqlValue"`
	CurrentStage         string     `gorm:"column:current_stage;size:16;not null;default:'NORMAL'" json:"currentStage"`
	ConsecutivePass      int        `gorm:"column:consecutive_pass;not null;default:0" json:"consecutivePass"`
	ConsecutiveFail      int        `gorm:"column:consecutive_fail;not null;default:0" json:"consecutiveFail"`
	RecentResults        []string   `gorm:"column:recent_results;type:jsonb;serializer:json;not null" json:"recentResults"`
	ExemptEnabled        string     `gorm:"column:exempt_enabled;size:1;not null;default:'N'" json:"exemptEnabled"`
	ExemptThreshold      int        `gorm:"column:exempt_threshold;not null;default:10" json:"exemptThreshold"`
	TightenedRejectLimit int        `gorm:"column:tightened_reject_limit;not null;default:5" json:"tightenedRejectLimit"`
	Remark               string     `gorm:"column:remark;type:text;not null;default:''" json:"remark"`
	CreateEmp            string     `gorm:"column:create_emp;size:64;not null;default:''" json:"createEmp"`
	UpdateEmp            string     `gorm:"column:update_emp;size:64;not null;default:''" json:"updateEmp"`
}

func (QmsIqcRule) TableName() string { return "qms_iqc_rule" }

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

// IQCDefectItem 检验单检验项明细与实测值。
type IQCDefectItem struct {
	Category            string   `json:"category"`
	Method              string   `json:"method"`
	Tool                string   `json:"tool"`
	SuggestedSampleSize string   `json:"suggestedSampleSize"`
	ItemName            string   `json:"itemName"`
	Standard            string   `json:"standard"`
	LowerLimit          string   `json:"lowerLimit"`
	UpperLimit          string   `json:"upperLimit"`
	FixedValue          string   `json:"fixedValue"`
	Measured            string   `json:"measured"`
	MeasuredValues      []string `json:"measuredValues,omitempty"`
	DefectCount         int      `json:"defectCount"`
	Severity            string   `json:"severity"` // CRITICAL, MAJOR, MINOR
	Result              string   `json:"result"`   // PASS, FAIL
}

// QmsIqcOrder IQC 来料检验单表（qms_iqc_order）。
type QmsIqcOrder struct {
	pgdb.BaseModel
	OrderNo          string          `gorm:"column:order_no;size:64;not null" json:"orderNo"`
	ReceiptID        *uuid.UUID      `gorm:"column:receipt_id;type:uuid" json:"receiptId,omitempty"`
	ReceiptNo        string          `gorm:"column:receipt_no;size:64;not null;default:''" json:"receiptNo"`
	SupplierID       *uuid.UUID      `gorm:"column:supplier_id;type:uuid" json:"supplierId,omitempty"`
	ItemID           uuid.UUID       `gorm:"column:item_id;type:uuid;not null" json:"itemId"`
	LotNo            string          `gorm:"column:lot_no;size:128;not null;default:''" json:"lotNo"`
	LotQty           decimal.Decimal `gorm:"column:lot_qty;type:numeric(20,6);not null;default:0" json:"lotQty"`
	InspectionLevel  string          `gorm:"column:inspection_level;size:16;not null;default:'GII'" json:"inspectionLevel"`
	AqlValue         string          `gorm:"column:aql_value;size:16;not null;default:'1.0'" json:"aqlValue"`
	Strictness       string          `gorm:"column:strictness;size:16;not null;default:'NORMAL'" json:"strictness"`
	SampleCodeLetter string          `gorm:"column:sample_code_letter;size:16;not null;default:''" json:"sampleCodeLetter"`
	SampleSize       int             `gorm:"column:sample_size;not null;default:0" json:"sampleSize"`
	AcQty            int             `gorm:"column:ac_qty;not null;default:0" json:"acQty"`
	ReQty            int             `gorm:"column:re_qty;not null;default:1" json:"reQty"`
	InspectedQty     int             `gorm:"column:inspected_qty;not null;default:0" json:"inspectedQty"`
	DefectQty        int             `gorm:"column:defect_qty;not null;default:0" json:"defectQty"`
	Status           string          `gorm:"column:status;size:16;not null;default:'PENDING'" json:"status"`
	Result           string          `gorm:"column:result;size:24;not null;default:'PENDING'" json:"result"`
	DefectDetails    []IQCDefectItem `gorm:"column:defect_details;type:jsonb;serializer:json;not null" json:"defectDetails"`
	SampleSerialNos  []string        `gorm:"column:sample_serial_nos;type:jsonb;serializer:json;not null" json:"sampleSerialNos"`
	SwitchingLog     string          `gorm:"column:switching_log;type:text;not null;default:''" json:"switchingLog"`
	Inspector        string          `gorm:"column:inspector;size:64;not null;default:''" json:"inspector"`
	InspectTime      *time.Time      `gorm:"column:inspect_time" json:"inspectTime,omitempty"`
	Remark           string          `gorm:"column:remark;type:text;not null;default:''" json:"remark"`
	CreateEmp        string          `gorm:"column:create_emp;size:64;not null;default:''" json:"createEmp"`
	UpdateEmp        string          `gorm:"column:update_emp;size:64;not null;default:''" json:"updateEmp"`
}

func (QmsIqcOrder) TableName() string { return "qms_iqc_order" }

// IQCOrderView IQC 来料检验单视图（附带供应商与物料展示字段）。
type IQCOrderView struct {
	ID               uuid.UUID       `json:"id"`
	OrderNo          string          `json:"orderNo"`
	ReceiptID        *uuid.UUID      `json:"receiptId,omitempty"`
	ReceiptNo        string          `json:"receiptNo"`
	SupplierID       *uuid.UUID      `json:"supplierId,omitempty"`
	SupplierCode     string          `json:"supplierCode"`
	SupplierName     string          `json:"supplierName"`
	ItemID           uuid.UUID       `json:"itemId"`
	ItemCode         string          `json:"itemCode"`
	ItemName         string          `json:"itemName"`
	UnitName         string          `json:"unitName"`
	LotNo            string          `json:"lotNo"`
	LotQty           decimal.Decimal `json:"lotQty"`
	InspectionLevel  string          `json:"inspectionLevel"`
	AqlValue         string          `json:"aqlValue"`
	Strictness       string          `json:"strictness"`
	SampleCodeLetter string          `json:"sampleCodeLetter"`
	SampleSize       int             `json:"sampleSize"`
	AcQty            int             `json:"acQty"`
	ReQty            int             `json:"reQty"`
	InspectedQty     int             `json:"inspectedQty"`
	DefectQty        int             `json:"defectQty"`
	Status           string          `json:"status"`
	Result           string          `json:"result"`
	DefectDetails    []IQCDefectItem `json:"defectDetails"`
	SampleSerialNos  []string        `json:"sampleSerialNos"`
	SwitchingLog     string          `json:"switchingLog"`
	Inspector        string          `json:"inspector"`
	InspectTime      *time.Time      `json:"inspectTime,omitempty"`
	Remark           string          `json:"remark"`
	CreateEmp        string          `json:"createEmp"`
	UpdateEmp        string          `json:"updateEmp"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
}

// AQLCalcReq GB/T 2828.1 抽样方案计算请求。
type AQLCalcReq struct {
	LotQty          int    `json:"lotQty" form:"lotQty"`
	InspectionLevel string `json:"inspectionLevel" form:"inspectionLevel"`
	AqlValue        string `json:"aqlValue" form:"aqlValue"`
	Strictness      string `json:"strictness" form:"strictness"`
}

// AQLPlanResult GB/T 2828.1 抽样方案计算结果。
type AQLPlanResult struct {
	LotQty          int    `json:"lotQty"`
	InspectionLevel string `json:"inspectionLevel"`
	AqlValue        string `json:"aqlValue"`
	Strictness      string `json:"strictness"`
	OriginalLetter  string `json:"originalLetter"`
	EffectiveLetter string `json:"effectiveLetter"`
	SampleSize      int    `json:"sampleSize"`
	AcQty           int    `json:"acQty"`
	ReQty           int    `json:"reQty"`
	ArrowApplied    string `json:"arrowApplied"`
	Explanation     string `json:"explanation"`
}
