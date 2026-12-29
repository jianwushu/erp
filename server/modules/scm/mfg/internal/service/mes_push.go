package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"base-admin/modules/scm/mfg/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/auditmeta"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const (
	mesPushStatusSuccess = "success"
	mesPushStatusFailed  = "failed"
	mesMaxResponseBytes  = 64 * 1024
)

// ============================================================================
// MES 接口配置 DTO & CRUD
// ============================================================================

type MesConfigView struct {
	ID             *uuid.UUID        `json:"id,omitempty"`
	Configured     bool              `json:"configured"`
	Name           string            `json:"name"`
	EndpointURL    string            `json:"endpointUrl"`
	HTTPMethod     string            `json:"httpMethod"`
	AuthType       string            `json:"authType"`
	AuthHeader     string            `json:"authHeader"`
	AuthUsername   string            `json:"authUsername"`
	HasAuthToken   bool              `json:"hasAuthToken"`
	CustomHeaders  map[string]string `json:"customHeaders"`
	TimeoutSeconds int               `json:"timeoutSeconds"`
	Enabled        bool              `json:"enabled"`
	Remark         string            `json:"remark"`
	UpdatedAt      *time.Time        `json:"updatedAt,omitempty"`
}

type SaveMesConfigReq struct {
	Name           string            `json:"name"`
	EndpointURL    string            `json:"endpointUrl" binding:"required"`
	HTTPMethod     string            `json:"httpMethod"`
	AuthType       string            `json:"authType"`
	AuthHeader     string            `json:"authHeader"`
	AuthToken      string            `json:"authToken"`
	ClearAuthToken bool              `json:"clearAuthToken"`
	AuthUsername   string            `json:"authUsername"`
	CustomHeaders  map[string]string `json:"customHeaders"`
	TimeoutSeconds int               `json:"timeoutSeconds"`
	Enabled        bool              `json:"enabled"`
	Remark         string            `json:"remark"`
}

func defaultMesConfigView() MesConfigView {
	return MesConfigView{
		Configured:     false,
		Name:           "默认MES接口",
		EndpointURL:    "",
		HTTPMethod:     http.MethodPost,
		AuthType:       "none",
		AuthHeader:     "Authorization",
		AuthUsername:   "",
		HasAuthToken:   false,
		CustomHeaders:  map[string]string{},
		TimeoutSeconds: 15,
		Enabled:        true,
		Remark:         "",
	}
}

func toMesConfigView(cfg model.MfgMesConfig) MesConfigView {
	headers := map[string]string{}
	for k, v := range cfg.CustomHeaders {
		headers[k] = v
	}
	id := cfg.ID
	updatedAt := cfg.UpdatedAt
	return MesConfigView{
		ID:             &id,
		Configured:     strings.TrimSpace(cfg.EndpointURL) != "",
		Name:           cfg.Name,
		EndpointURL:    cfg.EndpointURL,
		HTTPMethod:     cfg.HTTPMethod,
		AuthType:       cfg.AuthType,
		AuthHeader:     cfg.AuthHeader,
		AuthUsername:   cfg.AuthUsername,
		HasAuthToken:   cfg.AuthToken != "",
		CustomHeaders:  headers,
		TimeoutSeconds: cfg.TimeoutSeconds,
		Enabled:        cfg.Enabled,
		Remark:         cfg.Remark,
		UpdatedAt:      &updatedAt,
	}
}

