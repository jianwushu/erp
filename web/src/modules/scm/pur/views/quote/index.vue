<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  confirmQuote,
  deleteQuote,
  formatDate,
  formatPrice,
  listPurOrgOptions,
  listQuotes,
  pushRFQToOrder,
  rejectQuote,
  type PurQuote,
  type PurSupplierOption,
} from '../../api'
import {
  DocTraceDrawer,
  ListPageLayout,
  buildUnifiedStatusOptions,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'

const route = useRoute()
const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const rows = ref<PurQuote[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

const QUOTE_UNIFIED_STATUS_OPTIONS = buildUnifiedStatusOptions(
  {
    approved: '已确认',
    done: '已中标',
    rejected: '已退回',
    closed: '已过期',
  },
  ['draft', 'approved', 'done', 'rejected', 'closed'],
)

const query = reactive({
  billNo: '',
  supplierId: '',
  status: '',
})

const suppliers = ref<PurSupplierOption[]>([])

const traceVisible = ref(false)
const traceBillId = ref('')
const traceBillNo = ref('')

async function loadMaster() {
  const orgRes = await listPurOrgOptions().catch(() => ({ suppliers: [] }))
  suppliers.value = orgRes?.suppliers || []
}

async function load() {
  loading.value = true
  try {
    const res = await listQuotes({
      billNo: query.billNo || undefined,
      supplierId: query.supplierId || undefined,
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
  query.supplierId = ''
  query.status = ''
  page.value = 1
  load()
}

function openCreate(prefillRfqId?: string, prefillSupplierId?: string) {
  const q: Record<string, string> = {}
  if (prefillRfqId) q.rfqId = prefillRfqId
  if (prefillSupplierId) q.supplierId = prefillSupplierId
  void router.push({
    path: '/pur/quote/edit',
    query: Object.keys(q).length ? q : undefined,
  })
}

function openDetailById(id: string, edit = false) {
  void router.push({
    path: '/pur/quote/edit',
    query: edit ? { id } : { id, mode: 'view' },
  })
}

async function handlePushOrderFromQuote(row: PurQuote) {
  if (!row.rfqId) return
  await ElMessageBox.confirm(
    `确认将中标询价单 ${row.rfqBillNo || ''} 下推生成采购订单草稿？`,
    '下推采购订单',
    { confirmButtonText: '确认下推', cancelButtonText: '取消' },
  )
  const res = await pushRFQToOrder(row.rfqId)
  ElMessage.success(`已生成采购订单：${res.createdBillNos.join('、')}`)
}

async function handleConfirm(row: PurQuote) {
  await ElMessageBox.confirm(`确认供应商报价单 ${row.billNo}？确认后将参与询价单比价定标。`, '确认报价')
  await confirmQuote(row.id)
  ElMessage.success('报价单已确认')
  await load()
}

async function handleReject(row: PurQuote) {
  const { value } = await ElMessageBox.prompt('请输入退回原因（可选）', `退回报价单 ${row.billNo}`)
  await rejectQuote(row.id, value || '')
  ElMessage.success('报价单已退回')
  await load()
}

async function handleDelete(row: PurQuote) {
  await ElMessageBox.confirm(`确认删除报价单 ${row.billNo}？`, '删除确认', { type: 'warning' })
  await deleteQuote(row.id)
  ElMessage.success('已删除')
  await load()
}

function openTrace(row: PurQuote) {
  traceBillId.value = row.id
  traceBillNo.value = row.billNo
  traceVisible.value = true
}

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', label: '报价单号', locked: true },
  { key: 'rfqBillNo', label: '关联询价单' },
  { key: 'supplier', label: '供应商' },
  { key: 'quoteDate', label: '报价日期' },
  { key: 'validRange', label: '报价有效期' },
  { key: 'totalAmountWithTax', label: '含税总额' },
  { key: 'quoteStatus', label: '报价状态' },
  { key: 'itemCount', label: '行数' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.quote.list', listColumnDefs)

type RowActionKey = 'edit' | 'confirm' | 'reject' | 'pushOrder' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurQuote) {
  const candidates: RowActionItem[] = []
  const editable = row.quoteStatus === 'draft' || row.quoteStatus === 'rejected'
  if (editable && hasPerm('pur:quote:edit')) candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  if (editable && hasPerm('pur:quote:confirm')) candidates.push({ key: 'confirm', label: '确认报价', type: 'success' })
  if (row.quoteStatus === 'confirmed' && hasPerm('pur:quote:confirm')) candidates.push({ key: 'reject', label: '退回', type: 'warning' })
  if (row.quoteStatus === 'awarded' && row.rfqId && hasPerm('pur:order:add')) {
    candidates.push({ key: 'pushOrder', label: '下推订单', type: 'success' })
  }
  candidates.push({ key: 'trace', label: '单据追溯', type: 'info' })
  if (editable && hasPerm('pur:quote:remove')) candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })

  const primaryOrder: RowActionKey[] = ['confirm', 'pushOrder', 'edit']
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

function rowActionsOf(row: PurQuote) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurQuote, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetailById(row.id, true)
      break
    case 'confirm':
      void handleConfirm(row)
      break
    case 'reject':
      void handleReject(row)
      break
    case 'pushOrder':
      void handlePushOrderFromQuote(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

let mountedDone = false
onMounted(async () => {
  if (typeof route.query.id === 'string' && route.query.id) {
    void router.replace({ path: '/pur/quote/edit', query: { id: route.query.id, mode: 'view' } })
    return
  }
  if (typeof route.query.rfqId === 'string' && route.query.rfqId) {
    const q: Record<string, string> = { rfqId: route.query.rfqId }
    if (typeof route.query.supplierId === 'string' && route.query.supplierId) {
      q.supplierId = route.query.supplierId
    }
    void router.replace({ path: '/pur/quote/edit', query: q })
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
        <el-form-item label="单号">
          <el-input v-model="query.billNo" clearable placeholder="报价单号 / 询价单号" style="width: 195px" @keyup.enter="load" @clear="load" />
        </el-form-item>
        <el-form-item label="供应商">
          <el-select v-model="query.supplierId" filterable clearable placeholder="全部供应商" style="width: 200px" @change="load">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 115px" @change="load">
            <el-option v-for="o in QUOTE_UNIFIED_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="load">查询</el-button>
          <el-button :icon="Refresh" @click="resetQuery">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:quote:add'" type="primary" :icon="Plus" @click="openCreate()">新增供应商报价</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="报价单号" width="180" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetailById(row.id)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('rfqBillNo')" label="关联询价单" width="165">
        <template #default="{ row }">
          <el-link v-if="row.rfqId" type="primary" underline="never" @click="router.push({ path: '/pur/rfq/edit', query: { id: row.rfqId, mode: 'view' } })">
            {{ row.rfqBillNo || '查看询价单' }}
          </el-link>
          <span v-else class="text-gray-400">主动报价</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplier')" label="供应商" min-width="190" show-overflow-tooltip>
        <template #default="{ row }">{{ row.supplierCode }} {{ row.supplierName }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('quoteDate')" label="报价日期" width="110" align="center">
        <template #default="{ row }">{{ formatDate(row.quoteDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('validRange')" label="有效期" min-width="180" align="center">
        <template #default="{ row }">{{ formatDate(row.validFrom) }} ~ {{ row.validTo ? formatDate(row.validTo) : '长期' }}</template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('totalAmountWithTax')" label="含税总额" width="130" align="right">
        <template #default="{ row }">
          <span class="font-mono font-medium">{{ row.currencyCode }} {{ formatPrice(row.totalAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('quoteStatus')" label="状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('itemCount')" prop="itemCount" label="行数" width="65" align="center" />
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
      <DocTraceDrawer v-model="traceVisible" bill-type="pur_quote" :bill-id="traceBillId" :bill-no="traceBillNo" />
    </template>
  </ListPageLayout>
</template>
