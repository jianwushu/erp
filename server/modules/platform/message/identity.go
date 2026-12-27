package message

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	msgapi "base-admin/modules/platform/api"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

const (
	weComEmailToUserIDURL = "https://qyapi.weixin.qq.com/cgi-bin/user/get_userid_by_email"
	feishuBatchGetIDURL   = "https://open.feishu.cn/open-apis/contact/v3/users/batch_get_id?user_id_type=open_id"
	emailCacheTTL         = 12 * time.Hour
	feishuBatchGetIDLimit = 50
)

type cachedIdentity struct {
	PlatformID string
	ExpiresAt  time.Time
}

func (s *Service) getCachedEmailID(key string) (string, bool) {
	s.emailIDMu.Lock()
	defer s.emailIDMu.Unlock()
	item, ok := s.emailIDCache[key]
	if !ok || time.Now().After(item.ExpiresAt) {
		return "", false
	}
	return item.PlatformID, true
}

func (s *Service) setCachedEmailID(key, platformID string) {
	if platformID == "" {
		return
	}
	s.emailIDMu.Lock()
	defer s.emailIDMu.Unlock()
	if s.emailIDCache == nil {
		s.emailIDCache = make(map[string]cachedIdentity)
	}
	s.emailIDCache[key] = cachedIdentity{
		PlatformID: platformID,
		ExpiresAt:  time.Now().Add(emailCacheTTL),
	}
}

func (s *Service) clearCachedEmailIDs(channelID uuid.UUID) {
	s.emailIDMu.Lock()
	defer s.emailIDMu.Unlock()
	prefix := channelID.String() + ":"
	for k := range s.emailIDCache {
		if strings.HasPrefix(k, prefix) {
			delete(s.emailIDCache, k)
		}
	}
}

// resolveWeComUserIDByEmail 通过企业微信开放平台接口按邮箱反查成员 UserID（先企微邮箱，再个人邮箱），结果进程内缓存。
func (s *Service) resolveWeComUserIDByEmail(ctx context.Context, token string, ch ChannelConfig, email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return "", nil
	}
	cacheKey := ch.ID.String() + ":wecom:" + email
	if uid, ok := s.getCachedEmailID(cacheKey); ok {
		return uid, nil
	}
	u := fmt.Sprintf("%s?access_token=%s", weComEmailToUserIDURL, url.QueryEscape(token))
	var lastErr error
	for _, emailType := range []int{1, 2} {
		reqCtx, cancel := context.WithTimeout(ctx, externalPushTimeout)
		raw, err := postJSONBody(reqCtx, s.httpClient, u, map[string]any{
			"email":      email,
			"email_type": emailType,
		}, "")
		cancel()
		if err != nil {
			lastErr = err
			continue
		}
		var out struct {
			ErrCode int    `json:"errcode"`
			ErrMsg  string `json:"errmsg"`
			UserID  string `json:"userid"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			lastErr = err
			continue
		}
		if out.ErrCode == 0 && strings.TrimSpace(out.UserID) != "" {
			uid := strings.TrimSpace(out.UserID)
			s.setCachedEmailID(cacheKey, uid)
			return uid, nil
		}
		lastErr = fmt.Errorf("wecom get_userid_by_email(type=%d) errcode=%d errmsg=%s", emailType, out.ErrCode, out.ErrMsg)
	}
	return "", lastErr
}

// resolveFeishuOpenIDsByEmails 通过飞书通讯录 batch_get_id 接口按邮箱批量换取 open_id（每批最多 50 个），结果进程内缓存。
func (s *Service) resolveFeishuOpenIDsByEmails(ctx context.Context, token string, ch ChannelConfig, emails []string) map[string]string {
	result := make(map[string]string, len(emails))
	missing := make([]string, 0, len(emails))
	seen := make(map[string]struct{}, len(emails))

	for _, rawEmail := range emails {
		e := strings.ToLower(strings.TrimSpace(rawEmail))
		if e == "" {
			continue
		}
		if _, dup := seen[e]; dup {
			continue
		}
		seen[e] = struct{}{}
		cacheKey := ch.ID.String() + ":feishu:" + e
		if oid, ok := s.getCachedEmailID(cacheKey); ok {
			result[e] = oid
		} else {
			missing = append(missing, e)
		}
	}
	if len(missing) == 0 || token == "" {
		return result
	}

	for start := 0; start < len(missing); start += feishuBatchGetIDLimit {
		end := start + feishuBatchGetIDLimit
		if end > len(missing) {
			end = len(missing)
		}
		batch := missing[start:end]
		reqCtx, cancel := context.WithTimeout(ctx, externalPushTimeout)
		raw, err := postJSONBody(reqCtx, s.httpClient, feishuBatchGetIDURL, map[string]any{
			"emails": batch,
		}, token)
		cancel()
		if err != nil {
			continue
		}
		var out struct {
			Code int `json:"code"`
			Data struct {
				UserList []struct {
					Email  string `json:"email"`
					UserID string `json:"user_id"`
				} `json:"user_list"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &out); err != nil || out.Code != 0 {
			continue
		}
		for _, item := range out.Data.UserList {
			e := strings.ToLower(strings.TrimSpace(item.Email))
			oid := strings.TrimSpace(item.UserID)
			if e != "" && oid != "" {
				result[e] = oid
				s.setCachedEmailID(ch.ID.String()+":feishu:"+e, oid)
			}
		}
	}
	return result
}

