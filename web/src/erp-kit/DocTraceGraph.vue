<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { traceBill, type TraceEdge, type TraceGraph, type TraceNode } from '@/modules/bill/api'

const router = useRouter()

const props = withDefaults(
  defineProps<{
    billType: string
    billId: string
    maxHops?: number
    /** 内嵌模式（在表单页签中展示时更紧凑） */
    embedded?: boolean
  }>(),
  {
    maxHops: 6,
    embedded: false,
  },
)

const emit = defineEmits<{
  (e: 'navigate', node: TraceNode): void
}>()

const loading = ref(false)
const graph = ref<TraceGraph>({ nodes: [], edges: [] })

async function loadTrace() {
  if (!props.billType || !props.billId) {
    graph.value = { nodes: [], edges: [] }
    return
  }
  loading.value = true
  try {
    graph.value = await traceBill(props.billType, props.billId, props.maxHops)
  } finally {
    loading.value = false
  }
}

watch(() => [props.billType, props.billId], loadTrace, { immediate: true })

defineExpose({ reload: loadTrace })

const BILL_ROUTE_MAP: Record<string, string> = {
  pur_price_list: '/pur/price-list',
  pur_price_change: '/pur/price-change',
  pur_requisition: '/pur/requisition',
  pur_order: '/pur/order',
  pur_order_change: '/pur/order-change',
  pur_receipt: '/pur/receipt',
  pur_return: '/pur/return',
  sal_quotation: '/sal/quotation',
  sal_order: '/sal/order',
  sal_order_change: '/sal/order-change',
  sal_outbound: '/sal/outbound',
  sal_shipment: '/sal/shipment',
  sal_return: '/sal/return',
  mfg_order: '/mfg/order',
  mfg_order_change: '/mfg/order-change',
  mfg_pick: '/mfg/pick',
  mfg_return: '/mfg/return',
  mfg_receipt: '/mfg/receipt',
  plan_order: '/plan/order',
  fin_ap: '/fin/ap',
  fin_ar: '/fin/ar',
}

// 业务单据天然阶段权重（用于同拓扑层内排序及兜底排序）
const STAGE_WEIGHT: Record<string, number> = {
  plan_demand: 5,
  plan_order: 10,
  pur_price_list: 15,
  pur_price_change: 18,
  pur_requisition: 20,
  pur_rfq: 25,
  pur_quote: 28,
  pur_compare: 30,
  pur_order: 40,
  pur_order_change: 45,
  pur_receipt: 50,
  pur_return: 60,
  sal_opportunity: 10,
  sal_quotation: 20,
  sal_order: 30,
  sal_order_change: 35,
  sal_outbound: 40,
  sal_shipment: 50,
  sal_return: 60,
  mfg_order: 30,
  mfg_order_change: 35,
  mfg_pick: 40,
  mfg_return: 45,
  mfg_receipt: 50,
  fin_ap: 70,
  fin_ar: 70,
}

const STATUS_LABEL_MAP: Record<string, string> = {
  draft: '草稿',
  pending: '审批中',
  approved: '已审核',
  rejected: '已驳回',
  voided: '已作废',
  shipped: '已发货/在途',
  delivered: '已签收',
  cancelled: '已取消',
}

function statusLabel(s?: string) {
  if (!s) return '-'
  return STATUS_LABEL_MAP[s] || s
}

function statusTagType(s?: string): 'success' | 'warning' | 'danger' | 'info' {
  if (s === 'approved' || s === 'delivered') return 'success'
  if (s === 'pending' || s === 'shipped') return 'warning'
  if (s === 'rejected' || s === 'cancelled') return 'danger'
  return 'info'
}

function formatQty(val?: string | number) {
  const n = Number(val || 0)
  if (Number.isNaN(n)) return String(val || '0')
  return Number.isInteger(n) ? String(n) : n.toFixed(4).replace(/\.?0+$/, '')
}

const nodeMap = computed(() => {
  const m = new Map<string, TraceNode>()
  for (const n of graph.value.nodes) m.set(n.key, n)
  return m
})

