package engine

import (
	"fmt"
	"strings"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/model"
)

// ValidationIssue 校验问题项（可精确定位到节点 ID 或表单字段 key）。
type ValidationIssue struct {
	Level    string `json:"level"`              // error | warning
	Scope    string `json:"scope"`              // flow | form
	TargetID string `json:"targetId,omitempty"` // nodeId / branchId / fieldKey
	Message  string `json:"message"`
}

// ValidationCatalog 校验时注入的已注册业务扩展白名单（为空时跳过注册项存在性校验）。
type ValidationCatalog struct {
	Presets     map[string]bool
	Resolvers   map[string]bool
	DataLoaders map[string]bool
}

var validFieldTypes = map[string]bool{
	"text": true, "textarea": true, "number": true, "money": true, "metric": true,
	"date": true, "datetime": true, "daterange": true, "select": true, "radio": true,
	"checkbox": true, "dict": true, "user": true, "dept": true, "switch": true,
	"attachment": true, "subtable": true,
}

var validColTypes = map[string]bool{
	"text": true, "number": true, "money": true, "select": true, "dict": true, "date": true,
}

// ValidateDefinition 联合校验结构化流程树与动态表单 Schema。
func ValidateDefinition(root *model.FlowNode, formSchema []wfapi.FormField, cat *ValidationCatalog) []ValidationIssue {
	var issues []ValidationIssue
	issues = append(issues, validateFormSchema(formSchema, cat)...)
	issues = append(issues, validateFlowTree(root, formSchema, cat)...)
	return issues
}

// HasErrors 判断问题列表中是否存在阻断级 error。
func HasErrors(issues []ValidationIssue) bool {
	for _, it := range issues {
		if it.Level == "error" {
			return true
		}
	}
	return false
}

