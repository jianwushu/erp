package config

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config 是底座基础配置，各模块的配置段通过 Raw(section, dst) 读取。
type Config struct {
	Server   ServerConfig   `mapstructure:"server"`
	Deploy   string         `mapstructure:"deploy"` // single | cluster
	Database DatabaseConfig `mapstructure:"database"`
	Redis    RedisConfig    `mapstructure:"redis"`
	Auth     AuthConfig     `mapstructure:"auth"`
	I18n     I18nConfig     `mapstructure:"i18n"`
	Log      LogConfig      `mapstructure:"log"`

	v *viper.Viper
}

type I18nConfig struct {
	DefaultLocale    string   `mapstructure:"defaultLocale"`
	SupportedLocales []string `mapstructure:"supportedLocales"`
}

type ServerConfig struct {
	Addr        string   `mapstructure:"addr"`
	Mode        string   `mapstructure:"mode"`        // debug | release
	MaxBodyMB   int      `mapstructure:"maxBodyMB"`   // 单请求体大小上限（MB），默认 32
	CORSOrigins []string `mapstructure:"corsOrigins"` // 跨域来源白名单；留空仅同源，["*"] 放行任意来源
}

type DatabaseConfig struct {
	DSN             string                      `mapstructure:"dsn"`
	MaxOpenConns    int                         `mapstructure:"maxOpenConns"`
	MaxIdleConns    int                         `mapstructure:"maxIdleConns"`
	ConnMaxLifetime time.Duration               `mapstructure:"connMaxLifetime"`
	LogSQL          bool                        `mapstructure:"logSQL"`
	Extras          map[string]DataSourceConfig `mapstructure:"extras"`
}

// DataSourceConfig 静态扩展数据源配置（读写分离从库、报表库、外部库等）。
type DataSourceConfig struct {
	DSN             string        `mapstructure:"dsn"`
	MaxOpenConns    int           `mapstructure:"maxOpenConns"`
	MaxIdleConns    int           `mapstructure:"maxIdleConns"`
	ConnMaxLifetime time.Duration `mapstructure:"connMaxLifetime"`
	LogSQL          bool          `mapstructure:"logSQL"`
	ReadOnly        bool          `mapstructure:"readOnly"` // 只读保护，禁止写操作
	RLS             bool          `mapstructure:"rls"`      // 是否应用租户 RLS（默认 false）
}

