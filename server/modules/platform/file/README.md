# `file` 子域（通用附件与图片存储）

隶属 `platform` 聚合模块（`DependsOn = ["core"]`），提供跨业务模块复用的附件与图片上传、安全校验、缩略图生成、对象存储（本地磁盘 / S3 兼容协议）及临时文件定时清理能力。

## 能力概览

- **对外服务契约（`server/modules/platform/api.Service`）**：通过 `platformMod.FileAPI()` 暴露 `SaveBytes`、`ReadBytes`、`Bind`、`ListByBiz`、`Delete`，供 `bill`、`mdm`、`platform/impexp`、`platform/message` 等模块调用。
- **双存储驱动（`storage.go`）**：
  - `local`：本地目录存储（默认 `./data/files`），内置路径穿越防护；
  - `s3`：纯 Go 标准库实现 AWS SigV4 签名，零外部依赖，兼容 MinIO、阿里云 OSS、腾讯云 COS。
- **安全与缩略图（`security.go`、`thumb.go`）**：
  - 拦截可执行/脚本扩展名与危险 MIME 嗅探结果，文件名超 255 rune 自动截断清洗；
  - 默认白名单：`jpg, jpeg, png, webp, pdf, ofd, xlsx, xls, csv, docx, dwg, dxf`，单文件默认上限 20MB；
  - 纯 Go 解码 JPEG/PNG 提取宽高（像素上限 16,000,000 防解压炸弹），宽 > 320px 自动生成等比缩略图；`/content` 响应自带 `X-Content-Type-Options: nosniff`、`Cache-Control: private, max-age=300`、`Content-Disposition: inline` 与 `Access-Control-Expose-Headers: Content-Disposition`。
- **定时清理任务**：向 `JobRegistry` 注册租户级任务 `file.temp.cleanup`（默认 `0 4 * * *`，超时 10m），由调度器按租户上下文分别执行，每批 500 条清理超过 24 小时未绑定的临时附件及已过期文件。
- **列表审计回填**：构造时接收 `coreapi.UserDirectory`，列表查询自动回填 `CreatedByName` / `UpdatedByName`。

## 启用与人工执行 SQL

随 `platform` 聚合模块自动装配，执行 `server/modules/platform/sql/{schema,seed,tenant}.sql`（表名：`file_object`，租户隔离）。

## 配置参数（`config.yaml` 可选）

```yaml
file:
  driver: local           # local | s3
  localDir: ./data/files  # driver=local 时的根目录
  maxSizeMB: 20           # 单文件大小上限（MB）
  allowedExts:            # 可选，留空使用默认安全白名单（含 ofd）
    - jpg
    - jpeg
    - png
    - webp
    - pdf
    - ofd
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

## 权限码、HTTP 接口与 MCP

- **权限码**：`file:list`、`file:upload`、`file:remove`。
- **MCP 工具**：`file_list`（只读，`file:list`，支持分页上限 50 及 `keyword`/`bizType`/`bizId`/`tag`/`isTemp` 过滤）。
- **前端视图**：`web/src/modules/platform/views/file/FileListView.vue`（菜单 `file/objects`）。

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| `POST` | `/api/v1/file/upload` | `file:upload` | multipart 上传（字段 `file`，可选 `bizType`/`bizId`/`tag`） |
| `GET` | `/api/v1/file/objects` | `file:list` | 分页列表（支持 `keyword`/`bizType`/`isTemp`） |
| `GET` | `/api/v1/file/objects/:id/content` | 登录即可 | 读取原文件内容 |
| `GET` | `/api/v1/file/objects/:id/thumb` | 登录即可 | 读取缩略图（无缩略图回退原图） |
| `GET` | `/api/v1/file/objects/:id/download` | 登录即可 | 附件下载（`Content-Disposition: attachment`） |
| `DELETE` | `/api/v1/file/objects/:id` | `file:remove` | 软删除附件并清理存储文件 |
