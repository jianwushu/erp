package notice

import "base-admin/pkg/appkit/pgdb"

type NoticeItem struct {
	pgdb.BaseModel
	Title         string `gorm:"size:128;not null" json:"title"`
	Type          string `gorm:"size:32;default:notice" json:"type"`
	Content       string `gorm:"type:text" json:"content"`
	Status        int16  `gorm:"default:1" json:"status"`
	Version       int    `gorm:"default:1" json:"version"`
	CreatedByName string `gorm:"-" json:"createdByName,omitempty"`
	UpdatedByName string `gorm:"-" json:"updatedByName,omitempty"`
}

func (NoticeItem) TableName() string { return "notice_item" }
