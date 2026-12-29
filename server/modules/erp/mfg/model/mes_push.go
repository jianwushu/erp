package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// StringMap JSONB 键值映射（用于自定义 HTTP 请求头）。
type StringMap map[string]string

func (m StringMap) Value() (driver.Value, error) {
	if m == nil {
		return "{}", nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (m *StringMap) Scan(value any) error {
	if value == nil {
		*m = StringMap{}
		return nil
	}
	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return fmt.Errorf("StringMap: unsupported type %T", value)
	}
	if len(bytes) == 0 {
		*m = StringMap{}
		return nil
	}
	var out map[string]string
	if err := json.Unmarshal(bytes, &out); err != nil {
		return err
	}
	if out == nil {
		out = map[string]string{}
	}
	*m = out
	return nil
}

// MfgMesConfig MES 工单推送接口配置（mfg_mes_config）。
type MfgMesConfig struct {
	pgdb.BaseModel
	Name           string    `gorm:"type:varchar(128);not null;default:'默认MES接口'" json:"name"`
	EndpointURL    string    `gorm:"type:varchar(512);not null;default:''" json:"endpointUrl"`
	HTTPMethod     string    `gorm:"type:varchar(16);not null;default:'POST'" json:"httpMethod"`
	AuthType       string    `gorm:"type:varchar(24);not null;default:'none'" json:"authType"`
	AuthHeader     string    `gorm:"type:varchar(128);not null;default:'Authorization'" json:"authHeader"`
	AuthToken      string    `gorm:"type:text;not null;default:''" json:"-"`
	AuthUsername   string    `gorm:"type:varchar(128);not null;default:''" json:"authUsername"`
	CustomHeaders  StringMap `gorm:"type:jsonb;not null;default:'{}'" json:"customHeaders"`
	TimeoutSeconds int       `gorm:"not null;default:15" json:"timeoutSeconds"`
	Enabled        bool      `gorm:"not null;default:true" json:"enabled"`
	Remark         string    `gorm:"type:text;not null;default:''" json:"remark"`
}

func (MfgMesConfig) TableName() string { return "mfg_mes_config" }

// MfgMesPushLog 工单下推 MES 接口调用日志（mfg_mes_push_log）。
type MfgMesPushLog struct {
	ID             uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	OrderID        uuid.UUID       `gorm:"type:uuid;not null;index" json:"orderId"`
	OrderBillNo    string          `gorm:"type:varchar(64);not null;default:''" json:"orderBillNo"`
	ItemID         uuid.UUID       `gorm:"type:uuid;not null" json:"itemId"`
	ItemCode       string          `gorm:"type:varchar(64);not null;default:''" json:"itemCode"`
	ItemName       string          `gorm:"type:varchar(255);not null;default:''" json:"itemName"`
	PlanQty        decimal.Decimal `gorm:"type:numeric(20,6);not null;default:0" json:"planQty"`
	EndpointURL    string          `gorm:"type:varchar(512);not null;default:''" json:"endpointUrl"`
	HTTPMethod     string          `gorm:"type:varchar(16);not null;default:'POST'" json:"httpMethod"`
	RequestPayload string          `gorm:"type:text;not null;default:''" json:"requestPayload"`
	ResponseStatus int             `gorm:"not null;default:0" json:"responseStatus"`
	ResponseBody   string          `gorm:"type:text;not null;default:''" json:"responseBody"`
	Status         string          `gorm:"type:varchar(16);not null;default:'failed'" json:"status"`
	ErrorMessage   string          `gorm:"type:text;not null;default:''" json:"errorMessage"`
	DurationMs     int64           `gorm:"not null;default:0" json:"durationMs"`
	PushedBy       *uuid.UUID      `gorm:"type:uuid" json:"pushedBy,omitempty"`
	PushedAt       time.Time       `gorm:"not null" json:"pushedAt"`
	CreatedAt      time.Time       `gorm:"not null" json:"createdAt"`
}

func (MfgMesPushLog) TableName() string { return "mfg_mes_push_log" }

func (m *MfgMesPushLog) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	if m.PushedAt.IsZero() {
		m.PushedAt = time.Now()
	}
	return nil
}
