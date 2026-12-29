package file

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	coreapi "base-admin/modules/core/api"
	fileapi "base-admin/modules/platform/api"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/log"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// 编译期契约校验：确保 Service 完整实现对外暴露的 api.Service。
var _ fileapi.Service = (*Service)(nil)

// Service 附件与图片核心服务。
type Service struct {
	driver        StorageDriver
	policy        *SecurityPolicy
	maxThumbWidth int
	userDir       coreapi.UserDirectory
}

func newService(driver StorageDriver, policy *SecurityPolicy) *Service {
	return &Service{
		driver:        driver,
		policy:        policy,
		maxThumbWidth: maxThumbWidthPx,
	}
}

// MaxSizeBytes 返回单文件最大允许字节数，供 HTTP handler 做流读取上限。
func (s *Service) MaxSizeBytes() int64 {
	return s.policy.maxSizeBytes
}

// SaveBytes 服务端程序化保存文件（实现 file/api.Service）。
func (s *Service) SaveBytes(ctx context.Context, data []byte, opts fileapi.SaveOpts) (*fileapi.FileMeta, error) {
	origName := sanitizeFilename(opts.OrigName)
	if origName == "" {
		return nil, httpx.BadRequestKey("file.file_required")
	}

	mimeType, sha256Hex, err := s.policy.Validate(origName, data, opts.MimeType)
	if err != nil {
		return nil, err
	}

	id := pgdb.NewID()
	ext := strings.ToLower(filepath.Ext(origName))
	now := time.Now().UTC()
	prefix := fmt.Sprintf("%04d/%02d", now.Year(), now.Month())
	storageKey := fmt.Sprintf("%s/%s%s", prefix, id.String(), ext)

	var (
		width    int
		height   int
		thumbKey string
	)
	if mimeType == "image/jpeg" || mimeType == "image/png" {
		w, h, thumbBytes, thumbExt, thumbErr := InspectAndThumb(data, mimeType, s.maxThumbWidth)
		if thumbErr != nil {
			log.FromCtx(ctx).Warn("file: inspect or generate thumbnail failed",
				zap.String("origName", origName), zap.Error(thumbErr))
		} else {
			width = w
			height = h
			if len(thumbBytes) > 0 {
				thumbKey = fmt.Sprintf("%s/%s_thumb%s", prefix, id.String(), thumbExt)
				if err := s.driver.Put(ctx, thumbKey, thumbBytes, mimeType); err != nil {
					log.FromCtx(ctx).Warn("file: store thumbnail failed",
						zap.String("thumbKey", thumbKey), zap.Error(err))
					thumbKey = ""
				}
			}
		}
	}

	if err := s.driver.Put(ctx, storageKey, data, mimeType); err != nil {
		if thumbKey != "" {
			_ = s.driver.Delete(ctx, thumbKey)
		}
		return nil, httpx.InternalKey("file.storage_error", err)
	}

	obj := &FileObject{
		BaseModel:  pgdb.BaseModel{ID: id},
		BizType:    strings.TrimSpace(opts.BizType),
		BizID:      opts.BizID,
		Tag:        strings.TrimSpace(opts.Tag),
		OrigName:   origName,
		StorageKey: storageKey,
		MimeType:   mimeType,
		SizeBytes:  int64(len(data)),
		SHA256:     sha256Hex,
		Width:      width,
		Height:     height,
		ThumbKey:   thumbKey,
		IsTemp:     opts.IsTemp,
		ExpiresAt:  opts.ExpiresAt,
	}

	if err := pgdb.DB(ctx).Create(obj).Error; err != nil {
		_ = s.driver.Delete(ctx, storageKey)
		if thumbKey != "" {
			_ = s.driver.Delete(ctx, thumbKey)
		}
		return nil, err
	}

	meta := obj.ToMeta()
	return &meta, nil
}

