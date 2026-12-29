<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  Check,
  Close,
  CopyDocument,
  Delete,
  Edit,
  FullScreen,
  MoreFilled,
  Picture,
  Plus,
  QuestionFilled,
  Rank,
  Refresh,
  Search,
  TopRight,
  ZoomIn,
  ZoomOut,
} from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useFieldPerm } from '@/erp-kit'
import { fetchFileObjectUrl } from '@/modules/platform/api'
import {
  auditBom,
  BOM_DOC_STATUS_OPTIONS,
  BOM_IMAGE_TAG_OPTIONS,
  BOM_ITEM_ROLE_OPTIONS,
  BOM_SUB_TYPE_OPTIONS,
  BOM_TYPE_OPTIONS,
  cloneBom,
  createBom,
  deleteBom,
  getBom,
  getItem,
  getItemBomMindMap,
  labelOf,
  listBomsByParent,
  listMdmOptions,
  moveBomItem,
  setDefaultBom,
  submitBom,
  unauditBom,
  updateBom,
  type BomMindMapBomBranch,
  type BomMindMapItemNode,
  type BomMindMapResp,
  type BomMindMapSubstituteNode,
  type MdmBom,
  type MdmBomImage,
  type MdmBomItem,
  type MdmBomSubstitute,
  type MdmItem,
  type MdmOptionKey,
  type MdmUnit,
  type MdmWarehouse,
} from '@/modules/erp/mdm/api'

const props = withDefaults(
  defineProps<{
    mode?: 'view' | 'create'
    itemId?: string
    focusBomId?: string | null
    presetParentItemId?: string | null
    height?: string
    items?: MdmItem[]
    units?: MdmUnit[]
    warehouses?: MdmWarehouse[]
  }>(),
  {
    mode: 'view',
    itemId: '',
    focusBomId: null,
    presetParentItemId: null,
    height: '100%',
    items: undefined,
    units: undefined,
    warehouses: undefined,
  },
)

const emit = defineEmits<{
  (e: 'created', bom: MdmBom): void
  (e: 'edit-bom', bomId: string): void
  (e: 'switch-bom', bomId: string): void
  (e: 'navigate-item', payload: { itemId: string; itemLabel?: string; bomId?: string }): void
  (e: 'changed'): void
}>()

const { t } = useI18n()
const { canViewInvCost } = useFieldPerm()

const isCreateMode = computed(() => props.mode === 'create')

// ==================== 公共字典与缓存 ====================

const localItems = ref<MdmItem[]>([])
const localUnits = ref<MdmUnit[]>([])
const localWarehouses = ref<MdmWarehouse[]>([])

const allItems = computed(() => (props.items && props.items.length ? props.items : localItems.value))
const allUnits = computed(() => (props.units && props.units.length ? props.units : localUnits.value))
const allWarehouses = computed(() =>
  props.warehouses && props.warehouses.length ? props.warehouses : localWarehouses.value,
)

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of allItems.value) m.set(it.id, it)
  return m
})

const unitMap = computed(() => {
  const m = new Map<string, MdmUnit>()
  for (const u of allUnits.value) m.set(u.id, u)
  return m
})

const parentCandidateItems = computed(() =>
  allItems.value.filter(
    (i) => i.itemType !== 'service' && (i.itemType === 'finished' || i.itemType === 'semi' || i.supplyType !== 'buy'),
  ),
)

const childBomOptionsCache = reactive<Record<string, MdmBom[]>>({})

async function ensureDictsLoaded() {
  const need: MdmOptionKey[] = []
  if (!props.items?.length && localItems.value.length === 0) need.push('items')
  if (!props.units?.length && localUnits.value.length === 0) need.push('units')
  if (!props.warehouses?.length && localWarehouses.value.length === 0) need.push('warehouses')
  if (need.length > 0) {
    const opts = await listMdmOptions(need)
    if (need.includes('items')) localItems.value = opts.items || []
    if (need.includes('units')) localUnits.value = opts.units || []
    if (need.includes('warehouses')) localWarehouses.value = opts.warehouses || []
  }
}

async function ensureChildBomOptions(childItemId: string) {
  if (!childItemId || childBomOptionsCache[childItemId]) return
  try {
    const list = await listBomsByParent(childItemId)
    childBomOptionsCache[childItemId] = list.filter((b) => b.docStatus !== 'voided')
  } catch {
    childBomOptionsCache[childItemId] = []
  }
}

// ==================== 图片缩略图缓存 & 预览弹窗 ====================

const thumbUrls = reactive<Record<string, string>>({})
const thumbLoading = new Set<string>()

async function ensureThumb(fileId?: string | null) {
  if (!fileId || thumbUrls[fileId] || thumbLoading.has(fileId)) return
  thumbLoading.add(fileId)
  try {
    thumbUrls[fileId] = await fetchFileObjectUrl(fileId, 'thumb')
  } catch {
    try {
      thumbUrls[fileId] = await fetchFileObjectUrl(fileId, 'content')
    } catch {
      // ignore
    }
  } finally {
    thumbLoading.delete(fileId)
  }
}

interface PreviewImageItem {
  fileId: string
  url: string
  caption: string
  tag?: string
}

const previewVisible = ref(false)
const previewTitle = ref('')
const previewLoading = ref(false)
const previewImages = ref<PreviewImageItem[]>([])
const previewIndex = ref(0)

function clearPreviewUrls() {
  for (const img of previewImages.value) {
    if (img.url) URL.revokeObjectURL(img.url)
  }
  previewImages.value = []
  previewIndex.value = 0
}

async function openItemImagePreview(itemId: string, fallbackFileId: string | null | undefined, title: string) {
  clearPreviewUrls()
  previewTitle.value = title
  previewVisible.value = true
  previewLoading.value = true
  try {
    const fileList: Array<{ fileId: string; caption: string }> = []
    if (itemId) {
      try {
        const detail = await getItem(itemId)
        for (const img of detail.images || []) {
          if (img.fileId) fileList.push({ fileId: img.fileId, caption: title })
        }
      } catch {
        // 无 mdm:item:list 权限时自动回退单图预览
      }
    }
    if (fileList.length === 0 && fallbackFileId) {
      fileList.push({ fileId: fallbackFileId, caption: title })
    }
    const loaded: PreviewImageItem[] = []
    for (const f of fileList) {
      try {
        const url = await fetchFileObjectUrl(f.fileId, 'content')
        loaded.push({ fileId: f.fileId, url, caption: f.caption })
      } catch {
        // ignore single broken image
      }
    }
    previewImages.value = loaded
    if (loaded.length === 0) {
      ElMessage.warning(t('mdm.bom.mindMap.noPreviewImages'))
      previewVisible.value = false
    }
  } finally {
    previewLoading.value = false
  }
}

async function openBomOrRootImagePreview(b: BomMindMapBomBranch) {
  if ((b.imageCount || 0) > 0) {
    await openBomGalleryPreview(b.id, b.bomName)
    return
  }
  const fallbackId = b.coverFileId || mindMap.value?.coverFileId
  if (fallbackId) {
    await openItemImagePreview(mindMap.value?.itemId || '', fallbackId, b.bomName)
  }
}

async function openBomGalleryPreview(bomId: string, title: string) {
  clearPreviewUrls()
  previewTitle.value = t('mdm.bom.mindMap.drawingsTitle', { title })
  previewVisible.value = true
  previewLoading.value = true
  try {
    const detail = await getBom(bomId)
    const imgs: MdmBomImage[] = detail.images || []
    const loaded: PreviewImageItem[] = []
    for (const img of imgs) {
      try {
        const url = await fetchFileObjectUrl(img.fileId, 'content')
        loaded.push({
          fileId: img.fileId,
          url,
          caption: img.caption || labelOf(BOM_IMAGE_TAG_OPTIONS, img.tag),
          tag: labelOf(BOM_IMAGE_TAG_OPTIONS, img.tag),
        })
      } catch {
        // ignore
      }
    }
    previewImages.value = loaded
    if (loaded.length === 0) {
      ElMessage.info(t('mdm.bom.mindMap.noDrawingsInfo'))
      previewVisible.value = false
    }
  } finally {
    previewLoading.value = false
  }
}

// ==================== 视图状态 & 聚焦单 BOM 数据 ====================

const loading = ref(false)
const savingNode = ref(false)
const mindMap = ref<BomMindMapResp | null>(null)
const siblingBoms = ref<MdmBom[]>([])
const activeFocusBomId = ref<string>('')

const displayMode = ref<'TREE' | 'LR' | 'TB'>('TREE')
const layoutDirection = ref<'LR' | 'TB'>('LR')
const treeTableRenderKey = ref(0)
const treeDefaultExpandAll = ref(true)
const isFullscreen = ref(false)
const showSubstitutes = ref(true)
const searchKeyword = ref('')

// 右侧物料库面板（默认收起）
const pickerOpen = ref(false)
const pickerKeyword = ref('')
const pickerSupplyFilter = ref<'all' | 'buy' | 'make' | 'outsource'>('all')
const pickerSelectedIds = ref<string[]>([])

// 左侧树多选批量操作
const selectedRowKeys = ref<string[]>([])
const batchDialogVisible = ref(false)
const batchForm = reactive({
  applyScrapRate: false,
  scrapRate: '0',
  applyItemRole: false,
  itemRole: 'required',
  applyIsKey: false,
  isKey: false,
})

// 折叠与子 BOM 预览覆盖
const collapsedNodeKeys = ref<Set<string>>(new Set())
const collapsedSubKeys = ref<Set<string>>(new Set())
const childBomOverrides = reactive<Record<string, string>>({})

// ==================== 新建 BOM 本地树状态（先编辑 L1 + 已有子 BOM 预览） ====================

interface CreateSubItem {
  localId: string
  subItemId: string
  conversionRate: string
  priority: number
  subType: string
  groupNo: string
  status: string
  remark: string
}

interface CreateLineItem {
  localId: string
  childItemId: string
  unitId: string
  qty: string
  scrapRate: string
  positionNo: string
  isKey: boolean
  itemRole: string
  optionGroup: string
  childBomId: string | null
  issueWhId: string | null
  remark: string
  substitutes: CreateSubItem[]
}

let localSeq = 1
function nextLocalId(prefix: string) {
  localSeq += 1
  return `${prefix}-${Date.now()}-${localSeq}`
}

const createForm = reactive({
  parentItemId: '',
  bomCode: '',
  bomName: '',
  bomType: 'standard',
  version: 'V1.0',
  isDefault: false,
  baseQty: '1',
  remark: '',
})
const createHeaderExpanded = ref(true)
const createLines = ref<CreateLineItem[]>([])
// 新建态下预览某半成品已有子 BOM 的树结构缓存：childBomId -> children
const createChildBomPreview = reactive<Record<string, BomMindMapItemNode[]>>({})

function initCreateState() {
  const pid = props.presetParentItemId || props.itemId || ''
  const parentItem = pid ? itemMap.value.get(pid) : undefined
  const suffix = new Date().toISOString().slice(11, 19).replace(/:/g, '').slice(-4)
  Object.assign(createForm, {
    parentItemId: pid,
    bomCode: parentItem ? `BOM-${parentItem.itemCode}-${suffix}` : '',
    bomName: parentItem ? `${parentItem.itemName} ${t('mdm.bom.editor.defaultNameSuffix')}` : '',
    bomType: 'standard',
    version: 'V1.0',
    isDefault: false,
    baseQty: '1',
    remark: '',
  })
  createHeaderExpanded.value = true
  createLines.value = []
  selectedRowKeys.value = []
  pickerOpen.value = false
  displayMode.value = 'TREE'
}

function onCreateParentChange(pid: string) {
  const parentItem = itemMap.value.get(pid)
  if (!parentItem) return
  const suffix = new Date().toISOString().slice(11, 19).replace(/:/g, '').slice(-4)
  if (!createForm.bomCode.trim()) createForm.bomCode = `BOM-${parentItem.itemCode}-${suffix}`
  if (!createForm.bomName.trim()) createForm.bomName = `${parentItem.itemName} ${t('mdm.bom.editor.defaultNameSuffix')}`
}

async function loadCreateChildBomPreview(childItemId: string, childBomId?: string | null) {
  await ensureChildBomOptions(childItemId)
  const opts = childBomOptionsCache[childItemId] || []
  const targetId = childBomId || opts.find((b) => b.isDefault && b.docStatus === 'approved')?.id || opts[0]?.id
  if (!targetId || createChildBomPreview[targetId]) return
  try {
    const resp = await getItemBomMindMap(childItemId, { bomId: targetId, maxDepth: 4, includeSubstitutes: true })
    createChildBomPreview[targetId] = resp.boms?.[0]?.children || []
    collectThumbsFromNodes(createChildBomPreview[targetId])
  } catch {
    createChildBomPreview[targetId] = []
  }
}

async function saveCreateBom(andSubmit = false) {
  if (!createForm.parentItemId) {
    ElMessage.warning(t('mdm.bom.mindMap.selectParentFirst'))
    createHeaderExpanded.value = true
    return
  }
  if (!createForm.bomCode.trim() || !createForm.bomName.trim()) {
    ElMessage.warning(t('mdm.bom.mindMap.codeNameRequired'))
    createHeaderExpanded.value = true
    return
  }
  savingNode.value = true
  try {
    const payload: Partial<MdmBom> = {
      bomCode: createForm.bomCode.trim(),
      parentItemId: createForm.parentItemId,
      bomName: createForm.bomName.trim(),
      bomType: createForm.bomType,
      version: createForm.version.trim() || 'V1.0',
      isDefault: createForm.isDefault,
      baseQty: createForm.baseQty || '1',
      remark: createForm.remark.trim(),
      items: createLines.value.map((l, idx) => ({
        lineNo: idx + 1,
        childItemId: l.childItemId,
        unitId: l.unitId,
        qty: l.qty || '1',
        scrapRate: l.scrapRate || '0',
        positionNo: l.positionNo.trim(),
        isKey: !!l.isKey,
        itemRole: l.itemRole || 'required',
        optionGroup: l.optionGroup.trim(),
        sort: idx,
        issueWhId: l.issueWhId || null,
        childBomId: l.childBomId || null,
        remark: l.remark.trim(),
        substitutes: l.substitutes.map((s, sIdx) => ({
          subItemId: s.subItemId,
          conversionRate: s.conversionRate || '1',
          priority: s.priority || sIdx + 1,
          subType: s.subType || 'replace',
          groupNo: s.groupNo.trim(),
          status: s.status || 'active',
          remark: s.remark.trim(),
        })),
      })),
    }
    const created = await createBom(payload)
    if (andSubmit && created?.id) {
      await submitBom(created.id)
      ElMessage.success(t('mdm.bom.mindMap.createdAndSubmitted'))
    } else {
      ElMessage.success(t('mdm.bom.mindMap.draftSaved'))
    }
    emit('created', created)
    emit('changed')
  } finally {
    savingNode.value = false
  }
}

// ==================== 聚焦单 BOM 数据加载 ====================

function collectThumbsFromNodes(nodes?: BomMindMapItemNode[]) {
  if (!nodes) return
  for (const n of nodes) {
    ensureThumb(n.coverFileId)
    for (const s of n.substitutes || []) ensureThumb(s.subCoverFileId)
    if (n.children?.length) collectThumbsFromNodes(n.children)
  }
}

function serializeOverrides(): string | undefined {
  const entries = Object.entries(childBomOverrides).filter(([, v]) => !!v)
  if (!entries.length) return undefined
  return entries.map(([k, v]) => `${k}:${v}`).join(',')
}

const currentBom = computed<BomMindMapBomBranch | null>(() => {
  if (isCreateMode.value) return null
  return mindMap.value?.boms?.[0] || null
})

function isEditableDocStatus(status?: string): boolean {
  return status === 'draft' || status === 'rejected'
}

const editableBomMap = computed(() => {
  const m = new Map<string, boolean>()
  const canEditPerm = hasPerm('mdm:bom:edit')
  const walk = (nodes?: BomMindMapItemNode[]) => {
    if (!nodes) return
    for (const n of nodes) {
      if (n.ownerBomDocStatus) m.set(n.bomId, canEditPerm && isEditableDocStatus(n.ownerBomDocStatus))
      if (n.activeChildBomId && n.activeChildBomDocStatus) {
        m.set(n.activeChildBomId, canEditPerm && isEditableDocStatus(n.activeChildBomDocStatus))
      }
      if (n.children?.length) walk(n.children)
    }
  }
  for (const b of mindMap.value?.boms || []) {
    m.set(b.id, canEditPerm && isEditableDocStatus(b.docStatus))
    walk(b.children)
  }
  return m
})

function isBomEditable(bomId?: string): boolean {
  if (isCreateMode.value) return hasPerm('mdm:bom:add')
  if (!bomId) return false
  return !!editableBomMap.value.get(bomId)
}

