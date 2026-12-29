package aispec

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"base-admin/modules/workflow/internal/service"
)

// SpecResponse 返回给前端「复制 AI 规范」与 MCP 工具的结构化规范文档。
type SpecResponse struct {
	SchemaVersion int                      `json:"schemaVersion"`
	Markdown      string                   `json:"markdown"`
	Extensions    service.ExtensionCatalog `json:"extensions"`
	Examples      map[string]any           `json:"examples"`
}

// Build 动态组装当前系统可用的工作流与动态表单 AI 生成规范文档。
func Build(ctx context.Context, svc *service.Service, bizType string) (*SpecResponse, error) {
	extCat := svc.ListExtensions(bizType)
	orgOpts, _ := svc.ListOrgOptions(ctx, "")

	var sb strings.Builder
	sb.WriteString("# base-admin 工作流与动态表单统一 JSON 生成规范（schemaVersion: 2）\n\n")
	sb.WriteString("请严格按以下规范输出**纯 JSON**（不要包裹额外解释文字），可直接通过系统「AI JSON 导入」校验并一键导入。\n\n")

	sb.WriteString("## 1. 顶层结构\n")
	sb.WriteString("```json\n")
	sb.WriteString(`{
  "schemaVersion": 2,
  "kind": "workflow.definition",
  "code": "唯一英文编码（如 oa_leave_request）",
  "name": "流程名称",
  "bizType": "绑定的业务对象编码（通用手工发起流程留空 \"\"）",
  "category": "general | hr | finance | purchase | other",
  "description": "流程说明",
  "settings": { "allowWithdrawAfterFirstApprove": false },
  "formSchema": [ /* 动态表单字段数组 */ ],
  "flow": { /* 飞书式结构化审批流树根节点（type 必须为 start） */ }
}` + "\n```\n\n")

	sb.WriteString("## 2. 飞书式结构化流程树节点（无需坐标、无需连线）\n")
	sb.WriteString("- `start`：唯一根节点，通过 `next` 串联后续节点。\n")
	sb.WriteString("- `approve`：人工审批节点。可选 `presetKey` 挂载业务节点模板、`bizConfig` 传入节点配置、`multiMode` (`any|all|percent|sequential`)、`passThreshold` (1~100)、`emptyAction` (`auto_pass|reject|assign_admin`)、`rejectStrategy` (`to_start|to_prev|to_any|end_reject`)、`fieldPerms` (`{\"fieldKey\":\"edit|read|hide\"}`)。\n")
	sb.WriteString("- `cc`：抄送节点，配置 `approver`。\n")
	sb.WriteString("- `service`：自动业务节点，必须绑定已注册的 `presetKey`，执行后自动流转。\n")
	sb.WriteString("- `condition`：条件分支容器，包含 `branches`（至少 2 条，**有且仅有 1 条 `isDefault: true`**；其余分支配 `priority` 与 `condition: { logic: \"and|or\", rules: [{ field, operator, value }] }`，运算符支持 `eq/ne/gt/gte/lt/lte/in/not_in/contains/exists`）。汇合后继续走容器的 `next`。\n")
	sb.WriteString("- `parallel`：并行分支容器，包含 `branches`（至少 2 条），全部分支完成后自动汇合走容器 `next`。\n\n")

	sb.WriteString("## 3. 审批人策略（`approver` 对象）\n")
	sb.WriteString("- `user`：`userIds: [\"uuid\"]`\n")
	sb.WriteString("- `role`：`roleCodes: [\"角色编码\"]`（导入时自动解析为 roleIds，推荐 AI 直接写 roleCodes）\n")
	sb.WriteString("- `dept_leader` / `multi_dept_leader`：`leaderLevel: 1`（1=直属主管，2=二级主管）\n")
	sb.WriteString("- `form_field`：`formField: \"表单用户字段key\"`\n")
	sb.WriteString("- `custom_resolver`：`resolverKey: \"已注册解析器key\"`, `resolverParams: {}`\n")
	sb.WriteString("- `initiator_self`：发起人自选\n\n")

	sb.WriteString("## 4. 动态表单字段（`formSchema`）\n")
	sb.WriteString("- 控件类型 `type`：`text` | `textarea` | `number` | `money` | `metric`（预加载指标展示卡） | `date` | `datetime` | `daterange` | `select` | `radio` | `checkbox` | `dict` | `user` | `dept` | `switch` | `attachment`（附件） | `subtable`（明细子表）。\n")
	sb.WriteString("- 布局与分组：`group`（表头分组标题）、`span`（1|2|3 列宽）、`readonly`、`required`、`visibleWhen`。\n")
	sb.WriteString("- 明细子表 `subtable`：`minRows`、`maxRows`、`columns`（列支持 `text|number|money|select|dict|date` 与受限行内公式 `formula: \"qty * unitPrice\"`）；表头汇总字段配 `sumFrom: \"items.subtotal\"`（服务端使用精确十进制复算）。\n")
	sb.WriteString("- 附件 `attachment`：`maxCount`、`maxSizeMB`、`accept`。\n")
	sb.WriteString("- 预加载绑定 `preload`：`{ \"key\": \"已注册DataLoaderKey\", \"path\": \"输出字段路径\", \"triggerFields\": [], \"snapshotOnSubmit\": true }`。\n\n")

	sb.WriteString("## 5. 当前系统实时已注册能力清单\n")
	if len(extCat.BizObjects) > 0 {
		sb.WriteString("### 5.1 业务对象（bizType）\n")
		for _, o := range extCat.BizObjects {
			sb.WriteString(fmt.Sprintf("- `%s`：%s（模块：%s）\n", o.Code, o.Name, o.Module))
		}
	}
	if len(extCat.NodePresets) > 0 {
		sb.WriteString("### 5.2 自定义业务节点模板（presetKey）\n")
		for _, p := range extCat.NodePresets {
			sb.WriteString(fmt.Sprintf("- `%s` [%s]：%s — %s\n", p.Key, p.NodeType, p.Name, p.Description))
		}
	}
	if len(extCat.ApproverResolvers) > 0 {
		sb.WriteString("### 5.3 自定义审批人解析器（resolverKey）\n")
		for _, r := range extCat.ApproverResolvers {
			sb.WriteString(fmt.Sprintf("- `%s`：%s — %s\n", r.Key, r.Name, r.Description))
		}
	}
	if len(extCat.DataLoaders) > 0 {
		sb.WriteString("### 5.4 表单预加载数据源（preload.key）\n")
		for _, d := range extCat.DataLoaders {
			var outs []string
			for _, f := range d.OutputFields {
				outs = append(outs, fmt.Sprintf("%s(%s)", f.Key, f.Label))
			}
			sb.WriteString(fmt.Sprintf("- `%s`：%s（输出：%s）\n", d.Key, d.Name, strings.Join(outs, ", ")))
		}
	}
	if orgOpts != nil && len(orgOpts.Roles) > 0 {
		sb.WriteString("### 5.5 可用角色编码（roleCodes）\n")
		for _, r := range orgOpts.Roles {
			sb.WriteString(fmt.Sprintf("- `%s`：%s\n", r.Code, r.Name))
		}
	}

	examples := buildExamples()
	sb.WriteString("\n## 6. 标准范例\n")
	for title, ex := range examples {
		raw, _ := json.MarshalIndent(ex, "", "  ")
		sb.WriteString(fmt.Sprintf("### %s\n```json\n%s\n```\n\n", title, string(raw)))
	}

	return &SpecResponse{
		SchemaVersion: 2,
		Markdown:      sb.String(),
		Extensions:    extCat,
		Examples:      examples,
	}, nil
}

