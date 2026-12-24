package bill

import (
	"context"
	"strings"

	"base-admin/modules/bill/api"
	"base-admin/modules/bill/internal/handler"
	"base-admin/modules/bill/internal/service"
	"base-admin/modules/bill/locales"
	msgapi "base-admin/modules/platform/api"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

// Module ERP 单据中台与业务流程编排模块。
type Module struct {
	svc *service.Service
	h   *handler.Handler
}

// New 创建 bill 模块实例，可选注入 message.Sender 以支持业务流程编排内置 notify 动作。
func New(msgSender ...msgapi.Sender) *Module {
	var sender msgapi.Sender
	if len(msgSender) > 0 {
		sender = msgSender[0]
	}
	svc := service.New(sender)
	return &Module{
		svc: svc,
		h:   handler.New(svc),
	}
}

func (m *Module) Name() string { return "bill" }

func (m *Module) DependsOn() []string { return []string{"core"} }

// API 返回供业务模块（mdm/inv/pur/sal/mfg）依赖的 api.Service。
func (m *Module) API() api.Service { return m.svc }

// WithFileService 注入 platform/file 对外服务契约，启用单据凭证附件能力。
func (m *Module) WithFileService(svc msgapi.Service) *Module {
	m.svc.SetFileService(svc)
	return m
}

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}
	m.svc.BindKernel(k)

	// 向 /api/v1/system/auth/me 注入当前用户的 erp:field:* 字段权限集合（对齐 docs/14 §3.2）
	k.Ext.MeExtender.Add(m.Name(), func(_ context.Context, resp map[string]any) error {
		allFields := []string{
			PermFieldPurPrice.Code,
			PermFieldSalPrice.Code,
			PermFieldInvCost.Code,
			PermFieldMargin.Code,
			PermFieldPartnerContact.Code,
		}
		if isAdmin, _ := resp["isAdmin"].(bool); isAdmin {
			resp["erpFieldPerms"] = allFields
			return nil
		}
		owned := make([]string, 0, len(allFields))
		if perms, ok := resp["permissions"].([]string); ok {
			for _, p := range perms {
				if strings.HasPrefix(p, "erp:field:") {
					owned = append(owned, p)
				}
			}
		}
		resp["erpFieldPerms"] = owned
		return nil
	})

	// 新建租户时自动初始化单据中台预置 BOTP 转换规则
	k.Ext.TenantInitHook.Add(m.Name(), m.svc.InitTenant)

	// WP-20 注册 erp.bill.trace 只读 Tool 与 erp://dicts/all Resource
	m.registerMCPTools(k)
	return nil
}

func (m *Module) Start(ctx context.Context) error {
	return m.svc.Start(ctx)
}

