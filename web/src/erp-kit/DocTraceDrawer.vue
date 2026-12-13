<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { traceBill, type TraceGraph, type TraceNode } from '@/modules/bill/api'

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

const loading = ref(false)
const graph = ref<TraceGraph>({ nodes: [], edges: [] })

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

async function loadTrace() {
  if (!props.billType || !props.billId) return
  loading.value = true
  try {
    graph.value = await traceBill(props.billType, props.billId, props.maxHops)
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.modelValue, props.billType, props.billId],
  ([open]) => {
    if (open) loadTrace()
  },
  { immediate: true },
)

const nodeMap = computed(() => {
  const m = new Map<string, TraceNode>()
  for (const n of graph.value.nodes) m.set(n.key, n)
  return m
})

function statusTagType(s: string) {
  if (s === 'approved') return 'success'
  if (s === 'pending') return 'warning'
  if (s === 'rejected') return 'danger'
  return 'info'
}
</script>

<template>
  <el-drawer v-model="visible" title="单据全链路上下游追溯" size="560px">
    <div v-loading="loading" class="space-y-4">
      <div class="flex items-center justify-between">
        <span class="text-xs text-gray-500">
          共追溯到 {{ graph.nodes.length }} 张关联单据，{{ graph.edges.length }} 条流转关系
        </span>
        <el-button size="small" @click="loadTrace">刷新</el-button>
      </div>

      <el-empty v-if="!loading && graph.nodes.length === 0" description="暂无上下游关联单据" />

      <!-- 关联单据节点列表 -->
      <div v-else class="space-y-2">
        <div
          v-for="node in graph.nodes"
          :key="node.key"
          class="cursor-pointer rounded-lg border p-3 transition hover:border-blue-400"
          :class="node.isCenter ? 'border-blue-500 bg-blue-50/50' : 'border-gray-200 bg-white'"
          @click="emit('navigate', node)"
        >
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <el-tag size="small" :type="node.isCenter ? 'primary' : 'info'">
                {{ node.billTypeName || node.billType }}
              </el-tag>
              <span class="font-mono text-sm font-semibold text-gray-800">
                {{ node.billNo || node.billId.slice(0, 8) }}
              </span>
              <el-tag v-if="node.isCenter" size="small" effect="dark" type="primary">当前单据</el-tag>
            </div>
            <el-tag v-if="node.docStatus" size="small" :type="statusTagType(node.docStatus)">
              {{ node.docStatus }}
            </el-tag>
          </div>
          <div class="mt-1.5 flex items-center justify-between text-xs text-gray-500">
            <span>业务日期：{{ node.billDate || '-' }}</span>
            <span v-if="node.amountWithTax" class="tabular-nums font-medium text-gray-700">
              金额：{{ node.amountWithTax }}
            </span>
          </div>
        </div>
      </div>

      <!-- 流转关系边明细 -->
      <div v-if="graph.edges.length" class="border-t border-gray-100 pt-3">
        <div class="mb-2 text-xs font-medium text-gray-600">上下游流转关系</div>
        <div class="space-y-1.5 text-xs">
          <div
            v-for="(edge, idx) in graph.edges"
            :key="idx"
            class="flex items-center justify-between rounded bg-gray-50 px-2.5 py-1.5"
          >
            <div class="flex items-center gap-1.5">
              <span class="font-medium text-gray-700">
                {{ nodeMap.get(edge.from)?.billNo || nodeMap.get(edge.from)?.billTypeName || edge.from }}
              </span>
              <span class="text-gray-400">→</span>
              <span class="font-medium text-gray-700">
                {{ nodeMap.get(edge.to)?.billNo || nodeMap.get(edge.to)?.billTypeName || edge.to }}
              </span>
            </div>
            <span class="tabular-nums text-blue-600">数量：{{ edge.qty }}</span>
          </div>
        </div>
      </div>
    </div>
  </el-drawer>
</template>
