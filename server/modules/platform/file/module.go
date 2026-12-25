package file

import (
	"context"
	"time"

	coreapi "base-admin/modules/core/api"
	fileapi "base-admin/modules/platform/api"
	"base-admin/modules/platform/file/locales"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/schema"
)

// Module 通用附件与图片存储模块。
type Module struct {
	svc     *Service
	h       *handler
	userDir coreapi.UserDirectory
}

func New(userDirs ...coreapi.UserDirectory) *Module {
	var userDir coreapi.UserDirectory
	if len(userDirs) > 0 {
		userDir = userDirs[0]
	}
	return &Module{
		userDir: userDir,
		svc:     &Service{maxThumbWidth: maxThumbWidthPx, userDir: userDir},
	}
}

func (m *Module) Name() string { return "file" }

func (m *Module) DependsOn() []string { return []string{"core"} }

// API 暴露对外文件服务接口，供其他业务模块（如 impexp、mdm 等）注入使用。
func (m *Module) API() fileapi.Service {
	if m.svc == nil {
		m.svc = &Service{maxThumbWidth: maxThumbWidthPx, userDir: m.userDir}
	}
	return m.svc
}

func (m *Module) Setup(k *boot.Kernel) error {
	if err := k.I18n.Register(m.Name(), locales.FS); err != nil {
		return err
	}

	cfg := Config{
		Driver:    "local",
		LocalDir:  "./data/files",
		MaxSizeMB: defaultMaxSizeMB,
	}
	if err := k.Config.Section(m.Name(), &cfg); err != nil {
		return err
	}

	driver, err := newStorageDriver(cfg)
	if err != nil {
		return err
	}
	policy := newSecurityPolicy(cfg.MaxSizeMB, cfg.AllowedExts)
	if m.svc == nil {
		m.svc = newService(driver, policy)
	} else {
		m.svc.driver = driver
		m.svc.policy = policy
		m.svc.maxThumbWidth = maxThumbWidthPx
	}
	m.svc.userDir = m.userDir
	m.h = newHandler(m.svc)

	k.Ext.JobRegistry.Add(m.Name(), ext.Job{
		Key:         "file.temp.cleanup",
		Name:        "清理过期与未绑定临时附件",
		Description: "清理当前租户下超过 24 小时未绑定的临时附件及已过期的文件",
		DefaultCron: "0 4 * * *",
		Timeout:     10 * time.Minute,
		Run: func(ctx context.Context, _ map[string]any) error {
			// 调度器已按租户分别调度并绑定租户上下文，此处直接清理当前租户即可。
			return m.svc.CleanupExpired(ctx)
		},
	})
	m.registerMCPTools(k)

	return nil
}

func (m *Module) Schema() schema.Requirement {
	return schema.Requirement{
		Module:     "file",
		SchemaFile: "server/modules/platform/sql/schema.sql",
		SeedFile:   "server/modules/platform/sql/seed.sql",
		TenantFile: "server/modules/platform/sql/tenant.sql",
		Tables: []schema.TableSpec{
			{
				Name: "file_object",
				Columns: []string{
					"id", "biz_type", "biz_id", "tag", "orig_name",
					"storage_key", "mime_type", "size_bytes", "sha256",
					"width", "height", "thumb_key", "is_temp", "expires_at",
				},
				Tenant: true,
			},
		},
	}
}

func (m *Module) Routes(r *boot.Router) {
	g := r.Authed.Group("/file")
	g.POST("/upload", r.Perm(PermFileUpload), r.OperLog("附件上传", httpx.OpCreate), m.h.upload)
	g.GET("/objects", r.Perm(PermFileList), m.h.list)
	g.GET("/objects/:id/content", m.h.content)
	g.GET("/objects/:id/thumb", m.h.thumb)
	g.GET("/objects/:id/download", m.h.download)
	g.DELETE("/objects/:id", r.Perm(PermFileRemove), r.OperLog("附件删除", httpx.OpDelete), m.h.remove)
}