func validateFormSchema(schema []wfapi.FormField, cat *ValidationCatalog) []ValidationIssue {
	var issues []ValidationIssue
	seenKeys := make(map[string]bool, len(schema))
	subtableCols := make(map[string]map[string]bool)

	for i, f := range schema {
		key := strings.TrimSpace(f.Key)
		if key == "" {
			issues = append(issues, ValidationIssue{
				Level: "error", Scope: "form", TargetID: fmt.Sprintf("field_%d", i),
				Message: fmt.Sprintf("第 %d 个表单字段缺少 key", i+1),
			})
			continue
		}
		if seenKeys[key] {
			issues = append(issues, ValidationIssue{
				Level: "error", Scope: "form", TargetID: key,
				Message: fmt.Sprintf("表单字段 key %q 重复", key),
			})
		}
		seenKeys[key] = true

		if strings.TrimSpace(f.Label) == "" {
			issues = append(issues, ValidationIssue{
				Level: "error", Scope: "form", TargetID: key,
				Message: fmt.Sprintf("表单字段 %q 缺少标题 label", key),
			})
		}
		if !validFieldTypes[f.Type] {
			issues = append(issues, ValidationIssue{
				Level: "error", Scope: "form", TargetID: key,
				Message: fmt.Sprintf("表单字段 %q 的控件类型 %q 不受支持", key, f.Type),
			})
		}
		if f.Preload != nil {
			if strings.TrimSpace(f.Preload.Key) == "" {
				issues = append(issues, ValidationIssue{
					Level: "error", Scope: "form", TargetID: key,
					Message: fmt.Sprintf("表单字段 %q 的预加载配置缺少 key", key),
				})
			} else if cat != nil && cat.DataLoaders != nil && !cat.DataLoaders[f.Preload.Key] {
				issues = append(issues, ValidationIssue{
					Level: "warning", Scope: "form", TargetID: key,
					Message: fmt.Sprintf("表单字段 %q 引用的预加载数据源 %q 尚未注册", key, f.Preload.Key),
				})
			}
		}
		if f.Type == "subtable" {
			if len(f.Columns) == 0 {
				issues = append(issues, ValidationIssue{
					Level: "error", Scope: "form", TargetID: key,
					Message: fmt.Sprintf("明细子表 %q 至少需要配置一列", key),
				})
			}
			cols := make(map[string]bool, len(f.Columns))
			for _, col := range f.Columns {
				ck := strings.TrimSpace(col.Key)
				if ck == "" {
					issues = append(issues, ValidationIssue{
						Level: "error", Scope: "form", TargetID: key,
						Message: fmt.Sprintf("明细子表 %q 存在缺少 key 的列", key),
					})
					continue
				}
				if cols[ck] {
					issues = append(issues, ValidationIssue{
						Level: "error", Scope: "form", TargetID: key,
						Message: fmt.Sprintf("明细子表 %q 的列 key %q 重复", key, ck),
					})
				}
				cols[ck] = true
				if !validColTypes[col.Type] {
					issues = append(issues, ValidationIssue{
						Level: "error", Scope: "form", TargetID: key,
						Message: fmt.Sprintf("明细子表 %q 的列 %q 类型 %q 不受支持", key, ck, col.Type),
					})
				}
			}
			subtableCols[key] = cols
			for _, col := range f.Columns {
				if strings.TrimSpace(col.Formula) != "" {
					if err := ValidateFormula(col.Formula, cols); err != nil {
						issues = append(issues, ValidationIssue{
							Level: "error", Scope: "form", TargetID: key,
							Message: fmt.Sprintf("明细子表 %q 列 %q 公式无效: %v", key, col.Key, err),
						})
					}
				}
			}
		}
	}

	// 二次校验 sumFrom 引用合法性
	for _, f := range schema {
		sf := strings.TrimSpace(f.SumFrom)
		if sf == "" {
			continue
		}
		parts := strings.Split(sf, ".")
		if len(parts) != 2 {
			issues = append(issues, ValidationIssue{
				Level: "error", Scope: "form", TargetID: f.Key,
				Message: fmt.Sprintf("汇总字段 %q 的 sumFrom %q 格式应为 <子表key>.<列key>", f.Key, sf),
			})
			continue
		}
		cols, ok := subtableCols[parts[0]]
		if !ok || !cols[parts[1]] {
			issues = append(issues, ValidationIssue{
				Level: "error", Scope: "form", TargetID: f.Key,
				Message: fmt.Sprintf("汇总字段 %q 的 sumFrom %q 未匹配到对应的子表列", f.Key, sf),
			})
		}
	}
	return issues
}

