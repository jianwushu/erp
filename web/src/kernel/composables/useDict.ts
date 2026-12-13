import { ref, type Ref } from 'vue'
import { request } from '../http'

export interface DictItem {
  id: string
  dictCode: string
  label: string
  labelI18n?: Record<string, string>
  value: string
  tagType: '' | 'primary' | 'success' | 'info' | 'warning' | 'danger'
  sort: number
}

const dictCache = new Map<string, Ref<DictItem[]>>()
const loadedCodes = new Set<string>()
const inflight = new Map<string, Promise<DictItem[]>>()

export function useDict(code: string): Ref<DictItem[]> {
  let target = dictCache.get(code)
  if (!target) {
    target = ref<DictItem[]>([])
    dictCache.set(code, target)
  }
  if (!loadedCodes.has(code) && !inflight.has(code)) {
    const p = request<DictItem[]>({ url: `/system/dict/data/by-code/${encodeURIComponent(code)}`, method: 'GET' })
      .then((list) => {
        target!.value = list || []
        loadedCodes.add(code)
        return target!.value
      })
      .catch(() => target!.value)
      .finally(() => {
        inflight.delete(code)
      })
    inflight.set(code, p)
  }
  return target
}

export function clearDictCache(code?: string) {
  if (code) {
    dictCache.delete(code)
    loadedCodes.delete(code)
  } else {
    dictCache.clear()
    loadedCodes.clear()
  }
}
