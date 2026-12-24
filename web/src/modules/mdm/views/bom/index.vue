<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, ArrowLeft, Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  ImpExpDialog,
  ListPageLayout,
  useActionColWidth,
  useColumnConfig,
  useFieldPerm,
  type ActionLabelInput,
  type ColumnDef,
} from '@/erp-kit'
import { fetchFileObjectUrl, exportProvider } from '@/modules/platform/api'
import {
  auditBom,
  BOM_DOC_STATUS_OPTIONS,
  BOM_TYPE_OPTIONS,
  deleteBom,
  explodeBom,
  labelOf,
  listBoms,
  listItems,
  listUnits,
  listWarehouses,
  setDefaultBom,
  submitBom,
  unauditBom,
  unwrapList,
  voidBom,
  whereUsedBom,
  type BomExplodeLine,
  type BomWhereUsedItem,
  type MdmBom,
  type MdmItem,
  type MdmUnit,
  type MdmWarehouse,
  getMdmOptions,
} from '@/modules/mdm/api'
import BomCompareDrawer from './BomCompareDrawer.vue'
import BomEditorDrawer from './BomEditorDrawer.vue'
import BomMindMap from './BomMindMap.vue'

const { t } = useI18n()
const { canViewInvCost } = useFieldPerm()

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

// 聚焦单 BOM / 新建树形工作台状态
const mindMapMode = ref(false)
const mindMapCreateMode = ref(false)
const mindMapParentItemId = ref('')
const mindMapFocusBomId = ref<string | null>(null)
const mindMapParentLabel = ref('')
const mindMapHistory = ref<Array<{ itemId: string; bomId: string | null; label: string }>>([])
const mindMapRef = ref<InstanceType<typeof BomMindMap> | null>(null)

// 对比勾选状态
const selectedCompareIds = ref<string[]>([])
const compareVisible = ref(false)

// 导入导出
const importVisible = ref(false)
const exporting = ref(false)

// BOM 完整属性/新建抽屉
const editorVisible = ref(false)
const editingBomId = ref<string | null>(null)
const presetParentItemId = ref<string | null>(null)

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

const parentCandidateItems = computed(() =>
  items.value.filter(
    (i) => i.itemType !== 'service' && (i.itemType === 'finished' || i.itemType === 'semi' || i.supplyType !== 'buy'),
  ),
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
    ElMessage.error(t('mdm.bom.imagePreviewFailed'))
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
  const opts = await getMdmOptions()
  items.value = opts.items || []
  units.value = opts.units || []
  warehouses.value = opts.warehouses || []
}

function handleTableSelectionChange(rows: MdmBom[]) {
  selectedCompareIds.value = rows.map((r) => r.id)
}

function openCompare() {
  if (selectedCompareIds.value.length < 2) {
    ElMessage.warning(t('mdm.bom.compareMinWarn'))
    return
  }
  if (selectedCompareIds.value.length > 4) {
    ElMessage.warning(t('mdm.bom.compareMaxWarn'))
    return
  }
  compareVisible.value = true
}

function openCompareWithIds(ids: string[]) {
  selectedCompareIds.value = ids
  openCompare()
}

// ==================== 列表 <-> 脑图编辑切换 ====================

function enterMindMapForRow(row: MdmBom) {
  mindMapHistory.value = []
  mindMapCreateMode.value = false
  mindMapParentItemId.value = row.parentItemId
  mindMapFocusBomId.value = row.id
  mindMapParentLabel.value = [row.parentItemCode, row.parentItemName].filter(Boolean).join(' - ')
  mindMapMode.value = true
}

function handleNavigateMindMapItem(payload: { itemId: string; itemLabel?: string; bomId?: string }) {
  if (!payload.itemId || (payload.itemId === mindMapParentItemId.value && payload.bomId === mindMapFocusBomId.value)) {
    return
  }
  if (mindMapParentItemId.value) {
    mindMapHistory.value.push({
      itemId: mindMapParentItemId.value,
      bomId: mindMapFocusBomId.value,
      label: mindMapParentLabel.value || mindMapParentItemId.value,
    })
  }
  const it = items.value.find((x) => x.id === payload.itemId)
  mindMapCreateMode.value = false
  mindMapParentItemId.value = payload.itemId
  mindMapFocusBomId.value = payload.bomId || null
  mindMapParentLabel.value = payload.itemLabel || (it ? `${it.itemCode} - ${it.itemName}` : '')
}