const isCurrentBomEditable = computed(() => {
  if (isCreateMode.value) return hasPerm('mdm:bom:add')
  return !!currentBom.value && isBomEditable(currentBom.value.id)
})

async function loadMindMap(autoFit = false) {
  if (isCreateMode.value) return
  if (!props.itemId) {
    mindMap.value = null
    siblingBoms.value = []
    return
  }
  loading.value = true
  try {
    const siblings = await listBomsByParent(props.itemId)
    siblingBoms.value = siblings.filter((b) => b.docStatus !== 'voided')

    let targetBomId = props.focusBomId || activeFocusBomId.value
    if (targetBomId && !siblingBoms.value.some((b) => b.id === targetBomId)) {
      targetBomId = ''
    }
    if (!targetBomId && siblingBoms.value.length > 0) {
      const def =
        siblingBoms.value.find((b) => b.isDefault && b.docStatus === 'approved') ||
        siblingBoms.value.find((b) => b.docStatus === 'approved') ||
        siblingBoms.value[0]
      targetBomId = def?.id || ''
    }
    activeFocusBomId.value = targetBomId

    mindMap.value = await getItemBomMindMap(props.itemId, {
      bomId: targetBomId || undefined,
      maxDepth: 8,
      includeSubstitutes: true,
      childBomOverrides: serializeOverrides(),
    })

    // 加载缩略图
    ensureThumb(mindMap.value?.coverFileId)
    for (const b of mindMap.value?.boms || []) {
      ensureThumb(b.coverFileId)
      collectThumbsFromNodes(b.children)
    }

    selectedRowKeys.value = []
    if (autoFit) {
      await nextTick()
      fitToView()
    }
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.mode, props.itemId, props.focusBomId, props.presetParentItemId],
  async () => {
    await ensureDictsLoaded()
    for (const k of Object.keys(childBomOverrides)) delete childBomOverrides[k]
    collapsedNodeKeys.value = new Set()
    collapsedSubKeys.value = new Set()
    selectedRowKeys.value = []
    if (isCreateMode.value) {
      initCreateState()
    } else {
      activeFocusBomId.value = props.focusBomId || ''
      await loadMindMap(displayMode.value !== 'TREE')
    }
  },
  { immediate: true },
)

defineExpose({ reload: () => loadMindMap(false), fitToView })

function handleSwitchSiblingBom(nextBomId: string) {
  if (!nextBomId || nextBomId === activeFocusBomId.value) return
  activeFocusBomId.value = nextBomId
  emit('switch-bom', nextBomId)
  loadMindMap(displayMode.value !== 'TREE')
}

// ==================== 右侧物料库面板 ====================

const filteredPickerItems = computed(() => {
  const kw = pickerKeyword.value.trim().toLowerCase()
  const parentId = isCreateMode.value ? createForm.parentItemId : props.itemId
  return allItems.value
    .filter((it) => {
      if (it.id === parentId) return false
      if (pickerSupplyFilter.value !== 'all' && it.supplyType !== pickerSupplyFilter.value) return false
      if (!kw) return true
      return (
        it.itemCode.toLowerCase().includes(kw) ||
        it.itemName.toLowerCase().includes(kw) ||
        (it.spec || '').toLowerCase().includes(kw)
      )
    })
    .slice(0, 80)
})

watch(
  () => [pickerOpen.value, filteredPickerItems.value],
  () => {
    if (!pickerOpen.value) return
    for (const it of filteredPickerItems.value) ensureThumb(it.coverFileId)
  },
)

function togglePickerSelect(itemId: string) {
  const idx = pickerSelectedIds.value.indexOf(itemId)
  if (idx >= 0) pickerSelectedIds.value.splice(idx, 1)
  else pickerSelectedIds.value.push(itemId)
}

async function batchAddItemsToTargetBom(itemIds: string[], targetBomId?: string) {
  if (!itemIds.length) return
  if (isCreateMode.value) {
    for (const cid of itemIds) {
      const it = itemMap.value.get(cid)
      if (!it) continue
      createLines.value.push({
        localId: nextLocalId('line'),
        childItemId: it.id,
        unitId: it.baseUnitId,
        qty: '1',
        scrapRate: '0',
        positionNo: '',
        isKey: false,
        itemRole: 'required',
        optionGroup: '',
        childBomId: null,
        issueWhId: it.defaultWhId || null,
        remark: '',
        substitutes: [],
      })
      ensureThumb(it.coverFileId)
      loadCreateChildBomPreview(it.id, null)
    }
    pickerSelectedIds.value = []
    ElMessage.success(t('mdm.bom.mindMap.addedItems', { count: itemIds.length }))
    return
  }

  const bomId = targetBomId || currentBom.value?.id
  if (!bomId || !isBomEditable(bomId)) {
    ElMessage.warning(t('mdm.bom.mindMap.cannotAddNotDraft'))
    return
  }
  await mutateBomAndReload(
    bomId,
    (detail) => {
      if (!detail.items) detail.items = []
      for (const cid of itemIds) {
        const it = itemMap.value.get(cid)
        if (!it) continue
        detail.items.push({
          lineNo: detail.items.length + 1,
          childItemId: it.id,
          unitId: it.baseUnitId,
          qty: '1',
          scrapRate: '0',
          positionNo: '',
          isKey: false,
          itemRole: 'required',
          optionGroup: '',
          sort: detail.items.length,
          issueWhId: it.defaultWhId || null,
          childBomId: null,
          remark: '',
          substitutes: [],
        })
      }
    },
    t('mdm.bom.mindMap.batchAddedItems', { count: itemIds.length }),
  )
  pickerSelectedIds.value = []
}

// ==================== 树形表格行数据构建 ====================

interface BomTreeRow {
  rowKey: string
  kind: 'bom' | 'item' | 'sub'
  level: number
  code: string
  name: string
  spec: string
  supplyType?: string
  coverFileId?: string | null
  matched: boolean
  editable: boolean
  isLocalCreate?: boolean
  bomData?: BomMindMapBomBranch
  itemData?: BomMindMapItemNode
  subData?: BomMindMapSubstituteNode
  createLine?: CreateLineItem
  createSub?: CreateSubItem
  parentBomId?: string
  parentBomItemId?: string
  parentLocalId?: string
  children?: BomTreeRow[]
}

function keywordMatches(text: string): boolean {
  const kw = searchKeyword.value.trim().toLowerCase()
  if (!kw) return false
  return text.toLowerCase().includes(kw)
}

function buildItemTreeRow(it: BomMindMapItemNode, pathKey: string, forceReadonly = false): BomTreeRow {
  const rowKey = `${pathKey}/item:${it.id}`
  const children: BomTreeRow[] = []

  if (showSubstitutes.value && it.substitutes?.length) {
    for (const s of it.substitutes) {
      children.push({
        rowKey: `${rowKey}/sub:${s.id}`,
        kind: 'sub',
        level: it.level,
        code: s.subItemCode,
        name: s.subItemName,
        spec: s.subSpec || '',
        coverFileId: s.subCoverFileId,
        matched: keywordMatches(`${s.subItemCode} ${s.subItemName} ${s.subSpec} ${s.groupNo}`),
        editable: !forceReadonly && isBomEditable(it.bomId),
        subData: s,
        parentBomId: it.bomId,
        parentBomItemId: it.id,
      })
    }
  }

  if (it.children?.length) {
    for (const ch of it.children) {
      children.push(buildItemTreeRow(ch, rowKey, forceReadonly))
    }
  }

  return {
    rowKey,
    kind: 'item',
    level: it.level,
    code: it.itemCode,
    name: it.itemName,
    spec: it.spec || '',
    supplyType: it.supplyType,
    coverFileId: it.coverFileId,
    matched: keywordMatches(`${it.itemCode} ${it.itemName} ${it.spec} ${it.optionGroup} ${it.positionNo}`),
    editable: !forceReadonly && isBomEditable(it.bomId),
    itemData: it,
    parentBomId: it.bomId,
    children: children.length > 0 ? children : undefined,
  }
}

const treeTableRows = computed<BomTreeRow[]>(() => {
  if (isCreateMode.value) {
    return createLines.value.map((line) => {
      const it = itemMap.value.get(line.childItemId)
      const rowKey = `create:${line.localId}`
      const children: BomTreeRow[] = []
      if (showSubstitutes.value && line.substitutes.length > 0) {
        for (const s of line.substitutes) {
          const si = itemMap.value.get(s.subItemId)
          children.push({
            rowKey: `${rowKey}/sub:${s.localId}`,
            kind: 'sub',
            level: 1,
            code: si?.itemCode || '',
            name: si?.itemName || '',
            spec: si?.spec || '',
            coverFileId: si?.coverFileId,
            matched: keywordMatches(`${si?.itemCode || ''} ${si?.itemName || ''} ${s.groupNo}`),
            editable: true,
            isLocalCreate: true,
            createSub: s,
            parentLocalId: line.localId,
          })
        }
      }
      // 预览已有半成品子 BOM 的下级（只读）
      const opts = childBomOptionsCache[line.childItemId] || []
      const previewBomId =
        line.childBomId || opts.find((b) => b.isDefault && b.docStatus === 'approved')?.id || opts[0]?.id
      const previewChildren = previewBomId ? createChildBomPreview[previewBomId] || [] : []
      for (const pc of previewChildren) {
        children.push(buildItemTreeRow({ ...pc, level: pc.level + 1 }, rowKey, true))
      }

      return {
        rowKey,
        kind: 'item',
        level: 1,
        code: it?.itemCode || '',
        name: it?.itemName || '',
        spec: it?.spec || '',
        supplyType: it?.supplyType,
        coverFileId: it?.coverFileId,
        matched: keywordMatches(`${it?.itemCode || ''} ${it?.itemName || ''} ${line.positionNo} ${line.optionGroup}`),
        editable: true,
        isLocalCreate: true,
        createLine: line,
        children: children.length > 0 ? children : undefined,
      }
    })
  }

  const b = currentBom.value
  if (!b) return []
  const bomKey = `bom:${b.id}`
  return (b.children || []).map((it) => buildItemTreeRow(it, bomKey))
})

function treeRowClassName({ row }: { row: BomTreeRow }): string {
  const classes: string[] = []
  if (row.kind === 'sub') classes.push('bom-sub-row')
  if (row.matched) classes.push('!bg-yellow-50')
  if (dragOverKey.value === row.rowKey) {
    if (dragDropPos.value === 'before') classes.push('bom-drop-before')
    else if (dragDropPos.value === 'after') classes.push('bom-drop-after')
    else if (dragDropPos.value === 'inside') classes.push('bom-drop-inside')
  }
  return classes.join(' ')
}

// 批量选中辅助
const selectableItemRowMap = computed(() => {
  const m = new Map<string, BomTreeRow>()
  const walk = (rows: BomTreeRow[]) => {
    for (const r of rows) {
      if (r.kind === 'item' && r.editable && (r.isLocalCreate || r.parentBomId === currentBom.value?.id)) {
        m.set(r.rowKey, r)
      }
      if (r.children?.length) walk(r.children)
    }
  }
  walk(treeTableRows.value)
  return m
})

function toggleRowCheck(rowKey: string) {
  const idx = selectedRowKeys.value.indexOf(rowKey)
  if (idx >= 0) selectedRowKeys.value.splice(idx, 1)
  else selectedRowKeys.value.push(rowKey)
}

function clearSelection() {
  selectedRowKeys.value = []
}

function openBatchEditDialog() {
  if (!selectedRowKeys.value.length) return
  Object.assign(batchForm, {
    applyScrapRate: false,
    scrapRate: '0',
    applyItemRole: false,
    itemRole: 'required',
    applyIsKey: false,
    isKey: false,
  })
  batchDialogVisible.value = true
}

async function confirmBatchEdit() {
  if (!batchForm.applyScrapRate && !batchForm.applyItemRole && !batchForm.applyIsKey) {
    ElMessage.warning(t('mdm.bom.mindMap.batchEditSelectAtLeastOne'))
    return
  }
  const rows = selectedRowKeys.value
    .map((k) => selectableItemRowMap.value.get(k))
    .filter((r): r is BomTreeRow => !!r)
  if (!rows.length) return

  if (isCreateMode.value) {
    for (const r of rows) {
      if (!r.createLine) continue
      if (batchForm.applyScrapRate) r.createLine.scrapRate = batchForm.scrapRate || '0'
      if (batchForm.applyItemRole) r.createLine.itemRole = batchForm.itemRole
      if (batchForm.applyIsKey) r.createLine.isKey = batchForm.isKey
    }
    batchDialogVisible.value = false
    clearSelection()
    ElMessage.success(t('mdm.bom.mindMap.batchUpdatedItems', { count: rows.length }))
    return
  }

  const bomId = currentBom.value?.id
  if (!bomId) return
  const idSet = new Set(rows.map((r) => r.itemData?.id).filter(Boolean))
  await mutateBomAndReload(
    bomId,
    (detail) => {
      for (const it of detail.items || []) {
        if (!it.id || !idSet.has(it.id)) continue
        if (batchForm.applyScrapRate) it.scrapRate = batchForm.scrapRate || '0'
        if (batchForm.applyItemRole) it.itemRole = batchForm.itemRole
        if (batchForm.applyIsKey) it.isKey = batchForm.isKey
      }
    },
    t('mdm.bom.mindMap.batchUpdatedItems', { count: idSet.size }),
  )
  batchDialogVisible.value = false
  clearSelection()
}

async function handleBatchDelete() {
  const rows = selectedRowKeys.value
    .map((k) => selectableItemRowMap.value.get(k))
    .filter((r): r is BomTreeRow => !!r)
  if (!rows.length) return

  await ElMessageBox.confirm(t('mdm.bom.mindMap.batchDeleteConfirm', { count: rows.length }), t('mdm.bom.mindMap.batchDeleteTitle'), { type: 'warning' })

  if (isCreateMode.value) {
    const localIds = new Set(rows.map((r) => r.createLine?.localId).filter(Boolean))
    createLines.value = createLines.value.filter((l) => !localIds.has(l.localId))
    clearSelection()
    ElMessage.success(t('mdm.bom.mindMap.removedItems', { count: localIds.size }))
    return
  }

  const bomId = currentBom.value?.id
  if (!bomId) return
  const idSet = new Set(rows.map((r) => r.itemData?.id).filter(Boolean))
  await mutateBomAndReload(
    bomId,
    (detail) => {
      detail.items = (detail.items || []).filter((it) => !it.id || !idSet.has(it.id))
    },
    t('mdm.bom.mindMap.batchRemovedItems', { count: idSet.size }),
  )
  clearSelection()
}

// ==================== 拖拽引擎（排序 + 跨级 + 物料库拖入） ====================

interface DragPayload {
  source: 'tree-item' | 'tree-sub' | 'picker'
  rowKey?: string
  bomId?: string
  bomItemId?: string
  subId?: string
  localId?: string
  parentLocalId?: string
  itemId?: string
  itemCode?: string
  itemName?: string
  level?: number
}

const draggingPayload = ref<DragPayload | null>(null)
const dragOverKey = ref<string | null>(null)
const dragDropPos = ref<'before' | 'after' | 'inside' | null>(null)

function onRowDragStart(e: DragEvent, row: BomTreeRow) {
  if (!row.editable) {
    e.preventDefault()
    return
  }
  if (row.kind === 'item') {
    draggingPayload.value = {
      source: 'tree-item',
      rowKey: row.rowKey,
      bomId: row.parentBomId,
      bomItemId: row.itemData?.id,
      localId: row.createLine?.localId,
      itemId: row.itemData?.childItemId || row.createLine?.childItemId,
      itemCode: row.code,
      itemName: row.name,
      level: row.level,
    }
  } else if (row.kind === 'sub') {
    draggingPayload.value = {
      source: 'tree-sub',
      rowKey: row.rowKey,
      bomId: row.parentBomId,
      bomItemId: row.parentBomItemId,
      subId: row.subData?.id,
      localId: row.createSub?.localId,
      parentLocalId: row.parentLocalId,
      itemName: row.name,
    }
  }
  e.dataTransfer?.setData('text/plain', row.rowKey)
  if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'
}

function onPickerDragStart(e: DragEvent, item: MdmItem) {
  draggingPayload.value = {
    source: 'picker',
    itemId: item.id,
    itemCode: item.itemCode,
    itemName: item.itemName,
  }
  e.dataTransfer?.setData('text/plain', item.id)
  if (e.dataTransfer) e.dataTransfer.effectAllowed = 'copy'
}

function onDragEnd() {
  draggingPayload.value = null
  dragOverKey.value = null
  dragDropPos.value = null
}

