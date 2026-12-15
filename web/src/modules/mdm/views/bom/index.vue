<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  ImageGallery,
  ImpExpDialog,
  ListPageLayout,
  toRfc3339Date,
  useActionColWidth,
  useColumnConfig,
  useFieldPerm,
  type ActionLabelInput,
  type ColumnDef,
} from '@/erp-kit'
import type { GalleryItem } from '@/erp-kit/ImageGallery.vue'
import { fetchFileObjectUrl } from '@/modules/file/api'
import { exportProvider } from '@/modules/impexp/api'
import {
  auditBom,
  BOM_DOC_STATUS_OPTIONS,
  BOM_TYPE_OPTIONS,
  createBom,
  deleteBom,
  explodeBom,
  getBom,
  labelOf,
  listBoms,
  listBomsByParent,
  listItems,
  listUnits,
  listWarehouses,
  setDefaultBom,
  submitBom,
  unauditBom,
  unwrapList,
  updateBom,
  voidBom,
  whereUsedBom,
  type BomExplodeLine,
  type BomWhereUsedItem,
  type MdmBom,
  type MdmBomItem,
  type MdmBomSubstitute,
  type MdmItem,
  type MdmUnit,
  type MdmWarehouse,
} from '../../api'
import BomCompareDrawer from './BomCompareDrawer.vue'

const { canViewInvCost } = useFieldPerm()

// 视图模式：list（列表） / cards（按成品聚合的多 BOM 卡片并排模式）
const viewMode = ref<'list' | 'cards'>('list')

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  MdmBom,
  {
    keyword: string
    parentItemId: string
    bomType: string
    docStatus: string
  }
>(listBoms, {
  keyword: '',
  parentItemId: '',
  bomType: '',
  docStatus: '',
})

const items = ref<MdmItem[]>([])
const units = ref<MdmUnit[]>([])
const warehouses = ref<MdmWarehouse[]>([])

// 封面缩略图缓存
const thumbUrls = reactive<Record<string, string>>({})
const lightboxVisible = ref(false)
const lightboxTitle = ref('')
const lightboxUrl = ref('')

// 多 BOM 卡片并排模式状态
const cardParentItemId = ref('')
const cardLoading = ref(false)
const cardBoms = ref<MdmBom[]>([])

// 对比勾选状态（列表与卡片模式共用）
const selectedCompareIds = ref<string[]>([])
const compareVisible = ref(false)

// 导入导出
const importVisible = ref(false)
const exporting = ref(false)

// 新建/编辑抽屉
const drawerVisible = ref(false)
const drawerTab = ref('basic')
const saving = ref(false)
const isEdit = ref(false)

const form = reactive({
  id: '',
  bomCode: '',
  parentItemId: '',
  bomName: '',
  bomType: 'standard',
  version: 'V1.0',
  isDefault: false,
  baseQty: '1',
  effectiveFrom: '' as string | null,
  effectiveTo: '' as string | null,
  remark: '',
  items: [] as MdmBomItem[],
})
const galleryItems = ref<GalleryItem[]>([])

// 替代料弹窗
const subDialogVisible = ref(false)
const subEditingRowIdx = ref(-1)
const subDraft = ref<MdmBomSubstitute[]>([])

// 展开弹窗
const explodeVisible = ref(false)
const explodeLoading = ref(false)
const explodeTarget = ref<MdmBom | null>(null)
const explodeParams = reactive({
  qty: 1,
  multiLevel: true,
  mergeSame: true,
  includeScrap: true,
})
const explodeLines = ref<BomExplodeLine[]>([])

// 反查（Where-Used）弹窗
const whereUsedVisible = ref(false)
const whereUsedLoading = ref(false)
const whereUsedItemId = ref('')
const whereUsedList = ref<BomWhereUsedItem[]>([])

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const parentCandidateItems = computed(() =>
  items.value.filter((i) => i.itemType === 'finished' || i.itemType === 'semi' || i.supplyType !== 'buy'),
)

async function ensureThumb(fileId?: string | null) {
  if (!fileId || thumbUrls[fileId]) return
  try {
    thumbUrls[fileId] = await fetchFileObjectUrl(fileId, 'thumb')
  } catch {
    try {
      thumbUrls[fileId] = await fetchFileObjectUrl(fileId, 'content')
    } catch {
      // ignore
    }
  }
}

async function openLightbox(fileId: string, title: string) {
  if (lightboxUrl.value) {
    URL.revokeObjectURL(lightboxUrl.value)
    lightboxUrl.value = ''
  }
  lightboxTitle.value = title
  try {
    lightboxUrl.value = await fetchFileObjectUrl(fileId, 'content')
    lightboxVisible.value = true
  } catch {
    ElMessage.error('图片预览失败')
  }
}

watch(
  () => list.value,
  (rows) => {
    for (const r of rows) ensureThumb(r.coverFileId)
  },
  { immediate: true },
)

onUnmounted(() => {
  for (const u of Object.values(thumbUrls)) URL.revokeObjectURL(u)
  if (lightboxUrl.value) URL.revokeObjectURL(lightboxUrl.value)
})

async function loadOptions() {
  const [itemRes, unitRes, whRes] = await Promise.all([
    listItems({ page: 1, pageSize: 500 }),
    listUnits(),
    listWarehouses(),
  ])
  items.value = unwrapList(itemRes)
  units.value = unwrapList(unitRes)
  warehouses.value = unwrapList(whRes)
}

