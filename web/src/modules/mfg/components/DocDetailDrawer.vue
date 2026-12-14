<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { DocAuditInfo } from '@/erp-kit'
import {
  getMfgOrder,
  getMfgPick,
  getMfgReceipt,
  getMfgReturn,
  listMfgPicks,
  listMfgReceipts,
  listMfgReturns,
  type MfgOrderDetailResp,
} from '../api'

type DocKind = 'pick' | 'return' | 'receipt'

interface TraceDoc {
  kind: DocKind
  id: string
  billNo: string
  billDate: string
  docStatus: string
  summary: string
}

const props = defineProps<{
  modelValue: boolean
  kind: DocKind
  id: string
}>()

const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void }>()

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const kindNames: Record<DocKind, string> = { pick: '生产领料单', return: '生产退料单', receipt: '生产完工入库单' }
const kindTags: Record<DocKind, string> = { pick: 'primary', return: 'warning', receipt: 'success' }

const loading = ref(false)
const kind = ref<DocKind>(props.kind)
const docId = ref(props.id)
const detail = ref<any>(null)
const order = ref<MfgOrderDetailResp | null>(null)
const relateDocs = ref<TraceDoc[]>([])

const items = computed<any[]>(() => detail.value?.items || [])
const title = computed(() => `${kindNames[kind.value]}详情与追溯`)

const fmtDate = (v?: string) => (v ? String(v).slice(0, 10) : '—')
const fmtTime = (v?: string) => (v ? String(v).replace('T', ' ').slice(0, 19) : '—')
const statusLabel = (s: string) => ({ draft: '草稿', pending: '审批中', approved: '已审核', rejected: '已驳回', voided: '已作废' }[s] || s)
const mfgStatusLabel = (s: string) =>
  ({ planned: '计划中', released: '已下达', started: '已开工', finished: '已完工', closed: '已结案' }[s] || s)

const loadDetail = async () => {
  if (kind.value === 'pick') return await getMfgPick(docId.value)
  if (kind.value === 'return') return await getMfgReturn(docId.value)
  return await getMfgReceipt(docId.value)
}

const loadRelateDocs = async (orderId: string) => {
  const params = { orderId, page: 1, pageSize: 200 }
  const [picks, returns, receipts] = await Promise.allSettled([
    listMfgPicks(params),
    listMfgReturns(params),
    listMfgReceipts(params),
  ])
  const rows: TraceDoc[] = []
  if (picks.status === 'fulfilled') {
    for (const r of picks.value.list || []) {
      rows.push({ kind: 'pick', id: r.id, billNo: r.billNo, billDate: r.billDate, docStatus: r.docStatus, summary: `领料 ${r.totalQty}` })
    }
  }
  if (returns.status === 'fulfilled') {
    for (const r of returns.value.list || []) {
      rows.push({ kind: 'return', id: r.id, billNo: r.billNo, billDate: r.billDate, docStatus: r.docStatus, summary: `退料 ${r.totalQty}` })
    }
  }
  if (receipts.status === 'fulfilled') {
    for (const r of receipts.value.list || []) {
      rows.push({ kind: 'receipt', id: r.id, billNo: r.billNo, billDate: r.billDate, docStatus: r.docStatus, summary: `入库 ${r.totalGoodQty}${Number(r.totalScrapQty) > 0 ? ` / 不良 ${r.totalScrapQty}` : ''}` })
    }
  }
  relateDocs.value = rows.sort((a, b) => String(b.billDate).localeCompare(String(a.billDate)))
}

const load = async () => {
  if (!docId.value) return
  loading.value = true
  try {
    const d = await loadDetail()
    detail.value = d
    order.value = null
    relateDocs.value = []
    if (d.orderId) {
      try {
        order.value = await getMfgOrder(d.orderId)
      } catch {
        order.value = null
      }
      await loadRelateDocs(d.orderId)
    }
  } finally {
    loading.value = false
  }
}

const switchDoc = async (row: TraceDoc) => {
  kind.value = row.kind
  docId.value = row.id
  await load()
}

