package auth

import (
	"context"
	"errors"
	"time"

	"github.com/erp-base/appkit/config"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var (
	ErrInvalidToken = errors.New("invalid or expired token")
)

type Claims struct {
	UserID        uuid.UUID `json:"uid"`
	Username      string    `json:"uname"`
	Nickname      string    `json:"nick"`
	TenantID      uuid.UUID `json:"tid"`
	TenantCode    string    `json:"tcode"`
	DeptID        uuid.UUID `json:"deptId"`
	IsTenantAdmin bool      `json:"isAdmin"`
	IsPlatform    bool      `json:"isPlat"`
	jwt.RegisteredClaims
}

type Identity struct {
	UserID        uuid.UUID
	Username      string
	Nickname      string
	TenantID      uuid.UUID
	TenantCode    string
	DeptID        uuid.UUID
	IsTenantAdmin bool
	IsPlatform    bool
}

type identityCtxKey struct{}

func WithIdentity(ctx context.Context, id *Identity) context.Context {
	return context.WithValue(ctx, identityCtxKey{}, id)
}

func FromContext(ctx context.Context) (*Identity, bool) {
	if ctx == nil {
		return nil, false
	}
	id, ok := ctx.Value(identityCtxKey{}).(*Identity)
	return id, ok && id != nil
}

type JWTManager struct {
	secret        []byte
	issuer        string
	expireDur     time.Duration
	refreshWindow time.Duration
}

func NewJWTManager(cfg config.JWTConfig) *JWTManager {
	exp := cfg.ExpireMinutes
	if exp <= 0 {
		exp = 120
	}
	win := cfg.RefreshWindow
	if win <= 0 {
		win = 30
	}
	iss := cfg.Issuer
	if iss == "" {
		iss = "erp-appkit"
	}
	return &JWTManager{
		secret:        []byte(cfg.Secret),
		issuer:        iss,
		expireDur:     time.Duration(exp) * time.Minute,
		refreshWindow: time.Duration(win) * time.Minute,
	}
}

func (m *JWTManager) Issue(id Identity) (string, error) {
	now := time.Now()
	claims := Claims{
		UserID:        id.UserID,
		Username:      id.Username,
		Nickname:      id.Nickname,
		TenantID:      id.TenantID,
		TenantCode:    id.TenantCode,
		DeptID:        id.DeptID,
		IsTenantAdmin: id.IsTenantAdmin,
		IsPlatform:    id.IsPlatform,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.expireDur)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
}

// Parse 解析 JWT；若剩余有效期小于 refreshWindow 则自动签发新 Token 供 X-New-Token 无感续期。
func (m *JWTManager) Parse(tokenStr string) (*Identity, string, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrInvalidToken
		}
		return m.secret, nil
	})
	if err != nil || !token.Valid {
		return nil, "", ErrInvalidToken
	}
	claims, ok := token.Claims.(*Claims)
	if !ok {
		return nil, "", ErrInvalidToken
	}
	id := &Identity{
		UserID:        claims.UserID,
		Username:      claims.Username,
		Nickname:      claims.Nickname,
		TenantID:      claims.TenantID,
		TenantCode:    claims.TenantCode,
		DeptID:        claims.DeptID,
		IsTenantAdmin: claims.IsTenantAdmin,
		IsPlatform:    claims.IsPlatform,
	}
	var refreshed string
	if claims.ExpiresAt != nil && time.Until(claims.ExpiresAt.Time) < m.refreshWindow {
		refreshed, _ = m.Issue(*id)
	}
	return id, refreshed, nil
}
