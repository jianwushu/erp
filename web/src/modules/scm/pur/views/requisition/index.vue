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
  ERP_FIELD_PERMS,
  ListPageLayout,
  toRfc3339Date,
  buildUnifiedStatusOptions,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
  type DocTotalItem,
} from '@/erp-kit'
import LineChangeDrawer from '../../components/LineChangeDrawer.vue'
import { useBillNoQuery } from '../../../components/useBillNoQuery'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  addDaysStr,
  closeRequisition,
  createRequisition,
  deleteRequisition,
  formatDate,
  formatDateTime,
  formatMoney,
  formatPrice,
  formatQty,
  getRequisition,
  listPurOrgOptions,
  listRequisitions,
  metaOf,
  pushRequisitionToOrder,
  pushRequisitionToRFQ,
  reopenRequisition,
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
  type PurSupplierOption,
  type PurTaxRateOption,
} from '../../api'

const router = useRouter()
const authStore = useAuthStore()
const { canViewPurEstPrice } = useFieldPerm()

const items = ref<MdmItem[]>([])
const suppliers = ref<PurSupplierOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])
const orgUsers = ref<PurOrgUser[]>([])
const orgDepts = ref<PurOrgDept[]>([])

const defaultTaxRate = computed(() => {
  const found = taxRates.value.find((t) => t.isDefault)
  return found ? String(found.rate) : '13'
})

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const supplierMap = computed(() => {
  const m = new Map<string, PurSupplierOption>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  PurRequisition,
  {
    billNo: string
    deptId: string
    applicantKeyword: string
    status: string
  }
>(listRequisitions, {
  billNo: '',
  deptId: '',
  applicantKeyword: '',
  status: '',
})

const REQUISITION_STATUS_OPTIONS = buildUnifiedStatusOptions({
  approved: '待下单',
  in_progress: '部分转单',
  done: '已转订单',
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
    { key: 'estPriceWithTax', label: '预估含税单价', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_EST_PRICE },
    { key: 'taxRate', label: '税率(%)', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_EST_PRICE },
    { key: 'estAmountWithTax', label: '预估含税金额', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_EST_PRICE },
    { key: 'progress', label: '已转单/已审订单/可下推', group: '执行与流转', defaultVisible: true },
    { key: 'requiredDate', label: '需求日期', group: '执行与流转', defaultVisible: true },
    { key: 'suggestSupplier', label: '意向供应商', group: '执行与流转', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'unit', 'qty', 'progress'] },
    {
      key: 'exec',
      label: '执行进度',
      keys: ['item', 'unit', 'changeStatus', 'qty', 'estPriceWithTax', 'taxRate', 'estAmountWithTax', 'progress', 'requiredDate', 'suggestSupplier', 'remark'],
    },
  ],
)

// ==================== 6 段式抽屉状态 ====================

const drawerVisible = ref(false)
const drawerLoading = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const readonlyMode = ref(false)

interface EditableReqLine
  extends Omit<
    PurRequisitionItem,
    'qty' | 'taxRate' | 'estPriceWithTax'
  > {
  qty: string
  taxRate: string
  estPriceWithTax: string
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
    taxRate: defaultTaxRate.value,
    estPriceWithTax: '0',
    requiredDate: form.requiredDate || addDaysStr(14),
    suggestSupplierId: null,
    remark: '',
  }
}

