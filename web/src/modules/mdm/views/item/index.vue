<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  ImageGallery,
  ImpExpDialog,
  ListPageLayout,
  useColumnConfig,
  useFieldPerm,
  type ColumnDef,
} from '@/erp-kit'
import type { GalleryItem } from '@/erp-kit/ImageGallery.vue'
import { exportProvider } from '@/modules/platform/api'
import BomCompareDrawer from '../bom/BomCompareDrawer.vue'
import BomEditorDrawer from '../bom/BomEditorDrawer.vue'
import BomMindMap from '../bom/BomMindMap.vue'
import {
  createItem,
  deleteItem,
  getItem,
  ITEM_TYPE_OPTIONS,
  labelOf,
  listCategories,
  listItems,
  listTaxRates,
  listUnits,
  listWarehouses,
  LOT_RULE_OPTIONS,
  PLAN_STRATEGY_OPTIONS,
  SUPPLY_TYPE_OPTIONS,
  TRACK_MODE_OPTIONS,
  unwrapList,
  updateItem,
  updateItemStatus,
  type MdmCategory,
  type MdmItem,
  type MdmItemImage,
  type MdmItemUom,
  type MdmTaxRate,
  type MdmUnit,
  type MdmWarehouse,
} from '../../api'

const { canViewPurPrice, canViewSalPrice, canViewInvCost } = useFieldPerm()

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  MdmItem,
  {
    keyword: string
    categoryId: string
    itemType: string
    supplyType: string
    status: string
  }
>(listItems, {
  keyword: '',
  categoryId: '',
  itemType: '',
  supplyType: '',
  status: '',
})

const categories = ref<MdmCategory[]>([])
const units = ref<MdmUnit[]>([])
const taxRates = ref<MdmTaxRate[]>([])
const warehouses = ref<MdmWarehouse[]>([])

const importVisible = ref(false)
const exporting = ref(false)

// 基于物料档案自定义配置 BOM 工作台状态
const bomWorkbenchVisible = ref(false)
const bomWorkbenchItem = ref<MdmItem | null>(null)
const bomWorkbenchMindMapRef = ref<InstanceType<typeof BomMindMap> | null>(null)
const drawerMindMapRef = ref<InstanceType<typeof BomMindMap> | null>(null)
const bomEditorVisible = ref(false)
const editingBomId = ref<string | null>(null)
const presetBomParentId = ref<string | null>(null)
const bomCompareVisible = ref(false)
const bomCompareIds = ref<string[]>([])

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

function openBomWorkbench(row: MdmItem) {
  bomWorkbenchItem.value = row
  bomWorkbenchVisible.value = true
}

function handleWorkbenchNavigateItem(payload: { itemId: string; itemLabel?: string }) {
  if (!payload.itemId) return
  const found = list.value.find((it) => it.id === payload.itemId)
  if (found) {
    bomWorkbenchItem.value = found
  } else {
    const [code = '', name = ''] = (payload.itemLabel || '').split(' - ')
    bomWorkbenchItem.value = {
      ...(bomWorkbenchItem.value || ({} as MdmItem)),
      id: payload.itemId,
      itemCode: code || payload.itemId,
      itemName: name || payload.itemLabel || '',
    }
  }
  bomWorkbenchVisible.value = true
}

function openCreateBomForItem(parentItemId: string) {
  editingBomId.value = null
  presetBomParentId.value = parentItemId
  bomEditorVisible.value = true
}

function openEditBomForItem(bomId: string) {
  editingBomId.value = bomId
  presetBomParentId.value = null
  bomEditorVisible.value = true
}

function openCompareBomsForItem(ids: string[]) {
  bomCompareIds.value = ids
  bomCompareVisible.value = true
}