func (m *Module) Stop(ctx context.Context) error {
	return m.svc.Stop(ctx)
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "bill",
		SchemaFile: "server/modules/bill/sql/schema.sql",
		SeedFile:   "server/modules/bill/sql/seed.sql",
		TenantFile: "server/modules/bill/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{
				Name:    "bill_code_rule",
				Columns: []string{"id", "bill_type", "name", "prefix", "date_fmt", "seq_len", "reset_policy", "allow_gap", "version"},
				Tenant:  true,
			},
			{
				Name:    "bill_code_seq",
				Columns: []string{"id", "rule_code", "scope_key", "seq"},
				Tenant:  true,
			},
			{
				Name:    "bill_convert_rule",
				Columns: []string{"id", "rule_code", "name", "src_type", "tgt_type", "enabled", "merge_policy", "split_policy", "over_tolerance", "require_src_approved", "field_mapping", "version"},
				Tenant:  true,
			},
			{
				Name:    "bill_link",
				Columns: []string{"id", "src_type", "src_id", "src_line_id", "tgt_type", "tgt_id", "tgt_line_id", "qty", "rule_code", "tgt_status"},
				Tenant:  true,
			},
			{
				Name:    "bill_param",
				Columns: []string{"id", "param_key", "module", "name", "value_type", "param_value", "options", "version"},
				Tenant:  true,
			},
			{
				Name:    "bill_doc_log",
				Columns: []string{"id", "bill_type", "bill_id", "bill_no", "action", "from_status", "to_status", "source_channel", "operator_id", "comment"},
				Tenant:  true,
			},
			{
				Name:    "bill_reconcile_log",
				Columns: []string{"id", "run_no", "trigger_type", "status", "total_checks", "passed_checks", "diff_count", "duration_ms", "items", "started_at", "finished_at"},
				Tenant:  true,
			},
			{
				Name:    "bill_ai_draft",
				Columns: []string{"id", "bill_type", "bill_id", "bill_no", "title", "tool_name", "token_name", "prompt_summary", "confirm_url", "status", "confirmed_by", "confirmed_at"},
				Tenant:  true,
			},
			{
				Name:    "bill_attachment",
				Columns: []string{"id", "bill_type", "bill_id", "file_id", "category", "doc_no", "doc_date", "amount", "file_name", "mime_type", "size_bytes", "has_thumb", "remark", "uploaded_by", "uploaded_by_name"},
				Tenant:  true,
			},
			{
				Name:    "bill_voucher",
				Columns: []string{"id", "category", "doc_no", "code_mode", "status", "doc_date", "amount", "file_id", "file_name", "mime_type", "size_bytes", "has_thumb", "remark", "dept_id", "uploaded_by", "uploaded_by_name"},
				Tenant:  true,
			},
			{
				Name:    "bill_voucher_ref",
				Columns: []string{"id", "voucher_id", "bill_type", "bill_id", "bill_no", "created_by", "created_at"},
				Tenant:  true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/bill")

	g.GET("/types", m.h.ListBillTypes)
	g.GET("/trace", m.h.Trace)
	g.GET("/trace/detail", m.h.TraceDetail)

	g.GET("/code-rules", r.Perm(PermCodeRuleList), m.h.ListCodeRules)
	g.PUT("/code-rules/:billType", r.Perm(PermCodeRuleEdit), r.OperLog("单据编码规则", httpx.OpUpdate), m.h.UpsertCodeRule)
	g.POST("/code-rules/preview", r.Perm(PermCodeRuleList), m.h.PreviewCodeRule)

	g.GET("/convert-rules", r.Perm(PermConvertRuleList), m.h.ListConvertRules)
	g.PUT("/convert-rules", r.Perm(PermConvertRuleEdit), r.OperLog("单据转换规则", httpx.OpUpdate), m.h.UpsertConvertRule)

	g.GET("/params", r.Perm(PermParamList), m.h.ListParams)
	g.PUT("/params/:key", r.Perm(PermParamEdit), r.OperLog("业务参数", httpx.OpUpdate), m.h.UpsertParam)

	g.GET("/doc-logs", m.h.ListDocLogs)

	// WP-21 供应链驾驶舱与每日对账
	g.GET("/dashboard", r.Perm(PermDashboardView), m.h.GetDashboard)
	g.GET("/reconcile", r.Perm(PermReconcileList), m.h.ListReconcileLogs)
	g.GET("/reconcile/:id", r.Perm(PermReconcileList), m.h.GetReconcileLog)
	g.POST("/reconcile/run", r.Perm(PermReconcileRun), r.OperLog("执行每日对账", httpx.OpOther), m.h.RunReconcile)

	// WP-20 Web 端 AI 草稿箱与人工确认流
	g.GET("/ai-drafts", r.Perm(PermAIDraftList), m.h.ListAIDrafts)
	g.POST("/ai-drafts/:id/confirm", r.Perm(PermAIDraftConfirm), r.OperLog("确认AI草稿", httpx.OpUpdate), m.h.ConfirmAIDraft)
	g.POST("/ai-drafts/:id/void", r.Perm(PermAIDraftConfirm), r.OperLog("作废AI草稿", httpx.OpUpdate), m.h.VoidAIDraft)

	// 单据凭证附件（保留兼容）
	g.GET("/attachments", m.h.ListAttachments)
	g.GET("/attachments/counts", m.h.CountAttachments)
	g.POST("/attachments", r.Perm(PermAttachmentUpload), r.OperLog("上传单据凭证附件", httpx.OpCreate), m.h.UploadAttachment)
	g.POST("/attachments/link-file", r.Perm(PermAttachmentUpload), r.OperLog("关联单据凭证附件", httpx.OpCreate), m.h.LinkAttachmentFile)
	g.PUT("/attachments/:id", r.Perm(PermAttachmentUpload), r.OperLog("编辑单据凭证附件", httpx.OpUpdate), m.h.UpdateAttachment)
	g.DELETE("/attachments/:id", r.OperLog("删除单据凭证附件", httpx.OpDelete), m.h.DeleteAttachment)

	// 票据与合同台账（外部台账权限 bill:voucher:* 高于单据内附件权限 bill:attachment:*；支持先生成合同编号、后补传扫描件、一证多单、批量删除与完结态锁定）
	g.GET("/vouchers", r.Perm(PermVoucherList), m.h.ListVouchers)
	g.GET("/vouchers/by-bill", m.h.ListVouchersByBill)
	g.GET("/vouchers/counts", m.h.CountVouchers)
	g.POST("/vouchers/quick-contract", r.OperLog("生成合同编号", httpx.OpCreate), m.h.QuickGenerateContract)
	g.POST("/vouchers", r.OperLog("登记或上传票据/合同", httpx.OpCreate), m.h.CreateVoucher)
	g.POST("/vouchers/:id/file", r.OperLog("补传或替换票据文件", httpx.OpUpdate), m.h.UploadVoucherFile)
	g.PUT("/vouchers/:id", r.OperLog("编辑票据/合同信息", httpx.OpUpdate), m.h.UpdateVoucher)
	g.POST("/vouchers/:id/refs", r.Perm(PermVoucherEdit), r.OperLog("关联业务单据", httpx.OpUpdate), m.h.AddVoucherRef)
	g.DELETE("/vouchers/:id/refs/:refId", r.Perm(PermVoucherEdit), r.OperLog("解绑业务单据", httpx.OpDelete), m.h.RemoveVoucherRef)
	g.POST("/vouchers/:id/void", r.OperLog("作废票据/合同", httpx.OpUpdate), m.h.VoidVoucher)
	g.POST("/vouchers/batch-delete", r.OperLog("批量删除票据/合同", httpx.OpDelete), m.h.BatchDeleteVouchers)
	g.DELETE("/vouchers/:id", r.OperLog("删除票据/合同", httpx.OpDelete), m.h.DeleteVoucher)
}
