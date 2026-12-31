package ext

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// DBScope 包装请求级或非 HTTP 作用域级数据库会话（单租户直连；tenant 模块可替换该扩展位）。
type DBScope interface {
	// WrapMiddleware 返回一个 Gin 中间件，用于设置/清理请求级 DB 上下文。
	WrapMiddleware() gin.HandlerFunc
	// Enter 为非 HTTP 作用域（如定时任务、异步日志、事件消费）开启会话上下文，并返回必调的释放函数。
	Enter(ctx context.Context) (context.Context, func())
	// DB 返回指定数据源当前上下文可用的 *gorm.DB。
	DB(ctx context.Context, sourceName string, base *gorm.DB) *gorm.DB
}

// DefaultDBScope 单体默认实现：直连主库。
type DefaultDBScope struct{}

func (DefaultDBScope) WrapMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) { c.Next() }
}

func (DefaultDBScope) Enter(ctx context.Context) (context.Context, func()) {
	return ctx, func() {}
}

func (DefaultDBScope) DB(ctx context.Context, _ string, base *gorm.DB) *gorm.DB {
	return base.WithContext(ctx)
}

// IdentityResolver 登录身份解析扩展点（单槽）：默认按用户名直查，tenant 模块替换后先识别租户再查用户。
type IdentityResolver func(ctx context.Context, lc *LoginContext) (context.Context, error)

// DefaultIdentityResolver 单体默认实现：透传上下文。
func DefaultIdentityResolver(ctx context.Context, _ *LoginContext) (context.Context, error) {
	return ctx, nil
}

// CacheKeyer 为缓存 Key 添加命名空间前缀。
type CacheKeyer func(ctx context.Context, key string) string

// DefaultCacheKeyer 单体默认实现：原样返回 Key。
func DefaultCacheKeyer(_ context.Context, key string) string { return key }

// LoginRequest 通用登录上下文，供 LoginHook 检验与补充 Claims。
type LoginContext struct {
	Username string
	ClientIP string
	Extra    map[string]any // 如租户编码等由扩展模块透传的参数
	Claims   map[string]any // 写入 JWT 的扩展字段
}

// LoginHook 登录前校验与 Claims 补充钩子。
type LoginHook func(ctx context.Context, lc *LoginContext) (context.Context, error)

// MeExtender 向 /api/v1/system/auth/me 响应追加字段。
type MeExtender func(ctx context.Context, resp map[string]any) error

// MenuItem 用于 MenuFilter 过滤的最小菜单视图。
type MenuItem struct {
	ID     uuid.UUID
	Module string
	Perms  string
}

// MenuFilter 菜单过滤钩子（例如租户套餐过滤）。
type MenuFilter func(ctx context.Context, items []MenuItem) ([]MenuItem, error)

// OrderedMiddleware 带优先级的鉴权中间件，Order 越小越先执行。
type OrderedMiddleware struct {
	Order   int
	Handler gin.HandlerFunc
}

// JobScopeTenant 租户级任务：每个租户各自一份实例，在租户上下文中执行。
// JobScopePlatform 平台级任务：仅平台租户拥有实例，在平台上下文（可跨租户）中执行。
const (
	JobScopeTenant   = "tenant"
	JobScopePlatform = "platform"
)

// JobParamOption 下拉类型任务参数的候选项。
type JobParamOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// JobParam 描述任务参数，供前端动态渲染表单与服务端校验。
type JobParam struct {
	Key         string           `json:"key"`
	Label       string           `json:"label"`
	Type        string           `json:"type"` // string | number | boolean | select | datetime
	Required    bool             `json:"required"`
	Default     any              `json:"default,omitempty"`
	Options     []JobParamOption `json:"options,omitempty"`
	Placeholder string           `json:"placeholder,omitempty"`
	Desc        string           `json:"desc,omitempty"`
}

// Job 定时任务定义，各模块可向 JobRegistry 注册，由 scheduler 模块统一调度。
// 注册项即前台任务下拉选项与参数表单的数据源。
type Job struct {
	Key         string
	Name        string
	Description string
	DefaultCron string
	// Timeout 单次执行超时时间，<=0 时由调度器使用默认值（300s），最大 24h。
	Timeout time.Duration
	// Scope 任务作用域：tenant（默认）| platform。
	Scope  string
	Params []JobParam
	// Run 在调度器准备好的上下文中执行一次任务：租户任务已绑定租户上下文，平台任务已声明平台上下文。
	Run func(ctx context.Context, params map[string]any) error
}

// ApprovalRequest 通用审批提交请求。
type ApprovalRequest struct {
	BizType  string
	BizID    uuid.UUID
	Title    string
	Summary  string
	FormData map[string]any
}

// ApprovalResult 通用审批结果。
type ApprovalResult struct {
	InstanceID uuid.UUID
	Status     string // approved | pending | rejected
}

// ApprovalGateway 审批网关契约，默认直审，workflow 模块可替换。
type ApprovalGateway interface {
	Submit(ctx context.Context, req ApprovalRequest) (ApprovalResult, error)
}

