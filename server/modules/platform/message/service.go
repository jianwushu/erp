package message

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	coreapi "base-admin/modules/core/api"
	msgapi "base-admin/modules/platform/api"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/log"
	"base-admin/pkg/appkit/pgdb"
	appkitTenant "base-admin/pkg/appkit/tenant"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	defaultDedupWindow = 24 * time.Hour
	maxPushConcurrency = 16
	pushQueueTimeout   = 30 * time.Second
)

// Service 消息中心领域服务，实现 api.Sender 契约。
type Service struct {
	k          *boot.Kernel
	httpClient *http.Client
	userDir    coreapi.UserDirectory

	tokenMu sync.Mutex
	tokens  map[string]cachedToken

	extDedupMu sync.Mutex
	extDedup   map[string]time.Time

	// pushSem 限制外部推送并发度，避免大量消息同时打满外部渠道/占用连接。
	pushSem chan struct{}
}

func newService(userDir coreapi.UserDirectory) *Service {
	return &Service{
		httpClient: &http.Client{
			Timeout: externalPushTimeout,
			Transport: &http.Transport{
				DialContext:           safeDialContext,
				TLSHandshakeTimeout:   5 * time.Second,
				ResponseHeaderTimeout: externalPushTimeout,
				MaxIdleConns:          16,
				IdleConnTimeout:       30 * time.Second,
			},
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return errors.New("too many redirects")
				}
				if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
					return errors.New("unsupported redirect scheme")
				}
				return nil
			},
		},
		userDir:  userDir,
		tokens:   make(map[string]cachedToken),
		extDedup: make(map[string]time.Time),
		pushSem:  make(chan struct{}, maxPushConcurrency),
	}
}

func (s *Service) setKernel(k *boot.Kernel) {
	s.k = k
}

// enqueuePush 以有界并发执行外部推送任务，并捕获 panic 防止单个渠道异常拖垮进程。
func (s *Service) enqueuePush(logger *zap.Logger, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				logger.Error("message: external push panic", zap.Any("panic", r))
			}
		}()
		select {
		case s.pushSem <- struct{}{}:
			defer func() { <-s.pushSem }()
		case <-time.After(pushQueueTimeout):
			logger.Warn("message: external push queue timeout, dropped")
			return
		}
		fn()
	}()
}