func (s *Service) loadMesConfig(ctx context.Context) (*model.MfgMesConfig, error) {
	var cfg model.MfgMesConfig
	err := pgdb.DB(ctx).Order("created_at ASC").First(&cfg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

// GetMesConfig 获取当前租户的 MES 接口配置（未配置时返回默认值）。
func (s *Service) GetMesConfig(ctx context.Context) (MesConfigView, error) {
	cfg, err := s.loadMesConfig(ctx)
	if err != nil {
		return MesConfigView{}, err
	}
	if cfg == nil {
		return defaultMesConfigView(), nil
	}
	return toMesConfigView(*cfg), nil
}

func validateMesURL(raw string) (string, error) {
	uStr := strings.TrimSpace(raw)
	if uStr == "" {
		return "", httpx.BadRequest("MES 接口地址不能为空")
	}
	u, err := url.Parse(uStr)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", httpx.BadRequest("MES 接口地址格式无效，须以 http:// 或 https:// 开头")
	}
	return uStr, nil
}

// SaveMesConfig 保存当前租户的 MES 接口配置（单例 upsert）。
func (s *Service) SaveMesConfig(ctx context.Context, req SaveMesConfigReq) (MesConfigView, error) {
	endpoint, err := validateMesURL(req.EndpointURL)
	if err != nil {
		return MesConfigView{}, err
	}

	method := strings.ToUpper(strings.TrimSpace(req.HTTPMethod))
	if method == "" {
		method = http.MethodPost
	}
	if method != http.MethodPost && method != http.MethodPut {
		return MesConfigView{}, httpx.BadRequest("HTTP 请求方法仅支持 POST 或 PUT")
	}

	authType := strings.ToLower(strings.TrimSpace(req.AuthType))
	if authType == "" {
		authType = "none"
	}
	switch authType {
	case "none", "bearer", "basic", "api_key":
	default:
		return MesConfigView{}, httpx.BadRequest("不支持的认证方式")
	}

	authHeader := strings.TrimSpace(req.AuthHeader)
	if authHeader == "" {
		authHeader = "Authorization"
	}

	timeout := req.TimeoutSeconds
	if timeout <= 0 {
		timeout = 15
	}
	if timeout > 120 {
		timeout = 120
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "默认MES接口"
	}

	cleanHeaders := model.StringMap{}
	for k, v := range req.CustomHeaders {
		kk := strings.TrimSpace(k)
		if kk != "" {
			cleanHeaders[kk] = strings.TrimSpace(v)
		}
	}

	uid := currentUserID(ctx)
	existing, err := s.loadMesConfig(ctx)
	if err != nil {
		return MesConfigView{}, err
	}

	if existing == nil {
		cfg := model.MfgMesConfig{
			Name:           name,
			EndpointURL:    endpoint,
			HTTPMethod:     method,
			AuthType:       authType,
			AuthHeader:     authHeader,
			AuthToken:      strings.TrimSpace(req.AuthToken),
			AuthUsername:   strings.TrimSpace(req.AuthUsername),
			CustomHeaders:  cleanHeaders,
			TimeoutSeconds: timeout,
			Enabled:        req.Enabled,
			Remark:         strings.TrimSpace(req.Remark),
		}
		cfg.CreatedBy = uid
		cfg.UpdatedBy = uid
		if err := pgdb.DB(ctx).Create(&cfg).Error; err != nil {
			return MesConfigView{}, err
		}
		return toMesConfigView(cfg), nil
	}

	existing.Name = name
	existing.EndpointURL = endpoint
	existing.HTTPMethod = method
	existing.AuthType = authType
	existing.AuthHeader = authHeader
	existing.AuthUsername = strings.TrimSpace(req.AuthUsername)
	existing.CustomHeaders = cleanHeaders
	existing.TimeoutSeconds = timeout
	existing.Enabled = req.Enabled
	existing.Remark = strings.TrimSpace(req.Remark)
	existing.UpdatedBy = uid
	if req.ClearAuthToken {
		existing.AuthToken = ""
	} else if tok := strings.TrimSpace(req.AuthToken); tok != "" {
		existing.AuthToken = tok
	}

	if err := pgdb.DB(ctx).Save(existing).Error; err != nil {
		return MesConfigView{}, err
	}
	return toMesConfigView(*existing), nil
}

// ============================================================================
// 已下达工单列表（含最近 MES 推送状态）
// ============================================================================

type MesPushOrderQuery struct {
	BillNo      string
	ItemID      string
	PlanTrackNo string
	PushStatus  string // unpushed | success | failed
	Page        int
	PageSize    int
}

type MesPushOrderView struct {
	ID             uuid.UUID       `json:"id"`
	BillNo         string          `json:"billNo"`
	BillDate       time.Time       `json:"billDate"`
	ItemID         uuid.UUID       `json:"itemId"`
	ItemCode       string          `json:"itemCode,omitempty"`
	ItemName       string          `json:"itemName,omitempty"`
	Spec           string          `json:"spec,omitempty"`
	UnitName       string          `json:"unitName,omitempty"`
	BomVersion     string          `json:"bomVersion"`
	PlanQty        decimal.Decimal `json:"planQty"`
	CompletedQty   decimal.Decimal `json:"completedQty"`
	PlanStartDate  *time.Time      `json:"planStartDate,omitempty"`
	PlanEndDate    *time.Time      `json:"planEndDate,omitempty"`
	PlanTrackNo    string          `json:"planTrackNo"`
	TargetWhName   string          `json:"targetWhName,omitempty"`
	Priority       int             `json:"priority"`
	MfgStatus      string          `json:"mfgStatus"`
	ReleasedAt     *time.Time      `json:"releasedAt,omitempty"`
	Remark         string          `json:"remark"`
	PushCount      int             `json:"pushCount"`
	LastPushStatus string          `json:"lastPushStatus"` // "" | "success" | "failed"
	LastPushAt     *time.Time      `json:"lastPushAt,omitempty"`
	LastPushError  string          `json:"lastPushError,omitempty"`
}

type orderPushStats struct {
	Count      int
	LastStatus string
	LastAt     *time.Time
	LastError  string
}

func (s *Service) collectOrderPushStats(ctx context.Context, orderIDs []uuid.UUID) (map[uuid.UUID]orderPushStats, error) {
	stats := make(map[uuid.UUID]orderPushStats)
	q := pgdb.DB(ctx).Model(&model.MfgMesPushLog{}).
		Select("order_id, status, pushed_at, error_message").
		Order("pushed_at DESC, created_at DESC")
	if len(orderIDs) > 0 {
		q = q.Where("order_id IN ?", orderIDs)
	}
	var rows []struct {
		OrderID      uuid.UUID `gorm:"column:order_id"`
		Status       string    `gorm:"column:status"`
		PushedAt     time.Time `gorm:"column:pushed_at"`
		ErrorMessage string    `gorm:"column:error_message"`
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		st, exists := stats[r.OrderID]
		if !exists {
			t := r.PushedAt
			st = orderPushStats{
				Count:      1,
				LastStatus: r.Status,
				LastAt:     &t,
				LastError:  r.ErrorMessage,
			}
		} else {
			st.Count++
		}
		stats[r.OrderID] = st
	}
	return stats, nil
}

// ListMesPushOrders 查询已下达的生产订单（支持按推送状态过滤并附带最近一次推送结果）。
func (s *Service) ListMesPushOrders(ctx context.Context, q MesPushOrderQuery) ([]MesPushOrderView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.MfgOrder{}).
		Where("doc_status = ? AND mfg_status = ? AND closed = ?", "approved", "released", false)

	if kw := strings.TrimSpace(q.BillNo); kw != "" {
		db = db.Where("bill_no ILIKE ?", "%"+kw+"%")
	}
	if trk := strings.TrimSpace(q.PlanTrackNo); trk != "" {
		db = db.Where("plan_track_no ILIKE ?", "%"+trk+"%")
	}
	if q.ItemID != "" {
		if id, err := uuid.Parse(q.ItemID); err == nil {
			db = db.Where("item_id = ?", id)
		}
	}

	var preloadedStats map[uuid.UUID]orderPushStats
	pushStatus := strings.ToLower(strings.TrimSpace(q.PushStatus))
	if pushStatus == "unpushed" || pushStatus == mesPushStatusSuccess || pushStatus == mesPushStatusFailed {
		stMap, err := s.collectOrderPushStats(ctx, nil)
		if err != nil {
			return nil, 0, err
		}
		preloadedStats = stMap
		switch pushStatus {
		case "unpushed":
			if len(stMap) > 0 {
				pushedIDs := make([]uuid.UUID, 0, len(stMap))
				for id := range stMap {
					pushedIDs = append(pushedIDs, id)
				}
				db = db.Where("id NOT IN ?", pushedIDs)
			}
		case mesPushStatusSuccess, mesPushStatusFailed:
			matchedIDs := make([]uuid.UUID, 0)
			for id, st := range stMap {
				if st.LastStatus == pushStatus {
					matchedIDs = append(matchedIDs, id)
				}
			}
			if len(matchedIDs) == 0 {
				return []MesPushOrderView{}, 0, nil
			}
			db = db.Where("id IN ?", matchedIDs)
		}
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.MfgOrder
	if err := db.Order("released_at DESC NULLS LAST, created_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 {
		return []MesPushOrderView{}, total, nil
	}

	enriched := s.enrichOrderViews(ctx, rows)
	stats := preloadedStats
	if stats == nil {
		ids := make([]uuid.UUID, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		var err error
		stats, err = s.collectOrderPushStats(ctx, ids)
		if err != nil {
			return nil, 0, err
		}
	}

	out := make([]MesPushOrderView, 0, len(enriched))
	for _, v := range enriched {
		st := stats[v.ID]
		out = append(out, MesPushOrderView{
			ID:             v.ID,
			BillNo:         v.BillNo,
			BillDate:       v.BillDate,
			ItemID:         v.ItemID,
			ItemCode:       v.ItemCode,
			ItemName:       v.ItemName,
			Spec:           v.Spec,
			UnitName:       v.UnitName,
			BomVersion:     v.BomVersion,
			PlanQty:        v.PlanQty,
			CompletedQty:   v.CompletedQty,
			PlanStartDate:  v.PlanStartDate,
			PlanEndDate:    v.PlanEndDate,
			PlanTrackNo:    v.PlanTrackNo,
			TargetWhName:   v.TargetWhName,
			Priority:       v.Priority,
			MfgStatus:      v.MfgStatus,
			ReleasedAt:     v.ReleasedAt,
			Remark:         v.Remark,
			PushCount:      st.Count,
			LastPushStatus: st.LastStatus,
			LastPushAt:     st.LastAt,
			LastPushError:  st.LastError,
		})
	}
	return out, total, nil
}

// ============================================================================
// 推送工单至 MES 及调用日志
// ============================================================================

type MesPushBomPayload struct {
	LineNo      int             `json:"lineNo"`
	ChildItemID uuid.UUID       `json:"childItemId"`
	ItemCode    string          `json:"itemCode"`
	ItemName    string          `json:"itemName"`
	Spec        string          `json:"spec,omitempty"`
	UnitName    string          `json:"unitName,omitempty"`
	QtyPer      decimal.Decimal `json:"qtyPer"`
	ScrapRate   decimal.Decimal `json:"scrapRate"`
	RequiredQty decimal.Decimal `json:"requiredQty"`
	ReservedQty decimal.Decimal `json:"reservedQty"`
	IssueWhName string          `json:"issueWhName,omitempty"`
	IsKey       bool            `json:"isKey"`
	Remark      string          `json:"remark,omitempty"`
}

type MesWorkOrderPayload struct {
	OrderID       uuid.UUID           `json:"orderId"`
	BillNo        string              `json:"billNo"`
	BillDate      string              `json:"billDate"`
	ItemID        uuid.UUID           `json:"itemId"`
	ItemCode      string              `json:"itemCode"`
	ItemName      string              `json:"itemName"`
	Spec          string              `json:"spec,omitempty"`
	UnitName      string              `json:"unitName,omitempty"`
	BomVersion    string              `json:"bomVersion,omitempty"`
	PlanQty       decimal.Decimal     `json:"planQty"`
	PlanStartDate string              `json:"planStartDate,omitempty"`
	PlanEndDate   string              `json:"planEndDate,omitempty"`
	PlanTrackNo   string              `json:"planTrackNo,omitempty"`
	TargetWhName  string              `json:"targetWhName,omitempty"`
	Priority      int                 `json:"priority"`
	MfgStatus     string              `json:"mfgStatus"`
	ReleasedAt    string              `json:"releasedAt,omitempty"`
	Remark        string              `json:"remark,omitempty"`
	PushedAt      string              `json:"pushedAt"`
	Boms          []MesPushBomPayload `json:"boms"`
}

type MesPushLogView struct {
	model.MfgMesPushLog
	PushedByName string `json:"pushedByName,omitempty"`
}

type MesPushLogQuery struct {
	OrderBillNo string
	Status      string
	Page        int
	PageSize    int
}

type BatchPushMesReq struct {
	OrderIDs []uuid.UUID `json:"orderIds" binding:"required"`
}

type BatchPushMesItemResult struct {
	OrderID      uuid.UUID       `json:"orderId"`
	OrderBillNo  string          `json:"orderBillNo,omitempty"`
	Status       string          `json:"status"`
	ErrorMessage string          `json:"errorMessage,omitempty"`
	Log          *MesPushLogView `json:"log,omitempty"`
}

type BatchPushMesResp struct {
	Total        int                      `json:"total"`
	SuccessCount int                      `json:"successCount"`
	FailCount    int                      `json:"failCount"`
	Results      []BatchPushMesItemResult `json:"results"`
}

func (s *Service) requireEnabledMesConfig(ctx context.Context) (*model.MfgMesConfig, error) {
	cfg, err := s.loadMesConfig(ctx)
	if err != nil {
		return nil, err
	}
	if cfg == nil || strings.TrimSpace(cfg.EndpointURL) == "" {
		return nil, httpx.BadRequest("尚未配置 MES 接口地址，请先点击「配置MES接口」完成配置")
	}
	if !cfg.Enabled {
		return nil, httpx.BadRequest("当前 MES 接口配置已停用，请先启用后再推送")
	}
	return cfg, nil
}

// PushOrderToMes 将指定已下达生产订单推送到配置的 MES 接口，并落库调用日志。
func (s *Service) PushOrderToMes(ctx context.Context, orderID uuid.UUID) (*MesPushLogView, error) {
	cfg, err := s.requireEnabledMesConfig(ctx)
	if err != nil {
		return nil, err
	}
	return s.pushOrderWithConfig(ctx, orderID, cfg)
}

func (s *Service) pushOrderWithConfig(ctx context.Context, orderID uuid.UUID, cfg *model.MfgMesConfig) (*MesPushLogView, error) {
	db := pgdb.DB(ctx)
	var head model.MfgOrder
	if err := db.Where("id = ?", orderID).First(&head).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mfg.err.orderNotFound")
		}
		return nil, err
	}
	if head.DocStatus != "approved" || head.Closed || head.MfgStatus != "released" {
		return nil, httpx.BadRequest("仅已审核且处于「已下达」状态的未结案生产订单允许推送至 MES")
	}

	var boms []model.MfgOrderBom
	if err := db.Where("order_id = ?", orderID).Order("line_no ASC").Find(&boms).Error; err != nil {
		return nil, err
	}

	orderViews := s.enrichOrderViews(ctx, []model.MfgOrder{head})
	ov := orderViews[0]
	bomViews := s.enrichBomViews(ctx, boms)

	now := time.Now()
	payload := MesWorkOrderPayload{
		OrderID:      ov.ID,
		BillNo:       ov.BillNo,
		BillDate:     ov.BillDate.Format("2006-01-02"),
		ItemID:       ov.ItemID,
		ItemCode:     ov.ItemCode,
		ItemName:     ov.ItemName,
		Spec:         ov.Spec,
		UnitName:     ov.UnitName,
		BomVersion:   ov.BomVersion,
		PlanQty:      ov.PlanQty,
		PlanTrackNo:  ov.PlanTrackNo,
		TargetWhName: ov.TargetWhName,
		Priority:     ov.Priority,
		MfgStatus:    ov.MfgStatus,
		Remark:       ov.Remark,
		PushedAt:     now.Format(time.RFC3339),
		Boms:         make([]MesPushBomPayload, 0, len(bomViews)),
	}
	if ov.PlanStartDate != nil {
		payload.PlanStartDate = ov.PlanStartDate.Format("2006-01-02")
	}
	if ov.PlanEndDate != nil {
		payload.PlanEndDate = ov.PlanEndDate.Format("2006-01-02")
	}
	if ov.ReleasedAt != nil {
		payload.ReleasedAt = ov.ReleasedAt.Format(time.RFC3339)
	}
	for _, b := range bomViews {
		payload.Boms = append(payload.Boms, MesPushBomPayload{
			LineNo:      b.LineNo,
			ChildItemID: b.ChildItemID,
			ItemCode:    b.ItemCode,
			ItemName:    b.ItemName,
			Spec:        b.Spec,
			UnitName:    b.UnitName,
			QtyPer:      b.QtyPer,
			ScrapRate:   b.ScrapRate,
			RequiredQty: b.RequiredQty,
			ReservedQty: b.ReservedQty,
			IssueWhName: b.IssueWhName,
			IsKey:       b.IsKey,
			Remark:      b.Remark,
		})
	}

	reqBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal mes payload: %w", err)
	}

	method := strings.ToUpper(strings.TrimSpace(cfg.HTTPMethod))
	if method != http.MethodPut {
		method = http.MethodPost
	}
	timeout := cfg.TimeoutSeconds
	if timeout <= 0 {
		timeout = 15
	}

	respStatus, respBody, callErr, durationMs := executeMesHTTPRequest(ctx, cfg, method, reqBytes, time.Duration(timeout)*time.Second)

	logRec := model.MfgMesPushLog{
		OrderID:        ov.ID,
		OrderBillNo:    ov.BillNo,
		ItemID:         ov.ItemID,
		ItemCode:       ov.ItemCode,
		ItemName:       ov.ItemName,
		PlanQty:        ov.PlanQty,
		EndpointURL:    cfg.EndpointURL,
		HTTPMethod:     method,
		RequestPayload: string(reqBytes),
		ResponseStatus: respStatus,
		ResponseBody:   respBody,
		Status:         mesPushStatusFailed,
		DurationMs:     durationMs,
		PushedBy:       currentUserID(ctx),
		PushedAt:       now,
	}
	if callErr != nil {
		logRec.ErrorMessage = callErr.Error()
	} else if ok, errMsg := evaluateMesResponse(respStatus, respBody); ok {
		logRec.Status = mesPushStatusSuccess
	} else {
		logRec.ErrorMessage = errMsg
	}

	if err := db.Create(&logRec).Error; err != nil {
		return nil, err
	}

	views := s.enrichMesPushLogViews(ctx, []model.MfgMesPushLog{logRec})
	return &views[0], nil
}

