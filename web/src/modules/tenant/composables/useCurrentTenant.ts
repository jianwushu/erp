import { computed, effectScope, ref, watch } from 'vue'
import { useAuthStore } from '@/kernel/stores/auth'
import { getCurrentTenant, type CurrentTenantInfo } from '@/modules/tenant/api'

const currentTenant = ref<CurrentTenantInfo | null>(null)
const loading = ref(false)
let loadedSessionKey = ''
let inflight: Promise<CurrentTenantInfo | null> | null = null
let watcherScope: ReturnType<typeof effectScope> | null = null

function computeSessionKey(auth: ReturnType<typeof useAuthStore>): string {
  if (!auth.user?.id) return ''
  return `${auth.loginEntry}:${auth.user.id}`
}

async function loadForKey(key: string): Promise<CurrentTenantInfo | null> {
  if (!key) {
    currentTenant.value = null
    loadedSessionKey = ''
    return null
  }
  if (loadedSessionKey === key && currentTenant.value) {
    return currentTenant.value
  }
  if (inflight && loadedSessionKey === key) {
    return inflight
  }
  loadedSessionKey = key
  loading.value = true
  inflight = getCurrentTenant()
    .then((res) => {
      if (loadedSessionKey === key) {
        currentTenant.value = res || null
      }
      return currentTenant.value
    })
    .catch(() => {
      if (loadedSessionKey === key) {
        currentTenant.value = null
        loadedSessionKey = ''
      }
      return null
    })
    .finally(() => {
      if (loadedSessionKey === key || !loadedSessionKey) {
        loading.value = false
      }
      inflight = null
    })
  return inflight
}

export function useCurrentTenant() {
  const auth = useAuthStore()

  if (!watcherScope) {
    watcherScope = effectScope(true)
    watcherScope.run(() => {
      watch(
        () => computeSessionKey(auth),
        (key) => {
          void loadForKey(key)
        },
        { immediate: true },
      )
    })
  } else {
    const key = computeSessionKey(auth)
    if (key && loadedSessionKey !== key) {
      void loadForKey(key)
    }
  }

  const hasPackage = computed(() => Boolean(currentTenant.value && !currentTenant.value.isPlatform && currentTenant.value.package?.name))

  const remainingDays = computed<number | null>(() => {
    const raw = currentTenant.value?.expireAt
    if (!raw) return null
    const expireMs = new Date(raw).getTime()
    if (Number.isNaN(expireMs)) return null
    return Math.ceil((expireMs - Date.now()) / 86_400_000)
  })

  const isExpired = computed(() => remainingDays.value !== null && remainingDays.value < 0)
  const isExpiringSoon = computed(() => remainingDays.value !== null && remainingDays.value >= 0 && remainingDays.value <= 7)

  return {
    currentTenant,
    loading,
    hasPackage,
    remainingDays,
    isExpired,
    isExpiringSoon,
  }
}