function onRowDragOver(e: DragEvent, targetRow: BomTreeRow) {
  const payload = draggingPayload.value
  if (!payload) return
  if (payload.rowKey === targetRow.rowKey) return
  e.preventDefault()

  const el = e.currentTarget as HTMLElement | null
  if (!el) return
  const rect = el.getBoundingClientRect()
  const ratio = (e.clientY - rect.top) / Math.max(rect.height, 1)

  if (payload.source === 'tree-sub') {
    // 替代料仅允许同子件内上下排序
    if (
      targetRow.kind === 'sub' &&
      ((payload.parentLocalId && payload.parentLocalId === targetRow.parentLocalId) ||
        (payload.bomItemId && payload.bomItemId === targetRow.parentBomItemId))
    ) {
      dragOverKey.value = targetRow.rowKey
      dragDropPos.value = ratio < 0.5 ? 'before' : 'after'
    }
    return
  }

  if (targetRow.kind !== 'item') return

  // 新建态仅允许 L1 上下排序，不允许跨级拖入（遵循先保存再跨级自动建子 BOM 规则）
  if (isCreateMode.value) {
    if (targetRow.isLocalCreate) {
      dragOverKey.value = targetRow.rowKey
      dragDropPos.value = ratio < 0.5 ? 'before' : 'after'
    }
    return
  }

  // 已落库草稿态：上下 28% 为同级排序，中间 44% 为跨级拖入目标子 BOM
  dragOverKey.value = targetRow.rowKey
  if (ratio < 0.28) dragDropPos.value = 'before'
  else if (ratio > 0.72) dragDropPos.value = 'after'
  else dragDropPos.value = 'inside'
}

async function onRowDrop(e: DragEvent, targetRow: BomTreeRow) {
  e.preventDefault()
  const payload = draggingPayload.value
  const pos = dragDropPos.value
  onDragEnd()
  if (!payload || !pos) return

  // 1. 从右侧物料库拖入
  if (payload.source === 'picker' && payload.itemId) {
    if (pos === 'inside' && !isCreateMode.value && targetRow.kind === 'item' && targetRow.itemData) {
      const targetSubBomId = targetRow.itemData.activeChildBomId
      if (targetSubBomId && isBomEditable(targetSubBomId) && (targetRow.itemData.activeChildBomUsedByCount || 0) <= 1) {
        await batchAddItemsToTargetBom([payload.itemId], targetSubBomId)
        return
      }
    }
    await batchAddItemsToTargetBom([payload.itemId])
    return
  }

  // 2. 替代料同级排序
  if (payload.source === 'tree-sub' && targetRow.kind === 'sub') {
    if (isCreateMode.value && payload.parentLocalId === targetRow.parentLocalId) {
      const parentLine = createLines.value.find((l) => l.localId === payload.parentLocalId)
      if (!parentLine) return
      const fromIdx = parentLine.substitutes.findIndex((s) => s.localId === payload.localId)
      const toIdx = parentLine.substitutes.findIndex((s) => s.localId === targetRow.createSub?.localId)
      if (fromIdx < 0 || toIdx < 0 || fromIdx === toIdx) return
      const [moved] = parentLine.substitutes.splice(fromIdx, 1)
      const insertAt = pos === 'after' ? (fromIdx < toIdx ? toIdx : toIdx + 1) : fromIdx < toIdx ? toIdx - 1 : toIdx
      parentLine.substitutes.splice(Math.max(0, insertAt), 0, moved)
      parentLine.substitutes.forEach((s, i) => (s.priority = i + 1))
      return
    }
    if (payload.bomId && payload.bomItemId && payload.subId && targetRow.subData?.id) {
      await mutateBomAndReload(
        payload.bomId,
        (detail) => {
          const line = (detail.items || []).find((i) => i.id === payload.bomItemId)
          if (!line?.substitutes) return
          const fromIdx = line.substitutes.findIndex((s) => s.id === payload.subId)
          const toIdx = line.substitutes.findIndex((s) => s.id === targetRow.subData?.id)
          if (fromIdx < 0 || toIdx < 0 || fromIdx === toIdx) return
          const [moved] = line.substitutes.splice(fromIdx, 1)
          const insertAt = pos === 'after' ? (fromIdx < toIdx ? toIdx : toIdx + 1) : fromIdx < toIdx ? toIdx - 1 : toIdx
          line.substitutes.splice(Math.max(0, insertAt), 0, moved)
          line.substitutes.forEach((s, i) => (s.priority = i + 1))
        },
        t('mdm.bom.mindMap.subPriorityUpdated'),
      )
    }
    return
  }

  // 3. 子件拖拽
  if (payload.source !== 'tree-item' || targetRow.kind !== 'item') return

  // 3a. 新建态本地 L1 排序
  if (isCreateMode.value && payload.localId && targetRow.createLine?.localId) {
    const fromIdx = createLines.value.findIndex((l) => l.localId === payload.localId)
    const toIdx = createLines.value.findIndex((l) => l.localId === targetRow.createLine?.localId)
    if (fromIdx < 0 || toIdx < 0 || fromIdx === toIdx) return
    const [moved] = createLines.value.splice(fromIdx, 1)
    const insertAt = pos === 'after' ? (fromIdx < toIdx ? toIdx : toIdx + 1) : fromIdx < toIdx ? toIdx - 1 : toIdx
    createLines.value.splice(Math.max(0, insertAt), 0, moved)
    return
  }

  const targetItem = targetRow.itemData
  if (!payload.bomId || !payload.bomItemId || !targetItem) return

  // 3b. 同 BOM 上下排序
  if ((pos === 'before' || pos === 'after') && payload.bomId === targetItem.bomId) {
    await mutateBomAndReload(
      payload.bomId,
      (detail) => {
        const list = detail.items || []
        const fromIdx = list.findIndex((i) => i.id === payload.bomItemId)
        const toIdx = list.findIndex((i) => i.id === targetItem.id)
        if (fromIdx < 0 || toIdx < 0 || fromIdx === toIdx) return
        const [moved] = list.splice(fromIdx, 1)
        const insertAt = pos === 'after' ? (fromIdx < toIdx ? toIdx : toIdx + 1) : fromIdx < toIdx ? toIdx - 1 : toIdx
        list.splice(Math.max(0, insertAt), 0, moved)
      },
      t('mdm.bom.mindMap.itemOrderUpdated'),
    )
    return
  }

  // 3c. 跨 BOM 上移/平级迁移（例如 L2 拖到 L1 的上方或下方）
  if ((pos === 'before' || pos === 'after') && payload.bomId !== targetItem.bomId) {
    if (!isBomEditable(targetItem.bomId)) {
      ElMessage.warning(t('mdm.bom.mindMap.targetBomNotDraft'))
      return
    }
    savingNode.value = true
    try {
      await moveBomItem({
        sourceBomId: payload.bomId,
        bomItemId: payload.bomItemId,
        targetBomId: targetItem.bomId,
      })
      ElMessage.success(t('mdm.bom.mindMap.movedToTargetLevel', { name: payload.itemName }))
      await loadMindMap(false)
      emit('changed')
    } finally {
      savingNode.value = false
    }
    return
  }

  // 3d. 跨级拖入目标子件下（成为目标子件的子 BOM 子件）
  if (pos === 'inside') {
    if (payload.itemId === targetItem.childItemId) {
      ElMessage.warning(t('mdm.bom.mindMap.cannotDropIntoSelf'))
      return
    }
    // 已有子 BOM
    if (targetItem.activeChildBomId) {
      if (!isBomEditable(targetItem.activeChildBomId)) {
        ElMessage.warning(t('mdm.bom.mindMap.childBomNotDraftWarn', { name: targetItem.itemName }))
        return
      }
      if ((targetItem.activeChildBomUsedByCount || 0) > 1) {
        ElMessage.warning(
          t('mdm.bom.mindMap.childBomSharedWarn', {
            name: targetItem.itemName,
            count: targetItem.activeChildBomUsedByCount,
          }),
        )
        return
      }
      if (targetItem.activeChildBomId === payload.bomId) return
      savingNode.value = true
      try {
        await moveBomItem({
          sourceBomId: payload.bomId,
          bomItemId: payload.bomItemId,
          targetBomId: targetItem.activeChildBomId,
        })
        ElMessage.success(
          t('mdm.bom.mindMap.movedIntoChildBom', {
            itemName: payload.itemName,
            targetName: targetItem.itemName,
          }),
        )
        await loadMindMap(false)
        emit('changed')
      } finally {
        savingNode.value = false
      }
      return
    }

    // 目标暂无子 BOM：外购件拦截
    if (targetItem.supplyType === 'buy') {
      ElMessage.warning(t('mdm.bom.mindMap.buyItemNoChildBom', { name: targetItem.itemName }))
      return
    }

    // 半成品/自制件暂无子 BOM：确认自动创建草稿子 BOM 并绑定
    await ElMessageBox.confirm(
      t('mdm.bom.mindMap.autoCreateChildBomConfirm', {
        targetName: targetItem.itemName,
        itemName: payload.itemName,
      }),
      t('mdm.bom.mindMap.autoCreateChildBomTitle'),
      { type: 'info', confirmButtonText: t('mdm.bom.mindMap.autoCreateChildBomOk') },
    )
    savingNode.value = true
    try {
      const res = await moveBomItem({
        sourceBomId: payload.bomId,
        bomItemId: payload.bomItemId,
        createChildBomForItemId: targetItem.childItemId,
        targetParentBomItemId: targetItem.id,
      })
      ElMessage.success(t('mdm.bom.mindMap.createdChildBomSuccess', { code: res.createdChildCode || '' }))
      await loadMindMap(false)
      emit('changed')
    } finally {
      savingNode.value = false
    }
  }
}

async function onTableAreaDrop(e: DragEvent) {
  const payload = draggingPayload.value
  if (!payload || payload.source !== 'picker' || !payload.itemId) return
  e.preventDefault()
  onDragEnd()
  await batchAddItemsToTargetBom([payload.itemId])
}

// ==================== 行内微调与节点增/删/改 ====================

function buildUpdatePayloadFromDetail(detail: MdmBom): Partial<MdmBom> {
  return {
    bomCode: detail.bomCode,
    parentItemId: detail.parentItemId,
    bomName: detail.bomName,
    bomType: detail.bomType,
    version: detail.version,
    isDefault: detail.isDefault,
    baseQty: String(detail.baseQty ?? '1'),
    effectiveFrom: detail.effectiveFrom || null,
    effectiveTo: detail.effectiveTo || null,
    coverFileId: detail.coverFileId || null,
    sourceBomId: detail.sourceBomId || null,
    customAttrs: detail.customAttrs || {},
    remark: detail.remark || '',
    items: (detail.items || []).map((it, idx) => ({
      lineNo: idx + 1,
      childItemId: it.childItemId,
      unitId: it.unitId,
      qty: String(it.qty),
      scrapRate: String(it.scrapRate ?? '0'),
      positionNo: it.positionNo || '',
      isKey: !!it.isKey,
      itemRole: it.itemRole || 'required',
      optionGroup: it.optionGroup || '',
      sort: idx,
      issueWhId: it.issueWhId || null,
      childBomId: it.childBomId || null,
      remark: it.remark || '',
      substitutes: (it.substitutes || []).map((s, sIdx) => ({
        subItemId: s.subItemId,
        conversionRate: String(s.conversionRate ?? '1'),
        priority: s.priority || sIdx + 1,
        subType: s.subType || 'replace',
        groupNo: s.groupNo || '',
        status: s.status || 'active',
        remark: s.remark || '',
      })),
    })),
    images: (detail.images || []).map((img, idx) => ({
      fileId: img.fileId,
      tag: img.tag || 'assembly',
      caption: img.caption || '',
      version: img.version || detail.version,
      isCover: !!img.isCover,
      sort: idx,
    })),
  }
}

async function mutateBomAndReload(bomId: string, mutator: (detail: MdmBom) => void, successMsg?: string) {
  savingNode.value = true
  try {
    const detail = await getBom(bomId)
    mutator(detail)
    await updateBom(bomId, buildUpdatePayloadFromDetail(detail))
    if (successMsg) ElMessage.success(successMsg)
    await loadMindMap(false)
    emit('changed')
  } finally {
    savingNode.value = false
  }
}

// 行内直接修改用量/损耗率（仅草稿态）
async function onInlineQtyBlur(row: BomTreeRow, nextVal: string) {
  const trimmed = String(nextVal ?? '').trim()
  if (!trimmed || Number.isNaN(Number(trimmed)) || Number(trimmed) <= 0) return
  if (row.isLocalCreate && row.createLine) {
    row.createLine.qty = trimmed
    return
  }
  if (!row.itemData || !row.editable) return
  if (String(row.itemData.qty) === trimmed) return
  await mutateBomAndReload(row.itemData.bomId, (detail) => {
    const target = (detail.items || []).find((i) => i.id === row.itemData!.id)
    if (target) target.qty = trimmed
  })
}

async function onInlineScrapBlur(row: BomTreeRow, nextVal: string) {
  const trimmed = String(nextVal ?? '').trim() || '0'
  if (Number.isNaN(Number(trimmed)) || Number(trimmed) < 0) return
  if (row.isLocalCreate && row.createLine) {
    row.createLine.scrapRate = trimmed
    return
  }
  if (!row.itemData || !row.editable) return
  if (String(row.itemData.scrapRate ?? '0') === trimmed) return
  await mutateBomAndReload(row.itemData.bomId, (detail) => {
    const target = (detail.items || []).find((i) => i.id === row.itemData!.id)
    if (target) target.scrapRate = trimmed
  })
}

// 编辑/新增单个子件弹窗
const addItemDialogVisible = ref(false)
const addItemTargetBomId = ref('')
const addItemEditingId = ref<string | null>(null)
const addItemEditingLocalId = ref<string | null>(null)
const addItemForm = reactive({
  childItemId: '',
  unitId: '',
  qty: '1',
  scrapRate: '0',
  positionNo: '',
  isKey: false,
  itemRole: 'required',
  optionGroup: '',
  issueWhId: '' as string | null,
  childBomId: '' as string | null,
})

async function openEditItemDialog(row: BomTreeRow) {
  await ensureDictsLoaded()
  if (row.isLocalCreate && row.createLine) {
    await ensureChildBomOptions(row.createLine.childItemId)
    addItemEditingLocalId.value = row.createLine.localId
    addItemEditingId.value = null
    Object.assign(addItemForm, {
      childItemId: row.createLine.childItemId,
      unitId: row.createLine.unitId,
      qty: row.createLine.qty,
      scrapRate: row.createLine.scrapRate,
      positionNo: row.createLine.positionNo,
      isKey: row.createLine.isKey,
      itemRole: row.createLine.itemRole,
      optionGroup: row.createLine.optionGroup,
      issueWhId: row.createLine.issueWhId,
      childBomId: row.createLine.childBomId,
    })
    addItemDialogVisible.value = true
    return
  }
  const it = row.itemData
  if (!it || !isBomEditable(it.bomId)) return
  await ensureChildBomOptions(it.childItemId)
  addItemTargetBomId.value = it.bomId
  addItemEditingId.value = it.id
  addItemEditingLocalId.value = null
  Object.assign(addItemForm, {
    childItemId: it.childItemId,
    unitId: it.unitId,
    qty: String(it.qty),
    scrapRate: String(it.scrapRate ?? '0'),
    positionNo: it.positionNo || '',
    isKey: !!it.isKey,
    itemRole: it.itemRole || 'required',
    optionGroup: it.optionGroup || '',
    issueWhId: it.issueWhId || null,
    childBomId: it.childBomId || null,
  })
  addItemDialogVisible.value = true
}

async function onAddItemChildChange(childId: string) {
  const found = itemMap.value.get(childId)
  if (found) {
    addItemForm.unitId = found.baseUnitId
    addItemForm.childBomId = null
    await ensureChildBomOptions(childId)
  }
}

async function confirmAddItemNode() {
  if (!addItemForm.childItemId) {
    ElMessage.warning(t('mdm.bom.mindMap.selectChildItemWarn'))
    return
  }
  if (isCreateMode.value && addItemEditingLocalId.value) {
    const target = createLines.value.find((l) => l.localId === addItemEditingLocalId.value)
    if (target) {
      Object.assign(target, {
        childItemId: addItemForm.childItemId,
        unitId: addItemForm.unitId,
        qty: addItemForm.qty || '1',
        scrapRate: addItemForm.scrapRate || '0',
        positionNo: addItemForm.positionNo.trim(),
        isKey: !!addItemForm.isKey,
        itemRole: addItemForm.itemRole || 'required',
        optionGroup: addItemForm.optionGroup.trim(),
        issueWhId: addItemForm.issueWhId || null,
        childBomId: addItemForm.childBomId || null,
      })
      loadCreateChildBomPreview(target.childItemId, target.childBomId)
    }
    addItemDialogVisible.value = false
    return
  }

  const editingId = addItemEditingId.value
  await mutateBomAndReload(
    addItemTargetBomId.value,
    (detail) => {
      if (!detail.items) detail.items = []
      if (editingId) {
        const target = detail.items.find((r) => r.id === editingId)
        if (!target) return
        target.childItemId = addItemForm.childItemId
        target.unitId = addItemForm.unitId
        target.qty = addItemForm.qty || '1'
        target.scrapRate = addItemForm.scrapRate || '0'
        target.positionNo = addItemForm.positionNo.trim()
        target.isKey = !!addItemForm.isKey
        target.itemRole = addItemForm.itemRole || 'required'
        target.optionGroup = addItemForm.optionGroup.trim()
        target.issueWhId = addItemForm.issueWhId || null
        target.childBomId = addItemForm.childBomId || null
      }
    },
    t('mdm.bom.mindMap.itemUpdated'),
  )
  addItemDialogVisible.value = false
}