// evaluateMesResponse 结合 HTTP 状态码与响应 JSON 业务字段判定 MES 接口是否成功，
// 失败时尽量提取 MES 返回的 message/msg/error 等具体错误原因。
func evaluateMesResponse(respStatus int, respBody string) (bool, string) {
	trimmed := strings.TrimSpace(respBody)
	var obj map[string]any
	if trimmed != "" && strings.HasPrefix(trimmed, "{") {
		_ = json.Unmarshal([]byte(trimmed), &obj)
	}
	extractedMsg := extractMesErrorMessage(obj)

	if respStatus < 200 || respStatus >= 300 {
		if extractedMsg != "" {
			return false, fmt.Sprintf("HTTP %d: %s", respStatus, extractedMsg)
		}
		if trimmed != "" {
			return false, fmt.Sprintf("HTTP %d: %s", respStatus, truncateMesErrorSnippet(trimmed, 500))
		}
		return false, fmt.Sprintf("MES 接口返回非成功状态码 HTTP %d", respStatus)
	}

	if obj != nil && isMesBusinessFailure(obj) {
		if extractedMsg != "" {
			return false, extractedMsg
		}
		return false, fmt.Sprintf("MES 接口返回业务失败: %s", truncateMesErrorSnippet(trimmed, 500))
	}

	return true, ""
}

