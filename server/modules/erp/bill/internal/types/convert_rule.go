package types

import "github.com/shopspring/decimal"

// ==================== 入参 ====================

// UpsertConvertRuleReq 创建或更新单据转换规则入参。
type UpsertConvertRuleReq struct {
	RuleCode           string          `json:"ruleCode"`
	Name               string          `json:"name"`
	SrcType            string          `json:"srcType"`
	TgtType            string          `json:"tgtType"`
	Enabled            bool            `json:"enabled"`
	MergePolicy        string          `json:"mergePolicy"`
	SplitPolicy        string          `json:"splitPolicy"`
	OverTolerance      decimal.Decimal `json:"overTolerance"`
	RequireSrcApproved *bool           `json:"requireSrcApproved"`
	FieldMapping       map[string]any  `json:"fieldMapping"`
	Remark             string          `json:"remark"`
	Version            int             `json:"version"`
}
