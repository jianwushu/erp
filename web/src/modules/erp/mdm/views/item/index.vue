<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  FieldLabel,
  ImageGallery,
  ImpExpDialog,
  ListPageLayout,
  PrintDialog,
  sortNumeric,
  useColumnConfig,
  useFieldPerm,
  usePrintRegistry,
  type ColumnDef,
  type GalleryItem,
} from '@/erp-kit'
import { exportProvider } from '@/modules/platform/api'
import {
  createItem,
  deleteItem,
  deleteItemMedia,
  getItem,
  ITEM_TYPE_OPTIONS,
  labelOf,
  listItems,
  listMdmOptions,
  SUPPLY_TYPE_OPTIONS,
  TRACK_MODE_OPTIONS,
  updateItem,
  updateItemStatus,
  uploadItemMedia,
  type MdmCategory,
  type MdmItem,
  type MdmItemImage,
  type MdmItemUom,
  type MdmTaxRate,
  type MdmUnit,
  type MdmWarehouse,
} from '@/modules/erp/mdm/api'

const { t } = useI18n()
const { canViewPurPrice, canViewSalPrice, canViewInvCost } = useFieldPerm()
const { canPrint } = usePrintRegistry()
const canPrintItemLabel = computed(() => canPrint('mdm.item_label'))

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  MdmItem,
  {
    keyword: string
    categoryId: string
    itemType: string
    supplyType: string
    needInspect: string
    status: string
  }
>(listItems, {
  keyword: '',
  categoryId: '',
  itemType: '',
  supplyType: '',
  needInspect: '',
  status: '',
})

const categories = ref<MdmCategory[]>([])
const units = ref<MdmUnit[]>([])
const taxRates = ref<MdmTaxRate[]>([])
const warehouses = ref<MdmWarehouse[]>([])

const router = useRouter()
const importVisible = ref(false)
const exporting = ref(false)
const labelPrintVisible = ref(false)
const labelPrintIds = ref<string[]>([])

function openItemLabelPrint(row: MdmItem) {
  labelPrintIds.value = [row.id]
  labelPrintVisible.value = true
}

function canHaveBom(item: { itemType?: string; supplyType?: string; bomCount?: number }): boolean {
  if ((item.bomCount || 0) > 0) return true
  if (item.itemType === 'service') return false
  return (
    item.supplyType === 'make' ||
    item.supplyType === 'outsource' ||
    item.itemType === 'finished' ||
    item.itemType === 'semi'
  )
}

function goBomMenu(row: MdmItem) {
  router.push({ path: '/mdm/bom', query: { parentItemId: row.id } })
}

const drawerVisible = ref(false)
const drawerTab = ref('basic')
const saving = ref(false)
const isEdit = ref(false)

const form = reactive({
  id: '',
  itemCode: '',
  itemName: '',
  spec: '',
  model: '',
  barcode: '',
  categoryId: '' as string | null,
  itemType: 'raw',
  needStock: true,
  supplyType: 'buy',
  baseUnitId: '',
  trackMode: 'none',
  enableExpiry: false,
  shelfLifeDays: 0,
  needInspect: false,
  safetyStock: '0',
  minStock: '0',
  maxStock: '0',
  leadTimeDays: 0,
  refPurPrice: '0',
  refSalPrice: '0',
  stdCost: '0',
  stdLaborCost: '0',
  stdOverheadCost: '0',
  defaultTaxRateId: '' as string | null,
  defaultWhId: '' as string | null,
  status: 'active',
  remark: '',
  uoms: [] as MdmItemUom[],
})

const galleryItems = ref<GalleryItem[]>([])

function buildCategoryTree(flat: MdmCategory[]): MdmCategory[] {
  if (flat.some((item) => item.children && item.children.length > 0)) return flat
  const map = new Map<string, MdmCategory>()
  const roots: MdmCategory[] = []
  for (const item of flat) map.set(item.id, { ...item, children: [] })
  for (const node of map.values()) {
    if (node.parentId && map.has(node.parentId)) {
      map.get(node.parentId)!.children!.push(node)
    } else {
      roots.push(node)
    }
  }
  return roots
}

const categoryTree = computed(() => buildCategoryTree(categories.value))

const itemFormCategoryTree = computed(() => {
  const filterOutAll = (nodes: MdmCategory[]): MdmCategory[] =>
    nodes
      .filter((n) => n.catCode.trim().toUpperCase() !== 'ALL')
      .map((n) => ({
        ...n,
        children: n.children?.length ? filterOutAll(n.children) : [],
      }))
  return filterOutAll(categoryTree.value)
})

