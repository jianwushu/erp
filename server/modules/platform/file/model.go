package file

import (
	"time"

	fileapi "base-admin/modules/platform/api"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
)

// FileObject 附件对象持久化模型（不含 tenant_id，注册 tenant 模块时由 GORM 全局回调透明隔离）。
type FileObject struct {
	pgdb.BaseModel
	BizType    string     `gorm:"size:64;not null;default:''" json:"bizType"`
	BizID      *uuid.UUID `gorm:"type:uuid" json:"bizId,omitempty"`
	Tag        string     `gorm:"size:64;not null;default:''" json:"tag"`
	OrigName   string     `gorm:"size:255;not null" json:"origName"`
	StorageKey string     `gorm:"size:500;not null" json:"storageKey"`
	MimeType   string     `gorm:"size:128;not null;default:'application/octet-stream'" json:"mimeType"`
	SizeBytes  int64      `gorm:"not null;default:0" json:"sizeBytes"`
	SHA256     string     `gorm:"column:sha256;size:64;not null;default:''" json:"sha256"`
	Width      int        `gorm:"not null;default:0" json:"width"`
	Height     int        `gorm:"not null;default:0" json:"height"`
	ThumbKey   string     `gorm:"size:500;not null;default:''" json:"thumbKey"`
	// 不声明 gorm default:true，避免 GORM Create 时跳过 false 零值而落库为数据库默认值 true。
	IsTemp     bool       `gorm:"not null" json:"isTemp"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
}

func (FileObject) TableName() string { return "file_object" }

// ToMeta 转换为对外暴露的文件元数据 DTO。
func (o *FileObject) ToMeta() fileapi.FileMeta {
	return fileapi.FileMeta{
		ID:        o.ID,
		BizType:   o.BizType,
		BizID:     o.BizID,
		Tag:       o.Tag,
		OrigName:  o.OrigName,
		MimeType:  o.MimeType,
		SizeBytes: o.SizeBytes,
		SHA256:    o.SHA256,
		Width:     o.Width,
		Height:    o.Height,
		HasThumb:  o.ThumbKey != "",
		IsTemp:    o.IsTemp,
		ExpiresAt: o.ExpiresAt,
		CreatedBy: o.CreatedBy,
		CreatedAt: o.CreatedAt,
		UpdatedBy: o.UpdatedBy,
		UpdatedAt: o.UpdatedAt,
	}
}