// Send 发送站内信并按级别/分类异步触发外部渠道推送。
func (s *Service) Send(ctx context.Context, req msgapi.SendReq) error {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return httpx.BadRequestKey("message.title_required")
	}

	category := strings.TrimSpace(req.Category)
	if category == "" {
		category = msgapi.CategorySystem
	}
	level := strings.TrimSpace(req.Level)
	if !isValidLevel(level) {
		level = msgapi.LevelInfo
	}
	dedupWindow := req.DedupWindow
	if dedupWindow <= 0 {
		dedupWindow = defaultDedupWindow
	}
	dedupKey := strings.TrimSpace(req.DedupKey)

	// 1. 解析并去重接收用户（UserIDs + PermCodes，含内置 super_admin）
	recipientSet := make(map[uuid.UUID]struct{}, len(req.UserIDs))
	recipients := make([]uuid.UUID, 0, len(req.UserIDs))
	addUser := func(uid uuid.UUID) {
		if uid == uuid.Nil {
			return
		}
		if _, exists := recipientSet[uid]; !exists {
			recipientSet[uid] = struct{}{}
			recipients = append(recipients, uid)
		}
	}
	for _, uid := range req.UserIDs {
		addUser(uid)
	}

	if len(req.PermCodes) > 0 {
		if s.userDir == nil {
			return httpx.Internal("message: core user directory not configured", nil)
		}
		permUserIDs, err := s.userDir.ListUserIDsByPerms(ctx, req.PermCodes)
		if err != nil {
			return err
		}
		for _, uid := range permUserIDs {
			addUser(uid)
		}
	}

	hasTargets := len(req.UserIDs) > 0 || len(req.PermCodes) > 0
	if hasTargets && len(recipients) == 0 {
		return nil
	}

	// 2+3. 同一事务内按 DedupKey 串行化（advisory xact lock）后查重并批量写入站内信，
	// 避免并发请求同时查不到记录而重复插入；当 req.SkipInbox 为 true 时跳过站内信落库，仅做内存去重后触发外推。
	now := time.Now()
	if req.SkipInbox {
		var allow bool
		recipients, allow = s.filterSkipInboxDedup(ctx, dedupKey, dedupWindow, recipients)
		if !allow {
			return nil
		}
	} else if len(recipients) > 0 {
		if s.k == nil || s.k.Tx == nil {
			return httpx.Internal("message service not initialized", nil)
		}
		if err := s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
			txRecipients := recipients
			if dedupKey != "" && len(txRecipients) > 0 {
				lockKey := dedupKey
				if tid, ok := appkitTenant.IDFromCtx(txCtx); ok {
					lockKey = tid.String() + "|" + dedupKey
				}
				if err := pgdb.DB(txCtx).Exec("SELECT pg_advisory_xact_lock(hashtext(?))", lockKey).Error; err != nil {
					return err
				}
				since := time.Now().Add(-dedupWindow)
				var existing []uuid.UUID
				err := pgdb.DB(txCtx).
					Model(&InboxMessage{}).
					Where("user_id IN ? AND dedup_key = ? AND created_at >= ?", txRecipients, dedupKey, since).
					Pluck("user_id", &existing).Error
				if err != nil {
					return err
				}
				if len(existing) > 0 {
					skipSet := make(map[uuid.UUID]struct{}, len(existing))
					for _, uid := range existing {
						skipSet[uid] = struct{}{}
					}
					filtered := make([]uuid.UUID, 0, len(txRecipients))
					for _, uid := range txRecipients {
						if _, skip := skipSet[uid]; !skip {
							filtered = append(filtered, uid)
						}
					}
					txRecipients = filtered
				}
			}

			if len(txRecipients) > 0 {
				items := make([]InboxMessage, 0, len(txRecipients))
				for _, uid := range txRecipients {
					items = append(items, InboxMessage{
						ID:        pgdb.NewID(),
						UserID:    uid,
						Category:  category,
						Level:     level,
						Title:     title,
						Content:   req.Content,
						BizType:   strings.TrimSpace(req.BizType),
						BizID:     req.BizID,
						ActionURL: strings.TrimSpace(req.ActionURL),
						IsRead:    false,
						DedupKey:  dedupKey,
						CreatedAt: now,
					})
				}
				if err := pgdb.DB(txCtx).CreateInBatches(items, 100).Error; err != nil {
					return err
				}
			}
			recipients = txRecipients
			return nil
		}); err != nil {
			return err
		}
	}

	// 若指定了目标用户/权限但全部被去重跳过，则不再重复触发外部推送
	if hasTargets && len(recipients) == 0 {
		return nil
	}

	// 4. 查询匹配的启用推送渠道并异步外推（失败仅打日志，不阻塞主业务）
	var channels []ChannelConfig
	if err := pgdb.DB(ctx).Where("status = 1").Find(&channels).Error; err != nil {
		log.FromCtx(ctx).Warn("message: load push channels failed", zap.Error(err))
		return nil
	}

	broadcast := make([]ChannelConfig, 0, len(channels))
	perUser := make([]ChannelConfig, 0)
	for _, ch := range channels {
		if !channelMatches(ch, category, level) {
			continue
		}
		if msgapi.IsPerUserChannel(ch.ChannelType) {
			perUser = append(perUser, ch)
		} else {
			broadcast = append(broadcast, ch)
		}
	}
	if len(broadcast) == 0 && len(perUser) == 0 {
		return nil
	}

	logger := log.FromCtx(ctx)
	content := req.Content
	actionURL := strings.TrimSpace(req.ActionURL)
	recipientsCopy := append([]uuid.UUID(nil), recipients...)

	// 自建应用专人推送需要先解析接收人的企微/飞书身份（同步查询，避免 goroutine 内使用已取消的请求上下文）
	var identities map[uuid.UUID]pushIdentity
	if len(perUser) > 0 && len(recipientsCopy) > 0 {
		ids, err := s.loadPushIdentities(ctx, recipientsCopy)
		if err != nil {
			logger.Warn("message: load push identities failed", zap.Error(err))
			ids = map[uuid.UUID]pushIdentity{}
		}
		identities = ids
	}

	s.enqueuePush(logger, func() {
		for _, ch := range broadcast {
			if err := dispatchExternal(context.Background(), s.httpClient, ch, title, content, category, level, actionURL); err != nil {
				logger.Warn("message: external push failed",
					zap.String("channelId", ch.ID.String()),
					zap.String("channelName", ch.Name),
					zap.String("channelType", ch.ChannelType),
					zap.Error(err),
				)
			}
		}
		for _, ch := range perUser {
			if err := s.dispatchPerUserChannel(context.Background(), logger, ch, identities, recipientsCopy, title, content, category, level, actionURL); err != nil {
				logger.Warn("message: per-user push failed",
					zap.String("channelId", ch.ID.String()),
					zap.String("channelName", ch.Name),
					zap.String("channelType", ch.ChannelType),
					zap.Error(err),
				)
			}
		}
	})

	return nil
}