function backToPrevMindMap(index?: number) {
  if (mindMapHistory.value.length === 0) return
  const targetIdx = typeof index === 'number' ? index : mindMapHistory.value.length - 1
  const target = mindMapHistory.value[targetIdx]
  if (!target) return
  mindMapHistory.value = mindMapHistory.value.slice(0, targetIdx)
  mindMapCreateMode.value = false
  mindMapParentItemId.value = target.itemId
  mindMapFocusBomId.value = target.bomId
  mindMapParentLabel.value = target.label
}

function backToList() {
  mindMapHistory.value = []
  mindMapCreateMode.value = false
  mindMapFocusBomId.value = null
  mindMapMode.value = false
  load()
}

// ==================== 新建（树形工作台） / 完整属性抽屉 ====================

function openCreate(parentId?: string) {
  mindMapHistory.value = []
  mindMapCreateMode.value = true
  mindMapFocusBomId.value = null
  presetParentItemId.value = parentId || null
  mindMapParentItemId.value = parentId || ''
  mindMapParentLabel.value = ''
  mindMapMode.value = true
}

async function handleWorkspaceCreated(saved: MdmBom) {
  await load()
  mindMapCreateMode.value = false
  mindMapParentItemId.value = saved.parentItemId
  mindMapFocusBomId.value = saved.id
  const it = items.value.find((x) => x.id === saved.parentItemId)
  mindMapParentLabel.value = it ? `${it.itemCode} - ${it.itemName}` : saved.bomName
}

function openFullEditorDrawer(bomId: string) {
  editingBomId.value = bomId
  presetParentItemId.value = null
  editorVisible.value = true
}

async function handleEditorSaved(saved: MdmBom) {
  await load()
  if (mindMapMode.value) {
    mindMapRef.value?.reload()
  } else if (saved.parentItemId) {
    // 新建后直接切入该成品的脑图视图，便于继续可视化编辑子件与替代料
    mindMapParentItemId.value = saved.parentItemId
    mindMapParentLabel.value = [saved.parentItemCode, saved.parentItemName].filter(Boolean).join(' - ')
    mindMapMode.value = true
  }
}

// ==================== 状态流转与删除 ====================

async function handleSubmit(row: MdmBom) {
  await submitBom(row.id)
  ElMessage.success(t('mdm.bom.submitted'))
  await load()
}

async function handleAudit(row: MdmBom) {
  await ElMessageBox.confirm(t('mdm.bom.auditConfirm', { name: row.bomName, version: row.version }), t('mdm.bom.auditConfirmTitle'), {
    type: 'warning',
  })
  await auditBom(row.id)
  ElMessage.success(t('mdm.bom.audited'))
  await load()
}

async function handleUnaudit(row: MdmBom) {
  await ElMessageBox.confirm(t('mdm.bom.unauditConfirm', { name: row.bomName, version: row.version }), t('mdm.bom.unauditConfirmTitle'), {
    type: 'warning',
  })
  await unauditBom(row.id)
  ElMessage.success(t('mdm.bom.unaudited'))
  await load()
}

async function handleVoid(row: MdmBom) {
  await ElMessageBox.confirm(t('mdm.bom.voidConfirm', { name: row.bomName, version: row.version }), t('mdm.bom.voidConfirmTitle'), {
    type: 'warning',
  })
  await voidBom(row.id)
  ElMessage.success(t('mdm.bom.voided'))
  await load()
}

async function handleSetDefault(row: MdmBom) {
  await setDefaultBom(row.id)
  ElMessage.success(t('mdm.bom.setDefaultSuccess'))
  await load()
}

