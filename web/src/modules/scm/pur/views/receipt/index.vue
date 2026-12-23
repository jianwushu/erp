<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  DocTraceDrawer,
  ListPageLayout,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'
import { useBillNoQuery } from '../../../components/useBillNoQuery'
import {
  auditReceipt,
  deleteReceipt,
  formatDate,
  formatMoney,
  formatQty,
  listPurOrgOptions,
  listReceipts,
  PLATFORM_TYPE_OPTIONS,
  platformTypeLabel,
  PURCHASE_MODE_OPTIONS,
  purchaseModeMeta,
  pushReceiptToReturn,
  todayStr,
  unauditReceipt,
  type PurReceipt,
  type PurSupplierOption,
  type PurWarehouseOption,
} from '../../api'

const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const suppliers = ref<PurSupplierOption[]>([])
const warehouses = ref<PurWarehouseOption[]>([])

function formatDocWarehouses(row: { warehouseName?: string; warehouseNames?: string[] }): { text: string; tip: string } {
  const names = (row.warehouseNames || []).filter(Boolean)
  if (names.length > 1) {
    return { text: `${names[0]} 等 ${names.length} 仓`, tip: names.join('、') }
  }
  const single = names[0] || row.warehouseName || '-'
  return { text: single, tip: single }
}

const RECEIPT_STATUS_OPTIONS = buildUnifiedStatusOptions(
  { done: '已审核' },
  ['draft', 'pending', 'rejected', 'done', 'voided'],
)

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } = useTable<PurReceipt>(
  listReceipts,
  {
    billNo: '',
    purchaseMode: '',
    platformType: '',
    extOrderNo: '',
    supplierId: '',
    warehouseId: '',
    status: '',
  },
)

async function loadRefs() {
  const orgRes = await listPurOrgOptions().catch(() => ({ suppliers: [], warehouses: [], items: [] }))
  suppliers.value = orgRes?.suppliers || []
  warehouses.value = orgRes?.warehouses || []
}

useBillNoQuery(query, search)