func validateFlowTree(root *model.FlowNode, formSchema []wfapi.FormField, cat *ValidationCatalog) []ValidationIssue {
	var issues []ValidationIssue
	if root == nil {
		return []ValidationIssue{{
			Level: "error", Scope: "flow", TargetID: "root",
			Message: "流程定义不能为空",
		}}
	}
	if root.Type != wfapi.NodeStart {
		issues = append(issues, ValidationIssue{
			Level: "error", Scope: "flow", TargetID: root.ID,
			Message: "流程根节点类型必须为 start",
		})
	}

	fieldSet := make(map[string]bool, len(formSchema))
	for _, f := range formSchema {
		fieldSet[f.Key] = true
	}

	seenIDs := make(map[string]bool)
	hasActionNode := false

	var check func(n *model.FlowNode)
	check = func(n *model.FlowNode) {
		for cur := n; cur != nil; cur = cur.Next {
			if strings.TrimSpace(cur.ID) == "" {
				issues = append(issues, ValidationIssue{
					Level: "error", Scope: "flow",
					Message: fmt.Sprintf("节点「%s」缺少唯一 ID", cur.Name),
				})
			} else if seenIDs[cur.ID] {
				issues = append(issues, ValidationIssue{
					Level: "error", Scope: "flow", TargetID: cur.ID,
					Message: fmt.Sprintf("节点 ID %q 重复", cur.ID),
				})
			} else {
				seenIDs[cur.ID] = true
			}

			switch cur.Type {
			case wfapi.NodeStart:
				if cur != root {
					issues = append(issues, ValidationIssue{
						Level: "error", Scope: "flow", TargetID: cur.ID,
						Message: "流程中只允许存在一个 start 发起节点",
					})
				}
			case wfapi.NodeApprove:
				hasActionNode = true
				issues = append(issues, validateApproveNode(cur, fieldSet, cat)...)
			case wfapi.NodeCC:
				hasActionNode = true
				issues = append(issues, validateApproverConfig(cur, fieldSet, cat, "抄送节点")...)
			case wfapi.NodeService:
				hasActionNode = true
				if strings.TrimSpace(cur.PresetKey) == "" {
					issues = append(issues, ValidationIssue{
						Level: "error", Scope: "flow", TargetID: cur.ID,
						Message: fmt.Sprintf("自动业务节点「%s」必须绑定 presetKey", cur.Name),
					})
				} else if cat != nil && cat.Presets != nil && !cat.Presets[cur.PresetKey] {
					issues = append(issues, ValidationIssue{
						Level: "warning", Scope: "flow", TargetID: cur.ID,
						Message: fmt.Sprintf("自动业务节点「%s」引用的模板 %q 尚未注册", cur.Name, cur.PresetKey),
					})
				}
			case wfapi.NodeCondition:
				if len(cur.Branches) < 2 {
					issues = append(issues, ValidationIssue{
						Level: "error", Scope: "flow", TargetID: cur.ID,
						Message: fmt.Sprintf("条件分支「%s」至少需要 2 个分支", cur.Name),
					})
				}
				defaultCount := 0
				branchIDs := make(map[string]bool, len(cur.Branches))
				for i := range cur.Branches {
					br := &cur.Branches[i]
					bid := strings.TrimSpace(br.ID)
					if bid == "" || branchIDs[bid] {
						issues = append(issues, ValidationIssue{
							Level: "error", Scope: "flow", TargetID: cur.ID,
							Message: fmt.Sprintf("条件分支「%s」存在为空或重复的分支 ID %q", cur.Name, br.ID),
						})
					}
					branchIDs[bid] = true
					if br.IsDefault {
						defaultCount++
					} else if br.Condition == nil || (len(br.Condition.Rules) == 0 && len(br.Condition.Groups) == 0) {
						issues = append(issues, ValidationIssue{
							Level: "error", Scope: "flow", TargetID: br.ID,
							Message: fmt.Sprintf("条件分支「%s」缺少条件规则", br.Name),
						})
					}
					check(br.Next)
				}
				if defaultCount != 1 {
					issues = append(issues, ValidationIssue{
						Level: "error", Scope: "flow", TargetID: cur.ID,
						Message: fmt.Sprintf("条件分支「%s」必须有且仅有 1 个默认兜底分支", cur.Name),
					})
				}
			case wfapi.NodeParallel:
				if len(cur.Branches) < 2 {
					issues = append(issues, ValidationIssue{
						Level: "error", Scope: "flow", TargetID: cur.ID,
						Message: fmt.Sprintf("并行分支「%s」至少需要 2 个分支", cur.Name),
					})
				}
				pBranchIDs := make(map[string]bool, len(cur.Branches))
				for i := range cur.Branches {
					bid := strings.TrimSpace(cur.Branches[i].ID)
					if bid == "" || pBranchIDs[bid] {
						issues = append(issues, ValidationIssue{
							Level: "error", Scope: "flow", TargetID: cur.ID,
							Message: fmt.Sprintf("并行分支「%s」存在为空或重复的分支 ID %q", cur.Name, cur.Branches[i].ID),
						})
					}
					pBranchIDs[bid] = true
					check(cur.Branches[i].Next)
				}
			default:
				issues = append(issues, ValidationIssue{
					Level: "error", Scope: "flow", TargetID: cur.ID,
					Message: fmt.Sprintf("节点 %q 的类型 %q 不受支持", cur.ID, cur.Type),
				})
			}
		}
	}

	check(root)
	if !hasActionNode {
		issues = append(issues, ValidationIssue{
			Level: "error", Scope: "flow", TargetID: root.ID,
			Message: "流程至少需要包含一个审批、抄送或业务节点",
		})
	}
	return issues
}

