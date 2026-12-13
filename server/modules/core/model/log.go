package model

import (
	"time"

	"github.com/google/uuid"
)

type SysLoginLog struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	Username  string    `gorm:"size:64;not null" json:"username"`
	IP        string    `gorm:"size:64" json:"ip"`
	UserAgent string    `gorm:"size:500" json:"userAgent"`
	Status    int16     `gorm:"default:1" json:"status"`
	Msg       string    `gorm:"size:255" json:"msg"`
	LoginAt   time.Time `json:"loginAt"`
}

func (SysLoginLog) TableName() string { return "sys_login_log" }

type SysOperLog struct {
	ID        uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	Title     string     `gorm:"size:64;not null" json:"title"`
	OpType    string     `gorm:"size:32" json:"opType"`
	Method    string     `gorm:"size:16" json:"method"`
	Path      string     `gorm:"size:255" json:"path"`
	IP        string     `gorm:"size:64" json:"ip"`
	UserID    *uuid.UUID `gorm:"type:uuid" json:"userId,omitempty"`
	Username  string     `gorm:"size:64" json:"username"`
	ReqBody   string     `gorm:"type:text" json:"reqBody"`
	Status    int16      `gorm:"default:1" json:"status"`
	ErrMsg    string     `gorm:"size:500" json:"errMsg"`
	CostMs    int64      `json:"costMs"`
	CreatedAt time.Time  `json:"createdAt"`
}

func (SysOperLog) TableName() string { return "sys_oper_log" }
