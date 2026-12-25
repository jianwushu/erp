package api

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// FileMeta 对外暴露的文件元数据。
type FileMeta struct {
	ID            uuid.UUID  `json:"id"`
	BizType       string     `json:"bizType"`
	BizID         *uuid.UUID `json:"bizId,omitempty"`
	Tag           string     `json:"tag"`
	OrigName      string     `json:"origName"`
	MimeType      string     `json:"mimeType"`
	SizeBytes     int64      `json:"sizeBytes"`
	SHA256        string     `json:"sha256"`
	Width         int        `json:"width"`
	Height        int        `json:"height"`
	HasThumb      bool       `json:"hasThumb"`
	IsTemp        bool       `json:"isTemp"`
	ExpiresAt     *time.Time `json:"expiresAt,omitempty"`
	CreatedBy     *uuid.UUID `json:"createdBy,omitempty"`
	CreatedByName string     `json:"createdByName,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedBy     *uuid.UUID `json:"updatedBy,omitempty"`
	UpdatedByName string     `json:"updatedByName,omitempty"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

// SaveOpts 服务端程序化保存文件（如导入导出文件、错误报告）时的选项。
type SaveOpts struct {
	BizType   string
	BizID     *uuid.UUID
	Tag       string
	OrigName  string
	MimeType  string
	IsTemp    bool
	ExpiresAt *time.Time
}

// Service 对其他模块暴露的附件与图片服务契约。
type Service interface {
	SaveBytes(ctx context.Context, data []byte, opts SaveOpts) (*FileMeta, error)
	ReadBytes(ctx context.Context, id uuid.UUID) ([]byte, *FileMeta, error)
	Bind(ctx context.Context, bizType string, bizID uuid.UUID, fileIDs []uuid.UUID) error
	ListByBiz(ctx context.Context, bizType string, bizID uuid.UUID, tag string) ([]FileMeta, error)
	Delete(ctx context.Context, id uuid.UUID) error
}
