package types

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 入参 ====================

type SaveMesConfigReq struct {
	Name           string            `json:"name"`
	EndpointURL    string            `json:"endpointUrl" binding:"required"`
	HTTPMethod     string            `json:"httpMethod"`
	AuthType       string            `json:"authType"`
	AuthHeader     string            `json:"authHeader"`
	AuthToken      string            `json:"authToken"`
	ClearAuthToken bool              `json:"clearAuthToken"`
	AuthUsername   string            `json:"authUsername"`
	CustomHeaders  map[string]string `json:"customHeaders"`
	TimeoutSeconds int               `json:"timeoutSeconds"`
	Enabled        bool              `json:"enabled"`
	Remark         string            `json:"remark"`
}

type MesPushOrderQuery struct {
	BillNo      string
	ItemID      string
	PlanTrackNo string
	PushStatus  string // unpushed | success | failed
	Page        int
	PageSize    int
}

type MesPushLogQuery struct {
	OrderBillNo string
	Status      string
	Page        int
	PageSize    int
}

type BatchPushMesReq struct {
	OrderIDs []uuid.UUID `json:"orderIds" binding:"required"`
}

// ==================== 出参 ====================

type MesConfigView struct {
	ID             *uuid.UUID        `json:"id,omitempty"`
	Configured     bool              `json:"configured"`
	Name           string            `json:"name"`
	EndpointURL    string            `json:"endpointUrl"`
	HTTPMethod     string            `json:"httpMethod"`
	AuthType       string            `json:"authType"`
	AuthHeader     string            `json:"authHeader"`
	AuthUsername   string            `json:"authUsername"`
	HasAuthToken   bool              `json:"hasAuthToken"`
	CustomHeaders  map[string]string `json:"customHeaders"`
	TimeoutSeconds int               `json:"timeoutSeconds"`
	Enabled        bool              `json:"enabled"`
	Remark         string            `json:"remark"`
	UpdatedAt      *time.Time        `json:"updatedAt,omitempty"`
}

type MesPushOrderView struct {
	ID             uuid.UUID       `json:"id"`
	BillNo         string          `json:"billNo"`
	BillDate       time.Time       `json:"billDate"`
	ItemID         uuid.UUID       `json:"itemId"`
	ItemCode       string          `json:"itemCode,omitempty"`
	ItemName       string          `json:"itemName,omitempty"`
	Spec           string          `json:"spec,omitempty"`
	Model          string          `json:"model,omitempty"`
	UnitName       string          `json:"unitName,omitempty"`
	BomVersion     string          `json:"bomVersion"`
	PlanQty        decimal.Decimal `json:"planQty"`
	CompletedQty   decimal.Decimal `json:"completedQty"`
	PlanStartDate  *time.Time      `json:"planStartDate,omitempty"`
	PlanEndDate    *time.Time      `json:"planEndDate,omitempty"`
	PlanTrackNo    string          `json:"planTrackNo"`
	TargetWhName   string          `json:"targetWhName,omitempty"`
	Priority       int             `json:"priority"`
	MfgStatus      string          `json:"mfgStatus"`
	ReleasedAt     *time.Time      `json:"releasedAt,omitempty"`
	Remark         string          `json:"remark"`
	PushCount      int             `json:"pushCount"`
	LastPushStatus string          `json:"lastPushStatus"` // "" | "success" | "failed"
	LastPushAt     *time.Time      `json:"lastPushAt,omitempty"`
	LastPushError  string          `json:"lastPushError,omitempty"`
}

type MesPushBomPayload struct {
	LineNo      int             `json:"lineNo"`
	ChildItemID uuid.UUID       `json:"childItemId"`
	ItemCode    string          `json:"itemCode"`
	ItemName    string          `json:"itemName"`
	Spec        string          `json:"spec,omitempty"`
	Model       string          `json:"model"`
	UnitName    string          `json:"unitName,omitempty"`
	QtyPer      decimal.Decimal `json:"qtyPer"`
	ScrapRate   decimal.Decimal `json:"scrapRate"`
	RequiredQty decimal.Decimal `json:"requiredQty"`
	ReservedQty decimal.Decimal `json:"reservedQty"`
	IssueWhName string          `json:"issueWhName,omitempty"`
	IsKey       bool            `json:"isKey"`
	Remark      string          `json:"remark,omitempty"`
}

type MesWorkOrderPayload struct {
	OrderID       uuid.UUID           `json:"orderId"`
	BillNo        string              `json:"billNo"`
	BillDate      string              `json:"billDate"`
	ItemID        uuid.UUID           `json:"itemId"`
	ItemCode      string              `json:"itemCode"`
	ItemName      string              `json:"itemName"`
	Spec          string              `json:"spec,omitempty"`
	Model         string              `json:"model"`
	UnitName      string              `json:"unitName,omitempty"`
	BomVersion    string              `json:"bomVersion,omitempty"`
	PlanQty       decimal.Decimal     `json:"planQty"`
	PlanStartDate string              `json:"planStartDate,omitempty"`
	PlanEndDate   string              `json:"planEndDate,omitempty"`
	PlanTrackNo   string              `json:"planTrackNo,omitempty"`
	TargetWhName  string              `json:"targetWhName,omitempty"`
	Priority      int                 `json:"priority"`
	MfgStatus     string              `json:"mfgStatus"`
	ReleasedAt    string              `json:"releasedAt,omitempty"`
	Remark        string              `json:"remark,omitempty"`
	PushedAt      string              `json:"pushedAt"`
	Boms          []MesPushBomPayload `json:"boms"`
}

type MesPushLogView struct {
	ID             uuid.UUID       `json:"id"`
	OrderID        uuid.UUID       `json:"orderId"`
	OrderBillNo    string          `json:"orderBillNo"`
	ItemID         uuid.UUID       `json:"itemId"`
	ItemCode       string          `json:"itemCode"`
	ItemName       string          `json:"itemName"`
	PlanQty        decimal.Decimal `json:"planQty"`
	EndpointURL    string          `json:"endpointUrl"`
	HTTPMethod     string          `json:"httpMethod"`
	RequestPayload string          `json:"requestPayload"`
	ResponseStatus int             `json:"responseStatus"`
	ResponseBody   string          `json:"responseBody"`
	Status         string          `json:"status"`
	ErrorMessage   string          `json:"errorMessage"`
	DurationMs     int64           `json:"durationMs"`
	PushedBy       *uuid.UUID      `json:"pushedBy,omitempty"`
	PushedAt       time.Time       `json:"pushedAt"`
	CreatedAt      time.Time       `json:"createdAt"`
	PushedByName   string          `json:"pushedByName,omitempty"`
}

type BatchPushMesItemResult struct {
	OrderID      uuid.UUID       `json:"orderId"`
	OrderBillNo  string          `json:"orderBillNo,omitempty"`
	Status       string          `json:"status"`
	ErrorMessage string          `json:"errorMessage,omitempty"`
	Log          *MesPushLogView `json:"log,omitempty"`
}

type BatchPushMesResp struct {
	Total        int                      `json:"total"`
	SuccessCount int                      `json:"successCount"`
	FailCount    int                      `json:"failCount"`
	Results      []BatchPushMesItemResult `json:"results"`
}
