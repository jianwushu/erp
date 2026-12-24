/**
 * 将日期字符串（如 YYYY-MM-DD）转换为后端 Go time.Time 可解析的 RFC3339 字符串。
 * 若输入为空或 '-' 占位符则返回 null；若已包含 'T' 时间部分则原样返回。
 */
export function toRfc3339Date(val?: string | null): string | null {
  if (!val) return null
  const s = String(val).trim()
  if (!s || s === '-') return null
  if (s.includes('T')) return s
  return `${s.slice(0, 10)}T00:00:00Z`
}

/**
 * 将后端日期/时间字符串格式化为 `YYYY-MM-DD`。空值返回 '-'。
 */
export function formatDate(val?: string | null): string {
  if (!val) return '-'
  const s = String(val).trim()
  if (!s) return '-'
  if (/^\d{4}-\d{2}-\d{2}/.test(s)) return s.slice(0, 10)
  const d = new Date(s)
  if (Number.isNaN(d.getTime())) return '-'
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

/**
 * 将后端时间字符串格式化为 `YYYY-MM-DD HH:mm:ss`（本地时区）。
 * 空值或非法时间返回 '-'，供审计信息等只读展示使用。
 */
export function formatDateTime(val?: string | null): string {
  if (!val) return '-'
  const d = new Date(String(val))
  if (Number.isNaN(d.getTime())) return '-'
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}