func isMesBusinessFailure(obj map[string]any) bool {
	lower := make(map[string]any, len(obj))
	for k, v := range obj {
		lower[strings.ToLower(strings.TrimSpace(k))] = v
	}

	for _, key := range []string{"result", "success", "ok"} {
		v, exists := lower[key]
		if !exists {
			continue
		}
		switch val := v.(type) {
		case bool:
			return !val
		case string:
			lv := strings.ToLower(strings.TrimSpace(val))
			switch lv {
			case "false", "fail", "failed", "error":
				return true
			case "true", "ok", "success":
				return false
			}
		}
	}

	if v, exists := lower["status"]; exists {
		if s, ok := v.(string); ok {
			lv := strings.ToLower(strings.TrimSpace(s))
			if lv == "fail" || lv == "failed" || lv == "error" || lv == "false" {
				return true
			}
		}
	}

	if v, exists := lower["code"]; exists {
		switch val := v.(type) {
		case float64:
			if val < 0 || val >= 400 {
				return true
			}
		case string:
			lv := strings.ToLower(strings.TrimSpace(val))
			if lv == "error" || lv == "fail" || lv == "failed" {
				return true
			}
			if n, err := strconv.Atoi(lv); err == nil && (n < 0 || n >= 400) {
				return true
			}
		}
	}

	return false
}

