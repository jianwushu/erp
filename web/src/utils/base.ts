// 应用部署基路径工具：支持通过 VITE_BASE 部署到子路径（如 /admin/）。
function normalizeBase(raw: string): string {
  let base = (raw || '/').trim()
  if (!base.startsWith('/')) base = `/${base}`
  if (!base.endsWith('/')) base = `${base}/`
  return base
}

export const APP_BASE = normalizeBase(import.meta.env.BASE_URL || '/')

/** 将应用内路径（如 /login、/api/v1）拼接上部署基路径。 */
export function appPath(path: string): string {
  const baseNoSlash = APP_BASE.replace(/\/$/, '')
  const p = path.startsWith('/') ? path : `/${path}`
  return `${baseNoSlash}${p}`
}

/** 去掉路径中的部署基路径，得到 vue-router 使用的应用内路径。 */
export function stripAppBase(path: string): string {
  const baseNoSlash = APP_BASE.replace(/\/$/, '')
  if (baseNoSlash && path.startsWith(baseNoSlash)) {
    const rest = path.slice(baseNoSlash.length)
    return rest.startsWith('/') ? rest : `/${rest}`
  }
  return path
}
