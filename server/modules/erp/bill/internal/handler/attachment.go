package handler

import (
	"time"

	"base-admin/pkg/appkit/httpx"
)

const maxAttachmentUploadBytes = 25 * 1024 * 1024 // 上限 25MB，最终仍由 platform/file SecurityPolicy 校验

func parseAttachmentDate(raw string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02", time.RFC3339} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t, nil
		}
	}
	return time.Time{}, httpx.BadRequest("日期格式应为 YYYY-MM-DD")
}
