<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  DocTraceDrawer,
  ListPageLayout,
  RemoteSelect,
  sortNumeric,
  TableRowActions,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  type ColumnDef,
  type TableRowActionItem,
} from '@/erp-kit'
import { useBillNoQuery } from '../../../composables/useBillNoQuery'
import {
  auditReceipt,
  deleteReceipt,
  formatDate,
  formatMoney,
  formatQty,
  listPurOrgOptions,
  listReceipts,
  pagePurSuppliers,
  PLATFORM_TYPE_OPTIONS,
  platformTypeLabel,
  purchaseModeMeta,
  pushReceiptToReturn,
  todayStr,
  unauditReceipt,
  type PurReceipt,
  type PurSupplierOption,
  type PurWarehouseOption,
} from '@/modules/erp/pur/api'

const { t } = useI18n()
const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const warehouses = ref<PurWarehouseOption[]>([])
const warehousesLoaded = ref(false)
const warehousesLoading = ref(false)

function formatDocWarehouses(row: { warehouseName?: string; warehouseNames?: string[] }): { text: string; tip: string } {
  const names = (row.warehouseNames || []).filter(Boolean)
  if (names.length > 1) {
    return { text: t('pur.receipt.multiWarehouseText', { first: names[0], count: names.length }), tip: names.join(', ') }
  }
  const single = names[0] || row.warehouseName || '-'
  return { text: single, tip: single }
}

const RECEIPT_STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions(
    { done: t('pur.receipt.statusDone') },
    ['draft', 'pending', 'rejected', 'done', 'voided'],
  ),
)

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } = useTable<PurReceipt>(
  listReceipts,
  {
    billNo: '',
    platformType: '',
    extOrderNo: '',
    supplierId: '',
    warehouseId: '',
    status: '',
  },
)

async function ensureWarehousesLoaded(visible: boolean) {
  if (!visible || warehousesLoaded.value || warehousesLoading.value) return
  warehousesLoading.value = true
  try {
    const orgRes = await listPurOrgOptions(['warehouses']).catch(() => ({ warehouses: [] as PurWarehouseOption[] }))
    warehouses.value = orgRes?.warehouses || []
    warehousesLoaded.value = true
  } finally {
    warehousesLoading.value = false
  }
}

function fetchSupplierPage(params: { keyword: string; page: number; pageSize: number }) {
  return pagePurSuppliers(params)
}

useBillNoQuery(query, search)

let firstActivation = true
onMounted(() => {
  refresh()
})

onActivated(() => {
  if (firstActivation) {
    firstActivation = false
    return
  }
  refresh()
})

/** 已审核且仍有可退数量的入库单允许下推退料。 */
function canPushReceipt(doc?: PurReceipt | null): boolean {
  return Boolean(doc && doc.docStatus === 'approved' && Number(doc.remainQty || 0) > 0)
}

function receiptReturnMeta(status?: string): { label: string; tagType: 'warning' | 'success' } | null {
  if (status === 'partial') return { label: t('pur.receipt.returnPartial'), tagType: 'warning' }
  if (status === 'done') return { label: t('pur.receipt.returnDone'), tagType: 'success' }
  return null
}

function openCreate() {
  router.push('/pur/receipt/edit')
}

function openDetail(row: PurReceipt, mode: 'edit' | 'view') {
  router.push({
    path: '/pur/receipt/edit',
    query: mode === 'view' ? { id: row.id, mode: 'view' } : { id: row.id },
  })
}

async function handleAudit(row: PurReceipt) {
  await ElMessageBox.confirm(t('pur.receipt.auditConfirm', { billNo: row.billNo }), t('pur.receipt.actPostAudit'))
  await auditReceipt(row.id)
  ElMessage.success(t('pur.receipt.auditSuccess'))
  refresh()
}

async function handleUnaudit(row: PurReceipt) {
  await ElMessageBox.confirm(t('pur.receipt.unauditConfirm', { billNo: row.billNo }), t('pur.common.messages.unauditConfirmTitle'), { type: 'warning' })
  await unauditReceipt(row.id)
  ElMessage.success(t('pur.receipt.unauditSuccess'))
  refresh()
}