async function handleDelete(row: MdmBom) {
  await ElMessageBox.confirm(t('mdm.bom.deleteConfirm', { name: row.bomName, version: row.version }), t('mdm.common.deleteConfirmTitle'), {
    type: 'warning',
  })
  await deleteBom(row.id)
  ElMessage.success(t('mdm.bom.deleteSuccess'))
  await load()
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
  { key: 'cover', get label() { return t('mdm.bom.cover') } },
  { key: 'bomCode', get label() { return t('mdm.bom.bomCode') }, locked: true },
  { key: 'bomName', get label() { return t('mdm.bom.bomNameVersion') } },
  { key: 'parentItem', get label() { return t('mdm.bom.parentItemFull') } },
  { key: 'bomType', get label() { return t('mdm.bom.typeShort') } },
  { key: 'docStatus', get label() { return t('mdm.common.status') } },
  { key: 'counts', get label() { return t('mdm.bom.countsCol') } },
  { key: 'estCost', get label() { return t('mdm.bom.estCostCol') } },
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
  const labels: ActionLabelInput[] = [t('mdm.bom.explode')]
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('mdm:bom:edit')) {
    labels.push(t('mdm.common.edit'))
  }
  if (row.docStatus === 'pending' && hasPerm('mdm:bom:audit')) {
    labels.push(t('mdm.bom.directAudit'))
  }
  if (row.docStatus === 'approved' && hasPerm('mdm:bom:unaudit')) {
    labels.push(t('mdm.bom.unaudit'))
  }
  if (row.docStatus === 'approved' && !row.isDefault && hasPerm('mdm:bom:edit')) {
    labels.push(t('mdm.bom.setDefault'))
  }
  if (row.docStatus === 'draft' || row.docStatus === 'rejected') {
    labels.push({ label: t('mdm.common.more'), hasDropdown: true })
  }
  return labels
})

const route = useRoute()

onMounted(async () => {
  const qParent = typeof route.query.parentItemId === 'string' ? route.query.parentItemId.trim() : ''
  if (qParent) {
    query.parentItemId = qParent
  }
  await Promise.all([loadOptions(), load()])
})
</script>

