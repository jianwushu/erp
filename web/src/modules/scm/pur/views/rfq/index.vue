<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  closeRFQ,
  deleteRFQ,
  formatDate,
  getRFQ,
  listPurOrgOptions,
  listRFQs,
  pushRFQToOrder,
  pushRFQToPriceList,
  reopenRFQ,
  submitRFQ,
  type PurCurrencyOption,
  type PurRFQ,
  type PurSupplierOption,
  type PurTaxRateOption,
} from '../../api'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  DocTraceDrawer,
  ListPageLayout,
  buildUnifiedStatusOptions,
  unifiedStatusMeta,
  useColumnConfig,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'
import QuickQuoteDrawer from '../../components/QuickQuoteDrawer.vue'
import CompareDrawer from './CompareDrawer.vue'

const route = useRoute()
const router = useRouter()

const loading = ref(false)
const rows = ref<PurRFQ[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

const RFQ_UNIFIED_STATUS_OPTIONS = buildUnifiedStatusOptions({
  pending: '定标审批中',
  rejected: '定标驳回',
  approved: '询价中',
  in_progress: '评标中',
  done: '已定标',
  closed: '已关闭',
})

const query = reactive({
  billNo: '',
  status: '',
})

const items = ref<MdmItem[]>([])
const suppliers = ref<PurSupplierOption[]>([])
const currencies = ref<PurCurrencyOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])

// ==================== 页内快速报价抽屉 ====================
const quickQuoteVisible = ref(false)
const quickQuoteRFQ = ref<PurRFQ | null>(null)
const quickQuoteSupplierId = ref<string | undefined>(undefined)
const quickQuoteId = ref<string | undefined>(undefined)

// ==================== 比价定标抽屉 ====================
const compareVisible = ref(false)
const compareRfqId = ref('')
const compareRef = ref<InstanceType<typeof CompareDrawer> | null>(null)

// ==================== 追溯 ====================
const traceVisible = ref(false)
const traceBillId = ref('')
const traceBillNo = ref('')

async function loadMaster() {
  const orgRes = await listPurOrgOptions()
  items.value = (orgRes.items || []) as unknown as MdmItem[]
  suppliers.value = orgRes.suppliers || []
  currencies.value = orgRes.currencies || []
  taxRates.value = orgRes.taxRates || []
}

