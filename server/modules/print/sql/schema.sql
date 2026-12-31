-- print 打印模块表结构（PostgreSQL，无 tenant_id；需租户隔离时额外执行 tenant.sql）

CREATE TABLE IF NOT EXISTS print_template (
  id              UUID          PRIMARY KEY,
  code            VARCHAR(64)   NOT NULL,
  name            VARCHAR(128)  NOT NULL,
  biz_type        VARCHAR(64)   NOT NULL,
  template_type   VARCHAR(16)   NOT NULL DEFAULT 'doc',
  engine          VARCHAR(32)   NOT NULL DEFAULT 'hiprint',
  paper_width_mm  NUMERIC(8,2)  NOT NULL DEFAULT 210.00,
  paper_height_mm NUMERIC(8,2)  NOT NULL DEFAULT 297.00,
  orientation     VARCHAR(16)   NOT NULL DEFAULT 'portrait',
  bg_file_id      UUID,
  bg_opacity      INTEGER       NOT NULL DEFAULT 45,
  offset_x_mm     NUMERIC(6,2)  NOT NULL DEFAULT 0.00,
  offset_y_mm     NUMERIC(6,2)  NOT NULL DEFAULT 0.00,
  label_config    JSONB         NOT NULL DEFAULT '{}'::jsonb,
  schema_json     JSONB         NOT NULL DEFAULT '{}'::jsonb,
  is_default      BOOLEAN       NOT NULL DEFAULT FALSE,
  is_system       BOOLEAN       NOT NULL DEFAULT FALSE,
  status          SMALLINT      NOT NULL DEFAULT 1,
  version         INTEGER       NOT NULL DEFAULT 1,
  remark          VARCHAR(500)  NOT NULL DEFAULT '',
  created_by      UUID,
  created_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  updated_by      UUID,
  updated_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
  deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_print_template_code
  ON print_template (code) WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uk_print_template_biz_default
  ON print_template (biz_type) WHERE deleted_at IS NULL AND is_default = TRUE;

CREATE INDEX IF NOT EXISTS idx_print_template_biz_type
  ON print_template (biz_type, status) WHERE deleted_at IS NULL;

COMMENT ON TABLE  print_template                 IS '打印模板定义表（普通单据/套打/热敏标签）';
COMMENT ON COLUMN print_template.id              IS '主键 UUIDv7';
COMMENT ON COLUMN print_template.code            IS '模板编码（唯一）';
COMMENT ON COLUMN print_template.name            IS '模板名称';
COMMENT ON COLUMN print_template.biz_type        IS '业务打印类型标识（如 pur.order / sal.outbound / mdm.item_label）';
COMMENT ON COLUMN print_template.template_type   IS '模板类型：doc普通单据 / overlay套打 / label热敏标签';
COMMENT ON COLUMN print_template.engine          IS '渲染引擎标识（默认 hiprint，预留 pdf / zpl）';
COMMENT ON COLUMN print_template.paper_width_mm  IS '纸张物理宽度（毫米）';
COMMENT ON COLUMN print_template.paper_height_mm IS '纸张物理高度（毫米）';
COMMENT ON COLUMN print_template.orientation     IS '纸张方向：portrait纵向 / landscape横向';
COMMENT ON COLUMN print_template.bg_file_id      IS '套打扫描底图文件ID（关联 file_object.id）';
COMMENT ON COLUMN print_template.bg_opacity      IS '设计态套打底图透明度（0-100）';
COMMENT ON COLUMN print_template.offset_x_mm     IS '模板级全局水平偏移校准（毫米，正数向右）';
COMMENT ON COLUMN print_template.offset_y_mm     IS '模板级全局垂直偏移校准（毫米，正数向下）';
COMMENT ON COLUMN print_template.label_config    IS '标签多排联打配置 JSON（cols/gapXMm/gapYMm/marginLeftMm/marginTopMm）';
COMMENT ON COLUMN print_template.schema_json     IS '可视化设计器模板结构 JSON（含画布面板与元素列表）';
COMMENT ON COLUMN print_template.is_default      IS '是否为该业务类型的默认模板';
COMMENT ON COLUMN print_template.is_system       IS '是否系统预置模板（不可直接删除）';
COMMENT ON COLUMN print_template.status          IS '状态：1启用 0停用';
COMMENT ON COLUMN print_template.version         IS '乐观锁与模板版本号';
COMMENT ON COLUMN print_template.remark          IS '备注说明';
COMMENT ON COLUMN print_template.created_by      IS '创建人ID';
COMMENT ON COLUMN print_template.created_at      IS '创建时间';
COMMENT ON COLUMN print_template.updated_by      IS '更新人ID';
COMMENT ON COLUMN print_template.updated_at      IS '更新时间';
COMMENT ON COLUMN print_template.deleted_at      IS '软删除时间';

CREATE TABLE IF NOT EXISTS print_log (
  id               UUID          PRIMARY KEY,
  template_id      UUID          NOT NULL,
  template_name    VARCHAR(128)  NOT NULL,
  template_version INTEGER       NOT NULL DEFAULT 1,
  biz_type         VARCHAR(64)   NOT NULL,
  biz_id           VARCHAR(64)   NOT NULL,
  biz_no           VARCHAR(128)  NOT NULL DEFAULT '',
  copies           INTEGER       NOT NULL DEFAULT 1,
  print_mode       VARCHAR(16)   NOT NULL DEFAULT 'browser',
  printer_name     VARCHAR(128)  NOT NULL DEFAULT '',
  operator_id      UUID          NOT NULL,
  operator_name    VARCHAR(64)   NOT NULL DEFAULT '',
  printed_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_print_log_biz
  ON print_log (biz_type, biz_id, printed_at DESC);

CREATE INDEX IF NOT EXISTS idx_print_log_printed_at
  ON print_log (printed_at DESC);

COMMENT ON TABLE  print_log                  IS '打印审计日志表（不可变流水，用于打印次数统计与防重打提醒）';
COMMENT ON COLUMN print_log.id               IS '主键 UUIDv7';
COMMENT ON COLUMN print_log.template_id      IS '使用的打印模板ID';
COMMENT ON COLUMN print_log.template_name    IS '打印时的模板名称快照';
COMMENT ON COLUMN print_log.template_version IS '打印时的模板版本号快照';
COMMENT ON COLUMN print_log.biz_type         IS '业务打印类型标识';
COMMENT ON COLUMN print_log.biz_id           IS '业务单据或主数据记录ID';
COMMENT ON COLUMN print_log.biz_no           IS '业务单号或编码快照';
COMMENT ON COLUMN print_log.copies           IS '本次打印份数';
COMMENT ON COLUMN print_log.print_mode       IS '输出方式：browser浏览器 / client静默客户端 / pdf导出PDF';
COMMENT ON COLUMN print_log.printer_name     IS '目标打印机名称（静默模式记录）';
COMMENT ON COLUMN print_log.operator_id      IS '打印操作人ID';
COMMENT ON COLUMN print_log.operator_name    IS '打印操作人姓名快照';
COMMENT ON COLUMN print_log.printed_at       IS '打印时间';
