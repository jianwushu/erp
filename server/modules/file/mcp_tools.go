package file

import (
	"context"
	"strings"

	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"github.com/google/uuid"
)

func clampFilePage(page, pageSize int) httpx.PageQuery {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 50 {
		pageSize = 50
	}
	return httpx.PageQuery{Page: page, PageSize: pageSize}
}

func (m *Module) registerMCPTools(k *boot.Kernel) {
	type listFilesIn struct {
		Page     int    `json:"page,omitempty" desc:"页码，默认 1"`
		PageSize int    `json:"pageSize,omitempty" desc:"每页条数，最大 50"`
		Keyword  string `json:"keyword,omitempty" desc:"原始文件名关键词"`
		BizType  string `json:"bizType,omitempty" desc:"业务类型筛选（如 mdm_item/mdm_bom/pur_order）"`
		BizID    string `json:"bizId,omitempty" desc:"业务单据 UUID（提供时需同时提供 bizType，按单据精确查询绑定附件）"`
		Tag      string `json:"tag,omitempty" desc:"按 bizId 查询时的附件标签筛选"`
		IsTemp   *bool  `json:"isTemp,omitempty" desc:"是否临时文件筛选"`
	}
	k.Ext.AgentTool.Add(m.Name(), ext.NewTool(
		"file_list",
		"分页查询系统附件与图片元数据列表（仅返回文件名/MIME/大小等元数据，不返回二进制内容，每页最多 50 条）",
		PermFileList,
		ext.RiskRead,
		func(ctx context.Context, in listFilesIn) (any, error) {
			if rawID := strings.TrimSpace(in.BizID); rawID != "" {
				uid, err := uuid.Parse(rawID)
				if err != nil {
					return nil, httpx.BadRequest("bizId 格式无效")
				}
				if strings.TrimSpace(in.BizType) == "" {
					return nil, httpx.BadRequest("按 bizId 查询时必须提供 bizType")
				}
				list, err := m.svc.ListByBiz(ctx, in.BizType, uid, in.Tag)
				if err != nil {
					return nil, err
				}
				if len(list) > 50 {
					list = list[:50]
				}
				return map[string]any{"list": list, "total": len(list)}, nil
			}
			pq := clampFilePage(in.Page, in.PageSize)
			return m.svc.List(ctx, pq, in.Keyword, in.BizType, in.IsTemp)
		},
	))
}