async function loadCardBoms() {
  if (!cardParentItemId.value) {
    cardBoms.value = []
    return
  }
  cardLoading.value = true
  selectedCompareIds.value = []
  try {
    const res = await listBomsByParent(cardParentItemId.value)
    cardBoms.value = res
    for (const b of res) ensureThumb(b.coverFileId)
  } finally {
    cardLoading.value = false
  }
}

function switchToCardsForParent(parentItemId: string) {
  cardParentItemId.value = parentItemId
  viewMode.value = 'cards'
  loadCardBoms()
}

function handleTableSelectionChange(rows: MdmBom[]) {
  selectedCompareIds.value = rows.map((r) => r.id)
}

function toggleCardCompare(id: string) {
  const idx = selectedCompareIds.value.indexOf(id)
  if (idx >= 0) {
    selectedCompareIds.value.splice(idx, 1)
  } else {
    if (selectedCompareIds.value.length >= 4) {
      ElMessage.warning('最多同时选择 4 个 BOM 进行对比')
      return
    }
    selectedCompareIds.value.push(id)
  }
}

function openCompare() {
  if (selectedCompareIds.value.length < 2) {
    ElMessage.warning('请至少勾选 2 个 BOM 进行并排对比')
    return
  }
  if (selectedCompareIds.value.length > 4) {
    ElMessage.warning('单次最多对比 4 个 BOM')
    return
  }
  compareVisible.value = true
}

// ==================== 新建 / 编辑 ====================

function resetForm() {
  Object.assign(form, {
    id: '',
    bomCode: '',
    parentItemId: cardParentItemId.value || '',
    bomName: '',
    bomType: 'standard',
    version: 'V1.0',
    isDefault: false,
    baseQty: '1',
    effectiveFrom: null,
    effectiveTo: null,
    remark: '',
    items: [],
  })
  galleryItems.value = []
  drawerTab.value = 'basic'
}

function openCreate() {
  isEdit.value = false
  resetForm()
  drawerVisible.value = true
}

async function openEdit(row: MdmBom) {
  isEdit.value = true
  resetForm()
  drawerVisible.value = true
  const detail = await getBom(row.id)
  Object.assign(form, {
    id: detail.id,
    bomCode: detail.bomCode,
    parentItemId: detail.parentItemId,
    bomName: detail.bomName,
    bomType: detail.bomType,
    version: detail.version,
    isDefault: detail.isDefault,
    baseQty: String(detail.baseQty ?? '1'),
    effectiveFrom: detail.effectiveFrom || null,
    effectiveTo: detail.effectiveTo || null,
    remark: detail.remark || '',
    items: (detail.items || []).map((it) => ({
      ...it,
      qty: String(it.qty),
      scrapRate: String(it.scrapRate ?? '0'),
      substitutes: (it.substitutes || []).map((s) => ({
        ...s,
        conversionRate: String(s.conversionRate ?? '1'),
      })),
    })),
  })
  galleryItems.value = (detail.images || []).map((img) => ({
    fileId: img.fileId,
    origName: img.caption || img.fileId.slice(0, 8),
    mimeType: 'image/png',
    tag: img.tag || 'assembly',
    isCover: img.isCover,
  }))
}

function addBomLine() {
  form.items.push({
    lineNo: form.items.length + 1,
    childItemId: '',
    unitId: '',
    qty: '1',
    scrapRate: '0',
    positionNo: '',
    isKey: false,
    issueWhId: null,
    remark: '',
    substitutes: [],
  })
}

function removeBomLine(idx: number) {
  form.items.splice(idx, 1)
  form.items.forEach((it, i) => {
    it.lineNo = i + 1
  })
}

function onChildItemChange(row: MdmBomItem) {
  const it = itemMap.value.get(row.childItemId)
  if (it) {
    row.unitId = it.baseUnitId
    if (!row.issueWhId && it.defaultWhId) {
      row.issueWhId = it.defaultWhId
    }
  }
}

function openSubstitutes(idx: number) {
  subEditingRowIdx.value = idx
  const subs = form.items[idx]?.substitutes || []
  subDraft.value = subs.map((s) => ({ ...s }))
  subDialogVisible.value = true
}

function addSubstituteRow() {
  subDraft.value.push({
    subItemId: '',
    conversionRate: '1',
    priority: subDraft.value.length + 1,
    remark: '',
  })
}

function saveSubstitutes() {
  if (subEditingRowIdx.value >= 0 && form.items[subEditingRowIdx.value]) {
    form.items[subEditingRowIdx.value].substitutes = subDraft.value
      .filter((s) => s.subItemId)
      .map((s, i) => ({
        ...s,
        priority: s.priority || i + 1,
        conversionRate: s.conversionRate || '1',
      }))
  }
  subDialogVisible.value = false
}