async function deleteItemRow(row: BomTreeRow) {
  if (row.isLocalCreate && row.createLine) {
    createLines.value = createLines.value.filter((l) => l.localId !== row.createLine!.localId)
    return
  }
  const it = row.itemData
  if (!it || !isBomEditable(it.bomId)) return
  await ElMessageBox.confirm(
    t('mdm.bom.mindMap.deleteItemConfirm', { code: it.itemCode, name: it.itemName }),
    t('mdm.bom.mindMap.deleteItemTitle'),
    { type: 'warning' },
  )
  await mutateBomAndReload(
    it.bomId,
    (detail) => {
      detail.items = (detail.items || []).filter((r) => r.id !== it.id)
    },
    t('mdm.bom.mindMap.itemRemoved'),
  )
}

// 替代料增删
const addSubDialogVisible = ref(false)
const addSubTargetBomId = ref('')
const addSubTargetItemId = ref('')
const addSubTargetLocalId = ref('')
const addSubTargetItemName = ref('')
const addSubForm = reactive({
  subItemId: '',
  conversionRate: '1',
  priority: 1,
  subType: 'replace',
  groupNo: '',
  status: 'active',
  remark: '',
})

async function openAddSubDialog(row: BomTreeRow) {
  await ensureDictsLoaded()
  addSubTargetItemName.value = `${row.code} - ${row.name}`
  if (row.isLocalCreate && row.createLine) {
    addSubTargetLocalId.value = row.createLine.localId
    addSubTargetBomId.value = ''
    addSubTargetItemId.value = ''
    Object.assign(addSubForm, {
      subItemId: '',
      conversionRate: '1',
      priority: row.createLine.substitutes.length + 1,
      subType: 'replace',
      groupNo: '',
      status: 'active',
      remark: '',
    })
    addSubDialogVisible.value = true
    return
  }
  const it = row.itemData
  if (!it || !isBomEditable(it.bomId)) return
  addSubTargetLocalId.value = ''
  addSubTargetBomId.value = it.bomId
  addSubTargetItemId.value = it.id
  Object.assign(addSubForm, {
    subItemId: '',
    conversionRate: '1',
    priority: (it.substitutes?.length || 0) + 1,
    subType: 'replace',
    groupNo: '',
    status: 'active',
    remark: '',
  })
  addSubDialogVisible.value = true
}

async function confirmAddSubNode() {
  if (!addSubForm.subItemId) {
    ElMessage.warning(t('mdm.bom.mindMap.selectSubItemWarn'))
    return
  }
  if (isCreateMode.value && addSubTargetLocalId.value) {
    const line = createLines.value.find((l) => l.localId === addSubTargetLocalId.value)
    if (line) {
      line.substitutes.push({
        localId: nextLocalId('sub'),
        subItemId: addSubForm.subItemId,
        conversionRate: addSubForm.conversionRate || '1',
        priority: addSubForm.priority || line.substitutes.length + 1,
        subType: addSubForm.subType || 'replace',
        groupNo: addSubForm.groupNo.trim(),
        status: addSubForm.status || 'active',
        remark: addSubForm.remark.trim(),
      })
      const si = itemMap.value.get(addSubForm.subItemId)
      ensureThumb(si?.coverFileId)
    }
    addSubDialogVisible.value = false
    return
  }

  await mutateBomAndReload(
    addSubTargetBomId.value,
    (detail) => {
      const itemRow = (detail.items || []).find((i) => i.id === addSubTargetItemId.value)
      if (!itemRow) return
      if (!itemRow.substitutes) itemRow.substitutes = []
      const newSub: MdmBomSubstitute = {
        subItemId: addSubForm.subItemId,
        conversionRate: addSubForm.conversionRate || '1',
        priority: addSubForm.priority || itemRow.substitutes.length + 1,
        subType: addSubForm.subType || 'replace',
        groupNo: addSubForm.groupNo.trim(),
        status: addSubForm.status || 'active',
        remark: addSubForm.remark.trim(),
      }
      itemRow.substitutes.push(newSub)
    },
    t('mdm.bom.mindMap.subAdded'),
  )
  addSubDialogVisible.value = false
}

async function deleteSubRow(row: BomTreeRow) {
  if (row.isLocalCreate && row.parentLocalId && row.createSub) {
    const line = createLines.value.find((l) => l.localId === row.parentLocalId)
    if (line) line.substitutes = line.substitutes.filter((s) => s.localId !== row.createSub!.localId)
    return
  }
  if (!row.parentBomId || !row.parentBomItemId || !row.subData || !isBomEditable(row.parentBomId)) return
  await ElMessageBox.confirm(
    t('mdm.bom.mindMap.deleteSubConfirm', { code: row.subData.subItemCode, name: row.subData.subItemName }),
    t('mdm.bom.mindMap.deleteSubTitle'),
    {
      type: 'warning',
    },
  )
  await mutateBomAndReload(
    row.parentBomId,
    (detail) => {
      const itemRow = (detail.items || []).find((i) => i.id === row.parentBomItemId)
      if (!itemRow) return
      itemRow.substitutes = (itemRow.substitutes || []).filter((s) => s.id !== row.subData!.id)
    },
    t('mdm.bom.mindMap.subRemoved'),
  )
}

// ==================== 克隆派生与单据状态操作 ====================

const cloneVisible = ref(false)
const cloneLoading = ref(false)
const cloneSource = ref<{ id: string; bomCode: string; bomName: string; version: string; remark?: string } | null>(null)
const cloneBindTarget = ref<{
  parentBomId: string
  parentBomItemId: string
  childItemId: string
  childItemLabel: string
  usedByCount: number
} | null>(null)
const cloneNavigateAfter = ref(true)
const cloneForm = reactive({
  bomCode: '',
  bomName: '',
  bomType: 'customer',
  version: '',
  remark: '',
})

function openCloneDialog(b: BomMindMapBomBranch) {
  cloneSource.value = { id: b.id, bomCode: b.bomCode, bomName: b.bomName, version: b.version, remark: b.remark }
  cloneBindTarget.value = null
  const suffix = new Date().toISOString().slice(11, 19).replace(/:/g, '').slice(-4)
  Object.assign(cloneForm, {
    bomCode: `${b.bomCode}-C${suffix}`,
    bomName: `${b.bomName} ${t('mdm.bom.mindMap.customSuffix')}`,
    bomType: 'customer',
    version: `${b.version}-C`,
    remark: b.remark || '',
  })
  cloneVisible.value = true
}

function openCloneChildBomDialog(it: BomMindMapItemNode) {
  if (!it.activeChildBomId || !isBomEditable(it.bomId)) return
  const matchedSub = (it.availableChildBoms || []).find((cb) => cb.id === it.activeChildBomId)
  const srcCode = matchedSub?.bomCode || it.activeChildBomCode || it.itemCode
  const srcName = matchedSub?.bomName || it.activeChildBomName || it.itemName
  const srcVer = matchedSub?.version || it.activeChildBomVersion || 'V1.0'
  cloneSource.value = { id: it.activeChildBomId, bomCode: srcCode, bomName: srcName, version: srcVer }
  cloneBindTarget.value = {
    parentBomId: it.bomId,
    parentBomItemId: it.id,
    childItemId: it.childItemId,
    childItemLabel: `${it.itemCode} - ${it.itemName}`,
    usedByCount: it.activeChildBomUsedByCount ?? matchedSub?.usedByCount ?? 0,
  }
  cloneNavigateAfter.value = false
  const suffix = new Date().toISOString().slice(11, 19).replace(/:/g, '').slice(-4)
  Object.assign(cloneForm, {
    bomCode: `${srcCode}-C${suffix}`,
    bomName: `${srcName} ${t('mdm.bom.mindMap.customSuffix')}`,
    bomType: 'customer',
    version: `${srcVer}-C`,
    remark: t('mdm.bom.mindMap.cloneChildRemark', { code: srcCode, version: srcVer }),
  })
  cloneVisible.value = true
}

async function confirmClone() {
  if (!cloneSource.value) return
  if (!cloneForm.bomCode.trim() || !cloneForm.bomName.trim()) {
    ElMessage.warning(t('mdm.bom.mindMap.cloneCodeNameRequired'))
    return
  }
  cloneLoading.value = true
  try {
    const created = await cloneBom(cloneSource.value.id, {
      bomCode: cloneForm.bomCode.trim(),
      bomName: cloneForm.bomName.trim(),
      bomType: cloneForm.bomType,
      version: cloneForm.version.trim() || 'V1.0',
      remark: cloneForm.remark.trim(),
    })
    const bind = cloneBindTarget.value
    if (bind && created?.id) {
      const detail = await getBom(bind.parentBomId)
      const targetRow = (detail.items || []).find((row) => row.id === bind.parentBomItemId)
      if (targetRow) {
        targetRow.childBomId = created.id
        await updateBom(bind.parentBomId, buildUpdatePayloadFromDetail(detail))
      }
      delete childBomOverrides[bind.parentBomItemId]
      delete childBomOptionsCache[bind.childItemId]
      cloneVisible.value = false
      ElMessage.success(t('mdm.bom.mindMap.clonedChildBound'))
      emit('changed')
      if (cloneNavigateAfter.value) {
        emit('navigate-item', { itemId: bind.childItemId, itemLabel: bind.childItemLabel, bomId: created.id })
      } else {
        await loadMindMap(false)
      }
    } else {
      cloneVisible.value = false
      ElMessage.success(t('mdm.bom.mindMap.clonedNewBom'))
      emit('changed')
      if (created?.id) handleSwitchSiblingBom(created.id)
    }
  } finally {
    cloneLoading.value = false
  }
}

async function handleSubmitBom(b: BomMindMapBomBranch) {
  await submitBom(b.id)
  ElMessage.success(t('mdm.bom.submitted'))
  await loadMindMap(false)
  emit('changed')
}

async function handleAudit(b: BomMindMapBomBranch) {
  await ElMessageBox.confirm(t('mdm.bom.auditConfirm', { name: b.bomName, version: b.version }), t('mdm.bom.auditConfirmTitle'), { type: 'warning' })
  await auditBom(b.id)
  ElMessage.success(t('mdm.bom.audited'))
  await loadMindMap(false)
  emit('changed')
}

async function handleUnaudit(b: BomMindMapBomBranch) {
  await ElMessageBox.confirm(t('mdm.bom.mindMap.unauditUnlockConfirm', { name: b.bomName, version: b.version }), t('mdm.bom.unauditConfirmTitle'), {
    type: 'warning',
  })
  await unauditBom(b.id)
  ElMessage.success(t('mdm.bom.mindMap.unauditUnlocked'))
  await loadMindMap(false)
  emit('changed')
}

async function handleSetDefault(b: BomMindMapBomBranch) {
  await setDefaultBom(b.id)
  ElMessage.success(t('mdm.bom.mindMap.setDefaultNamed', { name: b.bomName, version: b.version }))
  await loadMindMap(false)
  emit('changed')
}

async function handleDeleteBom(b: BomMindMapBomBranch) {
  await ElMessageBox.confirm(t('mdm.bom.deleteConfirm', { name: b.bomName, version: b.version }), t('mdm.common.deleteConfirmTitle'), { type: 'warning' })
  await deleteBom(b.id)
  ElMessage.success(t('mdm.bom.mindMap.bomDeleted'))
  activeFocusBomId.value = ''
  await loadMindMap(false)
  emit('changed')
}

async function onSwitchChildBom(itemNode: BomMindMapItemNode, nextBomId: string) {
  childBomOverrides[itemNode.id] = nextBomId
  await loadMindMap(false)
}

async function onCreateLineChildBomChange(line: CreateLineItem, nextBomId: string) {
  line.childBomId = nextBomId || null
  await loadCreateChildBomPreview(line.childItemId, line.childBomId)
}

function navigateToChildBomMindMap(it: BomMindMapItemNode) {
  if (!it.childItemId) return
  emit('navigate-item', {
    itemId: it.childItemId,
    itemLabel: `${it.itemCode} - ${it.itemName}`,
    bomId: it.activeChildBomId || undefined,
  })
}

function handleItemRowCommand(row: BomTreeRow, cmd: string) {
  if (cmd === 'sub') openAddSubDialog(row)
  else if (cmd === 'edit') openEditItemDialog(row)
  else if (cmd === 'delete') deleteItemRow(row)
  else if (cmd === 'child-struct' && row.itemData) navigateToChildBomMindMap(row.itemData)
  else if (cmd === 'clone-child' && row.itemData) openCloneChildBomDialog(row.itemData)
}

function handleBomMoreCommand(b: BomMindMapBomBranch, cmd: string) {
  if (cmd === 'edit-attrs') emit('edit-bom', b.id)
  else if (cmd === 'clone') openCloneDialog(b)
  else if (cmd === 'set-default') handleSetDefault(b)
  else if (cmd === 'delete') handleDeleteBom(b)
}

// ==================== 脑图布局引擎（纯只读可视化，极简卡片） ====================

type LayoutNodeKind = 'bom' | 'item' | 'sub'

interface LayoutNode {
  key: string
  kind: LayoutNodeKind
  x: number
  y: number
  w: number
  h: number
  matched: boolean
  bomData?: BomMindMapBomBranch
  itemData?: BomMindMapItemNode
  subData?: BomMindMapSubstituteNode
  hasChildren: boolean
  isCollapsed: boolean
  subCount: number
  isSubCollapsed: boolean
}

interface LayoutEdge {
  id: string
  path: string
  kind: 'item' | 'sub'
  highlighted: boolean
  label?: string
  labelX?: number
  labelY?: number
}

interface RawTreeNode {
  key: string
  kind: LayoutNodeKind
  w: number
  h: number
  matched: boolean
  bomData?: BomMindMapBomBranch
  itemData?: BomMindMapItemNode
  subData?: BomMindMapSubstituteNode
  hasChildren: boolean
  isCollapsed: boolean
  subCount: number
  isSubCollapsed: boolean
  edgeLabel?: string
  children: RawTreeNode[]
  subtreeSpan: number
}

const LR_H_GAP = 64
const LR_V_GAP = 14
const TB_H_GAP = 18
const TB_V_GAP = 58
const CANVAS_PAD = 40

function buildItemRawNode(it: BomMindMapItemNode, pathKey: string): RawTreeNode {
  const key = `${pathKey}/item:${it.id}`
  const isCollapsed = collapsedNodeKeys.value.has(key)
  const subs = it.substitutes || []
  const isSubCollapsed = collapsedSubKeys.value.has(key)
  const rawChildren: RawTreeNode[] = []

  if (!isCollapsed) {
    if (showSubstitutes.value && !isSubCollapsed && subs.length > 0) {
      for (const s of subs) {
        rawChildren.push({
          key: `${key}/sub:${s.id}`,
          kind: 'sub',
          w: 224,
          h: 62,
          matched: keywordMatches(`${s.subItemCode} ${s.subItemName} ${s.subSpec}`),
          subData: s,
          hasChildren: false,
          isCollapsed: false,
          subCount: 0,
          isSubCollapsed: false,
          edgeLabel: t('mdm.bom.mindMap.subEdgeLabel', { priority: s.priority }),
          children: [],
          subtreeSpan: 0,
        })
      }
    }
    for (const ch of it.children || []) {
      rawChildren.push(buildItemRawNode(ch, key))
    }
  }

  let h = 76
  if (it.availableChildBoms?.length) h += 30
  if (subs.length > 0) h += 18

  return {
    key,
    kind: 'item',
    w: 256,
    h,
    matched: keywordMatches(`${it.itemCode} ${it.itemName} ${it.spec} ${it.positionNo}`),
    itemData: it,
    hasChildren: (it.children?.length || 0) > 0,
    isCollapsed,
    subCount: subs.length,
    isSubCollapsed,
    children: rawChildren,
    subtreeSpan: 0,
  }
}

