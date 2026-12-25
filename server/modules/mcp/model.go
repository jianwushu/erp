package mcp

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

// StringList 用于 jsonb 字符串数组字段（如 allowed_tools / allowed_perms）。
type StringList []string

func (s StringList) Value() (driver.Value, error) {
	if s == nil {
		return "[]", nil
	}
	b, err := json.Marshal(s)
	return string(b), err
}

func (s *StringList) Scan(src any) error {
	if src == nil {
		*s = nil
		return nil
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return errors.New("unsupported StringList scan type")
	}
	if len(raw) == 0 {
		*s = nil
		return nil
	}
	return json.Unmarshal(raw, s)
}

// McpToken 外部 Agent 访问令牌（PAT），严禁出现 tenant_id。
type McpToken struct {
	pgdb.BaseModel
	UserID         uuid.UUID  `gorm:"type:uuid;not null" json:"userId"`
	Name           string     `gorm:"size:64;not null" json:"name"`
	TokenPrefix    string     `gorm:"size:24;not null" json:"tokenPrefix"`
	TokenHash      string     `gorm:"size:64;not null" json:"-"`
	AllowWrite     bool       `gorm:"not null;default:false" json:"allowWrite"`
	MaxSensitivity string     `gorm:"size:4;not null;default:'S1'" json:"maxSensitivity"`
	AllowedTools   StringList `gorm:"type:jsonb;not null;default:'[]'" json:"allowedTools"`
	AllowedPerms   StringList `gorm:"type:jsonb;not null;default:'[]'" json:"allowedPerms"`
	ExpiresAt      *time.Time `json:"expiresAt,omitempty"`
	LastUsedAt     *time.Time `json:"lastUsedAt,omitempty"`
	Status         int16      `gorm:"not null;default:1" json:"status"`
	Remark         string     `gorm:"size:255;not null;default:''" json:"remark"`
	CreatedByName  string     `gorm:"-" json:"createdByName,omitempty"`
	UpdatedByName  string     `gorm:"-" json:"updatedByName,omitempty"`
}

func (McpToken) TableName() string { return "mcp_token" }
