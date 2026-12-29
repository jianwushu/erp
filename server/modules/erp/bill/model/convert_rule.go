package model

import (
	"base-admin/pkg/appkit/pgdb"
	"github.com/shopspring/decimal"
)

// BillConvertRule 单据转换规则（bill_convert_rule）。
type BillConvertRule struct {
	pgdb.BaseModel
	RuleCode           string          `gorm:"column:rule_code;size:64;not null" json:"ruleCode"`
	Name               string          `gorm:"column:name;size:80;not null" json:"name"`
	SrcType            string          `gorm:"column:src_type;size:40;not null" json:"srcType"`
	TgtType            string          `gorm:"column:tgt_type;size:40;not null" json:"tgtType"`
	Enabled            bool            `gorm:"column:enabled;not null" json:"enabled"`
	MergePolicy        string          `gorm:"column:merge_policy;size:24;not null" json:"mergePolicy"`
	SplitPolicy        string          `gorm:"column:split_policy;size:24;not null" json:"splitPolicy"`
	OverTolerance      decimal.Decimal `gorm:"column:over_tolerance;type:numeric(7,4);not null" json:"overTolerance"`
	RequireSrcApproved bool            `gorm:"column:require_src_approved;not null" json:"requireSrcApproved"`
	FieldMapping       JSONMap         `gorm:"column:field_mapping;type:jsonb;not null" json:"fieldMapping"`
	Remark             string          `gorm:"column:remark;size:255;not null" json:"remark"`
	Version            int             `gorm:"column:version;not null;default:1" json:"version"`
}

func (BillConvertRule) TableName() string { return "bill_convert_rule" }