const layoutResult = computed(() => {
  const b = currentBom.value
  if (!b) return { nodes: [] as LayoutNode[], edges: [] as LayoutEdge[], width: 800, height: 460 }

  const key = `bom:${b.id}`
  const isCollapsed = collapsedNodeKeys.value.has(key)
  const rootRaw: RawTreeNode = {
    key,
    kind: 'bom',
    w: 264,
    h: canViewInvCost.value ? 104 : 86,
    matched: keywordMatches(`${b.bomCode} ${b.bomName} ${b.version}`),
    bomData: b,
    hasChildren: (b.children?.length || 0) > 0,
    isCollapsed,
    subCount: b.substituteCount || 0,
    isSubCollapsed: false,
    children: isCollapsed ? [] : (b.children || []).map((ch) => buildItemRawNode(ch, key)),
    subtreeSpan: 0,
  }

  const nodes: LayoutNode[] = []
  const edges: LayoutEdge[] = []
  let maxX = 0
  let maxY = 0

  if (layoutDirection.value === 'LR') {
    const measureLR = (node: RawTreeNode): number => {
      if (!node.children.length) {
        node.subtreeSpan = node.h
        return node.subtreeSpan
      }
      let total = 0
      node.children.forEach((c, i) => {
        total += measureLR(c)
        if (i > 0) total += LR_V_GAP
      })
      node.subtreeSpan = Math.max(node.h, total)
      return node.subtreeSpan
    }
    measureLR(rootRaw)

    const placeLR = (node: RawTreeNode, x: number, topY: number) => {
      const y = topY + (node.subtreeSpan - node.h) / 2
      nodes.push({ ...node, x, y })
      maxX = Math.max(maxX, x + node.w)
      maxY = Math.max(maxY, y + node.h)
      if (!node.children.length) return

      let childrenTotal = 0
      node.children.forEach((c, i) => {
        childrenTotal += c.subtreeSpan
        if (i > 0) childrenTotal += LR_V_GAP
      })
      let curY = topY + (node.subtreeSpan - childrenTotal) / 2
      const childX = x + node.w + LR_H_GAP
      const srcX = x + node.w
      const srcY = y + node.h / 2

      for (const ch of node.children) {
        const dstY = curY + (ch.subtreeSpan - ch.h) / 2 + ch.h / 2
        const midX = (srcX + childX) / 2
        edges.push({
          id: `${node.key}->${ch.key}`,
          path: `M ${srcX} ${srcY} C ${midX} ${srcY}, ${midX} ${dstY}, ${childX} ${dstY}`,
          kind: ch.kind === 'sub' ? 'sub' : 'item',
          highlighted: ch.matched,
          label: ch.edgeLabel,
          labelX: midX,
          labelY: (srcY + dstY) / 2 - 5,
        })
        placeLR(ch, childX, curY)
        curY += ch.subtreeSpan + LR_V_GAP
      }
    }
    placeLR(rootRaw, CANVAS_PAD, CANVAS_PAD)
  } else {
    const measureTB = (node: RawTreeNode): number => {
      if (!node.children.length) {
        node.subtreeSpan = node.w
        return node.subtreeSpan
      }
      let total = 0
      node.children.forEach((c, i) => {
        total += measureTB(c)
        if (i > 0) total += TB_H_GAP
      })
      node.subtreeSpan = Math.max(node.w, total)
      return node.subtreeSpan
    }
    measureTB(rootRaw)

    const placeTB = (node: RawTreeNode, leftX: number, y: number) => {
      const x = leftX + (node.subtreeSpan - node.w) / 2
      nodes.push({ ...node, x, y })
      maxX = Math.max(maxX, x + node.w)
      maxY = Math.max(maxY, y + node.h)
      if (!node.children.length) return

      let childrenTotal = 0
      node.children.forEach((c, i) => {
        childrenTotal += c.subtreeSpan
        if (i > 0) childrenTotal += TB_H_GAP
      })
      let curX = leftX + (node.subtreeSpan - childrenTotal) / 2
      const childY = y + node.h + TB_V_GAP
      const srcX = x + node.w / 2
      const srcY = y + node.h

      for (const ch of node.children) {
        const dstX = curX + (ch.subtreeSpan - ch.w) / 2 + ch.w / 2
        const midY = (srcY + childY) / 2
        edges.push({
          id: `${node.key}->${ch.key}`,
          path: `M ${srcX} ${srcY} C ${srcX} ${midY}, ${dstX} ${midY}, ${dstX} ${childY}`,
          kind: ch.kind === 'sub' ? 'sub' : 'item',
          highlighted: ch.matched,
          label: ch.edgeLabel,
          labelX: (srcX + dstX) / 2,
          labelY: midY - 5,
        })
        placeTB(ch, curX, childY)
        curX += ch.subtreeSpan + TB_H_GAP
      }
    }
    placeTB(rootRaw, CANVAS_PAD, CANVAS_PAD)
  }

  return { nodes, edges, width: Math.max(maxX + CANVAS_PAD, 720), height: Math.max(maxY + CANVAS_PAD, 420) }
})

// ==================== 画布缩放/平移与快捷键 ====================

const viewportRef = ref<HTMLElement | null>(null)
const scale = ref(1)
const panX = ref(36)
const panY = ref(36)
const canvasDragging = ref(false)
let dragStartX = 0
let dragStartY = 0
let panStartX = 0
let panStartY = 0

function setDisplayMode(mode: 'LR' | 'TB' | 'TREE') {
  if (displayMode.value === mode) return
  displayMode.value = mode
  if (mode === 'LR' || mode === 'TB') {
    layoutDirection.value = mode
    nextTick(() => fitToView())
  }
}

function toggleFullscreen() {
  isFullscreen.value = !isFullscreen.value
  if (displayMode.value !== 'TREE') nextTick(() => fitToView())
}

function fitToView() {
  const el = viewportRef.value
  if (!el) return
  const vw = el.clientWidth || 900
  const vh = el.clientHeight || 540
  const cw = layoutResult.value.width
  const ch = layoutResult.value.height
  const nextScale = Math.min(1, Math.max(0.4, Math.min((vw - 32) / cw, (vh - 32) / ch)))
  scale.value = Number(nextScale.toFixed(2))
  panX.value = Math.max(16, Math.round((vw - cw * scale.value) / 2))
  panY.value = Math.max(16, Math.round((vh - ch * scale.value) / 2))
}

function zoomBy(delta: number) {
  scale.value = Number(Math.min(1.8, Math.max(0.35, scale.value + delta)).toFixed(2))
}

function resetZoom() {
  scale.value = 1
  panX.value = 24
  panY.value = 24
}

function onWheel(e: WheelEvent) {
  e.preventDefault()
  zoomBy(e.deltaY < 0 ? 0.08 : -0.08)
}

function onCanvasMouseDown(e: MouseEvent) {
  if (e.button !== 0) return
  canvasDragging.value = true
  dragStartX = e.clientX
  dragStartY = e.clientY
  panStartX = panX.value
  panStartY = panY.value
}

function onWindowMouseMove(e: MouseEvent) {
  if (!canvasDragging.value) return
  panX.value = panStartX + (e.clientX - dragStartX)
  panY.value = panStartY + (e.clientY - dragStartY)
}

function onWindowMouseUp() {
  canvasDragging.value = false
}

function onWindowKeyDown(e: KeyboardEvent) {
  if (e.key === 'Escape' && isFullscreen.value) {
    isFullscreen.value = false
    nextTick(() => fitToView())
  }
}