watch(
  () => [props.modelValue, props.kind, props.id],
  ([open]) => {
    if (!open) return
    kind.value = props.kind
    docId.value = props.id
    detail.value = null
    order.value = null
    relateDocs.value = []
    load()
  },
  { immediate: true },
)
</script>

<template>
  <el-drawer v-model="visible" :title="title" size="76%">
    <div v-loading="loading" class="space-y-4">
      <template v-if="detail">
        <div class="flex items-center justify-between">
          <div class="flex items-center gap-2 text-sm">
            <el-tag :type="kindTags[kind] as any" size="small">{{ kindNames[kind] }}</el-tag>
            <span class="font-mono font-semibold">{{ detail.billNo }}</span>
            <el-tag size="small" :type="detail.docStatus === 'approved' ? 'success' : 'info'">{{ statusLabel(detail.docStatus) }}</el-tag>
          </div>
          <span class="text-xs text-gray-500">过账序号 {{ detail.postSeq || 0 }}</span>
        </div>

        <el-descriptions :column="3" border size="small">
          <el-descriptions-item label="业务日期">{{ fmtDate(detail.billDate) }}</el-descriptions-item>
          <el-descriptions-item label="生产订单">{{ detail.orderBillNo }}</el-descriptions-item>
          <el-descriptions-item label="MTO 跟踪号">{{ detail.planTrackNo || 'MTS 公共' }}</el-descriptions-item>
          <template v-if="kind === 'pick'">
            <el-descriptions-item label="领料类型">
              {{ detail.isOverPick ? '超领' : detail.pickType === 'kit' ? '配套领料' : '按行领料' }}
            </el-descriptions-item>
            <el-descriptions-item label="配套套数">{{ detail.kitQty }}</el-descriptions-item>
            <el-descriptions-item label="领料总量">{{ detail.totalQty }}</el-descriptions-item>
            <el-descriptions-item label="材料成本">¥{{ detail.totalCostAmount ?? '—' }}</el-descriptions-item>
            <el-descriptions-item label="超领原因" :span="2">{{ detail.overReason || '—' }}</el-descriptions-item>
          </template>
          <template v-else-if="kind === 'return'">
            <el-descriptions-item label="退料类型">{{ detail.returnType === 'defect' ? '来料不良退库' : '余料退库' }}</el-descriptions-item>
            <el-descriptions-item label="退料总量">{{ detail.totalQty }}</el-descriptions-item>
            <el-descriptions-item label="冲减成本">¥{{ detail.totalCostAmount ?? '—' }}</el-descriptions-item>
            <el-descriptions-item label="退料原因" :span="2">{{ detail.returnReason || '—' }}</el-descriptions-item>
          </template>
          <template v-else>
            <el-descriptions-item label="合格入库量">{{ detail.totalGoodQty }}</el-descriptions-item>
            <el-descriptions-item label="不良报废量">{{ detail.totalScrapQty }}</el-descriptions-item>
            <el-descriptions-item label="入库成本">¥{{ detail.totalCostAmount ?? '—' }}</el-descriptions-item>
          </template>
          <el-descriptions-item label="审核时间">{{ fmtTime(detail.approvedAt) }}</el-descriptions-item>
          <el-descriptions-item label="备注" :span="2">{{ detail.remark || '—' }}</el-descriptions-item>
        </el-descriptions>

        <div class="font-semibold text-sm">{{ kindNames[kind] }}明细</div>
        <el-table v-if="kind === 'pick'" :data="items" border stripe size="small">
          <el-table-column prop="lineNo" label="#" width="50" />
          <el-table-column label="物料" min-width="180">
            <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
          </el-table-column>
          <el-table-column prop="qty" label="领料量" width="90" align="right" />
          <el-table-column prop="baseQty" label="基本量" width="90" align="right" />
          <el-table-column prop="overQty" label="超领量" width="85" align="right" />
          <el-table-column prop="warehouseName" label="发料仓" width="110" />
          <el-table-column prop="batchNo" label="批次号" width="110" />
          <el-table-column prop="serialNos" label="序列号" min-width="120" />
          <el-table-column prop="costUnitPrice" label="成本单价" width="100" align="right" />
          <el-table-column prop="costAmount" label="成本金额" width="100" align="right" />
        </el-table>
        <el-table v-else-if="kind === 'return'" :data="items" border stripe size="small">
          <el-table-column prop="lineNo" label="#" width="50" />
          <el-table-column label="物料" min-width="180">
            <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
          </el-table-column>
          <el-table-column prop="qty" label="退料量" width="90" align="right" />
          <el-table-column prop="baseQty" label="基本量" width="90" align="right" />
          <el-table-column prop="warehouseName" label="退入仓" width="110" />
          <el-table-column prop="batchNo" label="批次号" width="110" />
          <el-table-column prop="costUnitPrice" label="成本单价" width="100" align="right" />
          <el-table-column prop="costAmount" label="成本金额" width="100" align="right" />
        </el-table>
        <el-table v-else :data="items" border stripe size="small">
          <el-table-column prop="lineNo" label="#" width="50" />
          <el-table-column label="物料" min-width="180">
            <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
          </el-table-column>
          <el-table-column prop="goodQty" label="合格量" width="90" align="right" />
          <el-table-column prop="scrapQty" label="不良量" width="90" align="right" />
          <el-table-column prop="warehouseName" label="入库仓" width="110" />
          <el-table-column prop="batchNo" label="批次号" width="110" />
          <el-table-column prop="serialNos" label="序列号" min-width="120" />
          <el-table-column prop="costUnitPrice" label="成本单价" width="100" align="right" />
          <el-table-column prop="costAmount" label="成本金额" width="100" align="right" />
        </el-table>

        <div class="font-semibold text-sm">工单追溯</div>
        <el-card shadow="never" class="bg-gray-50">
          <template v-if="order">
            <div class="flex flex-wrap items-center gap-x-6 gap-y-1 text-xs">
              <span>生产订单：<b class="font-mono">{{ order.billNo }}</b></span>
              <span>产成品：{{ order.itemCode }} {{ order.itemName }}</span>
              <span>状态：<b>{{ mfgStatusLabel(order.mfgStatus) }}</b></span>
              <span>计划/完工：{{ order.planQty }} / {{ order.completedQty }}</span>
              <span>齐套率：{{ order.kittingRate }}%</span>
              <span>计划期：{{ fmtDate(order.planStartDate) }} ~ {{ fmtDate(order.planEndDate) }}</span>
            </div>
          </template>
          <div v-else class="text-xs text-gray-400">未找到关联生产订单</div>
        </el-card>

        <el-table :data="relateDocs" border stripe size="small" empty-text="暂无其他领料/退料/入库单据">
          <el-table-column label="单据类型" width="130">
            <template #default="{ row }">
              <el-tag :type="kindTags[row.kind as DocKind] as any" size="small">{{ kindNames[row.kind as DocKind] }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="billNo" label="单据号" width="170">
            <template #default="{ row }">
              <span :class="row.id === docId ? 'font-semibold text-blue-600' : 'font-mono'">{{ row.billNo }}</span>
            </template>
          </el-table-column>
          <el-table-column label="业务日期" width="110">
            <template #default="{ row }">{{ fmtDate(row.billDate) }}</template>
          </el-table-column>
          <el-table-column prop="docStatus" label="状态" width="90">
            <template #default="{ row }">
              <el-tag size="small" :type="row.docStatus === 'approved' ? 'success' : 'info'">{{ statusLabel(row.docStatus) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="summary" label="数量摘要" min-width="140" />
          <el-table-column label="操作" width="80" align="center">
            <template #default="{ row }">
              <el-button v-if="row.id !== docId" link type="primary" size="small" @click="switchDoc(row)">查看</el-button>
              <span v-else class="text-xs text-gray-400">当前单据</span>
            </template>
          </el-table-column>
        </el-table>

        <DocAuditInfo :doc="detail" />
      </template>
    </div>
  </el-drawer>
</template>