func validateApproveNode(n *model.FlowNode, fieldSet map[string]bool, cat *ValidationCatalog) []ValidationIssue {
	var issues []ValidationIssue
	issues = append(issues, validateApproverConfig(n, fieldSet, cat, "审批节点")...)

	if n.PresetKey != "" && cat != nil && cat.Presets != nil && !cat.Presets[n.PresetKey] {
		issues = append(issues, ValidationIssue{
			Level: "warning", Scope: "flow", TargetID: n.ID,
			Message: fmt.Sprintf("审批节点「%s」引用的业务模板 %q 尚未注册", n.Name, n.PresetKey),
		})
	}
	if n.MultiMode == wfapi.ModePercent && (n.PassThreshold < 1 || n.PassThreshold > 100) {
		issues = append(issues, ValidationIssue{
			Level: "error", Scope: "flow", TargetID: n.ID,
			Message: fmt.Sprintf("审批节点「%s」的比例会签通过阈值须在 1~100 之间", n.Name),
		})
	}
	return issues
}

func validateApproverConfig(n *model.FlowNode, fieldSet map[string]bool, cat *ValidationCatalog, label string) []ValidationIssue {
	var issues []ValidationIssue
	if n.Approver == nil || strings.TrimSpace(n.Approver.Type) == "" {
		return []ValidationIssue{{
			Level: "error", Scope: "flow", TargetID: n.ID,
			Message: fmt.Sprintf("%s「%s」未配置处理人", label, n.Name),
		}}
	}
	a := n.Approver
	switch a.Type {
	case wfapi.ApproverUser:
		if len(a.UserIDs) == 0 {
			issues = append(issues, ValidationIssue{
				Level: "error", Scope: "flow", TargetID: n.ID,
				Message: fmt.Sprintf("%s「%s」请选择至少一名指定用户", label, n.Name),
			})
		}
	case wfapi.ApproverRole:
		if len(a.RoleIDs) == 0 && len(a.RoleCodes) == 0 {
			issues = append(issues, ValidationIssue{
				Level: "error", Scope: "flow", TargetID: n.ID,
				Message: fmt.Sprintf("%s「%s」请选择至少一个角色", label, n.Name),
			})
		}
	case wfapi.ApproverDeptLeader, wfapi.ApproverMultiDeptLeader:
		// leaderLevel 默认 1，允许不填
	case wfapi.ApproverFormField:
		if strings.TrimSpace(a.FormField) == "" {
			issues = append(issues, ValidationIssue{
				Level: "error", Scope: "flow", TargetID: n.ID,
				Message: fmt.Sprintf("%s「%s」未指定表单用户字段", label, n.Name),
			})
		} else if len(fieldSet) > 0 && !fieldSet[a.FormField] {
			issues = append(issues, ValidationIssue{
				Level: "warning", Scope: "flow", TargetID: n.ID,
				Message: fmt.Sprintf("%s「%s」引用的表单字段 %q 未在表单中声明", label, n.Name, a.FormField),
			})
		}
	case wfapi.ApproverCustomResolver:
		if strings.TrimSpace(a.ResolverKey) == "" {
			issues = append(issues, ValidationIssue{
				Level: "error", Scope: "flow", TargetID: n.ID,
				Message: fmt.Sprintf("%s「%s」未选择自定义审批人解析器", label, n.Name),
			})
		} else if cat != nil && cat.Resolvers != nil && !cat.Resolvers[a.ResolverKey] {
			issues = append(issues, ValidationIssue{
				Level: "warning", Scope: "flow", TargetID: n.ID,
				Message: fmt.Sprintf("%s「%s」引用的自定义解析器 %q 尚未注册", label, n.Name, a.ResolverKey),
			})
		}
	case wfapi.ApproverInitiatorSelf:
		// 发起人自选
	default:
		issues = append(issues, ValidationIssue{
			Level: "error", Scope: "flow", TargetID: n.ID,
			Message: fmt.Sprintf("%s「%s」不支持的处理人类型 %q", label, n.Name, a.Type),
		})
	}
	return issues
}
