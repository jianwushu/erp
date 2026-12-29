<script setup lang="ts">
/**
 * 库存选择弹窗（SCM 通用，供销售/采购/生产等录单页快速查询库存并批量加入明细）。
 *
 * - 行粒度为「仓库 + 物料」汇总（现存/预留/可用/在途），与单据行只记录 itemId + warehouseId 的口径一致；
 * - 数据来源由调用方注入 fetcher（各模块聚合只读接口），不要求调用方具备 inv:stock:list 权限；
 * - 多选 + 每行「本次数量」，确认后一次性返回 [{ warehouseId, itemId, qty }]，合并/累加由调用方处理。
 */
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Search } from '@element-plus/icons-vue'

export interface StockPickOption {
  warehouseId: string
  whCode?: string
  whName?: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
  onHandQty: string
  reservedQty: string
  availableQty: string
  inTransitQty: string
}

export interface StockPickQuery {
  keyword?: string
  warehouseId?: string
  itemId?: string
  onlyNonZero?: boolean
  page?: number
  pageSize?: number
}

export type StockPickFetcher = (
  params: StockPickQuery,
) => Promise<{ list: StockPickOption[]; total: number }>

export interface StockPickLine {
  warehouseId: string
  itemId: string
  qty: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
}

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    fetcher: StockPickFetcher
    /** 默认仓库（通常取表头发货仓）；空表示全部仓库 */
    warehouseId?: string
    warehouses?: { id: string; whName: string }[]
    /** 仅查询指定物料（行内「明细」入口） */
    itemId?: string
    /** 指定物料的展示名（编码 + 名称），用于在弹窗中回显当前过滤的物料 */
    itemLabel?: string
    /** 是否允许勾选加入（查看模式为 false） */
    selectable?: boolean
  }>(),
  {
    warehouseId: '',
    warehouses: () => [],
    itemId: '',
    itemLabel: '',
    selectable: true,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'confirm', lines: StockPickLine[]): void
}>()

const { t } = useI18n()

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

function fmtQty(v?: string | number | null): string {
  if (v === undefined || v === null || v === '') return '0'
  const n = Number(v)
  return Number.isFinite(n) ? Number(n.toFixed(4)).toString() : String(v)
}

const loading = ref(false)
const rows = ref<StockPickOption[]>([])
const total = ref(0)
const filter = reactive({
  keyword: '',
  warehouseId: '',
  onlyNonZero: true,
  page: 1,
  pageSize: 10,
})
const itemOnly = ref('')

/** 已选行：key = `${warehouseId}:${itemId}`，value = 本次数量 */
const selected = reactive<Record<string, string>>({})
/** 缓存已选行物料元信息，避免翻页或超出表单前500条下拉时丢失展示名 */
const selectedMeta = reactive<Record<string, Pick<StockPickOption, 'itemCode' | 'itemName' | 'spec' | 'unitName'>>>({})

function keyOf(row: { warehouseId: string; itemId: string }): string {
  return `${row.warehouseId}:${row.itemId}`
}

function isSelected(row: StockPickOption): boolean {
  return keyOf(row) in selected
}

function toggleRow(row: StockPickOption) {
  const k = keyOf(row)
  if (k in selected) {
    delete selected[k]
    delete selectedMeta[k]
  } else {
    selected[k] = '1'
    selectedMeta[k] = {
      itemCode: row.itemCode,
      itemName: row.itemName,
      spec: row.spec,
      unitName: row.unitName,
    }
  }
}

const selectedRows = computed(() => rows.value.filter((r) => isSelected(r)))
const selectedCount = computed(() => Object.keys(selected).length)
const selectedQtyTotal = computed(() =>
  Object.values(selected).reduce((acc, q) => acc + (Number(q) || 0), 0),
)
const allChecked = computed(
  () => rows.value.length > 0 && rows.value.every((r) => isSelected(r)),
)
const someChecked = computed(() => selectedRows.value.length > 0 && !allChecked.value)

function toggleAll(checked: boolean) {
  if (checked) {
    for (const r of rows.value) {
      const k = keyOf(r)
      if (!isSelected(r)) {
        selected[k] = '1'
        selectedMeta[k] = {
          itemCode: r.itemCode,
          itemName: r.itemName,
          spec: r.spec,
          unitName: r.unitName,
        }
      }
    }
  } else {
    for (const r of rows.value) {
      const k = keyOf(r)
      delete selected[k]
      delete selectedMeta[k]
    }
  }
}

