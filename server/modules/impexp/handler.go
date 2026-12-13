package impexp

import (
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"base-admin/modules/impexp/api"
	"base-admin/pkg/appkit/httpx"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const maxImportUploadBytes = 20 << 20 // 20 MiB

type handler struct {
	svc *Service
}

func newHandler(svc *Service) *handler { return &handler{svc: svc} }

func (h *handler) listProviders(c *gin.Context) {
	httpx.OK(c, h.svc.ListProviders(c.Request.Context()))
}

func (h *handler) downloadTemplate(c *gin.Context) {
	providerKey := c.Param("provider")
	fileName, data, err := h.svc.GenerateTemplate(c.Request.Context(), providerKey)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	writeXLSXStream(c, fileName, data, "")
}

func (h *handler) previewImport(c *gin.Context) {
	providerKey := c.Param("provider")
	fileBytes, origName, err := readUploadedExcel(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}

	opts := api.ImportOpts{
		DryRun:       true,
		Mode:         strings.TrimSpace(c.PostForm("mode")),
		DedupByExtNo: parseBoolFlag(c.PostForm("dedupByExtNo")),
	}
	res, err := h.svc.PreviewImport(c.Request.Context(), providerKey, origName, fileBytes, opts)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *handler) commitImport(c *gin.Context) {
	providerKey := c.Param("provider")

	var (
		fileBytes    []byte
		origName     string
		fileID       *uuid.UUID
		mode         string
		dedupByExtNo bool
		extra        map[string]any
	)

	ct := c.ContentType()
	if strings.HasPrefix(ct, "multipart/form-data") {
		if fh, err := c.FormFile("file"); err == nil && fh != nil {
			data, name, rErr := readFileHeader(fh)
			if rErr != nil {
				httpx.Fail(c, rErr)
				return
			}
			fileBytes = data
			origName = name
		}
		if fidStr := strings.TrimSpace(c.PostForm("fileId")); fidStr != "" {
			id, err := uuid.Parse(fidStr)
			if err != nil {
				httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
				return
			}
			fileID = &id
		}
		mode = strings.TrimSpace(c.PostForm("mode"))
		dedupByExtNo = parseBoolFlag(c.PostForm("dedupByExtNo"))
		if n := strings.TrimSpace(c.PostForm("origName")); n != "" && origName == "" {
			origName = n
		}
	} else {
		var body struct {
			FileID       string         `json:"fileId"`
			OrigName     string         `json:"origName"`
			Mode         string         `json:"mode"`
			DedupByExtNo bool           `json:"dedupByExtNo"`
			Extra        map[string]any `json:"extra"`
		}
		if err := c.ShouldBindJSON(&body); err != nil && err != io.EOF {
			httpx.Fail(c, httpx.BadRequest(err.Error()))
			return
		}
		if strings.TrimSpace(body.FileID) != "" {
			id, err := uuid.Parse(strings.TrimSpace(body.FileID))
			if err != nil {
				httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
				return
			}
			fileID = &id
		}
		origName = strings.TrimSpace(body.OrigName)
		mode = strings.TrimSpace(body.Mode)
		dedupByExtNo = body.DedupByExtNo
		extra = body.Extra
	}

	if qMode := strings.TrimSpace(c.Query("mode")); mode == "" && qMode != "" {
		mode = qMode
	}
	if qDedup := strings.TrimSpace(c.Query("dedupByExtNo")); !dedupByExtNo && qDedup != "" {
		dedupByExtNo = parseBoolFlag(qDedup)
	}

	opts := api.ImportOpts{
		DryRun:       false,
		Mode:         mode,
		DedupByExtNo: dedupByExtNo,
		Extra:        extra,
	}

	res, err := h.svc.CommitImport(c.Request.Context(), providerKey, origName, fileBytes, fileID, opts)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *handler) exportData(c *gin.Context) {
	providerKey := c.Param("provider")
	query := make(map[string]any)
	if c.Request.Body != nil {
		if err := c.ShouldBindJSON(&query); err != nil && err != io.EOF {
			httpx.Fail(c, httpx.BadRequest(err.Error()))
			return
		}
	}
	forceAsync := parseBoolFlag(c.Query("async"))

	res, err := h.svc.Export(c.Request.Context(), providerKey, query, forceAsync)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if res.Async {
		httpx.OK(c, res)
		return
	}

	jobID := ""
	if res.Job != nil {
		jobID = res.Job.ID.String()
	}
	writeXLSXStream(c, res.FileName, res.Data, jobID)
}

func (h *handler) listJobs(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := h.svc.ListJobs(
		c.Request.Context(),
		q,
		strings.TrimSpace(c.Query("jobType")),
		strings.TrimSpace(c.Query("providerKey")),
		strings.TrimSpace(c.Query("status")),
	)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *handler) getJob(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_id"))
		return
	}
	job, err := h.svc.GetJob(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, job)
}

func readUploadedExcel(c *gin.Context) ([]byte, string, error) {
	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		return nil, "", httpx.BadRequestKey("impexp.file_required")
	}
	return readFileHeader(fh)
}

func readFileHeader(fh *multipart.FileHeader) ([]byte, string, error) {
	origName := strings.TrimSpace(fh.Filename)
	if origName == "" {
		origName = "upload.xlsx"
	}
	f, err := fh.Open()
	if err != nil {
		return nil, "", httpx.BadRequestKey("impexp.file_required")
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxImportUploadBytes+1))
	if err != nil {
		return nil, "", httpx.BadRequestKey("impexp.invalid_excel")
	}
	if len(data) == 0 {
		return nil, "", httpx.BadRequestKey("impexp.file_required")
	}
	return data, origName, nil
}

func writeXLSXStream(c *gin.Context, fileName string, data []byte, jobID string) {
	if fileName == "" {
		fileName = "export.xlsx"
	}
	encoded := url.PathEscape(fileName)
	c.Header("Content-Type", xlsxMimeType)
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", fileName, encoded))
	c.Header("X-Content-Type-Options", "nosniff")
	if jobID != "" {
		c.Header("X-Impexp-Job-Id", jobID)
		c.Header("Access-Control-Expose-Headers", "Content-Disposition, X-Impexp-Job-Id")
	} else {
		c.Header("Access-Control-Expose-Headers", "Content-Disposition")
	}
	c.Data(http.StatusOK, xlsxMimeType, data)
}

func parseBoolFlag(v string) bool {
	v = strings.TrimSpace(strings.ToLower(v))
	if v == "1" || v == "true" || v == "yes" || v == "on" {
		return true
	}
	b, _ := strconv.ParseBool(v)
	return b
}
