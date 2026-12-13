package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

// BillCodeRule 单据编码规则（bill_code_rule）。
type BillCodeRule struct {
	pgdb.BaseModel
	BillType    string `gorm:"column:bill_type;size:40;not null" json:"billType"`
	Name        string `gorm:"column:name;size:64;not null" json:"name"`
	Prefix      string `gorm:"column:prefix;size:20;not null" json:"prefix"`
	DateFmt     string `gorm:"column:date_fmt;size:16;not null" json:"dateFmt"`
	SeqLen      int16  `gorm:"column:seq_len;not null" json:"seqLen"`
	ResetPolicy string `gorm:"column:reset_policy;size:16;not null" json:"resetPolicy"`
	AllowGap    bool   `gorm:"column:allow_gap;not null" json:"allowGap"`
	Remark      string `gorm:"column:remark;size:255;not null" json:"remark"`
	Version     int    `gorm:"column:version;not null;default:1" json:"version"`
}

func (BillCodeRule) TableName() string { return "bill_code_rule" }

// BillCodeSeq 单据编码序列（bill_code_seq）。
type BillCodeSeq struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	RuleCode  string    `gorm:"column:rule_code;size:40;not null" json:"ruleCode"`
	ScopeKey  string    `gorm:"column:scope_key;size:64;not null" json:"scopeKey"`
	Seq       int64     `gorm:"column:seq;not null" json:"seq"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null" json:"updatedAt"`
}

func (BillCodeSeq) TableName() string { return "bill_code_seq" }