async function load() {
  loading.value = true
  try {
    const res = await props.fetcher({
      keyword: filter.keyword.trim() || undefined,
      warehouseId: filter.warehouseId || undefined,
      itemId: itemOnly.value || undefined,
      onlyNonZero: filter.onlyNonZero,
      page: filter.page,
      pageSize: filter.pageSize,
    })
    rows.value = res.list || []
    total.value = res.total || 0
  } catch (e: any) {
    rows.value = []
    total.value = 0
    ElMessage.error(e?.message || t('scm.stockPicker.msgLoadFailed'))
  } finally {
    loading.value = false
  }
}

function handleSearch() {
  filter.page = 1
  void load()
}

function handleWarehouseChange() {
  filter.page = 1
  void load()
}

function handlePageChange(p: number) {
  filter.page = p
  void load()
}

function handleSizeChange(s: number) {
  filter.pageSize = s
  filter.page = 1
  void load()
}

function clearItemOnly() {
  itemOnly.value = ''
  handleSearch()
}

function initAndLoad() {
  filter.keyword = ''
  filter.warehouseId = props.warehouseId || ''
  filter.onlyNonZero = true
  filter.page = 1
  itemOnly.value = props.itemId || ''
  for (const k of Object.keys(selected)) delete selected[k]
  for (const k of Object.keys(selectedMeta)) delete selectedMeta[k]
  void load()
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) initAndLoad()
  },
)

function handleConfirm() {
  const lines: StockPickLine[] = []
  for (const [k, qty] of Object.entries(selected)) {
    const n = Number(qty)
    if (!Number.isFinite(n) || n <= 0) {
      ElMessage.warning(t('scm.stockPicker.msgQtyMustGtZero'))
      return
    }
    const [warehouseId, itemId] = k.split(':')
    const meta = selectedMeta[k]
    lines.push({
      warehouseId,
      itemId,
      qty: String(qty).trim(),
      itemCode: meta?.itemCode,
      itemName: meta?.itemName,
      spec: meta?.spec,
      unitName: meta?.unitName,
    })
  }
  if (!lines.length) {
    ElMessage.warning(t('scm.stockPicker.msgSelectItemsFirst'))
    return
  }
  emit('confirm', lines)
  visible.value = false
}

