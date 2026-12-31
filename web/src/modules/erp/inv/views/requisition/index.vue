<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Guide, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  DocProgressCell,
  DocTraceDrawer,
  ERP_FIELD_PERMS,
  ListPageLayout,
  PageTour,
  sortNumeric,
  TableRowActions,
  toRfc3339Date,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  usePageTour,
  type ColumnDef,
  type TableRowActionItem,
} from '@/erp-kit'
import { buildRequisitionListTourSteps, INV_REQUISITION_LIST_TOUR_KEY } from './tour'
import { useBillNoQuery } from '../../../composables/useBillNoQuery'
import {
  closeInvRequisition,
  deleteInvRequisition,
  formatDate,
  formatMoney,
  formatQty,
  getInvOptions,
  getInvRequisition,
  getInvRequisitionOptions,
  INV_REQUISITION_PURPOSE_OPTIONS,
  listInvRequisitions,
  pushInvRequisitionToOtherOut,
  reopenInvRequisition,
  submitInvRequisition,
  todayStr,
  toNumber,
  unauditInvRequisition,
  type InvReqDeptOption,
  type InvReqWarehouseOption,
  type InvRequisition,
  type InvWarehouseOption,
} from '@/modules/erp/inv/api'

const router = useRouter()
const { t } = useI18n()
const { canViewInvCost } = useFieldPerm()

const depts = ref<InvReqDeptOption[]>([])
const warehouses = ref<InvReqWarehouseOption[]>([])
const pushWarehouses = ref<InvWarehouseOption[]>([])
const deptsLoaded = ref(false)
const warehousesLoaded = ref(false)

async function ensureDepts() {
  if (deptsLoaded.value) return
  const opt = await getInvRequisitionOptions({ include: ['depts'] }).catch(() => ({ depts: [] }))
  depts.value = opt.depts || []
  deptsLoaded.value = true
}

async function ensureWarehouses() {
  if (warehousesLoaded.value) return
  const opt = await getInvRequisitionOptions({ include: ['warehouses'] }).catch(() => ({ warehouses: [] }))
  warehouses.value = opt.warehouses || []
  warehousesLoaded.value = true
}

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  InvRequisition,
  {
    billNo: string
    deptId: string
    applicantKeyword: string
    warehouseId: string
    purposeCode: string
    status: string
  }
>(listInvRequisitions, {
  billNo: '',
  deptId: '',
  applicantKeyword: '',
  warehouseId: '',
  purposeCode: '',
  status: '',
})

const STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions({
    approved: t('inv.requisition.statusApproved'),
    in_progress: t('inv.requisition.statusInProgress'),
    done: t('inv.requisition.statusDone'),
  }),
)

const PURPOSE_MAP = computed(() => {
  const m = new Map<string, { label: string; tagType: 'primary' | 'info' | 'warning' | 'success' }>()
  for (const p of INV_REQUISITION_PURPOSE_OPTIONS) {
    m.set(p.value, { label: t(p.labelKey), tagType: p.tagType })
  }
  return m
})

function purposeMeta(code?: string) {
  return PURPOSE_MAP.value.get(code || 'dept_consume') || { label: code || '-', tagType: 'info' as const }
}

function canPush(row?: InvRequisition | null): boolean {
  return Boolean(
    row &&
      (row.status === 'approved' || row.status === 'in_progress') &&
      !row.closed &&
      toNumber(row.remainQty) > 0,
  )
}

function canClose(row?: InvRequisition | null): boolean {
  return Boolean(row && (row.status === 'approved' || row.status === 'in_progress') && !row.closed)
}

function openCreate() {
  void router.push('/inv/requisition/edit')
}

function openDetail(row: InvRequisition, readonly: boolean) {
  void router.push({
    path: '/inv/requisition/edit',
    query: readonly ? { id: row.id, mode: 'view' } : { id: row.id },
  })
}

async function handleSubmit(row: InvRequisition) {
  await ElMessageBox.confirm(
    t('inv.requisition.submitConfirm', { billNo: row.billNo }),
    t('inv.requisition.submitConfirmTitle'),
    { type: 'warning' },
  )
  const res = await submitInvRequisition(row.id)
  ElMessage.success(t(res.docStatus === 'pending' ? 'inv.requisition.submitPending' : 'inv.requisition.submitAutoApproved'))
  await load()
}

