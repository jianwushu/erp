<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  DocColumnSelector,
  DocFormDrawer,
  DocTraceDrawer,
  ListPageLayout,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
  type DocTotalItem,
} from '@/erp-kit'
import BatchSerialInput from '../../../components/BatchSerialInput.vue'
import { useBillNoQuery } from '../../../components/useBillNoQuery'
import {
  formatLocationLabel,
  normalizeLocationId,
  toPayloadLocationId,
} from '../../../components/useWarehouseLocations'
import {
  auditMfgPick,
  createMfgPick,
  deleteMfgPick,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getMfgPick,
  listMfgOrders,
  listMfgOrgOptions,
  listMfgPicks,
  metaOf,
  PICK_TYPE_OPTIONS,
  pushReceiptFromPick,
  pushReturnFromPick,
  suggestKitPick,
  toSerialList,
  todayStr,
  unauditMfgPick,
  updateMfgPick,
  type MfgLocationOption,
  type MfgOrderView,
  type MfgPickView,
  type MfgWarehouseOption,
} from '../../api'

const router = useRouter()
const { canViewInvCost } = useFieldPerm()

const orders = ref<MfgOrderView[]>([])
const warehouses = ref<MfgWarehouseOption[]>([])
const locations = ref<MfgLocationOption[]>([])
const warehouseMap = computed(() => new Map(warehouses.value.map((w) => [w.id, w])))
const locationMap = computed(() => new Map(locations.value.map((l) => [l.id, l])))
function isLocationEnabled(warehouseId?: string | null): boolean {
  return !!warehouseId && !!warehouseMap.value.get(warehouseId)?.enableLocation
}
function getWarehouseLocations(warehouseId?: string | null, _activeOnly = true): MfgLocationOption[] {
  if (!warehouseId) return []
  return locations.value.filter((l) => l.warehouseId === warehouseId)
}
function formatLocation(locationId?: string | null, locCode?: string, locName?: string): string {
  if (locCode && locName) return `${locCode} ${locName}`
  if (locCode || locName) return locCode || locName || '-'
  const id = normalizeLocationId(locationId)
  if (!id) return '-'
  const found = locationMap.value.get(id)
  return found ? formatLocationLabel(found) : id.slice(0, 8)
}

const anyLineLocEnabled = computed(
  () => drawerMode.value === 'view' || form.items.some((r) => isLocationEnabled(r.warehouseId)),
)

function handleRowWhChange(row: PickFormLine) {
  const validIds = new Set(getWarehouseLocations(row.warehouseId, false).map((l) => l.id))
  if (row.locationId && !validIds.has(row.locationId)) {
    row.locationId = ''
  }
}

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } = useTable<MfgPickView>(
  listMfgPicks,
  { billNo: '', docStatus: '' },
)

async function loadRefs() {
  const [oRes, orgRes] = await Promise.all([
    listMfgOrders({ page: 1, pageSize: 200 }),
    listMfgOrgOptions().catch(() => ({ users: [], depts: [], items: [], warehouses: [], locations: [] })),
  ])
  orders.value = oRes.list || []
  warehouses.value = orgRes?.warehouses || []
  locations.value = orgRes?.locations || []
}

useBillNoQuery(query, search)

onMounted(() => {
  loadRefs()
  refresh()
})

// ==================== 明细列筛选配置 ====================