// resolveWeComUsersForPush 汇总接收人列表与额外邮箱对应的企业微信 UserID（ext.wecomUserId 优先，缺失时按邮箱自动反查）。
func (s *Service) resolveWeComUsersForPush(
	ctx context.Context,
	logger *zap.Logger,
	token string,
	ch ChannelConfig,
	identities map[uuid.UUID]pushIdentity,
	recipients []uuid.UUID,
	extraEmails []string,
) []string {
	out := make([]string, 0, len(recipients)+len(extraEmails))
	seen := make(map[string]struct{}, len(recipients)+len(extraEmails))
	addID := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}

	resolveEmail := func(email string) {
		email = strings.TrimSpace(email)
		if email == "" {
			return
		}
		// 若传入的不是邮箱格式，兼容直接当作企业微信 UserID 使用
		if !strings.Contains(email, "@") {
			addID(email)
			return
		}
		uid, err := s.resolveWeComUserIDByEmail(ctx, token, ch, email)
		if err != nil {
			if logger != nil {
				logger.Warn("message: resolve wecom userid by email failed",
					zap.String("channelId", ch.ID.String()), zap.String("email", email), zap.Error(err))
			}
			return
		}
		addID(uid)
	}

	for _, uid := range recipients {
		ident, ok := identities[uid]
		if !ok {
			continue
		}
		if ident.WeComUserID != "" {
			addID(ident.WeComUserID)
			continue
		}
		if ident.Email != "" {
			resolveEmail(ident.Email)
		}
	}
	for _, email := range extraEmails {
		resolveEmail(email)
	}
	return out
}

// resolveFeishuTargetsForPush 汇总飞书自建应用接收人：优先使用 open_id，缺失时自动按邮箱批量换取 open_id，
// 换取失败时（如未开通通讯录权限）单发模式仍可回退使用 email 直接投递。
func (s *Service) resolveFeishuTargetsForPush(
	ctx context.Context,
	token string,
	ch ChannelConfig,
	identities map[uuid.UUID]pushIdentity,
	recipients []uuid.UUID,
	extraEmails []string,
) (openIDs []string, fallbackEmails []string) {
	seenOpen := make(map[string]struct{})
	seenEmail := make(map[string]struct{})
	needLookup := make([]string, 0)

	addOpen := func(oid string) {
		oid = strings.TrimSpace(oid)
		if oid == "" {
			return
		}
		if _, dup := seenOpen[oid]; !dup {
			seenOpen[oid] = struct{}{}
			openIDs = append(openIDs, oid)
		}
	}
	collectEmail := func(e string) {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			return
		}
		if !strings.Contains(e, "@") {
			addOpen(e)
			return
		}
		if _, dup := seenEmail[e]; !dup {
			seenEmail[e] = struct{}{}
			needLookup = append(needLookup, e)
		}
	}

	for _, uid := range recipients {
		ident, ok := identities[uid]
		if !ok {
			continue
		}
		if ident.FeishuOpenID != "" {
			addOpen(ident.FeishuOpenID)
		} else if ident.Email != "" {
			collectEmail(ident.Email)
		}
	}
	for _, e := range extraEmails {
		collectEmail(e)
	}

	if len(needLookup) > 0 {
		resolved := s.resolveFeishuOpenIDsByEmails(ctx, token, ch, needLookup)
		for _, e := range needLookup {
			if oid, ok := resolved[e]; ok && oid != "" {
				addOpen(oid)
			} else {
				fallbackEmails = append(fallbackEmails, e)
			}
		}
	}
	return openIDs, fallbackEmails
}