// filterSkipInboxDedup 对跳过站内信（SkipInbox=true）的消息执行内存去重窗口校验，
// 避免并发或重复触发时在去重窗口内反复外推，同时不写入 msg_inbox。
func (s *Service) filterSkipInboxDedup(ctx context.Context, dedupKey string, dedupWindow time.Duration, recipients []uuid.UUID) ([]uuid.UUID, bool) {
	if dedupKey == "" {
		return recipients, true
	}
	scopePrefix := dedupKey
	if tid, ok := appkitTenant.IDFromCtx(ctx); ok {
		scopePrefix = tid.String() + "|" + dedupKey
	}
	now := time.Now()
	expiresAt := now.Add(dedupWindow)

	s.extDedupMu.Lock()
	defer s.extDedupMu.Unlock()

	if len(s.extDedup) > 1000 {
		for k, exp := range s.extDedup {
			if !now.Before(exp) {
				delete(s.extDedup, k)
			}
		}
	}

	if len(recipients) == 0 {
		if exp, ok := s.extDedup[scopePrefix]; ok && now.Before(exp) {
			return nil, false
		}
		s.extDedup[scopePrefix] = expiresAt
		return nil, true
	}

	filtered := make([]uuid.UUID, 0, len(recipients))
	for _, uid := range recipients {
		k := scopePrefix + "|" + uid.String()
		if exp, ok := s.extDedup[k]; ok && now.Before(exp) {
			continue
		}
		s.extDedup[k] = expiresAt
		filtered = append(filtered, uid)
	}
	return filtered, len(filtered) > 0
}

// ListMyInbox 分页查询当前用户的站内消息。
func (s *Service) ListMyInbox(ctx context.Context, userID uuid.UUID, q httpx.PageQuery, category, level string, isRead *bool) (httpx.PageResult[InboxMessage], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&InboxMessage{}).Where("user_id = ?", userID)
	if c := strings.TrimSpace(category); c != "" {
		db = db.Where("category = ?", c)
	}
	if l := strings.TrimSpace(level); l != "" {
		db = db.Where("level = ?", l)
	}
	if isRead != nil {
		db = db.Where("is_read = ?", *isRead)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[InboxMessage]{}, err
	}
	var list []InboxMessage
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[InboxMessage]{}, err
	}
	return httpx.PageResult[InboxMessage]{List: list, Total: total}, nil
}

// UnreadCount 返回当前用户的未读消息数量。
func (s *Service) UnreadCount(ctx context.Context, userID uuid.UUID) (int64, error) {
	var count int64
	err := pgdb.DB(ctx).Model(&InboxMessage{}).
		Where("user_id = ? AND is_read = false", userID).
		Count(&count).Error
	return count, err
}

// MarkRead 将当前用户的单条消息标记为已读。
func (s *Service) MarkRead(ctx context.Context, userID, id uuid.UUID) error {
	now := time.Now()
	return pgdb.DB(ctx).Model(&InboxMessage{}).
		Where("id = ? AND user_id = ? AND is_read = false", id, userID).
		Updates(map[string]any{
			"is_read": true,
			"read_at": now,
		}).Error
}

// MarkAllRead 将当前用户的全部未读消息标记为已读。
func (s *Service) MarkAllRead(ctx context.Context, userID uuid.UUID) error {
	now := time.Now()
	return pgdb.DB(ctx).Model(&InboxMessage{}).
		Where("user_id = ? AND is_read = false", userID).
		Updates(map[string]any{
			"is_read": true,
			"read_at": now,
		}).Error
}

// DeleteInbox 删除当前用户的单条站内消息。
func (s *Service) DeleteInbox(ctx context.Context, userID, id uuid.UUID) error {
	return pgdb.DB(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&InboxMessage{}).Error
}

