package types

// ==================== 入参 ====================

// UpdateParamReq 更新业务参数入参。
type UpdateParamReq struct {
	ParamValue string `json:"paramValue"`
	Remark     string `json:"remark"`
}