const unitNameMap = computed(() => {
  const m = new Map<string, string>()
  for (const u of units.value) m.set(u.id, u.unitName)
  return m
})

const categoryMap = computed(() => {
  const m = new Map<string, MdmCategory>()
  const walk = (nodes: MdmCategory[]) => {
    for (const n of nodes) {
      m.set(n.id, n)
      if (n.children?.length) walk(n.children)
    }
  }
  walk(categories.value)
  return m
})

const categoryNameMap = computed(() => {
  const m = new Map<string, string>()
  for (const [id, n] of categoryMap.value) m.set(id, n.catName)
  return m
})

const itemCodePlaceholder = computed(() => {
  if (!isEdit.value && form.categoryId) {
    const cat = categoryMap.value.get(form.categoryId)
    const prefix = (cat?.codePrefix || cat?.catCode || '').trim()
    if (prefix) {
      const now = new Date()
      const yyyy = String(now.getFullYear())
      const MM = String(now.getMonth() + 1).padStart(2, '0')
      const dd = String(now.getDate()).padStart(2, '0')
      let datePart = ''
      if (cat?.dateFmt === 'yyyyMMdd') datePart = `${yyyy}${MM}${dd}`
      else if (cat?.dateFmt === 'yyyyMM') datePart = `${yyyy}${MM}`
      else if (cat?.dateFmt === 'yyyy') datePart = yyyy
      const len = Math.min(10, Math.max(2, Number(cat?.seqLen) || 4))
      const sample = `${prefix}${datePart}${'1'.padStart(len, '0')}`
      return t('mdm.item.codeAutoPlaceholder', { sample })
    }
  }
  return t('mdm.item.codePlaceholder')
})

async function loadOptions() {
  const opts = await listMdmOptions(['categories', 'units', 'taxRates', 'warehouses'])
  categories.value = opts.categories || []
  units.value = opts.units || []
  taxRates.value = opts.taxRates || []
  warehouses.value = opts.warehouses || []
}

const editingCategoryCache = ref<MdmCategory[]>([])

function resetForm() {
  editingCategoryCache.value = []
  Object.assign(form, {
    id: '',
    itemCode: '',
    itemName: '',
    spec: '',
    model: '',
    barcode: '',
    categoryId: null,
    itemType: 'raw',
    needStock: true,
    supplyType: 'buy',
    baseUnitId: units.value[0]?.id || '',
    trackMode: 'none',
    enableExpiry: false,
    shelfLifeDays: 0,
    needInspect: false,
    safetyStock: '0',
    minStock: '0',
    maxStock: '0',
    leadTimeDays: 0,
    refPurPrice: '0',
    refSalPrice: '0',
    stdCost: '0',
    stdLaborCost: '0',
    stdOverheadCost: '0',
    defaultTaxRateId: taxRates.value.find((t) => t.isDefault)?.id || null,
    defaultWhId: null,
    status: 'active',
    remark: '',
    uoms: [],
  })
  galleryItems.value = []
}

function handleNeedStockChange(val: string | number | boolean) {
  const enabled = Boolean(val)
  form.needStock = enabled
  if (!enabled) {
    form.defaultWhId = null
    form.trackMode = 'none'
    form.enableExpiry = false
    form.shelfLifeDays = 0
  }
}

function handleItemTypeChange(val: string) {
  if (val === 'service') {
    handleNeedStockChange(false)
  }
}

function openCreate() {
  isEdit.value = false
  drawerTab.value = 'basic'
  resetForm()
  drawerVisible.value = true
}