// DeleteInboxBatch 批量删除当前用户的站内消息，仅删除属于该用户的消息。
func (s *Service) DeleteInboxBatch(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := pgdb.DB(ctx).Where("id IN ? AND user_id = ?", ids, userID).Delete(&InboxMessage{})
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

// ListChannels 分页查询推送渠道配置（脱敏 secret/smtpPass）。
func (s *Service) ListChannels(ctx context.Context, q httpx.PageQuery, keyword, channelType string) (httpx.PageResult[ChannelConfig], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&ChannelConfig{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		db = db.Where("name ILIKE ?", "%"+kw+"%")
	}
	if ct := strings.TrimSpace(channelType); ct != "" {
		db = db.Where("channel_type = ?", ct)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[ChannelConfig]{}, err
	}
	var list []ChannelConfig
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[ChannelConfig]{}, err
	}
	for i := range list {
		list[i].sanitizeForView()
	}
	s.fillChannelAuditNames(ctx, list)
	return httpx.PageResult[ChannelConfig]{List: list, Total: total}, nil
}

// fillChannelAuditNames 回填推送渠道列表的创建人 / 更新人显示名。
func (s *Service) fillChannelAuditNames(ctx context.Context, list []ChannelConfig) {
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

func validateChannelInput(ch *ChannelConfig) error {
	ch.Name = strings.TrimSpace(ch.Name)
	if ch.Name == "" {
		return httpx.BadRequestKey("message.channel_name_required")
	}
	ch.ChannelType = strings.TrimSpace(ch.ChannelType)
	if !isValidChannelType(ch.ChannelType) {
		return httpx.BadRequestKey("message.channel_type_invalid")
	}
	ch.PortalBaseURL = strings.TrimSpace(ch.PortalBaseURL)
	if ch.PortalBaseURL != "" && !strings.HasPrefix(ch.PortalBaseURL, "http://") && !strings.HasPrefix(ch.PortalBaseURL, "https://") {
		return httpx.BadRequestKey("message.portal_base_url_invalid")
	}
	switch ch.ChannelType {
	case msgapi.ChannelSMTP:
		if strings.TrimSpace(ch.SMTPHost) == "" {
			return httpx.BadRequestKey("message.smtp_host_required")
		}
		if ch.SMTPPort <= 0 {
			ch.SMTPPort = 587
		}
	case msgapi.ChannelWeComApp:
		ch.CorpID = strings.TrimSpace(ch.CorpID)
		ch.WebhookURL = ""
		ch.AppID = ""
		if ch.CorpID == "" {
			return httpx.BadRequestKey("message.corp_id_required")
		}
		if ch.AgentID <= 0 {
			return httpx.BadRequestKey("message.agent_id_required")
		}
	case msgapi.ChannelFeishuApp:
		ch.AppID = strings.TrimSpace(ch.AppID)
		ch.WebhookURL = ""
		ch.CorpID = ""
		ch.AgentID = 0
		if ch.AppID == "" {
			return httpx.BadRequestKey("message.app_id_required")
		}
	default:
		if strings.TrimSpace(ch.WebhookURL) == "" {
			return httpx.BadRequestKey("message.webhook_url_required")
		}
		if !isValidWebhookURL(ch.WebhookURL) {
			return httpx.BadRequestKey("message.webhook_url_invalid")
		}
	}
	if strings.TrimSpace(ch.MinLevel) == "" {
		ch.MinLevel = msgapi.LevelWarn
	} else if !isValidLevel(ch.MinLevel) {
		return httpx.BadRequestKey("message.min_level_invalid")
	}
	if ch.Categories == nil {
		ch.Categories = StringSlice{}
	}
	return nil
}

// CreateChannel 新增推送渠道配置。
func (s *Service) CreateChannel(ctx context.Context, ch *ChannelConfig) error {
	if err := validateChannelInput(ch); err != nil {
		return err
	}
	if msgapi.IsPerUserChannel(ch.ChannelType) && strings.TrimSpace(ch.Secret) == "" {
		return httpx.BadRequestKey("message.app_secret_required")
	}
	if err := pgdb.DB(ctx).Create(ch).Error; err != nil {
		return err
	}
	ch.sanitizeForView()
	return nil
}

// UpdateChannel 更新推送渠道配置（留空 secret/smtpPass 时保留原值）。
func (s *Service) UpdateChannel(ctx context.Context, id uuid.UUID, req *ChannelConfig) error {
	if err := validateChannelInput(req); err != nil {
		return err
	}
	var existing ChannelConfig
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("message.channel_not_found")
		}
		return err
	}
	if msgapi.IsPerUserChannel(req.ChannelType) &&
		strings.TrimSpace(req.Secret) == "" && strings.TrimSpace(existing.Secret) == "" {
		return httpx.BadRequestKey("message.app_secret_required")
	}
	updates := map[string]any{
		"name":            req.Name,
		"channel_type":    req.ChannelType,
		"webhook_url":     req.WebhookURL,
		"corp_id":         req.CorpID,
		"agent_id":        req.AgentID,
		"app_id":          req.AppID,
		"portal_base_url": req.PortalBaseURL,
		"smtp_host":       req.SMTPHost,
		"smtp_port":       req.SMTPPort,
		"smtp_user":       req.SMTPUser,
		"smtp_from":       req.SMTPFrom,
		"min_level":       req.MinLevel,
		"categories":      req.Categories,
		"status":          req.Status,
		"remark":          req.Remark,
	}
	if req.Secret != "" {
		updates["secret"] = req.Secret
	}
	if req.SMTPPass != "" {
		updates["smtp_pass"] = req.SMTPPass
	}
	if err := pgdb.DB(ctx).Model(&ChannelConfig{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return err
	}
	// 渠道密钥或应用凭证可能变化，清理进程内 access_token 缓存。
	s.clearCachedTokens(id)
	return nil
}

