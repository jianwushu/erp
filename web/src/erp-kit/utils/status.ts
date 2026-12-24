// 供应链 + 生产单据统一状态（与后端 erpkit/docstate/status.go 对齐）
// 后端列表/详情返回 status / statusLabel / statusTag，前端统一用本模块做展示与筛选。

export type UnifiedStatusTag = 'primary' | 'success' | 'warning' | 'danger' | 'info'
export type StatusTagType = UnifiedStatusTag

export interface UnifiedStatusMeta {
  value: string
  label: string
  tagType: UnifiedStatusTag
}

export const UNIFIED_STATUS_OPTIONS: readonly UnifiedStatusMeta[] = [
  { value: 'draft', label: '草稿', tagType: 'info' },
  { value: 'pending', label: '审批中', tagType: 'warning' },
  { value: 'rejected', label: '已驳回', tagType: 'danger' },
  { value: 'approved', label: '已审核待执行', tagType: 'primary' },
  { value: 'in_progress', label: '执行中', tagType: 'warning' },
  { value: 'done', label: '执行完成', tagType: 'success' },
  { value: 'closed', label: '已关闭', tagType: 'info' },
  { value: 'voided', label: '已作废', tagType: 'info' },
]

const TAG_SET = new Set<string>(['primary', 'success', 'warning', 'danger', 'info'])

/** 解析统一状态展示信息：优先使用后端返回的 statusLabel / statusTag，缺省回退到枚举默认值。 */
export function unifiedStatusMeta(status?: string, label?: string, tag?: string): UnifiedStatusMeta {
  const base = UNIFIED_STATUS_OPTIONS.find((o) => o.value === status)
  return {
    value: status || '',
    label: label || base?.label || status || '-',
    tagType: (tag && TAG_SET.has(tag) ? tag : base?.tagType || 'info') as UnifiedStatusTag,
  }
}

/** 按单据类型定制统一状态筛选选项，让下拉框文案与列表状态标签完全一致。 */
export function buildUnifiedStatusOptions(
  labelOverrides: Partial<Record<string, string>> = {},
  include?: readonly string[],
): UnifiedStatusMeta[] {
  const allow = include ? new Set(include) : null
  return UNIFIED_STATUS_OPTIONS.filter((o) => !allow || allow.has(o.value)).map((o) => ({
    ...o,
    label: labelOverrides[o.value] || o.label,
  }))
}

/** 判断统一状态是否属于给定集合（用于按钮显隐守卫）。 */
export function statusIn(status: string | undefined, allowed: readonly string[]): boolean {
  return !!status && allowed.includes(status)
}
