<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Download, Expand, Fold, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { FieldLabel, ImpExpDialog, ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
import { exportProvider } from '@/modules/platform/api'
import {
  createCategory,
  deleteCategory,
  listCategories,
  previewCategoryCode,
  unwrapList,
  updateCategory,
  type CategoryResetPolicy,
  type MdmCategory,
} from '@/modules/erp/mdm/api'

const { t } = useI18n()

const loading = ref(false)
const keyword = ref('')
const rawList = ref<MdmCategory[]>([])
const tableRef = ref<any>(null)
const page = ref(1)
const pageSize = ref(20)
const importVisible = ref(false)
const exporting = ref(false)

const dialogVisible = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const samplePreview = ref('')
const form = reactive({
  id: '',
  catCode: '',
  catName: '',
  parentId: '' as string | null,
  dateFmt: '',
  seqLen: 4,
  resetPolicy: 'never' as CategoryResetPolicy,
  allowGap: false,
  useGlobalSeq: false,
  sort: 0,
  remark: '',
})

function formatLocalSample(prefix: string, dateFmt?: string, seqLen?: number): string {
  const p = (prefix || '').trim()
  if (!p) return ''
  const now = new Date()
  const yyyy = String(now.getFullYear())
  const MM = String(now.getMonth() + 1).padStart(2, '0')
  const dd = String(now.getDate()).padStart(2, '0')
  let datePart = ''
  if (dateFmt === 'yyyyMMdd') datePart = `${yyyy}${MM}${dd}`
  else if (dateFmt === 'yyyyMM') datePart = `${yyyy}${MM}`
  else if (dateFmt === 'yyyy') datePart = yyyy
  const len = Math.min(10, Math.max(2, Number(seqLen) || 4))
  return `${p}${datePart}${'1'.padStart(len, '0')}`
}

function dateFmtLabel(val?: string): string {
  if (!val) return t('mdm.category.dateFmtNone')
  return val
}

function resetPolicyLabel(val?: string): string {
  switch (val) {
    case 'day':
      return t('mdm.category.resetDay')
    case 'month':
      return t('mdm.category.resetMonth')
    case 'year':
      return t('mdm.category.resetYear')
    default:
      return t('mdm.category.resetNever')
  }
}

const categoryMap = computed(() => {
  const m = new Map<string, MdmCategory>()
  const walk = (nodes: MdmCategory[]) => {
    for (const n of nodes) {
      m.set(n.id, n)
      if (n.children?.length) walk(n.children)
    }
  }
  walk(rawList.value)
  return m
})

function resolveNodePrefix(node: MdmCategory): string {
  if (node.codePrefix) return node.codePrefix
  const chain: string[] = []
  const visited = new Set<string>()
  let cur: MdmCategory | undefined = node
  while (cur && !visited.has(cur.id)) {
    visited.add(cur.id)
    if (cur.catCode) chain.unshift(cur.catCode.trim())
    cur = cur.parentId ? categoryMap.value.get(cur.parentId) : undefined
  }
  return chain.join('')
}

const allCategory = computed(() => {
  let fallback: MdmCategory | null = null
  for (const node of categoryMap.value.values()) {
    if (node.catCode.trim().toUpperCase() === 'ALL') {
      if (!node.parentId) return node
      if (!fallback) fallback = node
    }
  }
  return fallback
})

const isAllCategoryForm = computed(
  () => !form.parentId && form.catCode.trim().toUpperCase() === 'ALL',
)

function effectiveSeqLenFor(row: MdmCategory): number {
  if (row.useGlobalSeq && allCategory.value && row.id !== allCategory.value.id) {
    return allCategory.value.seqLen || 4
  }
  return row.seqLen || 4
}

const activeFormSeqLen = computed(() => {
  if (form.useGlobalSeq && allCategory.value && (!isEdit.value || form.id !== allCategory.value.id)) {
    return allCategory.value.seqLen || 4
  }
  return Number(form.seqLen) || 4
})

function handleUseGlobalSeqChange(val: string | number | boolean) {
  const enabled = Boolean(val)
  form.useGlobalSeq = enabled
  if (enabled && allCategory.value) {
    form.seqLen = allCategory.value.seqLen || 4
    form.resetPolicy = (allCategory.value.resetPolicy || 'never') as CategoryResetPolicy
    form.allowGap = !!allCategory.value.allowGap
  }
  refreshPreview()
}

const computedPrefix = computed(() => {
  const selfCode = form.catCode.trim()
  if (!form.parentId) return selfCode
  const parent = categoryMap.value.get(form.parentId)
  const parentPrefix = parent ? resolveNodePrefix(parent) : ''
  return `${parentPrefix}${selfCode}`
})

const duplicateSiblingCode = computed(() => {
  const code = form.catCode.trim()
  if (!code) return null
  const targetParent = form.parentId || null
  for (const node of categoryMap.value.values()) {
    if (isEdit.value && node.id === form.id) continue
    if ((node.parentId || null) === targetParent && node.catCode.trim() === code) {
      return node
    }
  }
  return null
})

const duplicatePreviewCategory = computed(() => {
  const preview = (samplePreview.value || formatLocalSample(computedPrefix.value, form.dateFmt, activeFormSeqLen.value)).trim()
  if (!preview) return null
  for (const node of categoryMap.value.values()) {
    if (isEdit.value && node.id === form.id) continue
    const nodePreview = formatLocalSample(resolveNodePrefix(node), node.dateFmt, effectiveSeqLenFor(node))
    if (nodePreview && nodePreview === preview) {
      return node
    }
  }
  return null
})

async function refreshPreview() {
  const prefix = computedPrefix.value.trim()
  if (!prefix) {
    samplePreview.value = ''
    return
  }
  const seqLen = activeFormSeqLen.value
  samplePreview.value = formatLocalSample(prefix, form.dateFmt, seqLen)
  try {
    const res = await previewCategoryCode({
      prefix,
      dateFmt: form.dateFmt,
      seqLen,
    })
    samplePreview.value = res.sample
  } catch {
    // 已有本地实时预览兜底
  }
}

function buildTree(flat: MdmCategory[]): MdmCategory[] {
  // 若后端已返回树结构则直接使用
  if (flat.some((item) => item.children && item.children.length > 0)) {
    return flat
  }
  const map = new Map<string, MdmCategory>()
  const roots: MdmCategory[] = []
  for (const item of flat) {
    map.set(item.id, { ...item, children: [] })
  }
  for (const node of map.values()) {
    if (node.parentId && map.has(node.parentId)) {
      map.get(node.parentId)!.children!.push(node)
    } else {
      roots.push(node)
    }
  }
  const sortNodes = (nodes: MdmCategory[]) => {
    nodes.sort((a, b) => (a.sort ?? 0) - (b.sort ?? 0) || a.catCode.localeCompare(b.catCode))
    nodes.forEach((n) => n.children && sortNodes(n.children))
  }
  sortNodes(roots)
  return roots
}

const fullTreeData = computed(() => buildTree(rawList.value))

const filteredTreeData = computed(() => {
  const tree = fullTreeData.value
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return tree
  const filterNodes = (nodes: MdmCategory[]): MdmCategory[] => {
    const out: MdmCategory[] = []
    for (const n of nodes) {
      const children = n.children ? filterNodes(n.children) : []
      const hit =
        n.catCode.toLowerCase().includes(kw) || n.catName.toLowerCase().includes(kw)
      if (hit || children.length > 0) {
        out.push({ ...n, children })
      }
    }
    return out
  }
  return filterNodes(tree)
})

const total = computed(() => filteredTreeData.value.length)

const pagedTreeData = computed(() => {
  const start = (page.value - 1) * pageSize.value
  return filteredTreeData.value.slice(start, start + pageSize.value)
})

// ---------- 树形展开 / 收起状态（默认不展开） ----------
const expandedKeys = ref<Set<string>>(new Set())

function collectExpandableRows(nodes: MdmCategory[], out: MdmCategory[] = []): MdmCategory[] {
  for (const n of nodes) {
    if (n.children && n.children.length > 0) {
      out.push(n)
      collectExpandableRows(n.children, out)
    }
  }
  return out
}

const expandableRows = computed(() => collectExpandableRows(pagedTreeData.value))

const allExpanded = computed(
  () =>
    expandableRows.value.length > 0 &&
    expandableRows.value.every((row) => expandedKeys.value.has(row.id)),
)

function setExpanded(id: string, expanded: boolean) {
  const next = new Set(expandedKeys.value)
  if (expanded) next.add(id)
  else next.delete(id)
  expandedKeys.value = next
}

async function applyExpansion() {
  if (expandedKeys.value.size === 0) return
  await nextTick()
  const table = tableRef.value
  if (!table) return
  for (const row of collectExpandableRows(pagedTreeData.value)) {
    if (expandedKeys.value.has(row.id)) {
      table.toggleRowExpansion(row, true)
    }
  }
}

function onExpandChange(row: MdmCategory, expanded: boolean | MdmCategory[]) {
  if (typeof expanded !== 'boolean') return
  setExpanded(row.id, expanded)
}

function toggleExpandAll() {
  const expand = !allExpanded.value
  const next = new Set(expandedKeys.value)
  for (const row of expandableRows.value) {
    if (expand) next.add(row.id)
    else next.delete(row.id)
  }
  expandedKeys.value = next
  const table = tableRef.value
  if (!table) return
  for (const row of expandableRows.value) {
    table.toggleRowExpansion(row, expand)
  }
}

function expandAncestorChain(parentId: string | null) {
  if (!parentId) return
  const next = new Set(expandedKeys.value)
  const visited = new Set<string>()
  let cur: MdmCategory | undefined = categoryMap.value.get(parentId)
  while (cur && !visited.has(cur.id)) {
    visited.add(cur.id)
    next.add(cur.id)
    cur = cur.parentId ? categoryMap.value.get(cur.parentId) : undefined
  }
  expandedKeys.value = next
}

watch(keyword, () => {
  page.value = 1
})

watch([total, pageSize], ([newTotal, newPageSize]) => {
  const maxPage = Math.max(1, Math.ceil(newTotal / newPageSize))
  if (page.value > maxPage) {
    page.value = maxPage
  }
})

async function handlePageChange() {
  await applyExpansion()
}

async function handleSearch() {
  page.value = 1
  await load()
}

async function load() {
  loading.value = true
  try {
    const res = await listCategories()
    rawList.value = unwrapList(res)
    await applyExpansion()
  } finally {
    loading.value = false
  }
}

function nextSortForParent(parentId: string | null): number {
  const targetParent = parentId || null
  let maxSort = 0
  for (const node of categoryMap.value.values()) {
    if ((node.parentId || null) === targetParent) {
      const s = Number(node.sort) || 0
      if (s > maxSort) maxSort = s
    }
  }
  return maxSort + 1
}

function handleParentChange() {
  if (!isEdit.value) {
    form.sort = nextSortForParent(form.parentId)
  }
  refreshPreview()
}

function openCreate(parentId: string | null = null) {
  isEdit.value = false
  Object.assign(form, {
    id: '',
    catCode: '',
    catName: '',
    parentId,
    dateFmt: '',
    seqLen: 4,
    resetPolicy: 'never' as CategoryResetPolicy,
    allowGap: false,
    useGlobalSeq: false,
    sort: nextSortForParent(parentId),
    remark: '',
  })
  samplePreview.value = ''
  dialogVisible.value = true
  refreshPreview()
}

function openEdit(row: MdmCategory) {
  isEdit.value = true
  Object.assign(form, {
    id: row.id,
    catCode: row.catCode,
    catName: row.catName,
    parentId: row.parentId || null,
    dateFmt: row.dateFmt || '',
    seqLen: effectiveSeqLenFor(row),
    resetPolicy: ((row.useGlobalSeq && allCategory.value?.resetPolicy) || row.resetPolicy || 'never') as CategoryResetPolicy,
    allowGap: row.useGlobalSeq && allCategory.value ? !!allCategory.value.allowGap : !!row.allowGap,
    useGlobalSeq: !!row.useGlobalSeq,
    sort: row.sort ?? 0,
    remark: row.remark || '',
  })
  dialogVisible.value = true
  refreshPreview()
}

async function save() {
  if (!form.catCode.trim() || !form.catName.trim()) {
    ElMessage.warning(t('mdm.category.requiredMsg'))
    return
  }
  if (isEdit.value && form.parentId === form.id) {
    ElMessage.warning(t('mdm.category.selfParentMsg'))
    return
  }
  if (duplicateSiblingCode.value) {
    ElMessage.warning(t('mdm.category.duplicateCodeMsg', { code: form.catCode.trim() }))
    return
  }
  if (form.useGlobalSeq && !allCategory.value) {
    ElMessage.warning(t('mdm.category.allCategoryMissingMsg'))
    return
  }
  if (duplicatePreviewCategory.value) {
    ElMessage.warning(
      t('mdm.category.duplicatePreviewMsg', {
        preview: samplePreview.value || formatLocalSample(computedPrefix.value, form.dateFmt, activeFormSeqLen.value),
        name: duplicatePreviewCategory.value.catName,
      }),
    )
    return
  }
  saving.value = true
  try {
    const payload = {
      catCode: form.catCode.trim(),
      catName: form.catName.trim(),
      parentId: form.parentId || null,
      dateFmt: form.dateFmt,
      seqLen: activeFormSeqLen.value,
      resetPolicy: form.resetPolicy,
      allowGap: !!form.allowGap,
      useGlobalSeq: !!form.useGlobalSeq,
      sort: Number(form.sort) || 0,
      remark: form.remark.trim(),
    }
    if (isEdit.value) {
      await updateCategory(form.id, payload)
      ElMessage.success(t('mdm.category.updated'))
    } else {
      await createCategory(payload)
      ElMessage.success(t('mdm.category.created'))
    }
    dialogVisible.value = false
    expandAncestorChain(form.parentId || null)
    await load()
  } finally {
    saving.value = false
  }
}

async function handleDelete(row: MdmCategory) {
  await ElMessageBox.confirm(t('mdm.category.deleteConfirm', { name: row.catName }), t('mdm.common.deleteConfirmTitle'), {
    type: 'warning',
  })
  await deleteCategory(row.id)
  ElMessage.success(t('mdm.common.deleted'))
  setExpanded(row.id, false)
  await load()
}

async function handleExport() {
  exporting.value = true
  try {
    const res = await exportProvider('mdm.category', { keyword: keyword.value || undefined })
    if (res.async) ElMessage.info(t('mdm.common.exportSubmitted'))
  } finally {
    exporting.value = false
  }
}

const listColumnDefs: ColumnDef[] = [
  { key: 'catCode', get label() { return t('mdm.category.code') }, locked: true },
  { key: 'catName', get label() { return t('mdm.category.name') } },
  { key: 'codePrefix', get label() { return t('mdm.category.codePrefix') } },
  { key: 'useGlobalSeq', get label() { return t('mdm.category.useGlobalSeq') } },
  { key: 'dateFmt', get label() { return t('mdm.category.dateFmt') } },
  { key: 'seqLen', get label() { return t('mdm.category.seqLen') } },
  { key: 'resetPolicy', get label() { return t('mdm.category.resetPolicy') } },
  { key: 'allowGap', get label() { return t('mdm.category.allowGap') } },
  { key: 'preview', get label() { return t('mdm.category.preview') } },
  { key: 'sort', get label() { return t('mdm.category.sort') } },
  { key: 'remark', get label() { return t('mdm.common.remark') } },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mdm.category.list', listColumnDefs)

function resetSearch() {
  keyword.value = ''
  page.value = 1
}

onMounted(load)
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :total="total"
    :loading="loading"
    :columns="listColumnDefs"
    @refresh="load"
    @reset-columns="resetListColumns"
    @page-change="handlePageChange"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="handleSearch">
        <el-form-item :label="t('mdm.common.keyword')">
          <el-input
            v-model="keyword"
            :placeholder="t('mdm.category.keywordPlaceholder')"
            clearable
            style="width: 220px"
            @keyup.enter="handleSearch"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="handleSearch">{{ t('mdm.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="resetSearch">{{ t('mdm.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mdm:category:add'" type="primary" :icon="Plus" @click="openCreate(null)">
        {{ t('mdm.category.add') }}
      </el-button>
      <el-button
        :icon="allExpanded ? Fold : Expand"
        :disabled="expandableRows.length === 0"
        @click="toggleExpandAll"
      >
        {{ allExpanded ? t('mdm.category.collapseAll') : t('mdm.category.expandAll') }}
      </el-button>
      <el-button v-perm="'mdm:category:import'" :icon="Upload" @click="importVisible = true">
        {{ t('mdm.common.import') }}
      </el-button>
      <el-button
        v-perm="'mdm:category:export'"
        :icon="Download"
        :loading="exporting"
        @click="handleExport"
      >
        {{ t('mdm.common.export') }}
      </el-button>
    </template>

    <el-table
      ref="tableRef"
      v-loading="loading"
      :data="pagedTreeData"
      height="100%"
      row-key="id"
      border
      stripe
      :tree-props="{ children: 'children' }"
      @expand-change="onExpandChange"
    >
      <el-table-column v-if="isListColVisible('catCode')" prop="catCode" :label="t('mdm.category.code')" width="180" sortable />
      <el-table-column
        v-if="isListColVisible('catName')"
        prop="catName"
        :label="t('mdm.category.name')"
        min-width="180"
        sortable
        show-overflow-tooltip
      />
      <el-table-column v-if="isListColVisible('codePrefix')" prop="codePrefix" :label="t('mdm.category.codePrefix')" width="140" sortable show-overflow-tooltip>
        <template #default="{ row }">
          {{ resolveNodePrefix(row) }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('useGlobalSeq')" prop="useGlobalSeq" :label="t('mdm.category.useGlobalSeq')" width="105" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="row.useGlobalSeq ? 'primary' : 'info'" size="small">
            {{ row.useGlobalSeq ? t('mdm.category.globalSeqYes') : t('mdm.category.globalSeqNo') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('dateFmt')" prop="dateFmt" :label="t('mdm.category.dateFmt')" width="110" align="center" sortable>
        <template #default="{ row }">
          {{ dateFmtLabel(row.dateFmt) }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('seqLen')" prop="seqLen" :label="t('mdm.category.seqLen')" width="95" align="center" sortable>
        <template #default="{ row }">
          {{ effectiveSeqLenFor(row) }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('resetPolicy')" prop="resetPolicy" :label="t('mdm.category.resetPolicy')" width="130" align="center" sortable>
        <template #default="{ row }">
          {{ resetPolicyLabel(row.useGlobalSeq && allCategory ? allCategory.resetPolicy : row.resetPolicy) }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('allowGap')" prop="allowGap" :label="t('mdm.category.allowGap')" width="95" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="(row.useGlobalSeq && allCategory ? allCategory.allowGap : row.allowGap) ? 'warning' : 'success'" size="small">
            {{ (row.useGlobalSeq && allCategory ? allCategory.allowGap : row.allowGap) ? t('mdm.common.allowed') : t('mdm.common.forbidden') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('preview')" :label="t('mdm.category.preview')" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">
          <el-tag type="info" size="small">
            {{ formatLocalSample(resolveNodePrefix(row), row.dateFmt, effectiveSeqLenFor(row)) || '-' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('sort')" prop="sort" :label="t('mdm.category.sort')" width="80" align="center" sortable />
      <el-table-column
        v-if="isListColVisible('remark')"
        prop="remark"
        :label="t('mdm.common.remark')"
        min-width="160"
        show-overflow-tooltip
      />
      <el-table-column :label="t('mdm.common.actions')" width="180" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-perm="'mdm:category:add'" link type="primary" @click="openCreate(row.id)">
              {{ t('mdm.category.addChild') }}
            </el-button>
            <el-button v-perm="'mdm:category:edit'" link type="primary" @click="openEdit(row)">
              {{ t('mdm.common.edit') }}
            </el-button>
            <el-button v-perm="'mdm:category:remove'" link type="danger" @click="handleDelete(row)">
              {{ t('mdm.common.delete') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="isEdit ? t('mdm.category.editTitle') : t('mdm.category.createTitle')" width="540px">
        <el-form label-width="105px" size="small">
          <el-form-item :label="t('mdm.category.parent')">
            <el-tree-select
              v-model="form.parentId"
              :data="fullTreeData"
              :props="{ value: 'id', label: 'catName', children: 'children' }"
              check-strictly
              clearable
              :placeholder="t('mdm.category.parentPlaceholder')"
              style="width: 100%"
              @change="handleParentChange"
            />
          </el-form-item>
          <el-form-item :label="t('mdm.category.code')" required>
            <el-input
              v-model="form.catCode"
              :disabled="isEdit"
              :placeholder="t('mdm.category.codePlaceholder')"
              @input="refreshPreview"
            />
          </el-form-item>
          <el-form-item :label="t('mdm.category.name')" required>
            <el-input v-model="form.catName" :placeholder="t('mdm.category.namePlaceholder')" />
          </el-form-item>
          <el-form-item>
            <template #label>
              <FieldLabel :label="t('mdm.category.codePrefix')" :hint="t('mdm.category.prefixHint')" />
            </template>
            <el-input :model-value="computedPrefix" disabled :placeholder="t('mdm.category.prefixPlaceholder')" />
          </el-form-item>
          <el-form-item>
            <template #label>
              <FieldLabel :label="t('mdm.category.useGlobalSeq')" :hint="t('mdm.category.useGlobalSeqHint')" />
            </template>
            <div class="flex flex-wrap items-center gap-2">
              <el-switch
                :model-value="form.useGlobalSeq"
                :disabled="isAllCategoryForm"
                @change="handleUseGlobalSeqChange"
              />
              <span v-if="form.useGlobalSeq && !allCategory" class="text-xs text-red-500">
                {{ t('mdm.category.allCategoryMissingMsg') }}
              </span>
              <span v-else-if="form.useGlobalSeq && allCategory" class="text-xs text-gray-500">
                {{ t('mdm.category.allCategorySeqHint', { len: allCategory.seqLen || 4 }) }}
              </span>
            </div>
          </el-form-item>
          <el-form-item>
            <template #label>
              <FieldLabel :label="t('mdm.category.dateFormat')" :hint="t('mdm.category.dateFmtHint')" />
            </template>
            <el-select v-model="form.dateFmt" style="width: 100%" @change="refreshPreview">
              <el-option :label="t('mdm.category.dateFmtDay')" value="yyyyMMdd" />
              <el-option :label="t('mdm.category.dateFmtMonth')" value="yyyyMM" />
              <el-option :label="t('mdm.category.dateFmtYear')" value="yyyy" />
              <el-option :label="t('mdm.category.dateFmtNone')" value="" />
            </el-select>
          </el-form-item>
          <el-form-item>
            <template #label>
              <FieldLabel :label="t('mdm.category.seqLen')" :hint="t('mdm.category.seqLenHint')" />
            </template>
            <el-input-number v-model="form.seqLen" :min="2" :max="10" :disabled="form.useGlobalSeq" @change="refreshPreview" />
          </el-form-item>
          <el-form-item>
            <template #label>
              <FieldLabel :label="t('mdm.category.resetPolicy')" :hint="t('mdm.category.resetPolicyHint')" />
            </template>
            <el-select v-model="form.resetPolicy" :disabled="form.useGlobalSeq" style="width: 100%">
              <el-option :label="t('mdm.category.resetDay')" value="day" />
              <el-option :label="t('mdm.category.resetMonth')" value="month" />
              <el-option :label="t('mdm.category.resetYear')" value="year" />
              <el-option :label="t('mdm.category.resetNever')" value="never" />
            </el-select>
          </el-form-item>
          <el-form-item>
            <template #label>
              <FieldLabel :label="t('mdm.category.allowGap')" :hint="t('mdm.category.allowGapHint')" />
            </template>
            <el-switch v-model="form.allowGap" :disabled="form.useGlobalSeq" />
          </el-form-item>
          <el-form-item :label="t('mdm.category.preview')">
            <div class="flex flex-wrap items-center gap-2">
              <el-tag :type="duplicatePreviewCategory ? 'danger' : 'info'">{{ samplePreview || '-' }}</el-tag>
              <span v-if="duplicatePreviewCategory" class="text-xs text-red-500">
                {{ t('mdm.category.duplicatePreviewHint', { name: duplicatePreviewCategory.catName }) }}
              </span>
            </div>
          </el-form-item>
          <el-form-item :label="t('mdm.category.sort')">
            <el-input-number v-model="form.sort" :min="0" :max="9999" />
          </el-form-item>
          <el-form-item :label="t('mdm.common.remark')">
            <el-input v-model="form.remark" type="textarea" :rows="2" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="dialogVisible = false">{{ t('mdm.common.cancel') }}</el-button>
          <el-button type="primary" :loading="saving" @click="save">{{ t('mdm.common.save') }}</el-button>
        </template>
      </el-dialog>

      <ImpExpDialog
        v-model="importVisible"
        provider-key="mdm.category"
        :title="t('mdm.category.importTitle')"
        @imported="load"
      />
    </template>
  </ListPageLayout>
</template>
