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
