package types

import "github.com/google/uuid"

// ============================================================================
// 入参（Query / Req）
// ============================================================================

type SaveCategoryReq struct {
	CatCode      string     `json:"catCode" binding:"required"`
	CatName      string     `json:"catName" binding:"required"`
	ParentID     *uuid.UUID `json:"parentId"`
	DateFmt      string     `json:"dateFmt"`
	SeqLen       int16      `json:"seqLen"`
	ResetPolicy  string     `json:"resetPolicy"`
	AllowGap     bool       `json:"allowGap"`
	UseGlobalSeq bool       `json:"useGlobalSeq"`
	Sort         int        `json:"sort"`
	Status       string     `json:"status"`
	Remark       string     `json:"remark"`
}