async function load() {
  loading.value = true
  try {
    const res = await listRFQs({
      billNo: query.billNo || undefined,
      status: query.status || undefined,
      page: page.value,
      pageSize: pageSize.value,
    })
    rows.value = res.list || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

function resetQuery() {
  query.billNo = ''
  query.status = ''
  page.value = 1
  load()
}

function openCreate() {
  void router.push('/pur/rfq/edit')
}

function openDetailById(id: string, edit = false) {
  void router.push({
    path: '/pur/rfq/edit',
    query: edit ? { id } : { id, mode: 'view' },
  })
}

async function handleSubmit(row: PurRFQ) {
  await ElMessageBox.confirm(`确认发布采购询价单「${row.billNo}」？发布后将直接进入询价中，可录入供应商报价。`, '发布询价')
  await submitRFQ(row.id)
  ElMessage.success('询价单已发布，进入询价中')
  await load()
}

async function handleClose(row: PurRFQ) {
  const awarded = row.rfqStatus === 'awarded'
  const actionLabel = awarded ? '完结' : '终止询价'
  const message = awarded
    ? `确认完结询价单「${row.billNo}」？定标结果将保留，已生成的订单/价目不受影响；未产生下游时可在关闭后重新打开。`
    : `确认终止询价单「${row.billNo}」？终止后将停止询价与定标，可在未产生下游订单或价目前重新打开。`
  const { value } = await ElMessageBox.prompt(message, `${actionLabel} ${row.billNo}`, {
    inputPlaceholder: '请输入原因（可选）',
    confirmButtonText: `确认${actionLabel}`,
    cancelButtonText: '取消',
  })
  await closeRFQ(row.id, value || '')
  ElMessage.success(awarded ? '询价单已完结' : '询价单已终止')
  await load()
}

async function handleReopen(row: PurRFQ) {
  await ElMessageBox.confirm(`确认重新打开询价单「${row.billNo}」？`, '重新打开确认', {
    confirmButtonText: '重新打开',
    cancelButtonText: '取消',
    type: 'warning',
  })
  await reopenRFQ(row.id)
  ElMessage.success('询价单已重新打开')
  await load()
}

async function handleDelete(row: PurRFQ) {
  await ElMessageBox.confirm(`确认删除草稿询价单 ${row.billNo}？`, '删除确认', { type: 'warning' })
  await deleteRFQ(row.id)
  ElMessage.success('已删除')
  await load()
}

async function openQuickQuote(rfqId: string, supplierId?: string, quoteId?: string) {
  const detail = await getRFQ(rfqId)
  quickQuoteRFQ.value = detail
  quickQuoteSupplierId.value = supplierId
  quickQuoteId.value = quoteId
  quickQuoteVisible.value = true
}

async function onQuickQuoteSaved(rfqId: string) {
  await load()
  const refreshed = await getRFQ(rfqId)
  quickQuoteRFQ.value = refreshed
  if (compareVisible.value && compareRfqId.value === rfqId) {
    await compareRef.value?.refresh(rfqId)
  }
}

function openCompareById(rfqId: string) {
  compareRfqId.value = rfqId
  compareVisible.value = true
}

function openCompare(row: PurRFQ) {
  openCompareById(row.id)
}

async function handlePushPriceListById(rfqId: string, mode: 'new' | 'change' = 'new') {
  const modeLabel = mode === 'change' ? '生成价目变更单（已有生效价目表时）' : '沉淀为新采购价目表'
  await ElMessageBox.confirm(`确认将中标结果${modeLabel}？`, '沉淀价目')
  const res = await pushRFQToPriceList(rfqId, { mode })
  ElMessage.success(`已生成：${res.createdBillNos.join('、')}`)
  await load()
}

async function handlePushOrderById(rfqId: string, billNo?: string) {
  await ElMessageBox.confirm(
    `确认将询价单 ${billNo || ''} 的中标结果按中标供应商自动拆单生成采购订单草稿？`,
    '下推采购订单',
    { confirmButtonText: '确认下推', cancelButtonText: '取消' },
  )
  const res = await pushRFQToOrder(rfqId)
  ElMessage.success(`已拆单生成采购订单：${res.createdBillNos.join('、')}`)
  await load()
}

function goOrderList(billNo?: string) {
  void router.push({ path: '/pur/order', query: billNo ? { billNo } : undefined })
}

function openTrace(row: PurRFQ) {
  traceBillId.value = row.id
  traceBillNo.value = row.billNo
  traceVisible.value = true
}

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', label: '询价单号', locked: true },
  { key: 'title', label: '询价主题' },
  { key: 'billDate', label: '询价日期' },
  { key: 'deadlineAt', label: '报价截止' },
  { key: 'progress', label: '报价进度' },
  { key: 'status', label: '状态' },
  { key: 'pushedOrders', label: '下推订单' },
  { key: 'itemCount', label: '物料行数' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.rfq.list', listColumnDefs)

type RowActionKey = 'edit' | 'submit' | 'compare' | 'quote' | 'pushOrder' | 'pushPriceList' | 'trace' | 'close' | 'reopen' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurRFQ) {
  const candidates: RowActionItem[] = []
  const editable = (row.docStatus === 'draft' || row.docStatus === 'rejected') && !row.closed
  const published = row.docStatus === 'approved'
  const awarded = row.rfqStatus === 'awarded'
  const awardPending = !awarded && row.awardStatus === 'pending'
  const awardRejected = !awarded && row.awardStatus === 'rejected'
  const hasPushedOrder = Boolean(row.pushedOrderNos && row.pushedOrderNos.length > 0)

  if (editable && hasPerm('pur:rfq:edit')) candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  if (editable && hasPerm('pur:rfq:submit')) candidates.push({ key: 'submit', label: '发布询价', type: 'primary' })

  if (published && !row.closed && !awarded && !awardPending && hasPerm('pur:quote:add')) {
    candidates.push({ key: 'quote', label: '录报价', type: 'primary' })
  }
  if (published && hasPerm('pur:rfq:award')) {
    candidates.push({
      key: 'compare',
      label: awarded ? '比价结果' : awardPending ? '定标审批中' : awardRejected ? '重新定标' : '比价定标',
      type: awarded ? 'info' : awardRejected ? 'danger' : 'warning',
    })
  }
  if (awarded && !row.closed && !hasPushedOrder && hasPerm('pur:order:add')) {
    candidates.push({ key: 'pushOrder', label: '下推订单', type: 'success' })
  }
  if (awarded && hasPerm('pur:price_list:add')) {
    candidates.push({ key: 'pushPriceList', label: '沉淀价目', type: 'primary' })
  }

  candidates.push({ key: 'trace', label: '单据追溯', type: 'info' })
  if (published && !row.closed && !awardPending && hasPerm('pur:rfq:close')) {
    candidates.push({
      key: 'close',
      label: awarded ? '完结' : '终止询价',
      type: awarded ? 'success' : 'danger',
      danger: !awarded,
    })
  }
  if (row.closed && published && hasPerm('pur:rfq:reopen') && (!awarded || !hasPushedOrder)) {
    candidates.push({ key: 'reopen', label: '重新打开', type: 'primary' })
  }
  if (editable && hasPerm('pur:rfq:remove')) candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })

  let primaryOrder: RowActionKey[] = ['edit', 'submit']
  if (row.closed) {
    primaryOrder = ['reopen', 'compare', 'pushPriceList']
  } else if (awarded) {
    primaryOrder = ['pushOrder', 'pushPriceList', 'compare']
  } else if (published) {
    primaryOrder = (row.quotedCount || 0) > 0 ? ['compare', 'quote'] : ['quote', 'compare']
  }
  const idx = candidates.findIndex((c) => primaryOrder.includes(c.key))
  const primary = idx >= 0 ? candidates.splice(idx, 1)[0] : null
  if (candidates.length === 1) return { primary, inlineExtra: candidates[0], more: [] }
  return { primary, inlineExtra: null, more: candidates }
}

