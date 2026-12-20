<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  DocFormDrawer,
  ListPageLayout,
  toRfc3339Date,
  useActionColWidth,
  useColumnConfig,
  useFieldPerm,
  type ActionLabelInput,
  type ColumnDef,
} from '@/erp-kit'
import BatchSerialInput from '../../../components/BatchSerialInput.vue'
import {
  formatLocationLabel,
  normalizeLocationId,
  toPayloadLocationId,
} from '../../../components/useWarehouseLocations'
import {
  auditTransfer,
  createTransfer,
  deleteTransfer,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatQty,
  getInvOptions,
  getTransfer,
  listTransfers,
  metaOf,
  receiveTransfer,
  toNumber,
  TRANSFER_EXEC_OPTIONS,
  TRANSFER_MODE_OPTIONS,
  unauditTransfer,
  updateTransfer,
  type InvItemOption,
  type InvLocationOption,
  type InvTransferDoc,
  type InvTransferLine,
  type InvWarehouseOption,
} from '../../api'

const { canViewInvCost } = useFieldPerm()

const warehouses = ref<InvWarehouseOption[]>([])
const items = ref<InvItemOption[]>([])
const locations = ref<InvLocationOption[]>([])

const locationMap = computed(() => {
  const m = new Map<string, InvLocationOption>()
  for (const loc of locations.value) m.set(loc.id, loc)
  return m
})

const warehouseMap = computed(() => {
  const m = new Map<string, InvWarehouseOption>()
  for (const w of warehouses.value) m.set(w.id, w)
  return m
})

function isLocationEnabled(warehouseId?: string | null): boolean {
  if (!warehouseId) return false
  return !!warehouseMap.value.get(warehouseId)?.enableLocation
}

function getWarehouseLocations(warehouseId?: string | null): InvLocationOption[] {
  if (!warehouseId) return []
  return locations.value.filter((l) => l.warehouseId === warehouseId)
}

function formatLocation(locationId?: string | null, locCode?: string, locName?: string): string {
  if (locCode && locName) return `${locCode} ${locName}`
  if (locCode || locName) return locCode || locName || '-'
  const id = normalizeLocationId(locationId)
  if (!id) return '-'
  const found = locationMap.value.get(id)
  if (found) return formatLocationLabel(found)
  return id.slice(0, 8)
}

const fromLocEnabled = computed(() => isLocationEnabled(form.fromWarehouseId))
const toLocEnabled = computed(() => isLocationEnabled(form.toWarehouseId))
const fromLocations = computed(() => getWarehouseLocations(form.fromWarehouseId))
const toLocations = computed(() => getWarehouseLocations(form.toWarehouseId))

function handleFromWhChange() {
  const validIds = new Set(getWarehouseLocations(form.fromWarehouseId).map((l) => l.id))
  for (const row of form.items) {
    if (row.fromLocationId && !validIds.has(row.fromLocationId)) {
      row.fromLocationId = ''
    }
  }
}

function handleToWhChange() {
  const validIds = new Set(getWarehouseLocations(form.toWarehouseId).map((l) => l.id))
  for (const row of form.items) {
    if (row.toLocationId && !validIds.has(row.toLocationId)) {
      row.toLocationId = ''
    }
  }
}

const whMap = computed(() => {
  const m = new Map<string, string>()
  for (const w of warehouses.value) m.set(w.id, w.whName)
  return m
})

