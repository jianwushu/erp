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
  type DocBadgeItem,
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
  auditMfgReturn,
  createMfgReturn,
  deleteMfgReturn,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getMfgOrder,
  getMfgReturn,
  listMfgOrders,
  listMfgOrgOptions,
  listMfgReturns,
  metaOf,
  RETURN_TYPE_OPTIONS,
  toSerialList,
  todayStr,
  unauditMfgReturn,
  updateMfgReturn,
  type MfgLocationOption,
  type MfgOrderView,
  type MfgReturnView,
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
function getWarehouseLocations(warehouseId?: string | null): MfgLocationOption[] {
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

function handleRowWhChange(row: ReturnFormLine) {
  const validIds = new Set(getWarehouseLocations(row.warehouseId).map((l) => l.id))
  if (row.locationId && !validIds.has(row.locationId)) {
    row.locationId = ''
  }
}

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } = useTable<MfgReturnView>(
  listMfgReturns,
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
  'mfg_return_lines',
  [
    { key: 'item', label: '子件物料', group: '核心字段', locked: true },
    { key: 'qty', label: '本次退料量', group: '核心字段', locked: true },
    { key: 'issuedQty', label: '已领量', group: '需求与执行', defaultVisible: true },
    { key: 'warehouse', label: '退入仓库', group: '仓储与追溯', defaultVisible: true },
    { key: 'batchNo', label: '批次号', group: '仓储与追溯', defaultVisible: true },
    { key: 'serialNos', label: '序列号', group: '仓储与追溯', defaultVisible: true },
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

interface ReturnFormLine {
  orderBomId?: string
  itemId: string
  itemCode: string
  itemName: string
  unitId: string
  trackMode: string
  issuedQty?: string | number
  qty: string
  warehouseId: string
  locationId?: string
  batchNo: string
  serialNos: string[]
  serialPoolId: string | null
  serialCount: number
  serialPreview: string[]
  costUnitPrice?: string
  costAmount?: string
  remark: string
}

const drawerVisible = ref(false)
const drawerLoading = ref(false)
const drawerMode = ref<'create' | 'edit' | 'view'>('create')
const saving = ref(false)
const editingId = ref('')
const currentDoc = ref<MfgReturnView | null>(null)

const form = reactive({
  billDate: todayStr(),
  orderId: '',
  returnType: 'surplus',
  returnReason: '',
  remark: '',
  items: [] as ReturnFormLine[],
})


const orderOptions = computed(() =>
  drawerMode.value === 'create' ? orders.value.filter((o) => !o.closed) : orders.value,
)

const docBadges = computed<DocBadgeItem[]>(() => {
  if (!currentDoc.value) return []
  const m = metaOf(RETURN_TYPE_OPTIONS, currentDoc.value.returnType || 'surplus')
  return [{ label: m.label, type: m.tagType || 'info' }]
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
    returnType: 'surplus',
    returnReason: '',
    remark: '',
    items: [],
  })
  drawerVisible.value = true
}

async function openDetail(row: MfgReturnView, mode: 'edit' | 'view') {
  drawerMode.value = mode
  editingId.value = row.id
  drawerVisible.value = true
  drawerLoading.value = true
  try {
    const detail = await getMfgReturn(row.id)
    currentDoc.value = detail
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      orderId: detail.orderId,
      returnType: detail.returnType || 'surplus',
      returnReason: detail.returnReason || '',
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        orderBomId: it.orderBomId,
        itemId: it.itemId,
        itemCode: it.itemCode || '',
        itemName: it.itemName || '',
        unitId: it.unitId || '',
        trackMode: it.trackMode || '',
        qty: String(it.qty ?? '0'),
        warehouseId: it.warehouseId || detail.warehouseId || '',
        locationId: normalizeLocationId(it.locationId),
        batchNo: it.batchNo || '',
        serialNos: toSerialList(it.serialNos),
        serialPoolId: it.serialPoolId || null,
        serialCount: Number(it.serialCount ?? toSerialList(it.serialNos).length),
        serialPreview: it.serialPreview || toSerialList(it.serialNos).slice(0, 3),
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

async function loadOrderBoms() {
  if (!form.orderId || drawerMode.value !== 'create') return
  const detail = await getMfgOrder(form.orderId)
  const defWh = warehouses.value[0]?.id || ''
  form.items = (detail.boms || [])
    .filter((b) => Number(b.issuedQty) > 0)
    .map((b) => ({
      orderBomId: b.id,
      itemId: b.childItemId,
      itemCode: b.itemCode || '',
      itemName: b.itemName || '',
      unitId: b.unitId || '',
      trackMode: b.trackMode || '',
      issuedQty: b.issuedQty,
      qty: '0',
      warehouseId: defWh,
      batchNo: '',
      serialNos: [],
      serialPoolId: null,
      serialCount: 0,
      serialPreview: [],
      remark: '',
    }))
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
    { label: '退料总量', value: formatQty(totalQty.value) },
  ]
  if (canViewInvCost.value && currentDoc.value?.totalCostAmount != null) {
    arr.push({ label: '冲减成本金额(未税)', value: `¥${formatMoney(currentDoc.value.totalCostAmount)}`, highlight: true })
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
    ElMessage.warning('请填写退料数量')
    return
  }
  if (validLines.some((l) => !l.warehouseId)) {
    ElMessage.warning('请为每条明细选择退入仓库')
    return
  }
  for (let i = 0; i < validLines.length; i += 1) {
    const line = validLines[i]
    if (isLocationEnabled(line.warehouseId) && !normalizeLocationId(line.locationId)) {
      ElMessage.warning(`第 ${i + 1} 行：所选退入仓库已启用库位管理，请选择退入库位`)
      return
    }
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
        ElMessage.warning(`第 ${i + 1} 行序列号数量（${serialCnt}）与退料量（${qty}）不一致`)
        return
      }
    } else if (serialCnt && serialCnt !== qty) {
      ElMessage.warning(`第 ${i + 1} 行序列号数量（${serialCnt}）与退料量（${qty}）不一致`)
      return
    }
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      orderId: form.orderId,
      returnType: form.returnType,
      returnReason: form.returnReason,
      remark: form.remark,
      items: validLines.map((i) => ({
        orderBomId: i.orderBomId || undefined,
        itemId: i.itemId,
        unitId: i.unitId || undefined,
        qty: i.qty,
        warehouseId: i.warehouseId,
        locationId: toPayloadLocationId(i.locationId),
        batchNo: (i.batchNo || '').trim(),
        serialPoolId: i.serialPoolId || null,
        serialNos: !i.serialPoolId ? (i.serialNos || []) : undefined,
        remark: i.remark || '',
      })),
    }
    if (drawerMode.value === 'create') {
      await createMfgReturn(payload)
      ElMessage.success('生产退料单创建成功')
    } else {
      await updateMfgReturn(editingId.value, payload)
      ElMessage.success('生产退料单已更新')
    }
    drawerVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: MfgReturnView) {
  await ElMessageBox.confirm(
    `确认审核生产退料单「${row.billNo}」？审核将立即增加退入仓库存并冲减工单材料成本。`,
    '审核过账确认',
  )
  await auditMfgReturn(row.id)
  ElMessage.success('退料过账成功，已冲减工单材料成本')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleUnaudit(row: MfgReturnView) {
  await ElMessageBox.confirm(`确认反审核生产退料单「${row.billNo}」？将自动红字冲销库存流水与成本冲减。`, '反审核确认', {
    type: 'warning',
  })
  await unauditMfgReturn(row.id)
  ElMessage.success('已反审核冲销')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleDelete(row: MfgReturnView) {
  await ElMessageBox.confirm(`确认删除生产退料单草稿「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteMfgReturn(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentDoc.value?.id === row.id) {
    drawerVisible.value = false
  }
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: MfgReturnView) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '退料单号', locked: true },
  { key: 'billDate', label: '退料日期' },
  { key: 'orderBillNo', label: '生产单号' },
  { key: 'returnType', label: '退料类型' },
  { key: 'totalQty', label: '退料总量' },
  { key: 'totalCostAmount', label: '冲减成本金额(未税)' },
  { key: 'returnReason', label: '退料原因' },
  { key: 'docStatus', label: '状态' },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => !(c.key === 'totalCostAmount' && !canViewInvCost.value)),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mfg.return.list', allListColumns)

type RowActionKey = 'edit' | 'audit' | 'unaudit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: MfgReturnView): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('mfg:return:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (row.docStatus === 'draft' && hasPerm('mfg:return:audit')) {
    candidates.push({ key: 'audit', label: '审核过账', type: 'success' })
  }
  if (row.docStatus === 'approved' && row.canUnaudit !== false && hasPerm('mfg:return:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('mfg:return:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'audit', 'unaudit']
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

function rowActionsOf(row: MfgReturnView) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: MfgReturnView, key: RowActionKey) {
  switch (key) {
    case 'edit':
      void openDetail(row, 'edit')
      break
    case 'audit':
      void handleAudit(row)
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

function handleMoreCommand(row: MfgReturnView, cmd: string | number | Record<string, unknown>) {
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
        <el-form-item label="退料单号">
          <el-input v-model="query.billNo" placeholder="MRT 单号 / 生产单号" clearable style="width: 200px" @keyup.enter="search" />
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
      <el-button v-perm="'mfg:return:add'" type="primary" :icon="Plus" @click="openCreate">新建生产退料</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="退料单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="退料日期" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('orderBillNo')" prop="orderBillNo" label="生产单号" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('returnType')" label="退料类型" width="120" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(RETURN_TYPE_OPTIONS, row.returnType || 'surplus').tagType" size="small">
            {{ metaOf(RETURN_TYPE_OPTIONS, row.returnType || 'surplus').label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" label="退料总量" width="105" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('totalCostAmount')" label="冲减成本金额(未税)" width="125" align="right">
        <template #default="{ row }">¥{{ formatMoney(row.totalCostAmount) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('returnReason')" prop="returnReason" label="退料原因" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('docStatus')" label="状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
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
      <!-- 6 段式生产退料单表单抽屉 -->
      <DocFormDrawer
        v-model="drawerVisible"
        title="生产退料单"
        :mode="drawerMode"
        :loading="drawerLoading"
        bill-type="mfg_return"
        :bill-id="currentDoc?.id || ''"
        :bill-no="currentDoc?.billNo || ''"
        :doc-status="currentDoc?.docStatus || ''"
        :badges="docBadges"
        detail-tab-label="退料明细"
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
              v-perm="'mfg:return:edit'"
              size="small"
              type="primary"
              plain
              @click="drawerMode = 'edit'"
            >
              编辑
            </el-button>
            <el-button
              v-if="currentDoc.docStatus === 'draft'"
              v-perm="'mfg:return:audit'"
              size="small"
              type="success"
              @click="handleAudit(currentDoc)"
            >
              审核过账
            </el-button>
            <el-button
              v-if="currentDoc.docStatus === 'approved' && currentDoc.canUnaudit !== false"
              v-perm="'mfg:return:unaudit'"
              size="small"
              type="warning"
              plain
              @click="handleUnaudit(currentDoc)"
            >
              反审核
            </el-button>
            <el-button
              v-if="currentDoc.docStatus === 'draft'"
              v-perm="'mfg:return:remove'"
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
                  placeholder="选择生产订单"
                  style="width: 100%"
                  :disabled="drawerMode !== 'create'"
                  @change="loadOrderBoms"
                >
                  <el-option
                    v-for="o in orderOptions"
                    :key="o.id"
                    :label="`${o.billNo} - ${o.itemName || ''}`"
                    :value="o.id"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="退料类型">
                <el-radio-group v-model="form.returnType" :disabled="drawerMode === 'view'">
                  <el-radio value="surplus">余料退库</el-radio>
                  <el-radio value="defect">来料不良退库</el-radio>
                </el-radio-group>
              </el-form-item>
              <el-form-item label="退料日期">
                <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
              </el-form-item>
              <el-form-item label="退料原因">
                <el-input v-model="form.returnReason" placeholder="填写退料说明" />
              </el-form-item>
              <el-form-item label="整单备注" class="md:col-span-4">
                <el-input v-model="form.remark" placeholder="备注说明" />
              </el-form-item>
            </div>
          </el-form>
        </template>

        <template #detail-toolbar>
          <div class="flex items-center gap-2">
            <span class="text-xs text-gray-500">
              仅展示已领料子件；可点行内「拆行」分别录入不同批次 / 序列号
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

        <el-table :data="form.items" border stripe size="small" empty-text="请选择生产订单后加载已领料子件">
          <el-table-column type="index" label="#" width="45" align="center" />
          <el-table-column label="子件物料" min-width="190">
            <template #default="{ row }">
              <div>{{ row.itemCode }} {{ row.itemName }}</div>
              <div v-if="row.trackMode === 'batch'" class="text-xs text-orange-600">批次管理</div>
              <div v-else-if="row.trackMode === 'serial'" class="text-xs text-blue-600">序列号管理</div>
            </template>
          </el-table-column>
          <el-table-column v-if="drawerMode === 'create' && isColVisible('issuedQty')" prop="issuedQty" label="已领量" width="85" align="right" />
          <el-table-column label="本次退料量" width="115" align="right">
            <template #default="{ row }">
              <el-input v-if="drawerMode !== 'view'" v-model="row.qty" size="small" />
              <span v-else class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="isColVisible('warehouse')" label="退入仓库" width="150">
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
                placeholder="选择库位"
                size="small"
                style="width: 100%"
              >
                <el-option
                  v-for="loc in getWarehouseLocations(row.warehouseId)"
                  :key="loc.id"
                  :label="formatLocationLabel(loc)"
                  :value="loc.id"
                />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column v-if="isColVisible('batchNo')" label="批次号" width="190">
            <template #default="{ row }">
              <BatchSerialInput
                field="batch"
                v-model="row.batchNo"
                :item-id="row.itemId"
                :warehouse-id="row.warehouseId"
                :track-mode="row.trackMode"
                :qty="row.qty"
                direction="in"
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
                direction="in"
                :disabled="drawerMode === 'view'"
              />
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
          注：审核过账按退入仓当前成本回冲库存并冲减工单材料成本
        </template>
      </DocFormDrawer>

      <DocTraceDrawer v-model="traceVisible" bill-type="mfg_return" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