// 按源节点分组出边、按目标节点分组入边
const outgoingMap = computed(() => {
  const m = new Map<string, TraceEdge[]>()
  for (const e of graph.value.edges) {
    if (!m.has(e.from)) m.set(e.from, [])
    m.get(e.from)!.push(e)
  }
  return m
})

const incomingMap = computed(() => {
  const m = new Map<string, TraceEdge[]>()
  for (const e of graph.value.edges) {
    if (!m.has(e.to)) m.set(e.to, [])
    m.get(e.to)!.push(e)
  }
  return m
})

// 计算 DAG 拓扑层级（确保明确展示上游 -> 下游流转顺序）
interface StageGroup {
  level: number
  title: string
  nodes: TraceNode[]
}

const stages = computed<StageGroup[]>(() => {
  const nodes = graph.value.nodes
  if (!nodes.length) return []

  const inDegree = new Map<string, number>()
  const adj = new Map<string, string[]>()
  for (const n of nodes) {
    inDegree.set(n.key, 0)
    adj.set(n.key, [])
  }

  for (const e of graph.value.edges) {
    if (!inDegree.has(e.from) || !inDegree.has(e.to) || e.from === e.to) continue
    adj.get(e.from)!.push(e.to)
    inDegree.set(e.to, (inDegree.get(e.to) || 0) + 1)
  }

  // Kahn 拓扑分层（取最长路径层级，保证同阶段对齐）
  const levelMap = new Map<string, number>()
  const queue: string[] = []
  for (const [k, deg] of inDegree.entries()) {
    if (deg === 0) {
      levelMap.set(k, 0)
      queue.push(k)
    }
  }

  let visitedCount = 0
  while (queue.length > 0) {
    const cur = queue.shift()!
    visitedCount++
    const curLv = levelMap.get(cur) || 0
    for (const next of adj.get(cur) || []) {
      const nextLv = Math.max(levelMap.get(next) || 0, curLv + 1)
      levelMap.set(next, nextLv)
      const rem = (inDegree.get(next) || 1) - 1
      inDegree.set(next, rem)
      if (rem === 0) queue.push(next)
    }
  }

  // 若存在环路兜底按业务阶段权重分配
  if (visitedCount < nodes.length) {
    for (const n of nodes) {
      if (!levelMap.has(n.key)) {
        levelMap.set(n.key, Math.floor((STAGE_WEIGHT[n.billType] || 50) / 10))
      }
    }
  }

  const bucket = new Map<number, TraceNode[]>()
  for (const n of nodes) {
    const lv = levelMap.get(n.key) || 0
    if (!bucket.has(lv)) bucket.set(lv, [])
    bucket.get(lv)!.push(n)
  }

  const sortedLevels = Array.from(bucket.keys()).sort((a, b) => a - b)
  return sortedLevels.map((lv, idx) => {
    const list = bucket.get(lv)!.sort((a, b) => {
      const wa = STAGE_WEIGHT[a.billType] || 50
      const wb = STAGE_WEIGHT[b.billType] || 50
      if (wa !== wb) return wa - wb
      return (a.billNo || a.key).localeCompare(b.billNo || b.key)
    })
    const typeNames = Array.from(new Set(list.map((n) => n.billTypeName || n.billType)))
    return {
      level: idx + 1,
      title: typeNames.join(' / '),
      nodes: list,
    }
  })
})

// 节点拆分/合并分析
interface SplitBranch {
  targetKey: string
  targetBillNo: string
  targetTypeName: string
  targetStatus: string
  qty: number
  ratioPct: number
  countQty: boolean
  lineCount: number
}

