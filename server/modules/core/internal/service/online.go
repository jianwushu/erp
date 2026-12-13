package service

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"base-admin/pkg/appkit/auth"
)

func (s *Service) ListOnlineSessions(ctx context.Context, username string) ([]auth.Session, error) {
	keys, err := s.k.Cache.Keys(ctx, sessionKeyPrefix)
	if err != nil {
		return nil, err
	}
	out := make([]auth.Session, 0, len(keys))
	for _, k := range keys {
		raw, err := s.k.Cache.Get(ctx, k)
		if err != nil {
			continue
		}
		var sess auth.Session
		if err := json.Unmarshal([]byte(raw), &sess); err != nil {
			continue
		}
		if username != "" && !strings.Contains(strings.ToLower(sess.Username), strings.ToLower(username)) {
			continue
		}
		out = append(out, sess)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LoginAt.After(out[j].LoginAt) })
	return out, nil
}

func (s *Service) ForceLogout(ctx context.Context, sessionID string) error {
	raw, err := s.k.Cache.Get(ctx, sessionKeyPrefix+sessionID)
	if err == nil {
		var rec storedSession
		if json.Unmarshal([]byte(raw), &rec) == nil && rec.RefreshToken != "" {
			_ = s.k.Cache.Del(ctx, refreshKeyPrefix+rec.RefreshToken)
		}
	}
	return s.k.Cache.Del(ctx, sessionKeyPrefix+sessionID)
}
