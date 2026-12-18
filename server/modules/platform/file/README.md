# file 模块（通用附件与图片存储）

提供跨业务模块复用的附件与图片上传、安全校验、缩略图生成、对象存储（本地磁盘 / S3 兼容协议）以及临时文件定时清理能力。

## 能力概览

- **对外服务契约**（`server/modules/platform/api`）：通过 `Module.API()` 暴露 `SaveBytes`、`ReadBytes`、`Bind`、`ListByBiz`、`Delete`，供其他模块（如 `impexp`、物料/单据附件等）直接调用。
- **双存储驱动**（`storage.go`）：
  - `local`：本地目录存储（默认 `./data/files`），内置路径穿越防护。
  - `s3`：纯 Go 标准库实现 AWS SigV4 签名，零外部依赖，兼容 MinIO、阿里云 OSS、腾讯云 COS。
- **安全与缩略图**（`security.go`、`thumb.go`）：
  - 严格拦截可执行/脚本扩展名（`.html/.htm/.svg/.js/.mjs/.exe/.bat/.cmd/.sh/.ps1/.php`）与危险 MIME 嗅探结果。
  - 默认白名单：`jpg, jpeg, png, webp, pdf, xlsx, xls, csv, docx, dwg, dxf`，默认单文件上限 20MB。
  - 纯 Go 解码 JPEG/PNG 提取宽高，并对宽 > 320px 的图片自动生成等比双线性缩略图。
- **定时清理任务**：在 `Setup` 中向 `JobRegistry` 注册 `file.temp.cleanup`（默认 `0 4 * * *`），按租户遍历清理超过 24 小时未绑定的临时附件及已过期的文件。

## 启用步骤

1. 在 `server/modules/registry.go` 中通过 `platform.New()` 装配（子域内部自动注册）。
2. 人工执行 SQL：
   ```bash
   psql "$BA_DATABASE_DSN" -f server/modules/platform/sql/schema.sql
   psql "$BA_DATABASE_DSN" -f server/modules/platform/sql/seed.sql
   # 租户系统再执行：
   # psql "$BA_DATABASE_DSN" -f server/modules/platform/sql/tenant.sql
   ```
3. 执行 `go run ./cmd/server --check` 验证通过后启动。

## 配置参数（可选）

在 `config.yaml` 中可配置 `file` 段（不配置则全部使用默认值）：

```yaml
file:
  driver: local           # local | s3
  localDir: ./data/files  # driver=local 时的根目录
  maxSizeMB: 20           # 单文件大小上限（MB）
  allowedExts:            # 可选，留空使用默认安全白名单
    - jpg
    - jpeg
    - png
    - webp
    - pdf
    - xlsx
    - xls
    - csv
    - docx
    - dwg
    - dxf
  s3:                     # driver=s3 时必填
    endpoint: http://127.0.0.1:9000
    region: us-east-1
    bucket: base-admin
    accessKey: minioadmin
    secretKey: minioadmin
    usePathStyle: true    # MinIO 设为 true，OSS/COS 通常设为 false
    prefix: files
```

## HTTP 接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| `POST` | `/api/v1/file/upload` | `file:upload` | multipart 上传（字段 `file`，可选 `bizType`/`bizId`/`tag`） |
| `GET` | `/api/v1/file/objects` | `file:list` | 分页列表（支持 `keyword`/`bizType`/`isTemp`） |
| `GET` | `/api/v1/file/objects/:id/content` | 登录即可 | 读取原文件内容（带 `X-Content-Type-Options: nosniff`） |
| `GET` | `/api/v1/file/objects/:id/thumb` | 登录即可 | 读取缩略图（无缩略图时回退原图） |
| `GET` | `/api/v1/file/objects/:id/download` | 登录即可 | 附件下载（`Content-Disposition: attachment`） |
| `DELETE` | `/api/v1/file/objects/:id` | `file:remove` | 软删除附件并清理存储文件 |
