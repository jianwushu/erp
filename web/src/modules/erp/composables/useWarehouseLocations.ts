import { computed, ref, type Ref } from 'vue'
import { listMdmOptions, type MdmLocation, type MdmWarehouse } from '@/modules/erp/mdm/api'

export const ZERO_UUID = '00000000-0000-0000-0000-000000000000'

/** 将空值或哨兵 ZeroUUID 归一化为空字符串，便于表单绑定与展示判断 */
export function normalizeLocationId(id?: string | null): string {
  const s = (id ?? '').trim()
  if (!s || s === ZERO_UUID) return ''
  return s
}

/** 提交后端时将空值或 ZeroUUID 转为 undefined，避免触发 UUID 解析报错 */
export function toPayloadLocationId(id?: string | null): string | undefined {
  const s = normalizeLocationId(id)
  return s || undefined
}

/** 格式化库位标签（如 RAW-A01 电子料防潮区 A01） */
export function formatLocationLabel(loc: Pick<MdmLocation, 'locCode' | 'locName'>): string {
  if (loc.locCode && loc.locName) return `${loc.locCode} ${loc.locName}`
  return loc.locCode || loc.locName || '-'
}

export interface WarehouseLocationItem {
  id: string
  warehouseId: string
  locCode: string
  locName: string
  status?: string
}

/**
 * 仓库-库位联动 Composable（供 inv / pur / sal / mfg 页面复用）。
 * - 一次性拉取库位主档，支持全页按 warehouseId 过滤选项与按 locationId 翻译展示名称；
 * - 结合仓库列表判断某仓库是否开启 enableLocation。
 */
export function useWarehouseLocations(warehousesRef?: Ref<MdmWarehouse[]>) {
  const locations = ref<WarehouseLocationItem[]>([])
  const loadingLocations = ref(false)

  const locationMap = computed(() => {
    const m = new Map<string, WarehouseLocationItem>()
    for (const loc of locations.value) {
      m.set(loc.id, loc)
    }
    return m
  })

  const warehouseMap = computed(() => {
    const m = new Map<string, MdmWarehouse>()
    for (const wh of warehousesRef?.value ?? []) {
      m.set(wh.id, wh)
    }
    return m
  })

  async function loadLocations(warehouseId?: string) {
    loadingLocations.value = true
    try {
      const opts = await listMdmOptions(['locations'])
      const all = opts?.locations || []
      const list = warehouseId ? all.filter((l) => l.warehouseId === warehouseId) : all
      if (warehouseId) {
        const others = locations.value.filter((l) => l.warehouseId !== warehouseId)
        locations.value = [...others, ...list]
      } else {
        locations.value = list
      }
    } catch {
      // 网络异常时静默降级，不阻塞主表单
    } finally {
      loadingLocations.value = false
    }
  }

  function isLocationEnabled(warehouseId?: string | null): boolean {
    if (!warehouseId) return false
    const wh = warehouseMap.value.get(warehouseId)
    return !!wh?.enableLocation
  }

  function getWarehouseLocations(warehouseId?: string | null, activeOnly = true): WarehouseLocationItem[] {
    if (!warehouseId) return []
    return locations.value.filter(
      (l) => l.warehouseId === warehouseId && (!activeOnly || !l.status || l.status === 'active'),
    )
  }

  function formatLocation(
    locationId?: string | null,
    locCode?: string,
    locName?: string,
  ): string {
    if (locCode && locName) return `${locCode} ${locName}`
    if (locCode || locName) return locCode || locName || '-'
    const id = normalizeLocationId(locationId)
    if (!id) return '-'
    const found = locationMap.value.get(id)
    if (found) return formatLocationLabel(found)
    return id.slice(0, 8)
  }

  return {
    locations,
    loadingLocations,
    locationMap,
    loadLocations,
    isLocationEnabled,
    getWarehouseLocations,
    formatLocation,
  }
}