// Upload 处理前端上传的附件；未绑定 bizID 时默认标记为临时文件。
func (s *Service) Upload(ctx context.Context, origName, declaredMime string, data []byte, bizType string, bizID *uuid.UUID, tag string) (*fileapi.FileMeta, error) {
	isTemp := bizID == nil || strings.TrimSpace(bizType) == ""
	return s.SaveBytes(ctx, data, fileapi.SaveOpts{
		BizType:  bizType,
		BizID:    bizID,
		Tag:      tag,
		OrigName: origName,
		MimeType: declaredMime,
		IsTemp:   isTemp,
	})
}

// ReadBytes 按 ID 读取文件字节内容与元数据（实现 file/api.Service）。
func (s *Service) ReadBytes(ctx context.Context, id uuid.UUID) ([]byte, *fileapi.FileMeta, error) {
	obj, err := s.findByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	data, err := s.driver.Get(ctx, obj.StorageKey)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, httpx.NotFoundKey("file.not_found")
		}
		return nil, nil, httpx.InternalKey("file.storage_error", err)
	}
	meta := obj.ToMeta()
	return data, &meta, nil
}

// GetContent 获取原文件内容与元数据。
func (s *Service) GetContent(ctx context.Context, id uuid.UUID) ([]byte, *fileapi.FileMeta, error) {
	return s.ReadBytes(ctx, id)
}

// GetThumb 获取图片缩略图；无缩略图或缩略图缺失时回退原图。
func (s *Service) GetThumb(ctx context.Context, id uuid.UUID) ([]byte, *fileapi.FileMeta, error) {
	obj, err := s.findByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if obj.ThumbKey != "" {
		if data, err := s.driver.Get(ctx, obj.ThumbKey); err == nil {
			meta := obj.ToMeta()
			return data, &meta, nil
		}
	}
	data, err := s.driver.Get(ctx, obj.StorageKey)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, httpx.NotFoundKey("file.not_found")
		}
		return nil, nil, httpx.InternalKey("file.storage_error", err)
	}
	meta := obj.ToMeta()
	return data, &meta, nil
}

// Bind 将临时附件绑定到业务对象并清除临时与过期标记（实现 file/api.Service）。
// 仅允许绑定临时文件、未归属文件或已归属同一业务对象的文件，防止越权覆盖其他业务单据的文件归属。
func (s *Service) Bind(ctx context.Context, bizType string, bizID uuid.UUID, fileIDs []uuid.UUID) error {
	if len(fileIDs) == 0 {
		return nil
	}
	bt := strings.TrimSpace(bizType)
	return pgdb.DB(ctx).Model(&FileObject{}).
		Where("id IN ? AND (is_temp = true OR biz_type = '' OR (biz_type = ? AND biz_id = ?))", fileIDs, bt, bizID).
		Updates(map[string]any{
			"biz_type":   bt,
			"biz_id":     bizID,
			"is_temp":    false,
			"expires_at": nil,
		}).Error
}

// ListByBiz 查询指定业务对象关联的附件列表（实现 file/api.Service）。
func (s *Service) ListByBiz(ctx context.Context, bizType string, bizID uuid.UUID, tag string) ([]fileapi.FileMeta, error) {
	db := pgdb.DB(ctx).Model(&FileObject{}).
		Where("biz_type = ? AND biz_id = ?", strings.TrimSpace(bizType), bizID)
	if t := strings.TrimSpace(tag); t != "" {
		db = db.Where("tag = ?", t)
	}
	var rows []FileObject
	if err := db.Order("created_at ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]fileapi.FileMeta, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].ToMeta())
	}
	return out, nil
}

