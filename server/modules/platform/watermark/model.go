package watermark

import (
	"database/sql/driver"
	"encoding/json"
	"errors"

	"base-admin/pkg/appkit/pgdb"
)

const (
	defaultConfigKey = "default"

	ScopeAll     = "all"
	ScopeInclude = "include"
	ScopeExclude = "exclude"
)

// StringSlice 以 JSONB 字符串数组形式存储路径前缀列表。
type StringSlice []string

func (s StringSlice) Value() (driver.Value, error) {
	if s == nil {
		return "[]", nil
	}
	b, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (s *StringSlice) Scan(src any) error {
	if src == nil {
		*s = StringSlice{}
		return nil
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return errors.New("unsupported type for StringSlice")
	}
	if len(raw) == 0 {
		*s = StringSlice{}
		return nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	if out == nil {
		out = []string{}
	}
	*s = StringSlice(out)
	return nil
}

// WatermarkConfig 全局水印配置（每租户一条 default 记录）。
type WatermarkConfig struct {
	pgdb.BaseModel
	ConfigKey    string      `gorm:"column:config_key;size:32;not null;default:'default'" json:"configKey"`
	Enabled      bool        `gorm:"column:enabled;not null;default:false" json:"enabled"`
	ContentTpl   string      `gorm:"column:content_tpl;size:500;not null" json:"contentTpl"`
	FontSize     int         `gorm:"column:font_size;not null;default:14" json:"fontSize"`
	FontColor    string      `gorm:"column:font_color;size:32;not null" json:"fontColor"`
	Rotate       int         `gorm:"column:rotate;not null;default:-22" json:"rotate"`
	GapX         int         `gorm:"column:gap_x;not null;default:140" json:"gapX"`
	GapY         int         `gorm:"column:gap_y;not null;default:110" json:"gapY"`
	ZIndex       int         `gorm:"column:z_index;not null;default:3500" json:"zIndex"`
	Scope        string      `gorm:"column:scope;size:32;not null;default:'all'" json:"scope"`
	ExcludePaths StringSlice `gorm:"column:exclude_paths;type:jsonb;not null;default:'[]'" json:"excludePaths"`
	IncludePaths StringSlice `gorm:"column:include_paths;type:jsonb;not null;default:'[]'" json:"includePaths"`
	Remark       string      `gorm:"column:remark;size:500;not null;default:''" json:"remark"`
}

func (WatermarkConfig) TableName() string { return "sys_watermark_config" }

// SaveConfigReq 保存水印配置请求体。
type SaveConfigReq struct {
	Enabled      bool     `json:"enabled"`
	ContentTpl   string   `json:"contentTpl"`
	FontSize     int      `json:"fontSize"`
	FontColor    string   `json:"fontColor"`
	Rotate       int      `json:"rotate"`
	GapX         int      `json:"gapX"`
	GapY         int      `json:"gapY"`
	ZIndex       int      `json:"zIndex"`
	Scope        string   `json:"scope"`
	ExcludePaths []string `json:"excludePaths"`
	IncludePaths []string `json:"includePaths"`
	Remark       string   `json:"remark"`
}

// EffectiveWatermarkResp 面向所有已登录用户的精简生效水印配置。
type EffectiveWatermarkResp struct {
	Enabled      bool     `json:"enabled"`
	ContentTpl   string   `json:"contentTpl"`
	FontSize     int      `json:"fontSize"`
	FontColor    string   `json:"fontColor"`
	Rotate       int      `json:"rotate"`
	GapX         int      `json:"gapX"`
	GapY         int      `json:"gapY"`
	ZIndex       int      `json:"zIndex"`
	Scope        string   `json:"scope"`
	ExcludePaths []string `json:"excludePaths"`
	IncludePaths []string `json:"includePaths"`
}

func defaultWatermarkConfig() *WatermarkConfig {
	return &WatermarkConfig{
		ConfigKey:    defaultConfigKey,
		Enabled:      false,
		ContentTpl:   "{nickname} {username}\n{date}",
		FontSize:     14,
		FontColor:    "rgba(100, 116, 139, 0.14)",
		Rotate:       -22,
		GapX:         140,
		GapY:         110,
		ZIndex:       3500,
		Scope:        ScopeAll,
		ExcludePaths: StringSlice{},
		IncludePaths: StringSlice{},
	}
}
