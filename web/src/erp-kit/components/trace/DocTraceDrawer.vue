<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { FullScreen } from '@element-plus/icons-vue'
import type { TraceNode } from '@/modules/erp/bill/api'
import DocTraceGraph from './DocTraceGraph.vue'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    billType: string
    billId: string
    maxHops?: number
  }>(),
  {
    maxHops: 10,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'navigate', node: TraceNode): void
}>()

const { t } = useI18n()

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const isFullscreen = ref(false)
const graphRef = ref<InstanceType<typeof DocTraceGraph> | null>(null)

watch(visible, (open) => {
  if (!open) {
    isFullscreen.value = false
  }
})

function toggleFullscreen() {
  isFullscreen.value = !isFullscreen.value
  nextTick(() => {
    setTimeout(() => graphRef.value?.fitView(), 220)
  })
}

function handleNavigate(node: TraceNode) {
  emit('navigate', node)
  if (!node.isCenter) {
    visible.value = false
  }
}
</script>

<template>
  <el-drawer
    v-model="visible"
    :size="isFullscreen ? '100%' : '78%'"
    destroy-on-close
    class="doc-trace-drawer"
  >
    <template #header>
      <div class="flex items-center justify-between pr-2">
        <div class="flex items-center gap-2">
          <span class="text-base font-semibold text-slate-800">{{ t('erpKit.trace.drawerTitle') }}</span>
          <span class="text-xs text-slate-400">{{ t('erpKit.trace.drawerSubtitle') }}</span>
        </div>
        <el-button size="small" :icon="FullScreen" plain @click="toggleFullscreen">
          {{ isFullscreen ? t('erpKit.trace.exitFullscreen') : t('erpKit.trace.fullscreen') }}
        </el-button>
      </div>
    </template>

    <div class="h-full">
      <DocTraceGraph
        v-if="visible"
        ref="graphRef"
        :bill-type="billType"
        :bill-id="billId"
        :max-hops="maxHops"
        @navigate="handleNavigate"
      />
    </div>
  </el-drawer>
</template>

<style>
.doc-trace-drawer .el-drawer__body {
  display: flex;
  flex-direction: column;
  padding: 12px 16px 16px;
  overflow: hidden;
}
</style>
