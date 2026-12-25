package notice

import (
	"context"
	"strings"

	"base-admin/modules/core/internal/service"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
)

type Service struct{}

func newService() *Service { return &Service{} }

func (s *Service) List(ctx context.Context, q httpx.PageQuery, keyword, typ string, status *int16) (httpx.PageResult[NoticeItem], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&NoticeItem{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		db = db.Where("title ILIKE ?", "%"+kw+"%")
	}
	if typ != "" {
		db = db.Where("type = ?", typ)
	}
	if status != nil {
		db = db.Where("status = ?", *status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[NoticeItem]{}, err
	}
	var list []NoticeItem
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[NoticeItem]{}, err
	}
	if len(list) > 0 {
		ids := make([]*uuid.UUID, 0, len(list)*2)
		for i := range list {
			ids = append(ids, list[i].CreatedBy, list[i].UpdatedBy)
		}
		names := service.ResolveUserNames(ctx, ids...)
		for i := range list {
			list[i].CreatedByName = service.AuditName(names, list[i].CreatedBy)
			list[i].UpdatedByName = service.AuditName(names, list[i].UpdatedBy)
		}
	}
	return httpx.PageResult[NoticeItem]{List: list, Total: total}, nil
}

func (s *Service) Latest(ctx context.Context, limit int) ([]NoticeItem, error) {
	if limit <= 0 || limit > 20 {
		limit = 5
	}
	var list []NoticeItem
	err := pgdb.DB(ctx).Where("status = 1").Order("created_at DESC").Limit(limit).Find(&list).Error
	return list, err
}

func (s *Service) Create(ctx context.Context, item *NoticeItem) error {
	if item.Type == "" {
		item.Type = "notice"
	}
	item.Version = 1
	return pgdb.DB(ctx).Create(item).Error
}

func (s *Service) Update(ctx context.Context, id uuid.UUID, item *NoticeItem) error {
	tx := pgdb.DB(ctx).Model(&NoticeItem{}).
		Where("id = ? AND version = ?", id, item.Version).
		Updates(map[string]any{
			"title":   item.Title,
			"type":    item.Type,
			"content": item.Content,
			"status":  item.Status,
			"version": item.Version + 1,
		})
	if tx.Error != nil {
		return tx.Error
	}
	if tx.RowsAffected == 0 {
		return httpx.ConflictKey("notice.conflict")
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	return pgdb.DB(ctx).Where("id = ?", id).Delete(&NoticeItem{}).Error
}
