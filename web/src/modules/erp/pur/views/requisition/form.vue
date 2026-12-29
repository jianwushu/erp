<script setup lang="ts">
/**
 * 采购申请单表单主体（新建 / 编辑 / 查看共用，风格 A+ 双卡布局）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { CopyDocument, Delete, Plus } from '@element-plus/icons-vue'
import { useAuthStore } from '@/kernel/stores/auth'
import {
  calcDocPricing,
  DocBodyCard,
  DocColumnSelector,
  DocHeaderCard,
  DocKvField,
  DocProgressCell,
  ERP_FIELD_PERMS,
  RemoteSelect,
  toRfc3339Date,
  useColumnConfig,
  useFieldPerm,
} from '@/erp-kit'
import LineChangeDrawer from '../../../components/LineChangeDrawer.vue'
import type { MdmItem } from '@/modules/erp/mdm/api'
import {
  addDaysStr,
  createRequisition,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getRequisition,
  listPurOrgOptions,
  metaOf,
  pagePurItems,
  pagePurSuppliers,
  SOURCE_CHANNEL_OPTIONS,
  submitRequisition,
  todayStr,
  toNumber,
  updateRequisition,
  type PurItemOption,
  type PurOrgDept,
  type PurOrgUser,
  type PurRequisition,
  type PurRequisitionItem,
  type PurSupplierOption,
  type PurTaxRateOption,
} from '@/modules/erp/pur/api'

interface EditableReqLine
  extends Omit<PurRequisitionItem, 'qty' | 'taxRate' | 'estPriceWithTax'> {
  _origIndex?: number
  qty: string
  taxRate: string
  estPriceWithTax: string
  changeStatus?: string
  changeCount?: number
}

type LineFilterKey = 'all' | 'pending' | 'done' | 'changed'

const props = withDefaults(
  defineProps<{
    docId?: string
    copyFromId?: string
    readonly?: boolean
  }>(),
  {
    docId: '',
    copyFromId: '',
    readonly: false,
  },
)

const emit = defineEmits<{
  (e: 'saved', doc: PurRequisition): void
  (e: 'loaded', doc: (PurRequisition & { changed?: boolean; lastChangeBillNo?: string }) | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const authStore = useAuthStore()
const { t } = useI18n()
const { canViewPurEstPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')
const lineFilter = ref<LineFilterKey>('all')

const items = ref<MdmItem[]>([])
const suppliers = ref<PurSupplierOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])
const orgUsers = ref<PurOrgUser[]>([])
const orgDepts = ref<PurOrgDept[]>([])
const refsLoaded = ref(false)
const usersLoaded = ref(false)
const usersLoading = ref(false)
const deptsLoaded = ref(false)
const deptsLoading = ref(false)
const itemCacheMap = reactive<Record<string, PurItemOption>>({})
const currentDetail = ref<(PurRequisition & { changed?: boolean; lastChangeBillNo?: string }) | null>(null)

function cacheItemOption(opt?: PurItemOption | null) {
  if (!opt?.id) return
  itemCacheMap[opt.id] = opt
}

function fetchItemPage(params: { keyword: string; page: number; pageSize: number }) {
  return pagePurItems(params).then((res) => {
    for (const it of res.list || []) cacheItemOption(it)
    return res
  })
}

function fetchSupplierPage(params: { keyword: string; page: number; pageSize: number }) {
  return pagePurSuppliers(params).then((res) => {
    for (const s of res.list || []) {
      if (!suppliers.value.some((x) => x.id === s.id)) {
        suppliers.value = [...suppliers.value, s]
      }
    }
    return res
  })
}

async function ensureUsersLoaded(visible: boolean) {
  if (!visible || usersLoaded.value || usersLoading.value) return
  usersLoading.value = true
  try {
    const orgRes = await listPurOrgOptions(['users']).catch(() => ({ users: [] as PurOrgUser[] }))
    orgUsers.value = orgRes?.users || []
    usersLoaded.value = true
  } finally {
    usersLoading.value = false
  }
}

async function ensureDeptsLoaded(visible: boolean) {
  if (!visible || deptsLoaded.value || deptsLoading.value) return
  deptsLoading.value = true
  try {
    const orgRes = await listPurOrgOptions(['depts']).catch(() => ({ depts: [] as PurOrgDept[] }))
    orgDepts.value = orgRes?.depts || []
    deptsLoaded.value = true
  } finally {
    deptsLoading.value = false
  }
}

function itemFallbackOption(row: EditableReqLine) {
  if (!row.itemId) return null
  const label = `${row.itemCode || ''} ${row.itemName || ''}${row.spec ? ` (${row.spec})` : ''}`.trim()
  return label ? { value: row.itemId, label } : null
}

function supplierFallbackOption(row: EditableReqLine) {
  const sid = row.suggestSupplierId || row.suggestedSupplierId
  if (!sid) return null
  const name = row.suggestSupplierName || supplierMap.value.get(sid)?.supplierName
  return name ? { value: sid, label: name } : null
}

const defaultTaxRate = computed(() => {
  const found = taxRates.value.find((t) => t.isDefault)
  return found ? String(found.rate) : '13'
})

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  for (const [id, it] of Object.entries(itemCacheMap)) {
    if (!m.has(id)) m.set(id, it as unknown as MdmItem)
  }
  return m
})

const supplierMap = computed(() => {
  const m = new Map<string, PurSupplierOption>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

const userMap = computed(() => {
  const m = new Map<string, PurOrgUser>()
  for (const u of orgUsers.value) m.set(u.id, u)
  return m
})

const deptMap = computed(() => {
  const m = new Map<string, PurOrgDept>()
  for (const d of orgDepts.value) m.set(d.id, d)
  return m
})

// ==================== 明细列设置（核心列锁定，次要列可配） ====================
const {
  columns: lineColumns,
  visibleKeys: lineVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetLineColumns,
} = useColumnConfig('pur_requisition_lines_v2', [
  { key: 'item', get label() { return t('pur.common.fields.item') }, get group() { return t('pur.requisition.colGroupCore') }, locked: true },
  { key: 'unit', get label() { return t('pur.common.fields.unit') }, get group() { return t('pur.requisition.colGroupCore') }, locked: true },
  { key: 'changeStatus', get label() { return t('pur.requisition.colChangeStatus') }, get group() { return t('pur.requisition.colGroupExec') }, locked: true },
  { key: 'qty', get label() { return t('pur.requisition.colQty') }, get group() { return t('pur.requisition.colGroupCore') }, locked: true },
  { key: 'estPriceWithTax', get label() { return t('pur.requisition.colEstPriceWithTax') }, get group() { return t('pur.requisition.colGroupFinance') }, locked: true, perm: ERP_FIELD_PERMS.PUR_EST_PRICE },
  { key: 'taxRate', get label() { return t('pur.priceList.colTaxRate') }, get group() { return t('pur.requisition.colGroupFinance') }, defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_EST_PRICE },
  { key: 'estAmountWithTax', get label() { return t('pur.requisition.colEstAmountWithTax') }, get group() { return t('pur.requisition.colGroupFinance') }, locked: true, perm: ERP_FIELD_PERMS.PUR_EST_PRICE },
  { key: 'progress', get label() { return t('pur.requisition.colProgress') }, get group() { return t('pur.requisition.colGroupExec') }, locked: true },
  { key: 'requiredDate', get label() { return t('pur.requisition.colRequiredDate') }, get group() { return t('pur.requisition.colGroupExec') }, defaultVisible: true },
  { key: 'suggestSupplier', get label() { return t('pur.requisition.colSuggestSupplier') }, get group() { return t('pur.requisition.colGroupExec') }, defaultVisible: true },
  { key: 'remark', get label() { return t('pur.priceChange.colLineRemark') }, get group() { return t('pur.requisition.colGroupOther') }, defaultVisible: false },
])

const form = reactive({
  id: '',
  billNo: '',
  bizDate: todayStr(),
  deptId: '',
  applicantId: '',
  requiredDate: addDaysStr(14),
  remark: '',
  items: [] as EditableReqLine[],
})

let initialSnapshot = ''
function snapshot(): string {
  return JSON.stringify(form)
}

function isDirty(): boolean {
  if (props.readonly) return false
  return snapshot() !== initialSnapshot
}

watch(
  form,
  () => {
    emit('dirtyChange', isDirty())
  },
  { deep: true },
)

const dateError = computed(() => {
  if (!form.bizDate || !form.requiredDate) return ''
  if (form.requiredDate < form.bizDate) return t('pur.requisition.dateErrorBeforeBiz')
  return ''
})

const applicantDisplay = computed(() => {
  if (currentDetail.value?.applicantName) return currentDetail.value.applicantName
  const u = userMap.value.get(form.applicantId)
  return u ? u.nickname || u.username : ''
})

const deptDisplay = computed(() => {
  if (currentDetail.value?.deptName) return currentDetail.value.deptName
  return deptMap.value.get(form.deptId)?.name || ''
})

const sourceChannelLabel = computed(
  () => metaOf(SOURCE_CHANNEL_OPTIONS, currentDetail.value?.sourceChannel || 'manual').label,
)

function onApplicantChange(uid: string) {
  const u = orgUsers.value.find((item) => item.id === uid)
  if (u?.deptId) {
    form.deptId = u.deptId
  }
}

function emptyLine(): EditableReqLine {
  return {
    itemId: '',
    itemCode: '',
    itemName: '',
    spec: '',
    unitName: '',
    qty: '1',
    taxRate: defaultTaxRate.value,
    estPriceWithTax: '0',
    requiredDate: form.requiredDate || addDaysStr(14),
    suggestSupplierId: null,
    remark: '',
  }
}

function isLinePending(line: EditableReqLine): boolean {
  if (currentDetail.value?.closed || line.closed) return false
  const qty = toNumber(line.qty)
  const linked = Math.min(toNumber(line.linkedQty), qty)
  return qty > 0 && linked < qty
}

function isLineDone(line: EditableReqLine): boolean {
  const qty = toNumber(line.qty)
  const linked = Math.min(toNumber(line.linkedQty), qty)
  return qty > 0 && linked >= qty
}

function isLineChanged(line: EditableReqLine): boolean {
  return Boolean(line.changeStatus && line.changeStatus !== 'none')
}

const lineStats = computed(() => {
  let pending = 0
  let done = 0
  let changed = 0
  for (const l of form.items) {
    if (isLinePending(l)) pending++
    if (isLineDone(l)) done++
    if (isLineChanged(l)) changed++
  }
  return { total: form.items.length, pending, done, changed }
})

const filterChips = computed(() => {
  if (lineStats.value.total <= 1) return []
  const list: Array<{ key: LineFilterKey; label: string; count: number; dotClass?: string }> = [
    { key: 'all', label: t('pur.requisition.chipAll'), count: lineStats.value.total },
  ]
  if (lineStats.value.pending > 0) {
    list.push({ key: 'pending', label: t('pur.requisition.chipPending'), count: lineStats.value.pending, dotClass: 'is-teal' })
  }
  if (lineStats.value.done > 0) {
    list.push({ key: 'done', label: t('pur.requisition.chipDone'), count: lineStats.value.done, dotClass: 'is-green' })
  }
  if (lineStats.value.changed > 0) {
    list.push({ key: 'changed', label: t('pur.requisition.chipChanged'), count: lineStats.value.changed, dotClass: 'is-amber' })
  }
  return list
})

watch(lineStats, (s) => {
  if (lineFilter.value === 'pending' && s.pending === 0) lineFilter.value = 'all'
  if (lineFilter.value === 'done' && s.done === 0) lineFilter.value = 'all'
  if (lineFilter.value === 'changed' && s.changed === 0) lineFilter.value = 'all'
})

const filteredItems = computed(() => {
  const withIdx = form.items.map((it, idx) => ({ ...it, _origIndex: idx }))
  if (lineFilter.value === 'pending') return withIdx.filter(isLinePending)
  if (lineFilter.value === 'done') return withIdx.filter(isLineDone)
  if (lineFilter.value === 'changed') return withIdx.filter(isLineChanged)
  return withIdx
})

function findOrigIndex(row: EditableReqLine): number {
  if (typeof row._origIndex === 'number') return row._origIndex
  return form.items.indexOf(row)
}

function getRealLine(row: EditableReqLine): EditableReqLine {
  const idx = findOrigIndex(row)
  return idx >= 0 && form.items[idx] ? form.items[idx] : row
}

function rowClassName({ row }: { row: EditableReqLine }): string {
  if (row.changeStatus === 'add') return 'erp-row-added'
  if (isLineChanged(row)) return 'erp-row-changed'
  return ''
}

const localPricing = computed(() => {
  try {
    return calcDocPricing({
      taxIncluded: true,
      exchangeRate: '1',
      lines: form.items.map((l) => ({
        qty: l.qty || '0',
        price: '0',
        priceWithTax: l.estPriceWithTax || '0',
        taxRate: l.taxRate || '0',
        discountRate: '0',
      })),
    })
  } catch {
    return null
  }
})

function daysEarly(lineDate?: string | null): number {
  const ld = formatDate(lineDate)
  const hd = form.requiredDate
  if (!ld || ld === '-' || !hd || ld >= hd) return 0
  const da = new Date(`${ld}T00:00:00`)
  const db = new Date(`${hd}T00:00:00`)
  if (Number.isNaN(da.getTime()) || Number.isNaN(db.getTime())) return 0
  return Math.round((db.getTime() - da.getTime()) / 86400000)
}

function lineRemainQty(line: PurRequisitionItem, headerClosed = false): number {
  if (headerClosed || line.closed) return 0
  return Math.max(0, toNumber(line.qty) - toNumber(line.linkedQty))
}

function lineProgressTip(line: EditableReqLine): string {
  const linked = formatQty(line.linkedQty)
  const ordered = formatQty(line.executedQty)
  const remain = formatQty(lineRemainQty(line, Boolean(currentDetail.value?.closed)))
  return t('pur.requisition.lineProgressTip', { linked, ordered, remain })
}

function getItemUnitOptions(itemId: string): Array<{ unitId: string; unitName: string; label: string }> {
  const it = itemMap.value.get(itemId)
  if (!it || !it.baseUnitId) return []
  const baseName = it.baseUnitName || '—'
  const opts: Array<{ unitId: string; unitName: string; label: string }> = [
    { unitId: it.baseUnitId, unitName: baseName, label: baseName },
  ]
  for (const u of it.uoms || []) {
    if (!u.unitId || u.unitId === it.baseUnitId) continue
    const uName = u.unitName || u.unitCode || '—'
    const rate = u.conversionRate ? Number(u.conversionRate) : 1
    opts.push({
      unitId: u.unitId,
      unitName: uName,
      label: rate !== 1 ? `${uName} (1=${rate}${baseName})` : uName,
    })
  }
  return opts
}

function onUnitChange(row: EditableReqLine, unitId: string) {
  const target = getRealLine(row)
  target.unitId = unitId
  const opt = getItemUnitOptions(target.itemId).find((o) => o.unitId === unitId)
  if (opt) target.unitName = opt.unitName
}

function onItemChange(row: EditableReqLine) {
  const target = getRealLine(row)
  target.itemId = row.itemId
  const it = itemMap.value.get(row.itemId)
  if (!it) return
  target.itemCode = it.itemCode
  target.itemName = it.itemName
  target.spec = it.spec
  const purDef = (it.uoms || []).find((u) => u.isPurDefault)
  if (purDef && purDef.unitId) {
    target.unitId = purDef.unitId
    target.unitName = purDef.unitName || purDef.unitCode || it.baseUnitName || ''
  } else {
    target.unitId = it.baseUnitId || ''
    target.unitName = it.baseUnitName || ''
  }
}

function addLine() {
  lineFilter.value = 'all'
  form.items.push(emptyLine())
}

function copyLine(row: EditableReqLine) {
  const idx = findOrigIndex(row)
  const src = form.items[idx]
  if (!src) return
  lineFilter.value = 'all'
  form.items.splice(idx + 1, 0, {
    ...src,
    id: undefined,
    linkedQty: '0',
    executedQty: '0',
    changeStatus: undefined,
    changeBillNo: undefined,
    changeCount: 0,
    closed: false,
  })
  ElMessage.success(t('pur.requisition.lineCopiedMsg', { row: idx + 1 }))
}

function removeLine(row: EditableReqLine) {
  const idx = findOrigIndex(row)
  if (idx < 0) return
  form.items.splice(idx, 1)
}

function changeTypeLabel(type?: string): string {
  if (type === 'add') return t('pur.requisition.changeTypeAdd')
  if (type === 'cancel') return t('pur.requisition.changeTypeCancel')
  if (type === 'modify') return t('pur.requisition.changeTypeModify')
  return t('pur.requisition.changeTypeOriginal')
}

function changeBadgeClass(t?: string): string {
  if (t === 'add') return 'is-partial'
  if (t === 'cancel') return 'is-danger'
  return 'is-warning'
}

const lineChangeVisible = ref(false)
const lineChangeLineId = ref('')
const lineChangeLabel = ref('')

function openLineChange(line: EditableReqLine) {
  if (!line.id) return
  const info = itemMap.value.get(line.itemId)
  lineChangeLineId.value = line.id
  lineChangeLabel.value = info ? `${info.itemCode} ${info.itemName}` : ''
  lineChangeVisible.value = true
}

function resetForm() {
  currentDetail.value = null
  activeTab.value = 'items'
  lineFilter.value = 'all'
  const defaultUid = authStore.user?.id || ''
  const defaultUser = orgUsers.value.find((u) => u.id === defaultUid)
  Object.assign(form, {
    id: '',
    billNo: '',
    bizDate: todayStr(),
    deptId: authStore.user?.deptId || defaultUser?.deptId || '',
    applicantId: defaultUid,
    requiredDate: addDaysStr(14),
    remark: '',
    items: [emptyLine()],
  })
}

async function loadOptions() {
  if (refsLoaded.value) return
  const orgRes = await listPurOrgOptions(['taxRates']).catch(() => ({
    taxRates: [] as PurTaxRateOption[],
  }))
  taxRates.value = orgRes?.taxRates || []
  refsLoaded.value = true
}

async function loadDoc() {
  loading.value = true
  emit('loading', true)
  try {
    if (props.docId) {
      const detail = await getRequisition(props.docId)
      currentDetail.value = detail as PurRequisition & { changed?: boolean; lastChangeBillNo?: string }
      const rawLines = detail.items || []
      Object.assign(form, {
        id: detail.id,
        billNo: detail.billNo,
        bizDate:
          formatDate(detail.billDate || detail.bizDate) === '-'
            ? todayStr()
            : formatDate(detail.billDate || detail.bizDate),
        deptId: detail.deptId || '',
        applicantId: detail.applicantId || '',
        requiredDate: detail.requiredDate ? formatDate(detail.requiredDate) : '',
        remark: detail.remark || '',
        items: rawLines.map((l) => {
          const it = itemMap.value.get(l.itemId)
          return {
            ...l,
            itemCode: l.itemCode || it?.itemCode || '',
            itemName: l.itemName || it?.itemName || '',
            spec: l.spec || it?.spec || '',
            unitName: l.unitName || it?.baseUnitName || '',
            qty: String(l.qty ?? '1'),
            taxRate: String(l.taxRate ?? defaultTaxRate.value),
            estPriceWithTax: String(l.estPriceWithTax ?? l.estPrice ?? '0'),
            requiredDate: l.requiredDate ? formatDate(l.requiredDate) : null,
            suggestSupplierId: l.suggestedSupplierId || l.suggestSupplierId || null,
            suggestSupplierName: (l as { suggestedSupplierName?: string }).suggestedSupplierName || l.suggestSupplierName || '',
            remark: l.remark || '',
          }
        }),
      })
      if (!form.items.length && !props.readonly) form.items.push(emptyLine())
      emit('loaded', currentDetail.value)
    } else if (props.copyFromId) {
      const detail = await getRequisition(props.copyFromId)
      currentDetail.value = null
      const rawLines = detail.items || []
      Object.assign(form, {
        id: '',
        billNo: '',
        bizDate: todayStr(),
        deptId: detail.deptId || '',
        applicantId: detail.applicantId || '',
        requiredDate: detail.requiredDate ? formatDate(detail.requiredDate) : '',
        remark: detail.remark || '',
        items: rawLines.map((l) => {
          const it = itemMap.value.get(l.itemId)
          return {
            ...l,
            id: undefined,
            itemCode: l.itemCode || it?.itemCode || '',
            itemName: l.itemName || it?.itemName || '',
            spec: l.spec || it?.spec || '',
            unitName: l.unitName || it?.baseUnitName || '',
            qty: String(l.qty ?? '1'),
            taxRate: String(l.taxRate ?? defaultTaxRate.value),
            estPriceWithTax: String(l.estPriceWithTax ?? l.estPrice ?? '0'),
            requiredDate: l.requiredDate ? formatDate(l.requiredDate) : null,
            suggestSupplierId: l.suggestedSupplierId || l.suggestSupplierId || null,
            suggestSupplierName: (l as { suggestedSupplierName?: string }).suggestedSupplierName || l.suggestSupplierName || '',
            remark: l.remark || '',
          }
        }),
      })
      if (!form.items.length) form.items.push(emptyLine())
      emit('loaded', null)
    } else {
      resetForm()
      emit('loaded', null)
    }
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function save(): Promise<PurRequisition | null> {
  if (dateError.value) {
    ElMessage.warning(dateError.value)
    return null
  }
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning(t('pur.requisition.itemsRequired'))
    return null
  }
  saving.value = true
  try {
    const payload = {
      billDate: toRfc3339Date(form.bizDate) || toRfc3339Date(todayStr())!,
      deptId: form.deptId || null,
      applicantId: form.applicantId || null,
      requiredDate: toRfc3339Date(form.requiredDate),
      taxIncluded: true,
      remark: form.remark,
      items: validItems.map((l, idx) => ({
        lineNo: idx + 1,
        itemId: l.itemId,
        unitId: l.unitId || itemMap.value.get(l.itemId)?.baseUnitId || undefined,
        qty: String(l.qty),
        estPriceWithTax: l.estPriceWithTax || '0',
        taxRate: l.taxRate || '0',
        requiredDate: toRfc3339Date(l.requiredDate || form.requiredDate),
        suggestedSupplierId: l.suggestSupplierId || null,
        remark: l.remark || '',
      })),
    }
    let saved: PurRequisition
    if (props.docId) {
      saved = await updateRequisition(props.docId, payload)
      ElMessage.success(t('pur.requisition.updatedSuccess'))
    } else {
      saved = await createRequisition(payload)
      ElMessage.success(t('pur.requisition.createdSuccess'))
    }
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    return saved
  } finally {
    saving.value = false
  }
}

async function handleSave(): Promise<boolean> {
  const saved = await save()
  if (!saved) return false
  emit('saved', saved)
  return true
}

async function handleSubmit(): Promise<boolean> {
  if (dateError.value) {
    ElMessage.warning(dateError.value)
    return false
  }
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning(t('pur.requisition.itemsRequired'))
    return false
  }
  const targetNo = currentDetail.value?.billNo || t('pur.requisition.newDocFallback')
  await ElMessageBox.confirm(
    t('pur.requisition.submitConfirm', { billNo: targetNo }),
    t('pur.common.messages.submitConfirmTitle'),
    { type: 'warning' },
  )
  const saved = await save()
  if (!saved) return false
  const res = await submitRequisition(saved.id)
  ElMessage.success(t(res.docStatus === 'pending' ? 'pur.common.messages.submitPending' : 'pur.common.messages.submitAutoApproved'))
  emit('saved', saved)
  return true
}

function setActiveTab(tab: string) {
  activeTab.value = tab
}

let masterReady = false
onMounted(async () => {
  if (props.readonly && props.docId) {
    masterReady = true
    await loadDoc()
    return
  }
  const refsPromise = loadOptions()
  masterReady = true
  if (props.docId || props.copyFromId) {
    await Promise.all([refsPromise, loadDoc()])
  } else {
    await refsPromise
    await loadDoc()
  }
})

watch(
  () => [props.docId, props.copyFromId] as const,
  () => {
    if (!masterReady) return
    if (!props.readonly) void loadOptions()
    void loadDoc()
  },
)

watch(
  () => props.readonly,
  (ro) => {
    if (!ro) {
      activeTab.value = 'items'
      void loadOptions()
    }
  },
)

defineExpose({
  handleSave,
  handleSubmit,
  isDirty,
  reload: loadDoc,
  setActiveTab,
  pendingRowCount: computed(() => lineStats.value.pending),
})
</script>

<template>
  <div v-loading="loading" class="space-y-3.5">
    <!-- ==================== 卡 1：表头卡片 ==================== -->
    <DocHeaderCard
      :closed="Boolean(currentDetail?.closed)"
      :close-reason="currentDetail?.closeReason"
      :audit-doc="currentDetail"
      :show-progress="Boolean(currentDetail)"
      :progress-label="t('pur.requisition.headerProgressLabel')"
      :progress-current="Number(currentDetail?.linkedQty || 0)"
      :progress-total="Number(currentDetail?.totalQty || 0)"
      :progress-done-text="t('pur.requisition.headerProgressDone')"
    >
      <DocKvField :label="t('pur.requisition.colApplicantName')" required :readonly="readonly" :value="applicantDisplay">
        <el-select
          v-model="form.applicantId"
          filterable
          clearable
          size="small"
          :loading="usersLoading"
          :placeholder="t('pur.requisition.selectApplicantPlaceholder')"
          style="width: 100%"
          @visible-change="ensureUsersLoaded"
          @change="onApplicantChange"
        >
          <el-option
            v-if="form.applicantId && (currentDetail?.applicantId === form.applicantId ? currentDetail?.applicantName : authStore.user?.nickname) && !orgUsers.some((u) => u.id === form.applicantId)"
            :key="`fb-app-${form.applicantId}`"
            :label="(currentDetail?.applicantId === form.applicantId ? currentDetail?.applicantName : authStore.user?.nickname) || form.applicantId"
            :value="form.applicantId"
          />
          <el-option
            v-for="u in orgUsers"
            :key="u.id"
            :label="`${u.nickname || u.username}${u.deptName ? ' (' + u.deptName + ')' : ''}`"
            :value="u.id"
          />
        </el-select>
      </DocKvField>

      <DocKvField :label="t('pur.requisition.colDeptName')" required :readonly="readonly" :value="deptDisplay">
        <el-select
          v-model="form.deptId"
          filterable
          clearable
          size="small"
          :loading="deptsLoading"
          :placeholder="t('pur.requisition.selectDeptPlaceholder')"
          style="width: 100%"
          @visible-change="ensureDeptsLoaded"
        >
          <el-option
            v-if="form.deptId && currentDetail?.deptId === form.deptId && currentDetail?.deptName && !orgDepts.some((d) => d.id === form.deptId)"
            :key="`fb-dept-${form.deptId}`"
            :label="currentDetail.deptName"
            :value="form.deptId"
          />
          <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
        </el-select>
      </DocKvField>

      <DocKvField :label="t('pur.requisition.colBillDate')" required num :readonly="readonly" :value="form.bizDate">
        <el-date-picker
          v-model="form.bizDate"
          type="date"
          size="small"
          value-format="YYYY-MM-DD"
          style="width: 100%"
        />
      </DocKvField>

      <DocKvField
        :label="t('pur.requisition.defaultRequiredDate')"
        :hint="t('pur.requisition.defaultRequiredDateHint')"
        num
        :readonly="readonly"
        :value="form.requiredDate"
        :error="dateError"
      >
        <el-date-picker
          v-model="form.requiredDate"
          type="date"
          size="small"
          value-format="YYYY-MM-DD"
          style="width: 100%"
        />
      </DocKvField>

      <DocKvField
        :label="t('pur.requisition.docSourceLabel')"
        :readonly="readonly"
        locked
        :value="sourceChannelLabel"
      />

      <DocKvField
        :label="t('pur.requisition.purposeRemarkLabel')"
        :span="3"
        multiline
        :readonly="readonly"
        :value="form.remark"
      >
        <el-input
          v-model="form.remark"
          type="textarea"
          size="small"
          :autosize="{ minRows: 1, maxRows: 4 }"
          :placeholder="t('pur.requisition.purposeRemarkPlaceholder')"
        />
      </DocKvField>
    </DocHeaderCard>

    <!-- ==================== 卡 2：明细与关联页签卡片 ==================== -->
    <DocBodyCard
      v-model="activeTab"
      :items-label="t('pur.requisition.itemsCardTitle')"
      :items-count="form.items.length"
      bill-type="pur_requisition"
      :bill-id="currentDetail?.id || ''"
      :bill-no="currentDetail?.billNo || ''"
      :readonly="readonly"
    >
      <template #toolbar>
        <div class="erp-filter-chips">
          <button
            v-for="c in filterChips"
            :key="c.key"
            type="button"
            class="erp-chip"
            :class="{ 'is-active': lineFilter === c.key }"
            @click="lineFilter = c.key"
          >
            <i v-if="c.dotClass" class="erp-chip-dot" :class="c.dotClass" />
            <span>{{ c.label }}</span>
            <b>{{ c.count }}</b>
          </button>
        </div>

        <div class="ml-auto flex items-center gap-2">
          <el-button v-if="!readonly" size="small" class="!border-dashed" :icon="Plus" @click="addLine">
            {{ t('pur.requisition.addDetailLineBtn') }}
          </el-button>
          <DocColumnSelector
            v-model="lineVisibleKeys"
            :columns="lineColumns"
            compact
            :locked-note="t('pur.requisition.lockedColsNote')"
            @reset="resetLineColumns"
          />
        </div>
      </template>

      <el-table
        :data="filteredItems"
        class="erp-bill-table"
        :max-height="520"
        :row-class-name="rowClassName"
        size="small"
        style="width: 100%"
      >
        <el-table-column label="#" width="46" fixed="left" align="center">
          <template #default="{ row }">
            <span class="font-mono text-xs text-slate-500">{{ findOrigIndex(row) + 1 }}</span>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.common.fields.item')" min-width="240" fixed="left">
          <template #default="{ row }">
            <RemoteSelect
              v-if="!readonly"
              v-model="getRealLine(row).itemId"
              :fetcher="fetchItemPage"
              :page-size="10"
              :label-formatter="(it: PurItemOption) => `${it.itemCode} ${it.itemName}${it.spec ? ' (' + it.spec + ')' : ''}`"
              :fallback-option="itemFallbackOption(row)"
              :placeholder="t('pur.priceList.selectItemPlaceholder')"
              size="small"
              class="erp-cell-select w-full"
              @change="(val, opt) => { if (opt) cacheItemOption(opt as PurItemOption); row.itemId = String(val || ''); onItemChange(row) }"
            />
            <div v-else class="min-w-0 py-0.5">
              <div class="font-mono text-xs font-semibold leading-snug text-slate-900">
                {{ row.itemCode || itemMap.get(row.itemId)?.itemCode || '—' }}
              </div>
              <div
                class="mt-0.5 line-clamp-2 text-xs leading-snug text-slate-500"
                :title="`${row.itemName || ''}${row.spec ? ' · ' + row.spec : ''}`"
              >
                {{ row.itemName || itemMap.get(row.itemId)?.itemName || '—' }}
                <span v-if="row.spec || itemMap.get(row.itemId)?.spec">
                  · {{ row.spec || itemMap.get(row.itemId)?.spec }}
                </span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.common.fields.unit')" width="110" align="center">
          <template #default="{ row }">
            <el-select
              v-if="!readonly && getItemUnitOptions(row.itemId).length > 1"
              :model-value="getRealLine(row).unitId || itemMap.get(row.itemId)?.baseUnitId"
              size="small"
              class="erp-cell-select w-full"
              @change="(val: string) => onUnitChange(row, val)"
            >
              <el-option
                v-for="u in getItemUnitOptions(row.itemId)"
                :key="u.unitId"
                :label="u.label"
                :value="u.unitId"
              />
            </el-select>
            <span v-else class="text-slate-500">{{ row.unitName || itemMap.get(row.itemId)?.baseUnitName || '—' }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="readonly" :label="t('pur.requisition.colChangeStatus')" width="96" align="center">
          <template #default="{ row }">
            <button
              v-if="isLineChanged(row)"
              type="button"
              class="erp-status-badge cursor-pointer"
              :class="changeBadgeClass(row.changeStatus)"
              :title="t('pur.requisition.viewLineChangeTitle')"
              @click="openLineChange(row)"
            >
              <i class="dot" />{{ changeTypeLabel(row.changeStatus) }}
              <span v-if="(row.changeCount || 0) > 1">({{ row.changeCount }})</span>
            </button>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.requisition.colQty')" width="104" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonly"
              v-model="getRealLine(row).qty"
              size="small"
              class="erp-cell-input is-num"
            />
            <strong v-else class="erp-num font-semibold text-slate-900">{{ formatQty(row.qty) }}</strong>
          </template>
        </el-table-column>

        <el-table-column
          v-if="canViewPurEstPrice"
          :label="t('pur.requisition.colEstPriceWithTax')"
          width="116"
          align="right"
        >
          <template #default="{ row }">
            <el-input
              v-if="!readonly"
              v-model="getRealLine(row).estPriceWithTax"
              size="small"
              class="erp-cell-input is-num"
            />
            <span v-else class="erp-num text-slate-800">
              {{ formatPrice(localPricing?.lines[findOrigIndex(row)]?.priceWithTax ?? row.estPriceWithTax) }}
            </span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurEstPrice && isColVisible('taxRate')" :label="t('pur.priceList.colTaxRate')" width="76" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonly"
              v-model="getRealLine(row).taxRate"
              size="small"
              class="erp-cell-input is-num"
            />
            <span v-else class="erp-num text-slate-500">{{ row.taxRate }}%</span>
          </template>
        </el-table-column>

        <el-table-column
          v-if="canViewPurEstPrice"
          :label="t('pur.requisition.colEstAmountWithTax')"
          width="128"
          align="right"
        >
          <template #default="{ row }">
            <strong class="erp-num font-semibold text-slate-900">
              {{ formatMoney(localPricing?.lines[findOrigIndex(row)]?.amountWithTax ?? row.estAmountWithTax ?? 0) }}
            </strong>
          </template>
        </el-table-column>

        <el-table-column v-if="readonly || Boolean(currentDetail)" :label="t('pur.requisition.colProgress')" width="172">
          <template #default="{ row }">
            <DocProgressCell
              :current="row.linkedQty"
              :total="row.qty"
              :done-text="t('pur.requisition.progressDoneText')"
              :remain-prefix="t('pur.requisition.progressRemainPrefix')"
              :tooltip="lineProgressTip(row)"
            />
          </template>
        </el-table-column>

        <el-table-column v-if="isColVisible('requiredDate')" :label="t('pur.requisition.colRequiredDate')" width="132">
          <template #default="{ row }">
            <el-date-picker
              v-if="!readonly"
              v-model="getRealLine(row).requiredDate"
              type="date"
              value-format="YYYY-MM-DD"
              size="small"
              class="erp-cell-input"
              style="width: 118px"
            />
            <div v-else class="inline-flex items-center whitespace-nowrap">
              <span class="erp-num">{{ formatDate(row.requiredDate) }}</span>
              <el-tooltip
                v-if="daysEarly(row.requiredDate) > 0"
                :content="t('pur.requisition.earlyDaysTooltip', { date: form.requiredDate, days: daysEarly(row.requiredDate) })"
                placement="top"
              >
                <i class="ml-1.5 inline-block h-1.5 w-1.5 rounded-full bg-amber-600" />
              </el-tooltip>
            </div>
          </template>
        </el-table-column>

        <el-table-column v-if="isColVisible('suggestSupplier')" :label="t('pur.requisition.colSuggestSupplier')" min-width="150">
          <template #default="{ row }">
            <RemoteSelect
              v-if="!readonly"
              :model-value="getRealLine(row).suggestSupplierId || ''"
              :fetcher="fetchSupplierPage"
              :page-size="10"
              :label-formatter="(s: PurSupplierOption) => `${s.supplierCode} ${s.supplierName}`"
              :fallback-option="supplierFallbackOption(row)"
              :placeholder="t('pur.requisition.unspecifiedPlaceholder')"
              clearable
              size="small"
              class="erp-cell-select w-full"
              @update:model-value="(val) => { getRealLine(row).suggestSupplierId = val || null }"
              @change="(_val, opt) => { getRealLine(row).suggestSupplierName = (opt as PurSupplierOption | null)?.supplierName || '' }"
            />
            <span v-else class="text-slate-800">
              {{
                row.suggestSupplierName ||
                (row.suggestSupplierId ? supplierMap.get(row.suggestSupplierId)?.supplierName : '') ||
                '—'
              }}
            </span>
          </template>
        </el-table-column>

        <el-table-column v-if="isColVisible('remark')" :label="t('pur.priceChange.colLineRemark')" min-width="120">
          <template #default="{ row }">
            <el-input
              v-if="!readonly"
              v-model="getRealLine(row).remark"
              size="small"
              :placeholder="t('pur.common.fields.remark')"
              class="erp-cell-input"
            />
            <span v-else class="text-slate-600">{{ row.remark || '—' }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="!readonly" :label="t('pur.common.fields.operation')" width="76" align="center" fixed="right">
          <template #default="{ row }">
            <div class="inline-flex items-center gap-0.5">
              <el-button
                link
                size="small"
                :icon="CopyDocument"
                :title="t('pur.requisition.copyRowTitle')"
                class="!text-slate-500 hover:!text-slate-900"
                @click="copyLine(row)"
              />
              <el-button
                link
                size="small"
                :icon="Delete"
                :title="t('pur.requisition.deleteRowTitle')"
                :disabled="form.items.length <= 1"
                class="!text-slate-500 hover:!text-red-600"
                @click="removeLine(row)"
              />
            </div>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>{{ t('pur.requisition.footerTotalPrefix') }} <strong class="font-semibold text-slate-900">{{ lineStats.total }}</strong> {{ t('pur.requisition.footerTotalSuffix') }}</span>
        <template v-if="lineFilter !== 'all'">
          <span class="text-slate-300">·</span>
          <span>{{ t('pur.requisition.footerFilteredNote', { count: filteredItems.length }) }}</span>
        </template>
      </template>

      <template v-if="canViewPurEstPrice && localPricing" #footer-right>
        <span class="erp-summary-item">
          {{ t('pur.common.fields.amount') }}<strong>¥{{ formatMoney(localPricing.amount) }}</strong>
        </span>
        <span class="erp-summary-item">
          {{ t('pur.common.fields.taxAmount') }}<strong>¥{{ formatMoney(localPricing.taxAmount) }}</strong>
        </span>
        <span class="erp-summary-item is-total">
          {{ t('pur.requisition.colEstAmountWithTax') }}<strong>¥{{ formatMoney(localPricing.amountWithTax) }}</strong>
        </span>
      </template>
    </DocBodyCard>

    <LineChangeDrawer
      v-model="lineChangeVisible"
      src-type="pur_requisition"
      :src-line-id="lineChangeLineId"
      :item-label="lineChangeLabel"
    />
  </div>
</template>
