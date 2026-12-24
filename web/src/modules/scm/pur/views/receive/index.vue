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
import { pickDefaultWarehouse } from '@/modules/mdm/api'
import { useBillNoQuery } from '../../../composables/useBillNoQuery'
import {
  auditReceive,
  deleteReceive,
  formatDate,
  formatMoney,
  formatQty,
  listPurOrgOptions,
  listReceives,
  PLATFORM_TYPE_OPTIONS,
  platformTypeLabel,
  PURCHASE_MODE_OPTIONS,
  purchaseModeMeta,
  pushReceiveToReceipt,
  todayStr,
  unauditReceive,
  type PurReceive,
  type PurSupplierOption,
  type PurWarehouseOption,
} from '../../api'

const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const suppliers = ref<PurSupplierOption[]>([])
const warehouses = ref<PurWarehouseOption[]>([])

const RECEIVE_STATUS_OPTIONS = buildUnifiedStatusOptions(
  { approved: '待入库', in_progress: '部分入库', done: '已完成' },
  ['draft', 'approved', 'in_progress', 'done', 'voided'],
)

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } = useTable<PurReceive>(
  listReceives,
  {
    billNo: '',
    purchaseMode: '',
    platformType: '',
    extOrderNo: '',
    supplierId: '',
    needStock: '',
    status: '',
  },
)

