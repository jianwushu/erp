package service

import (
	"context"
	"sort"
	"strings"
	"sync"

	coreapi "base-admin/modules/core/api"
	platapi "base-admin/modules/platform/api"
	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/pkg/appkit/event"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/pgdb"
)

// Service 工作流核心服务，同时实现 ext.ApprovalGateway 与全部 workflow/api 注册契约。
type Service struct {
	tx     *pgdb.TxManager
	bus    *event.Bus
	org    coreapi.OrgDirectory
	sender platapi.Sender
	files  platapi.Service

	mu               sync.RWMutex
	bizObjects       map[string]wfapi.BizObjectOption
	bizHandlers      map[string]wfapi.BizHandler
	defaultHandler   wfapi.BizHandler
	nodePresets      map[string]wfapi.NodePresetOption
	approverResolver map[string]wfapi.ApproverResolverOption
	dataLoaders      map[string]wfapi.DataLoaderOption
	bizDataLoaders   map[string]wfapi.BizDataLoaderFunc
	purgeHooks       []wfapi.PurgeHookFunc
}

var (
	_ ext.ApprovalGateway            = (*Service)(nil)
	_ wfapi.BizObjectRegistry        = (*Service)(nil)
	_ wfapi.BizHandlerRegistry       = (*Service)(nil)
	_ wfapi.NodePresetRegistry       = (*Service)(nil)
	_ wfapi.ApproverResolverRegistry = (*Service)(nil)
	_ wfapi.DataLoaderRegistry       = (*Service)(nil)
	_ wfapi.BizDataLoaderRegistry    = (*Service)(nil)
	_ wfapi.PurgeHookRegistry        = (*Service)(nil)
)

// New 创建工作流服务实例。
func New(tx *pgdb.TxManager, bus *event.Bus, org coreapi.OrgDirectory, sender platapi.Sender, files platapi.Service) *Service {
	return &Service{
		tx:               tx,
		bus:              bus,
		org:              org,
		sender:           sender,
		files:            files,
		bizObjects:       make(map[string]wfapi.BizObjectOption),
		bizHandlers:      make(map[string]wfapi.BizHandler),
		nodePresets:      make(map[string]wfapi.NodePresetOption),
		approverResolver: make(map[string]wfapi.ApproverResolverOption),
		dataLoaders:      make(map[string]wfapi.DataLoaderOption),
		bizDataLoaders:   make(map[string]wfapi.BizDataLoaderFunc),
	}
}

// ==================== 注册中心实现 ====================

func (s *Service) RegisterBizObject(opt wfapi.BizObjectOption) {
	code := strings.TrimSpace(opt.Code)
	if code == "" {
		return
	}
	opt.Code = code
	s.mu.Lock()
	s.bizObjects[code] = opt
	s.mu.Unlock()
}

func (s *Service) RegisterBizHandler(bizType string, h wfapi.BizHandler) {
	bt := strings.TrimSpace(bizType)
	if bt == "" || h == nil {
		return
	}
	s.mu.Lock()
	s.bizHandlers[bt] = h
	s.mu.Unlock()
}

func (s *Service) RegisterDefaultBizHandler(h wfapi.BizHandler) {
	if h == nil {
		return
	}
	s.mu.Lock()
	s.defaultHandler = h
	s.mu.Unlock()
}

func (s *Service) RegisterNodePreset(opt wfapi.NodePresetOption) {
	key := strings.TrimSpace(opt.Key)
	if key == "" {
		return
	}
	opt.Key = key
	if opt.NodeType == "" {
		opt.NodeType = wfapi.NodeApprove
	}
	if opt.Name == "" {
		opt.Name = key
	}
	s.mu.Lock()
	s.nodePresets[key] = opt
	s.mu.Unlock()
}

func (s *Service) RegisterApproverResolver(opt wfapi.ApproverResolverOption) {
	key := strings.TrimSpace(opt.Key)
	if key == "" || opt.Resolve == nil {
		return
	}
	opt.Key = key
	if opt.Name == "" {
		opt.Name = key
	}
	s.mu.Lock()
	s.approverResolver[key] = opt
	s.mu.Unlock()
}

func (s *Service) RegisterDataLoader(opt wfapi.DataLoaderOption) {
	key := strings.TrimSpace(opt.Key)
	if key == "" || opt.Load == nil {
		return
	}
	opt.Key = key
	if opt.Name == "" {
		opt.Name = key
	}
	s.mu.Lock()
	s.dataLoaders[key] = opt
	s.mu.Unlock()
}

func (s *Service) RegisterBizDataLoader(bizType string, fn wfapi.BizDataLoaderFunc) {
	bt := strings.TrimSpace(bizType)
	if bt == "" || fn == nil {
		return
	}
	s.mu.Lock()
	s.bizDataLoaders[bt] = fn
	s.mu.Unlock()
}

func (s *Service) RegisterPurgeHook(fn wfapi.PurgeHookFunc) {
	if fn == nil {
		return
	}
	s.mu.Lock()
	s.purgeHooks = append(s.purgeHooks, fn)
	s.mu.Unlock()
}

// ==================== 元数据清单查询（供前端设计器 & AI 规范动态拉取） ====================

// ExtensionCatalog 当前系统已注册的全部业务扩展元数据清单。
type ExtensionCatalog struct {
	BizObjects        []wfapi.BizObjectOption      `json:"bizObjects"`
	NodePresets       []wfapi.NodePresetMeta       `json:"nodePresets"`
	ApproverResolvers []wfapi.ApproverResolverMeta `json:"approverResolvers"`
	DataLoaders       []wfapi.DataLoaderMeta       `json:"dataLoaders"`
}