function getSplitBranches(nodeKey: string): SplitBranch[] {
  const edges = outgoingMap.value.get(nodeKey) || []
  if (!edges.length) return []

  const activeTotal = edges
    .filter((e) => e.countQty !== false)
    .reduce((sum, e) => sum + (Number(e.qty) || 0), 0)

  return edges.map((e) => {
    const tgt = nodeMap.value.get(e.to)
    const qtyNum = Number(e.qty) || 0
    const isActive = e.countQty !== false
    const ratioPct = isActive && activeTotal > 0 ? Math.round((qtyNum / activeTotal) * 1000) / 10 : 0
    return {
      targetKey: e.to,
      targetBillNo: tgt?.billNo || tgt?.billId?.slice(0, 8) || e.to,
      targetTypeName: tgt?.billTypeName || tgt?.billType || '',
      targetStatus: tgt?.docStatus || e.tgtStatus || '',
      qty: qtyNum,
      ratioPct,
      countQty: isActive,
      lineCount: e.lineCount || 1,
    }
  })
}

function activeOutgoingCount(nodeKey: string): number {
  const edges = outgoingMap.value.get(nodeKey) || []
  return new Set(edges.filter((e) => e.countQty !== false).map((e) => e.to)).size
}

function activeIncomingCount(nodeKey: string): number {
  const edges = incomingMap.value.get(nodeKey) || []
  return new Set(edges.filter((e) => e.countQty !== false).map((e) => e.from)).size
}

const splitNodeCount = computed(() =>
  graph.value.nodes.filter((n) => activeOutgoingCount(n.key) > 1).length,
)

const mergeNodeCount = computed(() =>
  graph.value.nodes.filter((n) => activeIncomingCount(n.key) > 1).length,
)

function handleNodeClick(node: TraceNode) {
  emit('navigate', node)
  const path = BILL_ROUTE_MAP[node.billType]
  if (path && !node.isCenter) {
    router.push({ path, query: node.billNo ? { billNo: node.billNo } : undefined })
  }
}