async function handleSave() {
  if (!form.bomCode.trim() || !form.bomName.trim() || !form.parentItemId) {
    ElMessage.warning('请填写 BOM 编码、名称并选择成品/母件')
    return
  }
  saving.value = true
  try {
    const coverImg = galleryItems.value.find((g) => g.isCover) || galleryItems.value[0]
    const payload: Partial<MdmBom> = {
      bomCode: form.bomCode.trim(),
      parentItemId: form.parentItemId,
      bomName: form.bomName.trim(),
      bomType: form.bomType,
      version: form.version.trim() || 'V1.0',
      isDefault: form.isDefault,
      baseQty: form.baseQty || '1',
      effectiveFrom: toRfc3339Date(form.effectiveFrom),
      effectiveTo: toRfc3339Date(form.effectiveTo),
      coverFileId: coverImg?.fileId || null,
      remark: form.remark.trim(),
      items: form.items.map((it, idx) => ({
        lineNo: idx + 1,
        childItemId: it.childItemId,
        unitId: it.unitId,
        qty: String(it.qty),
        scrapRate: String(it.scrapRate || '0'),
        positionNo: it.positionNo || '',
        isKey: !!it.isKey,
        issueWhId: it.issueWhId || null,
        childBomId: it.childBomId || null,
        remark: it.remark || '',
        substitutes: (it.substitutes || []).map((s, sIdx) => ({
          subItemId: s.subItemId,
          conversionRate: String(s.conversionRate || '1'),
          priority: s.priority || sIdx + 1,
          remark: s.remark || '',
        })),
      })),
      images: galleryItems.value.map((g, idx) => ({
        fileId: g.fileId,
        tag: g.tag || 'assembly',
        caption: g.origName || '',
        version: form.version.trim() || 'V1.0',
        isCover: !!g.isCover,
        sort: idx,
      })),
    }

    if (isEdit.value) {
      await updateBom(form.id, payload)
      ElMessage.success('BOM 更新成功')
    } else {
      await createBom(payload)
      ElMessage.success('BOM 创建成功')
    }
    drawerVisible.value = false
    await load()
    if (viewMode.value === 'cards' && cardParentItemId.value) {
      await loadCardBoms()
    }
  } finally {
    saving.value = false
  }
}

// ==================== 状态流转与删除 ====================

async function refreshCurrentView() {
  await load()
  if (viewMode.value === 'cards' && cardParentItemId.value) {
    await loadCardBoms()
  }
}

async function handleSubmit(row: MdmBom) {
  await submitBom(row.id)
  ElMessage.success('已提交审核')
  await refreshCurrentView()
}

async function handleAudit(row: MdmBom) {
  await ElMessageBox.confirm(`确认审核通过 BOM「${row.bomName} (${row.version})」？`, '审核确认', {
    type: 'warning',
  })
  await auditBom(row.id)
  ElMessage.success('审核通过')
  await refreshCurrentView()
}

async function handleUnaudit(row: MdmBom) {
  await ElMessageBox.confirm(`确认反审核 BOM「${row.bomName} (${row.version})」？`, '反审核确认', {
    type: 'warning',
  })
  await unauditBom(row.id)
  ElMessage.success('已反审核回草稿')
  await refreshCurrentView()
}

async function handleVoid(row: MdmBom) {
  await ElMessageBox.confirm(`确认作废 BOM「${row.bomName} (${row.version})」？`, '作废确认', {
    type: 'warning',
  })
  await voidBom(row.id)
  ElMessage.success('已作废')
  await refreshCurrentView()
}

async function handleSetDefault(row: MdmBom) {
  await setDefaultBom(row.id)
  ElMessage.success('已设为该成品的默认 BOM')
  await refreshCurrentView()
}

async function handleDelete(row: MdmBom) {
  await ElMessageBox.confirm(`确认删除 BOM「${row.bomName} (${row.version})」？`, '删除确认', {
    type: 'warning',
  })
  await deleteBom(row.id)
  ElMessage.success('删除成功')
  await refreshCurrentView()
}

// ==================== BOM 展开 / 反查 ====================

async function openExplode(row: MdmBom) {
  explodeTarget.value = row
  explodeParams.qty = Number(row.baseQty) || 1
  explodeParams.multiLevel = true
  explodeParams.mergeSame = true
  explodeParams.includeScrap = true
  explodeVisible.value = true
  await runExplode()
}

async function runExplode() {
  if (!explodeTarget.value) return
  explodeLoading.value = true
  try {
    explodeLines.value = await explodeBom(explodeTarget.value.id, {
      qty: explodeParams.qty,
      multiLevel: explodeParams.multiLevel,
      mergeSame: explodeParams.mergeSame,
      includeScrap: explodeParams.includeScrap,
    })
  } finally {
    explodeLoading.value = false
  }
}

function openWhereUsed(itemId?: string) {
  whereUsedItemId.value = itemId || ''
  whereUsedList.value = []
  whereUsedVisible.value = true
  if (whereUsedItemId.value) {
    runWhereUsed()
  }
}

async function runWhereUsed() {
  if (!whereUsedItemId.value) {
    whereUsedList.value = []
    return
  }
  whereUsedLoading.value = true
  try {
    whereUsedList.value = await whereUsedBom(whereUsedItemId.value)
  } finally {
    whereUsedLoading.value = false
  }
}

async function handleExport() {
  exporting.value = true
  try {
    await exportProvider('mdm.bom', { ...query })
  } finally {
    exporting.value = false
  }
}

function bomTypeTag(type: string) {
  return (BOM_TYPE_OPTIONS.find((o) => o.value === type)?.tagType || 'info') as
    | 'primary'
    | 'success'
    | 'warning'
    | 'info'
    | 'danger'
}

