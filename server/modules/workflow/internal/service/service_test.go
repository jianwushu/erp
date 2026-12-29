package service

import (
	"context"
	"testing"

	coreapi "base-admin/modules/core/api"
	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"

	"github.com/google/uuid"
)

type stubOrg struct {
	roles []coreapi.RoleOption
}

func (s stubOrg) ActiveUsersByIDs(context.Context, []uuid.UUID) ([]coreapi.UserBrief, error) {
	return nil, nil
}
func (s stubOrg) UserBriefByID(context.Context, uuid.UUID) (*coreapi.UserBrief, error) {
	return nil, nil
}
func (s stubOrg) ListUserOptions(context.Context, string) ([]coreapi.UserBrief, error) {
	return nil, nil
}
func (s stubOrg) ListRoleOptions(context.Context) ([]coreapi.RoleOption, error) { return s.roles, nil }
func (s stubOrg) UserIDsByRoleIDs(context.Context, []uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}
func (s stubOrg) ListDeptOptions(context.Context) ([]coreapi.DeptBrief, error) { return nil, nil }
func (s stubOrg) DeptChain(context.Context, uuid.UUID) ([]coreapi.DeptBrief, error) {
	return nil, nil
}
func (s stubOrg) AdminUserIDs(context.Context) ([]uuid.UUID, error)          { return nil, nil }
func (s stubOrg) UserRoleIDs(context.Context, uuid.UUID) ([]uuid.UUID, error) { return nil, nil }

func TestExtensionRegistriesAndPreloadSnapshot(t *testing.T) {
	roleID := uuid.Must(uuid.NewV7())
	svc := New(nil, nil, stubOrg{roles: []coreapi.RoleOption{{ID: roleID, Code: "finance_director", Name: "财务总监"}}}, nil, nil)

	// 注册业务节点模板、自定义解析器、预加载数据源
	wfapi.RegisterNodePreset(svc, wfapi.NodePresetOption{
		NodePresetMeta: wfapi.NodePresetMeta{
			Key: "fin.budget_check", Name: "财务预算复核", NodeType: wfapi.NodeApprove,
			BizTypes: []string{"purchase_req"},
		},
	})
	wfapi.RegisterApproverResolver(svc, wfapi.ApproverResolverOption{
		ApproverResolverMeta: wfapi.ApproverResolverMeta{Key: "warehouse_owner", Name: "仓库负责人"},
		Resolve: func(context.Context, map[string]any, uuid.UUID, map[string]any) ([]uuid.UUID, error) {
			return nil, nil
		},
	})
	wfapi.RegisterDataLoader(svc, wfapi.DataLoaderOption{
		DataLoaderMeta: wfapi.DataLoaderMeta{
			Key: "hr.annual_leave_balance", Name: "剩余年假查询",
			OutputFields: []wfapi.FormField{{Key: "remainingDays", Label: "剩余年假(天)", Type: "number"}},
		},
		Load: func(_ context.Context, req wfapi.DataLoaderRequest) (map[string]any, error) {
			return map[string]any{"remainingDays": 7.5}, nil
		},
	})

	cat := svc.ListExtensions("purchase_req")
	if len(cat.NodePresets) != 1 || cat.NodePresets[0].Key != "fin.budget_check" {
		t.Fatalf("unexpected nodePresets: %+v", cat.NodePresets)
	}
	if len(cat.ApproverResolvers) != 1 || len(cat.DataLoaders) != 1 {
		t.Fatalf("expected 1 resolver and 1 dataLoader, got %+v", cat)
	}

	// 验证提交时服务端强制二次拉取并覆盖伪造的预加载值
	uid := uuid.Must(uuid.NewV7())
	formData := map[string]any{"remainingAnnualLeave": 999} // 前端故意篡改
	schema := []wfapi.FormField{
		{
			Key: "remainingAnnualLeave", Label: "剩余年假", Type: "metric", Readonly: true,
			Preload: &wfapi.PreloadBinding{Key: "hr.annual_leave_balance", Path: "remainingDays", SnapshotOnSubmit: true},
		},
	}
	if err := svc.snapshotPreloadFields(context.Background(), uid, nil, "oa_leave", "", schema, formData); err != nil {
		t.Fatalf("snapshotPreloadFields error: %v", err)
	}
	if formData["remainingAnnualLeave"] != 7.5 {
		t.Fatalf("expected server-snapshotted 7.5, got %v", formData["remainingAnnualLeave"])
	}

	// 验证前端实时 ExecutePreload
	items, err := svc.ExecutePreload(context.Background(), &auth.Identity{UserID: uid}, PreloadInput{
		Keys: []string{"hr.annual_leave_balance", "unknown.key"},
	})
	if err != nil || len(items) != 2 || items[0].Data["remainingDays"] != 7.5 || items[1].Error == "" {
		t.Fatalf("unexpected ExecutePreload result: %+v, err=%v", items, err)
	}

	// 验证导入预览自动解析 roleCodes -> roleIds
	preview, err := svc.PreviewImport(context.Background(), DefinitionPackage{
		SchemaVersion: 2,
		Kind:          "workflow.definition",
		Code:          "purchase_demo",
		Name:          "采购申请",
		Flow: &model.FlowNode{
			ID: "start", Type: wfapi.NodeStart, Name: "发起",
			Next: &model.FlowNode{
				ID: "n1", Type: wfapi.NodeApprove, Name: "财务审批",
				Approver: &model.ApproverConfig{Type: wfapi.ApproverRole, RoleCodes: []string{"finance_director"}},
			},
		},
	})
	if err != nil || !preview.Valid {
		t.Fatalf("expected valid import preview, got valid=%v issues=%+v err=%v", preview.Valid, preview.Issues, err)
	}
	gotIDs := preview.Package.Flow.Next.Approver.RoleIDs
	if len(gotIDs) != 1 || gotIDs[0] != roleID.String() {
		t.Fatalf("expected resolved roleID %s, got %+v", roleID, gotIDs)
	}

	// 验证 bizType 表单 Schema 自动回退（当定义未持久化表单时回退到业务对象注册的默认表单）
	wfapi.RegisterBizObject(svc, wfapi.BizObjectOption{
		Code: "pur_requisition",
		Name: "采购申请单",
		FormSchema: []wfapi.FormField{
			{Key: "billNo", Label: "单据编号", Type: "text", Readonly: true},
			{
				Key: "items", Label: "申请明细", Type: "subtable", Readonly: true,
				Columns: []wfapi.SubTableColumn{{Key: "itemName", Label: "物料名称", Type: "text", Readonly: true}},
			},
		},
	})
	fallback := svc.resolveFormSchema("pur_requisition", nil)
	if len(fallback) != 2 || fallback[1].Type != "subtable" || len(fallback[1].Columns) != 1 {
		t.Fatalf("expected fallback biz FormSchema with subtable, got %+v", fallback)
	}
	custom := []wfapi.FormField{{Key: "custom", Label: "自定义", Type: "text"}}
	if got := svc.resolveFormSchema("pur_requisition", custom); len(got) != 1 || got[0].Key != "custom" {
		t.Fatalf("expected stored FormSchema to take precedence, got %+v", got)
	}
}