async function openEdit(row: MdmItem) {
  isEdit.value = true
  drawerTab.value = 'basic'
  if (!categories.value.length || !units.value.length) {
    await loadOptions()
  }
  const detail = await getItem(row.id)
  const resolvedCategoryId = detail.categoryId || row.categoryId || null
  const resolvedCategoryName = detail.categoryName || row.categoryName || ''
  if (resolvedCategoryId && !categoryNameMap.value.has(resolvedCategoryId) && resolvedCategoryName) {
    editingCategoryCache.value = [
      {
        id: resolvedCategoryId,
        catCode: '',
        catName: resolvedCategoryName,
        sort: 0,
      },
    ]
  } else {
    editingCategoryCache.value = []
  }
  Object.assign(form, {
    id: detail.id,
    itemCode: detail.itemCode,
    itemName: detail.itemName,
    spec: detail.spec ?? row.spec ?? '',
    model: detail.model ?? row.model ?? '',
    barcode: detail.barcode || '',
    categoryId: resolvedCategoryId,
    itemType: detail.itemType || 'raw',
    needStock: detail.needStock !== false,
    supplyType: detail.supplyType || 'buy',
    baseUnitId: detail.baseUnitId || '',
    trackMode: detail.trackMode || 'none',
    enableExpiry: !!detail.enableExpiry,
    shelfLifeDays: detail.shelfLifeDays ?? 0,
    needInspect: !!detail.needInspect,
    safetyStock: String(detail.safetyStock ?? '0'),
    minStock: String(detail.minStock ?? '0'),
    maxStock: String(detail.maxStock ?? '0'),
    leadTimeDays: detail.leadTimeDays ?? 0,
    refPurPrice: detail.refPurPrice != null ? String(detail.refPurPrice) : '0',
    refSalPrice: detail.refSalPrice != null ? String(detail.refSalPrice) : '0',
    stdCost: detail.stdCost != null ? String(detail.stdCost) : '0',
    stdLaborCost: detail.stdLaborCost != null ? String(detail.stdLaborCost) : '0',
    stdOverheadCost: detail.stdOverheadCost != null ? String(detail.stdOverheadCost) : '0',
    defaultTaxRateId: detail.defaultTaxRateId || null,
    defaultWhId: detail.defaultWhId || null,
    status: detail.status || 'active',
    remark: detail.remark || '',
    uoms: (detail.uoms || []).map((u) => ({
      ...u,
      conversionRate: String(u.conversionRate ?? '1'),
    })),
  })
  galleryItems.value = (detail.images || []).map((img) => ({
    fileId: img.fileId,
    origName: img.origName || img.fileId,
    mimeType: img.mimeType || 'image/png',
    sizeBytes: img.sizeBytes,
    tag: img.tag || 'appearance',
    isCover: !!img.isCover,
  }))
  drawerVisible.value = true
}

function addUomRow() {
  form.uoms.push({
    unitId: '',
    conversionRate: '1',
    barcode: '',
    isPurDefault: false,
    isSalDefault: false,
  })
}

