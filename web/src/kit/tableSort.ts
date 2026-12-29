/**
 * 将后端返回的数值或 decimal 字符串转为可比较的数字。
 * 空值、null、undefined 或脱敏占位符（如 "***"）返回 null。
 */
export function toSortableNumber(val: unknown): number | null {
  if (val === null || val === undefined || val === '') return null
  if (typeof val === 'number') return Number.isFinite(val) ? val : null
  if (typeof val === 'string') {
    const cleaned = val.trim().replace(/,/g, '')
    if (!cleaned) return null
    const num = Number(cleaned)
    return Number.isFinite(num) ? num : null
  }
  return null
}

/**
 * 为 el-table-column 生成按数值排序的 sort-method（适配后端 decimal 字符串及普通数值字段）。
 * 用法：<el-table-column prop="totalAmount" sortable :sort-method="sortNumeric('totalAmount')" />
 */
export function sortNumeric(field: string): (a: Record<string, any>, b: Record<string, any>) => number {
  return (a, b) => {
    const na = toSortableNumber(a?.[field])
    const nb = toSortableNumber(b?.[field])
    if (na === null && nb === null) return 0
    if (na === null) return -1
    if (nb === null) return 1
    return na - nb
  }
}
