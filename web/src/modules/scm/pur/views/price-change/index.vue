<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DOC_STATUS_OPTIONS,
  PRICE_SCOPE_OPTIONS,
  PRICE_TYPE_OPTIONS,
  createPriceChange,
  deletePriceChange,
  formatDate,
  formatDateTime,
  formatPrice,
  formatQty,
  getPriceChange,
  getPriceList,
  listPriceChanges,
  listPriceLists,
  metaOf,
  submitPriceChange,
  todayStr,
  toNumber,
  updatePriceChange,
  type PurPriceChange,
  type PurPriceChangeItem,
  type PurPriceList,
} from '../../api'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  DocFormDrawer,
  DocTraceDrawer,
  ListPageLayout,
  roundPrice,
  toDecimal,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
  type DocBadgeItem,
  type DocSourceRef,
  type DocTotalItem,
  buildUnifiedStatusOptions,
  unifiedStatusMeta,
} from '@/erp-kit'

interface EditableChangeLine {
  uid: string
  selected: boolean
  changeType: 'modify' | 'add' | 'cancel'
  priceListItemId: string
  itemId: string
  itemCode: string
  itemName: string
  spec: string
  unitId: string
  unitName: string
  minQty: string
  oldPrice: string
  newPrice: string
  oldTaxRate: string
  newTaxRate: string
  oldPriceWithTax: string
  newPriceWithTax: string
  oldLeadTimeDays: number
  newLeadTimeDays: number
  remark: string
}

