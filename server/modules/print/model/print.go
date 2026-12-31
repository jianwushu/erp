package model

import (
	"encoding/json"
	"time"

	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// PrintTemplate 打印模板实体（覆盖普通单据模板、套打模板、热敏标签模板）。
type PrintTemplate struct {
	pgdb.BaseModel
	Code          string          `gorm:"column:code;size:64;not null"`
	Name          string          `gorm:"column:name;size:128;not null"`
	BizType       string          `gorm:"column:biz_type;size:64;not null"`
	TemplateType  string          `gorm:"column:template_type;size:16;not null;default:doc"`
	Engine        string          `gorm:"column:engine;size:32;not null;default:hiprint"`
	PaperWidthMM  decimal.Decimal `gorm:"column:paper_width_mm;type:numeric(8,2);not null;default:210"`
	PaperHeightMM decimal.Decimal `gorm:"column:paper_height_mm;type:numeric(8,2);not null;default:297"`
	Orientation   string          `gorm:"column:orientation;size:16;not null;default:portrait"`
	BgFileID      *uuid.UUID      `gorm:"column:bg_file_id;type:uuid"`
	BgOpacity     int             `gorm:"column:bg_opacity;not null;default:45"`
	OffsetXMM     decimal.Decimal `gorm:"column:offset_x_mm;type:numeric(6,2);not null;default:0"`
	OffsetYMM     decimal.Decimal `gorm:"column:offset_y_mm;type:numeric(6,2);not null;default:0"`
	LabelConfig   json.RawMessage `gorm:"column:label_config;type:jsonb;not null;default:'{}'"`
	SchemaJSON    json.RawMessage `gorm:"column:schema_json;type:jsonb;not null;default:'{}'"`
	IsDefault     bool            `gorm:"column:is_default;not null;default:false"`
	IsSystem      bool            `gorm:"column:is_system;not null;default:false"`
	Status        int16           `gorm:"column:status;not null;default:1"`
	Version       int             `gorm:"column:version;not null;default:1"`
	Remark        string          `gorm:"column:remark;size:500;not null;default:''"`
}

func (PrintTemplate) TableName() string { return "print_template" }

// PrintLog 打印审计日志实体（不可变流水表，无软删除）。
type PrintLog struct {
	ID              uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	TemplateID      uuid.UUID `gorm:"column:template_id;type:uuid;not null"`
	TemplateName    string    `gorm:"column:template_name;size:128;not null"`
	TemplateVersion int       `gorm:"column:template_version;not null;default:1"`
	BizType         string    `gorm:"column:biz_type;size:64;not null"`
	BizID           string    `gorm:"column:biz_id;size:64;not null"`
	BizNo           string    `gorm:"column:biz_no;size:128;not null;default:''"`
	Copies          int       `gorm:"column:copies;not null;default:1"`
	PrintMode       string    `gorm:"column:print_mode;size:16;not null;default:browser"`
	PrinterName     string    `gorm:"column:printer_name;size:128;not null;default:''"`
	OperatorID      uuid.UUID `gorm:"column:operator_id;type:uuid;not null"`
	OperatorName    string    `gorm:"column:operator_name;size:64;not null;default:''"`
	PrintedAt       time.Time `gorm:"column:printed_at;not null;autoCreateTime"`
}

func (PrintLog) TableName() string { return "print_log" }