function toggleCollapse(key: string) {
  const next = new Set(collapsedNodeKeys.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  collapsedNodeKeys.value = next
}

function toggleSubCollapse(key: string) {
  const next = new Set(collapsedSubKeys.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  collapsedSubKeys.value = next
}

function expandAll() {
  collapsedNodeKeys.value = new Set()
  collapsedSubKeys.value = new Set()
  if (displayMode.value === 'TREE') {
    treeDefaultExpandAll.value = true
    treeTableRenderKey.value += 1
  } else {
    nextTick(() => fitToView())
  }
}

function collapseAll() {
  if (displayMode.value === 'TREE') {
    treeDefaultExpandAll.value = false
    treeTableRenderKey.value += 1
  } else if (currentBom.value) {
    collapsedNodeKeys.value = new Set([`bom:${currentBom.value.id}`])
    nextTick(() => fitToView())
  }
}

onMounted(() => {
  window.addEventListener('mousemove', onWindowMouseMove)
  window.addEventListener('mouseup', onWindowMouseUp)
  window.addEventListener('keydown', onWindowKeyDown)
})

onUnmounted(() => {
  window.removeEventListener('mousemove', onWindowMouseMove)
  window.removeEventListener('mouseup', onWindowMouseUp)
  window.removeEventListener('keydown', onWindowKeyDown)
  for (const u of Object.values(thumbUrls)) URL.revokeObjectURL(u)
  clearPreviewUrls()
})

// ==================== 极简展示辅助 ====================

function statusDotColor(status?: string): string {
  switch (status) {
    case 'approved':
      return 'bg-emerald-500'
    case 'pending':
      return 'bg-amber-500'
    case 'rejected':
      return 'bg-red-500'
    default:
      return 'bg-slate-400'
  }
}

function supplyText(supplyType?: string): string {
  if (supplyType === 'buy') return t('mdm.options.supplyType.buy')
  if (supplyType === 'outsource') return t('mdm.options.supplyType.outsource')
  if (supplyType === 'make') return t('mdm.options.supplyType.make')
  return ''
}

function buildItemMetaSummary(row: BomTreeRow): string {
  const parts: string[] = []
  const st = supplyText(row.supplyType)
  if (st) parts.push(st)
  if (row.spec) parts.push(row.spec)
  const role = row.isLocalCreate ? row.createLine?.itemRole : row.itemData?.itemRole
  if (role && role !== 'required') parts.push(labelOf(BOM_ITEM_ROLE_OPTIONS, role))
  const pos = row.isLocalCreate ? row.createLine?.positionNo : row.itemData?.positionNo
  if (pos) parts.push(t('mdm.bom.mindMap.positionPrefix', { pos }))
  const grp = row.isLocalCreate ? row.createLine?.optionGroup : row.itemData?.optionGroup
  if (grp) parts.push(t('mdm.bom.mindMap.groupPrefix', { group: grp }))
  return parts.join(' · ')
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
</script>

<template>
  <Teleport to="body" :disabled="!isFullscreen">
    <div
      class="flex flex-col overflow-hidden bg-white"
      :class="isFullscreen ? 'fixed inset-0 z-[2500] h-screen w-screen' : 'rounded-lg border border-gray-200'"
      :style="isFullscreen ? undefined : { height }"
    >
      <!-- 单行聚焦工具栏 -->
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-gray-200 bg-white px-3 py-2">
        <!-- 左侧：单 BOM 身份摘要 / 版本切换 -->
        <div class="flex min-w-0 flex-wrap items-center gap-2.5">
          <template v-if="isCreateMode">
            <span class="inline-flex items-center gap-1.5 text-sm font-semibold text-gray-800">
              <span class="h-2 w-2 rounded-full bg-blue-500" />
              {{ t('mdm.bom.mindMap.createBomTitle') }}
            </span>
            <el-button link size="small" type="primary" @click="createHeaderExpanded = !createHeaderExpanded">
              {{ createHeaderExpanded ? t('mdm.bom.mindMap.collapseHeader') : t('mdm.bom.mindMap.expandHeader') }}
            </el-button>
            <span v-if="!createHeaderExpanded && createForm.bomName" class="text-xs text-gray-500">
              {{ createForm.bomCode }} · {{ createForm.bomName }} ({{ createForm.version }})
            </span>
          </template>

          <template v-else-if="currentBom">
            <el-popover
              v-if="(currentBom.coverFileId || mindMap?.coverFileId) && thumbUrls[(currentBom.coverFileId || mindMap?.coverFileId)!]"
              placement="bottom-start"
              :width="210"
              trigger="hover"
            >
              <template #reference>
                <img
                  :src="thumbUrls[(currentBom.coverFileId || mindMap?.coverFileId)!]"
                  class="h-7 w-7 cursor-pointer rounded border border-gray-200 object-cover transition hover:scale-105"
                  @click="openBomOrRootImagePreview(currentBom)"
                />
              </template>
              <img
                :src="thumbUrls[(currentBom.coverFileId || mindMap?.coverFileId)!]"
                class="h-44 w-44 cursor-pointer rounded object-contain"
                @click="openBomOrRootImagePreview(currentBom)"
              />
            </el-popover>
            <div class="flex flex-wrap items-center gap-2">
              <span class="text-sm font-semibold text-gray-900">{{ currentBom.bomName }}</span>
              <span class="font-mono text-xs text-gray-400">{{ currentBom.bomCode }}</span>

              <!-- 同物料多版本轻量切换器 -->
              <el-select
                v-if="siblingBoms.length > 1"
                :model-value="activeFocusBomId"
                size="small"
                style="width: 148px"
                @change="handleSwitchSiblingBom"
              >
                <el-option
                  v-for="sb in siblingBoms"
                  :key="sb.id"
                  :label="`${sb.version}${sb.isDefault ? t('mdm.bom.mindMap.defaultBracket') : ''} · ${labelOf(BOM_DOC_STATUS_OPTIONS, sb.docStatus)}`"
                  :value="sb.id"
                />
              </el-select>
              <span v-else class="text-xs text-gray-500">{{ currentBom.version }}</span>

              <span class="text-xs text-gray-400">· {{ labelOf(BOM_TYPE_OPTIONS, currentBom.bomType) }}</span>

              <span class="inline-flex items-center gap-1 text-xs text-gray-600">
                <span class="h-2 w-2 rounded-full" :class="statusDotColor(currentBom.docStatus)" />
                {{ labelOf(BOM_DOC_STATUS_OPTIONS, currentBom.docStatus) }}
              </span>

              <el-tag v-if="currentBom.isDefault" size="small" type="success" effect="light">{{ t('mdm.common.default') }}</el-tag>

              <span v-if="canViewInvCost" class="text-xs text-gray-400">
                · {{ t('mdm.bom.mindMap.exclTaxPrefix') }} <span class="text-gray-700">¥{{ fmtMoney(currentBom.estCostExclTax) }}</span>
              </span>
            </div>
          </template>
        </div>

        <!-- 右侧：按模式与状态精简操作 -->
        <div class="flex flex-wrap items-center gap-1.5">
          <!-- 新建模式按钮 -->
          <template v-if="isCreateMode">
            <el-button
              size="small"
              :type="pickerOpen ? 'primary' : 'default'"
              plain
              :icon="Plus"
              @click="pickerOpen = !pickerOpen"
            >
              {{ pickerOpen ? t('mdm.bom.mindMap.collapsePicker') : t('mdm.bom.mindMap.addMaterial') }}
            </el-button>
            <el-button size="small" type="primary" :loading="savingNode" @click="saveCreateBom(false)">
              {{ t('mdm.bom.mindMap.saveDraft') }}
            </el-button>
            <el-button size="small" type="success" plain :loading="savingNode" @click="saveCreateBom(true)">
              {{ t('mdm.bom.mindMap.saveAndSubmit') }}
            </el-button>
          </template>

          <!-- 聚焦单 BOM 视图按钮 -->
          <template v-else-if="currentBom">
            <el-radio-group :model-value="displayMode" size="small" @change="(v: any) => setDisplayMode(v)">
              <el-radio-button value="TREE">{{ t('mdm.bom.mindMap.modeTree') }}</el-radio-button>
              <el-radio-button value="LR">{{ t('mdm.bom.mindMap.modeLR') }}</el-radio-button>
              <el-radio-button value="TB">{{ t('mdm.bom.mindMap.modeTB') }}</el-radio-button>
            </el-radio-group>

            <el-button
              v-if="isCurrentBomEditable"
              size="small"
              :type="pickerOpen ? 'primary' : 'default'"
              plain
              :icon="Plus"
              @click="pickerOpen = !pickerOpen"
            >
              {{ pickerOpen ? t('mdm.bom.mindMap.collapsePicker') : t('mdm.bom.mindMap.addMaterial') }}
            </el-button>

            <el-button
              v-if="(currentBom.imageCount || 0) > 0"
              size="small"
              :icon="Picture"
              @click="openBomGalleryPreview(currentBom.id, currentBom.bomName)"
            >
              {{ t('mdm.bom.mindMap.drawingsBtn', { count: currentBom.imageCount }) }}
            </el-button>

            <el-button
              v-if="isCurrentBomEditable"
              size="small"
              type="primary"
              @click="handleSubmitBom(currentBom)"
            >
              {{ t('mdm.bom.mindMap.submitAudit') }}
            </el-button>
            <el-button
              v-if="currentBom.docStatus === 'pending' && hasPerm('mdm:bom:audit')"
              size="small"
              type="success"
              @click="handleAudit(currentBom)"
            >
              {{ t('mdm.bom.mindMap.approveAudit') }}
            </el-button>
            <el-button
              v-if="currentBom.docStatus === 'approved' && hasPerm('mdm:bom:unaudit')"
              size="small"
              type="warning"
              plain
              @click="handleUnaudit(currentBom)"
            >
              {{ t('mdm.bom.unaudit') }}
            </el-button>

            <el-dropdown trigger="click" @command="(cmd: string) => handleBomMoreCommand(currentBom!, cmd)">
              <el-button size="small" :icon="MoreFilled" :title="t('mdm.bom.mindMap.moreActions')" />
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item command="edit-attrs">
                    {{ isCurrentBomEditable ? t('mdm.bom.mindMap.editBomAttrs') : t('mdm.bom.mindMap.viewBomAttrs') }}
                  </el-dropdown-item>
                  <el-dropdown-item
                    v-if="currentBom.docStatus === 'approved' && !currentBom.isDefault && hasPerm('mdm:bom:edit')"
                    command="set-default"
                  >
                    {{ t('mdm.bom.mindMap.setDefaultBom') }}
                  </el-dropdown-item>
                  <el-dropdown-item v-if="hasPerm('mdm:bom:add')" command="clone">{{ t('mdm.bom.mindMap.cloneNewVersion') }}</el-dropdown-item>
                  <el-dropdown-item
                    v-if="isCurrentBomEditable && hasPerm('mdm:bom:remove')"
                    command="delete"
                    divided
                    style="color: var(--el-color-danger)"
                  >
                    {{ t('mdm.bom.mindMap.deleteBom') }}
                  </el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>

            <el-button
              size="small"
              :icon="isFullscreen ? Close : FullScreen"
              :title="isFullscreen ? t('mdm.bom.mindMap.exitFullscreen') : t('mdm.bom.mindMap.fullscreen')"
              @click="toggleFullscreen"
            />
            <el-button size="small" :icon="Refresh" :loading="loading" :title="t('mdm.common.refresh')" @click="loadMindMap(false)" />
          </template>
        </div>
      </div>

      <!-- 新建 BOM 头信息条（可折叠） -->
      <div
        v-if="isCreateMode && createHeaderExpanded"
        class="border-b border-gray-200 bg-slate-50/70 px-3 py-2.5"
      >
        <el-form :inline="true" size="small" class="flex flex-wrap items-center gap-y-2">
          <el-form-item :label="t('mdm.bom.editor.parentItem')" required class="!mb-0 !mr-3">
            <el-select
              v-model="createForm.parentItemId"
              filterable
              :placeholder="t('mdm.bom.editor.parentItemPlaceholder')"
              style="width: 220px"
              @change="onCreateParentChange"
            >
              <el-option
                v-for="it in parentCandidateItems"
                :key="it.id"
                :label="`${it.itemCode} - ${it.itemName}`"
                :value="it.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('mdm.bom.bomCode')" required class="!mb-0 !mr-3">
            <el-input v-model="createForm.bomCode" :placeholder="t('mdm.bom.mindMap.bomCodePlaceholder')" style="width: 170px" />
          </el-form-item>
          <el-form-item :label="t('mdm.common.name')" required class="!mb-0 !mr-3">
            <el-input v-model="createForm.bomName" :placeholder="t('mdm.bom.mindMap.bomNamePlaceholder')" style="width: 190px" />
          </el-form-item>
          <el-form-item :label="t('mdm.bom.typeShort')" class="!mb-0 !mr-3">
            <el-select v-model="createForm.bomType" style="width: 115px">
              <el-option v-for="o in BOM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('mdm.bom.mindMap.versionShort')" class="!mb-0 !mr-3">
            <el-input v-model="createForm.version" style="width: 82px" />
          </el-form-item>
          <el-form-item :label="t('mdm.bom.mindMap.baseQtyShort')" class="!mb-0 !mr-3">
            <el-input v-model="createForm.baseQty" style="width: 72px" />
          </el-form-item>
          <el-form-item class="!mb-0">
            <el-checkbox v-model="createForm.isDefault">{{ t('mdm.bom.setDefault') }}</el-checkbox>
          </el-form-item>
        </el-form>
      </div>

      <!-- 二级轻过滤与批量条 -->
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-gray-100 bg-slate-50/40 px-3 py-1.5">
        <div class="flex flex-wrap items-center gap-2">
          <el-input
            v-model="searchKeyword"
            :prefix-icon="Search"
            :placeholder="t('mdm.bom.mindMap.locatePlaceholder')"
            size="small"
            clearable
            style="width: 210px"
          />
          <el-checkbox v-model="showSubstitutes" size="small">{{ t('mdm.bom.mindMap.showSubstitutes') }}</el-checkbox>
          <el-button-group size="small">
            <el-button @click="expandAll">{{ t('mdm.bom.mindMap.expandAll') }}</el-button>
            <el-button @click="collapseAll">{{ t('mdm.bom.mindMap.collapseAll') }}</el-button>
          </el-button-group>

          <!-- 批量选中浮动操作 -->
          <template v-if="selectedRowKeys.length > 0">
            <span class="ml-2 h-3.5 w-px bg-gray-300" />
            <span class="text-xs font-medium text-indigo-600">{{ t('mdm.bom.mindMap.selectedCount', { count: selectedRowKeys.length }) }}</span>
            <el-button size="small" type="primary" plain @click="openBatchEditDialog">{{ t('mdm.bom.mindMap.batchEdit') }}</el-button>
            <el-button size="small" type="danger" plain @click="handleBatchDelete">{{ t('mdm.bom.mindMap.batchDelete') }}</el-button>
            <el-button size="small" link @click="clearSelection">{{ t('mdm.common.cancel') }}</el-button>
          </template>
        </div>

        <div class="flex items-center gap-2 text-xs text-gray-400">
          <template v-if="displayMode !== 'TREE'">
            <el-button-group size="small">
              <el-button :icon="ZoomOut" @click="zoomBy(-0.1)" />
              <el-button @click="resetZoom">{{ Math.round(scale * 100) }}%</el-button>
              <el-button :icon="ZoomIn" @click="zoomBy(0.1)" />
              <el-button @click="fitToView">{{ t('mdm.bom.mindMap.fitView') }}</el-button>
            </el-button-group>
            <el-tooltip :content="t('mdm.bom.mindMap.mindMapReadonlyTip')" placement="left">
              <el-icon class="cursor-help text-gray-400"><QuestionFilled /></el-icon>
            </el-tooltip>
          </template>
          <span v-else-if="isCreateMode">
            {{ t('mdm.bom.mindMap.createDragHint') }}
          </span>
          <span v-else-if="isCurrentBomEditable">
            {{ t('mdm.bom.mindMap.editDragHint') }}
          </span>
          <span v-else-if="currentBom">
            {{ t('mdm.bom.mindMap.readonlySummary', { items: currentBom.itemCount, subs: currentBom.substituteCount }) }}
          </span>
        </div>
      </div>

      <!-- 主工作区：左侧树形/脑图 + 右侧可折叠物料库 -->
      <div class="flex min-h-0 flex-1 overflow-hidden">
        <!-- 树形可视化编辑视图 -->
        <div
          v-if="displayMode === 'TREE'"
          v-loading="loading || savingNode"
          class="flex min-h-0 min-w-0 flex-1 flex-col bg-white p-2.5"
          @dragover.prevent
          @drop="onTableAreaDrop"
        >
          <el-table
            v-if="treeTableRows.length > 0"
            :key="treeTableRenderKey"
            :data="treeTableRows"
            row-key="rowKey"
            :tree-props="{ children: 'children' }"
            :default-expand-all="treeDefaultExpandAll"
            :row-class-name="treeRowClassName"
            border
            height="100%"
            size="small"
            class="bom-tree-table min-h-0 flex-1"
          >
            <!-- 层级 / 缩略图 / 编码与名称（单行紧凑，与展开箭头严格同行居中） -->
            <el-table-column :label="t('mdm.bom.mindMap.colStruct')" min-width="290" fixed="left">
              <template #default="{ row }">
                <div
                  class="bom-node-cell flex min-w-0 flex-1 items-center gap-1.5"
                  :draggable="row.editable"
                  @dragstart="onRowDragStart($event, row)"
                  @dragover="onRowDragOver($event, row)"
                  @drop="onRowDrop($event, row)"
                  @dragend="onDragEnd"
                >
                  <!-- 拖拽手柄 -->
                  <el-icon
                    v-if="row.editable"
                    class="shrink-0 cursor-grab text-gray-300 hover:text-gray-600"
                    :title="t('mdm.bom.mindMap.dragHandleTitle')"
                  >
                    <Rank />
                  </el-icon>

                  <!-- 批量勾选框（仅当前可编辑主 BOM 子件） -->
                  <el-checkbox
                    v-if="selectableItemRowMap.has(row.rowKey)"
                    :model-value="selectedRowKeys.includes(row.rowKey)"
                    size="small"
                    class="!mr-0.5"
                    @change="toggleRowCheck(row.rowKey)"
                    @click.stop
                  />

                  <!-- 子件行 -->
                  <template v-if="row.kind === 'item'">
                    <span
                      class="shrink-0 rounded px-1 py-0.5 font-mono text-[10px] leading-none font-medium"
                      :class="row.level === 1 ? 'bg-indigo-50 text-indigo-600' : 'bg-slate-100 text-slate-500'"
                    >
                      L{{ row.level }}
                    </span>

                    <!-- 有外购/物料图片时直出缩略图 + 悬浮放大预览 -->
                    <el-popover
                      v-if="row.coverFileId && thumbUrls[row.coverFileId]"
                      placement="right"
                      :width="206"
                      trigger="hover"
                    >
                      <template #reference>
                        <img
                          :src="thumbUrls[row.coverFileId]"
                          class="h-6 w-6 shrink-0 cursor-pointer rounded border border-gray-200 object-cover transition hover:scale-110"
                          @click.stop="
                            openItemImagePreview(
                              row.itemData?.childItemId || row.createLine?.childItemId || '',
                              row.coverFileId,
                              `${row.code} · ${row.name}`,
                            )
                          "
                        />
                      </template>
                      <img
                        :src="thumbUrls[row.coverFileId]"
                        class="h-44 w-44 cursor-pointer rounded object-contain"
                        @click.stop="
                          openItemImagePreview(
                            row.itemData?.childItemId || row.createLine?.childItemId || '',
                            row.coverFileId,
                            `${row.code} · ${row.name}`,
                          )
                        "
                      />
                    </el-popover>

                    <span
                      v-if="row.isLocalCreate ? row.createLine?.isKey : row.itemData?.isKey"
                      class="h-1.5 w-1.5 shrink-0 rounded-full bg-red-500"
                      :title="t('mdm.bom.mindMap.keyPart')"
                    />
                    <span class="truncate font-medium text-gray-800" :title="row.name">{{ row.name }}</span>
                    <span class="shrink-0 font-mono text-[11px] text-gray-400">{{ row.code }}</span>
                    <el-tag v-if="row.itemData?.cycleDetected" size="small" type="danger" effect="plain">
                      {{ t('mdm.bom.mindMap.cycleTag') }}
                    </el-tag>
                  </template>

                  <!-- 替代料行 -->
                  <template v-else-if="row.kind === 'sub'">
                    <span class="shrink-0 rounded bg-amber-100/80 px-1 py-0.5 text-[10px] leading-none font-medium text-amber-800">
                      {{ t('mdm.bom.mindMap.subBadge', { priority: row.isLocalCreate ? row.createSub?.priority : row.subData?.priority }) }}
                    </span>
                    <el-popover
                      v-if="row.coverFileId && thumbUrls[row.coverFileId]"
                      placement="right"
                      :width="206"
                      trigger="hover"
                    >
                      <template #reference>
                        <img
                          :src="thumbUrls[row.coverFileId]"
                          class="h-6 w-6 shrink-0 cursor-pointer rounded border border-amber-200 object-cover"
                          @click.stop="
                            openItemImagePreview(
                              row.subData?.subItemId || row.createSub?.subItemId || '',
                              row.coverFileId,
                              `${row.code} · ${row.name}`,
                            )
                          "
                        />
                      </template>
                      <img
                        :src="thumbUrls[row.coverFileId]"
                        class="h-44 w-44 cursor-pointer rounded object-contain"
                        @click.stop="
                          openItemImagePreview(
                            row.subData?.subItemId || row.createSub?.subItemId || '',
                            row.coverFileId,
                            `${row.code} · ${row.name}`,
                          )
                        "
                      />
                    </el-popover>
                    <span class="truncate text-amber-950" :title="row.name">{{ row.name }}</span>
                    <span class="shrink-0 font-mono text-[11px] text-amber-700/70">{{ row.code }}</span>
                  </template>
                </div>
              </template>
            </el-table-column>

            <!-- 规格 / 属性（独立列，避免双行撑高） -->
            <el-table-column :label="t('mdm.bom.mindMap.colSpecAttrs')" min-width="200" show-overflow-tooltip>
              <template #default="{ row }">
                <span v-if="row.kind === 'item'" class="text-xs text-gray-500">
                  {{ buildItemMetaSummary(row) || '-' }}
                </span>
                <span v-else-if="row.kind === 'sub'" class="text-xs text-amber-800/80">
                  {{
                    [
                      row.spec,
                      row.subData ? labelOf(BOM_SUB_TYPE_OPTIONS, row.subData.subType) : '',
                      row.subData?.groupNo ? t('mdm.bom.mindMap.groupPrefix', { group: row.subData.groupNo }) : '',
                    ]
                      .filter(Boolean)
                      .join(' · ') || '-'
                  }}
                </span>
              </template>
            </el-table-column>

            <!-- 用量（草稿态支持行内微调） -->
            <el-table-column :label="t('mdm.bom.mindMap.colQty')" width="130" align="right">
              <template #default="{ row }">
                <template v-if="row.kind === 'item'">
                  <div v-if="row.editable" class="inline-flex items-center justify-end gap-1">
                    <el-input
                      :model-value="row.isLocalCreate ? row.createLine?.qty : String(row.itemData?.qty ?? '')"
                      size="small"
                      class="w-16 text-right"
                      @update:model-value="
                        (v: string) => {
                          if (row.isLocalCreate && row.createLine) row.createLine.qty = v
                          else if (row.itemData) row.itemData.qty = v
                        }
                      "
                      @blur="(e: FocusEvent) => onInlineQtyBlur(row, (e.target as HTMLInputElement)?.value)"
                      @keyup.enter="(e: KeyboardEvent) => onInlineQtyBlur(row, (e.target as HTMLInputElement)?.value)"
                    />
                    <span class="text-xs text-gray-500">
                      {{
                        row.isLocalCreate
                          ? unitMap.get(row.createLine?.unitId || '')?.unitName || ''
                          : row.itemData?.unitName || ''
                      }}
                    </span>
                  </div>
                  <span v-else class="text-xs font-medium text-gray-800">
                    {{ fmtNum(row.itemData?.qty) }} {{ row.itemData?.unitName }}
                  </span>
                </template>
                <span v-else-if="row.kind === 'sub'" class="text-xs text-amber-700">
                  ×{{ fmtNum(row.isLocalCreate ? row.createSub?.conversionRate : row.subData?.conversionRate) }}
                </span>
              </template>
            </el-table-column>

            <!-- 损耗率 -->
            <el-table-column :label="t('mdm.bom.mindMap.colScrap')" width="90" align="right">
              <template #default="{ row }">
                <template v-if="row.kind === 'item'">
                  <el-input
                    v-if="row.editable"
                    :model-value="row.isLocalCreate ? row.createLine?.scrapRate : String(row.itemData?.scrapRate ?? '0')"
                    size="small"
                    class="w-14"
                    @update:model-value="
                      (v: string) => {
                        if (row.isLocalCreate && row.createLine) row.createLine.scrapRate = v
                        else if (row.itemData) row.itemData.scrapRate = v
                      }
                    "
                    @blur="(e: FocusEvent) => onInlineScrapBlur(row, (e.target as HTMLInputElement)?.value)"
                    @keyup.enter="(e: KeyboardEvent) => onInlineScrapBlur(row, (e.target as HTMLInputElement)?.value)"
                  />
                  <span v-else class="text-xs text-gray-500">
                    {{ Number(row.itemData?.scrapRate) > 0 ? `${fmtNum(row.itemData?.scrapRate)}%` : '-' }}
                  </span>
                </template>
                <span v-else class="text-xs text-gray-300">-</span>
              </template>
            </el-table-column>

            <!-- 子 BOM（精简展示，去掉胶囊堆叠） -->
            <el-table-column :label="t('mdm.bom.mindMap.colChildBom')" min-width="210">
              <template #default="{ row }">
                <!-- 新建态：指定已有子 BOM -->
                <template v-if="row.kind === 'item' && row.isLocalCreate && row.createLine">
                  <el-select
                    v-if="(childBomOptionsCache[row.createLine.childItemId]?.length || 0) > 0"
                    :model-value="row.createLine.childBomId || ''"
                    clearable
                    size="small"
                    :placeholder="t('mdm.bom.mindMap.followDefaultChildBom')"
                    style="width: 185px"
                    @change="(val: string) => onCreateLineChildBomChange(row.createLine!, val)"
                  >
                    <el-option
                      v-for="cb in childBomOptionsCache[row.createLine.childItemId]"
                      :key="cb.id"
                      :label="`${cb.version}${cb.isDefault ? t('mdm.bom.mindMap.defaultCompact') : ''} · ${cb.bomName}`"
                      :value="cb.id"
                    />
                  </el-select>
                  <span v-else class="text-xs text-gray-300">-</span>
                </template>

                <!-- 视图/编辑态：子 BOM 切换与极简共用提示 -->
                <template v-else-if="row.kind === 'item' && row.itemData">
                  <div
                    v-if="row.itemData.availableChildBoms?.length"
                    class="flex items-center gap-1.5"
                  >
                    <el-select
                      :model-value="row.itemData.activeChildBomId || ''"
                      size="small"
                      style="width: 165px"
                      @change="(val: string) => onSwitchChildBom(row.itemData!, val)"
                    >
                      <el-option
                        v-for="cb in row.itemData.availableChildBoms"
                        :key="cb.id"
                        :label="`${cb.version}${cb.isDefault ? t('mdm.bom.mindMap.defaultCompact') : ''} · ${cb.bomName}`"
                        :value="cb.id"
                      />
                    </el-select>
                    <el-tooltip
                      v-if="(row.itemData.activeChildBomUsedByCount || 0) > 1"
                      :content="t('mdm.bom.mindMap.sharedChildBomTip', { count: row.itemData.activeChildBomUsedByCount })"
                      placement="top"
                    >
                      <span class="cursor-help text-[11px] text-amber-600">
                        {{ t('mdm.bom.mindMap.sharedTag', { count: row.itemData.activeChildBomUsedByCount }) }}
                      </span>
                    </el-tooltip>
                    <el-button
                      v-if="row.itemData.activeChildBomId"
                      link
                      type="primary"
                      size="small"
                      :icon="TopRight"
                      :title="t('mdm.bom.mindMap.drillDownChildBom')"
                      @click="navigateToChildBomMindMap(row.itemData)"
                    />
                  </div>
                  <span v-else class="text-xs text-gray-300">-</span>
                </template>
                <span v-else class="text-xs text-gray-300">-</span>
              </template>
            </el-table-column>

            <!-- 参考成本 -->
            <el-table-column v-if="canViewInvCost" :label="t('mdm.bom.mindMap.colRefCost')" width="105" align="right">
              <template #default="{ row }">
                <span v-if="row.kind === 'item' && row.itemData" class="text-xs text-gray-600">
                  ¥{{ fmtMoney(row.itemData.refCost) }}
                </span>
                <span v-else-if="row.kind === 'item' && row.isLocalCreate" class="text-xs text-gray-600">
                  ¥{{ fmtMoney(itemMap.get(row.createLine?.childItemId || '')?.refPurPrice) }}
                </span>
                <span v-else-if="row.kind === 'sub' && row.subData" class="text-xs text-amber-700">
                  ¥{{ fmtMoney(row.subData.refCost) }}
                </span>
                <span v-else class="text-xs text-gray-300">-</span>
              </template>
            </el-table-column>

            <!-- 操作列（极简：最多 1 个直达 + 更多菜单） -->
            <el-table-column :label="t('mdm.common.actions')" width="100" fixed="right" align="center">
              <template #default="{ row }">
                <div v-if="row.kind === 'item' && row.editable" class="inline-flex items-center gap-1">
                  <el-button link type="primary" size="small" :icon="Edit" :title="t('mdm.bom.mindMap.editDetail')" @click="openEditItemDialog(row)" />
                  <el-dropdown trigger="click" @command="(cmd: string) => handleItemRowCommand(row, cmd)">
                    <el-button link size="small" :icon="MoreFilled" />
                    <template #dropdown>
                      <el-dropdown-menu>
                        <el-dropdown-item command="sub">{{ t('mdm.bom.mindMap.addSub') }}</el-dropdown-item>
                        <el-dropdown-item
                          v-if="row.itemData?.activeChildBomId"
                          command="child-struct"
                        >
                          {{ t('mdm.bom.mindMap.viewChildStruct') }}
                        </el-dropdown-item>
                        <el-dropdown-item
                          v-if="row.itemData?.activeChildBomId && hasPerm('mdm:bom:add')"
                          command="clone-child"
                        >
                          {{ t('mdm.bom.mindMap.cloneChildBom') }}
                        </el-dropdown-item>
                        <el-dropdown-item command="delete" divided style="color: var(--el-color-danger)">
                          {{ t('mdm.bom.mindMap.removeItem') }}
                        </el-dropdown-item>
                      </el-dropdown-menu>
                    </template>
                  </el-dropdown>
                </div>
                <el-button
                  v-else-if="row.kind === 'item' && row.itemData?.activeChildBomId"
                  link
                  type="primary"
                  size="small"
                  @click="navigateToChildBomMindMap(row.itemData)"
                >
                  {{ t('mdm.bom.mindMap.childStructBtn') }}
                </el-button>
                <el-button
                  v-else-if="row.kind === 'sub' && row.editable"
                  link
                  type="danger"
                  size="small"
                  :icon="Delete"
                  :title="t('mdm.bom.mindMap.removeSubTitle')"
                  @click="deleteSubRow(row)"
                />
                <span v-else class="text-xs text-gray-300">-</span>
              </template>
            </el-table-column>
          </el-table>

          <!-- 空态 -->
          <div v-else-if="!loading" class="flex flex-1 flex-col items-center justify-center gap-2 text-gray-400">
            <el-empty :description="isCreateMode ? t('mdm.bom.mindMap.emptyCreateDesc') : t('mdm.bom.mindMap.emptyViewDesc')">
              <el-button
                v-if="isCurrentBomEditable"
                type="primary"
                size="small"
                :icon="Plus"
                @click="pickerOpen = true"
              >
                {{ t('mdm.bom.mindMap.openPickerBtn') }}
              </el-button>
            </el-empty>
          </div>
        </div>

        <!-- 脑图只读预览视图（点阵画布 + 强视觉层次卡片） -->
        <div
          v-else
          ref="viewportRef"
          v-loading="loading"
          class="bom-mindmap-canvas relative min-w-0 flex-1 overflow-hidden select-none"
          :class="canvasDragging ? 'cursor-grabbing' : 'cursor-grab'"
          @wheel="onWheel"
          @mousedown="onCanvasMouseDown"
        >
          <el-empty v-if="!loading && !currentBom" :description="t('mdm.bom.mindMap.emptyMindMapDesc')" class="h-full" />
          <div
            v-else-if="currentBom"
            class="relative origin-top-left"
            :style="{
              width: `${layoutResult.width}px`,
              height: `${layoutResult.height}px`,
              transform: `translate(${panX}px, ${panY}px) scale(${scale})`,
            }"
          >
            <svg class="pointer-events-none absolute inset-0" :width="layoutResult.width" :height="layoutResult.height">
              <g v-for="edge in layoutResult.edges" :key="edge.id">
                <path
                  :d="edge.path"
                  fill="none"
                  :stroke="edge.kind === 'sub' ? '#f59e0b' : edge.highlighted ? '#4f46e5' : '#cbd5e1'"
                  :stroke-width="edge.highlighted ? 2.2 : 1.6"
                  :stroke-dasharray="edge.kind === 'sub' ? '5 4' : undefined"
                />
                <text
                  v-if="edge.label && edge.labelX !== undefined && edge.labelY !== undefined"
                  :x="edge.labelX"
                  :y="edge.labelY"
                  text-anchor="middle"
                  font-size="10"
                  fill="#d97706"
                  font-weight="600"
                >
                  {{ edge.label }}
                </text>
              </g>
            </svg>

            <div
              v-for="node in layoutResult.nodes"
              :key="node.key"
              class="absolute"
              :style="{ left: `${node.x}px`, top: `${node.y}px`, width: `${node.w}px`, minHeight: `${node.h}px` }"
              @mousedown.stop
            >
              <!-- 单 BOM 根节点卡片（深靛蓝渐变主锚点） -->
              <div
                v-if="node.kind === 'bom' && node.bomData"
                class="relative flex h-full flex-col justify-between rounded-xl border border-indigo-700 bg-gradient-to-br from-indigo-600 to-blue-600 p-3 text-white shadow-md"
              >
                <div class="flex items-start gap-2.5">
                  <el-popover
                    v-if="(node.bomData.coverFileId || mindMap?.coverFileId) && thumbUrls[(node.bomData.coverFileId || mindMap?.coverFileId)!]"
                    placement="right"
                    :width="206"
                    trigger="hover"
                  >
                    <template #reference>
                      <img
                        :src="thumbUrls[(node.bomData.coverFileId || mindMap?.coverFileId)!]"
                        class="h-10 w-10 shrink-0 cursor-pointer rounded-md border border-white/30 object-cover"
                        @click="openBomOrRootImagePreview(node.bomData)"
                      />
                    </template>
                    <img
                      :src="thumbUrls[(node.bomData.coverFileId || mindMap?.coverFileId)!]"
                      class="h-44 w-44 cursor-pointer rounded object-contain"
                      @click="openBomOrRootImagePreview(node.bomData)"
                    />
                  </el-popover>
                  <div class="min-w-0 flex-1">
                    <div class="flex items-center justify-between gap-1.5">
                      <span class="truncate text-xs font-bold text-white" :title="node.bomData.bomName">
                        {{ node.bomData.bomName }}
                      </span>
                      <span
                        v-if="node.bomData.isDefault"
                        class="shrink-0 rounded bg-white/20 px-1.5 py-0.5 text-[10px] font-medium text-white"
                      >
                        {{ t('mdm.common.default') }}
                      </span>
                    </div>
                    <div class="mt-0.5 flex items-center gap-1.5 text-[11px] text-indigo-100">
                      <span class="font-mono">{{ node.bomData.version }}</span>
                      <span>· {{ labelOf(BOM_TYPE_OPTIONS, node.bomData.bomType) }}</span>
                      <span>· {{ labelOf(BOM_DOC_STATUS_OPTIONS, node.bomData.docStatus) }}</span>
                    </div>
                  </div>
                </div>
                <div class="mt-2 flex items-center justify-between border-t border-white/15 pt-1.5 text-[11px] text-indigo-100">
                  <span>{{ t('mdm.bom.mindMap.rootSummary', { items: node.bomData.itemCount, subs: node.bomData.substituteCount }) }}</span>
                  <span v-if="canViewInvCost" class="font-semibold text-white">
                    ¥{{ fmtMoney(node.bomData.estCostExclTax) }}
                  </span>
                </div>
                <button
                  v-if="node.hasChildren"
                  type="button"
                  class="absolute flex h-5 w-5 cursor-pointer items-center justify-center rounded-full border border-indigo-500 bg-white text-xs font-bold text-indigo-600 shadow-sm hover:bg-indigo-50"
                  :class="layoutDirection === 'LR' ? '-right-3 top-1/2 -translate-y-1/2' : '-bottom-3 left-1/2 -translate-x-1/2'"
                  @click="toggleCollapse(node.key)"
                >
                  {{ node.isCollapsed ? '+' : '−' }}
                </button>
              </div>

              <!-- 子件卡片（左侧色条区分层级/关键件 + 外购图缩略图） -->
              <div
                v-else-if="node.kind === 'item' && node.itemData"
                class="relative flex h-full flex-col justify-between rounded-lg border border-l-[3px] bg-white p-2.5 shadow-sm transition hover:shadow-md"
                :class="[
                  node.matched
                    ? 'border-amber-400 border-l-amber-500 ring-2 ring-amber-200'
                    : node.itemData.isKey
                      ? 'border-gray-200 border-l-rose-500'
                      : node.itemData.availableChildBoms?.length
                        ? 'border-gray-200 border-l-indigo-500'
                        : 'border-gray-200 border-l-emerald-500',
                ]"
              >
                <div class="flex items-start gap-2">
                  <el-popover
                    v-if="node.itemData.coverFileId && thumbUrls[node.itemData.coverFileId]"
                    placement="right"
                    :width="206"
                    trigger="hover"
                  >
                    <template #reference>
                      <img
                        :src="thumbUrls[node.itemData.coverFileId]"
                        class="h-9 w-9 shrink-0 cursor-pointer rounded border border-gray-200 object-cover"
                        @click="
                          openItemImagePreview(
                            node.itemData.childItemId,
                            node.itemData.coverFileId,
                            `${node.itemData.itemCode} · ${node.itemData.itemName}`,
                          )
                        "
                      />
                    </template>
                    <img
                      :src="thumbUrls[node.itemData.coverFileId]"
                      class="h-44 w-44 cursor-pointer rounded object-contain"
                      @click="
                        openItemImagePreview(
                          node.itemData.childItemId,
                          node.itemData.coverFileId,
                          `${node.itemData.itemCode} · ${node.itemData.itemName}`,
                        )
                      "
                    />
                  </el-popover>
                  <div class="min-w-0 flex-1">
                    <div class="flex items-center gap-1">
                      <span
                        v-if="node.itemData.isKey"
                        class="h-1.5 w-1.5 shrink-0 rounded-full bg-red-500"
                        :title="t('mdm.bom.mindMap.keyPart')"
                      />
                      <span class="truncate text-xs font-semibold text-gray-800" :title="node.itemData.itemName">
                        {{ node.itemData.itemName }}
                      </span>
                    </div>
                    <div class="mt-0.5 flex items-center justify-between text-[11px] text-gray-400">
                      <span class="truncate font-mono">{{ node.itemData.itemCode }}</span>
                      <span v-if="supplyText(node.itemData.supplyType)" class="shrink-0">
                        {{ supplyText(node.itemData.supplyType) }}
                      </span>
                    </div>
                  </div>
                </div>

                <div class="mt-1.5 flex items-center justify-between text-[11px] text-gray-600">
                  <span>
                    <strong class="text-indigo-600">{{ fmtNum(node.itemData.qty) }}</strong> {{ node.itemData.unitName }}
                    <span v-if="Number(node.itemData.scrapRate) > 0" class="text-gray-400">
                      (+{{ fmtNum(node.itemData.scrapRate) }}%)
                    </span>
                  </span>
                  <span v-if="canViewInvCost && node.itemData.refCost != null" class="text-gray-400">
                    ¥{{ fmtMoney(node.itemData.refCost) }}
                  </span>
                </div>

                <div v-if="node.itemData.availableChildBoms?.length" class="mt-1.5 flex items-center gap-1">
                  <el-select
                    :model-value="node.itemData.activeChildBomId || ''"
                    size="small"
                    class="flex-1"
                    @change="(val: string) => onSwitchChildBom(node.itemData!, val)"
                  >
                    <el-option
                      v-for="cb in node.itemData.availableChildBoms"
                      :key="cb.id"
                      :label="`${cb.version}${cb.isDefault ? t('mdm.bom.mindMap.defaultCompact') : ''}`"
                      :value="cb.id"
                    />
                  </el-select>
                  <el-button
                    v-if="node.itemData.activeChildBomId"
                    link
                    type="primary"
                    size="small"
                    :icon="TopRight"
                    @click="navigateToChildBomMindMap(node.itemData)"
                  />
                </div>

                <div v-if="node.subCount > 0" class="mt-1">
                  <button
                    type="button"
                    class="cursor-pointer text-[11px] text-amber-600 hover:underline"
                    @click="toggleSubCollapse(node.key)"
                  >
                    {{ t('mdm.bom.mindMap.subCountToggle', { count: node.subCount }) }} {{ showSubstitutes && !node.isSubCollapsed ? '▾' : '▸' }}
                  </button>
                </div>

                <button
                  v-if="node.hasChildren"
                  type="button"
                  class="absolute flex h-5 w-5 cursor-pointer items-center justify-center rounded-full border border-gray-300 bg-white text-xs font-bold text-gray-600 shadow-sm hover:bg-gray-50"
                  :class="layoutDirection === 'LR' ? '-right-3 top-1/2 -translate-y-1/2' : '-bottom-3 left-1/2 -translate-x-1/2'"
                  @click="toggleCollapse(node.key)"
                >
                  {{ node.isCollapsed ? '+' : '−' }}
                </button>
              </div>

              <!-- 替代料卡片（柔和琥珀虚线卡） -->
              <div
                v-else-if="node.kind === 'sub' && node.subData"
                class="flex h-full items-center gap-2 rounded-lg border border-dashed border-amber-400 bg-amber-50/75 px-2.5 py-2 shadow-sm"
              >
                <el-popover
                  v-if="node.subData.subCoverFileId && thumbUrls[node.subData.subCoverFileId]"
                  placement="right"
                  :width="206"
                  trigger="hover"
                >
                  <template #reference>
                    <img
                      :src="thumbUrls[node.subData.subCoverFileId]"
                      class="h-8 w-8 shrink-0 cursor-pointer rounded border border-amber-200 object-cover"
                      @click="
                        openItemImagePreview(
                          node.subData.subItemId,
                          node.subData.subCoverFileId,
                          `${node.subData.subItemCode} · ${node.subData.subItemName}`,
                        )
                      "
                    />
                  </template>
                  <img
                    :src="thumbUrls[node.subData.subCoverFileId]"
                    class="h-44 w-44 cursor-pointer rounded object-contain"
                    @click="
                      openItemImagePreview(
                        node.subData.subItemId,
                        node.subData.subCoverFileId,
                        `${node.subData.subItemCode} · ${node.subData.subItemName}`,
                      )
                    "
                  />
                </el-popover>
                <div class="min-w-0 flex-1">
                  <div class="flex items-center justify-between gap-1 text-xs">
                    <span class="truncate font-medium text-gray-800">{{ node.subData.subItemName }}</span>
                    <span class="shrink-0 text-[10px] font-semibold text-amber-600">P{{ node.subData.priority }}</span>
                  </div>
                  <div class="mt-0.5 flex items-center justify-between text-[11px] text-gray-400">
                    <span class="truncate font-mono">{{ node.subData.subItemCode }}</span>
                    <span>×{{ fmtNum(node.subData.conversionRate) }}</span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- 右侧可折叠物料库面板（默认收起） -->
        <aside
          v-if="pickerOpen && isCurrentBomEditable"
          class="flex w-80 shrink-0 flex-col border-l border-gray-200 bg-slate-50/50"
        >
          <div class="flex items-center justify-between border-b border-gray-200 bg-white px-3 py-2">
            <span class="text-xs font-semibold text-gray-800">{{ t('mdm.bom.mindMap.pickerTitle') }}</span>
            <el-button link size="small" :icon="Close" @click="pickerOpen = false" />
          </div>

          <div class="space-y-2 border-b border-gray-100 bg-white px-3 py-2">
            <el-input
              v-model="pickerKeyword"
              :prefix-icon="Search"
              size="small"
              clearable
              :placeholder="t('mdm.bom.mindMap.pickerSearchPlaceholder')"
            />
            <el-radio-group v-model="pickerSupplyFilter" size="small" class="w-full">
              <el-radio-button value="all">{{ t('mdm.common.all') }}</el-radio-button>
              <el-radio-button value="buy">{{ t('mdm.options.supplyType.buy') }}</el-radio-button>
              <el-radio-button value="make">{{ t('mdm.options.supplyType.make') }}</el-radio-button>
              <el-radio-button value="outsource">{{ t('mdm.options.supplyType.outsource') }}</el-radio-button>
            </el-radio-group>
          </div>

          <div class="min-h-0 flex-1 space-y-1 overflow-y-auto p-2">
            <div
              v-for="it in filteredPickerItems"
              :key="it.id"
              draggable="true"
              class="flex cursor-grab items-center gap-2 rounded-md border bg-white px-2 py-1.5 transition hover:border-indigo-300"
              :class="pickerSelectedIds.includes(it.id) ? 'border-indigo-400 bg-indigo-50/40' : 'border-gray-200'"
              @dragstart="onPickerDragStart($event, it)"
              @dragend="onDragEnd"
              @click="togglePickerSelect(it.id)"
            >
              <el-checkbox
                :model-value="pickerSelectedIds.includes(it.id)"
                size="small"
                @click.stop
                @change="togglePickerSelect(it.id)"
              />
              <img
                v-if="it.coverFileId && thumbUrls[it.coverFileId]"
                :src="thumbUrls[it.coverFileId]"
                class="h-8 w-8 shrink-0 cursor-pointer rounded border border-gray-200 object-cover"
                :title="t('mdm.bom.mindMap.clickPreviewImage')"
                @click.stop="openItemImagePreview(it.id, it.coverFileId, `${it.itemCode} · ${it.itemName}`)"
              />
              <div class="min-w-0 flex-1">
                <div class="truncate text-xs font-medium text-gray-800">{{ it.itemName }}</div>
                <div class="flex items-center gap-1.5 truncate text-[11px] text-gray-400">
                  <span class="font-mono">{{ it.itemCode }}</span>
                  <span v-if="supplyText(it.supplyType)">· {{ supplyText(it.supplyType) }}</span>
                  <span v-if="it.spec">· {{ it.spec }}</span>
                </div>
              </div>
            </div>
            <el-empty v-if="filteredPickerItems.length === 0" :description="t('mdm.bom.mindMap.pickerEmpty')" :image-size="56" />
          </div>

          <div class="flex items-center justify-between border-t border-gray-200 bg-white px-3 py-2">
            <span class="text-xs text-gray-500">{{ t('mdm.bom.mindMap.selectedCount', { count: pickerSelectedIds.length }) }}</span>
            <el-button
              type="primary"
              size="small"
              :icon="Check"
              :disabled="pickerSelectedIds.length === 0"
              :loading="savingNode"
              @click="batchAddItemsToTargetBom([...pickerSelectedIds])"
            >
              {{ t('mdm.bom.mindMap.addToCurrentBom') }}
            </el-button>
          </div>
        </aside>
      </div>

      <!-- 批量编辑子件弹窗 -->
      <el-dialog v-model="batchDialogVisible" :title="t('mdm.bom.mindMap.batchDialogTitle')" width="440px" append-to-body>
        <div class="space-y-3 text-sm">
          <div class="flex items-center gap-3">
            <el-checkbox v-model="batchForm.applyScrapRate" class="w-28">{{ t('mdm.bom.mindMap.scrapRateField') }}</el-checkbox>
            <el-input v-model="batchForm.scrapRate" :disabled="!batchForm.applyScrapRate" size="small" class="flex-1" />
          </div>
          <div class="flex items-center gap-3">
            <el-checkbox v-model="batchForm.applyItemRole" class="w-28">{{ t('mdm.bom.mindMap.itemRoleField') }}</el-checkbox>
            <el-select v-model="batchForm.itemRole" :disabled="!batchForm.applyItemRole" size="small" class="flex-1">
              <el-option v-for="o in BOM_ITEM_ROLE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
            </el-select>
          </div>
          <div class="flex items-center gap-3">
            <el-checkbox v-model="batchForm.applyIsKey" class="w-28">{{ t('mdm.bom.mindMap.isKeyField') }}</el-checkbox>
            <el-switch v-model="batchForm.isKey" :disabled="!batchForm.applyIsKey" />
          </div>
        </div>
        <template #footer>
          <el-button @click="batchDialogVisible = false">{{ t('mdm.common.cancel') }}</el-button>
          <el-button type="primary" :loading="savingNode" @click="confirmBatchEdit">{{ t('mdm.bom.mindMap.applyChanges') }}</el-button>
        </template>
      </el-dialog>

      <!-- 编辑单个子件弹窗 -->
      <el-dialog v-model="addItemDialogVisible" :title="t('mdm.bom.mindMap.editItemDialogTitle')" width="520px" append-to-body>
        <el-form label-width="90px" size="small">
          <el-form-item :label="t('mdm.bom.mindMap.childItemField')" required>
            <el-select v-model="addItemForm.childItemId" filterable class="w-full" @change="onAddItemChildChange">
              <el-option
                v-for="it in allItems"
                :key="it.id"
                :label="`${it.itemCode} - ${it.itemName}`"
                :value="it.id"
              />
            </el-select>
          </el-form-item>
          <div class="grid grid-cols-2 gap-x-3">
            <el-form-item :label="t('mdm.bom.mindMap.colQty')" required>
              <el-input v-model="addItemForm.qty" />
            </el-form-item>
            <el-form-item :label="t('mdm.item.unitShort')">
              <el-select v-model="addItemForm.unitId" class="w-full">
                <el-option v-for="u in allUnits" :key="u.id" :label="u.unitName" :value="u.id" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('mdm.bom.mindMap.scrapRateField')">
              <el-input v-model="addItemForm.scrapRate" />
            </el-form-item>
            <el-form-item :label="t('mdm.bom.positionNo')">
              <el-input v-model="addItemForm.positionNo" :placeholder="t('mdm.bom.mindMap.positionPlaceholder')" />
            </el-form-item>
            <el-form-item :label="t('mdm.bom.mindMap.roleField')">
              <el-select v-model="addItemForm.itemRole" class="w-full">
                <el-option v-for="o in BOM_ITEM_ROLE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('mdm.bom.mindMap.optionGroupField')">
              <el-input v-model="addItemForm.optionGroup" />
            </el-form-item>
            <el-form-item :label="t('mdm.bom.mindMap.issueWhField')">
              <el-select v-model="addItemForm.issueWhId" clearable filterable :placeholder="t('mdm.common.default')" class="w-full">
                <el-option v-for="w in allWarehouses" :key="w.id" :label="w.whName" :value="w.id" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('mdm.bom.mindMap.keyPart')">
              <el-switch v-model="addItemForm.isKey" />
            </el-form-item>
          </div>
          <el-form-item
            v-if="addItemForm.childItemId && (childBomOptionsCache[addItemForm.childItemId]?.length || 0) > 0"
            :label="t('mdm.bom.mindMap.specifyChildBomField')"
          >
            <el-select v-model="addItemForm.childBomId" clearable class="w-full" :placeholder="t('mdm.bom.mindMap.followDefaultChildBom')">
              <el-option
                v-for="cb in childBomOptionsCache[addItemForm.childItemId]"
                :key="cb.id"
                :label="`${cb.version}${cb.isDefault ? t('mdm.bom.mindMap.defaultCompact') : ''} · ${cb.bomName}`"
                :value="cb.id"
              />
            </el-select>
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="addItemDialogVisible = false">{{ t('mdm.common.cancel') }}</el-button>
          <el-button type="primary" :loading="savingNode" @click="confirmAddItemNode">{{ t('mdm.common.save') }}</el-button>
        </template>
      </el-dialog>

      <!-- 添加替代料弹窗 -->
      <el-dialog v-model="addSubDialogVisible" :title="t('mdm.bom.mindMap.addSubDialogTitle', { name: addSubTargetItemName })" width="480px" append-to-body>
        <el-form label-width="88px" size="small">
          <el-form-item :label="t('mdm.bom.mindMap.subItemField')" required>
            <el-select v-model="addSubForm.subItemId" filterable class="w-full" :placeholder="t('mdm.bom.mindMap.subItemPlaceholder')">
              <el-option
                v-for="it in allItems"
                :key="it.id"
                :label="`${it.itemCode} - ${it.itemName}`"
                :value="it.id"
              />
            </el-select>
          </el-form-item>
          <div class="grid grid-cols-2 gap-x-3">
            <el-form-item :label="t('mdm.bom.mindMap.conversionRateField')">
              <el-input v-model="addSubForm.conversionRate" />
            </el-form-item>
            <el-form-item :label="t('mdm.bom.mindMap.priorityField')">
              <el-input-number v-model="addSubForm.priority" :min="1" controls-position="right" class="w-full" />
            </el-form-item>
            <el-form-item :label="t('mdm.bom.mindMap.subTypeField')">
              <el-select v-model="addSubForm.subType" class="w-full">
                <el-option v-for="o in BOM_SUB_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('mdm.bom.mindMap.subGroupField')">
              <el-input v-model="addSubForm.groupNo" />
            </el-form-item>
          </div>
          <el-form-item :label="t('mdm.common.remark')">
            <el-input v-model="addSubForm.remark" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="addSubDialogVisible = false">{{ t('mdm.common.cancel') }}</el-button>
          <el-button type="primary" :loading="savingNode" @click="confirmAddSubNode">{{ t('mdm.bom.mindMap.confirmAdd') }}</el-button>
        </template>
      </el-dialog>

      <!-- 克隆 / 派生定制弹窗 -->
      <el-dialog
        v-model="cloneVisible"
        :title="cloneBindTarget ? t('mdm.bom.mindMap.cloneChildDialogTitle') : t('mdm.bom.mindMap.cloneBomDialogTitle')"
        width="500px"
        append-to-body
      >
        <el-alert
          v-if="cloneBindTarget"
          type="info"
          :closable="false"
          show-icon
          class="mb-3"
          :title="
            cloneBindTarget.usedByCount > 1
              ? t('mdm.bom.mindMap.cloneSharedAlert', { count: cloneBindTarget.usedByCount })
              : t('mdm.bom.mindMap.cloneExclusiveAlert')
          "
        />
        <el-form label-width="92px" size="small">
          <el-form-item :label="t('mdm.bom.mindMap.sourceBomField')">
            <span class="text-xs font-medium text-gray-700">
              {{ cloneSource?.bomCode }} · {{ cloneSource?.bomName }} ({{ cloneSource?.version }})
            </span>
          </el-form-item>
          <el-form-item :label="t('mdm.bom.mindMap.newCodeField')" required>
            <el-input v-model="cloneForm.bomCode" />
          </el-form-item>
          <el-form-item :label="t('mdm.bom.mindMap.newNameField')" required>
            <el-input v-model="cloneForm.bomName" />
          </el-form-item>
          <el-form-item :label="t('mdm.bom.typeShort')">
            <el-select v-model="cloneForm.bomType" class="w-full">
              <el-option v-for="o in BOM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('mdm.bom.editor.version')">
            <el-input v-model="cloneForm.version" />
          </el-form-item>
          <el-form-item :label="t('mdm.common.remark')">
            <el-input v-model="cloneForm.remark" type="textarea" :rows="2" />
          </el-form-item>
          <el-form-item v-if="cloneBindTarget" :label="t('mdm.bom.mindMap.afterCloneField')">
            <el-checkbox v-model="cloneNavigateAfter">{{ t('mdm.bom.mindMap.navigateAfterClone') }}</el-checkbox>
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="cloneVisible = false">{{ t('mdm.common.cancel') }}</el-button>
          <el-button type="primary" :loading="cloneLoading" @click="confirmClone">{{ t('mdm.bom.mindMap.confirmClone') }}</el-button>
        </template>
      </el-dialog>

      <!-- 外购件 / BOM 图片高清预览 Lightbox -->
      <el-dialog
        v-model="previewVisible"
        :title="previewTitle"
        width="760px"
        top="6vh"
        append-to-body
        @closed="clearPreviewUrls"
      >
        <div v-loading="previewLoading" class="flex min-h-[360px] flex-col items-center justify-center gap-3">
          <template v-if="previewImages.length > 0">
            <img
              :src="previewImages[previewIndex]?.url"
              :alt="previewImages[previewIndex]?.caption"
              class="max-h-[62vh] max-w-full rounded border border-gray-200 object-contain"
            />
            <div class="text-xs text-gray-500">
              <span v-if="previewImages[previewIndex]?.tag" class="mr-2 font-medium text-gray-700">
                [{{ previewImages[previewIndex]?.tag }}]
              </span>
              {{ previewImages[previewIndex]?.caption }}
              <span v-if="previewImages.length > 1" class="ml-2 text-gray-400">
                ({{ previewIndex + 1 }} / {{ previewImages.length }})
              </span>
            </div>
            <div v-if="previewImages.length > 1" class="flex flex-wrap justify-center gap-2 pt-1">
              <img
                v-for="(img, idx) in previewImages"
                :key="img.fileId"
                :src="img.url"
                class="h-12 w-12 cursor-pointer rounded border-2 object-cover transition"
                :class="idx === previewIndex ? 'border-indigo-500' : 'border-transparent opacity-70 hover:opacity-100'"
                @click="previewIndex = idx"
              />
            </div>
          </template>
        </div>
      </el-dialog>
    </div>
  </Teleport>
</template>

<style scoped>
/* 让 el-table 树形展开箭头、缩进占位符与节点内容严格处于同一水平线 */
:deep(.bom-tree-table .el-table__row td:first-child .cell) {
  display: flex;
  align-items: center;
  gap: 2px;
}

:deep(.bom-tree-table .el-table__expand-icon),
:deep(.bom-tree-table .el-table__placeholder),
:deep(.bom-tree-table .el-table__indent) {
  flex-shrink: 0;
}

:deep(.bom-sub-row > td) {
  background-color: #fffbeb !important;
}

:deep(.bom-sub-row > td:first-child) {
  box-shadow: inset 3px 0 0 #f59e0b;
}

:deep(.bom-drop-before > td) {
  box-shadow: inset 0 2px 0 #4f46e5 !important;
}

:deep(.bom-drop-after > td) {
  box-shadow: inset 0 -2px 0 #4f46e5 !important;
}

:deep(.bom-drop-inside > td) {
  background-color: #eef2ff !important;
  outline: 1px dashed #4f46e5;
}

.bom-mindmap-canvas {
  background-color: #f8fafc;
  background-image: radial-gradient(#cbd5e1 1px, transparent 1px);
  background-size: 18px 18px;
}
</style>
