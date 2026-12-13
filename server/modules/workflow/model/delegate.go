package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
)

// WfDelegate 审批代理配置。
type WfDelegate struct {
	pgdb.BaseModel
	DelegatorID   uuid.UUID `gorm:"type:uuid;not null" json:"delegatorId"`
	DelegatorName string    `gorm:"size:64;default:''" json:"delegatorName"`
	DelegateeID   uuid.UUID `gorm:"type:uuid;not null" json:"delegateeId"`
	DelegateeName string    `gorm:"size:64;default:''" json:"delegateeName"`
	BizType       string    `gorm:"size:64;default:''" json:"bizType"` // 空字符串表示全部流程
	StartAt       time.Time `gorm:"not null" json:"startAt"`
	EndAt         time.Time `gorm:"not null" json:"endAt"`
	Status        int16     `gorm:"default:1" json:"status"` // 1启用 0停用
	Remark        string    `gorm:"size:500;default:''" json:"remark"`
}

func (WfDelegate) TableName() string { return "wf_delegate" }