type RedisConfig struct {
	Addr     string `mapstructure:"addr"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

type AuthConfig struct {
	Secret     string        `mapstructure:"secret"`
	AccessTTL  time.Duration `mapstructure:"accessTTL"`
	RefreshTTL time.Duration `mapstructure:"refreshTTL"`
	Issuer     string        `mapstructure:"issuer"`
}

type LogConfig struct {
	Level      string `mapstructure:"level"` // debug | info | warn | error
	Dir        string `mapstructure:"dir"`
	MaxSizeMB  int    `mapstructure:"maxSizeMB"`
	MaxBackups int    `mapstructure:"maxBackups"`
	MaxAgeDays int    `mapstructure:"maxAgeDays"`
}

// knownTopKeys 用于启动时检查未注册模块的配置段并给出告警。
var knownTopKeys = map[string]bool{
	"server":   true,
	"deploy":   true,
	"database": true,
	"redis":    true,
	"auth":     true,
	"i18n":     true,
	"log":      true,
}

// Load 加载配置文件并应用 BA_ 前缀的环境变量覆盖。
func Load(path string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")
	v.SetEnvPrefix("BA")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	setDefaults(v)
	bindEnvKeys(v)

	if path != "" {
		if err := v.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("read config %q: %w", path, err)
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	cfg.v = v

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("server.addr", ":8080")
	v.SetDefault("server.mode", "release")
	v.SetDefault("server.maxBodyMB", 32)
	v.SetDefault("deploy", "single")
	v.SetDefault("database.maxOpenConns", 50)
	v.SetDefault("database.maxIdleConns", 10)
	v.SetDefault("database.connMaxLifetime", 30*time.Minute)
	v.SetDefault("auth.accessTTL", 30*time.Minute)
	v.SetDefault("auth.refreshTTL", 168*time.Hour)
	v.SetDefault("auth.issuer", "base-admin")
	v.SetDefault("i18n.defaultLocale", "zh-CN")
	v.SetDefault("i18n.supportedLocales", []string{"zh-CN", "en-US"})
	v.SetDefault("log.level", "info")
	v.SetDefault("log.dir", "")
	v.SetDefault("log.maxSizeMB", 50)
	v.SetDefault("log.maxBackups", 7)
	v.SetDefault("log.maxAgeDays", 30)
}

func bindEnvKeys(v *viper.Viper) {
	for _, k := range []string{
		"server.addr", "server.mode", "server.maxBodyMB", "deploy",
		"database.dsn", "database.maxOpenConns", "database.maxIdleConns", "database.logSQL",
		"redis.addr", "redis.password", "redis.db",
		"auth.secret", "auth.accessTTL", "auth.refreshTTL", "auth.issuer",
		"log.level", "log.dir",
		"i18n.defaultLocale",
	} {
		_ = v.BindEnv(k)
	}
}

// Validate 启动时校验必填项与部署一致性。
func (c *Config) Validate() error {
	var errs []string
	if c.Server.Mode == "" {
		errs = append(errs, "server.mode 不能为空，必须为 debug、release 或 test")
	} else if c.Server.Mode != "debug" && c.Server.Mode != "release" && c.Server.Mode != "test" {
		errs = append(errs, fmt.Sprintf("server.mode 必须为 debug、release 或 test，当前为 %q", c.Server.Mode))
	}
	if c.Server.MaxBodyMB < 0 {
		errs = append(errs, "server.maxBodyMB 不能为负数")
	}
	if c.Deploy != "single" && c.Deploy != "cluster" {
		errs = append(errs, fmt.Sprintf("deploy 必须为 single 或 cluster，当前为 %q", c.Deploy))
	}
	if strings.TrimSpace(c.Database.DSN) == "" {
		errs = append(errs, "database.dsn 不能为空（可通过环境变量 BA_DATABASE_DSN 注入）")
	}
	secret := strings.TrimSpace(c.Auth.Secret)
	if secret == "" {
		errs = append(errs, "auth.secret 不能为空（可通过环境变量 BA_AUTH_SECRET 注入）")
	} else if c.Server.Mode != "debug" && c.Server.Mode != "test" && (len(secret) < 16 || strings.Contains(secret, "change-me-in-production")) {
		errs = append(errs, "release 模式下 auth.secret 长度不得小于 16 且不可使用示例占位值")
	}
	if c.Auth.AccessTTL < 0 {
		errs = append(errs, "auth.accessTTL 不能为负数")
	}
	if c.Auth.RefreshTTL < 0 {
		errs = append(errs, "auth.refreshTTL 不能为负数")
	}
	if c.Deploy == "cluster" && strings.TrimSpace(c.Redis.Addr) == "" {
		errs = append(errs, "deploy=cluster 时必须配置 redis.addr")
	}
	for rawName, ds := range c.Database.Extras {
		name := strings.TrimSpace(rawName)
		if name == "" || name == "default" {
			errs = append(errs, fmt.Sprintf("database.extras 名称非法或与主库冲突: %q", rawName))
			continue
		}
		if strings.TrimSpace(ds.DSN) == "" {
			errs = append(errs, fmt.Sprintf("database.extras.%s.dsn 不能为空", name))
		}
	}
	if len(errs) > 0 {
		return errors.New("配置校验失败: " + strings.Join(errs, "; "))
	}
	return nil
}

// Section 将指定模块的配置段反序列化到 dst；未配置时保持 dst 默认值不变。
func (c *Config) Section(name string, dst any) error {
	if c.v == nil || !c.v.IsSet(name) {
		return nil
	}
	sub := c.v.Sub(name)
	if sub == nil {
		return nil
	}
	return sub.Unmarshal(dst)
}

// UnknownSections 返回配置中出现但不在底座核心段且未注册的顶层段名。
func (c *Config) UnknownSections(registeredModules map[string]bool) []string {
	if c.v == nil {
		return nil
	}
	var out []string
	for k := range c.v.AllSettings() {
		if knownTopKeys[k] || registeredModules[k] {
			continue
		}
		out = append(out, k)
	}
	return out
}
