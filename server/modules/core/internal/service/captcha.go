package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const captchaKeyPrefix = "core:captcha:"

type CaptchaResult struct {
	Enabled   bool   `json:"enabled"`
	CaptchaID string `json:"captchaId,omitempty"`
	Image     string `json:"image,omitempty"`
}

func (s *Service) GenerateCaptcha(ctx context.Context) (*CaptchaResult, error) {
	if !s.GetConfigBool(ctx, "sys.captcha.enabled", true) {
		return &CaptchaResult{Enabled: false}, nil
	}
	a, b := randInt(1, 20), randInt(1, 20)
	op, ans := "+", a+b
	if randInt(0, 1) == 1 {
		if a < b {
			a, b = b, a
		}
		op, ans = "-", a-b
	}
	svg := renderCaptchaSVG(fmt.Sprintf("%d %s %d = ?", a, op, b))
	id := uuid.NewString()
	if err := s.k.Cache.Set(ctx, captchaKeyPrefix+id, strconv.Itoa(ans), 3*time.Minute); err != nil {
		return nil, err
	}
	return &CaptchaResult{
		Enabled:   true,
		CaptchaID: id,
		Image:     "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg)),
	}, nil
}

func (s *Service) VerifyCaptcha(ctx context.Context, id, code string) bool {
	if !s.GetConfigBool(ctx, "sys.captcha.enabled", true) {
		return true
	}
	if strings.TrimSpace(id) == "" || strings.TrimSpace(code) == "" {
		return false
	}
	key := captchaKeyPrefix + id
	expected, err := s.k.Cache.Get(ctx, key)
	_ = s.k.Cache.Del(ctx, key)
	return err == nil && strings.TrimSpace(code) == expected
}

func randInt(min, max int) int {
	if max <= min {
		return min
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max-min+1)))
	if err != nil {
		return min
	}
	return min + int(n.Int64())
}

func renderCaptchaSVG(expr string) string {
	l1y1, l1y2 := randInt(8, 36), randInt(8, 36)
	l2y1, l2y2 := randInt(8, 36), randInt(8, 36)
	rot := randInt(-5, 5)
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="128" height="40" viewBox="0 0 128 40">
<rect width="128" height="40" rx="6" fill="#f1f5f9"/>
<line x1="6" y1="%d" x2="122" y2="%d" stroke="#cbd5e1" stroke-width="1.5"/>
<line x1="6" y1="%d" x2="122" y2="%d" stroke="#94a3b8" stroke-width="1" stroke-dasharray="4 3"/>
<text x="64" y="26" text-anchor="middle" font-family="monospace,sans-serif" font-size="18" font-weight="700" fill="#1e293b" transform="rotate(%d 64 20)">%s</text>
</svg>`, l1y1, l1y2, l2y1, l2y2, rot, expr)
}
