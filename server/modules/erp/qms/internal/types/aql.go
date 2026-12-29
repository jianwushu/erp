package types

// ==================== 入参 ====================

// AQLCalcReq GB/T 2828.1 抽样方案计算请求。
type AQLCalcReq struct {
	LotQty          int    `json:"lotQty" form:"lotQty"`
	InspectionLevel string `json:"inspectionLevel" form:"inspectionLevel"`
	AqlValue        string `json:"aqlValue" form:"aqlValue"`
	Strictness      string `json:"strictness" form:"strictness"`
}

// ==================== 出参 ====================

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
