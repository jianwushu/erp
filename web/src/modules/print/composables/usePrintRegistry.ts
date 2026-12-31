import { computed, ref } from 'vue'
import { useAuthStore } from '@/kernel/stores/auth'
import { getAccessToken } from '@/kernel/http'
import { hasPerm } from '@/kernel/directives/perm'
import { listPrintBizTypes, type PrintBizMeta } from '@/modules/print/api'

const bizTypeList = ref<PrintBizMeta[]>([])
const loaded = ref(false)
let inFlight: Promise<void> | null = null

const bizTypeMap = computed(() => {
  const map = new Map<string, PrintBizMeta>()
  for (const item of bizTypeList.value) {
    if (item?.bizType) {
      map.set(item.bizType, item)
    }
  }
  return map
})

/**
 * 拉取并缓存后端已注册的打印业务类型列表（全局仅请求一次；未启用 print 模块时零请求安全降级）。
 */
export async function ensurePrintRegistryLoaded(force = false): Promise<void> {
  if (loaded.value && !force) return
  if (inFlight && !force) return inFlight

  inFlight = (async () => {
    try {
      const authStore = useAuthStore()
      await authStore.fetchCapabilities().catch(() => null)
      const mods = authStore.capabilities?.modules || []
      const printEnabled = mods.includes('print') || Boolean(authStore.capabilities?.config?.print?.enabled)
      if (!printEnabled) {
        bizTypeList.value = []
        loaded.value = true
        return
      }
      if (!authStore.user && !getAccessToken()) {
        return
      }
      const list = await listPrintBizTypes()
      bizTypeList.value = Array.isArray(list) ? list : []
      loaded.value = true
    } catch {
      // 打印服务不可用或无权限时安全降级，不阻断业务页面
      bizTypeList.value = []
    } finally {
      inFlight = null
    }
  })()

  return inFlight
}

/**
 * 重置打印注册缓存（如切换账号/租户或重新加载时调用）。
 */
export function resetPrintRegistry(): void {
  bizTypeList.value = []
  loaded.value = false
  inFlight = null
}

/**
 * 根据业务类型标识查找已注册的打印元数据。
 * 兼容点号（如 pur.order）与下划线（如 pur_order）两种常见单据标识写法。
 */
export function getPrintMeta(bizType?: string): PrintBizMeta | undefined {
  const key = bizType?.trim()
  if (!key) return undefined
  const map = bizTypeMap.value
  const exact = map.get(key)
  if (exact) return exact
  // 兼容 billType（pur_order -> pur.order）
  const idx = key.indexOf('_')
  if (idx > 0) {
    const dotKey = `${key.slice(0, idx)}.${key.slice(idx + 1)}`
    const found = map.get(dotKey)
    if (found) return found
  }
  // 反向兼容（pur.order -> pur_order）
  if (key.includes('.')) {
    const underKey = key.replace('.', '_')
    const found = map.get(underKey)
    if (found) return found
  }
  return undefined
}

/**
 * 判断指定业务类型是否具备可用的打印能力：
 * 1. 已在后端打印模块注册 Provider；
 * 2. 当前租户存在至少 1 个启用状态的可用打印模板；
 * 3. 当前用户满足打印数据读取权限。
 */
export function canPrintBiz(bizType?: string): boolean {
  const meta = getPrintMeta(bizType)
  if (!meta || !meta.hasTemplate) return false
  if (meta.requiredPerm && !hasPerm(meta.requiredPerm)) {
    return false
  }
  return true
}

/**
 * 业务页面与表单壳通用的打印注册感知 Composable。
 * 后端模块向 k.Ext.PrintGateway 注册 Provider 后，前端自动感知并带出打印操作。
 */
export function usePrintRegistry(autoLoad = true) {
  if (autoLoad) {
    void ensurePrintRegistryLoaded()
  }
  return {
    bizTypes: bizTypeList,
    loaded,
    ensureLoaded: ensurePrintRegistryLoaded,
    getPrintMeta,
    canPrint: canPrintBiz,
  }
}
