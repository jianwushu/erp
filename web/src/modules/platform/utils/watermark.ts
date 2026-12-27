import type { UserInfo } from '@/kernel/stores/auth'
import type { EffectiveWatermarkConfig } from '@/modules/platform/api'

function pad2(n: number): string {
  return String(n).padStart(2, '0')
}

function maskPhone(phone?: string): string {
  const raw = (phone || '').trim()
  if (raw.length === 11) {
    return `${raw.slice(0, 3)}****${raw.slice(7)}`
  }
  return raw
}

/**
 * 将水印模板渲染为多行文本数组，供 el-watermark 使用。
 * 支持变量：{nickname} {username} {phone} {email} {date} {datetime}
 */
export function renderWatermarkLines(tpl: string, user: UserInfo | null, now = new Date()): string[] {
  const yyyy = now.getFullYear()
  const mm = pad2(now.getMonth() + 1)
  const dd = pad2(now.getDate())
  const hh = pad2(now.getHours())
  const mi = pad2(now.getMinutes())

  const vars: Record<string, string> = {
    nickname: user?.nickname || user?.username || '',
    username: user?.username || '',
    phone: maskPhone(user?.phone),
    email: user?.email || '',
    date: `${yyyy}-${mm}-${dd}`,
    datetime: `${yyyy}-${mm}-${dd} ${hh}:${mi}`,
  }

  const normalized = (tpl || '').replace(/\\n/g, '\n')
  const rendered = normalized.replace(/\{(nickname|username|phone|email|date|datetime)\}/g, (_, k: string) => vars[k] ?? '')
  return rendered
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0)
}

function matchPathPrefix(path: string, prefixes: string[]): boolean {
  const current = path || '/'
  return prefixes.some((raw) => {
    const p = raw.trim()
    if (!p) return false
    return current === p || current.startsWith(p.endsWith('/') ? p : `${p}/`)
  })
}

/**
 * 按水印配置的 scope 与路径列表判定当前路由是否显示水印。
 */
export function shouldShowWatermark(cfg: EffectiveWatermarkConfig | null, path: string): boolean {
  if (!cfg || !cfg.enabled) return false
  if (cfg.scope === 'include') {
    return matchPathPrefix(path, cfg.includePaths || [])
  }
  if (cfg.scope === 'exclude') {
    return !matchPathPrefix(path, cfg.excludePaths || [])
  }
  return true
}
