package types

// ==================== 入参 ====================

// UpdateCodeRuleReq 更新单据编码规则入参。
type UpdateCodeRuleReq struct {
	Name        string `json:"name"`
	Prefix      string `json:"prefix"`
	DateFmt     string `json:"dateFmt"`
	SeqLen      int16  `json:"seqLen"`
	ResetPolicy string `json:"resetPolicy"`
	AllowGap    bool   `json:"allowGap"`
	Remark      string `json:"remark"`
	Version     int    `json:"version"`
}

// PreviewCodeRuleReq 预览单据编码样例入参。
type PreviewCodeRuleReq struct {
	Prefix  string `json:"prefix"`
	DateFmt string `json:"dateFmt"`
	SeqLen  int16  `json:"seqLen"`
}