function jumpByKey(key: string) {
  const node = nodeMap.value.get(key)
  if (node) handleNodeClick(node)
}
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <!-- 顶部统计概览 -->
    <div class="flex flex-wrap items-center justify-between gap-2 rounded-md border border-gray-100 bg-gray-50 px-3 py-2 text-xs">
      <div class="flex flex-wrap items-center gap-3 text-gray-600">
        <span>流转阶段：<b class="text-gray-900">{{ stages.length }}</b> 步</span>
        <span>关联单据：<b class="text-gray-900">{{ graph.nodes.length }}</b> 张</span>
        <span>流转关系：<b class="text-gray-900">{{ graph.edges.length }}</b> 条</span>
        <el-tag v-if="splitNodeCount > 0" type="warning" size="small" effect="plain">
          含 {{ splitNodeCount }} 处拆单流转
        </el-tag>
        <el-tag v-if="mergeNodeCount > 0" type="primary" size="small" effect="plain">
          含 {{ mergeNodeCount }} 处合单流转
        </el-tag>
      </div>
      <el-button size="small" @click="loadTrace">刷新</el-button>
    </div>

    <el-empty
      v-if="!loading && graph.nodes.length === 0"
      description="暂无上下游关联单据"
      :image-size="embedded ? 60 : 80"
    />

    <!-- 按拓扑阶段顺序展示：明确订单流转顺序 + 拆分情况 -->
    <div v-else class="space-y-2">
      <div v-for="(stage, sIdx) in stages" :key="stage.level">
        <!-- 阶段标题 -->
        <div class="mb-1.5 flex items-center gap-2">
          <span
            class="inline-flex h-5 w-5 items-center justify-center rounded-full bg-blue-600 text-[11px] font-bold text-white"
          >
            {{ stage.level }}
          </span>
          <span class="text-xs font-semibold text-gray-700">第 {{ stage.level }} 阶段 · {{ stage.title }}</span>
          <span class="text-xs text-gray-400">({{ stage.nodes.length }} 张单据)</span>
        </div>

        <!-- 阶段内单据卡片 -->
        <div
          class="grid gap-2.5 pl-3 border-l-2 border-blue-100 ml-2.5 pb-2"
          :class="stage.nodes.length > 1 && !embedded ? 'grid-cols-1 md:grid-cols-2' : 'grid-cols-1'"
        >
          <div
            v-for="node in stage.nodes"
            :key="node.key"
            class="rounded-lg border p-3 transition"
            :class="
              node.isCenter
                ? 'border-blue-500 bg-blue-50/60 shadow-sm'
                : 'cursor-pointer border-gray-200 bg-white hover:border-blue-400'
            "
            @click="handleNodeClick(node)"
          >
            <div class="flex flex-wrap items-center justify-between gap-1.5">
              <div class="flex flex-wrap items-center gap-1.5">
                <el-tag size="small" :type="node.isCenter ? 'primary' : 'info'">
                  {{ node.billTypeName || node.billType }}
                </el-tag>
                <span class="font-mono text-sm font-semibold text-gray-900">
                  {{ node.billNo || node.billId.slice(0, 8) }}
                </span>
                <el-tag v-if="node.isCenter" size="small" effect="dark" type="primary">当前单据</el-tag>
                <el-tag v-if="activeOutgoingCount(node.key) > 1" size="small" type="warning">
                  拆分为 {{ activeOutgoingCount(node.key) }} 单
                </el-tag>
                <el-tag v-if="activeIncomingCount(node.key) > 1" size="small" type="primary" effect="plain">
                  由 {{ activeIncomingCount(node.key) }} 单合并
                </el-tag>
              </div>
              <el-tag v-if="node.docStatus" size="small" :type="statusTagType(node.docStatus)">
                {{ statusLabel(node.docStatus) }}
              </el-tag>
            </div>

            <div class="mt-1.5 flex flex-wrap items-center justify-between gap-2 text-xs text-gray-500">
              <span>业务日期：{{ node.billDate || '-' }}</span>
              <span v-if="node.amountWithTax" class="tabular-nums font-medium text-gray-700">
                含税金额：¥{{ node.amountWithTax }}
              </span>
            </div>

            <!-- 下游流向与拆分明细 -->
            <div v-if="getSplitBranches(node.key).length" class="mt-2.5 space-y-1.5 border-t border-gray-100 pt-2">
              <div class="text-[11px] font-medium text-gray-500">
                {{ activeOutgoingCount(node.key) > 1 ? '下游拆单分配：' : '流向下游单据：' }}
              </div>
              <div
                v-for="br in getSplitBranches(node.key)"
                :key="br.targetKey + String(br.countQty)"
                class="rounded bg-gray-50 px-2 py-1.5 text-xs"
                @click.stop="jumpByKey(br.targetKey)"
              >
                <div class="flex items-center justify-between gap-2">
                  <div class="flex min-w-0 items-center gap-1.5">
                    <span class="text-gray-400">↳</span>
                    <span class="truncate text-gray-500">{{ br.targetTypeName }}</span>
                    <span class="font-mono font-medium text-blue-700 hover:underline">
                      {{ br.targetBillNo }}
                    </span>
                    <el-tag v-if="!br.countQty" size="small" type="info" effect="plain">
                      仅追溯(已取消/不占量)
                    </el-tag>
                  </div>
                  <div class="shrink-0 tabular-nums text-gray-700">
                    <span class="font-semibold">{{ formatQty(br.qty) }}</span>
                    <span v-if="br.countQty && activeOutgoingCount(node.key) > 1" class="ml-1 text-amber-600">
                      ({{ br.ratioPct }}%)
                    </span>
                    <span class="ml-1 text-gray-400">· {{ br.lineCount }}行</span>
                  </div>
                </div>
                <!-- 拆单占比进度条 -->
                <div
                  v-if="br.countQty && activeOutgoingCount(node.key) > 1"
                  class="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-gray-200"
                >
                  <div
                    class="h-full rounded-full bg-amber-500 transition-all"
                    :style="{ width: `${Math.min(100, br.ratioPct)}%` }"
                  />
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- 阶段间流转方向箭头 -->
        <div v-if="sIdx < stages.length - 1" class="my-1 ml-2 flex items-center gap-1 text-xs text-blue-400">
          <span>↓</span>
          <span class="text-[11px] text-gray-400">流转至下一阶段</span>
        </div>
      </div>
    </div>
  </div>
</template>
