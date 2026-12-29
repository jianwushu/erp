import { computed, ref, watch } from 'vue'
import { request } from '@/kernel/http'

export interface LineStockDetail {
  availableQty: number
  onHandQty: number
  reservedQty: number
  inTransitQty: number
  expectedInQty: number
  projectedAvailableQty: number
}

export interface UseLineAvailableStockOptions {
  /** 目标仓库 ID（为空时汇总全租户可用量） */
  warehouseId: () => string | null | undefined
  /** 当前明细行中的物料 ID 列表 */
  itemIds: () => Array<string | null | undefined>
  /** 是否启用自动查询（默认 true） */
  enabled?: () => boolean
}

const ZERO_DETAIL: LineStockDetail = {
  availableQty: 0,
  onHandQty: 0,
  reservedQty: 0,
  inTransitQty: 0,
  expectedInQty: 0,
  projectedAvailableQty: 0,
}

/**
 * 供应链出入库/调拨/领用单据通用：实时查询明细行物料的可用/现存/预留/调拨在途/预计入库（仅数量，无成本敏感字段）。
 */
export function useLineAvailableStock(options: UseLineAvailableStockOptions) {
  const detailMap = ref<Record<string, LineStockDetail>>({})
  const loading = ref(false)
  const error = ref('')
  let seq = 0

  const normalizedKey = computed(() => {
    if (options.enabled && !options.enabled()) return ''
    const wh = (options.warehouseId() || '').trim()
    const ids = Array.from(
      new Set((options.itemIds() || []).map((id) => (id || '').trim()).filter(Boolean)),
    ).sort()
    if (!ids.length) return ''
    return `${wh}|${ids.join(',')}`
  })

  async function refresh() {
    if (options.enabled && !options.enabled()) return
    const wh = (options.warehouseId() || '').trim()
    const ids = Array.from(
      new Set((options.itemIds() || []).map((id) => (id || '').trim()).filter(Boolean)),
    )
    if (!ids.length) {
      ++seq
      detailMap.value = {}
      error.value = ''
      loading.value = false
      return
    }
    const mySeq = ++seq
    loading.value = true
    error.value = ''
    try {
      const res = await request<{
        available?: Record<string, string | number>
        details?: Record<string, Partial<Record<keyof LineStockDetail, string | number>>>
      }>({
        url: '/inv/options/available',
        method: 'GET',
        params: {
          warehouseId: wh || undefined,
          itemIds: ids.join(','),
        },
      })
      if (mySeq !== seq) return
      const next: Record<string, LineStockDetail> = {}
      const rawDetails = res?.details || {}
      const rawAvail = res?.available || {}
      for (const id of ids) {
        const d = rawDetails[id]
        if (d) {
          next[id] = {
            availableQty: Number(d.availableQty ?? 0),
            onHandQty: Number(d.onHandQty ?? 0),
            reservedQty: Number(d.reservedQty ?? 0),
            inTransitQty: Number(d.inTransitQty ?? 0),
            expectedInQty: Number(d.expectedInQty ?? 0),
            projectedAvailableQty: Number(d.projectedAvailableQty ?? 0),
          }
        } else {
          const av = Number(rawAvail[id] ?? 0)
          next[id] = { ...ZERO_DETAIL, availableQty: av, onHandQty: av }
        }
      }
      detailMap.value = next
    } catch (e: any) {
      if (mySeq !== seq) return
      detailMap.value = {}
      error.value = e?.message || 'Stock lookup failed'
    } finally {
      if (mySeq === seq) loading.value = false
    }
  }

  watch(normalizedKey, () => {
    void refresh()
  }, { immediate: true })

  function detailOf(itemId?: string | null): LineStockDetail | null {
    const id = (itemId || '').trim()
    if (!id) return null
    return detailMap.value[id] ?? null
  }

  function totalSupplyOf(itemId?: string | null): number | null {
    const d = detailOf(itemId)
    return d ? d.availableQty + d.inTransitQty + d.expectedInQty : null
  }

  return {
    detailMap,
    loading,
    error,
    refresh,
    detailOf,
    totalSupplyOf,
  }
}
