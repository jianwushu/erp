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
const versions = new Map<string, number>()

function currentVersion(code: string): number {
  return versions.get(code) || 0
}

export function useDict(code: string): Ref<DictItem[]> {
  let target = dictCache.get(code)
  if (!target) {
    target = ref<DictItem[]>([])
    dictCache.set(code, target)
  }
  if (!loadedCodes.has(code) && !inflight.has(code)) {
    const version = currentVersion(code)
    const p = request<DictItem[]>({ url: `/system/dict/data/by-code/${encodeURIComponent(code)}`, method: 'GET' })
      .then((list) => {
        // 清理缓存后旧请求返回的结果不得覆盖新数据
        if (currentVersion(code) === version) {
          target!.value = list || []
          loadedCodes.add(code)
        }
        return target!.value
      })
      .catch(() => target!.value)
      .finally(() => {
        if (inflight.get(code) === p) inflight.delete(code)
      })
    inflight.set(code, p)
  }
  return target
}

export function clearDictCache(code?: string) {
  const codes = code
    ? [code]
    : Array.from(new Set([...dictCache.keys(), ...loadedCodes, ...inflight.keys()]))
  for (const c of codes) {
    versions.set(c, currentVersion(c) + 1)
    loadedCodes.delete(c)
    inflight.delete(c)
  }
  // 已挂载组件持有的是同一个 Ref，清缓存后立即重新拉取以刷新展示
  for (const c of codes) {
    if (dictCache.has(c)) useDict(c)
  }
}