// List 分页查询附件列表，支持按文件名关键字、业务类型、是否临时筛选。
func (s *Service) List(ctx context.Context, q httpx.PageQuery, keyword, bizType string, isTemp *bool) (httpx.PageResult[fileapi.FileMeta], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&FileObject{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		db = db.Where("orig_name ILIKE ?", "%"+kw+"%")
	}
	if bt := strings.TrimSpace(bizType); bt != "" {
		db = db.Where("biz_type = ?", bt)
	}
	if isTemp != nil {
		db = db.Where("is_temp = ?", *isTemp)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[fileapi.FileMeta]{}, err
	}
	var rows []FileObject
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return httpx.PageResult[fileapi.FileMeta]{}, err
	}
	list := make([]fileapi.FileMeta, 0, len(rows))
	for i := range rows {
		list = append(list, rows[i].ToMeta())
	}
	s.fillAuditNames(ctx, list)
	return httpx.PageResult[fileapi.FileMeta]{List: list, Total: total}, nil
}

// fillAuditNames 回填附件列表的创建人 / 更新人显示名。
func (s *Service) fillAuditNames(ctx context.Context, list []fileapi.FileMeta) {
	if s.userDir == nil || len(list) == 0 {
		return
	}
	ids := make([]uuid.UUID, 0, len(list)*2)
	for i := range list {
		if list[i].CreatedBy != nil {
			ids = append(ids, *list[i].CreatedBy)
		}
		if list[i].UpdatedBy != nil {
			ids = append(ids, *list[i].UpdatedBy)
		}
	}
	names, err := s.userDir.UserNames(ctx, ids)
	if err != nil {
		return
	}
	for i := range list {
		if list[i].CreatedBy != nil {
			list[i].CreatedByName = names[*list[i].CreatedBy]
		}
		if list[i].UpdatedBy != nil {
			list[i].UpdatedByName = names[*list[i].UpdatedBy]
		}
	}
}

// Delete 软删除附件记录并尽力清理底层存储对象（实现 file/api.Service）。
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	obj, err := s.findByID(ctx, id)
	if err != nil {
		return err
	}
	if err := pgdb.DB(ctx).Where("id = ?", id).Delete(&FileObject{}).Error; err != nil {
		return err
	}
	s.removeStorageFiles(ctx, obj)
	return nil
}

// CleanupExpired 清理当前租户下超过 24 小时未绑定的临时文件以及已过期的文件。
func (s *Service) CleanupExpired(ctx context.Context) error {
	now := time.Now().UTC()
	tempCutoff := now.Add(-24 * time.Hour)
	const batchSize = 500

	for {
		var rows []FileObject
		err := pgdb.DB(ctx).
			Where("(is_temp = ? AND created_at < ?) OR (expires_at IS NOT NULL AND expires_at < ?)",
				true, tempCutoff, now).
			Limit(batchSize).
			Find(&rows).Error
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}

		ids := make([]uuid.UUID, 0, len(rows))
		for i := range rows {
			s.removeStorageFiles(ctx, &rows[i])
			ids = append(ids, rows[i].ID)
		}
		if err := pgdb.DB(ctx).Where("id IN ?", ids).Delete(&FileObject{}).Error; err != nil {
			return err
		}
		if len(rows) < batchSize {
			return nil
		}
	}
}

func (s *Service) findByID(ctx context.Context, id uuid.UUID) (*FileObject, error) {
	var obj FileObject
	err := pgdb.DB(ctx).Where("id = ?", id).First(&obj).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("file.not_found")
		}
		return nil, err
	}
	return &obj, nil
}

func (s *Service) removeStorageFiles(ctx context.Context, obj *FileObject) {
	if obj.StorageKey != "" {
		if err := s.driver.Delete(ctx, obj.StorageKey); err != nil {
			log.FromCtx(ctx).Warn("file: delete storage object failed",
				zap.String("key", obj.StorageKey), zap.Error(err))
		}
	}
	if obj.ThumbKey != "" {
		if err := s.driver.Delete(ctx, obj.ThumbKey); err != nil {
			log.FromCtx(ctx).Warn("file: delete thumb object failed",
				zap.String("key", obj.ThumbKey), zap.Error(err))
		}
	}
}
