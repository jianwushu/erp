<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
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
} from '../../api'
import BomCompareDrawer from './BomCompareDrawer.vue'
import BomEditorDrawer from './BomEditorDrawer.vue'
import BomMindMap from './BomMindMap.vue'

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

// 编辑时切换为脑图工作台（默认列表展示，不显示顶部切换标签页）
const mindMapMode = ref(false)
const mindMapParentItemId = ref('')
const mindMapParentLabel = ref('')
const mindMapHistory = ref<Array<{ itemId: string; label: string }>>([])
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
    ElMessage.warning('请至少勾选 2 个 BOM 进行并排对比')
    return
  }
  if (selectedCompareIds.value.length > 4) {
    ElMessage.warning('单次最多对比 4 个 BOM')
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
  mindMapParentItemId.value = row.parentItemId
  mindMapParentLabel.value = [row.parentItemCode, row.parentItemName].filter(Boolean).join(' - ')
  mindMapMode.value = true
}

function handleNavigateMindMapItem(payload: { itemId: string; itemLabel?: string; bomId?: string }) {
  if (!payload.itemId || payload.itemId === mindMapParentItemId.value) return
  if (mindMapParentItemId.value) {
    mindMapHistory.value.push({
      itemId: mindMapParentItemId.value,
      label: mindMapParentLabel.value || mindMapParentItemId.value,
    })
  }
  const it = items.value.find((x) => x.id === payload.itemId)
  mindMapParentItemId.value = payload.itemId
  mindMapParentLabel.value = payload.itemLabel || (it ? `${it.itemCode} - ${it.itemName}` : '')
}

function backToPrevMindMap(index?: number) {
  if (mindMapHistory.value.length === 0) return
  const targetIdx = typeof index === 'number' ? index : mindMapHistory.value.length - 1
  const target = mindMapHistory.value[targetIdx]
  if (!target) return
  mindMapHistory.value = mindMapHistory.value.slice(0, targetIdx)
  mindMapParentItemId.value = target.itemId
  mindMapParentLabel.value = target.label
}

function backToList() {
  mindMapHistory.value = []
  mindMapMode.value = false
  load()
}

// ==================== 新建 / 完整属性编辑 ====================

function openCreate(parentId?: string) {
  editingBomId.value = null
  presetParentItemId.value = parentId || (mindMapMode.value ? mindMapParentItemId.value : null)
  editorVisible.value = true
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
  ElMessage.success('已提交审核')
  await load()
}

async function handleAudit(row: MdmBom) {
  await ElMessageBox.confirm(`确认审核通过 BOM「${row.bomName} (${row.version})」？`, '审核确认', {
    type: 'warning',
  })
  await auditBom(row.id)
  ElMessage.success('审核通过')
  await load()
}

async function handleUnaudit(row: MdmBom) {
  await ElMessageBox.confirm(`确认反审核 BOM「${row.bomName} (${row.version})」？`, '反审核确认', {
    type: 'warning',
  })
  await unauditBom(row.id)
  ElMessage.success('已反审核回草稿')
  await load()
}

async function handleVoid(row: MdmBom) {
  await ElMessageBox.confirm(`确认作废 BOM「${row.bomName} (${row.version})」？`, '作废确认', {
    type: 'warning',
  })
  await voidBom(row.id)
  ElMessage.success('已作废')
  await load()
}

async function handleSetDefault(row: MdmBom) {
  await setDefaultBom(row.id)
  ElMessage.success('已设为该成品的默认 BOM')
  await load()
}

async function handleDelete(row: MdmBom) {
  await ElMessageBox.confirm(`确认删除 BOM「${row.bomName} (${row.version})」？`, '删除确认', {
    type: 'warning',
  })
  await deleteBom(row.id)
  ElMessage.success('删除成功')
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
    labels.push('直审')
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
  <!-- 脑图编辑视图（从列表点击编辑/脑图进入，支持左右/上下布局、全屏与节点直编） -->
  <div v-if="mindMapMode" class="flex h-full flex-col gap-2.5 p-3">
    <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-gray-200 bg-white px-3 py-2">
      <div class="flex flex-wrap items-center gap-2">
        <el-button :icon="ArrowLeft" size="small" @click="backToList">返回 BOM 列表</el-button>
        <el-button
          v-if="mindMapHistory.length > 0"
          :icon="ArrowLeft"
          size="small"
          type="primary"
          plain
          @click="backToPrevMindMap()"
        >
          返回上级结构
        </el-button>
        <div class="flex flex-wrap items-center gap-1 text-sm font-semibold text-gray-800">
          <span>BOM 结构维护</span>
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
          <span v-if="mindMapParentLabel" class="font-normal text-indigo-600">
            {{ mindMapHistory.length > 0 ? '/' : '·' }} {{ mindMapParentLabel }}
          </span>
        </div>
      </div>
      <div class="flex items-center gap-2">
        <span class="text-xs text-gray-400">切换成品：</span>
        <el-select
          v-model="mindMapParentItemId"
          filterable
          size="small"
          style="width: 260px"
          @change="
            (id: string) => {
              mindMapHistory = []
              const it = items.find((x) => x.id === id)
              mindMapParentLabel = it ? `${it.itemCode} - ${it.itemName}` : ''
            }
          "
        >
          <el-option
            v-for="it in items"
            :key="it.id"
            :label="`${it.itemCode} - ${it.itemName}`"
            :value="it.id"
          />
        </el-select>
      </div>
    </div>

    <div class="min-h-0 flex-1">
      <BomMindMap
        ref="mindMapRef"
        :item-id="mindMapParentItemId"
        :items="items"
        :units="units"
        height="100%"
        @create-bom="(pid) => openCreate(pid)"
        @edit-bom="(bid) => openFullEditorDrawer(bid)"
        @compare-boms="openCompareWithIds"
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
    </template>

    <template #toolbar>
      <el-button v-perm="'mdm:bom:add'" type="primary" :icon="Plus" @click="openCreate()">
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

    <el-table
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
            <el-button link type="primary" @click="enterMindMapForRow(row)">
              BOM 结构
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
              @click="enterMindMapForRow(row)"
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
              直审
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
                  <el-dropdown-item v-perm="'mdm:bom:edit'" command="submit">提交审批</el-dropdown-item>
                  <el-dropdown-item
                    v-if="row.docStatus === 'draft'"
                    v-perm="'mdm:bom:audit'"
                    command="audit"
                  >
                    直审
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
      <ImpExpDialog v-model="importVisible" provider-key="mdm.bom" title="导入 BOM 物料清单" @imported="load" />

      <!-- 封面图高清灯箱 -->
      <el-dialog v-model="lightboxVisible" :title="lightboxTitle" width="800px" top="5vh">
        <div class="flex max-h-[75vh] items-center justify-center overflow-auto">
          <img v-if="lightboxUrl" :src="lightboxUrl" :alt="lightboxTitle" class="max-h-[72vh] max-w-full object-contain" />
        </div>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