let firstActivation = true
onMounted(() => {
  loadRefs()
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

// 退料不是入库单的必经流程：execStatus=none 只表示尚未发生退料，不展示标签，避免"未执行"被误解为待办
const RECEIPT_RETURN_STATUS_META: Record<string, { label: string; tagType: 'warning' | 'success' }> = {
  partial: { label: '部分退料', tagType: 'warning' },
  done: { label: '已退料', tagType: 'success' },
}

function receiptReturnMeta(status?: string) {
  return RECEIPT_RETURN_STATUS_META[status || ''] || null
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
  await ElMessageBox.confirm(`确认审核采购入库单「${row.billNo}」？审核将立即过账增加库存并反写采购订单。`, '审核过账确认')
  await auditReceipt(row.id)
  ElMessage.success('审核过账成功')
  refresh()
}

async function handleUnaudit(row: PurReceipt) {
  await ElMessageBox.confirm(`确认反审核采购入库单「${row.billNo}」？将自动红字冲销库存流水。`, '反审核确认', { type: 'warning' })
  await unauditReceipt(row.id)
  ElMessage.success('已反审核冲销')
  refresh()
}

async function handleDelete(row: PurReceipt) {
  await ElMessageBox.confirm(`确认删除采购入库单草稿「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteReceipt(row.id)
  ElMessage.success('已删除')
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
    ElMessage.success(`已生成采购退料单草稿：${prt.billNo}`)
    retDialogVisible.value = false
    refresh()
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

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '入库单号', locked: true },
  { key: 'purchaseMode', label: '采购模式' },
  { key: 'billDate', label: '入库日期' },
  { key: 'supplierName', label: '供应商 / 店铺' },
  { key: 'extOrderNo', label: '外部订单号' },
  { key: 'warehouseName', label: '收货仓库' },
  { key: 'totalQty', label: '实收总量' },
  { key: 'baseAmountWithTax', label: '含税总额(本位币)' },
  { key: 'buyerName', label: '采购人' },
  { key: 'onTimeDelivery', label: '准时交货' },
  { key: 'docStatus', label: '状态' },
  { key: 'execStatus', label: '退料状态' },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if (c.key === 'baseAmountWithTax' && !canViewPurPrice.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.receipt.list', allListColumns)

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
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (row.docStatus === 'draft' && hasPerm('pur:receipt:audit')) {
    candidates.push({ key: 'audit', label: '审核过账', type: 'success' })
  }
  if (canPushReceipt(row) && hasPerm('pur:receipt:push')) {
    candidates.push({ key: 'pushReturn', label: '下推退料', type: 'primary' })
  }
  if (row.docStatus === 'approved' && row.execStatus === 'none' && hasPerm('pur:receipt:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('pur:receipt:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'audit', 'pushReturn']
  const primaryIdx = candidates.findIndex((item) => primaryOrder.includes(item.key))
  const primary = primaryIdx >= 0 ? candidates.splice(primaryIdx, 1)[0] : null

  if (candidates.length === 1) {
    return { primary, inlineExtra: candidates[0], more: [] }
  }
  return { primary, inlineExtra: null, more: candidates }
}

const rowActionMap = computed(() => {
  const map = new Map<string, ReturnType<typeof getRowActionLayout>>()
  for (const r of rows.value) {
    map.set(r.id, getRowActionLayout(r))
  }
  return map
})

function rowActionsOf(row: PurReceipt) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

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
        <el-form-item label="入库单号">
          <el-input v-model="query.billNo" placeholder="GRN..." clearable style="width: 155px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="采购模式">
          <el-select v-model="query.purchaseMode" placeholder="全部" clearable style="width: 115px">
            <el-option v-for="o in PURCHASE_MODE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="采购渠道">
          <el-select v-model="query.platformType" placeholder="全部" clearable style="width: 120px">
            <el-option v-for="o in PLATFORM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="外部订单号">
          <el-input v-model="query.extOrderNo" placeholder="电商订单/小票号" clearable style="width: 155px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="供应商">
          <el-select v-model="query.supplierId" placeholder="全部" clearable filterable style="width: 170px">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="仓库">
          <el-select v-model="query.warehouseId" placeholder="全部" clearable filterable style="width: 150px">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" placeholder="全部" clearable style="width: 120px">
            <el-option v-for="o in RECEIPT_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:receipt:add'" type="primary" :icon="Plus" @click="openCreate">新建采购入库</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="入库单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('purchaseMode')" label="采购模式" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="purchaseModeMeta(row.purchaseMode).tagType" size="small" effect="light">
            {{ purchaseModeMeta(row.purchaseMode).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="入库日期" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" label="供应商 / 店铺" min-width="170" show-overflow-tooltip>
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
      <el-table-column v-if="isListColVisible('extOrderNo')" prop="extOrderNo" label="外部订单号" min-width="145" show-overflow-tooltip>
        <template #default="{ row }">
          <span class="font-mono text-xs">{{ row.extOrderNo || '-' }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouseName')" label="收货仓库" min-width="140">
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
      <el-table-column v-if="isListColVisible('totalQty')" label="实收总量" width="100" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('baseAmountWithTax')" label="含税总额(本位币)" min-width="140" align="right">
        <template #default="{ row }">¥{{ formatMoney(row.baseAmountWithTax) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('buyerName')" prop="buyerName" label="采购人" width="100" show-overflow-tooltip>
        <template #default="{ row }">{{ row.buyerName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('onTimeDelivery')" label="准时交货" width="95" align="center">
        <template #default="{ row }">
          <el-tag v-if="row.onTimeDelivery === true" type="success" size="small">准时</el-tag>
          <el-tag v-else-if="row.onTimeDelivery === false" type="danger" size="small">逾期</el-tag>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('execStatus')" label="退料状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag v-if="receiptReturnMeta(row.execStatus)" :type="receiptReturnMeta(row.execStatus)!.tagType" size="small">
            {{ receiptReturnMeta(row.execStatus)!.label }}
          </el-tag>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row, 'view')">详情</el-button>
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
            <el-dropdown
              v-if="rowActionsOf(row).more.length"
              trigger="click"
              @command="handleMoreCommand(row, $event)"
            >
              <el-button link type="primary">
                更多<el-icon class="el-icon--right"><ArrowDown /></el-icon>
              </el-button>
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
      <!-- 下推采购退料单弹窗 -->
      <el-dialog v-model="retDialogVisible" title="下推生成采购退料单" width="460px">
        <el-form label-width="95px">
          <el-form-item label="源采购入库单">
            <el-input :model-value="retSourceRow?.billNo" disabled />
          </el-form-item>
          <el-form-item label="退料日期">
            <el-date-picker v-model="retForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="质量问题退货">
            <el-switch v-model="retForm.isQualityIssue" active-text="是" inactive-text="否" />
          </el-form-item>
          <el-form-item label="退料原因">
            <el-input v-model="retForm.returnReason" placeholder="如：来料质检不合格" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="retDialogVisible = false">取消</el-button>
          <el-button type="primary" :loading="pushingRet" @click="confirmPushReturn">生成退料单草稿</el-button>
        </template>
      </el-dialog>

      <DocTraceDrawer v-model="traceVisible" bill-type="pur_receipt" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