// DirectApprovalGateway 默认直审实现。
type DirectApprovalGateway struct{}

func (DirectApprovalGateway) Submit(_ context.Context, _ ApprovalRequest) (ApprovalResult, error) {
	return ApprovalResult{Status: "approved"}, nil
}

// PrintGateway 打印网关契约，默认空实现（未装配 print 模块时安全降级），print 模块可替换。
// 业务模块通过 print/api.RegisterProvider(k.Ext.PrintGateway.Get(), provider) 完成零耦合注册。
type PrintGateway interface {
	Enabled() bool
}

// NoopPrintGateway 默认未启用打印模块的空实现。
type NoopPrintGateway struct{}

func (NoopPrintGateway) Enabled() bool { return false }

// TenantInitHook 新建租户时触发的初始化钩子。
type TenantInitHook func(ctx context.Context, tenantID uuid.UUID, adminPassword string) error

// HealthChecker 健康检查器，用于 /readyz。
type HealthChecker struct {
	Name  string
	Check func(ctx context.Context) error
}

// CapabilityProvider 向前端 /api/v1/system/capabilities 暴露模块公开配置。
type CapabilityProvider func() map[string]any

// TenantRunner 非 HTTP 场景的租户上下文执行契约。
// 未注册 tenant 模块时，Each/With 直接以原 ctx 执行一次，AsPlatform 原样返回，Validate 始终通过。
type TenantRunner interface {
	Each(ctx context.Context, fn func(tctx context.Context) error) error
	With(ctx context.Context, tenantID uuid.UUID, fn func(tctx context.Context) error) error
	AsPlatform(ctx context.Context) context.Context
	// Validate 校验租户是否存在、启用且未过期（供绕过 HTTP 租户中间件的入口如 /mcp 使用）。
	Validate(ctx context.Context, tenantID uuid.UUID) error
	// PlatformTenantID 返回平台租户固定 ID；未启用租户模块时返回 uuid.Nil。
	PlatformTenantID() uuid.UUID
}

type DefaultTenantRunner struct{}

func (DefaultTenantRunner) Validate(context.Context, uuid.UUID) error { return nil }

func (DefaultTenantRunner) PlatformTenantID() uuid.UUID { return uuid.Nil }

func (DefaultTenantRunner) Each(ctx context.Context, fn func(tctx context.Context) error) error {
	return fn(ctx)
}

func (DefaultTenantRunner) With(ctx context.Context, _ uuid.UUID, fn func(tctx context.Context) error) error {
	return fn(ctx)
}

func (DefaultTenantRunner) AsPlatform(ctx context.Context) context.Context {
	return ctx
}

// Registry 持有全部内核扩展点。
type Registry struct {
	DBScope          *SingleSlot[DBScope]
	CacheKeyer       *SingleSlot[CacheKeyer]
	IdentityResolver *SingleSlot[IdentityResolver]
	ApprovalGateway  *SingleSlot[ApprovalGateway]
	PrintGateway     *SingleSlot[PrintGateway]
	TenantRunner     *SingleSlot[TenantRunner]

	LoginHook      *MultiSlot[LoginHook]
	MeExtender     *MultiSlot[MeExtender]
	MenuFilter     *MultiSlot[MenuFilter]
	Middleware     *MultiSlot[OrderedMiddleware]
	JobRegistry    *MultiSlot[Job]
	TenantInitHook *MultiSlot[TenantInitHook]
	HealthChecker  *MultiSlot[HealthChecker]
	Capability     *MultiSlot[CapabilityProvider]
	AgentTool      *MultiSlot[AgentTool]
	AgentResource  *MultiSlot[AgentResource]
}

func NewRegistry() *Registry {
	return &Registry{
		DBScope:          NewSingleSlot[DBScope]("DBScope", DefaultDBScope{}),
		CacheKeyer:       NewSingleSlot[CacheKeyer]("CacheKeyer", DefaultCacheKeyer),
		IdentityResolver: NewSingleSlot[IdentityResolver]("IdentityResolver", DefaultIdentityResolver),
		ApprovalGateway:  NewSingleSlot[ApprovalGateway]("ApprovalGateway", DirectApprovalGateway{}),
		PrintGateway:     NewSingleSlot[PrintGateway]("PrintGateway", NoopPrintGateway{}),
		TenantRunner:     NewSingleSlot[TenantRunner]("TenantRunner", DefaultTenantRunner{}),

		LoginHook:      NewMultiSlot[LoginHook](),
		MeExtender:     NewMultiSlot[MeExtender](),
		MenuFilter:     NewMultiSlot[MenuFilter](),
		Middleware:     NewMultiSlot[OrderedMiddleware](),
		JobRegistry:    NewMultiSlot[Job](),
		TenantInitHook: NewMultiSlot[TenantInitHook](),
		HealthChecker:  NewMultiSlot[HealthChecker](),
		Capability:     NewMultiSlot[CapabilityProvider](),
		AgentTool:      NewMultiSlot[AgentTool](),
		AgentResource:  NewMultiSlot[AgentResource](),
	}
}