const totalQty = computed(() =>
  form.items.reduce((acc, l) => acc + toNumber(l.qty), 0),
)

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

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '需求总量', value: formatQty(totalQty.value), highlight: true },
  ]
  if (canViewPurEstPrice.value && localPricing.value) {
    arr.push(
      { label: '预估未税金额', value: `¥${formatMoney(localPricing.value.amount)}` },
      { label: '预估税额', value: `¥${formatMoney(localPricing.value.taxAmount)}`, muted: true },
      { label: '预估含税金额', value: `¥${formatMoney(localPricing.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
})

function lineRemainQty(line: PurRequisitionItem, headerClosed = false): number {
  if (headerClosed || line.closed) return 0
  return Math.max(0, toNumber(line.qty) - toNumber(line.linkedQty))
}

function onItemChange(line: EditableReqLine) {
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.itemCode = it.itemCode
  line.itemName = it.itemName
  line.spec = it.spec
  line.unitName = it.baseUnitName || ''
}

function addLine() {
  form.items.push(emptyLine())
}

function removeLine(idx: number) {
  form.items.splice(idx, 1)
}

const currentDetail = ref<(PurRequisition & { changed?: boolean; lastChangeBillNo?: string }) | null>(null)

const statusMeta = computed(() => {
  if (!currentDetail.value) return { label: '', tagType: 'info' as const }
  const m = unifiedStatusMeta(currentDetail.value.status, currentDetail.value.statusLabel, currentDetail.value.statusTag)
  return { label: m.label, tagType: m.tagType }
})

/** 仍有剩余可下推量且处于待下单/部分转单的申请单允许下推采购订单。 */
function canPushRequisition(req?: PurRequisition | null): boolean {
  return Boolean(
    req &&
      (req.status === 'approved' || req.status === 'in_progress') &&
      toNumber(req.remainQty) > 0,
  )
}

/** 尚未全部转单且未关闭的申请单允许手工关闭（待下单、部分转单）。 */
function canCloseRequisition(req?: PurRequisition | null): boolean {
  return Boolean(req && (req.status === 'approved' || req.status === 'in_progress'))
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
          remark: l.remark || '',
        }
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
    `确认关闭采购申请单「${row.billNo}」？关闭后剩余数量将不可再下推询价或订单，之后可在详情中重新打开。`,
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

async function handleReopen(row: PurRequisition) {
  await ElMessageBox.confirm(
    `确认重新打开采购申请单「${row.billNo}」？重新打开后剩余数量可继续下推询价或订单。`,
    '重新打开确认',
    { confirmButtonText: '重新打开', cancelButtonText: '取消', type: 'warning' },
  )
  await reopenRequisition(row.id)
  ElMessage.success('采购申请单已重新打开')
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
  const [itemRes, orgRes] = await Promise.all([
    listItems({ page: 1, pageSize: 200 }).catch(() => []),
    listPurOrgOptions().catch(() => ({ users: [], depts: [], suppliers: [], taxRates: [], currencies: [] })),
  ])
  items.value = unwrapList(itemRes)
  suppliers.value = orgRes?.suppliers || []
  taxRates.value = orgRes?.taxRates || []
  orgUsers.value = orgRes?.users || []
  orgDepts.value = orgRes?.depts || []
}

useBillNoQuery(query, search)

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '申请单号', locked: true },
  { key: 'billDate', label: '申请日期' },
  { key: 'deptName', label: '需求部门' },
  { key: 'applicantName', label: '需求人' },
  { key: 'totalQty', label: '需求总量' },
  { key: 'estAmountWithTax', label: '预估含税金额' },
  { key: 'requiredDate', label: '需求日期' },
  { key: 'sourceChannel', label: '来源' },
  { key: 'status', label: '状态' },
  { key: 'changed', label: '变更' },
  { key: 'approvedAt', label: '审核时间' },
  { key: 'remark', label: '用途/备注' },
]

const listColumnDefs = allListColumns

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.requisition.list', allListColumns)

async function handlePushRFQ(row: PurRequisition) {
  const rfq = await pushRequisitionToRFQ(row.id, { title: `采购申请 ${row.billNo} 询价` })
  try {
    await ElMessageBox.confirm(
      `已生成采购询价单「${rfq?.billNo || ''}」，是否立即前往采购询价页面？`,
      '下推询价成功',
      { confirmButtonText: '前往询价单', cancelButtonText: '留在当前页', type: 'success' },
    )
    router.push({ path: '/pur/rfq', query: rfq?.id ? { id: rfq.id } : undefined })
  } catch {
    // 留在当前页
  }
}

type RowActionKey = 'edit' | 'submit' | 'push' | 'pushRfq' | 'unaudit' | 'close' | 'reopen' | 'trace' | 'delete'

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
  const editable = row.status === 'draft' || row.status === 'rejected'
  if (editable && hasPerm('pur:requisition:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (editable && hasPerm('pur:requisition:submit')) {
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  if (canPushRequisition(row) && hasPerm('pur:requisition:push')) {
    candidates.push({ key: 'push', label: '下推订单', type: 'success' })
  }
  if (canPushRequisition(row) && hasPerm('pur:rfq:add')) {
    candidates.push({ key: 'pushRfq', label: '下推询价', type: 'primary' })
  }
  if (row.status === 'approved' && (row.execStatus || 'none') === 'none' && hasPerm('pur:requisition:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  if (canCloseRequisition(row) && hasPerm('pur:requisition:close')) {
    candidates.push({ key: 'close', label: '关闭', type: 'warning' })
  }
  if (row.status === 'closed' && hasPerm('pur:requisition:reopen')) {
    candidates.push({ key: 'reopen', label: '重新打开', type: 'primary' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if ((row.status === 'draft' || row.status === 'rejected') && hasPerm('pur:requisition:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'push', 'reopen']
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
    case 'push':
      openPushOrder(row)
      break
    case 'pushRfq':
      void handlePushRFQ(row)
      break
    case 'unaudit':
      void handleUnaudit(row)
      break
    case 'close':
      void handleClose(row)
      break
    case 'reopen':
      void handleReopen(row)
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
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 130px">
            <el-option v-for="opt in REQUISITION_STATUS_OPTIONS" :key="opt.value" :label="opt.label" :value="opt.value" />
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
      <el-table-column v-if="isListColVisible('totalQty')" label="需求总量" width="105" align="right">
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ formatQty(row.totalQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column
        v-if="canViewPurEstPrice && isListColVisible('estAmountWithTax')"
        label="预估含税金额"
        width="130"
        align="right"
      >
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ row.estAmountWithTax !== null && row.estAmountWithTax !== undefined ? `¥${formatMoney(row.estAmountWithTax)}` : '-' }}</span>
        </template>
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
      <el-table-column v-if="isListColVisible('status')" label="状态" width="110" align="center">
        <template #default="{ row }">
          <el-tooltip
            :content="`申请 ${formatQty(row.totalQty)} ／ 已转订单 ${formatQty(row.linkedQty)} ／ 剩余可下推 ${formatQty(row.remainQty)}`"
            placement="top"
          >
            <el-tag
              :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType"
              size="small"
            >
              {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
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
      :doc-status="''"
      :exec-label="currentDetail ? statusMeta.label : ''"
      :exec-tag-type="statusMeta.tagType"
      :change-label="currentDetail?.changed ? `已变更 (${currentDetail.lastChangeBillNo || ''})` : ''"
      change-tag-type="warning"
      :closed="Boolean(currentDetail?.closed)"
      :close-reason="currentDetail?.closeReason || ''"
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
            v-if="currentDetail.status === 'draft' || currentDetail.status === 'rejected'"
            v-perm="'pur:requisition:submit'"
            size="small"
            type="primary"
            @click="handleSubmit(currentDetail)"
          >
            提交审批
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
            v-if="currentDetail.status === 'approved' && (currentDetail.execStatus || 'none') === 'none'"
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
            v-if="currentDetail.status === 'closed'"
            v-perm="'pur:requisition:reopen'"
            size="small"
            type="primary"
            plain
            @click="handleReopen(currentDetail)"
          >
            重新打开
          </el-button>
          <el-button
            v-if="currentDetail.status === 'draft' || currentDetail.status === 'rejected'"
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
        <el-form :model="form" label-width="84px" size="small" :disabled="readonlyMode">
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

      <template v-if="currentDetail" #status-bar-extra>
        <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
          <span>来源：<b class="font-medium text-gray-700">{{ metaOf(SOURCE_CHANNEL_OPTIONS, currentDetail.sourceChannel || 'manual').label }}</b></span>
          <span>申请总量：<b class="font-medium tabular-nums text-gray-700">{{ formatQty(currentDetail.totalQty) }}</b></span>
          <span v-if="canViewPurEstPrice">预估含税金额：<b class="font-medium tabular-nums text-gray-700">¥{{ formatMoney(currentDetail.estAmountWithTax ?? 0) }}</b></span>
          <span>已转订单：<b class="font-medium tabular-nums text-gray-700">{{ formatQty(currentDetail.linkedQty) }}</b></span>
          <span>已审订单：<b class="font-medium tabular-nums text-gray-700">{{ formatQty(currentDetail.orderedQty) }}</b></span>
          <span>剩余可下推：<b class="font-medium tabular-nums text-gray-700">{{ formatQty(currentDetail.remainQty) }}</b></span>
        </div>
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
        <div class="flex items-center gap-2">
          <DocColumnSelector
            v-model="lineVisibleKeys"
            :columns="lineColumns"
            :presets="linePresets"
            :active-preset="lineActivePreset"
            @apply-preset="applyLinePreset"
            @reset="resetLineColumns"
          />
        </div>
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
            />
            <span v-else class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
          </template>
        </el-table-column>
        <el-table-column
          v-if="canViewPurEstPrice && isColVisible('estPriceWithTax')"
          label="预估含税单价"
          width="115"
          align="right"
        >
          <template #default="{ row, $index }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.estPriceWithTax"
              size="small"
            />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.estPriceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="80" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.taxRate"
              size="small"
            />
            <span v-else class="tabular-nums">{{ row.taxRate }}%</span>
          </template>
        </el-table-column>
        <el-table-column
          v-if="canViewPurEstPrice && isColVisible('estAmountWithTax')"
          label="预估含税金额"
          width="120"
          align="right"
        >
          <template #default="{ row, $index }">
            <span class="font-medium tabular-nums">
              {{ formatMoney(localPricing?.lines[$index]?.amountWithTax ?? row.estAmountWithTax ?? 0) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="readonlyMode && isColVisible('progress')" label="已转单 / 已审订单 / 可下推" width="180" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-blue-700">{{ formatQty(row.linkedQty) }}</span>
            <span class="mx-1 text-gray-400">/</span>
            <span class="tabular-nums text-emerald-700">{{ formatQty(row.executedQty) }}</span>
            <span class="mx-1 text-gray-400">/</span>
            <span class="tabular-nums text-amber-700">{{ formatQty(lineRemainQty(row, Boolean(currentDetail?.closed))) }}</span>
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