function secondaryDiff(row: StockPickOption): boolean {
  const onHand = Number(row.onHandQty || 0)
  const reserved = Number(row.reservedQty || 0)
  const avail = Number(row.availableQty || 0)
  return reserved > 0 || Number(row.inTransitQty || 0) > 0 || Math.abs(onHand - reserved - avail) > 1e-9
}
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="t('scm.stockPicker.title')"
    width="min(1260px, 92vw)"
    top="6vh"
    :close-on-click-modal="false"
    append-to-body
  >
    <div class="flex flex-wrap items-center gap-2">
      <el-select
        v-model="filter.warehouseId"
        :placeholder="t('scm.stockPicker.allWarehouses')"
        clearable
        filterable
        style="width: 190px"
        @change="handleWarehouseChange"
      >
        <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
      </el-select>
      <el-input
        v-model="filter.keyword"
        :placeholder="t('scm.stockPicker.keywordPlaceholder')"
        clearable
        style="width: 260px"
        :disabled="Boolean(itemOnly)"
        @keyup.enter="handleSearch"
      >
        <template #prefix><el-icon><Search /></el-icon></template>
      </el-input>
      <el-button type="primary" :icon="Search" :disabled="Boolean(itemOnly)" @click="handleSearch">
        {{ t('scm.stockPicker.btnSearch') }}
      </el-button>
      <el-checkbox v-model="filter.onlyNonZero" @change="handleSearch">
        {{ t('scm.stockPicker.onlyNonZero') }}
      </el-checkbox>
      <el-tag v-if="itemOnly" closable type="info" size="small" @close="clearItemOnly">
        {{
          itemLabel
            ? t('scm.stockPicker.currentLineItemOnlyWithLabel', { label: itemLabel })
            : t('scm.stockPicker.currentLineItemOnly')
        }}
      </el-tag>
    </div>

    <el-table
      v-loading="loading"
      :data="rows"
      border
      stripe
      size="small"
      class="mt-3"
      max-height="420"
    >
      <el-table-column v-if="selectable" width="46" align="center">
        <template #header>
          <el-checkbox
            :model-value="allChecked"
            :indeterminate="someChecked"
            :disabled="!rows.length"
            @change="toggleAll(Boolean($event))"
          />
        </template>
        <template #default="{ row }">
          <el-checkbox :model-value="isSelected(row)" @change="toggleRow(row)" />
        </template>
      </el-table-column>
      <el-table-column :label="t('scm.stockPicker.colWarehouse')" min-width="110" show-overflow-tooltip>
        <template #default="{ row }">{{ row.whName || '-' }}</template>
      </el-table-column>
      <el-table-column :label="t('scm.stockPicker.colItemCode')" width="130" show-overflow-tooltip>
        <template #default="{ row }">{{ row.itemCode || '-' }}</template>
      </el-table-column>
      <el-table-column :label="t('scm.stockPicker.colItemName')" min-width="150" show-overflow-tooltip>
        <template #default="{ row }">{{ row.itemName || '-' }}</template>
      </el-table-column>
      <el-table-column :label="t('scm.stockPicker.colSpec')" min-width="110" show-overflow-tooltip>
        <template #default="{ row }">{{ row.spec || '-' }}</template>
      </el-table-column>
      <el-table-column :label="t('scm.stockPicker.colUnit')" width="65" align="center">
        <template #default="{ row }">{{ row.unitName || '-' }}</template>
      </el-table-column>
      <el-table-column :label="t('scm.stockPicker.colOnHand')" width="90" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ fmtQty(row.onHandQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('scm.stockPicker.colReserved')" width="85" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ fmtQty(row.reservedQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('scm.stockPicker.colAvailable')" width="95" align="right">
        <template #default="{ row }">
          <el-tooltip
            placement="top"
            :content="
              t('scm.stockPicker.stockBreakdownTooltip', {
                onHand: fmtQty(row.onHandQty),
                reserved: fmtQty(row.reservedQty),
                available: fmtQty(row.availableQty),
                inTransit: fmtQty(row.inTransitQty),
              })
            "
          >
            <span
              class="font-medium tabular-nums"
              :class="Number(row.availableQty) > 0 ? 'text-emerald-700' : 'text-red-600'"
            >
              {{ fmtQty(row.availableQty) }}
            </span>
          </el-tooltip>
          <div v-if="secondaryDiff(row)" class="text-[11px] leading-tight text-gray-400">
            {{ t('scm.stockPicker.onHandDiffAvailable') }}
          </div>
        </template>
      </el-table-column>
      <el-table-column :label="t('scm.stockPicker.colInTransit')" width="85" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ fmtQty(row.inTransitQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="selectable" :label="t('scm.stockPicker.colPickQty')" width="110" align="right">
        <template #default="{ row }">
          <el-input
            v-model="selected[keyOf(row)]"
            size="small"
            :disabled="!isSelected(row)"
            placeholder="-"
          />
        </template>
      </el-table-column>
    </el-table>

    <div class="mt-3 flex items-center justify-between">
      <div class="text-xs text-gray-500">
        <template v-if="selectable">
          {{ t('scm.stockPicker.selectedSummaryBefore') }}<b class="text-gray-700">{{ selectedCount }}</b>{{ t('scm.stockPicker.selectedSummaryMiddle') }}<b class="text-gray-700">{{ fmtQty(selectedQtyTotal) }}</b>
          <span class="ml-2 text-gray-400">{{ t('scm.stockPicker.selectedSummaryTip') }}</span>
        </template>
        <template v-else>{{ t('scm.stockPicker.viewOnlyHint') }}</template>
      </div>
      <el-pagination
        :current-page="filter.page"
        :page-size="filter.pageSize"
        :total="total"
        :page-sizes="[10, 20, 50]"
        layout="total, sizes, prev, pager, next"
        small
        background
        @current-change="handlePageChange"
        @size-change="handleSizeChange"
      />
    </div>

    <template #footer>
      <el-button @click="visible = false">
        {{ selectable ? t('scm.stockPicker.btnCancel') : t('scm.stockPicker.btnClose') }}
      </el-button>
      <el-button v-if="selectable" type="primary" :disabled="!selectedCount" @click="handleConfirm">
        {{
          selectedCount
            ? t('scm.stockPicker.btnAddLinesCount', { count: selectedCount })
            : t('scm.stockPicker.btnAddLines')
        }}
      </el-button>
    </template>
  </el-dialog>
</template>