func buildExamples() map[string]any {
	return map[string]any{
		"oa_leave_request": map[string]any{
			"schemaVersion": 2,
			"kind":          "workflow.definition",
			"code":          "oa_leave_request",
			"name":          "员工请假申请",
			"category":      "hr",
			"description":   "常规请假流程，自动带出剩余年假并支持上传请假证明附件",
			"formSchema": []map[string]any{
				{
					"key": "remainingAnnualLeave", "label": "当前剩余年假", "type": "metric",
					"group": "休假信息", "unit": "天", "readonly": true, "span": 1,
					"preload": map[string]any{
						"key": "hr.annual_leave_balance", "path": "remainingDays",
						"triggerFields": []string{"leaveType"}, "snapshotOnSubmit": true,
					},
				},
				{
					"key": "leaveType", "label": "请假类型", "type": "select", "group": "休假信息", "required": true, "span": 1,
					"options": []map[string]string{
						{"label": "年假", "value": "annual"},
						{"label": "事假", "value": "personal"},
						{"label": "病假", "value": "sick"},
					},
				},
				{"key": "dateRange", "label": "请假起止时间", "type": "daterange", "group": "休假信息", "required": true, "span": 2},
				{"key": "days", "label": "请假天数", "type": "number", "group": "休假信息", "required": true, "unit": "天", "precision": 1, "span": 1},
				{"key": "reason", "label": "请假事由", "type": "textarea", "group": "休假信息", "required": true, "span": 2},
				{"key": "attachments", "label": "证明附件", "type": "attachment", "group": "附件材料", "maxCount": 5, "maxSizeMB": 10, "accept": ".pdf,.png,.jpg,.jpeg"},
			},
			"flow": map[string]any{
				"id": "start", "type": "start", "name": "发起请假",
				"next": map[string]any{
					"id": "dept_mgr", "type": "approve", "name": "直属主管审批",
					"approver": map[string]any{"type": "dept_leader", "leaderLevel": 1},
					"multiMode": "any", "emptyAction": "assign_admin", "rejectStrategy": "to_start",
					"next": map[string]any{
						"id": "cond_days", "type": "condition", "name": "天数条件分流",
						"branches": []map[string]any{
							{
								"id": "br_long", "name": "超过 3 天", "priority": 1,
								"condition": map[string]any{
									"logic": "and",
									"rules": []map[string]any{{"field": "days", "operator": "gt", "value": 3}},
								},
								"next": map[string]any{
									"id": "hr_approve", "type": "approve", "name": "人事复核",
									"approver": map[string]any{"type": "dept_leader", "leaderLevel": 2},
									"multiMode": "any", "emptyAction": "assign_admin", "rejectStrategy": "to_start",
								},
							},
							{"id": "br_default", "name": "3 天及以内", "isDefault": true, "next": nil},
						},
						"next": map[string]any{
							"id": "cc_hr", "type": "cc", "name": "抄送考勤归档",
							"approver": map[string]any{"type": "dept_leader", "leaderLevel": 1},
						},
					},
				},
			},
		},
		"purchase_requisition": map[string]any{
			"schemaVersion": 2,
			"kind":          "workflow.definition",
			"code":          "purchase_requisition",
			"name":          "采购申请单",
			"category":      "purchase",
			"description":   "带表头与采购明细行的复合单据审批，自动精确汇总金额并按阈值分流",
			"formSchema": []map[string]any{
				{"key": "purpose", "label": "采购用途", "type": "text", "group": "表头信息", "required": true, "span": 2},
				{"key": "expectedDate", "label": "期望到货日期", "type": "date", "group": "表头信息", "required": true, "span": 1},
				{"key": "totalAmount", "label": "采购总金额", "type": "money", "group": "表头信息", "unit": "¥", "precision": 2, "readonly": true, "sumFrom": "items.subtotal", "span": 1},
				{
					"key": "items", "label": "采购明细", "type": "subtable", "minRows": 1, "maxRows": 100,
					"columns": []map[string]any{
						{"key": "itemName", "label": "物料名称", "type": "text", "required": true},
						{"key": "spec", "label": "规格型号", "type": "text"},
						{"key": "qty", "label": "数量", "type": "number", "required": true, "precision": 2},
						{"key": "unitPrice", "label": "单价(元)", "type": "money", "required": true, "precision": 2},
						{"key": "subtotal", "label": "小计(元)", "type": "money", "readonly": true, "formula": "qty * unitPrice", "precision": 2},
					},
				},
				{"key": "attachments", "label": "报价单附件", "type": "attachment", "group": "附件材料", "maxCount": 5, "maxSizeMB": 20, "accept": ".pdf,.xlsx,.png,.jpg"},
			},
			"flow": map[string]any{
				"id": "start", "type": "start", "name": "提交采购申请",
				"next": map[string]any{
					"id": "dept_approve", "type": "approve", "name": "部门负责人审批",
					"approver": map[string]any{"type": "dept_leader", "leaderLevel": 1},
					"multiMode": "any", "emptyAction": "assign_admin", "rejectStrategy": "to_start",
					"next": map[string]any{
						"id": "cond_amount", "type": "condition", "name": "金额审批分流",
						"branches": []map[string]any{
							{
								"id": "br_big", "name": "金额 ≥ 5万", "priority": 1,
								"condition": map[string]any{
									"logic": "and",
									"rules": []map[string]any{{"field": "totalAmount", "operator": "gte", "value": 50000}},
								},
								"next": map[string]any{
									"id": "fin_approve", "type": "approve", "name": "财务总监复核",
									"approver": map[string]any{"type": "dept_leader", "leaderLevel": 2},
									"multiMode": "any", "emptyAction": "assign_admin", "rejectStrategy": "to_start",
								},
							},
							{"id": "br_small", "name": "5万以下", "isDefault": true, "next": nil},
						},
					},
				},
			},
		},
	}
}