async function handleUnaudit(row: InvRequisition) {
  await ElMessageBox.confirm(
    t('inv.requisition.unauditConfirm', { billNo: row.billNo }),
    t('inv.requisition.unauditConfirmTitle'),
    { type: 'warning' },
  )
  await unauditInvRequisition(row.id)
  ElMessage.success(t('inv.requisition.unauditSuccess'))
  await load()
}

async function handleClose(row: InvRequisition) {
  const { value } = await ElMessageBox.prompt(
    t('inv.requisition.closeConfirm'),
    t('inv.requisition.closeConfirmTitle'),
    {
      inputPlaceholder: t('inv.requisition.closeReasonPlaceholder'),
      type: 'warning',
    },
  )
  await closeInvRequisition(row.id, { reason: value || '' })
  ElMessage.success(t('inv.requisition.closedSuccess'))
  await load()
}

async function handleReopen(row: InvRequisition) {
  await ElMessageBox.confirm(
    t('inv.requisition.reopenConfirm', { billNo: row.billNo }),
    t('inv.requisition.reopenConfirmTitle'),
    { type: 'warning' },
  )
  await reopenInvRequisition(row.id)
  ElMessage.success(t('inv.requisition.reopenedSuccess'))
  await load()
}

async function handleDelete(row: InvRequisition) {
  await ElMessageBox.confirm(
    t('inv.requisition.deleteConfirm', { billNo: row.billNo }),
    t('inv.requisition.deleteConfirmTitle'),
    { type: 'warning' },
  )
  await deleteInvRequisition(row.id)
  ElMessage.success(t('inv.requisition.deleteSuccess'))
  await load()
}

// ==================== 下推其他出库单（发料） ====================
interface PushLineRow {
  srcLineId: string
  lineNo: number
  itemCode: string
  itemName: string
  unitName: string
  remainQty: number
  qty: string
}

const pushVisible = ref(false)
const pushing = ref(false)
const pushTargetRow = ref<InvRequisition | null>(null)
const pushForm = reactive({
  warehouseId: '',
  billDate: todayStr(),
  remark: '',
  lines: [] as PushLineRow[],
})

async function openPushDialog(row: InvRequisition) {
  pushTargetRow.value = row
  const [detail, invOpt] = await Promise.all([
    getInvRequisition(row.id),
    getInvOptions({ include: ['warehouses'] }).catch(() => ({ warehouses: [] })),
  ])
  pushWarehouses.value = invOpt.warehouses || []
  const preferredWh = detail.warehouseId && pushWarehouses.value.some((w) => w.id === detail.warehouseId)
    ? detail.warehouseId
    : pushWarehouses.value[0]?.id || ''
  pushForm.warehouseId = preferredWh
  pushForm.billDate = todayStr()
  pushForm.remark = t('inv.requisition.pushRemarkDefault', { billNo: detail.billNo })
  pushForm.lines = (detail.items || [])
    .filter((it) => !it.closed && toNumber(it.remainQty) > 0)
    .map((it) => ({
      srcLineId: it.id || '',
      lineNo: it.lineNo || 0,
      itemCode: it.itemCode || '',
      itemName: it.itemName || '',
      unitName: it.unitName || '',
      remainQty: toNumber(it.remainQty),
      qty: String(toNumber(it.remainQty)),
    }))
  pushVisible.value = true
}

async function handlePushConfirm() {
  if (!pushTargetRow.value) return
  if (!pushForm.warehouseId) {
    ElMessage.warning(t('inv.requisition.pushWarehouseRequired'))
    return
  }
  const chosen = pushForm.lines
    .filter((l) => toNumber(l.qty) > 0)
    .map((l) => ({ srcLineId: l.srcLineId, qty: String(l.qty) }))
  if (!chosen.length) {
    ElMessage.warning(t('inv.requisition.pushNoLineSelected'))
    return
  }
  pushing.value = true
  try {
    const outDoc = await pushInvRequisitionToOtherOut(pushTargetRow.value.id, {
      warehouseId: pushForm.warehouseId,
      billDate: toRfc3339Date(pushForm.billDate) || undefined,
      remark: pushForm.remark,
      lines: chosen,
    })
    pushVisible.value = false
    await load()
    ElMessage.success(t('inv.requisition.pushSuccess', { billNo: outDoc?.billNo || '' }))
    void router.push(outDoc?.id ? { path: '/inv/other-out/edit', query: { id: outDoc.id } } : { path: '/inv/other-out' })
  } finally {
    pushing.value = false
  }
}