const {
  columns: lineColumns,
  presets: linePresets,
  visibleKeys: lineVisibleKeys,
  activePresetKey: lineActivePreset,
  isVisible: isColVisible,
  applyPreset: applyLinePreset,
  resetColumns: resetLineColumns,
} = useColumnConfig(
  'mfg_pick_lines',
  [
    { key: 'item', label: '子件物料', group: '核心字段', locked: true },
    { key: 'qty', label: '本次领料量', group: '核心字段', locked: true },
    { key: 'requiredQty', label: '应领 / 已领', group: '需求与执行', defaultVisible: true },
    { key: 'warehouse', label: '发料仓库', group: '仓储与追溯', defaultVisible: true },
    { key: 'batchNo', label: '批次号', group: '仓储与追溯', defaultVisible: true },
    { key: 'serialNos', label: '序列号', group: '仓储与追溯', defaultVisible: true },
    { key: 'overQty', label: '超领量', group: '需求与执行', defaultVisible: false },
    { key: 'costUnitPrice', label: '成本单价', group: '成本核算', defaultVisible: true },
    { key: 'costAmount', label: '成本金额', group: '成本核算', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'qty', 'warehouse', 'batchNo', 'serialNos'] },
    { key: 'cost', label: '成本核算', keys: ['item', 'qty', 'costUnitPrice', 'costAmount'] },
  ],
)

// ==================== 6 段式抽屉状态 ====================

interface PickFormLine {
  orderBomId?: string
  itemId: string
  itemCode: string
  itemName: string
  spec?: string
  trackMode: string
  unitId: string
  requiredQty?: string | number
  issuedQty?: string | number
  qty: string
  warehouseId: string
  locationId?: string
  batchNo: string
  serialNos: string[]
  serialPoolId: string | null
  serialCount: number
  serialPreview: string[]
  overQty?: string | number
  costUnitPrice?: string
  costAmount?: string
  remark: string
}

const drawerVisible = ref(false)
const drawerLoading = ref(false)
const drawerMode = ref<'create' | 'edit' | 'view'>('create')
const saving = ref(false)
const editingId = ref('')
const currentDoc = ref<MfgPickView | null>(null)

const form = reactive({
  billDate: todayStr(),
  orderId: '',
  warehouseId: '',
  kitQty: 1,
  overReason: '',
  remark: '',
  items: [] as PickFormLine[],
})


const orderOptions = computed(() =>
  drawerMode.value === 'create'
    ? orders.value.filter((o) => o.docStatus === 'approved' && !o.closed && o.mfgStatus !== 'planned')
    : orders.value,
)

const execMeta = computed(() => {
  if (!currentDoc.value) return { label: '', tagType: 'info' as const }
  if (currentDoc.value.isOverPick) return { label: '超领', tagType: 'danger' as const }
  const m = metaOf(PICK_TYPE_OPTIONS, currentDoc.value.pickType)
  return { label: m.label, tagType: m.tagType || ('info' as const) }
})

const sourceRef = computed(() => {
  const billNo = currentDoc.value?.orderBillNo
  if (!billNo) return null
  return {
    label: '生产订单',
    billNo,
    onClick: () => {
      drawerVisible.value = false
      router.push({ path: '/mfg/order', query: { billNo } })
    },
  }
})

function warehouseNameOf(id?: string): string {
  if (!id) return '-'
  return warehouses.value.find((w) => w.id === id)?.whName || '-'
}

function openCreate() {
  drawerMode.value = 'create'
  editingId.value = ''
  currentDoc.value = null
  Object.assign(form, {
    billDate: todayStr(),
    orderId: '',
    warehouseId: warehouses.value[0]?.id || '',
    kitQty: 1,
    overReason: '',
    remark: '',
    items: [],
  })
  drawerVisible.value = true
}

async function openDetail(row: MfgPickView, mode: 'edit' | 'view') {
  drawerMode.value = mode
  editingId.value = row.id
  drawerVisible.value = true
  drawerLoading.value = true
  try {
    const detail = await getMfgPick(row.id)
    currentDoc.value = detail
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      orderId: detail.orderId,
      warehouseId: detail.warehouseId || '',
      kitQty: Number(detail.kitQty || 1),
      overReason: detail.overReason || '',
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        orderBomId: it.orderBomId,
        itemId: it.itemId,
        itemCode: it.itemCode || '',
        itemName: it.itemName || '',
        spec: it.spec || '',
        trackMode: it.trackMode || '',
        unitId: it.unitId || '',
        qty: String(it.qty ?? '0'),
        warehouseId: it.warehouseId || detail.warehouseId || '',
        locationId: normalizeLocationId(it.locationId),
        batchNo: it.batchNo || '',
        serialNos: toSerialList(it.serialNos),
        serialPoolId: it.serialPoolId || null,
        serialCount: Number(it.serialCount ?? toSerialList(it.serialNos).length),
        serialPreview: it.serialPreview || toSerialList(it.serialNos).slice(0, 3),
        overQty: it.overQty,
        costUnitPrice: it.costUnitPrice,
        costAmount: it.costAmount,
        remark: it.remark || '',
      })),
    })
  } finally {
    drawerLoading.value = false
  }
}