func extractMesErrorMessage(obj map[string]any) string {
	if len(obj) == 0 {
		return ""
	}
	lower := make(map[string]any, len(obj))
	for k, v := range obj {
		lower[strings.ToLower(strings.TrimSpace(k))] = v
	}
	for _, key := range []string{"message", "msg", "errormessage", "errmsg", "error", "detail"} {
		v, exists := lower[key]
		if !exists || v == nil {
			continue
		}
		switch val := v.(type) {
		case string:
			if s := strings.TrimSpace(val); s != "" {
				return s
			}
		case map[string]any:
			if nested := extractMesErrorMessage(val); nested != "" {
				return nested
			}
		}
	}
	return ""
}

func truncateMesErrorSnippet(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "..."
}

func executeMesHTTPRequest(
	ctx context.Context,
	cfg *model.MfgMesConfig,
	method string,
	body []byte,
	timeout time.Duration,
) (statusCode int, respBody string, err error, durationMs int64) {
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	httpReq, reqErr := http.NewRequestWithContext(reqCtx, method, cfg.EndpointURL, bytes.NewReader(body))
	if reqErr != nil {
		return 0, "", fmt.Errorf("构建 HTTP 请求失败: %w", reqErr), 0
	}
	httpReq.Header.Set("Content-Type", "application/json; charset=utf-8")
	httpReq.Header.Set("Accept", "application/json, text/plain, */*")

	for k, v := range cfg.CustomHeaders {
		if kk := strings.TrimSpace(k); kk != "" {
			httpReq.Header.Set(kk, v)
		}
	}

	switch strings.ToLower(strings.TrimSpace(cfg.AuthType)) {
	case "bearer":
		if cfg.AuthToken != "" {
			httpReq.Header.Set("Authorization", "Bearer "+cfg.AuthToken)
		}
	case "basic":
		httpReq.SetBasicAuth(cfg.AuthUsername, cfg.AuthToken)
	case "api_key":
		hdr := strings.TrimSpace(cfg.AuthHeader)
		if hdr == "" {
			hdr = "X-API-Key"
		}
		if cfg.AuthToken != "" {
			httpReq.Header.Set(hdr, cfg.AuthToken)
		}
	}

	client := &http.Client{Timeout: timeout}
	start := time.Now()
	resp, doErr := client.Do(httpReq)
	elapsed := time.Since(start).Milliseconds()
	if doErr != nil {
		return 0, "", fmt.Errorf("调用 MES 接口失败: %w", doErr), elapsed
	}
	defer resp.Body.Close()

	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, mesMaxResponseBytes+1))
	if readErr != nil {
		return resp.StatusCode, "", fmt.Errorf("读取 MES 响应失败: %w", readErr), elapsed
	}
	truncated := len(raw) > mesMaxResponseBytes
	if truncated {
		raw = raw[:mesMaxResponseBytes]
	}
	bodyStr := string(raw)
	if truncated {
		bodyStr += "\n... (响应超过 64KB 已截断)"
	}
	return resp.StatusCode, bodyStr, nil, elapsed
}