function docStatusTag(status: string) {
  return (BOM_DOC_STATUS_OPTIONS.find((o) => o.value === status)?.tagType || 'info') as
    | 'primary'
    | 'success'
    | 'warning'
    | 'info'
    | 'danger'
}

function fmtMoney(v?: string | number | null): string {
  if (v === null || v === undefined || v === '') return '-'
  const n = Number(v)
  return Number.isNaN(n) ? String(v) : n.toFixed(2)
}

function fmtNum(v?: string | number | null): string {
  if (v === null || v === undefined || v === '') return '-'
  const n = Number(v)
  return Number.isNaN(n) ? String(v) : Number(n.toFixed(4)).toString()
}

const explodeTotalAmount = computed(() =>
  explodeLines.value.reduce((sum, ln) => sum + (Number(ln.refAmount) || 0), 0),
)

const allListColumnDefs: ColumnDef[] = [
  { key: 'cover', label: '封面图' },
  { key: 'bomCode', label: 'BOM 编码', locked: true },
  { key: 'bomName', label: 'BOM 名称 / 版本' },
  { key: 'parentItem', label: '所属成品 / 母件' },
  { key: 'bomType', label: '类型' },
  { key: 'docStatus', label: '状态' },
  { key: 'counts', label: '子件 / 图纸' },
  { key: 'estCost', label: '预计材料成本' },
]

const listColumns = computed(() =>
  allListColumnDefs.filter((c) => c.key !== 'estCost' || canViewInvCost.value),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mdm.bom.list', allListColumnDefs)

function handleRowMoreCommand(row: MdmBom, cmd: string) {
  if (cmd === 'submit') handleSubmit(row)
  else if (cmd === 'audit') handleAudit(row)
  else if (cmd === 'void') handleVoid(row)
  else if (cmd === 'delete') handleDelete(row)
}

const actionColWidth = useActionColWidth(list, (row) => {
  const labels: ActionLabelInput[] = ['展开']
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('mdm:bom:edit')) {
    labels.push('编辑')
  }
  if (row.docStatus === 'pending' && hasPerm('mdm:bom:audit')) {
    labels.push('审核')
  }
  if (row.docStatus === 'approved' && hasPerm('mdm:bom:unaudit')) {
    labels.push('反审核')
  }
  if (row.docStatus === 'approved' && !row.isDefault && hasPerm('mdm:bom:edit')) {
    labels.push('设为默认')
  }
  if (row.docStatus === 'draft' || row.docStatus === 'rejected') {
    labels.push({ label: '更多', hasDropdown: true })
  }
  return labels
})

