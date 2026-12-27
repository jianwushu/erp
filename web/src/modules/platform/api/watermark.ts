import { request } from '@/kernel/http'

export type WatermarkScope = 'all' | 'include' | 'exclude'

export interface EffectiveWatermarkConfig {
  enabled: boolean
  contentTpl: string
  fontSize: number
  fontColor: string
  rotate: number
  gapX: number
  gapY: number
  zIndex: number
  scope: WatermarkScope
  excludePaths: string[]
  includePaths: string[]
}

export interface WatermarkConfig extends EffectiveWatermarkConfig {
  id?: string
  configKey?: string
  remark: string
  updatedAt?: string
}

export type SaveWatermarkConfigReq = EffectiveWatermarkConfig & {
  remark: string
}

export const getEffectiveWatermark = () =>
  request<EffectiveWatermarkConfig>({
    url: '/watermark/effective',
    method: 'GET',
  })

export const getWatermarkConfig = () =>
  request<WatermarkConfig>({
    url: '/watermark/config',
    method: 'GET',
  })

export const saveWatermarkConfig = (data: SaveWatermarkConfigReq) =>
  request<WatermarkConfig>({
    url: '/watermark/config',
    method: 'PUT',
    data,
  })

type WatermarkListener = (cfg: EffectiveWatermarkConfig) => void
const watermarkListeners = new Set<WatermarkListener>()
const WATERMARK_SYNC_KEY = 'ba:watermark:sync'

let storageBound = false
function handleStorageSync(ev: StorageEvent) {
  if (ev.key !== WATERMARK_SYNC_KEY || !ev.newValue) return
  try {
    const parsed = JSON.parse(ev.newValue) as { cfg?: EffectiveWatermarkConfig }
    if (!parsed?.cfg) return
    for (const fn of watermarkListeners) {
      fn(parsed.cfg)
    }
  } catch {
    // 忽略格式异常的跨标签同步数据
  }
}

export function emitWatermarkUpdated(cfg: EffectiveWatermarkConfig) {
  for (const fn of watermarkListeners) {
    fn(cfg)
  }
  try {
    localStorage.setItem(WATERMARK_SYNC_KEY, JSON.stringify({ ts: Date.now(), cfg }))
  } catch {
    // 忽略无痕模式或存储配额异常
  }
}

export function onWatermarkUpdated(fn: WatermarkListener): () => void {
  watermarkListeners.add(fn)
  if (!storageBound && typeof window !== 'undefined') {
    window.addEventListener('storage', handleStorageSync)
    storageBound = true
  }
  return () => {
    watermarkListeners.delete(fn)
    if (watermarkListeners.size === 0 && storageBound && typeof window !== 'undefined') {
      window.removeEventListener('storage', handleStorageSync)
      storageBound = false
    }
  }
}