// BatchPushOrdersToMes 批量推送已下达工单至 MES（最多 50 单）。
func (s *Service) BatchPushOrdersToMes(ctx context.Context, req BatchPushMesReq) (*BatchPushMesResp, error) {
	if len(req.OrderIDs) == 0 {
		return nil, httpx.BadRequest("请至少选择一个已下达工单")
	}
	if len(req.OrderIDs) > 50 {
		return nil, httpx.BadRequest("单次批量推送最多支持 50 个工单")
	}
	cfg, err := s.requireEnabledMesConfig(ctx)
	if err != nil {
		return nil, err
	}

	resp := &BatchPushMesResp{
		Total:   len(req.OrderIDs),
		Results: make([]BatchPushMesItemResult, 0, len(req.OrderIDs)),
	}
	for _, id := range req.OrderIDs {
		logView, pushErr := s.pushOrderWithConfig(ctx, id, cfg)
		if pushErr != nil {
			resp.FailCount++
			resp.Results = append(resp.Results, BatchPushMesItemResult{
				OrderID:      id,
				Status:       mesPushStatusFailed,
				ErrorMessage: pushErr.Error(),
			})
			continue
		}
		item := BatchPushMesItemResult{
			OrderID:      id,
			OrderBillNo:  logView.OrderBillNo,
			Status:       logView.Status,
			ErrorMessage: logView.ErrorMessage,
			Log:          logView,
		}
		if logView.Status == mesPushStatusSuccess {
			resp.SuccessCount++
		} else {
			resp.FailCount++
		}
		resp.Results = append(resp.Results, item)
	}
	return resp, nil
}

