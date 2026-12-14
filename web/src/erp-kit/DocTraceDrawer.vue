<script setup lang="ts">
import { computed } from 'vue'
import type { TraceNode } from '@/modules/bill/api'
import DocTraceGraph from './DocTraceGraph.vue'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    billType: string
    billId: string
    maxHops?: number
  }>(),
  {
    maxHops: 6,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'navigate', node: TraceNode): void
}>()

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

function handleNavigate(node: TraceNode) {
  emit('navigate', node)
  if (!node.isCenter) {
    visible.value = false
  }
}
</script>

<template>
  <el-drawer v-model="visible" title="单据全链路上下游追溯" size="680px" destroy-on-close>
    <DocTraceGraph
      v-if="visible"
      :bill-type="billType"
      :bill-id="billId"
      :max-hops="maxHops"
      @navigate="handleNavigate"
    />
  </el-drawer>
</template>
