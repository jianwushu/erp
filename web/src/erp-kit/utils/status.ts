import { i18n } from '@/kernel/i18n'

// 供应链 + 生产单据统一状态（与后端 erpkit/docstate/status.go 对齐）
// 后端列表/详情返回 status / statusLabel / statusTag，前端统一用本模块做展示与筛选。

export type UnifiedStatusTag = 'primary' | 'success' | 'warning' | 'danger' | 'info'
export type StatusTagType = UnifiedStatusTag

export interface UnifiedStatusMeta {
  value: string
  label: string
  tagType: UnifiedStatusTag
}

const STATUS_DEFS: readonly { value: string; tagType: UnifiedStatusTag }[] = [
  { value: 'draft', tagType: 'info' },
  { value: 'pending', tagType: 'warning' },
  { value: 'rejected', tagType: 'danger' },
  { value: 'approved', tagType: 'primary' },
  { value: 'in_progress', tagType: 'warning' },
  { value: 'done', tagType: 'success' },
  { value: 'closed', tagType: 'info' },
  { value: 'voided', tagType: 'info' },
]

function statusLabel(value: string): string {
  const key = `erpKit.status.${value}`
  return i18n.global.te(key) ? String(i18n.global.t(key)) : value
}

export const UNIFIED_STATUS_OPTIONS: readonly UnifiedStatusMeta[] = STATUS_DEFS.map((d) => ({
  value: d.value,
  tagType: d.tagType,
  get label() {
    return statusLabel(d.value)
  },
}))

const TAG_SET = new Set<string>(['primary', 'success', 'warning', 'danger', 'info'])

/** 解析统一状态展示信息：优先使用后端返回的 statusLabel / statusTag，缺省回退到枚举默认值。 */
export function unifiedStatusMeta(status?: string, label?: string, tag?: string): UnifiedStatusMeta {
  const base = STATUS_DEFS.find((o) => o.value === status)
  const translated = base ? statusLabel(base.value) : ''
  return {
    value: status || '',
    label: (i18n.global.locale as any).value === 'en-US' ? translated || label || status || '-' : label || translated || status || '-',
    tagType: (tag && TAG_SET.has(tag) ? tag : base?.tagType || 'info') as UnifiedStatusTag,
  }
}

/** 按单据类型定制统一状态筛选选项，让下拉框文案与列表状态标签完全一致。 */
export function buildUnifiedStatusOptions(
  labelOverrides: Partial<Record<string, string>> = {},
  include?: readonly string[],
): UnifiedStatusMeta[] {
  const allow = include ? new Set(include) : null
  return STATUS_DEFS.filter((o) => !allow || allow.has(o.value)).map((o) => ({
    value: o.value,
    tagType: o.tagType,
    get label() {
      return (i18n.global.locale as any).value === 'en-US'
        ? statusLabel(o.value)
        : labelOverrides[o.value] || statusLabel(o.value)
    },
  }))
}

/** 判断统一状态是否属于给定集合（用于按钮显隐守卫）。 */
export function statusIn(status: string | undefined, allowed: readonly string[]): boolean {
  return !!status && allowed.includes(status)
}
