package locales

import "embed"

// FS 嵌入 core 模块按语言与功能域拆分的全部 YAML 词条。
//
//go:embed zh-CN/*.yaml en-US/*.yaml
var FS embed.FS
