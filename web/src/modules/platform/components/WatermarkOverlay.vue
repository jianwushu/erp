<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useAuthStore } from '@/kernel/stores/auth'
import {
  getEffectiveWatermark,
  onWatermarkUpdated,
  type EffectiveWatermarkConfig,
} from '@/modules/platform/api'
import { renderWatermarkLines, shouldShowWatermark } from '../utils/watermark'

const route = useRoute()
const auth = useAuthStore()

const config = ref<EffectiveWatermarkConfig | null>(null)
const nowTick = ref(new Date())
let minuteTimer: number | null = null
let unsubscribe: (() => void) | null = null

async function loadEffective() {
  if (!auth.user) {
    config.value = null
    return
  }
  try {
    config.value = await getEffectiveWatermark()
  } catch {
    // 静默降级，避免因网络或未建表影响主界面正常使用
    config.value = null
  }
}

const visible = computed(() => {
  if (!auth.user || !config.value) return false
  return shouldShowWatermark(config.value, route.path)
})

const needsClockTick = computed(() => {
  if (!visible.value || !config.value) return false
  return /\{(date|datetime)\}/.test(config.value.contentTpl || '')
})

function syncClockTimer(active: boolean) {
  if (active) {
    nowTick.value = new Date()
    if (minuteTimer === null) {
      minuteTimer = window.setInterval(() => {
        nowTick.value = new Date()
      }, 60_000)
    }
    return
  }
  if (minuteTimer !== null) {
    window.clearInterval(minuteTimer)
    minuteTimer = null
  }
}

const contentLines = computed(() => {
  if (!config.value) return []
  return renderWatermarkLines(config.value.contentTpl, auth.user, nowTick.value)
})

const fontConfig = computed(() => ({
  color: config.value?.fontColor || 'rgba(100, 116, 139, 0.14)',
  fontSize: config.value?.fontSize || 14,
}))

const gapConfig = computed<[number, number]>(() => [
  config.value?.gapX || 140,
  config.value?.gapY || 110,
])

watch(
  () => auth.user?.id,
  (uid) => {
    if (uid) {
      loadEffective()
    } else {
      config.value = null
    }
  },
  { immediate: true },
)

watch(needsClockTick, (active) => {
  syncClockTimer(active)
}, { immediate: true })

onMounted(() => {
  unsubscribe = onWatermarkUpdated((nextCfg) => {
    config.value = { ...nextCfg }
  })
})

onBeforeUnmount(() => {
  unsubscribe?.()
  syncClockTimer(false)
})
</script>

<template>
  <Teleport to="body">
    <div
      v-if="visible && contentLines.length > 0"
      class="fixed inset-0 pointer-events-none select-none overflow-hidden"
      :style="{ zIndex: config?.zIndex || 3500 }"
      aria-hidden="true"
    >
      <el-watermark
        :content="contentLines"
        :font="fontConfig"
        :rotate="config?.rotate ?? -22"
        :gap="gapConfig"
        :z-index="config?.zIndex || 3500"
        class="w-full h-full"
      >
        <div class="w-full h-full" />
      </el-watermark>
    </div>
  </Teleport>
</template>