// ListMesPushLogs 分页查询工单下推 MES 调用日志。
func (s *Service) ListMesPushLogs(ctx context.Context, q MesPushLogQuery) ([]MesPushLogView, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.MfgMesPushLog{})
	if kw := strings.TrimSpace(q.OrderBillNo); kw != "" {
		db = db.Where("order_bill_no ILIKE ?", "%"+kw+"%")
	}
	if st := strings.ToLower(strings.TrimSpace(q.Status)); st != "" {
		db = db.Where("status = ?", st)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.MfgMesPushLog
	if err := db.Order("pushed_at DESC, created_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return s.enrichMesPushLogViews(ctx, rows), total, nil
}

func (s *Service) enrichMesPushLogViews(ctx context.Context, rows []model.MfgMesPushLog) []MesPushLogView {
	if len(rows) == 0 {
		return []MesPushLogView{}
	}
	userIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		if r.PushedBy != nil && *r.PushedBy != uuid.Nil {
			userIDs = append(userIDs, *r.PushedBy)
		}
	}
	uMap, _ := auditmeta.ResolveUserDeptMaps(ctx, userIDs, nil)
	out := make([]MesPushLogView, 0, len(rows))
	for _, r := range rows {
		v := MesPushLogView{MfgMesPushLog: r}
		if r.PushedBy != nil {
			if u, ok := uMap[*r.PushedBy]; ok {
				if u.Nickname != "" {
					v.PushedByName = u.Nickname
				} else {
					v.PushedByName = u.Username
				}
			}
		}
		out = append(out, v)
	}
	return out
}
