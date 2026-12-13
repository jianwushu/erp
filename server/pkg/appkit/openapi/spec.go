package openapi

import (
	"net/http"
	"regexp"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

var ginParamRe = regexp.MustCompile(`:([a-zA-Z0-9_]+)`)

// BuildSpec 基于 Gin 已注册的路由表生成轻量级 OpenAPI 3.1 文档对象。
func BuildSpec(title, version string, routes gin.RoutesInfo) map[string]any {
	paths := make(map[string]map[string]any)
	sorted := make(gin.RoutesInfo, len(routes))
	copy(sorted, routes)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Path == sorted[j].Path {
			return sorted[i].Method < sorted[j].Method
		}
		return sorted[i].Path < sorted[j].Path
	})

	for _, r := range sorted {
		if !strings.HasPrefix(r.Path, "/api/") && r.Path != "/mcp" {
			continue
		}
		oaPath := ginParamRe.ReplaceAllString(r.Path, `{$1}`)
		if paths[oaPath] == nil {
			paths[oaPath] = make(map[string]any)
		}
		method := strings.ToLower(r.Method)
		op := map[string]any{
			"operationId": method + "_" + strings.NewReplacer("/", "_", "{", "", "}", "", "-", "_").Replace(strings.TrimPrefix(oaPath, "/")),
			"tags":        []string{inferTag(r.Path)},
			"responses": map[string]any{
				"200": map[string]any{
					"description": "OK",
				},
			},
		}
		if matches := ginParamRe.FindAllStringSubmatch(r.Path, -1); len(matches) > 0 {
			params := make([]map[string]any, 0, len(matches))
			for _, m := range matches {
				params = append(params, map[string]any{
					"name":     m[1],
					"in":       "path",
					"required": true,
					"schema":   map[string]any{"type": "string"},
				})
			}
			op["parameters"] = params
		}
		if !isPublicPath(r.Path) {
			op["security"] = []map[string]any{{"bearerAuth": []string{}}}
		}
		paths[oaPath][method] = op
	}

	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":   title,
			"version": version,
		},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"bearerAuth": map[string]any{
					"type":         "http",
					"scheme":       "bearer",
					"bearerFormat": "JWT / PAT",
				},
			},
		},
		"paths": paths,
	}
}

func inferTag(path string) string {
	if path == "/mcp" {
		return "mcp"
	}
	trimmed := strings.TrimPrefix(path, "/api/v1/")
	if idx := strings.IndexByte(trimmed, '/'); idx > 0 {
		return trimmed[:idx]
	}
	return "default"
}

func isPublicPath(path string) bool {
	return path == "/api/v1/system/capabilities" ||
		path == "/api/v1/system/auth/captcha" ||
		path == "/api/v1/system/auth/login" ||
		path == "/api/v1/system/auth/refresh"
}

// MountRoutes 挂载 /openapi.json 与 /docs（仅应在开发模式调用）。
func MountRoutes(engine *gin.Engine, title, version string) {
	engine.GET("/openapi.json", func(c *gin.Context) {
		c.JSON(http.StatusOK, BuildSpec(title, version, engine.Routes()))
	})
	engine.GET("/docs", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(docsHTML))
	})
}

const docsHTML = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>base-admin API Docs</title>
  <style>
    body { font-family: system-ui, -apple-system, sans-serif; margin: 0; padding: 24px; background: #f8fafc; color: #0f172a; }
    .wrap { max-width: 960px; margin: 0 auto; }
    h1 { font-size: 22px; margin-bottom: 8px; }
    .meta { color: #64748b; font-size: 13px; margin-bottom: 20px; }
    .item { background: #fff; border: 1px solid #e2e8f0; border-radius: 8px; padding: 10px 14px; margin-bottom: 8px; display: flex; gap: 12px; align-items: center; }
    .method { font-weight: 700; font-size: 12px; padding: 2px 8px; border-radius: 4px; text-transform: uppercase; min-width: 54px; text-align: center; }
    .get { background: #dbeafe; color: #1d4ed8; }
    .post { background: #dcfce7; color: #15803d; }
    .put { background: #fef3c7; color: #b45309; }
    .delete { background: #fee2e2; color: #b91c1c; }
    .path { font-family: ui-monospace, monospace; font-size: 13px; }
    .tag { margin-left: auto; font-size: 12px; color: #64748b; background: #f1f5f9; padding: 2px 8px; border-radius: 999px; }
  </style>
</head>
<body>
  <div class="wrap">
    <h1>base-admin OpenAPI 3.1</h1>
    <div class="meta">规范文件：<a href="/openapi.json" target="_blank">/openapi.json</a></div>
    <div id="list">Loading...</div>
  </div>
  <script>
    fetch('/openapi.json').then(r => r.json()).then(spec => {
      const rows = [];
      for (const [path, ops] of Object.entries(spec.paths || {})) {
        for (const [m, op] of Object.entries(ops)) {
          const tag = (op.tags && op.tags[0]) || '';
          rows.push('<div class="item"><span class="method ' + m + '">' + m + '</span><span class="path">' + path + '</span><span class="tag">' + tag + '</span></div>');
        }
      }
      document.getElementById('list').innerHTML = rows.join('');
    });
  </script>
</body>
</html>`