async function reloadCurrentIfOpen(id: string) {
  if (drawerVisible.value && currentDoc.value?.id === id) {
    await openDetail(currentDoc.value, 'view')
  }
}

async function loadKitSuggest() {
  if (!form.orderId || drawerMode.value !== 'create') return
  const rows = await suggestKitPick(form.orderId, String(form.kitQty || 1))
  const defaultWh = form.warehouseId || warehouses.value[0]?.id || ''
  form.items = (rows || []).map((r) => ({
    orderBomId: r.orderBomId,
    itemId: r.itemId,
    itemCode: r.itemCode,
    itemName: r.itemName,
    spec: r.spec || '',
    trackMode: r.trackMode || '',
    unitId: r.unitId,
    requiredQty: r.requiredQty,
    issuedQty: r.issuedQty,
    qty: String(r.suggestQty ?? '0'),
    warehouseId: r.warehouseId || defaultWh,
    batchNo: '',
    serialNos: [],
    serialPoolId: null,
    serialCount: 0,
    serialPreview: [],
    remark: '',
  }))
}

function applyDefaultWh() {
  if (!form.warehouseId) return
  for (const it of form.items) {
    if (!it.warehouseId) it.warehouseId = form.warehouseId
  }
}

function splitRow(index: number) {
  const src = form.items[index]
  if (!src) return
  form.items.splice(index + 1, 0, {
    ...src,
    qty: '0',
    batchNo: '',
    serialNos: [],
    serialPoolId: null,
    serialCount: 0,
    serialPreview: [],
    locationId: undefined,
  })
}

function removeRow(index: number) {
  if (form.items.length <= 1) return
  form.items.splice(index, 1)
}

const totalQty = computed(() => form.items.reduce((acc, l) => acc + (Number(l.qty) || 0), 0))

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '领料总量', value: formatQty(totalQty.value) },
  ]
  if (canViewInvCost.value && currentDoc.value?.totalCostAmount != null) {
    arr.push({ label: '材料成本金额(未税)', value: `¥${formatMoney(currentDoc.value.totalCostAmount)}`, highlight: true })
  }
  return arr
})

