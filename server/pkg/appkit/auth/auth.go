package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"base-admin/pkg/appkit/config"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type ctxKey struct{}

// Identity 当前认证用户身份，注入到 request context。
type Identity struct {
	UserID       uuid.UUID      `json:"userId"`
	Username     string         `json:"username"`
	Nickname     string         `json:"nickname"`
	DeptID       *uuid.UUID     `json:"deptId,omitempty"`
	SessionID    string         `json:"sessionId"`
	TokenVersion int            `json:"-"`
	IsAdmin      bool           `json:"isAdmin"`
	Extra        map[string]any `json:"extra,omitempty"`
}

func IntoCtx(ctx context.Context, id *Identity) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

func FromCtx(ctx context.Context) (*Identity, bool) {
	if ctx == nil {
		return nil, false
	}
	id, ok := ctx.Value(ctxKey{}).(*Identity)
	return id, ok && id != nil
}

// Claims JWT 载荷，携带 sid 和 token_version。
type Claims struct {
	UserID       string         `json:"uid"`
	Username     string         `json:"usr"`
	Nickname     string         `json:"nick"`
	DeptID       string         `json:"did,omitempty"`
	SessionID    string         `json:"sid"`
	TokenVersion int            `json:"ver"`
	IsAdmin      bool           `json:"adm,omitempty"`
	Extra        map[string]any `json:"ext,omitempty"`
	jwt.RegisteredClaims
}

type TokenPair struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	ExpiresIn    int64  `json:"expiresIn"` // 秒
}

// JWTManager 负责 AccessToken 签发与校验。
type JWTManager struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	issuer     string
}

func NewJWTManager(cfg config.AuthConfig) *JWTManager {
	return &JWTManager{
		secret:     []byte(cfg.Secret),
		accessTTL:  cfg.AccessTTL,
		refreshTTL: cfg.RefreshTTL,
		issuer:     cfg.Issuer,
	}
}

func (m *JWTManager) AccessTTL() time.Duration  { return m.accessTTL }
func (m *JWTManager) RefreshTTL() time.Duration { return m.refreshTTL }

func (m *JWTManager) SignAccess(id Identity) (string, error) {
	now := time.Now()
	deptStr := ""
	if id.DeptID != nil {
		deptStr = id.DeptID.String()
	}
	claims := Claims{
		UserID:       id.UserID.String(),
		Username:     id.Username,
		Nickname:     id.Nickname,
		DeptID:       deptStr,
		SessionID:    id.SessionID,
		TokenVersion: id.TokenVersion,
		IsAdmin:      id.IsAdmin,
		Extra:        id.Extra,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.issuer,
			Subject:   id.UserID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.accessTTL)),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return t.SignedString(m.secret)
}

func (m *JWTManager) ParseAccess(tokenStr string) (*Identity, error) {
	t, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return m.secret, nil
	}, jwt.WithIssuer(m.issuer), jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	c, ok := t.Claims.(*Claims)
	if !ok {
		return nil, errors.New("invalid token claims")
	}
	uid, err := uuid.Parse(c.UserID)
	if err != nil {
		return nil, fmt.Errorf("invalid uid in token: %w", err)
	}
	var deptID *uuid.UUID
	if c.DeptID != "" {
		if d, err := uuid.Parse(c.DeptID); err == nil {
			deptID = &d
		}
	}
	return &Identity{
		UserID:       uid,
		Username:     c.Username,
		Nickname:     c.Nickname,
		DeptID:       deptID,
		SessionID:    c.SessionID,
		TokenVersion: c.TokenVersion,
		IsAdmin:      c.IsAdmin,
		Extra:        c.Extra,
	}, nil
}

// NewOpaqueToken 生成加密安全的随机字符串（用于 Refresh Token / Session ID）。
func NewOpaqueToken(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashPassword 使用 bcrypt 对密码哈希。
func HashPassword(plain string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// VerifyPassword 校验明文密码与哈希。
func VerifyPassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// Session 在线会话信息，存放在缓存中，用于在线用户查看、强退与 Refresh Token 轮换。
type Session struct {
	SessionID    string         `json:"sessionId"`
	UserID       uuid.UUID      `json:"userId"`
	Username     string         `json:"username"`
	Nickname     string         `json:"nickname"`
	DeptName     string         `json:"deptName"`
	TokenVersion int            `json:"tokenVersion"`
	RefreshToken string         `json:"-"`
	Extra        map[string]any `json:"extra,omitempty"`
	IP           string         `json:"ip"`
	UserAgent    string         `json:"userAgent"`
	LoginAt      time.Time      `json:"loginAt"`
	LastActiveAt time.Time      `json:"lastActiveAt"`
}

// SessionValidator 由 core 模块提供，认证中间件用它校验会话有效性与 token_version。
type SessionValidator interface {
	ValidateSession(ctx context.Context, id *Identity) error
}

// PrincipalLoader 由 core 模块提供，供 PAT/MCP 等非 JWT 认证方式按 userID 加载实时用户主体。
type PrincipalLoader interface {
	LoadPrincipal(ctx context.Context, userID uuid.UUID) (*Identity, error)
}