// ==================== 全链路追溯 ====================
const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: InvRequisition) {
  traceBillId.value = row.id
  traceVisible.value = true
}

function getCompactRowActions(row: InvRequisition): {
  primary: TableRowActionItem | null
  more: TableRowActionItem[]
} {
  const isEditable = (row.status === 'draft' || row.status === 'rejected') && !row.closed
  const canTrace = hasPerm('bill:trace:view')
  const traceItem: TableRowActionItem | null = canTrace
    ? { key: 'trace', label: t('inv.requisition.btnTrace') }
    : null

  if (isEditable) {
    const canSubmit = hasPerm('inv:requisition:submit')
    const canEdit = hasPerm('inv:requisition:edit')
    const canDelete = hasPerm('inv:requisition:remove')
    const primary: TableRowActionItem | null = canSubmit
      ? { key: 'submit', label: t('inv.requisition.btnSubmit'), type: 'primary' }
      : canEdit
        ? { key: 'edit', label: t('inv.requisition.btnEdit'), type: 'primary' }
        : traceItem
    const more: TableRowActionItem[] = []
    if (canSubmit && canEdit) {
      more.push({ key: 'edit', label: t('inv.requisition.btnEdit') })
    }
    if (traceItem && primary?.key !== 'trace') {
      more.push(traceItem)
    }
    if (canDelete) {
      more.push({ key: 'delete', label: t('inv.requisition.btnDelete'), danger: true, divided: more.length > 0 })
    }
    return { primary, more }
  }

  if (row.status === 'closed') {
    const canReopen = hasPerm('inv:requisition:reopen')
    return {
      primary: canReopen ? { key: 'reopen', label: t('inv.requisition.btnReopen') } : traceItem,
      more: canReopen && traceItem ? [traceItem] : [],
    }
  }

  if (row.status === 'approved' || row.status === 'in_progress') {
    const canPushRow = canPush(row) && hasPerm('inv:requisition:push')
    const canUnauditRow =
      row.status === 'approved' &&
      (row.execStatus || 'none') === 'none' &&
      Number(row.linkedQty || 0) <= 0 &&
      hasPerm('inv:requisition:unaudit')
    const canCloseRow = canClose(row) && hasPerm('inv:requisition:close')

    const primary: TableRowActionItem | null = canPushRow
      ? { key: 'push', label: t('inv.requisition.btnPushOut'), type: 'primary' }
      : traceItem
    const more: TableRowActionItem[] = []
    if (traceItem && primary?.key !== 'trace') {
      more.push(traceItem)
    }
    if (canUnauditRow) {
      more.push({ key: 'unaudit', label: t('inv.requisition.btnUnaudit'), divided: more.length > 0 })
    }
    if (canCloseRow) {
      more.push({ key: 'close', label: t('inv.requisition.btnClose') })
    }
    return { primary, more }
  }

  return {
    primary: traceItem,
    more: [],
  }
}