// ListExtensions 返回按 bizType 过滤（空则返回全部）的已注册扩展元数据清单。
func (s *Service) ListExtensions(bizType string) ExtensionCatalog {
	bt := strings.TrimSpace(bizType)
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := ExtensionCatalog{
		BizObjects:        make([]wfapi.BizObjectOption, 0, len(s.bizObjects)),
		NodePresets:       make([]wfapi.NodePresetMeta, 0, len(s.nodePresets)),
		ApproverResolvers: make([]wfapi.ApproverResolverMeta, 0, len(s.approverResolver)),
		DataLoaders:       make([]wfapi.DataLoaderMeta, 0, len(s.dataLoaders)),
	}
	for _, o := range s.bizObjects {
		out.BizObjects = append(out.BizObjects, o)
	}
	sort.Slice(out.BizObjects, func(i, j int) bool { return out.BizObjects[i].Code < out.BizObjects[j].Code })

	for _, p := range s.nodePresets {
		if matchBizTypes(p.BizTypes, bt) {
			out.NodePresets = append(out.NodePresets, p.NodePresetMeta)
		}
	}
	sort.Slice(out.NodePresets, func(i, j int) bool { return out.NodePresets[i].Key < out.NodePresets[j].Key })

	for _, r := range s.approverResolver {
		if matchBizTypes(r.BizTypes, bt) {
			out.ApproverResolvers = append(out.ApproverResolvers, r.ApproverResolverMeta)
		}
	}
	sort.Slice(out.ApproverResolvers, func(i, j int) bool { return out.ApproverResolvers[i].Key < out.ApproverResolvers[j].Key })

	for _, d := range s.dataLoaders {
		if matchBizTypes(d.BizTypes, bt) {
			out.DataLoaders = append(out.DataLoaders, d.DataLoaderMeta)
		}
	}
	sort.Slice(out.DataLoaders, func(i, j int) bool { return out.DataLoaders[i].Key < out.DataLoaders[j].Key })

	return out
}

func (s *Service) validationCatalog() *engine.ValidationCatalog {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cat := &engine.ValidationCatalog{
		Presets:     make(map[string]bool, len(s.nodePresets)),
		Resolvers:   make(map[string]bool, len(s.approverResolver)),
		DataLoaders: make(map[string]bool, len(s.dataLoaders)),
	}
	for k := range s.nodePresets {
		cat.Presets[k] = true
	}
	for k := range s.approverResolver {
		cat.Resolvers[k] = true
	}
	for k := range s.dataLoaders {
		cat.DataLoaders[k] = true
	}
	return cat
}

func (s *Service) getNodePreset(key string) (wfapi.NodePresetOption, bool) {
	if key == "" {
		return wfapi.NodePresetOption{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.nodePresets[key]
	return p, ok
}

func (s *Service) getApproverResolver(key string) (wfapi.ApproverResolverOption, bool) {
	if key == "" {
		return wfapi.ApproverResolverOption{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.approverResolver[key]
	return r, ok
}

func (s *Service) getDataLoader(key string) (wfapi.DataLoaderOption, bool) {
	if key == "" {
		return wfapi.DataLoaderOption{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.dataLoaders[key]
	return d, ok
}

func (s *Service) getBizHandler(bizType string) wfapi.BizHandler {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if h, ok := s.bizHandlers[bizType]; ok {
		return h
	}
	return s.defaultHandler
}

func (s *Service) getBizDataLoader(bizType string) wfapi.BizDataLoaderFunc {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.bizDataLoaders[bizType]
}

// bizFormSchema 返回指定 bizType 已注册的业务对象默认表单定义副本。
func (s *Service) bizFormSchema(bizType string) []wfapi.FormField {
	bt := strings.TrimSpace(bizType)
	if bt == "" {
		return nil
	}
	s.mu.RLock()
	bo, ok := s.bizObjects[bt]
	s.mu.RUnlock()
	if !ok || len(bo.FormSchema) == 0 {
		return nil
	}
	out := make([]wfapi.FormField, len(bo.FormSchema))
	copy(out, bo.FormSchema)
	return out
}

// resolveFormSchema 当流程定义或实例快照未配置表单字段时，按 bizType 回退到业务对象注册的默认表单。
func (s *Service) resolveFormSchema(bizType string, stored []wfapi.FormField) []wfapi.FormField {
	if len(stored) > 0 {
		return stored
	}
	return s.bizFormSchema(bizType)
}

// ListOrgOptions 聚合组织架构下拉选项（跨模块精简只读选项，避免前端直接调 core 列表接口触发 403）。
type OrgOptionsDTO struct {
	Users []coreapi.UserBrief  `json:"users"`
	Roles []coreapi.RoleOption `json:"roles"`
	Depts []coreapi.DeptBrief  `json:"depts"`
}

func (s *Service) ListOrgOptions(ctx context.Context, userKeyword string) (*OrgOptionsDTO, error) {
	if s.org == nil {
		return &OrgOptionsDTO{}, nil
	}
	users, err := s.org.ListUserOptions(ctx, userKeyword)
	if err != nil {
		return nil, err
	}
	roles, err := s.org.ListRoleOptions(ctx)
	if err != nil {
		return nil, err
	}
	depts, err := s.org.ListDeptOptions(ctx)
	if err != nil {
		return nil, err
	}
	return &OrgOptionsDTO{Users: users, Roles: roles, Depts: depts}, nil
}

func matchBizTypes(allowed []string, bt string) bool {
	if bt == "" || len(allowed) == 0 {
		return true
	}
	for _, a := range allowed {
		if a == bt {
			return true
		}
	}
	return false
}
