<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  calcDocPricing,
  DocFormDrawer,
  ListPageLayout,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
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
  auditOtherInDoc,
  createOtherInDoc,
  deleteOtherInDoc,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatQty,
  getInvOptions,
  getOtherInDoc,
  listOtherInDocs,
  metaOf,
  OTHER_IN_REASON_OPTIONS,
  toNumber,
  unauditOtherInDoc,
  updateOtherInDoc,
  type InvItemOption,
  type InvLocationOption,
  type InvOtherInDoc,
  type InvOtherInLine,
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

const formLocEnabled = computed(() => isLocationEnabled(form.warehouseId))
const formLocations = computed(() => getWarehouseLocations(form.warehouseId))

function handleFormWhChange() {
  const validIds = new Set(getWarehouseLocations(form.warehouseId).map((l) => l.id))
  for (const row of form.items) {
    if (row.locationId && !validIds.has(row.locationId)) {
      row.locationId = ''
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

function itemTrackMode(row: InvOtherInLine): string {
  return itemMap.value.get(row.itemId)?.trackMode || ''
}

function toSerialList(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') return raw.split(/[,，\n]/).map((s) => s.trim()).filter(Boolean)
  return []
}

/** 保存前校验批次/序列号录入完整性，避免等到审核过账才被后端拒绝 */
function validateTracking(lines: InvOtherInLine[]): string | null {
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
  InvOtherInDoc,
  { warehouseId: string; billNo: string; reasonCode: string; docStatus: string }
>(listOtherInDocs, {
  warehouseId: '',
  billNo: '',
  reasonCode: '',
  docStatus: '',
})

const drawerVisible = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const readonlyMode = ref(false)
const currentDetail = ref<InvOtherInDoc | null>(null)

const todayStr = () => new Date().toISOString().slice(0, 10)

const form = reactive({
  id: '',
  billNo: '',
  warehouseId: '',
  bizDate: todayStr(),
  reasonCode: 'sample',
  taxIncluded: false,
  remark: '',
  items: [] as InvOtherInLine[],
})

const localPricing = computed(() =>
  calcDocPricing({
    taxIncluded: form.taxIncluded,
    lines: form.items.map((l) => ({
      qty: l.qty || '0',
      price: l.unitCost || '0',
      priceWithTax: l.unitCostWithTax || '0',
      taxRate: l.taxRate || '0',
    })),
  }),
)

function onTaxModeChange(_next: boolean, prev: boolean) {
  syncPricesOnTaxModeChange(form.items, prev, {
    qtyKey: 'qty',
    priceKey: 'unitCost',
    priceWithTaxKey: 'unitCostWithTax',
    taxRateKey: 'taxRate',
  })
}

function emptyLine(): InvOtherInLine {
  return { itemId: '', locationId: '', batchNo: '', serialNos: [], serialPoolId: null, serialCount: 0, serialPreview: [], qty: '1', unitCost: '0', unitCostWithTax: '0', taxRate: '0', remark: '' }
}

function openCreate() {
  isEdit.value = false
  readonlyMode.value = false
  currentDetail.value = null
  Object.assign(form, {
    id: '',
    billNo: '',
    warehouseId: warehouses.value[0]?.id || '',
    bizDate: todayStr(),
    reasonCode: 'sample',
    taxIncluded: false,
    remark: '',
    items: [emptyLine()],
  })
  drawerVisible.value = true
}

async function openDetail(row: InvOtherInDoc, readonly: boolean) {
  isEdit.value = true
  readonlyMode.value = readonly
  const detail = await getOtherInDoc(row.id)
  currentDetail.value = detail
  const rawLines = detail.items || detail.lines || []
  Object.assign(form, {
    id: detail.id,
    billNo: detail.billNo,
    warehouseId: detail.warehouseId,
    bizDate: formatDate(detail.billDate || detail.bizDate) === '-' ? todayStr() : formatDate(detail.billDate || detail.bizDate),
    reasonCode: detail.reasonCode || 'other',
    taxIncluded: detail.taxIncluded ?? false,
    remark: detail.remark || '',
    items: rawLines.map((l) => ({
      ...l,
      locationId: normalizeLocationId(l.locationId),
      serialNos: toSerialList(l.serialNos),
      serialPoolId: l.serialPoolId || null,
      serialCount: Number(l.serialCount ?? toSerialList(l.serialNos).length),
      serialPreview: l.serialPreview || toSerialList(l.serialNos).slice(0, 3),
      qty: String(l.qty ?? '0'),
      unitCost: String(l.unitCost ?? '0'),
      unitCostWithTax: String(l.unitCostWithTax ?? l.unitCost ?? '0'),
      taxRate: String(l.taxRate ?? '0'),
    })),
  })
  if (!form.items.length && !readonly) form.items.push(emptyLine())
  drawerVisible.value = true
}

async function handleSave() {
  if (!form.warehouseId) {
    ElMessage.warning('请选择入库仓库')
    return
  }
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning('请至少录入一条有效明细')
    return
  }
  const trackErr = validateTracking(validItems)
  if (trackErr) {
    ElMessage.warning(trackErr)
    return
  }
  if (formLocEnabled.value) {
    const missingIdx = validItems.findIndex((l) => !normalizeLocationId(l.locationId))
    if (missingIdx >= 0) {
      ElMessage.warning(`第 ${missingIdx + 1} 行：当前仓库已启用库位管理，请选择入库库位`)
      return
    }
  }
  saving.value = true
  try {
    const payload = {
      warehouseId: form.warehouseId,
      billDate: toRfc3339Date(form.bizDate) || toRfc3339Date(todayStr())!,
      reasonCode: form.reasonCode,
      taxIncluded: form.taxIncluded,
      remark: form.remark,
      items: validItems.map((l) => ({
        itemId: l.itemId,
        locationId: toPayloadLocationId(l.locationId),
        batchNo: l.batchNo || '',
        serialPoolId: l.serialPoolId || null,
        serialNos: !l.serialPoolId ? toSerialList(l.serialNos) : undefined,
        qty: String(l.qty),
        unitCost: String(l.unitCost || '0'),
        unitCostWithTax: String(l.unitCostWithTax || '0'),
        taxRate: String(l.taxRate || '0'),
        remark: l.remark || '',
      })),
    }
    if (isEdit.value) {
      await updateOtherInDoc(form.id, payload)
      ElMessage.success('其他入库单已更新')
    } else {
      await createOtherInDoc(payload)
      ElMessage.success('其他入库单已创建')
    }
    drawerVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: InvOtherInDoc) {
  await ElMessageBox.confirm(`确认审核其他入库单「${row.billNo}」？`, '审核确认', {
    type: 'warning',
  })
  await auditOtherInDoc(row.id)
  ElMessage.success('审核过账成功')
  await load()
}

async function handleUnaudit(row: InvOtherInDoc) {
  await ElMessageBox.confirm(`确认反审核其他入库单「${row.billNo}」？`, '反审核确认', {
    type: 'warning',
  })
  await unauditOtherInDoc(row.id)
  ElMessage.success('反审核成功')
  await load()
}

async function handleDelete(row: InvOtherInDoc) {
  await ElMessageBox.confirm(`确认删除单据「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteOtherInDoc(row.id)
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
  { key: 'warehouse', label: '入库仓库' },
  { key: 'reasonCode', label: '入库原因' },
  { key: 'bizDate', label: '业务日期' },
  { key: 'docStatus', label: '状态' },
  { key: 'totalQty', label: '总数量' },
  { key: 'totalAmount', label: '入库总金额(未税成本)' },
  { key: 'remark', label: '备注' },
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
} = useColumnConfig('inv.other_in.list', allListColumns)

// ==================== 行操作排版 ====================

type RowActionKey = 'edit' | 'audit' | 'unaudit' | 'delete'
interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActions(row: InvOtherInDoc): { inline: RowActionItem[]; more: RowActionItem[] } {
  const candidates: RowActionItem[] = []
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('inv:other_in:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if ((row.docStatus === 'draft' || row.docStatus === 'pending') && hasPerm('inv:other_in:audit')) {
    candidates.push({ key: 'audit', label: '审核过账', type: 'success' })
  }
  if (row.docStatus === 'approved' && hasPerm('inv:other_in:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  if (row.docStatus === 'draft' && hasPerm('inv:other_in:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }
  if (candidates.length <= 2) {
    return { inline: candidates, more: [] }
  }
  return { inline: candidates.slice(0, 1), more: candidates.slice(1) }
}

function triggerRowAction(row: InvOtherInDoc, key: RowActionKey) {
  if (key === 'edit') void openDetail(row, false)
  else if (key === 'audit') void handleAudit(row)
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
        <el-form-item label="仓库">
          <el-select
            v-model="query.warehouseId"
            clearable
            filterable
            placeholder="全部仓库"
            style="width: 170px"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="入库原因">
          <el-select v-model="query.reasonCode" clearable placeholder="全部原因" style="width: 140px">
            <el-option
              v-for="opt in OTHER_IN_REASON_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="单据编号">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="单号关键字"
            style="width: 150px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.docStatus" clearable placeholder="全部状态" style="width: 120px">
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
      <el-button v-perm="'inv:other_in:add'" type="primary" :icon="Plus" @click="openCreate">
        新增其他入库单
      </el-button>
    </template>

    <el-table v-loading="loading" :data="list" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="单据编号" width="170" fixed="left" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, true)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouse')" label="入库仓库" min-width="150" show-overflow-tooltip>
        <template #default="{ row }">
          {{ row.whName || whMap.get(row.warehouseId) || row.warehouseId }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('reasonCode')" label="入库原因" width="120">
        <template #default="{ row }">
          {{ metaOf(OTHER_IN_REASON_OPTIONS, row.reasonCode).label }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('bizDate')" label="业务日期" width="115" align="center">
        <template #default="{ row }">{{ formatDate(row.billDate || row.bizDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" label="总数量" width="100" align="right">
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ formatQty(row.totalQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('totalAmount')" label="入库总金额(未税成本)" width="120" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.totalAmount) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('remark')" prop="remark" label="备注" min-width="160" show-overflow-tooltip />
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
      title="其他入库单"
      :mode="readonlyMode ? 'view' : isEdit ? 'edit' : 'create'"
      bill-type="inv_other_in"
      :bill-id="currentDetail?.id || ''"
      :bill-no="form.billNo || currentDetail?.billNo || ''"
      :doc-status="currentDetail?.docStatus || ''"
      detail-tab-label="入库明细"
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
            <el-form-item label="入库仓库" required>
              <el-select v-model="form.warehouseId" filterable placeholder="选择仓库" class="w-full" @change="handleFormWhChange">
                <el-option
                  v-for="w in warehouses"
                  :key="w.id"
                  :label="`${w.whCode} ${w.whName}`"
                  :value="w.id"
                />
              </el-select>
            </el-form-item>
            <el-form-item label="入库原因" required>
              <el-select v-model="form.reasonCode" class="w-full">
                <el-option
                  v-for="opt in OTHER_IN_REASON_OPTIONS"
                  :key="opt.value"
                  :label="opt.label"
                  :value="opt.value"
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
        <div class="flex items-center gap-2">
          <el-button
            v-if="!readonlyMode"
            type="primary"
            plain
            size="small"
            @click="form.items.push(emptyLine())"
          >
            + 添加明细行
          </el-button>
          <TaxModeSwitch v-model="form.taxIncluded" :disabled="readonlyMode" @change="onTaxModeChange" />
        </div>
      </template>

      <el-table :data="form.items" border stripe size="small">
          <el-table-column label="物料" min-width="210">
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
          <el-table-column v-if="formLocEnabled || readonlyMode" label="库位" width="170">
            <template #default="{ row }">
              <span v-if="readonlyMode">{{ formatLocation(row.locationId) }}</span>
              <el-select
                v-else
                v-model="row.locationId"
                filterable
                clearable
                placeholder="选择库位"
                size="small"
                class="w-full"
              >
                <el-option
                  v-for="loc in formLocations"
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
                :warehouse-id="form.warehouseId"
                :track-mode="itemTrackMode(row)"
                :qty="row.qty"
                direction="in"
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
                :warehouse-id="form.warehouseId"
                :track-mode="itemTrackMode(row)"
                :qty="row.qty"
                direction="in"
                :disabled="readonlyMode"
              />
            </template>
          </el-table-column>
          <el-table-column label="数量" width="105">
            <template #default="{ row }">
              <el-input v-model="row.qty" :disabled="readonlyMode" size="small" />
            </template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" label="未税成本单价" width="115" align="right">
            <template #default="{ row, $index }">
              <el-input v-if="!readonlyMode && !form.taxIncluded" v-model="row.unitCost" size="small" />
              <span v-else class="tabular-nums text-gray-600">{{ formatMoney(localPricing.lines[$index]?.price ?? row.unitCost) }}</span>
            </template>
          </el-table-column>
          <el-table-column label="税率(%)" width="85" align="right">
            <template #default="{ row }">
              <el-input v-if="!readonlyMode" v-model="row.taxRate" size="small" />
              <span v-else class="tabular-nums">{{ row.taxRate ?? 0 }}%</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" label="含税成本单价" width="115" align="right">
            <template #default="{ row, $index }">
              <el-input v-if="!readonlyMode && form.taxIncluded" v-model="row.unitCostWithTax" size="small" />
              <span v-else class="tabular-nums text-gray-600">{{ formatMoney(localPricing.lines[$index]?.priceWithTax ?? row.unitCostWithTax) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" label="未税成本金额" width="115" align="right">
            <template #default="{ $index }">
              <span class="tabular-nums font-medium">{{ formatMoney(localPricing.lines[$index]?.amount) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" label="税额" width="95" align="right">
            <template #default="{ $index }">
              <span class="tabular-nums text-gray-500">{{ formatMoney(localPricing.lines[$index]?.taxAmount) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" label="含税成本金额" width="115" align="right">
            <template #default="{ $index }">
              <span class="tabular-nums text-blue-600">{{ formatMoney(localPricing.lines[$index]?.amountWithTax) }}</span>
            </template>
          </el-table-column>
          <el-table-column label="备注" min-width="110">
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

      <template v-if="canViewInvCost" #totals>
        <div class="text-gray-700">
          <span>未税成本合计：</span>
          <span class="font-semibold tabular-nums">¥{{ formatMoney(localPricing.amount) }}</span>
        </div>
        <div class="text-gray-500">
          <span>税额合计：</span>
          <span class="font-semibold tabular-nums">¥{{ formatMoney(localPricing.taxAmount) }}</span>
        </div>
        <div class="text-base text-blue-700">
          <span>含税成本合计：</span>
          <span class="font-bold tabular-nums">¥{{ formatMoney(localPricing.amountWithTax) }}</span>
        </div>
      </template>
    </DocFormDrawer>
    </template>
  </ListPageLayout>
</template>
