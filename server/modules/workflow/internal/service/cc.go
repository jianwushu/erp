package service

import (
	"context"
	"strings"
	"time"

	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
)

type CCQuery struct {
	httpx.PageQuery
	Keyword string
	IsRead  *bool
}

// CCItem 抄送给当前用户的列表条目。
type CCItem struct {
	ID             uuid.UUID  `json:"id"`
	InstanceID     uuid.UUID  `json:"instanceId"`
	NodeID         string     `json:"nodeId"`
	NodeName       string     `json:"nodeName"`
	UserID         uuid.UUID  `json:"userId"`
	UserName       string     `json:"userName"`
	IsRead         bool       `json:"isRead"`
	ReadAt         *time.Time `json:"readAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	Title          string     `json:"title"`
	Summary        string     `json:"summary"`
	DefinitionCode string     `json:"definitionCode"`
	DefinitionName string     `json:"definitionName"`
	InitiatorName  string     `json:"initiatorName"`
	InstanceStatus string     `json:"instanceStatus"`
}

// ListMyCC 分页查询抄送给当前用户的审批记录。
func (s *Service) ListMyCC(ctx context.Context, q CCQuery) (httpx.PageResult[CCItem], error) {
	ident, ok := auth.FromCtx(ctx)
	if !ok {
		return httpx.PageResult[CCItem]{}, httpx.UnauthorizedKey("appkit.unauthorized")
	}
	offset, limit := q.Normalize()

	db := pgdb.DB(ctx).Table("wf_cc AS c").
		Joins("JOIN wf_instance AS i ON i.id = c.instance_id AND i.deleted_at IS NULL").
		Where("c.user_id = ?", ident.UserID)

	if q.IsRead != nil {
		db = db.Where("c.is_read = ?", *q.IsRead)
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("i.title ILIKE ? OR i.definition_name ILIKE ? OR i.initiator_name ILIKE ?", like, like, like)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[CCItem]{}, err
	}

	var list []CCItem
	err := db.Select(`
		c.id, c.instance_id, c.node_id, c.node_name, c.user_id, c.user_name,
		c.is_read, c.read_at, c.created_at,
		i.title, i.summary, i.definition_code, i.definition_name, i.initiator_name, i.status AS instance_status
	`).Order("c.is_read ASC, c.created_at DESC").Offset(offset).Limit(limit).Scan(&list).Error
	if err != nil {
		return httpx.PageResult[CCItem]{}, err
	}
	if list == nil {
		list = []CCItem{}
	}
	return httpx.PageResult[CCItem]{List: list, Total: total}, nil
}

// MarkCCRead 将指定抄送记录标记为已读。
func (s *Service) MarkCCRead(ctx context.Context, ccID uuid.UUID) error {
	ident, ok := auth.FromCtx(ctx)
	if !ok {
		return httpx.UnauthorizedKey("appkit.unauthorized")
	}
	now := time.Now()
	tx := pgdb.DB(ctx).Model(&model.WfCC{}).
		Where("id = ? AND user_id = ?", ccID, ident.UserID).
		Updates(map[string]any{
			"is_read": true,
			"read_at": now,
		})
	if tx.Error != nil {
		return tx.Error
	}
	if tx.RowsAffected == 0 {
		return httpx.NotFoundKey("workflow.cc_not_found")
	}
	return nil
}
