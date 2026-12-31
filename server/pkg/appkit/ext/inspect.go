package ext

// SlotInfo 描述一个扩展点的当前占用情况，供只读诊断输出使用。
type SlotInfo struct {
	Name        string         `json:"name"`
	Kind        string         `json:"kind"` // single | multi
	Owner       string         `json:"owner,omitempty"`
	Replaced    bool           `json:"replaced,omitempty"`
	Count       int            `json:"count,omitempty"`
	Owners      []string       `json:"owners,omitempty"`      // 按首次出现顺序去重的贡献模块
	OwnerCounts map[string]int `json:"ownerCounts,omitempty"` // 各贡献模块注册的条目数
}

// Describe 返回全部扩展点的只读快照，顺序与 Registry 字段声明一致。
func (r *Registry) Describe() []SlotInfo {
	singles := []struct {
		name string
		slot interface {
			Replaced() bool
			Owner() string
		}
	}{
		{"DBScope", r.DBScope},
		{"CacheKeyer", r.CacheKeyer},
		{"IdentityResolver", r.IdentityResolver},
		{"ApprovalGateway", r.ApprovalGateway},
		{"PrintGateway", r.PrintGateway},
		{"TenantRunner", r.TenantRunner},
	}
	out := make([]SlotInfo, 0, len(singles)+10)
	for _, s := range singles {
		info := SlotInfo{Name: s.name, Kind: "single", Replaced: s.slot.Replaced()}
		if info.Replaced {
			info.Owner = s.slot.Owner()
		}
		out = append(out, info)
	}

	multis := []struct {
		name  string
		items []string
	}{
		{"LoginHook", slotOwners(r.LoginHook.Items())},
		{"MeExtender", slotOwners(r.MeExtender.Items())},
		{"MenuFilter", slotOwners(r.MenuFilter.Items())},
		{"Middleware", slotOwners(r.Middleware.Items())},
		{"JobRegistry", slotOwners(r.JobRegistry.Items())},
		{"TenantInitHook", slotOwners(r.TenantInitHook.Items())},
		{"HealthChecker", slotOwners(r.HealthChecker.Items())},
		{"Capability", slotOwners(r.Capability.Items())},
		{"AgentTool", slotOwners(r.AgentTool.Items())},
		{"AgentResource", slotOwners(r.AgentResource.Items())},
	}
	for _, m := range multis {
		info := SlotInfo{Name: m.name, Kind: "multi", Count: len(m.items)}
		if len(m.items) > 0 {
			info.OwnerCounts = make(map[string]int)
			for _, owner := range m.items {
				if info.OwnerCounts[owner] == 0 {
					info.Owners = append(info.Owners, owner)
				}
				info.OwnerCounts[owner]++
			}
		}
		out = append(out, info)
	}
	return out
}

func slotOwners[T any](items []SlotItem[T]) []string {
	if len(items) == 0 {
		return nil
	}
	owners := make([]string, 0, len(items))
	for _, it := range items {
		owners = append(owners, it.Owner)
	}
	return owners
}
