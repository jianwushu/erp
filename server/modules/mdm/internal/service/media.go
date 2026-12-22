package service

import (
	"context"
	"strings"

	fileapi "base-admin/modules/platform/api"
	"base-admin/pkg/appkit/httpx"
	"github.com/google/uuid"
)

const maxMediaSizeBytes = 20 * 1024 * 1024 // 20MB

// UploadMedia 通过 platform/file 契约上传物料主图/图纸或 BOM 工程图纸，避免前端依赖全局 file:upload 权限。
func (s *Service) UploadMedia(ctx context.Context, bizType string, bizID *uuid.UUID, tag, origName, mimeType string, data []byte) (*fileapi.FileMeta, error) {
	if s.fileSvc == nil {
		return nil, httpx.Internal("文件服务未就绪", nil)
	}
	if len(data) == 0 {
		return nil, httpx.BadRequest("上传文件不能为空")
	}
	if len(data) > maxMediaSizeBytes {
		return nil, httpx.BadRequest("单个图纸/图片大小不能超过 20MB")
	}
	tag = strings.TrimSpace(tag)
	if tag == "" {
		tag = "appearance"
	}
	return s.fileSvc.SaveBytes(ctx, data, fileapi.SaveOpts{
		BizType:  bizType,
		BizID:    bizID,
		Tag:      tag,
		OrigName: origName,
		MimeType: mimeType,
	})
}

// DeleteMedia 按业务归属校验后删除物料或 BOM 图纸，禁止越权删除其他模块文件。
func (s *Service) DeleteMedia(ctx context.Context, allowedBizType string, fileID uuid.UUID) error {
	if s.fileSvc == nil {
		return httpx.Internal("文件服务未就绪", nil)
	}
	_, meta, err := s.fileSvc.ReadBytes(ctx, fileID)
	if err != nil {
		return err
	}
	if meta != nil && meta.BizType != "" && meta.BizType != allowedBizType {
		return httpx.Forbidden("无权删除非本业务域的文件")
	}
	return s.fileSvc.Delete(ctx, fileID)
}