function handleRowAction(row: InvRequisition, key: string) {
  switch (key) {
    case 'view':
      openDetail(row, true)
      break
    case 'edit':
      openDetail(row, false)
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'push':
      void openPushDialog(row)
      break
    case 'unaudit':
      void handleUnaudit(row)
      break
    case 'close':
      void handleClose(row)
      break
    case 'reopen':
      void handleReopen(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

useBillNoQuery(query, search)

const allListColumns: ColumnDef[] = [
  { key: 'billNo', get label() { return t('inv.requisition.colBillNo') }, locked: true },
  { key: 'billDate', get label() { return t('inv.requisition.colBillDate') } },
  { key: 'purposeCode', get label() { return t('inv.requisition.colPurpose') } },
  { key: 'applicantName', get label() { return t('inv.requisition.colApplicant') } },
  { key: 'deptName', get label() { return t('inv.requisition.colDept') } },
  { key: 'whName', get label() { return t('inv.requisition.colWarehouse') } },
  { key: 'requiredDate', get label() { return t('inv.requisition.colRequiredDate') } },
  { key: 'totalQty', get label() { return t('inv.requisition.colTotalQty') } },
  { key: 'progress', get label() { return t('inv.requisition.colProgress') } },
  { key: 'estAmount', get label() { return t('inv.requisition.colEstAmount') }, perm: ERP_FIELD_PERMS.INV_COST },
  { key: 'status', get label() { return t('inv.requisition.colStatus') }, locked: true },
  { key: 'remark', get label() { return t('inv.requisition.colRemark') }, defaultVisible: false },
]

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('inv_requisition_list_v1', allListColumns)

const listTour = usePageTour({
  key: INV_REQUISITION_LIST_TOUR_KEY,
  version: 1,
  autoStart: false,
  steps: () => buildRequisitionListTourSteps(t),
})

onMounted(async () => {
  await load()
})

onActivated(() => {
  void load()
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="visibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="columns"
    :total="total"
    @refresh="load"
    @page-change="load"
    @reset-columns="resetColumns"
  >
    <template #search>
      <el-form data-tour="req-list-search" :inline="true" :model="query" @submit.prevent="search">
        <el-form-item>
          <el-input
            v-model="query.billNo"
            :placeholder="t('inv.requisition.billNoPlaceholder')"
            clearable
            style="width: 170px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item>
          <el-input
            v-model="query.applicantKeyword"
            :placeholder="t('inv.requisition.applicantPlaceholder')"
            clearable
            style="width: 150px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item>
          <el-select
            v-model="query.purposeCode"
            :placeholder="t('inv.requisition.purposePlaceholder')"
            clearable
            style="width: 130px"
          >
            <el-option
              v-for="p in INV_REQUISITION_PURPOSE_OPTIONS"
              :key="p.value"
              :label="t(p.labelKey)"
              :value="p.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-select
            v-model="query.deptId"
            :placeholder="t('inv.requisition.deptPlaceholder')"
            clearable
            filterable
            style="width: 140px"
            @visible-change="(v: boolean) => v && ensureDepts()"
          >
            <el-option v-for="d in depts" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-select
            v-model="query.warehouseId"
            :placeholder="t('inv.requisition.warehousePlaceholder')"
            clearable
            filterable
            style="width: 150px"
            @visible-change="(v: boolean) => v && ensureWarehouses()"
          >
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-select
            v-model="query.status"
            :placeholder="t('inv.requisition.statusPlaceholder')"
            clearable
            style="width: 130px"
          >
            <el-option v-for="o in STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button data-tour="req-list-create" v-perm="'inv:requisition:add'" type="primary" :icon="Plus" @click="openCreate">
        {{ t('inv.requisition.createBtn') }}
      </el-button>
    </template>

    <template #tools>
      <el-tooltip :content="t('inv.requisition.tourBtnTip')" placement="top">
        <el-button circle size="small" :icon="Guide" @click="listTour.start()" />
      </el-tooltip>
    </template>

    <el-table data-tour="req-list-table" v-loading="loading" :data="list" height="100%" border stripe style="width: 100%">
      <el-table-column v-if="isVisible('billNo')" prop="billNo" sortable :label="t('inv.requisition.colBillNo')" min-width="165">
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetail(row, true)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>

      <el-table-column v-if="isVisible('billDate')" prop="billDate" sortable :label="t('inv.requisition.colBillDate')" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>

      <el-table-column v-if="isVisible('purposeCode')" prop="purposeCode" sortable :label="t('inv.requisition.colPurpose')" width="110">
        <template #default="{ row }">
          <el-tag size="small" effect="light" :type="purposeMeta(row.purposeCode).tagType">
            {{ purposeMeta(row.purposeCode).label }}
          </el-tag>
        </template>
      </el-table-column>

      <el-table-column v-if="isVisible('applicantName')" prop="applicantName" sortable :label="t('inv.requisition.colApplicant')" width="110">
        <template #default="{ row }">{{ row.applicantName || '-' }}</template>
      </el-table-column>

      <el-table-column v-if="isVisible('deptName')" prop="deptName" sortable :label="t('inv.requisition.colDept')" min-width="120" show-overflow-tooltip>
        <template #default="{ row }">{{ row.deptName || '-' }}</template>
      </el-table-column>

      <el-table-column v-if="isVisible('whName')" prop="whName" sortable :label="t('inv.requisition.colWarehouse')" min-width="130" show-overflow-tooltip>
        <template #default="{ row }">{{ row.whName || t('inv.requisition.warehouseAny') }}</template>
      </el-table-column>

      <el-table-column v-if="isVisible('requiredDate')" prop="requiredDate" sortable :label="t('inv.requisition.colRequiredDate')" width="115">
        <template #default="{ row }">{{ row.requiredDate ? formatDate(row.requiredDate) : '-' }}</template>
      </el-table-column>

      <el-table-column v-if="isVisible('totalQty')" prop="totalQty" sortable :sort-method="sortNumeric('totalQty')" :label="t('inv.requisition.colTotalQty')" width="100" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>

      <el-table-column v-if="isVisible('progress')" :label="t('inv.requisition.colProgress')" width="150">
        <template #default="{ row }">
          <DocProgressCell :current="toNumber(row.executedQty)" :total="toNumber(row.totalQty)" />
        </template>
      </el-table-column>

      <el-table-column
        v-if="canViewInvCost && isVisible('estAmount')"
        prop="estAmount"
        sortable
        :sort-method="sortNumeric('estAmount')"
        :label="t('inv.requisition.colEstAmount')"
        width="120"
        align="right"
      >
        <template #default="{ row }">{{ formatMoney(row.estAmount) }}</template>
      </el-table-column>

      <el-table-column v-if="isVisible('status')" prop="status" sortable :label="t('inv.requisition.colStatus')" width="105" align="center">
        <template #default="{ row }">
          <el-tag
            size="small"
            :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType"
          >
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>

      <el-table-column v-if="isVisible('remark')" prop="remark" :label="t('inv.requisition.colRemark')" min-width="160" show-overflow-tooltip />

      <el-table-column :label="t('inv.requisition.colAction')" width="135" fixed="right" align="center">
        <template #default="{ row }">
          <TableRowActions
            biz-type="inv.requisition"
            :biz-id="row.id"
            :primary="getCompactRowActions(row).primary"
            :more="getCompactRowActions(row).more"
            @action="(key) => handleRowAction(row, key)"
            @detail="openDetail(row, true)"
          />
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <!-- 下推其他出库单弹窗 -->
      <el-dialog v-model="pushVisible" :title="t('inv.requisition.pushDialogTitle')" width="720px" destroy-on-close>
      <el-form label-width="96px">
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item :label="t('inv.requisition.pushWarehouse')" required>
              <el-select
                v-model="pushForm.warehouseId"
                :placeholder="t('inv.requisition.pushWarehousePlaceholder')"
                filterable
                style="width: 100%"
              >
                <el-option v-for="w in pushWarehouses" :key="w.id" :label="`${w.whCode} · ${w.whName}`" :value="w.id" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item :label="t('inv.requisition.pushBillDate')">
              <el-date-picker
                v-model="pushForm.billDate"
                type="date"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item :label="t('inv.requisition.pushRemark')">
          <el-input v-model="pushForm.remark" />
        </el-form-item>
      </el-form>

      <div style="margin: 4px 0 8px; color: var(--el-text-color-secondary); font-size: 12px">
        {{ t('inv.requisition.pushLinesTip') }}
      </div>

      <el-table :data="pushForm.lines" border size="small" max-height="280">
        <el-table-column prop="lineNo" label="#" width="48" align="center" />
        <el-table-column prop="itemCode" :label="t('inv.requisition.colItem')" min-width="180">
          <template #default="{ row }">{{ row.itemCode }} · {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column prop="unitName" :label="t('inv.requisition.colUnit')" width="70" align="center" />
        <el-table-column prop="remainQty" :label="t('inv.requisition.pushColRemain')" width="95" align="right">
          <template #default="{ row }">{{ formatQty(row.remainQty) }}</template>
        </el-table-column>
        <el-table-column :label="t('inv.requisition.pushColThisQty')" width="140">
          <template #default="{ row }">
            <el-input-number
              v-model="row.qty"
              :min="0"
              :max="row.remainQty"
              :precision="4"
              :controls="false"
              size="small"
              style="width: 100%"
            />
          </template>
        </el-table-column>
      </el-table>

      <template #footer>
        <el-button @click="pushVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="pushing" @click="handlePushConfirm">
          {{ t('inv.requisition.btnPushOut') }}
        </el-button>
      </template>
    </el-dialog>

      <!-- 全链路追溯抽屉 -->
      <DocTraceDrawer
        v-model="traceVisible"
        bill-type="inv_requisition"
        :bill-id="traceBillId"
      />

      <!-- 领用申请列表业务漫游引导 -->
      <PageTour
        v-model="listTour.open.value"
        :steps="listTour.resolvedSteps.value"
        @finish="listTour.handleFinish"
        @close="listTour.handleClose"
      />
    </template>
  </ListPageLayout>
</template>