async function loadRefs() {
  const orgRes = await listPurOrgOptions().catch(() => ({ suppliers: [], warehouses: [] }))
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

/** 已审核且仍有剩余待入库数量的收料单允许下推入库单。 */
function canPushToReceipt(doc?: PurReceive | null): boolean {
  return Boolean(doc && doc.docStatus === 'approved' && Number(doc.remainStockQty || 0) > 0)
}

function openCreate() {
  router.push('/pur/receive/edit')
}

function openDetail(row: PurReceive, mode: 'edit' | 'view') {
  router.push({
    path: '/pur/receive/edit',
    query: mode === 'view' ? { id: row.id, mode: 'view' } : { id: row.id },
  })
}

async function handleAudit(row: PurReceive) {
  const nonStockOnly = Number(row.stockQty || 0) <= 0
  const msg = nonStockOnly
    ? `确认审核采购收料单「${row.billNo}」？本单全为非入库物料，审核后直接完结（不产生库存流水）。`
    : `确认审核采购收料单「${row.billNo}」？审核后将核销采购订单，需入库物料可下推生成采购入库单。`
  await ElMessageBox.confirm(msg, '审核确认')
  await auditReceive(row.id)
  ElMessage.success('审核成功')
  refresh()
}

async function handleUnaudit(row: PurReceive) {
  await ElMessageBox.confirm(`确认反审核采购收料单「${row.billNo}」？将回退采购订单核销进度。`, '反审核确认', {
    type: 'warning',
  })
  await unauditReceive(row.id)
  ElMessage.success('已反审核')
  refresh()
}

async function handleDelete(row: PurReceive) {
  await ElMessageBox.confirm(`确认删除采购收料单草稿「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteReceive(row.id)
  ElMessage.success('已删除')
  refresh()
}

// ==================== 下推采购入库单 ====================

const pushDialogVisible = ref(false)
const pushSourceRow = ref<PurReceive | null>(null)
const pushForm = reactive({
  billDate: todayStr(),
  warehouseId: '',
  remark: '',
})
const pushingReceipt = ref(false)

function openPushReceipt(row: PurReceive) {
  pushSourceRow.value = row
  pushForm.billDate = todayStr()
  pushForm.warehouseId = row.warehouseId || pickDefaultWarehouse(warehouses.value)?.id || ''
  pushForm.remark = `由采购收料单 ${row.billNo} 下推入库`
  pushDialogVisible.value = true
}

async function confirmPushReceipt() {
  if (!pushSourceRow.value) return
  pushingReceipt.value = true
  try {
    const grn = await pushReceiveToReceipt(pushSourceRow.value.id, {
      billDate: `${pushForm.billDate}T00:00:00Z`,
      warehouseId: pushForm.warehouseId || undefined,
      remark: pushForm.remark,
    })
    ElMessage.success(`已生成采购入库单草稿：${grn.billNo}`)
    pushDialogVisible.value = false
    router.push({ path: '/pur/receipt/edit', query: { id: grn.id } })
  } finally {
    pushingReceipt.value = false
  }
}

// ==================== 追溯 ====================

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurReceive) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '收料单号', locked: true },
  { key: 'purchaseMode', label: '模式' },
  { key: 'billDate', label: '收料日期' },
  { key: 'supplierName', label: '供应商 / 采购渠道' },
  { key: 'orderBillNo', label: '来源订单' },
  { key: 'stockQty', label: '需入库 / 非入库' },
  { key: 'receiveDeptName', label: '领用部门/人' },
  { key: 'totalAmountWithTax', label: '含税总额' },
  { key: 'status', label: '状态' },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if (c.key === 'totalAmountWithTax' && !canViewPurPrice.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.receive.list', allListColumns)

type RowActionKey = 'edit' | 'audit' | 'pushReceipt' | 'unaudit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurReceive): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  const editable = row.status === 'draft' || row.status === 'rejected'
  if (editable && hasPerm('pur:receive:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (editable && hasPerm('pur:receive:audit')) {
    candidates.push({ key: 'audit', label: '审核', type: 'success' })
  }
  if (canPushToReceipt(row) && hasPerm('pur:receive:push')) {
    candidates.push({ key: 'pushReceipt', label: '下推入库', type: 'primary' })
  }
  if (row.docStatus === 'approved' && hasPerm('pur:receive:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (editable && hasPerm('pur:receive:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'audit', 'pushReceipt']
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

function rowActionsOf(row: PurReceive) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurReceive, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetail(row, 'edit')
      break
    case 'audit':
      void handleAudit(row)
      break
    case 'pushReceipt':
      openPushReceipt(row)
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
        <el-form-item label="收料单号">
          <el-input v-model="query.billNo" placeholder="单号关键词" clearable style="width: 150px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="模式">
          <el-select v-model="query.purchaseMode" placeholder="全部" clearable style="width: 110px">
            <el-option v-for="o in PURCHASE_MODE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="渠道">
          <el-select v-model="query.platformType" placeholder="全部" clearable style="width: 115px">
            <el-option v-for="o in PLATFORM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="平台单号">
          <el-input v-model="query.extOrderNo" placeholder="电商订单号" clearable style="width: 145px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="供应商">
          <el-select v-model="query.supplierId" placeholder="全部供应商" clearable filterable style="width: 165px">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="物料分类">
          <el-select v-model="query.needStock" placeholder="全部" clearable style="width: 115px">
            <el-option label="含需入库" value="true" />
            <el-option label="含非入库" value="false" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" placeholder="全部" clearable style="width: 115px">
            <el-option v-for="o in RECEIVE_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:receive:add'" type="primary" :icon="Plus" @click="openCreate">新建采购收料</el-button>
    </template>

    <el-table :data="rows" v-loading="loading" border stripe height="100%" @row-dblclick="(r: PurReceive) => openDetail(r, 'view')">
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="收料单号" min-width="155" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" :underline="false" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('purchaseMode')" label="模式" width="90" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="purchaseModeMeta(row.purchaseMode).tagType" effect="light">
            {{ purchaseModeMeta(row.purchaseMode).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="收料日期" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" label="供应商 / 采购渠道" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">
          <template v-if="row.supplierName">{{ row.supplierName }}</template>
          <template v-else-if="row.purchaseMode === 'sporadic'">
            <span class="text-amber-700">
              {{ [platformTypeLabel(row.platformType), row.shopName].filter(Boolean).join(' · ') || '零散采购' }}
            </span>
          </template>
          <template v-else>-</template>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('orderBillNo')" prop="orderBillNo" label="来源订单" min-width="135" show-overflow-tooltip>
        <template #default="{ row }">{{ row.orderBillNo || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('stockQty')" label="需入库 / 非入库" min-width="150" align="right">
        <template #default="{ row }">
          <div class="text-xs leading-5">
            <span class="text-blue-600">入库 {{ formatQty(row.stockQty) }}</span>
            <span class="mx-1 text-gray-300">/</span>
            <span class="text-gray-600">非入库 {{ formatQty(row.nonStockQty) }}</span>
          </div>
          <div v-if="Number(row.remainStockQty || 0) > 0 && row.docStatus === 'approved'" class="text-[11px] text-amber-600">
            待入库 {{ formatQty(row.remainStockQty) }}
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('receiveDeptName')" label="领用部门/人" min-width="130" show-overflow-tooltip>
        <template #default="{ row }">
          {{ [row.receiveDeptName, row.receiverName].filter(Boolean).join(' / ') || '-' }}
        </template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('totalAmountWithTax')" label="含税总额" width="120" align="right">
        <template #default="{ row }">{{ formatMoney(row.totalAmountWithTax) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" label="状态" width="105" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" effect="light">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row, 'view')">详情</el-button>
            <el-button
              v-if="rowActionsOf(row).primary"
              link
              :type="rowActionsOf(row).primary!.type || 'primary'"
              @click="triggerRowAction(row, rowActionsOf(row).primary!.key)"
            >
              {{ rowActionsOf(row).primary!.label }}
            </el-button>
            <el-button
              v-if="rowActionsOf(row).inlineExtra"
              link
              :type="rowActionsOf(row).inlineExtra!.type || 'primary'"
              @click="triggerRowAction(row, rowActionsOf(row).inlineExtra!.key)"
            >
              {{ rowActionsOf(row).inlineExtra!.label }}
            </el-button>
            <el-dropdown
              v-if="rowActionsOf(row).more.length"
              trigger="click"
              @command="(cmd: RowActionKey) => triggerRowAction(row, cmd)"
            >
              <el-button link type="primary">
                更多<el-icon class="el-icon--right"><ArrowDown /></el-icon>
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item
                    v-for="item in rowActionsOf(row).more"
                    :key="item.key"
                    :command="item.key"
                    :divided="item.divided"
                    :style="item.danger ? { color: 'var(--el-color-danger)' } : undefined"
                  >
                    {{ item.label }}
                  </el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <!-- 下推采购入库弹窗 -->
      <el-dialog v-model="pushDialogVisible" title="下推采购入库单" width="460px" destroy-on-close>
        <el-form :model="pushForm" label-width="92px" size="small">
          <el-form-item label="来源收料单">
            <span class="font-mono text-sm">{{ pushSourceRow?.billNo }}</span>
            <span class="ml-2 text-xs text-amber-600">待入库 {{ formatQty(pushSourceRow?.remainStockQty) }}</span>
          </el-form-item>
          <el-form-item label="入库仓库" required>
            <el-select v-model="pushForm.warehouseId" filterable placeholder="请选择入库仓库" style="width: 100%">
              <el-option v-for="w in warehouses" :key="w.id" :label="`${w.whCode} ${w.whName}`" :value="w.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="入库日期">
            <el-date-picker v-model="pushForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="备注">
            <el-input v-model="pushForm.remark" placeholder="可选备注" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="pushDialogVisible = false">取消</el-button>
          <el-button type="primary" :loading="pushingReceipt" @click="confirmPushReceipt">生成入库单草稿</el-button>
        </template>
      </el-dialog>

      <DocTraceDrawer v-model="traceVisible" bill-type="pur_receive" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