<template>
  <!-- 单 BOM 聚焦 / 树形新建工作台 -->
  <div v-if="mindMapMode" class="flex h-full flex-col gap-2 p-3">
    <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-gray-200 bg-white px-3 py-1.5">
      <div class="flex flex-wrap items-center gap-2">
        <el-button :icon="ArrowLeft" size="small" @click="backToList">{{ t('mdm.bom.backToList') }}</el-button>
        <el-button
          v-if="mindMapHistory.length > 0"
          :icon="ArrowLeft"
          size="small"
          type="primary"
          plain
          @click="backToPrevMindMap()"
        >
          {{ t('mdm.bom.backToPrev') }}
        </el-button>
        <div class="flex flex-wrap items-center gap-1 text-sm font-semibold text-gray-800">
          <span>{{ mindMapCreateMode ? t('mdm.bom.createTreeTitle') : t('mdm.bom.bomStruct') }}</span>
          <template v-for="(h, idx) in mindMapHistory" :key="`${h.itemId}-${idx}`">
            <span class="text-gray-300">/</span>
            <button
              type="button"
              class="cursor-pointer font-normal text-gray-500 hover:text-indigo-600 hover:underline"
              @click="backToPrevMindMap(idx)"
            >
              {{ h.label }}
            </button>
          </template>
          <span v-if="!mindMapCreateMode && mindMapParentLabel" class="font-normal text-gray-500">
            {{ mindMapHistory.length > 0 ? '/' : '·' }} {{ mindMapParentLabel }}
          </span>
        </div>
      </div>
    </div>

    <div class="min-h-0 flex-1">
      <BomMindMap
        ref="mindMapRef"
        :mode="mindMapCreateMode ? 'create' : 'view'"
        :item-id="mindMapParentItemId"
        :focus-bom-id="mindMapFocusBomId"
        :preset-parent-item-id="presetParentItemId"
        :items="items"
        :units="units"
        :warehouses="warehouses"
        height="100%"
        @created="handleWorkspaceCreated"
        @edit-bom="(bid) => openFullEditorDrawer(bid)"
        @switch-bom="(bid) => (mindMapFocusBomId = bid)"
        @navigate-item="handleNavigateMindMapItem"
        @changed="load"
      />
    </div>

    <BomEditorDrawer
      v-model="editorVisible"
      :bom-id="editingBomId"
      :preset-parent-item-id="presetParentItemId"
      :items="items"
      :units="units"
      :warehouses="warehouses"
      @saved="handleEditorSaved"
    />
    <BomCompareDrawer v-model="compareVisible" :bom-ids="selectedCompareIds" />
  </div>

  <!-- 默认列表展示 -->
  <ListPageLayout
    v-else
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
            :placeholder="t('mdm.bom.keywordPlaceholder')"
            clearable
            style="width: 210px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item :label="t('mdm.bom.parentItem')">
          <el-select
            v-model="query.parentItemId"
            :placeholder="t('mdm.common.all')"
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
        <el-form-item :label="t('mdm.bom.bomType')">
          <el-select v-model="query.bomType" :placeholder="t('mdm.common.all')" clearable style="width: 125px" @change="search">
            <el-option v-for="o in BOM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('mdm.bom.docStatus')">
          <el-select v-model="query.docStatus" :placeholder="t('mdm.common.all')" clearable style="width: 115px" @change="search">
            <el-option v-for="o in BOM_DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('mdm.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('mdm.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mdm:bom:add'" type="primary" :icon="Plus" @click="openCreate()">
        {{ t('mdm.bom.add') }}
      </el-button>
      <el-button v-perm="'mdm:bom:import'" :icon="Upload" @click="importVisible = true">
        {{ t('mdm.common.import') }}
      </el-button>
      <el-button v-perm="'mdm:bom:export'" :icon="Download" :loading="exporting" @click="handleExport">
        {{ t('mdm.common.export') }}
      </el-button>
      <el-button @click="openWhereUsed()">{{ t('mdm.bom.whereUsed') }}</el-button>
      <el-button
        type="warning"
        plain
        :disabled="selectedCompareIds.length < 2"
        @click="openCompare"
      >
        {{ t('mdm.bom.compareBtn', { count: selectedCompareIds.length }) }}
      </el-button>
    </template>

    <el-table
      v-loading="loading"
      :data="list"
      height="100%"
      border
      stripe
      @selection-change="handleTableSelectionChange"
    >
      <el-table-column type="selection" width="44" fixed="left" />
      <el-table-column v-if="isListColVisible('cover')" :label="t('mdm.bom.cover')" width="76" align="center">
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
            <span v-else class="text-[10px] text-gray-400">{{ t('mdm.bom.noImage') }}</span>
          </div>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isListColVisible('bomCode')"
        prop="bomCode"
        :label="t('mdm.bom.bomCode')"
        width="150"
        fixed="left"
      />
      <el-table-column
        v-if="isListColVisible('bomName')"
        :label="t('mdm.bom.bomNameVersion')"
        min-width="190"
        show-overflow-tooltip
      >
        <template #default="{ row }">
          <div class="flex items-center gap-1.5">
            <span class="truncate font-medium text-gray-800">{{ row.bomName }}</span>
            <el-tag size="small" effect="plain">{{ row.version }}</el-tag>
            <el-tag v-if="row.isDefault" size="small" type="success" effect="dark">{{ t('mdm.common.default') }}</el-tag>
          </div>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isListColVisible('parentItem')"
        :label="t('mdm.bom.parentItemFull')"
        min-width="210"
        show-overflow-tooltip
      >
        <template #default="{ row }">
          <div class="flex items-center justify-between gap-2">
            <div class="min-w-0">
              <div class="truncate font-medium">{{ row.parentItemName || '-' }}</div>
              <div class="truncate text-xs text-gray-400">{{ row.parentItemCode }}</div>
            </div>
            <el-button link type="primary" @click="enterMindMapForRow(row)">
              {{ t('mdm.bom.bomStruct') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('bomType')" :label="t('mdm.bom.typeShort')" width="115" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="bomTypeTag(row.bomType)">{{ labelOf(BOM_TYPE_OPTIONS, row.bomType) }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" :label="t('mdm.common.status')" width="90" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="docStatusTag(row.docStatus)">
            {{ labelOf(BOM_DOC_STATUS_OPTIONS, row.docStatus) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('counts')" :label="t('mdm.bom.countsCol')" width="110" align="center">
        <template #default="{ row }">{{ t('mdm.bom.countsFormat', { items: row.itemCount, images: row.imageCount }) }}</template>
      </el-table-column>
      <el-table-column
        v-if="canViewInvCost && isListColVisible('estCost')"
        :label="t('mdm.bom.estCostHeader')"
        width="185"
        align="right"
      >
        <template #default="{ row }">
          <div class="text-xs">
            <div class="text-blue-600">{{ t('mdm.bom.exclTaxCost', { amount: fmtMoney(row.estCostExclTax) }) }}</div>
            <div class="text-orange-600">{{ t('mdm.bom.inclTaxCost', { amount: fmtMoney(row.estCostInclTax) }) }}</div>
          </div>
        </template>
      </el-table-column>
      <el-table-column :label="t('mdm.common.actions')" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openExplode(row)">{{ t('mdm.bom.explode') }}</el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              v-perm="'mdm:bom:edit'"
              link
              type="primary"
              @click="enterMindMapForRow(row)"
            >
              {{ t('mdm.common.edit') }}
            </el-button>
            <el-button
              v-if="row.docStatus === 'pending'"
              v-perm="'mdm:bom:audit'"
              link
              type="success"
              @click="handleAudit(row)"
            >
              {{ t('mdm.bom.directAudit') }}
            </el-button>
            <el-button
              v-if="row.docStatus === 'approved'"
              v-perm="'mdm:bom:unaudit'"
              link
              type="warning"
              @click="handleUnaudit(row)"
            >
              {{ t('mdm.bom.unaudit') }}
            </el-button>
            <el-button
              v-if="row.docStatus === 'approved' && !row.isDefault"
              v-perm="'mdm:bom:edit'"
              link
              type="success"
              @click="handleSetDefault(row)"
            >
              {{ t('mdm.bom.setDefault') }}
            </el-button>
            <el-dropdown
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              trigger="click"
              @command="(cmd: string) => handleRowMoreCommand(row, cmd)"
            >
              <el-button link type="primary">
                {{ t('mdm.common.more') }}<el-icon class="el-icon--right"><ArrowDown /></el-icon>
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item v-perm="'mdm:bom:edit'" command="submit">{{ t('mdm.bom.submitApproval') }}</el-dropdown-item>
                  <el-dropdown-item
                    v-if="row.docStatus === 'draft'"
                    v-perm="'mdm:bom:audit'"
                    command="audit"
                  >
                    {{ t('mdm.bom.directAudit') }}
                  </el-dropdown-item>
                  <el-dropdown-item v-perm="'mdm:bom:edit'" command="void">{{ t('mdm.bom.void') }}</el-dropdown-item>
                  <el-dropdown-item
                    v-perm="'mdm:bom:remove'"
                    command="delete"
                    divided
                    style="color: var(--el-color-danger)"
                  >
                    {{ t('mdm.common.delete') }}
                  </el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <!-- 复用 BOM 新建 / 完整属性抽屉 -->
      <BomEditorDrawer
        v-model="editorVisible"
        :bom-id="editingBomId"
        :preset-parent-item-id="presetParentItemId"
        :items="items"
        :units="units"
        :warehouses="warehouses"
        @saved="handleEditorSaved"
      />

      <!-- BOM 展开弹窗 -->
      <el-dialog
        v-model="explodeVisible"
        :title="explodeTarget ? t('mdm.bom.explodeTitleWithTarget', { name: explodeTarget.bomName, version: explodeTarget.version }) : t('mdm.bom.explodeTitle')"
        width="980px"
        top="6vh"
      >
        <div class="mb-3 flex flex-wrap items-center gap-4">
          <div class="flex items-center gap-2 text-sm">
            <span>{{ t('mdm.bom.plannedQty') }}</span>
            <el-input-number v-model="explodeParams.qty" :min="0.0001" :step="1" size="small" />
          </div>
          <el-checkbox v-model="explodeParams.multiLevel">{{ t('mdm.bom.multiLevel') }}</el-checkbox>
          <el-checkbox v-model="explodeParams.mergeSame">{{ t('mdm.bom.mergeSame') }}</el-checkbox>
          <el-checkbox v-model="explodeParams.includeScrap">{{ t('mdm.bom.includeScrap') }}</el-checkbox>
          <el-button type="primary" size="small" :loading="explodeLoading" @click="runExplode">{{ t('mdm.bom.recalculate') }}</el-button>
        </div>

        <el-table v-loading="explodeLoading" :data="explodeLines" border stripe max-height="460" size="small">
          <el-table-column prop="level" :label="t('mdm.bom.level')" width="60" align="center" />
          <el-table-column prop="itemCode" :label="t('mdm.bom.childCode')" width="130" />
          <el-table-column prop="itemName" :label="t('mdm.bom.childName')" min-width="160" />
          <el-table-column prop="spec" :label="t('mdm.item.spec')" min-width="120" />
          <el-table-column prop="unitName" :label="t('mdm.item.unitShort')" width="65" align="center" />
          <el-table-column :label="t('mdm.bom.baseQty')" width="100" align="right">
            <template #default="{ row }">{{ fmtNum(row.baseQty) }}</template>
          </el-table-column>
          <el-table-column :label="t('mdm.bom.scrapRateShort')" width="80" align="right">
            <template #default="{ row }">{{ fmtNum(row.scrapRate) }}%</template>
          </el-table-column>
          <el-table-column :label="t('mdm.bom.netQtyWithScrap')" width="115" align="right">
            <template #default="{ row }">
              <strong class="text-blue-600">{{ fmtNum(row.netQty) }}</strong>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" :label="t('mdm.bom.refUnitCost')" width="95" align="right">
            <template #default="{ row }">¥{{ fmtMoney(row.refCost) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" :label="t('mdm.bom.estAmount')" width="110" align="right">
            <template #default="{ row }">¥{{ fmtMoney(row.refAmount) }}</template>
          </el-table-column>
        </el-table>

        <div v-if="canViewInvCost" class="mt-3 text-right text-sm">
          {{ t('mdm.bom.explodeTotalAmount') }}<strong class="text-base text-orange-600">¥{{ fmtMoney(explodeTotalAmount) }}</strong>
        </div>
      </el-dialog>

      <!-- BOM 反查（Where-Used）弹窗 -->
      <el-dialog v-model="whereUsedVisible" :title="t('mdm.bom.whereUsedTitle')" width="880px" top="6vh">
        <div class="mb-3 flex items-center gap-3">
          <el-select
            v-model="whereUsedItemId"
            filterable
            :placeholder="t('mdm.bom.whereUsedPlaceholder')"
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
          <el-button type="primary" :loading="whereUsedLoading" @click="runWhereUsed">{{ t('mdm.bom.whereUsedBtn') }}</el-button>
        </div>

        <el-table v-loading="whereUsedLoading" :data="whereUsedList" border stripe max-height="420" size="small">
          <el-table-column prop="bomCode" :label="t('mdm.bom.parentBomCode')" width="150" />
          <el-table-column :label="t('mdm.bom.bomNameVersion')" min-width="180">
            <template #default="{ row }">
              <span>{{ row.bomName }}</span>
              <el-tag size="small" class="ml-1">{{ row.version }}</el-tag>
              <el-tag v-if="row.isDefault" size="small" type="success" class="ml-1">{{ t('mdm.common.default') }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('mdm.bom.parentFinishedItem')" min-width="180">
            <template #default="{ row }">{{ row.parentItemCode }} - {{ row.parentItemName }}</template>
          </el-table-column>
          <el-table-column :label="t('mdm.common.status')" width="85" align="center">
            <template #default="{ row }">
              <el-tag size="small" :type="docStatusTag(row.docStatus)">
                {{ labelOf(BOM_DOC_STATUS_OPTIONS, row.docStatus) }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('mdm.bom.qtyAndScrap')" width="130" align="right">
            <template #default="{ row }">
              {{ fmtNum(row.qty) }} {{ row.unitName }} ({{ fmtNum(row.scrapRate) }}%)
            </template>
          </el-table-column>
          <el-table-column prop="positionNo" :label="t('mdm.bom.positionNo')" width="90" />
        </el-table>
      </el-dialog>

      <!-- 多 BOM 并排差异矩阵抽屉 -->
      <BomCompareDrawer v-model="compareVisible" :bom-ids="selectedCompareIds" />

      <!-- 导入弹窗 -->
      <ImpExpDialog v-model="importVisible" provider-key="mdm.bom" :title="t('mdm.bom.importTitle')" @imported="load" />

      <!-- 封面图高清灯箱 -->
      <el-dialog v-model="lightboxVisible" :title="lightboxTitle" width="800px" top="5vh">
        <div class="flex max-h-[75vh] items-center justify-center overflow-auto">
          <img v-if="lightboxUrl" :src="lightboxUrl" :alt="lightboxTitle" class="max-h-[72vh] max-w-full object-contain" />
        </div>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
