<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useAuthStore } from '@/kernel/stores/auth'
import { useTable } from '@/kernel/composables/useTable'
import {
  calcDocPricing,
  DocColumnSelector,
  DocFormDrawer,
  DocTraceDrawer,
  ListPageLayout,
  toRfc3339Date,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
  type DocTabItem,
  type DocTotalItem,
} from '@/erp-kit'
import LineChangeDrawer from '../../components/LineChangeDrawer.vue'
import { useBillNoQuery } from '../../../components/useBillNoQuery'
import {
  listItems,
  listSuppliers,
  listTaxRates,
  unwrapList,
  type MdmItem,
  type MdmSupplier,
  type MdmTaxRate,
} from '@/modules/mdm/api'
import {
  addDaysStr,
  auditRequisition,
  closeRequisition,
  createRequisition,
  deleteRequisition,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatDateTime,
  formatMoney,
  formatPrice,
  formatQty,
  getRequisition,
  listPurOrgOptions,
  listRequisitions,
  lookupBestPrice,
  metaOf,
  PRICE_SOURCE_OPTIONS,
  pushRequisitionToOrder,
  REQUISITION_STAGE_OPTIONS,
  SOURCE_CHANNEL_OPTIONS,
  submitRequisition,
  todayStr,
  toNumber,
  unauditRequisition,
  updateRequisition,
  type PurOrgDept,
  type PurOrgUser,
  type PurRequisition,
  type PurRequisitionItem,
} from '../../api'

const router = useRouter()
const authStore = useAuthStore()
const { canViewPurPrice } = useFieldPerm()

const items = ref<MdmItem[]>([])
const suppliers = ref<MdmSupplier[]>([])
const taxRates = ref<MdmTaxRate[]>([])
const orgUsers = ref<PurOrgUser[]>([])
const orgDepts = ref<PurOrgDept[]>([])

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const supplierMap = computed(() => {
  const m = new Map<string, MdmSupplier>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

const defaultTaxRate = computed(() => {
  const found = taxRates.value.find((t) => t.isDefault)
  return found ? String(found.rate) : '13'
})

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  PurRequisition,
  {
    billNo: string
    deptId: string
    applicantKeyword: string
    docStatus: string
    execStage: string
    closed: boolean | ''
  }
>(listRequisitions, {
  billNo: '',
  deptId: '',
  applicantKeyword: '',
  docStatus: '',
  execStage: '',
  closed: '',
})

// ==================== 明细列筛选配置 ====================

const {
  columns: lineColumns,
  presets: linePresets,
  visibleKeys: lineVisibleKeys,
  activePresetKey: lineActivePreset,
  isVisible: isColVisible,
  applyPreset: applyLinePreset,
  resetColumns: resetLineColumns,
} = useColumnConfig(
  'pur_requisition_lines',
  [
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'unit', label: '单位', group: '核心字段', defaultVisible: true },
    { key: 'changeStatus', label: '变更状态', group: '执行与流转', defaultVisible: true },
    { key: 'qty', label: '需求数量', group: '核心字段', locked: true },
    { key: 'progress', label: '已转单/已入库/可下推', group: '执行与流转', defaultVisible: true },
    { key: 'requiredDate', label: '需求日期', group: '执行与流转', defaultVisible: true },
    { key: 'suggestSupplier', label: '意向供应商', group: '执行与流转', defaultVisible: true },
    { key: 'estPrice', label: '预估未税价', group: '价税预估', defaultVisible: true },
    { key: 'taxRate', label: '税率(%)', group: '价税预估', defaultVisible: true },
    { key: 'estPriceWithTax', label: '预估含税价', group: '价税预估', defaultVisible: true },
    { key: 'estAmountWithTax', label: '预估含税额', group: '价税预估', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'unit', 'qty', 'progress', 'estAmountWithTax'] },
    {
      key: 'pricing',
      label: '价税预估',
      keys: ['item', 'unit', 'qty', 'estPrice', 'taxRate', 'estPriceWithTax', 'estAmountWithTax'],
    },
    {
      key: 'exec',
      label: '执行进度',
      keys: ['item', 'unit', 'changeStatus', 'qty', 'progress', 'requiredDate', 'suggestSupplier', 'remark'],
    },
  ],
)

// ==================== 6 段式抽屉状态 ====================

const drawerVisible = ref(false)
const drawerLoading = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const readonlyMode = ref(false)

interface EditableReqLine extends PurRequisitionItem {
  qty: string
  estPrice: string
  taxRate: string
  estPriceWithTax: string
  estAmount: string
  estTaxAmount: string
  estAmountWithTax: string
  priceSource?: string
  changeStatus?: string
  changeCount?: number
}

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