// DeleteChannel 软删除推送渠道配置。
func (s *Service) DeleteChannel(ctx context.Context, id uuid.UUID) error {
	return pgdb.DB(ctx).Where("id = ?", id).Delete(&ChannelConfig{}).Error
}

// TestChannel 向指定渠道发送一条测试消息以验证连通性。
// 自建应用专人推送渠道优先使用传入的测试接收人（企业微信成员 UserID / 飞书 open_id 或邮箱）；
// 未传时回退使用当前操作人在 sys_user.ext 中的平台身份。
func (s *Service) TestChannel(ctx context.Context, id, operatorID uuid.UUID, receiver string) error {
	var ch ChannelConfig
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&ch).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("message.channel_not_found")
		}
		return err
	}
	const (
		testTitle   = "推送渠道连通性测试"
		testContent = "这是一条来自消息中心的测试消息，收到此消息说明推送渠道配置正常。"
	)
	receiver = strings.TrimSpace(receiver)
	if msgapi.IsPerUserChannel(ch.ChannelType) {
		var identities map[uuid.UUID]pushIdentity
		targetID := operatorID
		if receiver != "" {
			ident := pushIdentity{UserID: operatorID}
			switch ch.ChannelType {
			case msgapi.ChannelWeComApp:
				ident.WeComUserID = receiver
			case msgapi.ChannelFeishuApp:
				if strings.Contains(receiver, "@") {
					ident.Email = receiver
				} else {
					ident.FeishuOpenID = receiver
				}
			}
			identities = map[uuid.UUID]pushIdentity{operatorID: ident}
		} else {
			ids, err := s.loadPushIdentities(ctx, []uuid.UUID{operatorID})
			if err != nil {
				return err
			}
			ident, ok := ids[operatorID]
			if !ok {
				return httpx.BadRequestKey("message.test_identity_missing")
			}
			if ch.ChannelType == msgapi.ChannelWeComApp && ident.WeComUserID == "" {
				return httpx.BadRequestKey("message.wecom_identity_missing")
			}
			if ch.ChannelType == msgapi.ChannelFeishuApp && ident.FeishuOpenID == "" && ident.Email == "" {
				return httpx.BadRequestKey("message.feishu_identity_missing")
			}
			identities = ids
		}
		if err := s.dispatchPerUserChannel(ctx, log.FromCtx(ctx), ch, identities, []uuid.UUID{targetID},
			testTitle, testContent, msgapi.CategorySystem, msgapi.LevelInfo, ""); err != nil {
			return httpx.BadRequestKey("message.test_push_failed", err.Error())
		}
		return nil
	}
	err := dispatchExternal(
		ctx,
		s.httpClient,
		ch,
		testTitle,
		testContent,
		msgapi.CategorySystem,
		msgapi.LevelInfo,
		"",
	)
	if err != nil {
		return httpx.BadRequestKey("message.test_push_failed", err.Error())
	}
	return nil
}
