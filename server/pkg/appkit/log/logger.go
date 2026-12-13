package log

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"base-admin/pkg/appkit/config"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

type ctxKey struct{}

// New 创建 Zap Logger；未配置 dir 时输出到 stdout，配置了 dir 时同时写滚动文件。
func New(cfg config.LogConfig) *zap.Logger {
	level := parseLevel(cfg.Level)

	encCfg := zap.NewProductionEncoderConfig()
	encCfg.EncodeTime = zapcore.ISO8601TimeEncoder
	encCfg.TimeKey = "time"
	encCfg.MessageKey = "msg"
	encoder := zapcore.NewJSONEncoder(encCfg)

	cores := []zapcore.Core{
		zapcore.NewCore(encoder, zapcore.AddSync(os.Stdout), level),
	}

	if strings.TrimSpace(cfg.Dir) != "" {
		_ = os.MkdirAll(cfg.Dir, 0o755)
		rotator := &lumberjack.Logger{
			Filename:   filepath.Join(cfg.Dir, "server.log"),
			MaxSize:    cfg.MaxSizeMB,
			MaxBackups: cfg.MaxBackups,
			MaxAge:     cfg.MaxAgeDays,
			Compress:   true,
		}
		cores = append(cores, zapcore.NewCore(encoder, zapcore.AddSync(rotator), level))
	}

	return zap.New(zapcore.NewTee(cores...), zap.AddCaller())
}

func parseLevel(s string) zapcore.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return zapcore.DebugLevel
	case "warn", "warning":
		return zapcore.WarnLevel
	case "error":
		return zapcore.ErrorLevel
	default:
		return zapcore.InfoLevel
	}
}

// IntoCtx 将带字段的 logger 写入 ctx。
func IntoCtx(ctx context.Context, l *zap.Logger) context.Context {
	return context.WithValue(ctx, ctxKey{}, l)
}

// FromCtx 从 ctx 取出 logger，未设置时返回 nop logger。
func FromCtx(ctx context.Context) *zap.Logger {
	if ctx != nil {
		if l, ok := ctx.Value(ctxKey{}).(*zap.Logger); ok && l != nil {
			return l
		}
	}
	return zap.NewNop()
}

// WithFields 向 ctx 中的 logger 追加上下文字段（traceId / uid / tid 等）。
func WithFields(ctx context.Context, fields ...zap.Field) context.Context {
	return IntoCtx(ctx, FromCtx(ctx).With(fields...))
}