const itemMap = computed(() => {
  const m = new Map<string, InvItemOption>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

function itemTrackMode(row: InvTransferLine): string {
  return itemMap.value.get(row.itemId)?.trackMode || ''
}

function toSerialList(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') return raw.split(/[,，\n]/).map((s) => s.trim()).filter(Boolean)
  return []
}

/** 保存前校验批次/序列号录入完整性，避免等到审核过账才被后端拒绝 */
function validateTracking(lines: InvTransferLine[]): string | null {
  for (let i = 0; i < lines.length; i += 1) {
    const line = lines[i]
    const mode = itemTrackMode(line)
    const qty = toNumber(line.qty)
    const serialCnt = line.serialPoolId ? Number(line.serialCount || 0) : toSerialList(line.serialNos).length
    if (mode === 'batch' && !String(line.batchNo || '').trim()) {
      return `第 ${i + 1} 行物料为批次管理，请填写批次号`
    }
    if (mode === 'serial') {
      if (!serialCnt) return `第 ${i + 1} 行物料为序列号管理，请录入序列号`
      if (!Number.isInteger(qty) || serialCnt !== qty) {
        return `第 ${i + 1} 行序列号数量（${serialCnt}）与数量（${qty}）不一致`
      }
    } else if (serialCnt && serialCnt !== qty) {
      return `第 ${i + 1} 行序列号数量（${serialCnt}）与数量（${qty}）不一致`
    }
  }
  return null
}

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  InvTransferDoc,
  {
    fromWarehouseId: string
    toWarehouseId: string
    transferMode: string
    billNo: string
    docStatus: string
  }
>(listTransfers, {
  fromWarehouseId: '',
  toWarehouseId: '',
  transferMode: '',
  billNo: '',
  docStatus: '',
})

const drawerVisible = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const readonlyMode = ref(false)
const currentDetail = ref<InvTransferDoc | null>(null)

const todayStr = () => new Date().toISOString().slice(0, 10)

const form = reactive({
  id: '',
  billNo: '',
  transferMode: 'one_step' as 'one_step' | 'two_step',
  fromWarehouseId: '',
  toWarehouseId: '',
  bizDate: todayStr(),
  remark: '',
  items: [] as InvTransferLine[],
})

function emptyLine(): InvTransferLine {
  return { itemId: '', fromLocationId: '', toLocationId: '', batchNo: '', serialNos: [], serialPoolId: null, serialCount: 0, serialPreview: [], qty: '1', remark: '' }
}

function openCreate() {
  isEdit.value = false
  readonlyMode.value = false
  currentDetail.value = null
  Object.assign(form, {
    id: '',
    billNo: '',
    transferMode: 'one_step',
    fromWarehouseId: warehouses.value[0]?.id || '',
    toWarehouseId: warehouses.value[1]?.id || '',
    bizDate: todayStr(),
    remark: '',
    items: [emptyLine()],
  })
  drawerVisible.value = true
}

async function openDetail(row: InvTransferDoc, readonly: boolean) {
  isEdit.value = true
  readonlyMode.value = readonly
  const detail = await getTransfer(row.id)
  currentDetail.value = detail
  const rawLines = detail.items || detail.lines || []
  Object.assign(form, {
    id: detail.id,
    billNo: detail.billNo,
    transferMode: detail.transferMode === 'two_step' ? 'two_step' : 'one_step',
    fromWarehouseId: detail.fromWhId || detail.fromWarehouseId || '',
    toWarehouseId: detail.toWhId || detail.toWarehouseId || '',
    bizDate: formatDate(detail.billDate || detail.bizDate) === '-' ? todayStr() : formatDate(detail.billDate || detail.bizDate),
    remark: detail.remark || '',
    items: rawLines.map((l) => ({
      ...l,
      fromLocationId: normalizeLocationId(l.fromLocationId),
      toLocationId: normalizeLocationId(l.toLocationId),
      serialNos: toSerialList(l.serialNos),
      serialPoolId: l.serialPoolId || null,
      serialCount: Number(l.serialCount ?? toSerialList(l.serialNos).length),
      serialPreview: l.serialPreview || toSerialList(l.serialNos).slice(0, 3),
      qty: String(l.qty ?? '0'),
    })),
  })
  if (!form.items.length && !readonly) form.items.push(emptyLine())
  drawerVisible.value = true
}

async function handleSave() {
  if (!form.fromWarehouseId || !form.toWarehouseId) {
    ElMessage.warning('请选择调出仓库与调入仓库')
    return
  }
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning('请至少录入一条有效调拨明细')
    return
  }
  if (form.fromWarehouseId === form.toWarehouseId) {
    for (let i = 0; i < validItems.length; i += 1) {
      const fromLoc = normalizeLocationId(validItems[i].fromLocationId)
      const toLoc = normalizeLocationId(validItems[i].toLocationId)
      if (!fromLoc || !toLoc || fromLoc === toLoc) {
        ElMessage.warning(`第 ${i + 1} 行：同仓移库必须指定不同的调出库位与调入库位`)
        return
      }
    }
  } else if (toLocEnabled.value) {
    const missingIdx = validItems.findIndex((l) => !normalizeLocationId(l.toLocationId))
    if (missingIdx >= 0) {
      ElMessage.warning(`第 ${missingIdx + 1} 行：调入仓库已启用库位管理，请选择调入库位`)
      return
    }
  }
  const trackErr = validateTracking(validItems)
  if (trackErr) {
    ElMessage.warning(trackErr)
    return
  }
  saving.value = true
  try {
    const payload = {
      transferMode: form.transferMode,
      fromWhId: form.fromWarehouseId,
      toWhId: form.toWarehouseId,
      billDate: toRfc3339Date(form.bizDate) || toRfc3339Date(todayStr())!,
      remark: form.remark,
      items: validItems.map((l) => ({
        itemId: l.itemId,
        fromLocationId: toPayloadLocationId(l.fromLocationId),
        toLocationId: toPayloadLocationId(l.toLocationId),
        batchNo: l.batchNo || '',
        serialPoolId: l.serialPoolId || null,
        serialNos: !l.serialPoolId ? toSerialList(l.serialNos) : undefined,
        qty: String(l.qty),
        remark: l.remark || '',
      })),
    }
    if (isEdit.value) {
      await updateTransfer(form.id, payload)
      ElMessage.success('调拨单已更新')
    } else {
      await createTransfer(payload)
      ElMessage.success('调拨单已创建')
    }
    drawerVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: InvTransferDoc) {
  const tip =
    row.transferMode === 'two_step'
      ? `确认审核两步调拨单「${row.billNo}」？将从调出仓出库并转入在途。`
      : `确认审核一步调拨单「${row.billNo}」？将同事务完成调出与调入。`
  await ElMessageBox.confirm(tip, '审核确认', { type: 'warning' })
  await auditTransfer(row.id)
  ElMessage.success('审核过账成功')
  await load()
}

async function handleReceive(row: InvTransferDoc) {
  await ElMessageBox.confirm(`确认接收在途调拨单「${row.billNo}」并入调入仓库？`, '调入确认', {
    type: 'warning',
  })
  await receiveTransfer(row.id)
  ElMessage.success('调入确认成功')
  await load()
}

async function handleUnaudit(row: InvTransferDoc) {
  await ElMessageBox.confirm(`确认反审核调拨单「${row.billNo}」？`, '反审核确认', {
    type: 'warning',
  })
  await unauditTransfer(row.id)
  ElMessage.success('反审核成功')
  await load()
}

async function handleDelete(row: InvTransferDoc) {
  await ElMessageBox.confirm(`确认删除调拨单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteTransfer(row.id)
  ElMessage.success('已删除')
  await load()
}

async function loadOptions() {
  const opt = await getInvOptions()
  warehouses.value = opt.warehouses || []
  items.value = opt.items || []
  locations.value = opt.locations || []
}

onMounted(async () => {
  await loadOptions()
  await load()
})

// ==================== 列显隐配置 ====================

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '单据编号', locked: true },
  { key: 'transferMode', label: '调拨模式' },
  { key: 'warehouses', label: '调出仓 → 调入仓' },
  { key: 'bizDate', label: '业务日期' },
  { key: 'docStatus', label: '单据状态' },
  { key: 'execStatus', label: '在途/接收' },
  { key: 'totalQty', label: '总数量' },
  { key: 'totalAmount', label: '调拨金额(未税成本)' },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if (c.key === 'totalAmount' && !canViewInvCost.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('inv.transfer.list', allListColumns)

// ==================== 行操作排版 ====================

type RowActionKey = 'edit' | 'audit' | 'receive' | 'unaudit' | 'delete'
interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActions(row: InvTransferDoc): { inline: RowActionItem[]; more: RowActionItem[] } {
  const candidates: RowActionItem[] = []
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('inv:transfer:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if ((row.docStatus === 'draft' || row.docStatus === 'pending') && hasPerm('inv:transfer:audit')) {
    candidates.push({ key: 'audit', label: '审核过账', type: 'success' })
  }
  if (
    row.transferMode === 'two_step' &&
    row.docStatus === 'approved' &&
    (row.inStatus || row.execStatus) !== 'received' &&
    (row.inStatus || row.execStatus) !== 'done' &&
    hasPerm('inv:transfer:receive')
  ) {
    candidates.push({ key: 'receive', label: '调入确认', type: 'primary' })
  }
  if (row.docStatus === 'approved' && hasPerm('inv:transfer:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  if (row.docStatus === 'draft' && hasPerm('inv:transfer:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }
  if (candidates.length <= 2) {
    return { inline: candidates, more: [] }
  }
  return { inline: candidates.slice(0, 1), more: candidates.slice(1) }
}

function triggerRowAction(row: InvTransferDoc, key: RowActionKey) {
  if (key === 'edit') void openDetail(row, false)
  else if (key === 'audit') void handleAudit(row)
  else if (key === 'receive') void handleReceive(row)
  else if (key === 'unaudit') void handleUnaudit(row)
  else if (key === 'delete') void handleDelete(row)
}

const actionColWidth = useActionColWidth(list, (row) => {
  const { inline, more } = getRowActions(row)
  const labels: ActionLabelInput[] = ['查看', ...inline.map((a) => a.label)]
  if (more.length) labels.push({ label: '更多', hasDropdown: true })
  return labels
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
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item label="调出仓">
          <el-select
            v-model="query.fromWarehouseId"
            clearable
            filterable
            placeholder="全部"
            style="width: 155px"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="调入仓">
          <el-select
            v-model="query.toWarehouseId"
            clearable
            filterable
            placeholder="全部"
            style="width: 155px"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="调拨模式">
          <el-select v-model="query.transferMode" clearable placeholder="全部" style="width: 135px">
            <el-option
              v-for="opt in TRANSFER_MODE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="单号">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="单号关键字"
            style="width: 145px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.docStatus" clearable placeholder="全部" style="width: 115px">
            <el-option
              v-for="opt in DOC_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'inv:transfer:add'" type="primary" :icon="Plus" @click="openCreate">
        新增库存调拨单
      </el-button>
    </template>

    <el-table v-loading="loading" :data="list" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="单据编号" min-width="165" fixed="left" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, true)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('transferMode')" label="调拨模式" width="120" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(TRANSFER_MODE_OPTIONS, row.transferMode).tagType" size="small">
            {{ metaOf(TRANSFER_MODE_OPTIONS, row.transferMode).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouses')" label="调出仓 → 调入仓" min-width="220" show-overflow-tooltip>
        <template #default="{ row }">
          <span>{{ row.fromWhName || whMap.get(row.fromWhId || row.fromWarehouseId || '') || row.fromWhId || row.fromWarehouseId }}</span>
          <span class="mx-1.5 text-gray-400">→</span>
          <span class="font-medium">{{ row.toWhName || whMap.get(row.toWhId || row.toWarehouseId || '') || row.toWhId || row.toWarehouseId }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('bizDate')" label="业务日期" width="115" align="center">
        <template #default="{ row }">{{ formatDate(row.billDate || row.bizDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="单据状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('execStatus')" label="在途/接收" width="100" align="center">
        <template #default="{ row }">
          <el-tag
            v-if="row.inStatus || row.execStatus"
            :type="metaOf(TRANSFER_EXEC_OPTIONS, row.inStatus || row.execStatus).tagType"
            size="small"
          >
            {{ metaOf(TRANSFER_EXEC_OPTIONS, row.inStatus || row.execStatus).label }}
          </el-tag>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" label="总数量" width="100" align="right">
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ formatQty(row.totalQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('totalAmount')" label="调拨金额(未税成本)" width="120" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.totalAmount) }}</span>
        </template>
      </el-table-column>
      <el-table-column label="操作" :width="actionColWidth" fixed="right" align="center">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row, true)">查看</el-button>
            <el-button
              v-for="act in getRowActions(row).inline"
              :key="act.key"
              link
              :type="act.type"
              @click="triggerRowAction(row, act.key)"
            >
              {{ act.label }}
            </el-button>
            <el-dropdown
              v-if="getRowActions(row).more.length"
              trigger="click"
              @command="(cmd: RowActionKey) => triggerRowAction(row, cmd)"
            >
              <el-button link type="primary">
                更多<el-icon class="el-icon--right"><ArrowDown /></el-icon>
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item
                    v-for="act in getRowActions(row).more"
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

    <DocFormDrawer
      v-model="drawerVisible"
      title="库存调拨单"
      :mode="readonlyMode ? 'view' : isEdit ? 'edit' : 'create'"
      bill-type="inv_transfer"
      :bill-id="currentDetail?.id || ''"
      :bill-no="form.billNo || currentDetail?.billNo || ''"
      :doc-status="currentDetail?.docStatus || ''"
      detail-tab-label="调拨明细"
      :audit-doc="currentDetail"
      size="90%"
    >
      <template #toolbar>
        <el-button v-if="!readonlyMode" size="small" type="primary" :loading="saving" @click="handleSave">
          保存草稿
        </el-button>
      </template>

      <template #header>
        <el-form :model="form" label-width="84px" size="small" :disabled="readonlyMode">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
            <el-form-item label="调拨模式" required class="md:col-span-4">
              <el-radio-group v-model="form.transferMode">
                <el-radio-button value="one_step">一步调拨（审核即双边过账）</el-radio-button>
                <el-radio-button value="two_step">两步在途调拨（先调出在途，再调入确认）</el-radio-button>
              </el-radio-group>
            </el-form-item>
            <el-form-item label="调出仓库" required>
              <el-select v-model="form.fromWarehouseId" filterable placeholder="选择调出仓" class="w-full" @change="handleFromWhChange">
                <el-option
                  v-for="w in warehouses"
                  :key="w.id"
                  :label="`${w.whCode} ${w.whName}`"
                  :value="w.id"
                />
              </el-select>
            </el-form-item>
            <el-form-item label="调入仓库" required>
              <el-select v-model="form.toWarehouseId" filterable placeholder="选择调入仓" class="w-full" @change="handleToWhChange">
                <el-option
                  v-for="w in warehouses"
                  :key="w.id"
                  :label="`${w.whCode} ${w.whName}`"
                  :value="w.id"
                />
              </el-select>
            </el-form-item>
            <el-form-item label="业务日期" required>
              <el-date-picker
                v-model="form.bizDate"
                type="date"
                value-format="YYYY-MM-DD"
                class="!w-full"
              />
            </el-form-item>
            <el-form-item label="整单备注">
              <el-input v-model="form.remark" placeholder="可选备注" />
            </el-form-item>
          </div>
        </el-form>
      </template>

      <template #detail-toolbar>
        <el-button
          v-if="!readonlyMode"
          type="primary"
          plain
          size="small"
          @click="form.items.push(emptyLine())"
        >
          + 添加明细行
        </el-button>
      </template>

      <el-table :data="form.items" border stripe size="small">
          <el-table-column label="物料" min-width="220">
            <template #default="{ row }">
              <el-select
                v-model="row.itemId"
                filterable
                :disabled="readonlyMode"
                placeholder="选择物料"
                size="small"
                class="w-full"
              >
                <el-option
                  v-for="it in items"
                  :key="it.id"
                  :label="`${it.itemCode} ${it.itemName}`"
                  :value="it.id"
                />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column v-if="fromLocEnabled || readonlyMode" label="调出库位" width="165">
            <template #default="{ row }">
              <span v-if="readonlyMode">{{ formatLocation(row.fromLocationId) }}</span>
              <el-select
                v-else
                v-model="row.fromLocationId"
                filterable
                clearable
                placeholder="自动匹配或指定"
                size="small"
                class="w-full"
              >
                <el-option
                  v-for="loc in fromLocations"
                  :key="loc.id"
                  :label="formatLocationLabel(loc)"
                  :value="loc.id"
                />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column v-if="toLocEnabled || readonlyMode" label="调入库位" width="165">
            <template #default="{ row }">
              <span v-if="readonlyMode">{{ formatLocation(row.toLocationId) }}</span>
              <el-select
                v-else
                v-model="row.toLocationId"
                filterable
                clearable
                placeholder="选择调入库位"
                size="small"
                class="w-full"
              >
                <el-option
                  v-for="loc in toLocations"
                  :key="loc.id"
                  :label="formatLocationLabel(loc)"
                  :value="loc.id"
                />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column label="批次号" width="180">
            <template #default="{ row }">
              <BatchSerialInput
                field="batch"
                v-model="row.batchNo"
                :item-id="row.itemId"
                :warehouse-id="form.fromWarehouseId"
                :track-mode="itemTrackMode(row)"
                :qty="row.qty"
                direction="out"
                :disabled="readonlyMode"
              />
            </template>
          </el-table-column>
          <el-table-column label="序列号" min-width="200">
            <template #default="{ row }">
              <BatchSerialInput
                field="serial"
                v-model="row.serialNos"
                v-model:pool-id="row.serialPoolId"
                v-model:serial-count="row.serialCount"
                v-model:serial-preview="row.serialPreview"
                pool-mode
                :item-id="row.itemId"
                :warehouse-id="form.fromWarehouseId"
                :track-mode="itemTrackMode(row)"
                :qty="row.qty"
                direction="out"
                :disabled="readonlyMode"
              />
            </template>
          </el-table-column>
          <el-table-column label="调拨数量" width="110">
            <template #default="{ row }">
              <el-input v-model="row.qty" :disabled="readonlyMode" size="small" />
            </template>
          </el-table-column>
          <el-table-column label="备注" min-width="130">
            <template #default="{ row }">
              <el-input v-model="row.remark" :disabled="readonlyMode" size="small" />
            </template>
          </el-table-column>
          <el-table-column v-if="!readonlyMode" label="操作" width="60" align="center">
            <template #default="{ $index }">
              <el-button link type="danger" size="small" @click="form.items.splice($index, 1)">
                删
              </el-button>
            </template>
          </el-table-column>
      </el-table>
    </DocFormDrawer>
    </template>
  </ListPageLayout>
</template>