async function handleItemBomChanged() {
  await load()
  bomWorkbenchMindMapRef.value?.reload()
  drawerMindMapRef.value?.reload()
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
  supplyType: 'buy',
  baseUnitId: '',
  trackMode: 'none',
  enableExpiry: false,
  shelfLifeDays: 0,
  safetyStock: '0',
  reorderPoint: '0',
  minStock: '0',
  maxStock: '0',
  leadTimeDays: 0,
  planStrategy: 'mts',
  lotRule: 'lfl',
  minOrderQty: '0',
  lotMultiple: '1',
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

const unitNameMap = computed(() => {
  const m = new Map<string, string>()
  for (const u of units.value) m.set(u.id, u.unitName)
  return m
})

const categoryNameMap = computed(() => {
  const m = new Map<string, string>()
  const walk = (nodes: MdmCategory[]) => {
    for (const n of nodes) {
      m.set(n.id, n.catName)
      if (n.children?.length) walk(n.children)
    }
  }
  walk(categories.value)
  return m
})

async function loadOptions() {
  const [catRes, unitRes, taxRes, whRes] = await Promise.all([
    listCategories(),
    listUnits(),
    listTaxRates(),
    listWarehouses(),
  ])
  categories.value = unwrapList(catRes)
  units.value = unwrapList(unitRes)
  taxRates.value = unwrapList(taxRes)
  warehouses.value = unwrapList(whRes)
}

function resetForm() {
  Object.assign(form, {
    id: '',
    itemCode: '',
    itemName: '',
    spec: '',
    model: '',
    barcode: '',
    categoryId: null,
    itemType: 'raw',
    supplyType: 'buy',
    baseUnitId: units.value[0]?.id || '',
    trackMode: 'none',
    enableExpiry: false,
    shelfLifeDays: 0,
    safetyStock: '0',
    reorderPoint: '0',
    minStock: '0',
    maxStock: '0',
    leadTimeDays: 0,
    planStrategy: 'mts',
    lotRule: 'lfl',
    minOrderQty: '0',
    lotMultiple: '1',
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

function openCreate() {
  isEdit.value = false
  drawerTab.value = 'basic'
  resetForm()
  drawerVisible.value = true
}

async function openEdit(row: MdmItem) {
  isEdit.value = true
  drawerTab.value = 'basic'
  const detail = await getItem(row.id)
  Object.assign(form, {
    id: detail.id,
    itemCode: detail.itemCode,
    itemName: detail.itemName,
    spec: detail.spec || '',
    model: detail.model || '',
    barcode: detail.barcode || '',
    categoryId: detail.categoryId || null,
    itemType: detail.itemType || 'raw',
    supplyType: detail.supplyType || 'buy',
    baseUnitId: detail.baseUnitId || '',
    trackMode: detail.trackMode || 'none',
    enableExpiry: !!detail.enableExpiry,
    shelfLifeDays: detail.shelfLifeDays ?? 0,
    safetyStock: String(detail.safetyStock ?? '0'),
    reorderPoint: String(detail.reorderPoint ?? '0'),
    minStock: String(detail.minStock ?? '0'),
    maxStock: String(detail.maxStock ?? '0'),
    leadTimeDays: detail.leadTimeDays ?? 0,
    planStrategy: detail.planStrategy || 'mts',
    lotRule: detail.lotRule || 'lfl',
    minOrderQty: String(detail.minOrderQty ?? '0'),
    lotMultiple: String(detail.lotMultiple ?? '1'),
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
  if (!form.itemCode.trim() || !form.itemName.trim()) {
    ElMessage.warning('请填写物料编码与名称')
    return
  }
  if (!form.baseUnitId) {
    ElMessage.warning('请选择基本计量单位')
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
    supplyType: form.supplyType,
    baseUnitId: form.baseUnitId,
    trackMode: form.trackMode,
    enableExpiry: form.enableExpiry,
    shelfLifeDays: Number(form.shelfLifeDays) || 0,
    safetyStock: form.safetyStock || '0',
    reorderPoint: form.reorderPoint || '0',
    minStock: form.minStock || '0',
    maxStock: form.maxStock || '0',
    leadTimeDays: Number(form.leadTimeDays) || 0,
    planStrategy: form.planStrategy,
    lotRule: form.lotRule,
    minOrderQty: form.minOrderQty || '0',
    lotMultiple: form.lotMultiple || '1',
    defaultTaxRateId: form.defaultTaxRateId || null,
    defaultWhId: form.defaultWhId || null,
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
      ElMessage.success('物料已更新')
    } else {
      await createItem(payload)
      ElMessage.success('物料已创建')
    }
    drawerVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleToggleStatus(row: MdmItem) {
  const nextStatus = row.status === 'active' ? 'inactive' : 'active'
  await updateItemStatus(row.id, nextStatus)
  row.status = nextStatus
  ElMessage.success(nextStatus === 'active' ? '已启用' : '已停用')
}

async function handleDelete(row: MdmItem) {
  await ElMessageBox.confirm(`确认删除物料「${row.itemCode} - ${row.itemName}」？`, '删除确认', {
    type: 'warning',
  })
  await deleteItem(row.id)
  ElMessage.success('已删除')
  await load()
}

async function handleExport() {
  exporting.value = true
  try {
    const res = await exportProvider('mdm.item', { ...query })
    if (res.async) ElMessage.info('导出任务已提交，完成后可在「附件管理」下载')
  } finally {
    exporting.value = false
  }
}

const allListColumnDefs: ColumnDef[] = [
  { key: 'itemCode', label: '物料编码', locked: true },
  { key: 'itemName', label: '物料名称' },
  { key: 'spec', label: '规格型号' },
  { key: 'category', label: '分类' },
  { key: 'itemType', label: '属性' },
  { key: 'supplyType', label: '补货' },
  { key: 'baseUnit', label: '单位' },
  { key: 'bom', label: 'BOM 配置' },
  { key: 'trackMode', label: '追踪' },
  { key: 'refPurPrice', label: '参考采购价(未税)' },
  { key: 'refSalPrice', label: '参考销售价(未税)' },
  { key: 'stdCost', label: '标准成本(未税)' },
  { key: 'status', label: '状态' },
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
        <el-form-item label="关键词">
          <el-input
            v-model="query.keyword"
            placeholder="编码 / 名称 / 规格 / 条码"
            clearable
            style="width: 220px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="物料分类">
          <el-tree-select
            v-model="query.categoryId"
            :data="categoryTree"
            :props="{ value: 'id', label: 'catName', children: 'children' }"
            check-strictly
            clearable
            placeholder="全部"
            style="width: 150px"
          />
        </el-form-item>
        <el-form-item label="物料属性">
          <el-select v-model="query.itemType" placeholder="全部" clearable style="width: 115px">
            <el-option
              v-for="opt in ITEM_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="补货方式">
          <el-select v-model="query.supplyType" placeholder="全部" clearable style="width: 105px">
            <el-option
              v-for="opt in SUPPLY_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" placeholder="全部" clearable style="width: 95px">
            <el-option label="启用" value="active" />
            <el-option label="停用" value="inactive" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mdm:item:add'" type="primary" :icon="Plus" @click="openCreate">
        新增物料
      </el-button>
      <el-button v-perm="'mdm:item:import'" :icon="Upload" @click="importVisible = true">
        导入
      </el-button>
      <el-button
        v-perm="'mdm:item:export'"
        :icon="Download"
        :loading="exporting"
        @click="handleExport"
      >
        导出
      </el-button>
    </template>

    <el-table v-loading="loading" :data="list" height="100%" border stripe>
      <el-table-column
        v-if="isListColVisible('itemCode')"
        prop="itemCode"
        label="物料编码"
        width="135"
        fixed="left"
      />
      <el-table-column
        v-if="isListColVisible('itemName')"
        prop="itemName"
        label="物料名称"
        min-width="170"
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isListColVisible('spec')"
        prop="spec"
        label="规格型号"
        min-width="130"
        show-overflow-tooltip
      >
        <template #default="{ row }">
          {{ [row.spec, row.model].filter(Boolean).join(' / ') || '-' }}
        </template>
      </el-table-column>
      <el-table-column
        v-if="isListColVisible('category')"
        label="分类"
        min-width="110"
        show-overflow-tooltip
      >
        <template #default="{ row }">
          {{ row.categoryName || (row.categoryId ? categoryNameMap.get(row.categoryId) : '-') || '-' }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('itemType')" label="属性" width="85" align="center">
        <template #default="{ row }">
          <el-tag size="small" type="info">{{ labelOf(ITEM_TYPE_OPTIONS, row.itemType) }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplyType')" label="补货" width="75" align="center">
        <template #default="{ row }">
          {{ labelOf(SUPPLY_TYPE_OPTIONS, row.supplyType) }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('baseUnit')" label="单位" width="75" align="center">
        <template #default="{ row }">
          {{ row.baseUnitName || unitNameMap.get(row.baseUnitId) || '-' }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('bom')" label="BOM 配置" width="138" align="center">
        <template #default="{ row }">
          <template v-if="canHaveBom(row)">
            <el-button
              v-if="hasPerm('mdm:bom:list')"
              link
              :type="(row.bomCount || 0) > 0 ? 'primary' : 'info'"
              size="small"
              @click="openBomWorkbench(row)"
            >
              <template v-if="(row.bomCount || 0) > 0">
                {{ row.bomCount }} 个{{ row.defaultBomVersion ? ` · ${row.defaultBomVersion}` : '' }}
              </template>
              <template v-else>配置 BOM</template>
            </el-button>
            <span v-else class="text-xs text-gray-400">{{ row.bomCount || 0 }} 个</span>
          </template>
          <span v-else class="text-xs text-gray-300">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('trackMode')" label="追踪" width="85" align="center">
        <template #default="{ row }">
          {{ labelOf(TRACK_MODE_OPTIONS, row.trackMode) }}
        </template>
      </el-table-column>
      <el-table-column
        v-if="canViewPurPrice && isListColVisible('refPurPrice')"
        label="参考采购价(未税)"
        width="105"
        align="right"
      >
        <template #default="{ row }">
          <span class="tabular-nums">{{ row.refPurPrice ?? '-' }}</span>
        </template>
      </el-table-column>
      <el-table-column
        v-if="canViewSalPrice && isListColVisible('refSalPrice')"
        label="参考销售价(未税)"
        width="105"
        align="right"
      >
        <template #default="{ row }">
          <span class="tabular-nums">{{ row.refSalPrice ?? '-' }}</span>
        </template>
      </el-table-column>
      <el-table-column
        v-if="canViewInvCost && isListColVisible('stdCost')"
        label="标准成本(未税)"
        width="100"
        align="right"
      >
        <template #default="{ row }">
          <span class="tabular-nums">{{ row.stdCost ?? '-' }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" label="状态" width="80" align="center">
        <template #default="{ row }">
          <el-tag
            v-if="hasPerm('mdm:item:edit')"
            :type="row.status === 'active' ? 'success' : 'info'"
            size="small"
            class="cursor-pointer"
            @click="handleToggleStatus(row)"
          >
            {{ row.status === 'active' ? '启用' : '停用' }}
          </el-tag>
          <el-tag
            v-else
            :type="row.status === 'active' ? 'success' : 'info'"
            size="small"
          >
            {{ row.status === 'active' ? '启用' : '停用' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="120" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button v-perm="'mdm:item:edit'" link type="primary" @click="openEdit(row)">
              编辑
            </el-button>
            <el-button v-perm="'mdm:item:remove'" link type="danger" @click="handleDelete(row)">
              删除
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-drawer
        v-model="drawerVisible"
        :title="isEdit ? `编辑物料：${form.itemCode}` : '新增物料'"
        size="820px"
        destroy-on-close
      >
      <el-tabs v-model="drawerTab">
        <el-tab-pane label="基本属性" name="basic">
          <el-form label-width="100px" size="small">
            <div class="grid grid-cols-2 gap-x-4">
              <el-form-item label="物料编码" required>
                <el-input v-model="form.itemCode" :disabled="isEdit" placeholder="如 ITM-0001" />
              </el-form-item>
              <el-form-item label="物料名称" required>
                <el-input v-model="form.itemName" />
              </el-form-item>
              <el-form-item label="规格">
                <el-input v-model="form.spec" />
              </el-form-item>
              <el-form-item label="型号">
                <el-input v-model="form.model" />
              </el-form-item>
              <el-form-item label="条码">
                <el-input v-model="form.barcode" />
              </el-form-item>
              <el-form-item label="物料分类">
                <el-tree-select
                  v-model="form.categoryId"
                  :data="categoryTree"
                  :props="{ value: 'id', label: 'catName', children: 'children' }"
                  check-strictly
                  clearable
                  style="width: 100%"
                />
              </el-form-item>
              <el-form-item label="物料属性">
                <el-select v-model="form.itemType" style="width: 100%">
                  <el-option
                    v-for="opt in ITEM_TYPE_OPTIONS"
                    :key="opt.value"
                    :label="opt.label"
                    :value="opt.value"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="补货方式">
                <el-select v-model="form.supplyType" style="width: 100%">
                  <el-option
                    v-for="opt in SUPPLY_TYPE_OPTIONS"
                    :key="opt.value"
                    :label="opt.label"
                    :value="opt.value"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="基本单位" required>
                <el-select v-model="form.baseUnitId" style="width: 100%">
                  <el-option
                    v-for="u in units"
                    :key="u.id"
                    :label="`${u.unitName} (${u.unitCode})`"
                    :value="u.id"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="追踪方式">
                <el-select v-model="form.trackMode" style="width: 100%">
                  <el-option
                    v-for="opt in TRACK_MODE_OPTIONS"
                    :key="opt.value"
                    :label="opt.label"
                    :value="opt.value"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="启用保质期">
                <div class="flex items-center gap-3">
                  <el-switch v-model="form.enableExpiry" />
                  <el-input-number
                    v-if="form.enableExpiry"
                    v-model="form.shelfLifeDays"
                    :min="1"
                    :max="36500"
                    size="small"
                    style="width: 120px"
                  />
                  <span v-if="form.enableExpiry" class="text-xs text-gray-500">天</span>
                </div>
              </el-form-item>
              <el-form-item label="默认税率">
                <el-select v-model="form.defaultTaxRateId" clearable style="width: 100%">
                  <el-option
                    v-for="t in taxRates"
                    :key="t.id"
                    :label="`${t.taxName} (${t.rate}%)`"
                    :value="t.id"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="默认仓库">
                <el-select v-model="form.defaultWhId" clearable style="width: 100%">
                  <el-option
                    v-for="w in warehouses"
                    :key="w.id"
                    :label="`${w.whCode} - ${w.whName}`"
                    :value="w.id"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="状态">
                <el-radio-group v-model="form.status">
                  <el-radio value="active">启用</el-radio>
                  <el-radio value="inactive">停用</el-radio>
                </el-radio-group>
              </el-form-item>
            </div>
            <el-form-item label="备注">
              <el-input v-model="form.remark" type="textarea" :rows="2" />
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane label="计划 / 库存 / 价税成本" name="plan">
          <el-form label-width="105px" size="small">
            <el-divider content-position="left">库存与计划参数</el-divider>
            <div class="grid grid-cols-2 gap-x-4">
              <el-form-item label="安全库存">
                <el-input v-model="form.safetyStock" />
              </el-form-item>
              <el-form-item label="再订货点">
                <el-input v-model="form.reorderPoint" />
              </el-form-item>
              <el-form-item label="最小库存">
                <el-input v-model="form.minStock" />
              </el-form-item>
              <el-form-item label="最大库存">
                <el-input v-model="form.maxStock" />
              </el-form-item>
              <el-form-item label="提前期 (天)">
                <el-input-number v-model="form.leadTimeDays" :min="0" :max="3650" style="width: 100%" />
              </el-form-item>
              <el-form-item label="计划策略">
                <el-select v-model="form.planStrategy" style="width: 100%">
                  <el-option
                    v-for="opt in PLAN_STRATEGY_OPTIONS"
                    :key="opt.value"
                    :label="opt.label"
                    :value="opt.value"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="批量规则">
                <el-select v-model="form.lotRule" style="width: 100%">
                  <el-option
                    v-for="opt in LOT_RULE_OPTIONS"
                    :key="opt.value"
                    :label="opt.label"
                    :value="opt.value"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="最小订购量">
                <el-input v-model="form.minOrderQty" />
              </el-form-item>
              <el-form-item label="批量倍数">
                <el-input v-model="form.lotMultiple" />
              </el-form-item>
            </div>

            <el-divider content-position="left">参考价格与标准成本（L5 字段权限控制）</el-divider>
            <div
              v-if="canViewPurPrice || canViewSalPrice || canViewInvCost"
              class="grid grid-cols-2 gap-x-4"
            >
              <el-form-item v-if="canViewPurPrice" label="参考采购价(未税)">
                <el-input v-model="form.refPurPrice" />
              </el-form-item>
              <el-form-item v-if="canViewSalPrice" label="参考销售价(未税)">
                <el-input v-model="form.refSalPrice" />
              </el-form-item>
              <el-form-item v-if="canViewInvCost" label="标准材料成本">
                <el-input v-model="form.stdCost" />
              </el-form-item>
              <el-form-item v-if="canViewInvCost" label="标准人工成本">
                <el-input v-model="form.stdLaborCost" />
              </el-form-item>
              <el-form-item v-if="canViewInvCost" label="标准制造费用">
                <el-input v-model="form.stdOverheadCost" />
              </el-form-item>
            </div>
            <el-alert
              v-else
              type="info"
              :closable="false"
              title="您暂无价格或成本字段查看权限，相关字段已自动隐藏。"
            />
          </el-form>
        </el-tab-pane>

        <el-tab-pane :label="`多单位换算 (${form.uoms.length})`" name="uoms">
          <div class="mb-2 flex items-center justify-between">
            <span class="text-xs text-gray-500">
              基本单位：{{ unitNameMap.get(form.baseUnitId) || '未选择' }}（换算率定义：1 辅助单位 = N 基本单位）
            </span>
            <el-button type="primary" link size="small" @click="addUomRow">+ 添加辅助单位</el-button>
          </div>
          <el-table :data="form.uoms" border size="small" empty-text="暂未配置辅助单位">
            <el-table-column label="辅助单位" width="150">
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
            <el-table-column label="换算率 (N)" width="130">
              <template #default="{ row }">
                <el-input v-model="row.conversionRate" size="small" placeholder="如 12" />
              </template>
            </el-table-column>
            <el-table-column label="辅助条码" min-width="140">
              <template #default="{ row }">
                <el-input v-model="row.barcode" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="采购默认" width="80" align="center">
              <template #default="{ row }">
                <el-checkbox v-model="row.isPurDefault" />
              </template>
            </el-table-column>
            <el-table-column label="销售默认" width="80" align="center">
              <template #default="{ row }">
                <el-checkbox v-model="row.isSalDefault" />
              </template>
            </el-table-column>
            <el-table-column label="操作" width="60" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="form.uoms.splice($index, 1)">
                  删
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane :label="`图片与图纸 (${galleryItems.length})`" name="images">
          <ImageGallery
            v-model="galleryItems"
            biz-type="mdm_item"
            :biz-id="form.id || undefined"
            :tags="['appearance', 'drawing', 'spec', 'attachment']"
            allow-cover
          />
        </el-tab-pane>

        <el-tab-pane
          v-if="isEdit && hasPerm('mdm:bom:list') && canHaveBom(form)"
          label="BOM 结构配置"
          name="bom"
        >
          <BomMindMap
            v-if="drawerTab === 'bom' && form.id"
            ref="drawerMindMapRef"
            :item-id="form.id"
            height="540px"
            @create-bom="openCreateBomForItem"
            @edit-bom="openEditBomForItem"
            @compare-boms="openCompareBomsForItem"
            @navigate-item="handleWorkbenchNavigateItem"
            @changed="handleItemBomChanged"
          />
        </el-tab-pane>
      </el-tabs>

      <template #footer>
        <el-button @click="drawerVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-drawer>

      <!-- 基于物料档案的 BOM 脑图与自定义配置工作台 -->
      <el-drawer
        v-model="bomWorkbenchVisible"
        :title="bomWorkbenchItem ? `BOM 配置工作台 — ${bomWorkbenchItem.itemCode} · ${bomWorkbenchItem.itemName}` : 'BOM 配置工作台'"
        size="86%"
        destroy-on-close
      >
        <BomMindMap
          v-if="bomWorkbenchItem"
          ref="bomWorkbenchMindMapRef"
          :item-id="bomWorkbenchItem.id"
          height="calc(100vh - 110px)"
          @create-bom="openCreateBomForItem"
          @edit-bom="openEditBomForItem"
          @compare-boms="openCompareBomsForItem"
          @navigate-item="handleWorkbenchNavigateItem"
          @changed="handleItemBomChanged"
        />
      </el-drawer>

      <!-- 复用 BOM 新建 / 编辑抽屉（自动锁定所属物料） -->
      <BomEditorDrawer
        v-model="bomEditorVisible"
        :bom-id="editingBomId"
        :preset-parent-item-id="presetBomParentId"
        :lock-parent="!editingBomId && !!presetBomParentId"
        :units="units"
        :warehouses="warehouses"
        @saved="handleItemBomChanged"
      />

      <!-- 多 BOM 并排差异矩阵抽屉 -->
      <BomCompareDrawer v-model="bomCompareVisible" :bom-ids="bomCompareIds" />

      <ImpExpDialog
        v-model="importVisible"
        provider-key="mdm.item"
        title="导入物料档案"
        @imported="load"
      />
    </template>
  </ListPageLayout>
</template>