async function handleSave() {
  if (!form.orderId) {
    ElMessage.warning('请选择生产订单')
    return
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请先按套数算料并填写领料数量')
    return
  }
  if (validLines.some((l) => !l.warehouseId)) {
    ElMessage.warning('请为每条明细选择发料仓库')
    return
  }
  for (let i = 0; i < validLines.length; i += 1) {
    const line = validLines[i]
    const qty = Number(line.qty)
    const serialCnt = line.serialPoolId ? Number(line.serialCount || 0) : (line.serialNos || []).length
    if (line.trackMode === 'batch' && !String(line.batchNo || '').trim()) {
      ElMessage.warning(`第 ${i + 1} 行物料为批次管理，请填写批次号`)
      return
    }
    if (line.trackMode === 'serial') {
      if (!serialCnt) {
        ElMessage.warning(`第 ${i + 1} 行物料为序列号管理，请录入序列号`)
        return
      }
      if (serialCnt !== qty) {
        ElMessage.warning(`第 ${i + 1} 行序列号数量（${serialCnt}）与领料量（${qty}）不一致`)
        return
      }
    } else if (serialCnt && serialCnt !== qty) {
      ElMessage.warning(`第 ${i + 1} 行序列号数量（${serialCnt}）与领料量（${qty}）不一致`)
      return
    }
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      orderId: form.orderId,
      warehouseId: form.warehouseId || undefined,
      pickType: 'kit',
      kitQty: String(form.kitQty || 1),
      overReason: form.overReason,
      remark: form.remark,
      items: validLines.map((l) => ({
        orderBomId: l.orderBomId || undefined,
        itemId: l.itemId,
        unitId: l.unitId || undefined,
        qty: l.qty,
        warehouseId: l.warehouseId,
        locationId: toPayloadLocationId(l.locationId),
        batchNo: (l.batchNo || '').trim(),
        serialPoolId: l.serialPoolId || null,
        serialNos: !l.serialPoolId ? (l.serialNos || []).join(',') : '',
        remark: l.remark || '',
      })),
    }
    if (drawerMode.value === 'create') {
      await createMfgPick(payload)
      ElMessage.success('生产领料单创建成功')
    } else {
      await updateMfgPick(editingId.value, payload)
      ElMessage.success('生产领料单已更新')
    }
    drawerVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: MfgPickView) {
  await ElMessageBox.confirm(
    `确认审核生产领料单「${row.billNo}」？审核将立即按发料仓扣减库存、核销工单预扣并累加材料成本。`,
    '审核过账确认',
  )
  await auditMfgPick(row.id)
  ElMessage.success('领料过账成功，已核销预扣并累加材料成本')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleUnaudit(row: MfgPickView) {
  await ElMessageBox.confirm(`确认反审核生产领料单「${row.billNo}」？将自动红字冲销库存流水与材料成本。`, '反审核确认', {
    type: 'warning',
  })
  await unauditMfgPick(row.id)
  ElMessage.success('已反审核冲销')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleDelete(row: MfgPickView) {
  await ElMessageBox.confirm(`确认删除生产领料单草稿「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteMfgPick(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentDoc.value?.id === row.id) {
    drawerVisible.value = false
  }
  refresh()
}

const canPushReturn = (row: MfgPickView) => row.docStatus === 'approved' && Number(row.remainReturnQty || 0) > 0
const canPushReceipt = (row: MfgPickView) => row.docStatus === 'approved' && Number(row.remainReceiptQty || 0) > 0
const canUnaudit = (row: MfgPickView) => row.docStatus === 'approved' && row.canUnaudit !== false

async function handlePushReturn(row: MfgPickView) {
  const res = await pushReturnFromPick(row.id)
  ElMessage.success(`已下推生产退料单 ${res.billNo}（草稿），请在「生产退料」中核对过账`)
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handlePushReceipt(row: MfgPickView) {
  const res = await pushReceiptFromPick(row.id)
  ElMessage.success(`已下推完工入库单 ${res.billNo}（草稿），请在「生产入库」中核对过账`)
  refresh()
  await reloadCurrentIfOpen(row.id)
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: MfgPickView) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '领料单号', locked: true },
  { key: 'billDate', label: '领料日期' },
  { key: 'orderBillNo', label: '生产单号' },
  { key: 'pickType', label: '领料类型' },
  { key: 'totalQty', label: '领料总量' },
  { key: 'totalCostAmount', label: '材料成本金额(未税)' },
  { key: 'docStatus', label: '状态' },
  { key: 'overReason', label: '超领原因/备注' },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => !(c.key === 'totalCostAmount' && !canViewInvCost.value)),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mfg.pick.list', allListColumns)

type RowActionKey = 'edit' | 'audit' | 'pushReturn' | 'pushReceipt' | 'unaudit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: MfgPickView): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('mfg:pick:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (row.docStatus === 'draft' && hasPerm('mfg:pick:audit')) {
    candidates.push({ key: 'audit', label: '审核过账', type: 'success' })
  }
  if (canPushReturn(row) && hasPerm('mfg:return:add')) {
    candidates.push({ key: 'pushReturn', label: '下推退料', type: 'warning' })
  }
  if (canPushReceipt(row) && hasPerm('mfg:receipt:add')) {
    candidates.push({ key: 'pushReceipt', label: '下推入库', type: 'success' })
  }
  if (canUnaudit(row) && hasPerm('mfg:pick:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('mfg:pick:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'audit', 'pushReturn', 'pushReceipt']
  const primaryIdx = candidates.findIndex((item) => primaryOrder.includes(item.key))
  const primary = primaryIdx >= 0 ? candidates.splice(primaryIdx, 1)[0] : null

  if (candidates.length === 1) {
    return { primary, inlineExtra: candidates[0], more: [] }
  }
  return { primary, inlineExtra: null, more: candidates }
}

const rowActionMap = computed(() => {
  const map = new Map<string, ReturnType<typeof getRowActionLayout>>()
  for (const r of rows.value) map.set(r.id, getRowActionLayout(r))
  return map
})

function rowActionsOf(row: MfgPickView) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: MfgPickView, key: RowActionKey) {
  switch (key) {
    case 'edit':
      void openDetail(row, 'edit')
      break
    case 'audit':
      void handleAudit(row)
      break
    case 'pushReturn':
      void handlePushReturn(row)
      break
    case 'pushReceipt':
      void handlePushReceipt(row)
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

function handleMoreCommand(row: MfgPickView, cmd: string | number | Record<string, unknown>) {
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
        <el-form-item label="领料单号">
          <el-input v-model="query.billNo" placeholder="MPK 单号 / 生产单号" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.docStatus" placeholder="全部" clearable style="width: 120px">
            <el-option v-for="o in DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mfg:pick:add'" type="primary" :icon="Plus" @click="openCreate">新建生产领料</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="领料单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="领料日期" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('orderBillNo')" prop="orderBillNo" label="生产单号" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('pickType')" label="领料类型" width="105" align="center">
        <template #default="{ row }">
          <el-tag :type="row.isOverPick ? 'danger' : metaOf(PICK_TYPE_OPTIONS, row.pickType).tagType" size="small">
            {{ row.isOverPick ? '超领' : metaOf(PICK_TYPE_OPTIONS, row.pickType).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" label="领料总量" width="105" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('totalCostAmount')" label="材料成本金额(未税)" width="125" align="right">
        <template #default="{ row }">¥{{ formatMoney(row.totalCostAmount) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('overReason')" label="超领原因/备注" min-width="170" show-overflow-tooltip>
        <template #default="{ row }">{{ row.overReason || row.remark || '-' }}</template>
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
      <!-- 6 段式生产领料单表单抽屉 -->
      <DocFormDrawer
        v-model="drawerVisible"
        title="生产领料单"
        :mode="drawerMode"
        :loading="drawerLoading"
        bill-type="mfg_pick"
        :bill-id="currentDoc?.id || ''"
        :bill-no="currentDoc?.billNo || ''"
        :doc-status="currentDoc?.docStatus || ''"
        :exec-label="execMeta.label"
        :exec-tag-type="execMeta.tagType"
        detail-tab-label="领料明细"
        :totals="totalBarItems"
        :audit-doc="currentDoc"
        :source-ref="sourceRef"
        size="92%"
      >
        <template #toolbar>
          <template v-if="drawerMode !== 'view'">
            <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
            <el-button size="small" @click="drawerVisible = false">取消</el-button>
          </template>
          <template v-else-if="currentDoc">
            <el-button
              v-if="currentDoc.docStatus === 'draft' || currentDoc.docStatus === 'rejected'"
              v-perm="'mfg:pick:edit'"
              size="small"
              type="primary"
              plain
              @click="drawerMode = 'edit'"
            >
              编辑
            </el-button>
            <el-button
              v-if="currentDoc.docStatus === 'draft'"
              v-perm="'mfg:pick:audit'"
              size="small"
              type="success"
              @click="handleAudit(currentDoc)"
            >
              审核过账
            </el-button>
            <el-button
              v-if="canPushReturn(currentDoc)"
              v-perm="'mfg:return:add'"
              size="small"
              type="warning"
              plain
              @click="handlePushReturn(currentDoc)"
            >
              下推退料
            </el-button>
            <el-button
              v-if="canPushReceipt(currentDoc)"
              v-perm="'mfg:receipt:add'"
              size="small"
              type="primary"
              @click="handlePushReceipt(currentDoc)"
            >
              下推入库
            </el-button>
            <el-button
              v-if="canUnaudit(currentDoc)"
              v-perm="'mfg:pick:unaudit'"
              size="small"
              type="warning"
              plain
              @click="handleUnaudit(currentDoc)"
            >
              反审核
            </el-button>
            <el-button
              v-if="currentDoc.docStatus === 'draft'"
              v-perm="'mfg:pick:remove'"
              size="small"
              type="danger"
              plain
              @click="handleDelete(currentDoc)"
            >
              删除
            </el-button>
          </template>
        </template>

        <template #header>
          <el-form :model="form" label-width="84px" size="small" :disabled="drawerMode === 'view'">
            <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
              <el-form-item label="生产订单" required>
                <el-select
                  v-model="form.orderId"
                  filterable
                  placeholder="选择已下达生产订单"
                  style="width: 100%"
                  :disabled="drawerMode !== 'create'"
                  @change="loadKitSuggest"
                >
                  <el-option
                    v-for="o in orderOptions"
                    :key="o.id"
                    :label="`${o.billNo} - ${o.itemName || ''} (${o.planQty})`"
                    :value="o.id"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="默认发料仓">
                <el-select v-model="form.warehouseId" placeholder="选择发料仓库" style="width: 100%" @change="applyDefaultWh">
                  <el-option v-for="w in warehouses" :key="w.id" :label="`${w.whCode} ${w.whName}`" :value="w.id" />
                </el-select>
              </el-form-item>
              <el-form-item label="配套套数">
                <div class="flex w-full items-center gap-2">
                  <el-input-number v-model="form.kitQty" :min="1" :disabled="drawerMode === 'view'" style="flex: 1" />
                  <el-button
                    v-if="drawerMode === 'create'"
                    size="small"
                    type="primary"
                    plain
                    :disabled="!form.orderId"
                    @click="loadKitSuggest"
                  >
                    按套数算料
                  </el-button>
                </div>
              </el-form-item>
              <el-form-item label="业务日期">
                <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
              </el-form-item>
              <el-form-item label="超领原因" class="md:col-span-2">
                <el-input v-model="form.overReason" placeholder="存在超领明细时必填" />
              </el-form-item>
              <el-form-item label="整单备注" class="md:col-span-2">
                <el-input v-model="form.remark" placeholder="备注说明" />
              </el-form-item>
            </div>
          </el-form>
        </template>

        <template #detail-toolbar>
          <div class="flex items-center gap-2">
            <span class="text-xs text-gray-500">
              选择工单后自动按配套套数算料；单一批次库存不足可点行内「拆行」分别选择批次与数量
            </span>
          </div>
          <DocColumnSelector
            v-model="lineVisibleKeys"
            :columns="lineColumns"
            :presets="linePresets"
            :active-preset="lineActivePreset"
            @apply-preset="applyLinePreset"
            @reset="resetLineColumns"
          />
        </template>

        <el-table :data="form.items" border stripe size="small" empty-text="请先选择生产订单并按套数算料">
          <el-table-column type="index" label="#" width="45" align="center" />
          <el-table-column label="子件物料" min-width="200">
            <template #default="{ row }">
              <div>{{ row.itemCode }} {{ row.itemName }}</div>
              <div v-if="row.trackMode === 'batch'" class="text-xs text-orange-600">批次管理（可拆行多批）</div>
              <div v-else-if="row.trackMode === 'serial'" class="text-xs text-blue-600">序列号管理</div>
            </template>
          </el-table-column>
          <el-table-column v-if="drawerMode === 'create' && isColVisible('requiredQty')" label="应领 / 已领" width="120" align="right">
            <template #default="{ row }">
              <span class="tabular-nums">{{ formatQty(row.requiredQty) }} / {{ formatQty(row.issuedQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column label="本次领料量" width="110" align="right">
            <template #default="{ row }">
              <el-input v-if="drawerMode !== 'view'" v-model="row.qty" size="small" />
              <span v-else class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="isColVisible('warehouse')" label="发料仓库" width="150">
            <template #default="{ row }">
              <el-select v-if="drawerMode !== 'view'" v-model="row.warehouseId" size="small" style="width: 100%" @change="handleRowWhChange(row)">
                <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
              </el-select>
              <span v-else>{{ warehouseNameOf(row.warehouseId) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="isColVisible('warehouse') && anyLineLocEnabled" label="库位" width="165">
            <template #default="{ row }">
              <span v-if="drawerMode === 'view' || !isLocationEnabled(row.warehouseId)" class="text-gray-500">
                {{ formatLocation(row.locationId) }}
              </span>
              <el-select
                v-else
                v-model="row.locationId"
                filterable
                clearable
                placeholder="自动匹配或指定"
                size="small"
                style="width: 100%"
              >
                <el-option
                  v-for="loc in getWarehouseLocations(row.warehouseId, false)"
                  :key="loc.id"
                  :label="formatLocationLabel(loc)"
                  :value="loc.id"
                />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column v-if="isColVisible('batchNo')" label="批次号" width="200">
            <template #default="{ row }">
              <BatchSerialInput
                field="batch"
                v-model="row.batchNo"
                :item-id="row.itemId"
                :warehouse-id="row.warehouseId"
                :track-mode="row.trackMode"
                :qty="row.qty"
                direction="out"
                :disabled="drawerMode === 'view'"
              />
            </template>
          </el-table-column>
          <el-table-column v-if="isColVisible('serialNos')" label="序列号" min-width="200">
            <template #default="{ row }">
              <BatchSerialInput
                field="serial"
                v-model="row.serialNos"
                v-model:pool-id="row.serialPoolId"
                v-model:serial-count="row.serialCount"
                v-model:serial-preview="row.serialPreview"
                pool-mode
                :item-id="row.itemId"
                :warehouse-id="row.warehouseId"
                :track-mode="row.trackMode"
                :qty="row.qty"
                direction="out"
                :disabled="drawerMode === 'view'"
              />
            </template>
          </el-table-column>
          <el-table-column v-if="drawerMode === 'view' && isColVisible('overQty')" label="超领量" width="95" align="right">
            <template #default="{ row }">
              <span class="tabular-nums" :class="Number(row.overQty || 0) > 0 ? 'text-red-600' : ''">
                {{ formatQty(row.overQty) }}
              </span>
            </template>
          </el-table-column>
          <el-table-column
            v-if="drawerMode === 'view' && canViewInvCost && isColVisible('costUnitPrice')"
            label="成本单价(未税)"
            width="110"
            align="right"
          >
            <template #default="{ row }">{{ formatPrice(row.costUnitPrice) }}</template>
          </el-table-column>
          <el-table-column
            v-if="drawerMode === 'view' && canViewInvCost && isColVisible('costAmount')"
            label="成本金额(未税)"
            width="110"
            align="right"
          >
            <template #default="{ row }">
              <span class="font-medium tabular-nums">{{ formatMoney(row.costAmount) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="120">
            <template #default="{ row }">
              <el-input v-if="drawerMode !== 'view'" v-model="row.remark" size="small" />
              <span v-else>{{ row.remark || '-' }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="drawerMode !== 'view'" label="" width="100" align="center" fixed="right">
            <template #default="{ $index }">
              <el-button link type="primary" size="small" @click="splitRow($index)">拆行</el-button>
              <el-button link type="danger" size="small" :disabled="form.items.length <= 1" @click="removeRow($index)">
                删
              </el-button>
            </template>
          </el-table-column>
        </el-table>

        <template #totals-note>
          注：审核过账将按发料仓扣减库存并核销工单预扣、累加材料成本
        </template>
      </DocFormDrawer>

      <DocTraceDrawer v-model="traceVisible" bill-type="mfg_pick" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