const route = useRoute()
const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const rows = ref<PurPriceChange[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

const PRICE_CHANGE_STATUS_OPTIONS = buildUnifiedStatusOptions(
  { done: '已生效' },
  ['draft', 'pending', 'rejected', 'done', 'voided'],
)

const query = reactive({
  priceListId: '',
  priceListBillNo: '',
  scope: '',
  status: '',
})

const traceVisible = ref(false)
const traceBillId = ref('')
const traceBillNo = ref('')

function openTrace(row: PurPriceChange) {
  traceBillId.value = row.id
  traceBillNo.value = row.billNo
  traceVisible.value = true
}

const items = ref<MdmItem[]>([])
const approvedPriceLists = ref<PurPriceList[]>([])

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const drawerVisible = ref(false)
const drawerLoading = ref(false)
const readonlyMode = ref(false)
const editingId = ref('')
const currentDetail = ref<PurPriceChange | null>(null)
const selectedPriceList = ref<PurPriceList | null>(null)
const onlySelected = ref(false)

let uidCounter = 0
function nextUid(): string {
  uidCounter += 1
  return `pc_line_${uidCounter}`
}

const drawerMode = computed<'create' | 'edit' | 'view'>(() => {
  if (readonlyMode.value) return 'view'
  return editingId.value ? 'edit' : 'create'
})

const form = reactive({
  billNo: '',
  priceListId: '',
  priceListBillNo: '',
  priceListName: '',
  scope: 'supplier',
  supplierName: '',
  priceType: 'purchase',
  currencyCode: 'CNY',
  taxIncluded: true,
  billDate: todayStr(),
  changeReason: '',
  remark: '',
  items: [] as EditableChangeLine[],
})

const displayLines = computed(() => {
  if (readonlyMode.value || !onlySelected.value) return form.items
  return form.items.filter((l) => l.selected)
})

const selectedCount = computed(() => form.items.filter((l) => l.selected).length)

const headerBadges = computed<DocBadgeItem[]>(() => {
  const badges: DocBadgeItem[] = []
  const sc = currentDetail.value?.scope || form.scope
  if (sc) {
    badges.push({
      label: metaOf(PRICE_SCOPE_OPTIONS, sc).label,
      type: sc === 'general' ? 'success' : 'primary',
      effect: 'plain',
    })
  }
  const pt = currentDetail.value?.priceType || form.priceType
  if (pt) {
    badges.push({
      label: metaOf(PRICE_TYPE_OPTIONS, pt).label,
      type: metaOf(PRICE_TYPE_OPTIONS, pt).tagType || 'info',
      effect: 'light',
    })
  }
  if (currentDetail.value?.changeSeq) {
    badges.push({
      label: `第 ${currentDetail.value.changeSeq} 次变更`,
      type: 'warning',
      effect: 'light',
    })
  }
  return badges
})

const sourceRef = computed<DocSourceRef | null>(() => {
  const plId = currentDetail.value?.priceListId || form.priceListId
  const plBillNo = currentDetail.value?.priceListBillNo || form.priceListBillNo
  if (!plId || !plBillNo) return null
  return {
    label: '源价目表',
    billNo: plBillNo,
    onClick: () => router.push({ path: '/pur/price-list', query: { id: plId } }),
  }
})

const totalBarItems = computed<DocTotalItem[]>(() => {
  const active = readonlyMode.value ? form.items : form.items.filter((l) => l.selected)
  const modCnt = active.filter((l) => l.changeType === 'modify').length
  const addCnt = active.filter((l) => l.changeType === 'add').length
  const cancelCnt = active.filter((l) => l.changeType === 'cancel').length
  return [
    { label: '调价行数', value: modCnt, highlight: modCnt > 0 },
    { label: '新增行数', value: addCnt, highlight: addCnt > 0 },
    { label: '停用行数', value: cancelCnt, muted: cancelCnt === 0 },
  ]
})

function recalcNewPrice(line: EditableChangeLine, fromTaxIncluded: boolean) {
  line.selected = true
  const tr = toDecimal(line.newTaxRate || '0')
  const factor = toDecimal(1).add(tr.div(100))
  if (fromTaxIncluded) {
    const pwt = roundPrice(toDecimal(line.newPriceWithTax || '0'))
    line.newPriceWithTax = pwt.toString()
    line.newPrice = roundPrice(pwt.div(factor)).toString()
  } else {
    const p = roundPrice(toDecimal(line.newPrice || '0'))
    line.newPrice = p.toString()
    line.newPriceWithTax = roundPrice(p.mul(factor)).toString()
  }
}

function refPriceText(itemId: string): string {
  const it = itemMap.value.get(itemId)
  if (!it || it.refPurPrice === null || it.refPurPrice === undefined || it.refPurPrice === '') {
    return '-'
  }
  return formatPrice(it.refPurPrice)
}

function typeLabel(t: string): string {
  if (t === 'add') return '新增'
  if (t === 'cancel') return '停用'
  return '调价'
}

function typeTag(t: string): 'success' | 'danger' | 'warning' {
  if (t === 'add') return 'success'
  if (t === 'cancel') return 'danger'
  return 'warning'
}

function onChangeTypeSwitch(line: EditableChangeLine) {
  line.selected = true
  if (line.changeType === 'cancel') {
    line.newPrice = line.oldPrice
    line.newPriceWithTax = line.oldPriceWithTax
    line.newTaxRate = line.oldTaxRate
    line.newLeadTimeDays = line.oldLeadTimeDays
  }
}

function onAddLineItemChange(line: EditableChangeLine) {
  line.selected = true
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.itemCode = it.itemCode
  line.itemName = it.itemName
  line.spec = it.spec || ''
  line.unitId = it.baseUnitId || ''
  line.unitName = it.baseUnitName || ''
  if (!line.newLeadTimeDays && it.leadTimeDays) {
    line.newLeadTimeDays = it.leadTimeDays
  }
}

function addNewPriceLine() {
  if (!form.priceListId) {
    ElMessage.warning('请先选择需要变更的源价目表')
    return
  }
  form.items.push({
    uid: nextUid(),
    selected: true,
    changeType: 'add',
    priceListItemId: '',
    itemId: '',
    itemCode: '',
    itemName: '',
    spec: '',
    unitId: '',
    unitName: '',
    minQty: '1',
    oldPrice: '0',
    newPrice: '0',
    oldTaxRate: '13',
    newTaxRate: '13',
    oldPriceWithTax: '0',
    newPriceWithTax: '0',
    oldLeadTimeDays: 7,
    newLeadTimeDays: 7,
    remark: '',
  })
}

async function loadMaster() {
  const [itemRes, plRes] = await Promise.all([
    listItems({ pageSize: 500 }),
    listPriceLists({ docStatus: 'approved', pageSize: 200 }),
  ])
  items.value = unwrapList(itemRes)
  approvedPriceLists.value = (plRes.list || []).filter((p) => !p.closed)
}

async function load() {
  loading.value = true
  try {
    const res = await listPriceChanges({
      priceListId: query.priceListId || undefined,
      priceListBillNo: query.priceListBillNo || undefined,
      scope: query.scope || undefined,
      status: query.status || undefined,
      page: page.value,
      pageSize: pageSize.value,
    })
    rows.value = res.list || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

function resetQuery() {
  query.priceListId = ''
  query.priceListBillNo = ''
  query.scope = ''
  query.status = ''
  page.value = 1
  load()
}

function resetForm() {
  editingId.value = ''
  currentDetail.value = null
  selectedPriceList.value = null
  onlySelected.value = false
  form.billNo = ''
  form.priceListId = ''
  form.priceListBillNo = ''
  form.priceListName = ''
  form.scope = 'supplier'
  form.supplierName = ''
  form.priceType = 'purchase'
  form.currencyCode = 'CNY'
  form.taxIncluded = true
  form.billDate = todayStr()
  form.changeReason = ''
  form.remark = ''
  form.items = []
}

function toEditableFromExistingItem(it: PurPriceChangeItem): EditableChangeLine {
  const itemMeta = itemMap.value.get(it.itemId)
  return {
    uid: nextUid(),
    selected: true,
    changeType: (it.changeType as 'modify' | 'add' | 'cancel') || 'modify',
    priceListItemId: it.priceListItemId || '',
    itemId: it.itemId,
    itemCode: it.itemCode || itemMeta?.itemCode || '',
    itemName: it.itemName || itemMeta?.itemName || '',
    spec: it.spec || itemMeta?.spec || '',
    unitId: it.unitId || itemMeta?.baseUnitId || '',
    unitName: it.unitName || itemMeta?.baseUnitName || '',
    minQty: String(it.minQty ?? '1'),
    oldPrice: it.oldPrice !== null && it.oldPrice !== undefined ? String(it.oldPrice) : '0',
    newPrice: it.newPrice !== null && it.newPrice !== undefined ? String(it.newPrice) : '0',
    oldTaxRate: String(it.oldTaxRate ?? '0'),
    newTaxRate: String(it.newTaxRate ?? '0'),
    oldPriceWithTax:
      it.oldPriceWithTax !== null && it.oldPriceWithTax !== undefined ? String(it.oldPriceWithTax) : '0',
    newPriceWithTax:
      it.newPriceWithTax !== null && it.newPriceWithTax !== undefined ? String(it.newPriceWithTax) : '0',
    oldLeadTimeDays: it.oldLeadTimeDays ?? 0,
    newLeadTimeDays: it.newLeadTimeDays ?? 0,
    remark: it.remark || '',
  }
}

async function onSelectPriceList(plId: string, existingChanges?: PurPriceChangeItem[]) {
  form.priceListId = plId
  if (!plId) {
    selectedPriceList.value = null
    form.items = []
    return
  }
  const pl = await getPriceList(plId)
  selectedPriceList.value = pl
  form.priceListBillNo = pl.billNo
  form.priceListName = pl.name || ''
  form.scope = pl.scope || 'supplier'
  form.supplierName = pl.scope === 'general' ? '全供应商通用' : pl.supplierName || ''
  form.priceType = pl.priceType || 'purchase'
  form.currencyCode = pl.currencyCode || 'CNY'
  form.taxIncluded = Boolean(pl.taxIncluded)

  const existingByLineId = new Map<string, PurPriceChangeItem>()
  const addedItems: PurPriceChangeItem[] = []
  for (const ch of existingChanges || []) {
    if (ch.changeType === 'add' || !ch.priceListItemId) {
      addedItems.push(ch)
    } else {
      existingByLineId.set(ch.priceListItemId, ch)
    }
  }

  const plLines = (pl.items || []).filter((it) => !it.closed)
  const merged: EditableChangeLine[] = plLines.map((it) => {
    const itMeta = itemMap.value.get(it.itemId)
    const savedCh = it.id ? existingByLineId.get(it.id) : undefined
    if (savedCh) {
      return toEditableFromExistingItem(savedCh)
    }
    const p = it.price !== null && it.price !== undefined ? String(it.price) : '0'
    const pwt = it.priceWithTax !== null && it.priceWithTax !== undefined ? String(it.priceWithTax) : '0'
    const tr = String(it.taxRate ?? '13')
    const lt = it.leadTimeDays ?? 7
    return {
      uid: nextUid(),
      selected: false,
      changeType: 'modify',
      priceListItemId: it.id || '',
      itemId: it.itemId,
      itemCode: it.itemCode || itMeta?.itemCode || '',
      itemName: it.itemName || itMeta?.itemName || '',
      spec: it.spec || itMeta?.spec || '',
      unitId: it.unitId || itMeta?.baseUnitId || '',
      unitName: it.unitName || itMeta?.baseUnitName || '',
      minQty: String(it.minQty ?? '1'),
      oldPrice: p,
      newPrice: p,
      oldTaxRate: tr,
      newTaxRate: tr,
      oldPriceWithTax: pwt,
      newPriceWithTax: pwt,
      oldLeadTimeDays: lt,
      newLeadTimeDays: lt,
      remark: '',
    }
  })
  for (const ad of addedItems) {
    merged.push(toEditableFromExistingItem(ad))
  }
  form.items = merged
}

async function openCreate(preselectPriceListId = '') {
  resetForm()
  readonlyMode.value = false
  drawerVisible.value = true
  if (preselectPriceListId) {
    drawerLoading.value = true
    try {
      await onSelectPriceList(preselectPriceListId)
    } finally {
      drawerLoading.value = false
    }
  }
}

function applyDetailView(d: PurPriceChange) {
  currentDetail.value = d
  editingId.value = d.id
  form.billNo = d.billNo
  form.priceListId = d.priceListId
  form.priceListBillNo = d.priceListBillNo
  form.priceListName = d.priceListName || ''
  form.scope = d.scope || 'supplier'
  form.supplierName = d.scope === 'general' ? '全供应商通用' : d.supplierName || ''
  form.priceType = d.priceType || 'purchase'
  form.currencyCode = d.currencyCode || 'CNY'
  form.taxIncluded = Boolean(d.taxIncluded)
  form.billDate = formatDate(d.billDate) === '-' ? todayStr() : formatDate(d.billDate)
  form.changeReason = d.changeReason || ''
  form.remark = d.remark || ''
  form.items = (d.items || []).map(toEditableFromExistingItem)
}

async function openDetailById(id: string, editAfterLoad = false) {
  drawerVisible.value = true
  drawerLoading.value = true
  readonlyMode.value = !editAfterLoad
  onlySelected.value = false
  try {
    const d = await getPriceChange(id)
    if (editAfterLoad) {
      applyDetailView(d)
      await onSelectPriceList(d.priceListId, d.items || [])
    } else {
      applyDetailView(d)
    }
  } finally {
    drawerLoading.value = false
  }
}

function openDetail(row: PurPriceChange, editAfterLoad = false) {
  void openDetailById(row.id, editAfterLoad)
}

async function switchToEdit() {
  if (!currentDetail.value) return
  await openDetailById(currentDetail.value.id, true)
}

async function handleSave() {
  if (!form.priceListId) {
    ElMessage.warning('请选择需要调整的已审核价目表')
    return
  }
  if (!form.changeReason.trim()) {
    ElMessage.warning('请填写调价/变更原因')
    return
  }
  const chosen = form.items.filter((l) => l.selected)
  if (!chosen.length) {
    ElMessage.warning('请至少勾选或修改一条变更明细')
    return
  }
  for (let i = 0; i < chosen.length; i++) {
    const l = chosen[i]
    if (!l.itemId) {
      ElMessage.warning(`第 ${i + 1} 条选中变更行请选择物料`)
      return
    }
    if (toNumber(l.minQty) <= 0) {
      ElMessage.warning(`第 ${i + 1} 条起订量必须大于 0`)
      return
    }
    if (l.changeType !== 'cancel' && toNumber(l.newPrice) <= 0 && toNumber(l.newPriceWithTax) <= 0) {
      ElMessage.warning(`第 ${i + 1} 条请填写有效调整后单价`)
      return
    }
  }

  saving.value = true
  try {
    const payload = {
      priceListId: form.priceListId,
      billDate: form.billDate ? `${form.billDate}T00:00:00Z` : undefined,
      changeReason: form.changeReason.trim(),
      remark: form.remark.trim(),
      items: chosen.map((l) => ({
        changeType: l.changeType,
        priceListItemId: l.changeType === 'add' ? null : l.priceListItemId || null,
        itemId: l.itemId,
        unitId: l.unitId || itemMap.value.get(l.itemId)?.baseUnitId || '',
        minQty: l.minQty || '1',
        newPrice: l.newPrice || '0',
        newPriceWithTax: l.newPriceWithTax || '0',
        newTaxRate: l.newTaxRate || '0',
        newLeadTimeDays: Number(l.newLeadTimeDays || 0),
        remark: l.remark.trim(),
      })),
    }

    const saved = editingId.value
      ? await updatePriceChange(editingId.value, payload)
      : await createPriceChange(payload)
    ElMessage.success(editingId.value ? '变更单更新成功' : '变更单创建成功')
    applyDetailView(saved)
    readonlyMode.value = true
    await load()
  } finally {
    saving.value = false
  }
}

async function handleSubmit(row: PurPriceChange) {
  await ElMessageBox.confirm(`确认提交价目变更单「${row.billNo}」进入审批？`, '提交审批', {
    type: 'info',
  })
  const updated = await submitPriceChange(row.id)
  ElMessage.success('已提交审批')
  if (drawerVisible.value && currentDetail.value?.id === row.id) {
    applyDetailView(updated)
  }
  await load()
}

async function handleDelete(row: PurPriceChange) {
  await ElMessageBox.confirm(`确认删除价目变更单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deletePriceChange(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentDetail.value?.id === row.id) {
    drawerVisible.value = false
  }
  await load()
}

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', label: '变更单号', locked: true },
  { key: 'priceList', label: '源价目表' },
  { key: 'scopeSupplier', label: '范围 / 供应商' },
  { key: 'priceType', label: '价格类型' },
  { key: 'billDate', label: '变更日期' },
  { key: 'changeReason', label: '调价原因' },
  { key: 'itemCount', label: '行数' },
  { key: 'docStatus', label: '状态' },
  { key: 'approvedAt', label: '生效时间' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.price_change.list', listColumnDefs)

type RowActionKey = 'edit' | 'submit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurPriceChange): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  const editable = row.docStatus === 'draft' || row.docStatus === 'rejected'
  if (editable && hasPerm('pur:price_change:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (editable && hasPerm('pur:price_change:submit')) {
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  candidates.push({ key: 'trace', label: '单据追溯', type: 'info' })
  if (editable && hasPerm('pur:price_change:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit']
  const primaryIdx = candidates.findIndex((item) => primaryOrder.includes(item.key))
  const primary = primaryIdx >= 0 ? candidates.splice(primaryIdx, 1)[0] : null

  if (candidates.length === 1) {
    return { primary, inlineExtra: candidates[0], more: [] }
  }
  return { primary, inlineExtra: null, more: candidates }
}

const rowActionMap = computed(() => {
  const map = new Map<string, ReturnType<typeof getRowActionLayout>>()
  for (const r of rows.value) {
    map.set(r.id, getRowActionLayout(r))
  }
  return map
})

function rowActionsOf(row: PurPriceChange) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurPriceChange, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetail(row, true)
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: PurPriceChange, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

onMounted(async () => {
  if (typeof route.query.billNo === 'string' && route.query.billNo) {
    query.priceListBillNo = route.query.billNo
  }
  await Promise.all([loadMaster(), load()])
  if (typeof route.query.priceListId === 'string' && route.query.priceListId) {
    await openCreate(route.query.priceListId)
  } else if (typeof route.query.id === 'string' && route.query.id) {
    await openDetailById(route.query.id)
  }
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
      <el-form :inline="true" :model="query" @submit.prevent="load">
        <el-form-item label="主价目表">
          <el-select
            v-model="query.priceListId"
            filterable
            clearable
            placeholder="全部主价目表"
            style="width: 220px"
            @change="load"
          >
            <el-option
              v-for="pl in approvedPriceLists"
              :key="pl.id"
              :label="`${pl.billNo} ${pl.name || pl.supplierName || ''}`"
              :value="pl.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="单号">
          <el-input
            v-model="query.priceListBillNo"
            clearable
            placeholder="变更单号 / 原价目表编号"
            style="width: 210px"
            @keyup.enter="load"
            @clear="load"
          />
        </el-form-item>
        <el-form-item label="价目范围">
          <el-select v-model="query.scope" clearable placeholder="全部" style="width: 135px" @change="load">
            <el-option
              v-for="opt in PRICE_SCOPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 115px" @change="load">
            <el-option
              v-for="opt in PRICE_CHANGE_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="load">查询</el-button>
          <el-button :icon="Refresh" @click="resetQuery">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:price_change:add'" type="primary" :icon="Plus" @click="openCreate()">
        新增价目变更单
      </el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="变更单号" width="185" fixed="left">
        <template #default="{ row }">
          <div class="flex items-center gap-1">
            <el-link type="primary" underline="never" @click="openDetail(row)">{{ row.billNo }}</el-link>
            <el-tag size="small" type="warning" effect="plain">第{{ row.changeSeq }}次</el-tag>
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('priceList')" label="源价目表" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">
          <div>
            <el-link
              type="primary"
              underline="never"
              @click="router.push({ path: '/pur/price-list', query: { id: row.priceListId } })"
            >
              {{ row.priceListBillNo }}
            </el-link>
          </div>
          <div v-if="row.priceListName" class="text-xs text-gray-400">{{ row.priceListName }}</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('scopeSupplier')" label="范围 / 供应商" min-width="190" show-overflow-tooltip>
        <template #default="{ row }">
          <div class="flex items-center gap-1.5">
            <el-tag :type="row.scope === 'general' ? 'success' : 'primary'" size="small" effect="plain">
              {{ metaOf(PRICE_SCOPE_OPTIONS, row.scope).label }}
            </el-tag>
            <span v-if="row.scope === 'general'" class="text-emerald-700">全供应商通用</span>
            <span v-else>{{ row.supplierName || '-' }}</span>
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('priceType')" label="价格类型" width="85" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(PRICE_TYPE_OPTIONS, row.priceType).tagType" size="small">
            {{ metaOf(PRICE_TYPE_OPTIONS, row.priceType).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="变更日期" width="105" align="center">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeReason')" prop="changeReason" label="调价原因" min-width="180" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('itemCount')" prop="itemCount" label="行数" width="65" align="center" />
      <el-table-column v-if="isListColVisible('docStatus')" label="状态" width="90" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('approvedAt')" label="生效时间" width="155">
        <template #default="{ row }">{{ formatDateTime(row.approvedAt) }}</template>
      </el-table-column>
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row)">详情</el-button>
            <el-button
              v-if="rowActionsOf(row).primary"
              link
              :type="rowActionsOf(row).primary!.type"
              @click="triggerRowAction(row, rowActionsOf(row).primary!.key)"
            >
              {{ rowActionsOf(row).primary!.label }}
            </el-button>
            <el-button
              v-if="rowActionsOf(row).inlineExtra"
              link
              :type="rowActionsOf(row).inlineExtra!.type"
              @click="triggerRowAction(row, rowActionsOf(row).inlineExtra!.key)"
            >
              {{ rowActionsOf(row).inlineExtra!.label }}
            </el-button>
            <el-dropdown
              v-if="rowActionsOf(row).more.length"
              trigger="click"
              @command="handleMoreCommand(row, $event)"
            >
              <el-button link type="primary">
                更多<el-icon class="el-icon--right"><ArrowDown /></el-icon>
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item
                    v-for="act in rowActionsOf(row).more"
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
    <!-- 6 段式价目变更单抽屉 -->
    <DocFormDrawer
      v-model="drawerVisible"
      title="采购价目变更单"
      :mode="drawerMode"
      :loading="drawerLoading"
      bill-type="pur_price_change"
      :bill-id="currentDetail?.id || ''"
      :bill-no="form.billNo"
      :doc-status="currentDetail?.docStatus || ''"
      :badges="headerBadges"
      :source-ref="sourceRef"
      detail-tab-label="调价分录"
      :totals="totalBarItems"
      :audit-doc="currentDetail"
      :show-trace-tab="true"
      size="90%"
    >
      <template #toolbar>
        <template v-if="!readonlyMode">
          <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        </template>
        <template v-else-if="currentDetail">
          <el-button
            v-if="currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected'"
            v-perm="'pur:price_change:edit'"
            size="small"
            type="primary"
            plain
            @click="switchToEdit"
          >
            编辑
          </el-button>
          <el-button
            v-if="currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected'"
            v-perm="'pur:price_change:submit'"
            size="small"
            type="primary"
            @click="handleSubmit(currentDetail)"
          >
            提交审批
          </el-button>
          <el-button
            v-if="currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected'"
            v-perm="'pur:price_change:remove'"
            size="small"
            type="danger"
            plain
            @click="handleDelete(currentDetail)"
          >
            删除
          </el-button>
        </template>
      </template>

      <template #header>
        <el-alert
          v-if="!readonlyMode"
          type="info"
          :closable="false"
          class="mb-3"
          title="局部调价：从已审核且未截止的价目表中选择需要调整或停用的物料行，也可补充新增物料阶梯价；审核生效后直接更新原价目表对应分录（不支持反审核）。"
        />
        <el-form :model="form" label-width="84px" size="small" :disabled="readonlyMode">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-3">
            <el-form-item label="源价目表" required>
              <el-select
                v-if="!readonlyMode"
                v-model="form.priceListId"
                filterable
                :disabled="Boolean(editingId)"
                placeholder="选择已审核价目表"
                style="width: 100%"
                @change="(v: string) => onSelectPriceList(v)"
              >
                <el-option
                  v-for="pl in approvedPriceLists"
                  :key="pl.id"
                  :label="`${pl.billNo} | ${pl.scope === 'general' ? '通用' : pl.supplierName || ''} | ${pl.name || ''}`"
                  :value="pl.id"
                />
              </el-select>
              <el-input v-else :model-value="`${form.priceListBillNo} ${form.priceListName}`" disabled />
            </el-form-item>
            <el-form-item label="范围/供应商">
              <el-input
                :model-value="canViewPurPrice ? `${metaOf(PRICE_SCOPE_OPTIONS, form.scope).label} / ${form.supplierName || '-'} / ${form.currencyCode} (${form.taxIncluded ? '含税' : '未税'})` : `${metaOf(PRICE_SCOPE_OPTIONS, form.scope).label} / ${form.supplierName || '-'}`"
                disabled
              />
            </el-form-item>
            <el-form-item label="变更日期" required>
              <el-date-picker
                v-model="form.billDate"
                type="date"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
            <el-form-item label="变更原因" required class="md:col-span-2">
              <el-input v-model="form.changeReason" placeholder="如：原材料上涨调价 / 新增阶梯报价 / 停用旧物料报价" />
            </el-form-item>
            <el-form-item label="备注">
              <el-input v-model="form.remark" placeholder="可选补充说明" />
            </el-form-item>
          </div>
        </el-form>
      </template>

      <template #detail-toolbar>
        <div class="flex flex-wrap items-center gap-3">
          <template v-if="!readonlyMode">
            <el-button type="primary" plain size="small" @click="addNewPriceLine">
              + 新增物料/阶梯报价
            </el-button>
            <el-checkbox v-model="onlySelected">仅显示已选中调整行 ({{ selectedCount }})</el-checkbox>
          </template>
          <span class="text-xs text-gray-500">
            修改目标行的调整后单价/税率/交期或切换为「停用」时将自动勾选该行
          </span>
        </div>
      </template>

      <el-table :data="displayLines" border stripe size="small">
        <el-table-column v-if="!readonlyMode" label="选" width="46" align="center">
          <template #default="{ row }">
            <el-checkbox v-model="row.selected" />
          </template>
        </el-table-column>
        <el-table-column label="变更类型" width="105" align="center">
          <template #default="{ row }">
            <el-select
              v-if="!readonlyMode && row.changeType !== 'add'"
              v-model="row.changeType"
              size="small"
              @change="onChangeTypeSwitch(row)"
            >
              <el-option label="调价" value="modify" />
              <el-option label="停用" value="cancel" />
            </el-select>
            <el-tag v-else :type="typeTag(row.changeType)" size="small">{{ typeLabel(row.changeType) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="物料" min-width="220">
          <template #default="{ row }">
            <el-select
              v-if="!readonlyMode && row.changeType === 'add'"
              v-model="row.itemId"
              filterable
              placeholder="选择物料"
              style="width: 100%"
              @change="onAddLineItemChange(row)"
            >
              <el-option
                v-for="it in items"
                :key="it.id"
                :label="`${it.itemCode} ${it.itemName}${it.spec ? ' (' + it.spec + ')' : ''}`"
                :value="it.id"
              />
            </el-select>
            <div v-else>
              <span class="font-medium">{{ row.itemCode }} {{ row.itemName }}</span>
              <span v-if="row.spec" class="ml-1 text-xs text-gray-400">({{ row.spec }})</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="单位" width="65" align="center">
          <template #default="{ row }">{{ row.unitName || '-' }}</template>
        </el-table-column>
        <el-table-column label="起订量" width="90" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode && row.changeType === 'add'"
              v-model="row.minQty"
              size="small"
              @change="row.selected = true"
            />
            <span v-else class="tabular-nums">{{ formatQty(row.minQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="参考采购价(未税)" width="120" align="right">
          <template #default="{ row }">
            <span class="font-mono text-gray-400">{{ refPriceText(row.itemId) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="原未税单价" width="105" align="right">
          <template #default="{ row }">
            <span class="font-mono text-gray-400">
              {{ row.changeType === 'add' ? '-' : formatPrice(row.oldPrice) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="新未税单价" width="115" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode && !form.taxIncluded"
              v-model="row.newPrice"
              size="small"
              :disabled="row.changeType === 'cancel'"
              @change="recalcNewPrice(row, false)"
            />
            <span v-else class="font-mono text-gray-600">
              {{ row.changeType === 'cancel' ? '-' : formatPrice(row.newPrice) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="税率%" width="80" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.newTaxRate"
              size="small"
              :disabled="row.changeType === 'cancel'"
              @change="recalcNewPrice(row, form.taxIncluded)"
            />
            <span v-else class="tabular-nums">{{ row.newTaxRate }}%</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="原含税单价" width="105" align="right">
          <template #default="{ row }">
            <span class="font-mono text-gray-400">
              {{ row.changeType === 'add' ? '-' : formatPrice(row.oldPriceWithTax) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="新含税单价" width="115" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode && form.taxIncluded"
              v-model="row.newPriceWithTax"
              size="small"
              :disabled="row.changeType === 'cancel'"
              @change="recalcNewPrice(row, true)"
            />
            <span v-else class="font-mono font-medium text-blue-600">
              {{ row.changeType === 'cancel' ? '-' : formatPrice(row.newPriceWithTax) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="交期(原→新)" width="115" align="center">
          <template #default="{ row }">
            <el-input-number
              v-if="!readonlyMode"
              v-model="row.newLeadTimeDays"
              :min="0"
              :controls="false"
              size="small"
              :disabled="row.changeType === 'cancel'"
              style="width: 72px"
              @change="row.selected = true"
            />
            <span v-else class="tabular-nums">
              {{ row.changeType === 'add' ? `${row.newLeadTimeDays}天` : `${row.oldLeadTimeDays} → ${row.newLeadTimeDays}天` }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="行备注" min-width="120">
          <template #default="{ row }">
            <el-input v-if="!readonlyMode" v-model="row.remark" size="small" @change="row.selected = true" />
            <span v-else>{{ row.remark || '-' }}</span>
          </template>
        </el-table-column>
      </el-table>
    </DocFormDrawer>
    <DocTraceDrawer
      v-model="traceVisible"
      bill-type="pur_price_change"
      :bill-id="traceBillId"
      :bill-no="traceBillNo"
    />
    </template>
  </ListPageLayout>
</template>