async function save() {
  if (!form.itemName.trim()) {
    ElMessage.warning(t('mdm.item.requiredMsg'))
    return
  }
  if (!form.itemCode.trim() && (isEdit.value || !form.categoryId)) {
    ElMessage.warning(t('mdm.item.codeOrCategoryRequiredMsg'))
    return
  }
  if (!form.baseUnitId) {
    ElMessage.warning(t('mdm.item.baseUnitRequiredMsg'))
    return
  }

  const images: MdmItemImage[] = galleryItems.value.map((g, idx) => ({
    fileId: g.fileId,
    origName: g.origName,
    mimeType: g.mimeType,
    sizeBytes: g.sizeBytes,
    tag: g.tag,
    isCover: !!g.isCover,
    sort: idx,
  }))
  const cover = images.find((i) => i.isCover) || images[0]

  const payload: Partial<MdmItem> = {
    itemCode: form.itemCode.trim(),
    itemName: form.itemName.trim(),
    spec: form.spec.trim(),
    model: form.model.trim(),
    barcode: form.barcode.trim(),
    categoryId: form.categoryId || null,
    itemType: form.itemType,
    needStock: form.needStock,
    supplyType: form.supplyType,
    baseUnitId: form.baseUnitId,
    trackMode: form.needStock ? form.trackMode : 'none',
    enableExpiry: form.needStock ? form.enableExpiry : false,
    shelfLifeDays: form.needStock && form.enableExpiry ? Number(form.shelfLifeDays) || 0 : 0,
    needInspect: form.needInspect,
    safetyStock: form.safetyStock || '0',
    minStock: form.minStock || '0',
    maxStock: form.maxStock || '0',
    leadTimeDays: Number(form.leadTimeDays) || 0,
    defaultTaxRateId: form.defaultTaxRateId || null,
    defaultWhId: form.needStock ? form.defaultWhId || null : null,
    coverFileId: cover ? cover.fileId : null,
    status: form.status,
    remark: form.remark.trim(),
    uoms: form.uoms
      .filter((u) => u.unitId && u.unitId !== form.baseUnitId)
      .map((u) => ({
        unitId: u.unitId,
        conversionRate: String(u.conversionRate || '1'),
        barcode: (u.barcode || '').trim(),
        isPurDefault: !!u.isPurDefault,
        isSalDefault: !!u.isSalDefault,
      })),
    images,
  }

  if (canViewPurPrice.value) {
    payload.refPurPrice = form.refPurPrice || '0'
  }
  if (canViewSalPrice.value) {
    payload.refSalPrice = form.refSalPrice || '0'
  }
  if (canViewInvCost.value) {
    payload.stdCost = form.stdCost || '0'
    payload.stdLaborCost = form.stdLaborCost || '0'
    payload.stdOverheadCost = form.stdOverheadCost || '0'
  }

  saving.value = true
  try {
    if (isEdit.value) {
      await updateItem(form.id, payload)
      ElMessage.success(t('mdm.item.updated'))
    } else {
      await createItem(payload)
      ElMessage.success(t('mdm.item.created'))
    }
    drawerVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleToggleStatus(row: MdmItem) {
  const nextStatus = row.status === 'active' ? 'inactive' : 'active'
  const actionLabel = nextStatus === 'active' ? t('mdm.common.enable') : t('mdm.common.disable')
  await ElMessageBox.confirm(
    `确认${actionLabel}物料 ${row.itemCode}（${row.itemName}）？`,
    actionLabel,
    { type: 'warning' },
  )
  await updateItemStatus(row.id, nextStatus)
  row.status = nextStatus
  ElMessage.success(nextStatus === 'active' ? t('mdm.common.enabled') : t('mdm.common.disabled'))
}

async function handleDelete(row: MdmItem) {
  await ElMessageBox.confirm(t('mdm.item.deleteConfirm', { code: row.itemCode, name: row.itemName }), t('mdm.common.deleteConfirmTitle'), {
    type: 'warning',
  })
  await deleteItem(row.id)
  ElMessage.success(t('mdm.common.deleted'))
  await load()
}

async function handleExport() {
  exporting.value = true
  try {
    const res = await exportProvider('mdm.item', { ...query })
    if (res.async) ElMessage.info(t('mdm.common.exportSubmitted'))
  } finally {
    exporting.value = false
  }
}

const allListColumnDefs: ColumnDef[] = [
  { key: 'itemCode', get label() { return t('mdm.item.code') }, locked: true },
  { key: 'itemName', get label() { return t('mdm.item.name') } },
  { key: 'spec', get label() { return t('mdm.item.spec') } },
  { key: 'model', get label() { return t('mdm.item.model') } },
  { key: 'category', get label() { return t('mdm.common.category') } },
  { key: 'itemType', get label() { return t('mdm.item.itemTypeShort') } },
  { key: 'supplyType', get label() { return t('mdm.item.supplyTypeShort') } },
  { key: 'baseUnit', get label() { return t('mdm.item.unitShort') } },
  { key: 'bom', get label() { return t('mdm.item.bomConfig') } },
  { key: 'trackMode', get label() { return t('mdm.item.trackShort') } },
  { key: 'needInspect', get label() { return t('mdm.item.needInspect') } },
  { key: 'refPurPrice', get label() { return t('mdm.item.refPurPrice') } },
  { key: 'refSalPrice', get label() { return t('mdm.item.refSalPrice') } },
  { key: 'stdCost', get label() { return t('mdm.item.stdCost') } },
  { key: 'status', get label() { return t('mdm.common.status') } },
]

const listColumns = computed(() =>
  allListColumnDefs.filter((c) => {
    if (c.key === 'refPurPrice') return canViewPurPrice.value
    if (c.key === 'refSalPrice') return canViewSalPrice.value
    if (c.key === 'stdCost') return canViewInvCost.value
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mdm.item.list', allListColumnDefs)

onMounted(() => {
  loadOptions()
  load()
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="listColumns"
    :total="total"
    @refresh="load"
    @page-change="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item :label="t('mdm.common.keyword')">
          <el-input
            v-model="query.keyword"
            :placeholder="t('mdm.item.keywordPlaceholder')"
            clearable
            style="width: 240px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item :label="t('mdm.item.category')">
          <el-tree-select
            v-model="query.categoryId"
            :data="categoryTree"
            node-key="id"
            :props="{ value: 'id', label: 'catName', children: 'children' }"
            check-strictly
            clearable
            :placeholder="t('mdm.common.all')"
            style="width: 150px"
          />
        </el-form-item>
        <el-form-item :label="t('mdm.item.itemType')">
          <el-select v-model="query.itemType" :placeholder="t('mdm.common.all')" clearable style="width: 115px">
            <el-option
              v-for="opt in ITEM_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('mdm.item.supplyType')">
          <el-select v-model="query.supplyType" :placeholder="t('mdm.common.all')" clearable style="width: 105px">
            <el-option
              v-for="opt in SUPPLY_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('mdm.item.needInspect')">
          <el-select v-model="query.needInspect" :placeholder="t('mdm.common.all')" clearable style="width: 95px">
            <el-option :label="t('mdm.item.inspectRequired')" value="true" />
            <el-option :label="t('mdm.item.inspectExempt')" value="false" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('mdm.common.status')">
          <el-select v-model="query.status" :placeholder="t('mdm.common.all')" clearable style="width: 95px">
            <el-option :label="t('mdm.common.enabled')" value="active" />
            <el-option :label="t('mdm.common.disabled')" value="inactive" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('mdm.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('mdm.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mdm:item:add'" type="primary" :icon="Plus" @click="openCreate">
        {{ t('mdm.item.add') }}
      </el-button>
      <el-button v-perm="'mdm:item:import'" :icon="Upload" @click="importVisible = true">
        {{ t('mdm.common.import') }}
      </el-button>
      <el-button
        v-perm="'mdm:item:export'"
        :icon="Download"
        :loading="exporting"
        @click="handleExport"
      >
        {{ t('mdm.common.export') }}
      </el-button>
    </template>

    <el-table v-loading="loading" :data="list" height="100%" border stripe>
      <el-table-column
        v-if="isListColVisible('itemCode')"
        prop="itemCode"
        :label="t('mdm.item.code')"
        width="135"
        fixed="left"
        sortable
      />
      <el-table-column
        v-if="isListColVisible('itemName')"
        prop="itemName"
        :label="t('mdm.item.name')"
        min-width="170"
        sortable
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isListColVisible('spec')"
        prop="spec"
        :label="t('mdm.item.spec')"
        min-width="130"
        sortable
        show-overflow-tooltip
      >
        <template #default="{ row }">
          {{ row.spec || '-' }}
        </template>
      </el-table-column>
      <el-table-column
        v-if="isListColVisible('model')"
        prop="model"
        :label="t('mdm.item.model')"
        min-width="120"
        sortable
        show-overflow-tooltip
      >
        <template #default="{ row }">
          {{ row.model || '-' }}
        </template>
      </el-table-column>
      <el-table-column
        v-if="isListColVisible('category')"
        prop="categoryName"
        :label="t('mdm.common.category')"
        min-width="110"
        sortable
        show-overflow-tooltip
      >
        <template #default="{ row }">
          {{ row.categoryName || (row.categoryId ? categoryNameMap.get(row.categoryId) : '-') || '-' }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('itemType')" prop="itemType" :label="t('mdm.item.itemTypeShort')" width="85" align="center" sortable>
        <template #default="{ row }">
          <el-tag size="small" type="info">{{ labelOf(ITEM_TYPE_OPTIONS, row.itemType) }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplyType')" prop="supplyType" :label="t('mdm.item.supplyTypeShort')" width="75" align="center" sortable>
        <template #default="{ row }">
          {{ labelOf(SUPPLY_TYPE_OPTIONS, row.supplyType) }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('baseUnit')" prop="baseUnitName" :label="t('mdm.item.unitShort')" width="75" align="center" sortable>
        <template #default="{ row }">
          {{ row.baseUnitName || unitNameMap.get(row.baseUnitId) || '-' }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('bom')" prop="bomCount" :label="t('mdm.item.bomConfig')" width="138" align="center" sortable>
        <template #default="{ row }">
          <template v-if="canHaveBom(row)">
            <el-button
              v-if="hasPerm('mdm:bom:list')"
              link
              :type="(row.bomCount || 0) > 0 ? 'primary' : 'info'"
              size="small"
              @click="goBomMenu(row)"
            >
              <template v-if="(row.bomCount || 0) > 0">
                {{ t('mdm.item.bomCount', { count: row.bomCount }) }}{{ row.defaultBomVersion ? ` · ${row.defaultBomVersion}` : '' }}
              </template>
              <template v-else>{{ t('mdm.item.goBom') }}</template>
            </el-button>
            <span v-else class="text-xs text-gray-400">{{ t('mdm.item.bomCount', { count: row.bomCount || 0 }) }}</span>
          </template>
          <span v-else class="text-xs text-gray-300">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('trackMode')" prop="trackMode" :label="t('mdm.item.trackShort')" width="85" align="center" sortable>
        <template #default="{ row }">
          {{ labelOf(TRACK_MODE_OPTIONS, row.trackMode) }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('needInspect')" prop="needInspect" :label="t('mdm.item.needInspect')" width="85" align="center" sortable>
        <template #default="{ row }">
          <el-tag size="small" :type="row.needInspect ? 'warning' : 'info'">
            {{ row.needInspect ? t('mdm.item.inspectRequired') : t('mdm.item.inspectExempt') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column
        v-if="canViewPurPrice && isListColVisible('refPurPrice')"
        prop="refPurPrice"
        :label="t('mdm.item.refPurPrice')"
        width="105"
        align="right"
        sortable
        :sort-method="sortNumeric('refPurPrice')"
      >
        <template #default="{ row }">
          <span class="tabular-nums">{{ row.refPurPrice ?? '-' }}</span>
        </template>
      </el-table-column>
      <el-table-column
        v-if="canViewSalPrice && isListColVisible('refSalPrice')"
        prop="refSalPrice"
        :label="t('mdm.item.refSalPrice')"
        width="105"
        align="right"
        sortable
        :sort-method="sortNumeric('refSalPrice')"
      >
        <template #default="{ row }">
          <span class="tabular-nums">{{ row.refSalPrice ?? '-' }}</span>
        </template>
      </el-table-column>
      <el-table-column
        v-if="canViewInvCost && isListColVisible('stdCost')"
        prop="stdCost"
        :label="t('mdm.item.stdCost')"
        width="100"
        align="right"
        sortable
        :sort-method="sortNumeric('stdCost')"
      >
        <template #default="{ row }">
          <span class="tabular-nums">{{ row.stdCost ?? '-' }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" prop="status" :label="t('mdm.common.status')" width="80" align="center" sortable>
        <template #default="{ row }">
          <el-tag
            v-if="hasPerm('mdm:item:edit')"
            :type="row.status === 'active' ? 'success' : 'info'"
            size="small"
            class="cursor-pointer"
            @click="handleToggleStatus(row)"
          >
            {{ row.status === 'active' ? t('mdm.common.enabled') : t('mdm.common.disabled') }}
          </el-tag>
          <el-tag
            v-else
            :type="row.status === 'active' ? 'success' : 'info'"
            size="small"
          >
            {{ row.status === 'active' ? t('mdm.common.enabled') : t('mdm.common.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('mdm.common.actions')" width="168" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-if="canPrintItemLabel" link type="success" @click="openItemLabelPrint(row)">
              标签
            </el-button>
            <el-button v-perm="'mdm:item:edit'" link type="primary" @click="openEdit(row)">
              {{ t('mdm.common.edit') }}
            </el-button>
            <el-button v-perm="'mdm:item:remove'" link type="danger" @click="handleDelete(row)">
              {{ t('mdm.common.delete') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <PrintDialog
        v-if="canPrintItemLabel"
        v-model="labelPrintVisible"
        biz-type="mdm.item_label"
        :ids="labelPrintIds"
        title="物料标签打印"
      />
      <el-drawer
        v-model="drawerVisible"
        :title="isEdit ? t('mdm.item.editTitle', { code: form.itemCode }) : t('mdm.item.createTitle')"
        size="820px"
        destroy-on-close
      >
      <el-tabs v-model="drawerTab">
        <el-tab-pane :label="t('mdm.item.tabBasic')" name="basic">
          <el-form label-width="100px" size="small">
            <div class="grid grid-cols-2 gap-x-4">
              <el-form-item :required="isEdit || !form.categoryId">
                <template #label>
                  <FieldLabel :label="t('mdm.item.code')" :hint="t('mdm.item.codeHint')" />
                </template>
                <el-input v-model="form.itemCode" :disabled="isEdit" :placeholder="itemCodePlaceholder" />
              </el-form-item>
              <el-form-item :label="t('mdm.item.name')" required>
                <el-input v-model="form.itemName" />
              </el-form-item>
              <el-form-item :label="t('mdm.item.spec')">
                <el-input v-model="form.spec" />
              </el-form-item>
              <el-form-item :label="t('mdm.item.model')">
                <el-input v-model="form.model" />
              </el-form-item>
              <el-form-item :label="t('mdm.item.barcode')">
                <el-input v-model="form.barcode" />
              </el-form-item>
              <el-form-item :label="t('mdm.item.category')">
                <el-tree-select
                  v-model="form.categoryId"
                  :data="itemFormCategoryTree"
                  :cache-data="editingCategoryCache"
                  node-key="id"
                  :props="{ value: 'id', label: 'catName', children: 'children' }"
                  check-strictly
                  clearable
                  style="width: 100%"
                />
              </el-form-item>
              <el-form-item>
                <template #label>
                  <FieldLabel :label="t('mdm.item.itemType')" :hint="t('mdm.item.itemTypeHint')" />
                </template>
                <el-select v-model="form.itemType" style="width: 100%" @change="handleItemTypeChange">
                  <el-option
                    v-for="opt in ITEM_TYPE_OPTIONS"
                    :key="opt.value"
                    :label="opt.label"
                    :value="opt.value"
                  />
                </el-select>
              </el-form-item>
              <el-form-item>
                <template #label>
                  <FieldLabel :label="t('mdm.item.supplyType')" :hint="t('mdm.item.supplyTypeHint')" />
                </template>
                <el-select v-model="form.supplyType" style="width: 100%">
                  <el-option
                    v-for="opt in SUPPLY_TYPE_OPTIONS"
                    :key="opt.value"
                    :label="opt.label"
                    :value="opt.value"
                  />
                </el-select>
              </el-form-item>
              <el-form-item :label="t('mdm.item.baseUnit')" required>
                <el-select v-model="form.baseUnitId" style="width: 100%">
                  <el-option
                    v-for="u in units"
                    :key="u.id"
                    :label="`${u.unitName} (${u.unitCode})`"
                    :value="u.id"
                  />
                </el-select>
              </el-form-item>
              <el-form-item :label="t('mdm.common.defaultTaxRate')">
                <el-select v-model="form.defaultTaxRateId" clearable style="width: 100%">
                  <el-option
                    v-for="tr in taxRates"
                    :key="tr.id"
                    :label="`${tr.taxName} (${tr.rate}%)`"
                    :value="tr.id"
                  />
                </el-select>
              </el-form-item>
            </div>

            <el-divider content-position="left">{{ t('mdm.item.warehouseSection') }}</el-divider>
            <div class="grid grid-cols-2 gap-x-4">
              <el-form-item :label="t('mdm.item.needStock')">
                <div class="flex items-center gap-2">
                  <el-switch v-model="form.needStock" @change="handleNeedStockChange" />
                  <span class="text-xs text-gray-500">
                    {{ form.needStock ? t('mdm.item.needStockYesHint') : t('mdm.item.needStockNoHint') }}
                  </span>
                </div>
              </el-form-item>
              <el-form-item :label="t('mdm.item.defaultWh')">
                <el-select
                  v-model="form.defaultWhId"
                  clearable
                  :disabled="!form.needStock"
                  :placeholder="form.needStock ? t('mdm.item.defaultWhPlaceholder') : t('mdm.item.defaultWhDisabledPlaceholder')"
                  style="width: 100%"
                >
                  <el-option
                    v-for="w in warehouses"
                    :key="w.id"
                    :label="`${w.whCode} - ${w.whName}`"
                    :value="w.id"
                  />
                </el-select>
              </el-form-item>
              <el-form-item>
                <template #label>
                  <FieldLabel :label="t('mdm.item.trackMode')" :hint="t('mdm.item.trackModeHint')" />
                </template>
                <el-select v-model="form.trackMode" :disabled="!form.needStock" style="width: 100%">
                  <el-option
                    v-for="opt in TRACK_MODE_OPTIONS"
                    :key="opt.value"
                    :label="opt.label"
                    :value="opt.value"
                  />
                </el-select>
              </el-form-item>
              <el-form-item>
                <template #label>
                  <FieldLabel :label="t('mdm.item.enableExpiry')" :hint="t('mdm.item.enableExpiryHint')" />
                </template>
                <div class="flex items-center gap-3">
                  <el-switch v-model="form.enableExpiry" :disabled="!form.needStock" />
                  <el-input-number
                    v-if="form.needStock && form.enableExpiry"
                    v-model="form.shelfLifeDays"
                    :min="1"
                    :max="36500"
                    size="small"
                    style="width: 120px"
                  />
                  <span v-if="form.needStock && form.enableExpiry" class="text-xs text-gray-500">{{ t('mdm.common.days') }}</span>
                </div>
              </el-form-item>
              <el-form-item>
                <template #label>
                  <FieldLabel :label="t('mdm.item.needInspect')" :hint="t('mdm.item.needInspectHint')" />
                </template>
                <el-switch v-model="form.needInspect" :active-text="t('mdm.item.inspectRequired')" :inactive-text="t('mdm.item.inspectExempt')" />
              </el-form-item>
            </div>

            <el-divider content-position="left">{{ t('mdm.item.statusAndRemark') }}</el-divider>
            <div class="grid grid-cols-2 gap-x-4">
              <el-form-item :label="t('mdm.common.status')">
                <el-radio-group v-model="form.status">
                  <el-radio value="active">{{ t('mdm.common.enabled') }}</el-radio>
                  <el-radio value="inactive">{{ t('mdm.common.disabled') }}</el-radio>
                </el-radio-group>
              </el-form-item>
            </div>
            <el-form-item :label="t('mdm.common.remark')">
              <el-input v-model="form.remark" type="textarea" :rows="2" />
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane :label="t('mdm.item.tabInventory')" name="inventory">
          <el-form label-width="105px" size="small">
            <el-divider content-position="left">{{ t('mdm.item.stockThresholdSection') }}</el-divider>
            <div class="grid grid-cols-2 gap-x-4">
              <el-form-item :label="t('mdm.item.safetyStock')">
                <el-input v-model="form.safetyStock" />
              </el-form-item>
              <el-form-item :label="t('mdm.item.minStock')">
                <el-input v-model="form.minStock" />
              </el-form-item>
              <el-form-item :label="t('mdm.item.maxStock')">
                <el-input v-model="form.maxStock" />
              </el-form-item>
              <el-form-item :label="t('mdm.item.leadTimeDays')">
                <el-input-number v-model="form.leadTimeDays" :min="0" :max="3650" style="width: 100%" />
              </el-form-item>
            </div>

            <template v-if="canViewPurPrice || canViewSalPrice || canViewInvCost">
              <el-divider content-position="left">{{ t('mdm.item.priceAndCostSection') }}</el-divider>
              <div class="grid grid-cols-2 gap-x-4">
                <el-form-item v-if="canViewPurPrice" :label="t('mdm.item.refPurPrice')">
                  <el-input v-model="form.refPurPrice" />
                </el-form-item>
                <el-form-item v-if="canViewSalPrice" :label="t('mdm.item.refSalPrice')">
                  <el-input v-model="form.refSalPrice" />
                </el-form-item>
                <el-form-item v-if="canViewInvCost" :label="t('mdm.item.stdMatCost')">
                  <el-input v-model="form.stdCost" />
                </el-form-item>
                <el-form-item v-if="canViewInvCost" :label="t('mdm.item.stdLaborCost')">
                  <el-input v-model="form.stdLaborCost" />
                </el-form-item>
                <el-form-item v-if="canViewInvCost" :label="t('mdm.item.stdOverheadCost')">
                  <el-input v-model="form.stdOverheadCost" />
                </el-form-item>
              </div>
            </template>
          </el-form>
        </el-tab-pane>

        <el-tab-pane :label="t('mdm.item.tabUoms', { count: form.uoms.length })" name="uoms">
          <div class="mb-2 flex items-center justify-between">
            <span class="text-xs text-gray-500">
              {{ t('mdm.item.uomHint', { unit: unitNameMap.get(form.baseUnitId) || t('mdm.item.unselected') }) }}
            </span>
            <el-button type="primary" link size="small" @click="addUomRow">{{ t('mdm.item.addUom') }}</el-button>
          </div>
          <el-table :data="form.uoms" border size="small" :empty-text="t('mdm.item.uomEmpty')">
            <el-table-column :label="t('mdm.item.auxUnit')" width="150">
              <template #default="{ row }">
                <el-select v-model="row.unitId" size="small" style="width: 100%">
                  <el-option
                    v-for="u in units"
                    :key="u.id"
                    :label="`${u.unitName} (${u.unitCode})`"
                    :value="u.id"
                    :disabled="u.id === form.baseUnitId"
                  />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.item.conversionRate')" width="130">
              <template #default="{ row }">
                <el-input v-model="row.conversionRate" size="small" :placeholder="t('mdm.item.conversionRatePlaceholder')" />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.item.auxBarcode')" min-width="140">
              <template #default="{ row }">
                <el-input v-model="row.barcode" size="small" />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.item.purDefault')" width="80" align="center">
              <template #default="{ row }">
                <el-checkbox v-model="row.isPurDefault" />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.item.salDefault')" width="80" align="center">
              <template #default="{ row }">
                <el-checkbox v-model="row.isSalDefault" />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.common.actions')" width="60" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="form.uoms.splice($index, 1)">
                  {{ t('mdm.common.shortDelete') }}
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane :label="t('mdm.item.tabImages', { count: galleryItems.length })" name="images">
          <ImageGallery
            v-model="galleryItems"
            biz-type="mdm_item"
            :biz-id="form.id || undefined"
            :can-upload="hasPerm('mdm:item:media_upload')"
            :can-delete="hasPerm('mdm:item:media_delete')"
            :upload-fn="(file, opts) => uploadItemMedia(file, { bizId: opts.bizId, tag: opts.tag })"
            :delete-fn="deleteItemMedia"
            :tags="['appearance', 'drawing', 'spec', 'attachment']"
            allow-cover
          />
        </el-tab-pane>
      </el-tabs>

      <template #footer>
        <el-button @click="drawerVisible = false">{{ t('mdm.common.cancel') }}</el-button>
        <el-button type="primary" :loading="saving" @click="save">{{ t('mdm.common.save') }}</el-button>
      </template>
    </el-drawer>

      <ImpExpDialog
        v-model="importVisible"
        provider-key="mdm.item"
        :title="t('mdm.item.importTitle')"
        @imported="load"
      />
    </template>
  </ListPageLayout>
</template>