function onApplicantChange(uid: string) {
  const u = orgUsers.value.find((item) => item.id === uid)
  if (u?.deptId) {
    form.deptId = u.deptId
  }
}

const headerTabs: DocTabItem[] = [
  { name: 'extra', label: '来源与备注说明' },
]

const drawerMode = computed<'create' | 'edit' | 'view'>(() => {
  if (readonlyMode.value) return 'view'
  return isEdit.value ? 'edit' : 'create'
})

function emptyLine(): EditableReqLine {
  return {
    itemId: '',
    itemCode: '',
    itemName: '',
    spec: '',
    unitName: '',
    qty: '1',
    requiredDate: form.requiredDate || addDaysStr(14),
    suggestSupplierId: null,
    estPrice: '0',
    taxRate: defaultTaxRate.value,
    estPriceWithTax: '0',
    estAmount: '0',
    estTaxAmount: '0',
    estAmountWithTax: '0',
    remark: '',
  }
}

const docTotals = computed(() =>
  calcDocPricing({
    taxIncluded: false,
    lines: form.items.map((l) => ({
      qty: l.qty || '0',
      price: l.estPrice || '0',
      taxRate: l.taxRate || '0',
    })),
  }),
)

const totalQty = computed(() =>
  form.items.reduce((acc, l) => acc + toNumber(l.qty), 0),
)

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '需求总量', value: formatQty(totalQty.value) },
  ]
  if (canViewPurPrice.value) {
    arr.push(
      { label: '预估未税额', value: `¥${formatMoney(docTotals.value.amount)}` },
      { label: '预估税额', value: `¥${formatMoney(docTotals.value.taxAmount)}`, muted: true },
      { label: '预估含税总额', value: `¥${formatMoney(docTotals.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
})

function lineRemainQty(line: PurRequisitionItem): number {
  if (line.closed) return 0
  return Math.max(0, toNumber(line.qty) - toNumber(line.linkedQty))
}

function recalcLine(line: EditableReqLine, byTaxIncluded = false) {
  const res = calcDocPricing({
    taxIncluded: byTaxIncluded,
    lines: [
      {
        qty: line.qty || '0',
        price: line.estPrice || '0',
        priceWithTax: line.estPriceWithTax || '0',
        taxRate: line.taxRate || '0',
      },
    ],
  })
  const calc = res.lines[0]
  if (calc) {
    line.estPrice = calc.price
    line.estPriceWithTax = calc.priceWithTax
    line.estAmount = calc.amount
    line.estTaxAmount = calc.taxAmount
    line.estAmountWithTax = calc.amountWithTax
  }
}

async function fillReqLineBestPrice(line: EditableReqLine, force = false) {
  if (!line.itemId) return
  if (!force && Number(line.estPrice || 0) !== 0 && Number(line.estPriceWithTax || 0) !== 0) {
    return
  }
  const targetItemId = line.itemId
  const targetSupplierId = line.suggestSupplierId || ''
  try {
    const res = await lookupBestPrice({
      supplierId: targetSupplierId || undefined,
      itemId: targetItemId,
      qty: line.qty || '1',
      billDate: form.bizDate ? `${form.bizDate}T00:00:00Z` : undefined,
    })
    if (line.itemId !== targetItemId || (line.suggestSupplierId || '') !== targetSupplierId) return
    if (res.matched && (res.price !== null || res.priceWithTax !== null)) {
      line.estPrice = res.price !== null && res.price !== undefined ? String(res.price) : '0'
      line.taxRate = String(res.taxRate ?? line.taxRate ?? '0')
      line.estPriceWithTax =
        res.priceWithTax !== null && res.priceWithTax !== undefined ? String(res.priceWithTax) : '0'
      line.priceSource = res.priceSource || ''
      recalcLine(line, false)
    } else if (force) {
      line.priceSource = ''
    }
  } catch {
    // 查价失败时不从基础资料参考价带入
  }
}

function onSuggestSupplierChange(line: EditableReqLine) {
  if (
    (Number(line.estPrice || 0) === 0 && Number(line.estPriceWithTax || 0) === 0) ||
    line.priceSource === 'price_list' ||
    line.priceSource === 'general_price_list' ||
    line.priceSource === 'last_po'
  ) {
    void fillReqLineBestPrice(line, true)
  }
}

function onItemChange(line: EditableReqLine) {
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.itemCode = it.itemCode
  line.itemName = it.itemName
  line.spec = it.spec
  line.unitName = it.baseUnitName || ''
  line.priceSource = ''
  recalcLine(line, false)
  void fillReqLineBestPrice(line, true)
}

function addLine() {
  form.items.push(emptyLine())
}

function removeLine(idx: number) {
  form.items.splice(idx, 1)
}

const currentDetail = ref<(PurRequisition & { changed?: boolean; lastChangeBillNo?: string }) | null>(null)

const stageMeta = computed(() => {
  if (!currentDetail.value) return { label: '', tagType: 'info' as const }
  const m = metaOf(REQUISITION_STAGE_OPTIONS, currentDetail.value.execStage || 'pending_order')
  return { label: `进度：${m.label}`, tagType: m.tagType || ('info' as const) }
})

/** 仍有剩余可下推量且未关闭的已审核申请单允许下推采购订单。 */
function canPushRequisition(req?: PurRequisition | null): boolean {
  return Boolean(req && req.docStatus === 'approved' && !req.closed && toNumber(req.remainQty) > 0)
}

/** 尚未全部到货且未关闭的已审核申请单允许手工关闭。 */
function canCloseRequisition(req?: PurRequisition | null): boolean {
  return Boolean(req && req.docStatus === 'approved' && !req.closed && req.execStage !== 'received')
}

function openCreate() {
  isEdit.value = false
  readonlyMode.value = false
  currentDetail.value = null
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
  drawerVisible.value = true
}

async function openDetail(row: PurRequisition, readonly: boolean) {
  isEdit.value = true
  readonlyMode.value = readonly
  drawerVisible.value = true
  drawerLoading.value = true
  try {
    const detail = await getRequisition(row.id)
    currentDetail.value = detail as any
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
        const line: EditableReqLine = {
          ...l,
          itemCode: l.itemCode || it?.itemCode || '',
          itemName: l.itemName || it?.itemName || '',
          spec: l.spec || it?.spec || '',
          unitName: l.unitName || it?.baseUnitName || '',
          qty: String(l.qty ?? '1'),
          requiredDate: l.requiredDate ? formatDate(l.requiredDate) : null,
          suggestSupplierId: l.suggestedSupplierId || l.suggestSupplierId || null,
          estPrice: l.estPrice !== null && l.estPrice !== undefined ? String(l.estPrice) : '0',
          taxRate: String(l.taxRate ?? defaultTaxRate.value),
          estPriceWithTax:
            l.estPriceWithTax !== null && l.estPriceWithTax !== undefined
              ? String(l.estPriceWithTax)
              : '0',
          estAmount: l.estAmount !== null && l.estAmount !== undefined ? String(l.estAmount) : '0',
          estTaxAmount:
            l.estTaxAmount !== null && l.estTaxAmount !== undefined ? String(l.estTaxAmount) : '0',
          estAmountWithTax:
            l.estAmountWithTax !== null && l.estAmountWithTax !== undefined
              ? String(l.estAmountWithTax)
              : '0',
          remark: l.remark || '',
        }
        if (toNumber(line.estAmountWithTax) === 0 && toNumber(line.estPrice) > 0) {
          recalcLine(line, false)
        }
        return line
      }),
    })
    if (!form.items.length && !readonly) form.items.push(emptyLine())
  } finally {
    drawerLoading.value = false
  }
}

async function reloadCurrentIfOpen(id: string) {
  if (drawerVisible.value && currentDetail.value?.id === id) {
    await openDetail(currentDetail.value, true)
  }
}

async function handleSave() {
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning('请至少录入一条有效的物料与需求数量')
    return
  }
  saving.value = true
  try {
    const payload = {
      billDate: toRfc3339Date(form.bizDate) || toRfc3339Date(todayStr())!,
      deptId: form.deptId || null,
      applicantId: form.applicantId || null,
      requiredDate: toRfc3339Date(form.requiredDate),
      remark: form.remark,
      items: validItems.map((l, idx) => ({
        lineNo: idx + 1,
        itemId: l.itemId,
        unitId: l.unitId || itemMap.value.get(l.itemId)?.baseUnitId || undefined,
        qty: String(l.qty),
        requiredDate: toRfc3339Date(l.requiredDate || form.requiredDate),
        suggestedSupplierId: l.suggestSupplierId || null,
        estPrice: String(l.estPrice || '0'),
        taxRate: String(l.taxRate || '0'),
        estPriceWithTax: String(l.estPriceWithTax || '0'),
        remark: l.remark || '',
      })),
    }
    if (isEdit.value) {
      await updateRequisition(form.id, payload)
      ElMessage.success('采购申请单已更新')
    } else {
      await createRequisition(payload)
      ElMessage.success('采购申请单已创建')
    }
    drawerVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleSubmit(row: PurRequisition) {
  await ElMessageBox.confirm(
    `确认提交采购申请单「${row.billNo}」审批？提交后将按审批流规则流转给对应审批人。`,
    '提交审批',
    { type: 'warning' },
  )
  const res = await submitRequisition(row.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  await load()
  await reloadCurrentIfOpen(row.id)
}

async function handleAudit(row: PurRequisition) {
  await ElMessageBox.confirm(`确认直接审核采购申请单「${row.billNo}」？`, '审核确认', {
    type: 'warning',
  })
  await auditRequisition(row.id)
  ElMessage.success('审核成功')
  await load()
  await reloadCurrentIfOpen(row.id)
}

async function handleUnaudit(row: PurRequisition) {
  await ElMessageBox.confirm(`确认反审核采购申请单「${row.billNo}」？`, '反审核确认', {
    type: 'warning',
  })
  await unauditRequisition(row.id)
  ElMessage.success('反审核成功')
  await load()
  await reloadCurrentIfOpen(row.id)
}

async function handleClose(row: PurRequisition) {
  const { value } = await ElMessageBox.prompt(
    `确认关闭采购申请单「${row.billNo}」？关闭后将不可再下推询价或订单。`,
    '关闭确认',
    {
      inputPlaceholder: '请输入关闭原因（可选）',
      confirmButtonText: '确认关闭',
      cancelButtonText: '取消',
      type: 'warning',
    },
  )
  await closeRequisition(row.id, { reason: value || '' })
  ElMessage.success('采购申请单已关闭')
  await load()
  await reloadCurrentIfOpen(row.id)
}

async function handleDelete(row: PurRequisition) {
  await ElMessageBox.confirm(`确认删除草稿采购申请单「${row.billNo}」？`, '删除确认', {
    type: 'warning',
  })
  await deleteRequisition(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentDetail.value?.id === row.id) {
    drawerVisible.value = false
  }
  await load()
}

// ==================== 一键下推采购订单 ====================

const pushVisible = ref(false)
const pushing = ref(false)
const pushTargetRow = ref<PurRequisition | null>(null)
const pushForm = reactive({
  supplierId: '',
  expectedDate: addDaysStr(7),
  remark: '',
})

function openPushOrder(row: PurRequisition) {
  pushTargetRow.value = row
  pushForm.supplierId = suppliers.value[0]?.id || ''
  pushForm.expectedDate = addDaysStr(7)
  pushForm.remark = `由采购申请 ${row.billNo} 下推生成`
  pushVisible.value = true
}

async function handlePushOrder() {
  if (!pushTargetRow.value) return
  if (!pushForm.supplierId) {
    ElMessage.warning('请选择供应商')
    return
  }
  pushing.value = true
  try {
    const po = await pushRequisitionToOrder(pushTargetRow.value.id, {
      supplierId: pushForm.supplierId,
      expectedDate: toRfc3339Date(pushForm.expectedDate),
      remark: pushForm.remark,
    })
    pushVisible.value = false
    await load()
    await reloadCurrentIfOpen(pushTargetRow.value.id)
    try {
      await ElMessageBox.confirm(
        `已生成采购订单「${po?.billNo || ''}」，是否立即前往采购订单页面？`,
        '下推成功',
        { confirmButtonText: '前往采购订单', cancelButtonText: '留在当前页', type: 'success' },
      )
      router.push({ path: '/pur/order', query: po?.billNo ? { billNo: po.billNo } : undefined })
    } catch {
      // 用户选择留在当前页
    }
  } finally {
    pushing.value = false
  }
}

// ==================== 追溯与行级变更状态 ====================

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurRequisition) {
  traceBillId.value = row.id
  traceVisible.value = true
}

function changeTypeLabel(t?: string): string {
  if (t === 'add') return '新增'
  if (t === 'cancel') return '取消'
  if (t === 'modify') return '变更'
  return '原始'
}

function changeTypeTag(t?: string): 'success' | 'warning' | 'danger' | 'info' {
  if (t === 'add') return 'success'
  if (t === 'cancel') return 'danger'
  if (t === 'modify') return 'warning'
  return 'info'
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

async function loadOptions() {
  const [itemRes, supRes, taxRes, orgRes] = await Promise.all([
    listItems({ page: 1, pageSize: 200 }).catch(() => []),
    listSuppliers({ page: 1, pageSize: 200 }).catch(() => []),
    listTaxRates().catch(() => []),
    listPurOrgOptions().catch(() => ({ users: [], depts: [] })),
  ])
  items.value = unwrapList(itemRes)
  suppliers.value = unwrapList(supRes)
  taxRates.value = unwrapList(taxRes)
  orgUsers.value = orgRes?.users || []
  orgDepts.value = orgRes?.depts || []
}

useBillNoQuery(query, search)

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '申请单号', locked: true },
  { key: 'billDate', label: '申请日期' },
  { key: 'deptName', label: '需求部门' },
  { key: 'applicantName', label: '需求人' },
  { key: 'requiredDate', label: '需求日期' },
  { key: 'sourceChannel', label: '来源' },
  { key: 'docStatus', label: '审批状态' },
  { key: 'execStage', label: '采购进度' },
  { key: 'changed', label: '变更' },
  { key: 'closed', label: '关闭' },
  { key: 'estAmount', label: '预估未税额' },
  { key: 'estAmountWithTax', label: '预估含税额' },
  { key: 'approvedAt', label: '审核时间' },
  { key: 'remark', label: '用途/备注' },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if ((c.key === 'estAmount' || c.key === 'estAmountWithTax') && !canViewPurPrice.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.requisition.list', allListColumns)

type RowActionKey = 'edit' | 'submit' | 'audit' | 'push' | 'unaudit' | 'close' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurRequisition): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  const editable = (row.docStatus === 'draft' || row.docStatus === 'rejected') && !row.closed
  if (editable && hasPerm('pur:requisition:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (editable && hasPerm('pur:requisition:submit')) {
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  if (editable && hasPerm('pur:requisition:audit')) {
    candidates.push({ key: 'audit', label: '直审', type: 'success' })
  }
  if (canPushRequisition(row) && hasPerm('pur:requisition:push')) {
    candidates.push({ key: 'push', label: '下推订单', type: 'success' })
  }
  if (
    row.docStatus === 'approved' &&
    !row.closed &&
    (row.execStatus || 'none') === 'none' &&
    hasPerm('pur:requisition:unaudit')
  ) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  if (canCloseRequisition(row) && hasPerm('pur:requisition:close')) {
    candidates.push({ key: 'close', label: '关闭', type: 'warning' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('pur:requisition:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'push']
  const primaryIdx = candidates.findIndex((item) => primaryOrder.includes(item.key))
  const primary = primaryIdx >= 0 ? candidates.splice(primaryIdx, 1)[0] : null

  if (candidates.length === 1) {
    return { primary, inlineExtra: candidates[0], more: [] }
  }
  return { primary, inlineExtra: null, more: candidates }
}

const rowActionMap = computed(() => {
  const map = new Map<string, ReturnType<typeof getRowActionLayout>>()
  for (const r of list.value) {
    map.set(r.id, getRowActionLayout(r))
  }
  return map
})

function rowActionsOf(row: PurRequisition) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(list, rowActionsOf)

function triggerRowAction(row: PurRequisition, key: RowActionKey) {
  switch (key) {
    case 'edit':
      void openDetail(row, false)
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'audit':
      void handleAudit(row)
      break
    case 'push':
      openPushOrder(row)
      break
    case 'unaudit':
      void handleUnaudit(row)
      break
    case 'close':
      void handleClose(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: PurRequisition, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

onMounted(async () => {
  await loadOptions()
  await load()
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
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item label="申请单号">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="PR 单号"
            style="width: 150px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="需求部门">
          <el-select v-model="query.deptId" clearable filterable placeholder="全部部门" style="width: 140px">
            <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="需求人">
          <el-input
            v-model="query.applicantKeyword"
            clearable
            placeholder="姓名 / 账号"
            style="width: 130px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="审批状态">
          <el-select v-model="query.docStatus" clearable placeholder="全部" style="width: 120px">
            <el-option
              v-for="opt in DOC_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="采购进度">
          <el-select v-model="query.execStage" clearable placeholder="全部" style="width: 120px">
            <el-option
              v-for="opt in REQUISITION_STAGE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="关闭标记">
          <el-select v-model="query.closed" clearable placeholder="全部" style="width: 110px">
            <el-option label="未关闭" :value="false" />
            <el-option label="已关闭" :value="true" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:requisition:add'" type="primary" :icon="Plus" @click="openCreate">
        新建采购申请
      </el-button>
    </template>

    <el-table v-loading="loading" :data="list" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="申请单号" width="165" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, true)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="申请日期" width="110" align="center">
        <template #default="{ row }">{{ formatDate(row.billDate || row.bizDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('deptName')" prop="deptName" label="需求部门" min-width="120" show-overflow-tooltip>
        <template #default="{ row }">{{ row.deptName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('applicantName')" prop="applicantName" label="需求人" min-width="110" show-overflow-tooltip>
        <template #default="{ row }">{{ row.applicantName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('requiredDate')" label="需求日期" width="110" align="center">
        <template #default="{ row }">{{ formatDate(row.requiredDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('sourceChannel')" label="来源" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(SOURCE_CHANNEL_OPTIONS, row.sourceChannel || 'manual').tagType" size="small">
            {{ metaOf(SOURCE_CHANNEL_OPTIONS, row.sourceChannel || 'manual').label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="审批状态" width="90" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('execStage')" label="采购进度" width="100" align="center">
        <template #default="{ row }">
          <el-tooltip
            :content="`申请 ${formatQty(row.totalQty)} ／ 剩余可下推 ${formatQty(row.remainQty)} ／ 已入库 ${formatQty(row.receivedQty)}`"
            placement="top"
          >
            <el-tag
              :type="metaOf(REQUISITION_STAGE_OPTIONS, row.execStage || 'pending_order').tagType"
              size="small"
            >
              {{ metaOf(REQUISITION_STAGE_OPTIONS, row.execStage || 'pending_order').label }}
            </el-tag>
          </el-tooltip>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changed')" label="变更" width="90" align="center">
        <template #default="{ row }">
          <el-tooltip
            v-if="row.changed"
            :content="`最近变更单：${row.lastChangeBillNo || '-'}`"
            placement="top"
          >
            <el-tag type="warning" size="small">已变更</el-tag>
          </el-tooltip>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('closed')" label="关闭" width="80" align="center">
        <template #default="{ row }">
          <el-tag v-if="row.closed" type="danger" size="small">已关闭</el-tag>
          <span v-else class="text-gray-400">正常</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('estAmount')" label="预估未税额" width="120" align="right">
        <template #default="{ row }">
          <span class="font-mono">{{ formatMoney(row.estAmount) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('estAmountWithTax')" label="预估含税额" width="120" align="right">
        <template #default="{ row }">
          <span class="font-mono font-medium text-blue-600">
            {{ formatMoney(row.estAmountWithTax) }}
          </span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('approvedAt')" label="审核时间" width="155">
        <template #default="{ row }">{{ formatDateTime(row.approvedAt) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('remark')" prop="remark" label="用途/备注" min-width="150" show-overflow-tooltip />
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row, true)">详情</el-button>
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
    <!-- 6 段式采购申请单表单抽屉 -->
    <DocFormDrawer
      v-model="drawerVisible"
      title="采购申请单"
      :mode="drawerMode"
      :loading="drawerLoading"
      bill-type="pur_requisition"
      :bill-id="currentDetail?.id || ''"
      :bill-no="form.billNo"
      :doc-status="currentDetail?.docStatus || ''"
      :exec-label="currentDetail ? stageMeta.label : ''"
      :exec-tag-type="stageMeta.tagType"
      :change-label="currentDetail?.changed ? `已变更 (${currentDetail.lastChangeBillNo || ''})` : ''"
      change-tag-type="warning"
      :closed="Boolean(currentDetail?.closed)"
      :header-tabs="headerTabs"
      detail-tab-label="请购明细"
      :totals="totalBarItems"
      :audit-doc="currentDetail"
      size="90%"
    >
      <!-- 段 1：工具栏动作 -->
      <template #toolbar>
        <template v-if="!readonlyMode">
          <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        </template>
        <template v-else-if="currentDetail">
          <el-button
            v-if="(currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected') && !currentDetail.closed"
            v-perm="'pur:requisition:edit'"
            size="small"
            type="primary"
            plain
            @click="readonlyMode = false"
          >
            编辑
          </el-button>
          <el-button
            v-if="(currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected') && !currentDetail.closed"
            v-perm="'pur:requisition:submit'"
            size="small"
            type="primary"
            @click="handleSubmit(currentDetail)"
          >
            提交审批
          </el-button>
          <el-button
            v-if="(currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected') && !currentDetail.closed"
            v-perm="'pur:requisition:audit'"
            size="small"
            type="success"
            @click="handleAudit(currentDetail)"
          >
            直审
          </el-button>
          <el-button
            v-if="canPushRequisition(currentDetail)"
            v-perm="'pur:requisition:push'"
            size="small"
            type="success"
            @click="openPushOrder(currentDetail)"
          >
            下推订单
          </el-button>
          <el-button
            v-if="currentDetail.docStatus === 'approved' && !currentDetail.closed && (currentDetail.execStatus || 'none') === 'none'"
            v-perm="'pur:requisition:unaudit'"
            size="small"
            type="warning"
            plain
            @click="handleUnaudit(currentDetail)"
          >
            反审核
          </el-button>
          <el-button
            v-if="canCloseRequisition(currentDetail)"
            v-perm="'pur:requisition:close'"
            size="small"
            type="info"
            plain
            @click="handleClose(currentDetail)"
          >
            关闭申请
          </el-button>
          <el-button
            v-if="currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected'"
            v-perm="'pur:requisition:remove'"
            size="small"
            type="danger"
            plain
            @click="handleDelete(currentDetail)"
          >
            删除
          </el-button>
        </template>
      </template>

      <!-- 段 2：表头核心字段 -->
      <template #header>
        <el-form :model="form" label-width="86px" size="small" :disabled="readonlyMode">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
            <el-form-item label="需求人" required>
              <el-select
                v-model="form.applicantId"
                filterable
                clearable
                placeholder="选择需求人"
                style="width: 100%"
                @change="onApplicantChange"
              >
                <el-option
                  v-for="u in orgUsers"
                  :key="u.id"
                  :label="`${u.nickname || u.username}${u.deptName ? '（' + u.deptName + '）' : ''}`"
                  :value="u.id"
                />
              </el-select>
            </el-form-item>
            <el-form-item label="需求部门" required>
              <el-select
                v-model="form.deptId"
                filterable
                clearable
                placeholder="选择需求部门"
                style="width: 100%"
              >
                <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="申请日期" required>
              <el-date-picker
                v-model="form.bizDate"
                type="date"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
            <el-form-item label="需求日期">
              <el-date-picker
                v-model="form.requiredDate"
                type="date"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
            <el-form-item label="用途/备注" class="md:col-span-4">
              <el-input v-model="form.remark" placeholder="采购用途、项目号或紧急程度说明" />
            </el-form-item>
          </div>
        </el-form>
      </template>

      <!-- 段 3：表头页签（可折叠） -->
      <template #header-tab-extra>
        <el-descriptions :column="3" border size="small">
          <el-descriptions-item label="来源渠道">
            <el-tag :type="metaOf(SOURCE_CHANNEL_OPTIONS, currentDetail?.sourceChannel || 'manual').tagType" size="small">
              {{ metaOf(SOURCE_CHANNEL_OPTIONS, currentDetail?.sourceChannel || 'manual').label }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="剩余可下推量">
            <span class="tabular-nums">{{ formatQty(currentDetail?.remainQty) }}</span>
          </el-descriptions-item>
          <el-descriptions-item label="累计已到货量">
            <span class="tabular-nums">{{ formatQty(currentDetail?.receivedQty) }}</span>
          </el-descriptions-item>
          <el-descriptions-item v-if="currentDetail?.closed" label="关闭原因" :span="3">
            {{ currentDetail.closeReason || '-' }}
          </el-descriptions-item>
        </el-descriptions>
      </template>

      <!-- 段 4：明细工具栏（含字段筛选） -->
      <template #detail-toolbar>
        <div class="flex items-center gap-2">
          <el-button v-if="!readonlyMode" type="primary" plain size="small" @click="addLine">
            + 新增明细行
          </el-button>
          <span class="text-xs text-gray-500">
            点击行内「变更状态」徽标可查看上游/下游变更明细
          </span>
        </div>
        <DocColumnSelector
          v-model="lineVisibleKeys"
          :columns="lineColumns"
          :presets="linePresets"
          :active-preset="lineActivePreset"
          @apply-preset="applyLinePreset"
          @reset="resetLineColumns"
        />
      </template>

      <!-- 段 4：明细表 -->
      <el-table :data="form.items" border stripe size="small">
        <el-table-column type="index" label="#" width="45" align="center" />
        <el-table-column label="物料" min-width="210">
          <template #default="{ row }">
            <el-select
              v-if="!readonlyMode"
              v-model="row.itemId"
              filterable
              placeholder="选择物料"
              style="width: 100%"
              @change="onItemChange(row)"
            >
              <el-option
                v-for="it in items"
                :key="it.id"
                :label="`${it.itemCode} ${it.itemName}${it.spec ? ' (' + it.spec + ')' : ''}`"
                :value="it.id"
              />
            </el-select>
            <span v-else>{{ row.itemCode }} {{ row.itemName }} {{ row.spec }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('unit')" label="单位" width="65" align="center">
          <template #default="{ row }">
            {{ row.unitName || itemMap.get(row.itemId)?.baseUnitName || '-' }}
          </template>
        </el-table-column>
        <el-table-column v-if="readonlyMode && isColVisible('changeStatus')" label="变更状态" width="95" align="center">
          <template #default="{ row }">
            <el-tag
              v-if="row.changeStatus && row.changeStatus !== 'none'"
              :type="changeTypeTag(row.changeStatus)"
              size="small"
              class="cursor-pointer"
              @click="openLineChange(row)"
            >
              {{ changeTypeLabel(row.changeStatus) }}
              <span v-if="(row.changeCount || 0) > 1">({{ row.changeCount }})</span>
            </el-tag>
            <span v-else class="text-gray-400">原始</span>
          </template>
        </el-table-column>
        <el-table-column label="需求数量" width="105" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.qty"
              size="small"
              @change="recalcLine(row, false)"
            />
            <span v-else class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="readonlyMode && isColVisible('progress')" label="已转单 / 已入库 / 可下推" width="170" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-blue-700">{{ formatQty(row.linkedQty) }}</span>
            <span class="mx-1 text-gray-400">/</span>
            <span class="tabular-nums text-emerald-700">{{ formatQty(row.executedQty) }}</span>
            <span class="mx-1 text-gray-400">/</span>
            <span class="tabular-nums text-amber-700">{{ formatQty(lineRemainQty(row)) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('requiredDate')" label="需求日期" width="135">
          <template #default="{ row }">
            <el-date-picker
              v-if="!readonlyMode"
              v-model="row.requiredDate"
              type="date"
              value-format="YYYY-MM-DD"
              size="small"
              style="width: 120px"
            />
            <span v-else class="tabular-nums">{{ formatDate(row.requiredDate) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('suggestSupplier')" label="意向供应商" min-width="165">
          <template #default="{ row }">
            <el-select
              v-if="!readonlyMode"
              v-model="row.suggestSupplierId"
              clearable
              filterable
              placeholder="可选"
              size="small"
              style="width: 100%"
              @change="onSuggestSupplierChange(row)"
            >
              <el-option
                v-for="s in suppliers"
                :key="s.id"
                :label="`${s.supplierCode} ${s.supplierName}`"
                :value="s.id"
              />
            </el-select>
            <span v-else>
              {{ row.suggestSupplierName || (row.suggestSupplierId ? supplierMap.get(row.suggestSupplierId)?.supplierName : '-') }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="参考采购价" width="100" align="right">
          <template #default="{ row }">
            <span class="font-mono text-gray-400">
              {{ itemMap.get(row.itemId)?.refPurPrice !== null && itemMap.get(row.itemId)?.refPurPrice !== undefined ? formatPrice(itemMap.get(row.itemId)?.refPurPrice) : '-' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isColVisible('estPrice')" label="预估未税价" width="110" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.estPrice"
              size="small"
              @input="row.priceSource = 'manual'"
              @change="recalcLine(row, false)"
            />
            <span v-else class="font-mono">{{ formatPrice(row.estPrice) }}</span>
            <div v-if="row.priceSource" class="mt-0.5 text-[11px] text-gray-400">
              {{ metaOf(PRICE_SOURCE_OPTIONS, row.priceSource).label }}
            </div>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="80" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.taxRate"
              size="small"
              @change="recalcLine(row, false)"
            />
            <span v-else class="tabular-nums">{{ row.taxRate }}%</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isColVisible('estPriceWithTax')" label="预估含税价" width="110" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.estPriceWithTax"
              size="small"
              @change="recalcLine(row, true)"
            />
            <span v-else class="font-mono">{{ formatPrice(row.estPriceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isColVisible('estAmountWithTax')" label="预估含税额" width="115" align="right">
          <template #default="{ row }">
            <span class="font-mono font-medium text-blue-600">
              {{ formatMoney(row.estAmountWithTax) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="110">
          <template #default="{ row }">
            <el-input v-if="!readonlyMode" v-model="row.remark" size="small" />
            <span v-else>{{ row.remark || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!readonlyMode" label="操作" width="60" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button
              link
              type="danger"
              size="small"
              :disabled="form.items.length <= 1"
              @click="removeLine($index)"
            >
              删
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </DocFormDrawer>

    <!-- 一键下推采购订单弹窗 -->
    <el-dialog v-model="pushVisible" title="下推生成采购订单" width="500px" destroy-on-close>
      <el-form :model="pushForm" label-width="95px">
        <el-form-item label="来源申请单">
          <el-input :model-value="pushTargetRow?.billNo" disabled />
        </el-form-item>
        <el-form-item label="需求方信息">
          <el-input
            :model-value="`${pushTargetRow?.deptName || '未指定部门'} / ${pushTargetRow?.applicantName || '未指定需求人'}`"
            disabled
          />
          <div class="mt-0.5 text-xs text-gray-400">下推生成的采购订单将自动携带需求部门与需求人信息</div>
        </el-form-item>
        <el-form-item label="供应商" required>
          <el-select v-model="pushForm.supplierId" filterable placeholder="选择供应商" style="width: 100%">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="预计交期">
          <el-date-picker v-model="pushForm.expectedDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="pushForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pushVisible = false">取消</el-button>
        <el-button type="primary" :loading="pushing" @click="handlePushOrder">确认生成采购订单</el-button>
      </template>
    </el-dialog>

    <DocTraceDrawer v-model="traceVisible" bill-type="pur_requisition" :bill-id="traceBillId" />
    <LineChangeDrawer
      v-model="lineChangeVisible"
      src-type="pur_requisition"
      :src-line-id="lineChangeLineId"
      :item-label="lineChangeLabel"
    />
    </template>
  </ListPageLayout>
</template>