async function handleDelete(row: PurReceipt) {
  await ElMessageBox.confirm(t('pur.receipt.deleteConfirm', { billNo: row.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteReceipt(row.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  refresh()
}

// ==================== 下推采购退料单 ====================

const retDialogVisible = ref(false)
const retSourceRow = ref<PurReceipt | null>(null)
const retForm = reactive({
  billDate: todayStr(),
  returnReason: '',
  isQualityIssue: false,
})
const pushingRet = ref(false)

function openPushReturn(row: PurReceipt) {
  retSourceRow.value = row
  retForm.billDate = todayStr()
  retForm.returnReason = ''
  retForm.isQualityIssue = false
  retDialogVisible.value = true
}

async function confirmPushReturn() {
  if (!retSourceRow.value) return
  pushingRet.value = true
  try {
    const prt = await pushReceiptToReturn(retSourceRow.value.id, {
      billDate: `${retForm.billDate}T00:00:00Z`,
      returnReason: retForm.returnReason,
      isQualityIssue: retForm.isQualityIssue,
    })
    ElMessage.success(t('pur.receipt.pushedReturnSuccess', { billNo: prt.billNo }))
    retDialogVisible.value = false
    refresh()
    router.push({ path: '/pur/return/edit', query: { id: prt.id } })
  } finally {
    pushingRet.value = false
  }
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurReceipt) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns = computed<ColumnDef[]>(() => [
  { key: 'billNo', label: t('pur.receipt.colBillNo'), locked: true },
  { key: 'purchaseMode', label: t('pur.receipt.colPurchaseMode') },
  { key: 'billDate', label: t('pur.receipt.colBillDate') },
  { key: 'supplierName', label: t('pur.receipt.colSupplierOrShop') },
  { key: 'extOrderNo', label: t('pur.receipt.colExtOrderNo') },
  { key: 'warehouseName', label: t('pur.receipt.colWarehouse') },
  { key: 'totalQty', label: t('pur.receipt.colTotalQty') },
  { key: 'baseAmountWithTax', label: t('pur.receipt.colBaseAmountWithTax') },
  { key: 'buyerName', label: t('pur.receipt.colBuyer') },
  { key: 'onTimeDelivery', label: t('pur.receipt.colOnTime') },
  { key: 'docStatus', label: t('pur.receipt.colDocStatus') },
  { key: 'execStatus', label: t('pur.receipt.colReturnStatus') },
])

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.value.filter((c) => {
    if (c.key === 'baseAmountWithTax' && !canViewPurPrice.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.receipt.list', allListColumns.value)

type RowActionKey = 'edit' | 'audit' | 'pushReturn' | 'unaudit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurReceipt): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (row.docStatus === 'draft' && hasPerm('pur:receipt:edit')) {
    candidates.push({ key: 'edit', label: t('pur.common.actions.edit'), type: 'primary' })
  }
  if (row.docStatus === 'draft' && hasPerm('pur:receipt:audit')) {
    candidates.push({ key: 'audit', label: t('pur.receipt.actPostAudit'), type: 'success' })
  }
  if (canPushReceipt(row) && hasPerm('pur:receipt:push')) {
    candidates.push({ key: 'pushReturn', label: t('pur.receipt.actPushReturn'), type: 'primary' })
  }
  if (row.docStatus === 'approved' && row.execStatus === 'none' && hasPerm('pur:receipt:unaudit')) {
    candidates.push({ key: 'unaudit', label: t('pur.common.actions.unaudit'), type: 'warning' })
  }
  candidates.push({ key: 'trace', label: t('pur.receipt.actTrace'), type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('pur:receipt:remove')) {
    candidates.push({ key: 'delete', label: t('pur.common.actions.delete'), type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'audit', 'pushReturn']
  const primaryIdx = candidates.findIndex((item) => primaryOrder.includes(item.key))
  const primary = primaryIdx >= 0 ? candidates.splice(primaryIdx, 1)[0] : null

  if (candidates.length === 1) {
    return { primary, inlineExtra: candidates[0], more: [] }
  }
  return { primary, inlineExtra: null, more: candidates }
}

function getCompactReceiptRowActions(row: PurReceipt): {
  primary: TableRowActionItem | null
  more: TableRowActionItem[]
} {
  if (row.docStatus === 'draft') {
    const more: TableRowActionItem[] = []
    if (hasPerm('pur:receipt:audit')) more.push({ key: 'audit', label: t('pur.receipt.actPostAudit') })
    if (hasPerm('pur:receipt:remove')) more.push({ key: 'delete', label: t('pur.common.actions.delete'), danger: true, divided: more.length > 0 })
    return {
      primary: hasPerm('pur:receipt:edit') ? { key: 'edit', label: t('pur.common.actions.edit') } : { key: 'trace', label: t('pur.receipt.actTrace') },
      more,
    }
  }
  if (canPushReceipt(row) && hasPerm('pur:receipt:push')) {
    return {
      primary: { key: 'pushReturn', label: t('pur.receipt.actPushReturn') },
      more: [{ key: 'trace', label: t('pur.receipt.actTrace') }],
    }
  }
  return {
    primary: { key: 'trace', label: t('pur.receipt.actTrace') },
    more: [],
  }
}

function triggerRowAction(row: PurReceipt, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetail(row, 'edit')
      break
    case 'audit':
      void handleAudit(row)
      break
    case 'pushReturn':
      openPushReturn(row)
      break
    case 'unaudit':
      void handleUnaudit(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: PurReceipt, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="listColumnDefs"
    :total="total"
    @refresh="refresh"
    @page-change="refresh"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item :label="t('pur.receipt.colBillNo')">
          <el-input v-model="query.billNo" :placeholder="t('pur.receipt.billNoPlaceholder')" clearable style="width: 155px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('pur.receive.platformTypeLabel')">
          <el-select v-model="query.platformType" :placeholder="t('pur.receipt.allPlaceholder')" clearable style="width: 120px">
            <el-option v-for="o in PLATFORM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.receipt.colExtOrderNo')">
          <el-input v-model="query.extOrderNo" :placeholder="t('pur.receipt.extOrderPlaceholder')" clearable style="width: 155px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.supplier')">
          <div style="width: 170px">
            <RemoteSelect
              v-model="query.supplierId"
              :fetcher="fetchSupplierPage"
              :page-size="10"
              :label-formatter="(s: PurSupplierOption) => `${s.supplierCode} ${s.supplierName}`"
              :placeholder="t('pur.receipt.allPlaceholder')"
              clearable
            />
          </div>
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.warehouse')">
          <el-select
            v-model="query.warehouseId"
            :placeholder="t('pur.receipt.allPlaceholder')"
            clearable
            filterable
            :loading="warehousesLoading"
            style="width: 150px"
            @visible-change="ensureWarehousesLoaded"
          >
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.status')">
          <el-select v-model="query.status" :placeholder="t('pur.receipt.allPlaceholder')" clearable style="width: 120px">
            <el-option v-for="o in RECEIPT_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('pur.common.actions.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('pur.common.actions.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:receipt:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('pur.receipt.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('pur.receipt.colBillNo')" width="170" fixed="left" sortable>
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('purchaseMode')" prop="purchaseMode" :label="t('pur.receipt.colPurchaseMode')" width="95" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="purchaseModeMeta(row.purchaseMode).tagType" size="small" effect="light">
            {{ purchaseModeMeta(row.purchaseMode).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" prop="billDate" :label="t('pur.receipt.colBillDate')" width="110" sortable>
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" prop="supplierName" :label="t('pur.receipt.colSupplierOrShop')" min-width="170" show-overflow-tooltip sortable>
        <template #default="{ row }">
          <template v-if="row.supplierName">{{ row.supplierName }}</template>
          <template v-else>
            <el-tag v-if="row.platformType" size="small" type="warning" effect="plain" class="mr-1">
              {{ platformTypeLabel(row.platformType) }}
            </el-tag>
            <span>{{ row.shopName || '-' }}</span>
          </template>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('extOrderNo')" prop="extOrderNo" :label="t('pur.receipt.colExtOrderNo')" min-width="145" show-overflow-tooltip sortable>
        <template #default="{ row }">
          <span class="font-mono text-xs">{{ row.extOrderNo || '-' }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouseName')" prop="warehouseName" :label="t('pur.receipt.colWarehouse')" min-width="140" sortable>
        <template #default="{ row }">
          <el-tooltip
            v-if="(row.warehouseNames?.length || 0) > 1"
            :content="formatDocWarehouses(row).tip"
            placement="top"
          >
            <span class="cursor-help">{{ formatDocWarehouses(row).text }}</span>
          </el-tooltip>
          <span v-else>{{ formatDocWarehouses(row).text }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" prop="totalQty" :label="t('pur.receipt.colTotalQty')" width="100" align="right" sortable :sort-method="sortNumeric('totalQty')">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('baseAmountWithTax')" prop="baseAmountWithTax" :label="t('pur.receipt.colBaseAmountWithTax')" min-width="140" align="right" sortable :sort-method="sortNumeric('baseAmountWithTax')">
        <template #default="{ row }">¥{{ formatMoney(row.baseAmountWithTax) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('buyerName')" prop="buyerName" :label="t('pur.receipt.colBuyer')" width="100" show-overflow-tooltip sortable>
        <template #default="{ row }">{{ row.buyerName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('onTimeDelivery')" prop="onTimeDelivery" :label="t('pur.receipt.colOnTime')" width="95" align="center" sortable>
        <template #default="{ row }">
          <el-tag v-if="row.onTimeDelivery === true" type="success" size="small">{{ t('pur.receipt.onTimeYes') }}</el-tag>
          <el-tag v-else-if="row.onTimeDelivery === false" type="danger" size="small">{{ t('pur.receipt.onTimeLate') }}</el-tag>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" prop="status" :label="t('pur.common.fields.status')" width="95" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('execStatus')" prop="execStatus" :label="t('pur.receipt.colReturnStatus')" width="95" align="center" sortable>
        <template #default="{ row }">
          <el-tag v-if="receiptReturnMeta(row.execStatus)" :type="receiptReturnMeta(row.execStatus)!.tagType" size="small">
            {{ receiptReturnMeta(row.execStatus)!.label }}
          </el-tag>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('pur.common.fields.operation')" width="135" fixed="right" align="center">
        <template #default="{ row }">
          <TableRowActions
            biz-type="pur.receipt"
            :biz-id="row.id"
            :primary="getCompactReceiptRowActions(row).primary"
            :more="getCompactReceiptRowActions(row).more"
            :more-label="t('pur.common.actions.more')"
            @action="(k) => triggerRowAction(row, k as RowActionKey)"
            @detail="openDetail(row, 'view')"
          />
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <!-- 下推采购退料单弹窗 -->
      <el-dialog v-model="retDialogVisible" :title="t('pur.receipt.pushReturnDialogTitle')" width="500px">
        <el-form label-width="115px">
          <el-form-item :label="t('pur.receipt.sourceReceiptLabel')">
            <el-input :model-value="retSourceRow?.billNo" disabled />
          </el-form-item>
          <el-form-item :label="t('pur.receipt.returnDateLabel')">
            <el-date-picker v-model="retForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item :label="t('pur.receipt.isQualityIssueLabel')">
            <el-switch v-model="retForm.isQualityIssue" :active-text="t('pur.receipt.yesText')" :inactive-text="t('pur.receipt.noText')" />
          </el-form-item>
          <el-form-item :label="t('pur.receipt.returnReasonLabel')">
            <el-input v-model="retForm.returnReason" :placeholder="t('pur.receipt.returnReasonPlaceholder')" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="retDialogVisible = false">{{ t('pur.common.actions.cancel') }}</el-button>
          <el-button type="primary" :loading="pushingRet" @click="confirmPushReturn">{{ t('pur.receipt.generateReturnDraftBtn') }}</el-button>
        </template>
      </el-dialog>

      <DocTraceDrawer v-model="traceVisible" bill-type="pur_receipt" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