onMounted(async () => {
  await Promise.all([loadOptions(), load()])
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="viewMode === 'list' ? loading : cardLoading"
    :columns="viewMode === 'list' ? listColumns : []"
    :total="viewMode === 'list' ? total : undefined"
    @refresh="refreshCurrentView"
    @page-change="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form v-if="viewMode === 'list'" :inline="true" :model="query" @submit.prevent="search">
        <el-form-item label="关键词">
          <el-input
            v-model="query.keyword"
            placeholder="编码 / 名称 / 版本 / 成品"
            clearable
            style="width: 210px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="成品">
          <el-select
            v-model="query.parentItemId"
            placeholder="全部"
            filterable
            clearable
            style="width: 200px"
            @change="search"
          >
            <el-option
              v-for="it in parentCandidateItems"
              :key="it.id"
              :label="`${it.itemCode} - ${it.itemName}`"
              :value="it.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="BOM 类型">
          <el-select v-model="query.bomType" placeholder="全部" clearable style="width: 125px" @change="search">
            <el-option v-for="o in BOM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="单据状态">
          <el-select v-model="query.docStatus" placeholder="全部" clearable style="width: 115px" @change="search">
            <el-option v-for="o in BOM_DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>

      <el-form v-else :inline="true" @submit.prevent="loadCardBoms">
        <el-form-item label="成品 / 半成品">
          <el-select
            v-model="cardParentItemId"
            placeholder="请选择成品 / 半成品查看其全部 BOM"
            filterable
            clearable
            style="width: 320px"
            @change="loadCardBoms"
          >
            <el-option
              v-for="it in items"
              :key="it.id"
              :label="`${it.itemCode} - ${it.itemName}`"
              :value="it.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" :disabled="!cardParentItemId" @click="loadCardBoms">
            查询
          </el-button>
          <el-button :icon="Refresh" @click="cardParentItemId = ''; cardBoms = []; selectedCompareIds = []">
            重置
          </el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #header>
      <el-radio-group v-model="viewMode" @change="selectedCompareIds = []">
        <el-radio-button value="list">BOM 列表视图</el-radio-button>
        <el-radio-button value="cards">多 BOM 卡片并排</el-radio-button>
      </el-radio-group>
    </template>

    <template #toolbar>
      <el-button v-perm="'mdm:bom:add'" type="primary" :icon="Plus" @click="openCreate">
        新增 BOM
      </el-button>
      <el-button v-perm="'mdm:bom:import'" :icon="Upload" @click="importVisible = true">
        导入
      </el-button>
      <el-button v-perm="'mdm:bom:export'" :icon="Download" :loading="exporting" @click="handleExport">
        导出
      </el-button>
      <el-button @click="openWhereUsed()">BOM 反查</el-button>
      <el-button
        type="warning"
        plain
        :disabled="selectedCompareIds.length < 2"
        @click="openCompare"
      >
        并排矩阵对比 ({{ selectedCompareIds.length }})
      </el-button>
    </template>

    <!-- 模式一：列表视图 -->
    <el-table
      v-if="viewMode === 'list'"
      v-loading="loading"
      :data="list"
      height="100%"
      border
      stripe
      @selection-change="handleTableSelectionChange"
    >
      <el-table-column type="selection" width="44" fixed="left" />
      <el-table-column v-if="isListColVisible('cover')" label="封面图" width="76" align="center">
        <template #default="{ row }">
          <div
            class="mx-auto flex h-11 w-11 cursor-pointer items-center justify-center overflow-hidden rounded border border-gray-100 bg-gray-50"
            @click="row.coverFileId && openLightbox(row.coverFileId, `${row.bomName} (${row.version})`)"
          >
            <img
              v-if="row.coverFileId && thumbUrls[row.coverFileId]"
              :src="thumbUrls[row.coverFileId]"
              :alt="row.bomName"
              class="h-full w-full object-cover"
            />
            <span v-else class="text-[10px] text-gray-400">无图</span>
          </div>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isListColVisible('bomCode')"
        prop="bomCode"
        label="BOM 编码"
        width="150"
        fixed="left"
      />
      <el-table-column
        v-if="isListColVisible('bomName')"
        label="BOM 名称 / 版本"
        min-width="190"
        show-overflow-tooltip
      >
        <template #default="{ row }">
          <div class="flex items-center gap-1.5">
            <span class="truncate font-medium text-gray-800">{{ row.bomName }}</span>
            <el-tag size="small" effect="plain">{{ row.version }}</el-tag>
            <el-tag v-if="row.isDefault" size="small" type="success" effect="dark">默认</el-tag>
          </div>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isListColVisible('parentItem')"
        label="所属成品 / 母件"
        min-width="210"
        show-overflow-tooltip
      >
        <template #default="{ row }">
          <div class="flex items-center justify-between gap-2">
            <div class="min-w-0">
              <div class="truncate font-medium">{{ row.parentItemName || '-' }}</div>
              <div class="truncate text-xs text-gray-400">{{ row.parentItemCode }}</div>
            </div>
            <el-button link type="primary" @click="switchToCardsForParent(row.parentItemId)">
              同品对比
            </el-button>
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('bomType')" label="类型" width="115" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="bomTypeTag(row.bomType)">{{ labelOf(BOM_TYPE_OPTIONS, row.bomType) }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="状态" width="90" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="docStatusTag(row.docStatus)">
            {{ labelOf(BOM_DOC_STATUS_OPTIONS, row.docStatus) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('counts')" label="子件 / 图纸" width="110" align="center">
        <template #default="{ row }">{{ row.itemCount }} 项 / {{ row.imageCount }} 图</template>
      </el-table-column>
      <el-table-column
        v-if="canViewInvCost && isListColVisible('estCost')"
        label="预计材料成本(未税/含税)"
        width="185"
        align="right"
      >
        <template #default="{ row }">
          <div class="text-xs">
            <div class="text-blue-600">未税 ¥{{ fmtMoney(row.estCostExclTax) }}</div>
            <div class="text-orange-600">含税 ¥{{ fmtMoney(row.estCostInclTax) }}</div>
          </div>
        </template>
      </el-table-column>
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openExplode(row)">展开</el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              v-perm="'mdm:bom:edit'"
              link
              type="primary"
              @click="openEdit(row)"
            >
              编辑
            </el-button>
            <el-button
              v-if="row.docStatus === 'pending'"
              v-perm="'mdm:bom:audit'"
              link
              type="success"
              @click="handleAudit(row)"
            >
              审核
            </el-button>
            <el-button
              v-if="row.docStatus === 'approved'"
              v-perm="'mdm:bom:unaudit'"
              link
              type="warning"
              @click="handleUnaudit(row)"
            >
              反审核
            </el-button>
            <el-button
              v-if="row.docStatus === 'approved' && !row.isDefault"
              v-perm="'mdm:bom:edit'"
              link
              type="success"
              @click="handleSetDefault(row)"
            >
              设为默认
            </el-button>
            <el-dropdown
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              trigger="click"
              @command="(cmd: string) => handleRowMoreCommand(row, cmd)"
            >
              <el-button link type="primary">
                更多<el-icon class="el-icon--right"><ArrowDown /></el-icon>
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item v-perm="'mdm:bom:edit'" command="submit">提交</el-dropdown-item>
                  <el-dropdown-item
                    v-if="row.docStatus === 'draft'"
                    v-perm="'mdm:bom:audit'"
                    command="audit"
                  >
                    审核
                  </el-dropdown-item>
                  <el-dropdown-item v-perm="'mdm:bom:edit'" command="void">作废</el-dropdown-item>
                  <el-dropdown-item
                    v-perm="'mdm:bom:remove'"
                    command="delete"
                    divided
                    style="color: var(--el-color-danger)"
                  >
                    删除
                  </el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <!-- 模式二：按成品聚合的多 BOM 卡片并排模式 -->
    <div v-else v-loading="cardLoading" class="h-full overflow-y-auto pr-1">
      <el-empty
        v-if="!cardParentItemId"
        description="请在上方选择一个成品 / 半成品，平铺展示其所有 BOM 版本并进行并排对比"
      />
      <el-empty v-else-if="cardBoms.length === 0" description="该成品暂无 BOM，点击右上角「新增 BOM」创建" />

      <div v-else class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
        <div
          v-for="b in cardBoms"
          :key="b.id"
          class="flex flex-col overflow-hidden rounded-xl border bg-white transition hover:shadow-md"
          :class="selectedCompareIds.includes(b.id) ? 'border-amber-400 ring-2 ring-amber-100' : 'border-gray-200'"
        >
          <div
            class="relative flex h-44 cursor-pointer items-center justify-center bg-gray-50"
            @click="b.coverFileId && openLightbox(b.coverFileId, `${b.bomName} (${b.version})`)"
          >
            <img
              v-if="b.coverFileId && thumbUrls[b.coverFileId]"
              :src="thumbUrls[b.coverFileId]"
              :alt="b.bomName"
              class="h-full w-full object-cover"
            />
            <span v-else class="text-xs text-gray-400">暂无封面图</span>

            <div class="absolute left-2 top-2 flex gap-1">
              <el-tag v-if="b.isDefault" size="small" type="success" effect="dark">默认 BOM</el-tag>
              <el-tag size="small" type="primary" effect="dark">{{ b.version }}</el-tag>
            </div>
            <div class="absolute right-2 top-2 rounded bg-white/90 px-1.5 py-0.5" @click.stop>
              <el-checkbox
                :model-value="selectedCompareIds.includes(b.id)"
                label="对比"
                size="small"
                @change="toggleCardCompare(b.id)"
              />
            </div>
          </div>

          <div class="flex flex-1 flex-col justify-between p-3.5">
            <div class="space-y-1.5">
              <div class="truncate text-base font-semibold text-gray-800" :title="b.bomName">{{ b.bomName }}</div>
              <div class="flex flex-wrap items-center gap-1.5 text-xs">
                <span class="font-mono text-gray-400">{{ b.bomCode }}</span>
                <el-tag size="small" :type="bomTypeTag(b.bomType)">{{ labelOf(BOM_TYPE_OPTIONS, b.bomType) }}</el-tag>
                <el-tag size="small" :type="docStatusTag(b.docStatus)">
                  {{ labelOf(BOM_DOC_STATUS_OPTIONS, b.docStatus) }}
                </el-tag>
              </div>
              <div class="text-xs text-gray-500">
                基准产出：{{ fmtNum(b.baseQty) }} · 子件 {{ b.itemCount }} 项 · 图纸 {{ b.imageCount }} 张
              </div>
              <div v-if="canViewInvCost" class="rounded bg-gray-50 p-2 text-xs">
                <div class="flex justify-between">
                  <span class="text-gray-500">预计材料成本(未税)</span>
                  <strong class="text-blue-600">¥{{ fmtMoney(b.estCostExclTax) }}</strong>
                </div>
                <div class="mt-0.5 flex justify-between">
                  <span class="text-gray-500">预计材料成本(含税)</span>
                  <strong class="text-orange-600">¥{{ fmtMoney(b.estCostInclTax) }}</strong>
                </div>
              </div>
            </div>

            <div class="mt-3 flex flex-wrap items-center justify-end gap-1.5 border-t border-gray-100 pt-2.5">
              <el-button link type="primary" size="small" @click="openExplode(b)">展开</el-button>
              <el-button
                v-if="b.docStatus === 'draft' || b.docStatus === 'rejected'"
                v-perm="'mdm:bom:edit'"
                link
                type="primary"
                size="small"
                @click="openEdit(b)"
              >
                编辑
              </el-button>
              <el-button
                v-if="b.docStatus === 'draft' || b.docStatus === 'pending'"
                v-perm="'mdm:bom:audit'"
                link
                type="success"
                size="small"
                @click="handleAudit(b)"
              >
                审核
              </el-button>
              <el-button
                v-if="b.docStatus === 'approved' && !b.isDefault"
                v-perm="'mdm:bom:edit'"
                link
                type="success"
                size="small"
                @click="handleSetDefault(b)"
              >
                设为默认
              </el-button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <template #extra>
      <!-- 新建 / 编辑 BOM 抽屉 -->
      <el-drawer
        v-model="drawerVisible"
        :title="isEdit ? '编辑 BOM 物料清单' : '新增 BOM 物料清单'"
        size="78%"
        destroy-on-close
      >
      <el-tabs v-model="drawerTab">
        <el-tab-pane label="基本属性" name="basic">
          <el-form label-width="110px" class="max-w-3xl">
            <div class="grid grid-cols-1 gap-x-6 sm:grid-cols-2">
              <el-form-item label="BOM 编码" required>
                <el-input v-model="form.bomCode" placeholder="如 BOM-FG001-V1" />
              </el-form-item>
              <el-form-item label="BOM 名称" required>
                <el-input v-model="form.bomName" placeholder="如 标准版 / 出口高配版" />
              </el-form-item>
              <el-form-item label="成品 / 母件" required>
                <el-select v-model="form.parentItemId" filterable placeholder="选择成品或半成品" class="w-full">
                  <el-option
                    v-for="it in items"
                    :key="it.id"
                    :label="`${it.itemCode} - ${it.itemName}`"
                    :value="it.id"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="BOM 类型">
                <el-select v-model="form.bomType" class="w-full">
                  <el-option v-for="o in BOM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
                </el-select>
              </el-form-item>
              <el-form-item label="版本号">
                <el-input v-model="form.version" placeholder="V1.0" />
              </el-form-item>
              <el-form-item label="基准产出量">
                <el-input v-model="form.baseQty" placeholder="1" />
              </el-form-item>
              <el-form-item label="生效日期">
                <el-date-picker v-model="form.effectiveFrom" type="datetime" value-format="YYYY-MM-DDTHH:mm:ssZ" class="w-full" />
              </el-form-item>
              <el-form-item label="失效日期">
                <el-date-picker v-model="form.effectiveTo" type="datetime" value-format="YYYY-MM-DDTHH:mm:ssZ" class="w-full" />
              </el-form-item>
              <el-form-item label="设为默认">
                <el-switch v-model="form.isDefault" />
                <span class="ml-2 text-xs text-gray-400">审核通过后生效（同成品唯一默认）</span>
              </el-form-item>
            </div>
            <el-form-item label="备注">
              <el-input v-model="form.remark" type="textarea" :rows="3" />
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane :label="`子件明细 (${form.items.length})`" name="items">
          <div class="mb-3 flex justify-between">
            <span class="text-xs text-gray-500">保存时系统自动执行 DFS 防循环引用检测</span>
            <el-button type="primary" size="small" @click="addBomLine">添加子件行</el-button>
          </div>
          <el-table :data="form.items" border size="small">
            <el-table-column type="index" label="#" width="44" align="center" />
            <el-table-column label="子件物料" min-width="220">
              <template #default="{ row }">
                <el-select
                  v-model="row.childItemId"
                  filterable
                  placeholder="选择子件"
                  size="small"
                  class="w-full"
                  @change="onChildItemChange(row)"
                >
                  <el-option
                    v-for="it in items"
                    :key="it.id"
                    :label="`${it.itemCode} - ${it.itemName}`"
                    :value="it.id"
                  />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="单位" width="110">
              <template #default="{ row }">
                <el-select v-model="row.unitId" size="small" class="w-full">
                  <el-option v-for="u in units" :key="u.id" :label="u.unitName" :value="u.id" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="用量" width="105">
              <template #default="{ row }">
                <el-input v-model="row.qty" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="损耗(%)" width="90">
              <template #default="{ row }">
                <el-input v-model="row.scrapRate" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="位号" width="100">
              <template #default="{ row }">
                <el-input v-model="row.positionNo" size="small" placeholder="如 U1" />
              </template>
            </el-table-column>
            <el-table-column label="关键件" width="68" align="center">
              <template #default="{ row }">
                <el-checkbox v-model="row.isKey" />
              </template>
            </el-table-column>
            <el-table-column label="发料仓" width="130">
              <template #default="{ row }">
                <el-select v-model="row.issueWhId" clearable size="small" class="w-full">
                  <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="替代料" width="90" align="center">
              <template #default="{ row, $index }">
                <el-button link type="primary" size="small" @click="openSubstitutes($index)">
                  替代({{ row.substitutes?.length || 0 }})
                </el-button>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="64" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="removeBomLine($index)">删</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane :label="`图纸与图片 (${galleryItems.length})`" name="images">
          <ImageGallery
            v-model="galleryItems"
            biz-type="mdm_bom"
            :biz-id="form.id"
            :tags="['assembly', 'exploded', 'blueprint', 'label']"
            :allow-cover="true"
          />
        </el-tab-pane>
      </el-tabs>

      <template #footer>
        <div class="flex justify-end gap-2">
          <el-button @click="drawerVisible = false">取消</el-button>
          <el-button type="primary" :loading="saving" @click="handleSave">保存 BOM</el-button>
        </div>
      </template>
    </el-drawer>

    <!-- 替代料编辑弹窗 -->
    <el-dialog v-model="subDialogVisible" title="子件替代料配置" width="680px" append-to-body>
      <div class="mb-3 flex justify-end">
        <el-button type="primary" size="small" @click="addSubstituteRow">添加替代料</el-button>
      </div>
      <el-table :data="subDraft" border size="small">
        <el-table-column label="替代物料" min-width="220">
          <template #default="{ row }">
            <el-select v-model="row.subItemId" filterable size="small" class="w-full">
              <el-option
                v-for="it in items"
                :key="it.id"
                :label="`${it.itemCode} - ${it.itemName}`"
                :value="it.id"
              />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="换算比例" width="110">
          <template #default="{ row }">
            <el-input v-model="row.conversionRate" size="small" />
          </template>
        </el-table-column>
        <el-table-column label="优先级" width="90">
          <template #default="{ row }">
            <el-input-number v-model="row.priority" :min="1" size="small" controls-position="right" class="w-full" />
          </template>
        </el-table-column>
        <el-table-column label="备注" min-width="120">
          <template #default="{ row }">
            <el-input v-model="row.remark" size="small" />
          </template>
        </el-table-column>
        <el-table-column label="操作" width="60" align="center">
          <template #default="{ $index }">
            <el-button link type="danger" size="small" @click="subDraft.splice($index, 1)">删</el-button>
          </template>
        </el-table-column>
      </el-table>
      <template #footer>
        <el-button @click="subDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="saveSubstitutes">确定</el-button>
      </template>
    </el-dialog>

    <!-- BOM 展开弹窗 -->
    <el-dialog
      v-model="explodeVisible"
      :title="explodeTarget ? `BOM 展开 — ${explodeTarget.bomName} (${explodeTarget.version})` : 'BOM 展开'"
      width="980px"
      top="6vh"
    >
      <div class="mb-3 flex flex-wrap items-center gap-4">
        <div class="flex items-center gap-2 text-sm">
          <span>计划产量：</span>
          <el-input-number v-model="explodeParams.qty" :min="0.0001" :step="1" size="small" />
        </div>
        <el-checkbox v-model="explodeParams.multiLevel">多层展平（至采购件/原材料）</el-checkbox>
        <el-checkbox v-model="explodeParams.mergeSame">按物料合并净需求</el-checkbox>
        <el-checkbox v-model="explodeParams.includeScrap">计入损耗率</el-checkbox>
        <el-button type="primary" size="small" :loading="explodeLoading" @click="runExplode">重新计算</el-button>
      </div>

      <el-table v-loading="explodeLoading" :data="explodeLines" border stripe max-height="460" size="small">
        <el-table-column prop="level" label="层级" width="60" align="center" />
        <el-table-column prop="itemCode" label="子件编码" width="130" />
        <el-table-column prop="itemName" label="子件名称" min-width="160" />
        <el-table-column prop="spec" label="规格" min-width="120" />
        <el-table-column prop="unitName" label="单位" width="65" align="center" />
        <el-table-column label="基础用量" width="100" align="right">
          <template #default="{ row }">{{ fmtNum(row.baseQty) }}</template>
        </el-table-column>
        <el-table-column label="损耗(%)" width="80" align="right">
          <template #default="{ row }">{{ fmtNum(row.scrapRate) }}%</template>
        </el-table-column>
        <el-table-column label="含损耗净需求" width="115" align="right">
          <template #default="{ row }">
            <strong class="text-blue-600">{{ fmtNum(row.netQty) }}</strong>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" label="参考单价" width="95" align="right">
          <template #default="{ row }">¥{{ fmtMoney(row.refCost) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" label="预计金额" width="110" align="right">
          <template #default="{ row }">¥{{ fmtMoney(row.refAmount) }}</template>
        </el-table-column>
      </el-table>

      <div v-if="canViewInvCost" class="mt-3 text-right text-sm">
        预计材料合计金额：<strong class="text-base text-orange-600">¥{{ fmtMoney(explodeTotalAmount) }}</strong>
      </div>
    </el-dialog>

    <!-- BOM 反查（Where-Used）弹窗 -->
    <el-dialog v-model="whereUsedVisible" title="BOM 反查（Where-Used）" width="880px" top="6vh">
      <div class="mb-3 flex items-center gap-3">
        <el-select
          v-model="whereUsedItemId"
          filterable
          placeholder="选择任意原材料 / 半成品查询其被哪些上级 BOM 引用"
          style="width: 360px"
          @change="runWhereUsed"
        >
          <el-option
            v-for="it in items"
            :key="it.id"
            :label="`${it.itemCode} - ${it.itemName}`"
            :value="it.id"
          />
        </el-select>
        <el-button type="primary" :loading="whereUsedLoading" @click="runWhereUsed">反查</el-button>
      </div>

      <el-table v-loading="whereUsedLoading" :data="whereUsedList" border stripe max-height="420" size="small">
        <el-table-column prop="bomCode" label="上级 BOM 编码" width="150" />
        <el-table-column label="BOM 名称 / 版本" min-width="180">
          <template #default="{ row }">
            <span>{{ row.bomName }}</span>
            <el-tag size="small" class="ml-1">{{ row.version }}</el-tag>
            <el-tag v-if="row.isDefault" size="small" type="success" class="ml-1">默认</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="上级成品" min-width="180">
          <template #default="{ row }">{{ row.parentItemCode }} - {{ row.parentItemName }}</template>
        </el-table-column>
        <el-table-column label="状态" width="85" align="center">
          <template #default="{ row }">
            <el-tag size="small" :type="docStatusTag(row.docStatus)">
              {{ labelOf(BOM_DOC_STATUS_OPTIONS, row.docStatus) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="单耗 / 损耗" width="130" align="right">
          <template #default="{ row }">
            {{ fmtNum(row.qty) }} {{ row.unitName }} ({{ fmtNum(row.scrapRate) }}%)
          </template>
        </el-table-column>
        <el-table-column prop="positionNo" label="位号" width="90" />
      </el-table>
    </el-dialog>

    <!-- 多 BOM 并排差异矩阵抽屉 -->
    <BomCompareDrawer v-model="compareVisible" :bom-ids="selectedCompareIds" />

    <!-- 导入弹窗 -->
    <ImpExpDialog v-model="importVisible" provider-key="mdm.bom" title="导入 BOM 物料清单" @imported="refreshCurrentView" />

      <!-- 封面图高清灯箱 -->
      <el-dialog v-model="lightboxVisible" :title="lightboxTitle" width="800px" top="5vh">
        <div class="flex max-h-[75vh] items-center justify-center overflow-auto">
          <img v-if="lightboxUrl" :src="lightboxUrl" :alt="lightboxTitle" class="max-h-[72vh] max-w-full object-contain" />
        </div>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
