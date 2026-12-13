/**
 * 时间展示格式化（前端统一入口）
 *
 * 后端接口统一输出 ISO 8601（如 `2026-12-11T16:29:20.9227+08:00`），
 * 展示层一律经由此处转换，禁止在页面里直接输出原始字符串或使用
 * `toLocaleString()`（受浏览器语言环境影响，格式不可控）。
 *
 * 约定：
 * - 默认 `YYYY-MM-DD HH:mm:ss`；
 * - 需要精确到毫秒的业务（日志排查等）使用 `formatDateTimeMs`，输出 `YYYY-MM-DD HH:mm:ss.SSS`；
 * - 仅需要日期时使用 `formatDate`，输出 `YYYY-MM-DD`。
 */

type TimeInput = string | number | Date | null | undefined

const pad = (n: number, len = 2) => String(n).padStart(len, '0')

/** 无时区标识的 `YYYY-MM-DD HH:mm:ss[.SSS]` 按本地时间解析，避免各浏览器解析差异 */
const LOCAL_RE = /^(\d{4})-(\d{1,2})-(\d{1,2})[ T](\d{1,2}):(\d{1,2}):(\d{1,2})(?:\.(\d{1,9}))?$/
/** 纯日期（无时间、无时区）同样按本地时间解析，避免被当作 UTC 而偏移时区 */
const DATE_ONLY_RE = /^(\d{4})-(\d{1,2})-(\d{1,2})$/

function toDate(value: TimeInput): Date | null {
  if (value === null || value === undefined || value === '') return null
  if (value instanceof Date) return Number.isNaN(value.getTime()) ? null : value
  if (typeof value === 'number') {
    const d = new Date(value)
    return Number.isNaN(d.getTime()) ? null : d
  }
  const text = String(value).trim()
  const m = LOCAL_RE.exec(text)
  if (m) {
    // 毫秒/微秒按 3 位截断（不做四舍五入）
    const ms = m[7] ? Number(m[7].slice(0, 3).padEnd(3, '0')) : 0
    return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]), Number(m[4]), Number(m[5]), Number(m[6]), ms)
  }
  const d0 = DATE_ONLY_RE.exec(text)
  if (d0) return new Date(Number(d0[1]), Number(d0[2]) - 1, Number(d0[3]))
  const d = new Date(text)
  return Number.isNaN(d.getTime()) ? null : d
}

function format(date: Date, withMs: boolean): string {
  const base = `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
  return withMs ? `${base}.${pad(date.getMilliseconds(), 3)}` : base
}

/** 统一时间格式：`YYYY-MM-DD HH:mm:ss` */
export function formatDateTime(value: TimeInput, fallback = '-'): string {
  const date = toDate(value)
  return date ? format(date, false) : fallback
}

/** 精确到毫秒：`YYYY-MM-DD HH:mm:ss.SSS`（仅日志等确需毫秒的业务使用） */
export function formatDateTimeMs(value: TimeInput, fallback = '-'): string {
  const date = toDate(value)
  return date ? format(date, true) : fallback
}

/** 仅日期：`YYYY-MM-DD` */
export function formatDate(value: TimeInput, fallback = '-'): string {
  const date = toDate(value)
  return date ? format(date, false).slice(0, 10) : fallback
}