// resolveRobotMentions 解析群机器人需要 @ 的平台成员 ID（支持 @业务接收人 / @指定邮箱；若系统配置了同平台自建应用则自动反查邮箱）。
func (s *Service) resolveRobotMentions(
	ctx context.Context,
	logger *zap.Logger,
	botChannel ChannelConfig,
	helperApp *ChannelConfig,
	identities map[uuid.UUID]pushIdentity,
	recipients []uuid.UUID,
	target RouteTarget,
) (mentionAll bool, mentionIDs []string) {
	switch target.MentionMode {
	case msgapi.MentionAll:
		return true, nil
	case msgapi.MentionRecipients, msgapi.MentionCustom:
	default:
		return false, nil
	}

	var targetUsers []uuid.UUID
	var targetEmails []string
	if target.MentionMode == msgapi.MentionRecipients {
		targetUsers = recipients
	} else {
		targetEmails = target.MentionEmails
	}

	switch botChannel.ChannelType {
	case msgapi.ChannelWeCom:
		if helperApp != nil && helperApp.ChannelType == msgapi.ChannelWeComApp {
			if token, err := s.weComAccessToken(ctx, *helperApp); err == nil {
				return false, s.resolveWeComUsersForPush(ctx, logger, token, *helperApp, identities, targetUsers, targetEmails)
			}
		}
		// 无自建应用辅助时，直接使用已知的 wecomUserId 或非邮箱字面量
		out := make([]string, 0)
		for _, uid := range targetUsers {
			if id := identities[uid].WeComUserID; id != "" {
				out = append(out, id)
			}
		}
		for _, e := range targetEmails {
			e = strings.TrimSpace(e)
			if e != "" && !strings.Contains(e, "@") {
				out = append(out, e)
			}
		}
		return false, out

	case msgapi.ChannelFeishu:
		if helperApp != nil && helperApp.ChannelType == msgapi.ChannelFeishuApp {
			if token, err := s.feishuTenantToken(ctx, *helperApp); err == nil {
				oids, fallbackEmails := s.resolveFeishuTargetsForPush(ctx, token, *helperApp, identities, targetUsers, targetEmails)
				return false, append(oids, fallbackEmails...)
			}
		}
		// 无飞书自建应用时：优先使用 ext.feishuOpenId，缺失时保留 email（飞书交互卡片 lark_md 原生支持 <at email=...>）
		out := make([]string, 0, len(targetUsers)+len(targetEmails))
		seen := make(map[string]struct{})
		add := func(v string) {
			v = strings.TrimSpace(v)
			if v == "" {
				return
			}
			if _, dup := seen[v]; !dup {
				seen[v] = struct{}{}
				out = append(out, v)
			}
		}
		for _, uid := range targetUsers {
			ident := identities[uid]
			if ident.FeishuOpenID != "" {
				add(ident.FeishuOpenID)
			} else if ident.Email != "" {
				add(ident.Email)
			}
		}
		for _, e := range targetEmails {
			add(e)
		}
		return false, out
	}
	return false, nil
}