const rowActionMap = computed(() => {
  const m = new Map<string, ReturnType<typeof getRowActionLayout>>()
  for (const r of rows.value) m.set(r.id, getRowActionLayout(r))
  return m
})

function rowActionsOf(row: PurRFQ) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurRFQ, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetailById(row.id, true)
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'quote':
      void openQuickQuote(row.id)
      break
    case 'compare':
      openCompare(row)
      break
    case 'pushOrder':
      void handlePushOrderById(row.id, row.billNo)
      break
    case 'pushPriceList':
      void handlePushPriceListById(row.id, 'new')
      break
    case 'trace':
      openTrace(row)
      break
    case 'close':
      void handleClose(row)
      break
    case 'reopen':
      void handleReopen(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

let mountedDone = false
onMounted(async () => {
  if (typeof route.query.id === 'string' && route.query.id) {
    void router.replace({ path: '/pur/rfq/edit', query: { id: route.query.id, mode: 'view' } })
    return
  }
  await Promise.all([loadMaster(), load()])
  mountedDone = true
})

onActivated(() => {
  if (mountedDone) void load()
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="listColumnDefs"
    :total="total"
    @refresh="load"
    @page-change="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="load">
        <el-form-item label="单号/主题">
          <el-input v-model="query.billNo" clearable placeholder="询价单号 / 主题" style="width: 200px" @keyup.enter="load" @clear="load" />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 125px" @change="load">
            <el-option v-for="o in RFQ_UNIFIED_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="load">查询</el-button>
          <el-button :icon="Refresh" @click="resetQuery">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:rfq:add'" type="primary" :icon="Plus" @click="openCreate">新增采购询价单</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="询价单号" width="180" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetailById(row.id)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('title')" prop="title" label="询价主题" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">
          <span class="font-medium">{{ row.title || '-' }}</span>
          <div v-if="row.sourcePrNo" class="text-xs text-gray-400">来源申请 {{ row.sourcePrNo }}</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="询价日期" width="110" align="center">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('deadlineAt')" label="报价截止" width="140" align="center">
        <template #default="{ row }">{{ row.deadlineAt ? row.deadlineAt.slice(0, 16).replace('T', ' ') : '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('progress')" label="报价进度" width="105" align="center">
        <template #default="{ row }">
          <el-tag :type="(row.quotedCount || 0) >= (row.supplierCount || 0) && (row.supplierCount || 0) > 0 ? 'success' : 'info'" size="small">
            {{ row.quotedCount || 0 }} / {{ row.supplierCount || 0 }} 家
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" label="状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('pushedOrders')" label="下推订单" min-width="150">
        <template #default="{ row }">
          <div v-if="row.pushedOrderNos?.length" class="flex flex-wrap gap-1">
            <el-link
              v-for="no in row.pushedOrderNos"
              :key="no"
              type="success"
              underline="never"
              class="text-xs"
              @click="goOrderList(no)"
            >
              {{ no }}
            </el-link>
          </div>
          <span v-else class="text-xs text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('itemCount')" prop="itemCount" label="物料行数" width="85" align="center" />
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetailById(row.id)">详情</el-button>
            <el-button
              v-if="rowActionsOf(row).primary"
              link
              :type="rowActionsOf(row).primary!.type"
              @click="triggerRowAction(row, rowActionsOf(row).primary!.key)"
            >
              {{ rowActionsOf(row).primary!.label }}
            </el-button>
            <el-button
              v-if="rowActionsOf(row).inlineExtra"
              link
              :type="rowActionsOf(row).inlineExtra!.type"
              @click="triggerRowAction(row, rowActionsOf(row).inlineExtra!.key)"
            >
              {{ rowActionsOf(row).inlineExtra!.label }}
            </el-button>
            <el-dropdown v-if="rowActionsOf(row).more.length" trigger="click" @command="triggerRowAction(row, $event)">
              <el-button link type="primary">更多<el-icon class="el-icon--right"><ArrowDown /></el-icon></el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item
                    v-for="act in rowActionsOf(row).more"
                    :key="act.key"
                    :command="act.key"
                    :divided="act.divided"
                    :style="act.danger ? { color: 'var(--el-color-danger)' } : undefined"
                  >
                    {{ act.label }}
                  </el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <!-- 页内快速报价抽屉（零跳转） -->
      <QuickQuoteDrawer
        v-model="quickQuoteVisible"
        :rfq="quickQuoteRFQ"
        :initial-supplier-id="quickQuoteSupplierId"
        :quote-id="quickQuoteId"
        :items="items"
        :suppliers="suppliers"
        :currencies="currencies"
        :tax-rates="taxRates"
        @saved="onQuickQuoteSaved"
        @go-compare="openCompareById"
      />

      <!-- 比价定标抽屉 -->
      <CompareDrawer
        ref="compareRef"
        v-model="compareVisible"
        :rfq-id="compareRfqId"
        @open-quote="(id) => openQuickQuote(id)"
        @changed="load"
      />

      <DocTraceDrawer v-model="traceVisible" bill-type="pur_rfq" :bill-id="traceBillId" :bill-no="traceBillNo" />
    </template>
  </ListPageLayout>
</template>
