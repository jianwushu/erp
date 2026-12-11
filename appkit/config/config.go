package config

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

// BaseConfig 系统底座通用配置，业务应用可通过结构体嵌入扩展自身配置。
type BaseConfig struct {
	Server   ServerConfig   `mapstructure:"server"`
	Platform PostgresConfig `mapstructure:"platform_db"`
	SharedDB PostgresConfig `mapstructure:"shared_db"`
	Redis    RedisConfig    `mapstructure:"redis"`
	JWT      JWTConfig      `mapstructure:"jwt"`
	Tenant   TenantConfig   `mapstructure:"tenant"`
	Log      LogConfig      `mapstructure:"log"`
}

type ServerConfig struct {
	Addr         string `mapstructure:"addr"`
	Mode         string `mapstructure:"mode"` // debug / release / test
	ReadTimeout  int    `mapstructure:"read_timeout"`
	WriteTimeout int    `mapstructure:"write_timeout"`
}

type PostgresConfig struct {
	Host         string `mapstructure:"host"`
	Port         int    `mapstructure:"port"`
	DBName       string `mapstructure:"db_name"`
	Schema       string `mapstructure:"schema"` // 默认 public；本项目使用 erp
	User         string `mapstructure:"user"`
	Password     string `mapstructure:"password"`
	SSLMode      string `mapstructure:"ssl_mode"`
	TimeZone     string `mapstructure:"time_zone"`
	MaxOpenConns int    `mapstructure:"max_open_conns"`
	MaxIdleConns int    `mapstructure:"max_idle_conns"`
}

func (c PostgresConfig) DSN() string {
	ssl := c.SSLMode
	if ssl == "" {
		ssl = "disable"
	}
	tz := c.TimeZone
	if tz == "" {
		tz = "UTC"
	}
	port := c.Port
	if port == 0 {
		port = 5432
	}
	dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s TimeZone=%s",
		c.Host, port, c.User, c.Password, c.DBName, ssl, tz)
	if c.Schema != "" && c.Schema != "public" {
		dsn += fmt.Sprintf(" search_path=%s,public", c.Schema)
	}
	return dsn
}

type RedisConfig struct {
	Addr      string `mapstructure:"addr"`
	Password  string `mapstructure:"password"`
	DB        int    `mapstructure:"db"`
	KeyPrefix string `mapstructure:"key_prefix"`
}

type JWTConfig struct {
	Secret        string `mapstructure:"secret"`
	Issuer        string `mapstructure:"issuer"`
	ExpireMinutes int    `mapstructure:"expire_minutes"` // 默认 120
	RefreshWindow int    `mapstructure:"refresh_window"` // 剩余不足 N 分钟触发无感续期，默认 30
}

type TenantConfig struct {
	Mode           string `mapstructure:"mode"`             // disabled / shared / hybrid
	CryptoKey      string `mapstructure:"crypto_key"`       // 32 字节 AES-256-GCM 密钥（加密独立库密码）
	PoolIdleMin    int    `mapstructure:"pool_idle_min"`    // 独立库连接池闲置回收分钟数
	MaxDedicatedDB int    `mapstructure:"max_dedicated_db"` // 最大活跃独立库连接池数
}

type LogConfig struct {
	Level      string `mapstructure:"level"` // debug / info / warn / error
	Filename   string `mapstructure:"filename"`
	MaxSizeMB  int    `mapstructure:"max_size_mb"`
	MaxBackups int    `mapstructure:"max_backups"`
	MaxAgeDays int    `mapstructure:"max_age_days"`
	Console    bool   `mapstructure:"console"`
}

// Load 加载 YAML 配置文件，并支持环境变量（如 ERP_SERVER_ADDR）覆盖。
func Load[T any](path string, envPrefix string) (*T, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")
	if envPrefix != "" {
		v.SetEnvPrefix(envPrefix)
		v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
		v.AutomaticEnv()
	}
	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	var out T
	if err := v.Unmarshal(&out); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	return &out, nil
}
