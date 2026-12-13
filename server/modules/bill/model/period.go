package model

import (
	"time"

	"github.com/google/uuid"
)

// BillPeriod 会计期间与关账（bill_period）。
type BillPeriod struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	Year        int16      `gorm:"column:year;not null" json:"year"`
	Month       int16      `gorm:"column:month;not null" json:"month"`
	InvStatus   string     `gorm:"column:inv_status;size:16;not null" json:"invStatus"`
	FinStatus   string     `gorm:"column:fin_status;size:16;not null" json:"finStatus"`
	InvClosedAt *time.Time `gorm:"column:inv_closed_at" json:"invClosedAt,omitempty"`
	InvClosedBy *uuid.UUID `gorm:"column:inv_closed_by;type:uuid" json:"invClosedBy,omitempty"`
	FinClosedAt *time.Time `gorm:"column:fin_closed_at" json:"finClosedAt,omitempty"`
	FinClosedBy *uuid.UUID `gorm:"column:fin_closed_by;type:uuid" json:"finClosedBy,omitempty"`
	Remark      string     `gorm:"column:remark;size:255;not null" json:"remark"`
	Version     int        `gorm:"column:version;not null;default:1" json:"version"`
	CreatedBy   *uuid.UUID `gorm:"column:created_by;type:uuid" json:"createdBy,omitempty"`
	CreatedAt   time.Time  `gorm:"column:created_at;not null" json:"createdAt"`
	UpdatedBy   *uuid.UUID `gorm:"column:updated_by;type:uuid" json:"updatedBy,omitempty"`
	UpdatedAt   time.Time  `gorm:"column:updated_at;not null" json:"updatedAt"`
}

func (BillPeriod) TableName() string { return "bill_period" }
