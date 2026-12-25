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

	coreapi "base-admin/modules/core/api"
	"base-admin/pkg/appkit/ext"

	"github.com/google/uuid"
)

const captchaKeyPrefix = "core:captcha:"

// ResolveCaptchaContext 在公开验证码接口中按租户编码/域名解析租户上下文，使租户级验证码开关配置生效。
// 解析失败时回退原上下文（沿用默认开启）。
func (s *Service) ResolveCaptchaContext(ctx context.Context, tenantCode, host string, platformEntry bool) context.Context {
	if s.k == nil || !s.k.HasModule("tenant") {
		return ctx
	}
	resolver := s.k.Ext.IdentityResolver.Get()
	if resolver == nil {
		return ctx
	}
	if platformEntry {
		ctx = coreapi.WithLoginEntry(ctx, coreapi.LoginEntryPlatform)
	}
	lc := &ext.LoginContext{Extra: map[string]any{
		"_host":      host,
		"tenantCode": strings.TrimSpace(tenantCode),
	}}
	resolved, err := resolver(ctx, lc)
	if err != nil {
		return ctx
	}
	return resolved
}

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

type captchaStroke struct {
	x1, y1, x2, y2 float64
}

// captchaGlyphs 用归一化坐标（0..1）定义字符笔画，避免在 SVG 中输出可被直接读取的明文算式。
var captchaGlyphs = map[rune][]captchaStroke{
	'0': {{0, 0, 1, 0}, {1, 0, 1, 0.5}, {1, 0.5, 1, 1}, {0, 1, 1, 1}, {0, 0.5, 0, 1}, {0, 0, 0, 0.5}},
	'1': {{0.65, 0.05, 0.85, 0}, {0.78, 0, 0.78, 1}, {0.55, 1, 1, 1}},
	'2': {{0, 0, 1, 0}, {1, 0, 1, 0.5}, {1, 0.5, 0, 0.5}, {0, 0.5, 0, 1}, {0, 1, 1, 1}},
	'3': {{0, 0, 1, 0}, {1, 0, 1, 1}, {0, 1, 1, 1}, {0.2, 0.5, 1, 0.5}},
	'4': {{0, 0, 0, 0.5}, {0, 0.5, 1, 0.5}, {1, 0, 1, 1}},
	'5': {{0, 0, 1, 0}, {0, 0, 0, 0.5}, {0, 0.5, 1, 0.5}, {1, 0.5, 1, 1}, {0, 1, 1, 1}},
	'6': {{0, 0, 1, 0}, {0, 0, 0, 1}, {0, 1, 1, 1}, {1, 0.5, 1, 1}, {0, 0.5, 1, 0.5}},
	'7': {{0, 0, 1, 0}, {1, 0, 0.45, 1}},
	'8': {{0, 0, 1, 0}, {1, 0, 1, 1}, {0, 1, 1, 1}, {0, 0, 0, 1}, {0, 0.5, 1, 0.5}},
	'9': {{0, 0, 1, 0}, {1, 0, 1, 1}, {0, 0, 0, 0.5}, {0, 0.5, 1, 0.5}, {0, 1, 1, 1}},
	'+': {{0.5, 0.1, 0.5, 0.9}, {0.1, 0.5, 0.9, 0.5}},
	'-': {{0.1, 0.5, 0.9, 0.5}},
	'=': {{0.1, 0.36, 0.9, 0.36}, {0.1, 0.64, 0.9, 0.64}},
	'?': {{0.1, 0.25, 0.35, 0.02}, {0.35, 0.02, 0.7, 0.02}, {0.7, 0.02, 0.9, 0.25}, {0.9, 0.25, 0.9, 0.4}, {0.9, 0.4, 0.5, 0.58}, {0.5, 0.58, 0.5, 0.72}, {0.5, 0.88, 0.5, 0.95}},
}

func renderCaptchaSVG(expr string) string {
	const (
		canvasW = 132
		canvasH = 40
		cellW   = 12.0
		cellH   = 20.0
		startX  = 8.0
		startY  = 10.0
	)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">`, canvasW, canvasH, canvasW, canvasH)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" rx="6" fill="#f1f5f9"/>`, canvasW, canvasH)
	// 干扰线
	for i := 0; i < 2; i++ {
		fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="#cbd5e1" stroke-width="1.2"/>`,
			randInt(4, 20), randInt(6, 34), randInt(110, 128), randInt(6, 34))
	}
	cursor := startX
	for _, ch := range expr {
		if ch == ' ' {
			cursor += 3.5
			continue
		}
		strokes, ok := captchaGlyphs[ch]
		if !ok {
			cursor += cellW
			continue
		}
		baseX := cursor
		baseY := startY + float64(randInt(-2, 2))
		for _, st := range strokes {
			j := func() float64 { return float64(randInt(-12, 12)) / 10.0 }
			x1 := baseX + st.x1*cellW + j()
			y1 := baseY + st.y1*cellH + j()
			x2 := baseX + st.x2*cellW + j()
			y2 := baseY + st.y2*cellH + j()
			fmt.Fprintf(&b, `<path d="M%.1f %.1f L%.1f %.1f" stroke="#1e293b" stroke-width="2" stroke-linecap="round" fill="none"/>`, x1, y1, x2, y2)
		}
		cursor += cellW + 1
	}
	// 干扰点
	for i := 0; i < 4; i++ {
		fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="1" fill="#94a3b8"/>`, randInt(6, canvasW-6), randInt(6, canvasH-6))
	}
	b.WriteString(`</svg>`)
	return b.String()
}
