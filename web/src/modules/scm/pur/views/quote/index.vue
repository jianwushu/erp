<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  addDaysStr,
  confirmQuote,
  createQuote,
  deleteQuote,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getQuote,
  getRFQ,
  listPurOrgOptions,
  listQuotes,
  listRFQs,
  pushRFQToOrder,
  rejectQuote,
  todayStr,
  updateQuote,
  type PurCurrencyOption,
  type PurQuote,
  type PurRFQ,
  type PurSupplierOption,
  type PurTaxRateOption,
} from '../../api'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  DocFormDrawer,
  DocTraceDrawer,
  ERP_FIELD_PERMS,
  ListPageLayout,
  TaxModeSwitch,
  buildUnifiedStatusOptions,
  calcDocPricing,
  roundPrice,
  syncPricesOnTaxModeChange,
  toDecimal,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
  type DocBadgeItem,
  type DocSourceRef,
  type DocTotalItem,
} from '@/erp-kit'

interface EditableQuoteLine {
  rfqItemId?: string | null
  itemId: string
  unitId: string
  qty: string
  minQty: string
  price: string
  taxRate: string
  priceWithTax: string
  leadTimeDays: number
  isWinner?: boolean
  remark: string
}

const route = useRoute()
const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const rows = ref<PurQuote[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

const QUOTE_UNIFIED_STATUS_OPTIONS = buildUnifiedStatusOptions(
  {
    approved: '已确认',
    done: '已中标',
    rejected: '已退回',
    closed: '已过期',
  },
  ['draft', 'approved', 'done', 'rejected', 'closed'],
)

const query = reactive({
  billNo: '',
  supplierId: '',
  status: '',
})

const items = ref<MdmItem[]>([])
const suppliers = ref<PurSupplierOption[]>([])
const currencies = ref<PurCurrencyOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])
const activeRFQs = ref<PurRFQ[]>([])

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const defaultTaxRate = computed(() => {
  const d = taxRates.value.find((t) => t.isDefault)
  return d ? String(d.rate) : '13'
})

const drawerVisible = ref(false)
const drawerLoading = ref(false)
const readonlyMode = ref(false)
const editingId = ref('')
const currentDetail = ref<PurQuote | null>(null)

const traceVisible = ref(false)
const traceBillId = ref('')
const traceBillNo = ref('')

const drawerMode = computed<'create' | 'edit' | 'view'>(() => {
  if (readonlyMode.value) return 'view'
  return editingId.value ? 'edit' : 'create'
})

const form = reactive({
  billNo: '',
  rfqId: '',
  supplierId: '',
  quoteDate: todayStr(),
  validFrom: todayStr(),
  validTo: addDaysStr(30),
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  remark: '',
  items: [] as EditableQuoteLine[],
})

const headerBadges = computed<DocBadgeItem[]>(() => {
  const badges: DocBadgeItem[] = []
  if (currentDetail.value) {
    const m = unifiedStatusMeta(currentDetail.value.status, currentDetail.value.statusLabel, currentDetail.value.statusTag)
    badges.push({ label: m.label, type: m.tagType || 'info', effect: 'light' })
  }
  return badges
})

const sourceRef = computed<DocSourceRef | null>(() => {
  const rfqId = currentDetail.value?.rfqId || form.rfqId
  const rfqNo = currentDetail.value?.rfqBillNo
  if (!rfqId || !rfqNo) return null
  return {
    label: '源询价单',
    billNo: rfqNo,
    onClick: () => router.push({ path: '/pur/rfq', query: { id: rfqId } }),
  }
})

function quoteTierKey(li: EditableQuoteLine): string {
  return li.rfqItemId ? `rfq:${li.rfqItemId}` : `item:${li.itemId}|${li.unitId}`
}

function addTierLine(index: number) {
  const cur = form.items[index]
  if (!cur || !cur.itemId) {
    ElMessage.warning('请先选择物料再添加阶梯')
    return
  }
  const gk = quoteTierKey(cur)
  let maxMin = 0
  let lastIdx = index
  form.items.forEach((x, idx) => {
    if (x.itemId && quoteTierKey(x) === gk) {
      const m = Number(x.minQty || 0)
      if (m > maxMin) maxMin = m
      lastIdx = idx
    }
  })
  const nextMin = maxMin <= 1 ? '100' : String(Math.round(maxMin * 2))
  form.items.splice(lastIdx + 1, 0, {
    ...cur,
    minQty: nextMin,
    isWinner: false,
  })
}

const totalBarItems = computed<DocTotalItem[]>(() => {
  const groups = new Map<string, EditableQuoteLine[]>()
  for (const li of form.items) {
    if (!li.itemId) continue
    const gk = quoteTierKey(li)
    const arr = groups.get(gk) || []
    arr.push(li)
    groups.set(gk, arr)
  }
  let sumAmt = toDecimal(0)
  let sumTaxAmt = toDecimal(0)
  let sumTax = toDecimal(0)
  for (const tiers of groups.values()) {
    let chosen = tiers[0]
    let hasMatched = false
    for (const t of tiers) {
      const mq = Number(t.minQty || 1)
      const q = Number(t.qty || 1)
      if (mq <= q) {
        if (!hasMatched || mq > Number(chosen.minQty || 1)) {
          chosen = t
          hasMatched = true
        }
      } else if (!hasMatched && mq < Number(chosen.minQty || 1)) {
        chosen = t
      }
    }
    const lRes = calcDocPricing({
      taxIncluded: form.taxIncluded,
      lines: [
        {
          qty: chosen.qty || '0',
          price: chosen.price || '0',
          priceWithTax: chosen.priceWithTax || '0',
          taxRate: chosen.taxRate || '0',
        },
      ],
    })
    sumAmt = sumAmt.add(toDecimal(lRes.amount))
    sumTaxAmt = sumTaxAmt.add(toDecimal(lRes.taxAmount))
    sumTax = sumTax.add(toDecimal(lRes.amountWithTax))
  }
  const out: DocTotalItem[] = [
    { label: '物料种类', value: groups.size },
    { label: '报价阶梯行', value: form.items.filter((l) => l.itemId).length },
  ]
  if (canViewPurPrice.value) {
    out.push(
      { label: '未税报价总额', value: `${form.currencyCode} ${sumAmt.toFixed(2)}` },
      { label: '税额合计', value: `${form.currencyCode} ${sumTaxAmt.toFixed(2)}`, muted: true },
      { label: '含税报价总额', value: `${form.currencyCode} ${sumTax.toFixed(2)}`, highlight: true },
    )
  }
  return out
})

const linePricing = computed(() =>
  calcDocPricing({
    taxIncluded: form.taxIncluded,
    lines: form.items.map((l) => ({
      qty: l.qty || '0',
      price: l.price || '0',
      priceWithTax: l.priceWithTax || '0',
      taxRate: l.taxRate || '0',
    })),
  }),
)

function onTaxModeChange(_next: boolean, prev: boolean) {
  syncPricesOnTaxModeChange(form.items, prev)
}

function emptyLine(): EditableQuoteLine {
  return {
    itemId: '',
    unitId: '',
    qty: '1',
    minQty: '1',
    price: '0',
    taxRate: defaultTaxRate.value,
    priceWithTax: '0',
    leadTimeDays: 7,
    remark: '',
  }
}

function recalcLine(line: EditableQuoteLine, fromTaxIncluded: boolean) {
  const tr = toDecimal(line.taxRate || '0')
  const factor = toDecimal(1).add(tr.div(100))
  if (fromTaxIncluded) {
    const pwt = roundPrice(toDecimal(line.priceWithTax || '0'))
    line.priceWithTax = pwt.toString()
    line.price = roundPrice(pwt.div(factor)).toString()
  } else {
    const p = roundPrice(toDecimal(line.price || '0'))
    line.price = p.toString()
    line.priceWithTax = roundPrice(p.mul(factor)).toString()
  }
}

function onItemChange(line: EditableQuoteLine) {
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.unitId = it.baseUnitId || ''
  if (!line.leadTimeDays && it.leadTimeDays) line.leadTimeDays = it.leadTimeDays
}

async function onRFQChange(rfqId: string) {
  if (!rfqId) return
  const rfq = await getRFQ(rfqId)
  form.currencyCode = rfq.currencyCode || 'CNY'
  form.taxIncluded = Boolean(rfq.taxIncluded)
  if (rfq.items?.length) {
    form.items = rfq.items.map((it) => ({
      rfqItemId: it.id || null,
      itemId: it.itemId,
      unitId: it.unitId || itemMap.value.get(it.itemId)?.baseUnitId || '',
      qty: String(it.qty ?? '1'),
      minQty: '1',
      price: '0',
      taxRate: defaultTaxRate.value,
      priceWithTax: '0',
      leadTimeDays: itemMap.value.get(it.itemId)?.leadTimeDays || 7,
      remark: it.remark || '',
    }))
  }
}

async function loadMaster() {
  const [itRes, orgRes, rfqRes] = await Promise.all([
    listItems({ pageSize: 500 }),
    listPurOrgOptions().catch(() => ({ suppliers: [], currencies: [], taxRates: [] })),
    listRFQs({ pageSize: 200 }),
  ])
  items.value = unwrapList(itRes)
  suppliers.value = orgRes?.suppliers || []
  currencies.value = orgRes?.currencies || []
  taxRates.value = orgRes?.taxRates || []
  activeRFQs.value = (rfqRes.list || []).filter(
    (r) => r.docStatus === 'approved' && !r.closed && r.rfqStatus !== 'awarded',
  )
}

async function load() {
  loading.value = true
  try {
    const res = await listQuotes({
      billNo: query.billNo || undefined,
      supplierId: query.supplierId || undefined,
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
  query.billNo = ''
  query.supplierId = ''
  query.status = ''
  page.value = 1
  load()
}

async function openCreate(prefillRfqId?: string, prefillSupplierId?: string) {
  editingId.value = ''
  currentDetail.value = null
  readonlyMode.value = false
  form.billNo = ''
  form.rfqId = prefillRfqId || ''
  form.supplierId = prefillSupplierId || ''
  form.quoteDate = todayStr()
  form.validFrom = todayStr()
  form.validTo = addDaysStr(30)
  form.currencyCode = 'CNY'
  form.exchangeRate = '1'
  form.taxIncluded = true
  form.remark = ''
  form.items = [emptyLine()]
  drawerVisible.value = true
  if (prefillRfqId) {
    await onRFQChange(prefillRfqId)
  }
}

function applyDetail(d: PurQuote) {
  currentDetail.value = d
  editingId.value = d.id
  form.billNo = d.billNo
  form.rfqId = d.rfqId || ''
  form.supplierId = d.supplierId
  form.quoteDate = formatDate(d.quoteDate) === '-' ? todayStr() : formatDate(d.quoteDate)
  form.validFrom = formatDate(d.validFrom) === '-' ? todayStr() : formatDate(d.validFrom)
  form.validTo = d.validTo ? formatDate(d.validTo) : ''
  form.currencyCode = d.currencyCode || 'CNY'
  form.exchangeRate = String(d.exchangeRate ?? '1')
  form.taxIncluded = Boolean(d.taxIncluded)
  form.remark = d.remark || ''
  form.items = (d.items || []).map((it) => ({
    rfqItemId: it.rfqItemId,
    itemId: it.itemId,
    unitId: it.unitId || '',
    qty: String(it.qty ?? '1'),
    minQty: String(it.minQty ?? '1'),
    price: it.price != null ? String(it.price) : '0',
    taxRate: String(it.taxRate ?? defaultTaxRate.value),
    priceWithTax: it.priceWithTax != null ? String(it.priceWithTax) : '0',
    leadTimeDays: it.leadTimeDays ?? 7,
    isWinner: it.isWinner,
    remark: it.remark || '',
  }))
  if (!form.items.length) form.items = [emptyLine()]
}

async function openDetailById(id: string, edit = false) {
  drawerVisible.value = true
  drawerLoading.value = true
  readonlyMode.value = !edit
  try {
    const d = await getQuote(id)
    applyDetail(d)
  } finally {
    drawerLoading.value = false
  }
}

async function handleSave(autoConfirm = false) {
  if (!form.supplierId) {
    ElMessage.warning('请选择供应商')
    return
  }
  const validItems = form.items.filter((i) => i.itemId)
  if (!validItems.length) {
    ElMessage.warning('请至少填写一条报价明细')
    return
  }
  if (autoConfirm) {
    const hasZero = validItems.some((i) => Number(i.priceWithTax || 0) <= 0 && Number(i.price || 0) <= 0)
    if (hasZero) {
      ElMessage.warning('存在单价为 0 的物料行，请填写有效报价后再确认')
      return
    }
  }
  saving.value = true
  try {
    const payload = {
      rfqId: form.rfqId || null,
      supplierId: form.supplierId,
      quoteDate: form.quoteDate ? `${form.quoteDate}T00:00:00Z` : undefined,
      validFrom: form.validFrom ? `${form.validFrom}T00:00:00Z` : undefined,
      validTo: form.validTo ? `${form.validTo}T00:00:00Z` : null,
      currencyCode: form.currencyCode,
      exchangeRate: form.exchangeRate || '1',
      taxIncluded: form.taxIncluded,
      remark: form.remark.trim(),
      autoConfirm,
      items: validItems.map((i) => ({
        rfqItemId: i.rfqItemId || null,
        itemId: i.itemId,
        unitId: i.unitId || itemMap.value.get(i.itemId)?.baseUnitId || '',
        qty: i.qty || '1',
        minQty: i.minQty || '1',
        price: i.price || '0',
        taxRate: i.taxRate || '13',
        priceWithTax: i.priceWithTax || '0',
        leadTimeDays: i.leadTimeDays || 0,
        remark: i.remark.trim(),
      })),
    }
    const saved = editingId.value ? await updateQuote(editingId.value, payload) : await createQuote(payload)
    ElMessage.success(
      autoConfirm
        ? `报价单 ${saved.billNo} 已保存并确认`
        : editingId.value
          ? '报价单已更新'
          : '报价单已创建',
    )
    applyDetail(saved)
    readonlyMode.value = true
    await load()
  } finally {
    saving.value = false
  }
}

async function handlePushOrderFromQuote(row: PurQuote) {
  if (!row.rfqId) return
  await ElMessageBox.confirm(
    `确认将中标询价单 ${row.rfqBillNo || ''} 下推生成采购订单草稿？`,
    '下推采购订单',
    { confirmButtonText: '确认下推', cancelButtonText: '取消' },
  )
  const res = await pushRFQToOrder(row.rfqId)
  ElMessage.success(`已生成采购订单：${res.createdBillNos.join('、')}`)
}

async function handleConfirm(row: PurQuote) {
  await ElMessageBox.confirm(`确认供应商报价单 ${row.billNo}？确认后将参与询价单比价定标。`, '确认报价')
  await confirmQuote(row.id)
  ElMessage.success('报价单已确认')
  await load()
  if (drawerVisible.value && currentDetail.value?.id === row.id) await openDetailById(row.id)
}

async function handleReject(row: PurQuote) {
  const { value } = await ElMessageBox.prompt('请输入退回原因（可选）', `退回报价单 ${row.billNo}`)
  await rejectQuote(row.id, value || '')
  ElMessage.success('报价单已退回')
  await load()
  if (drawerVisible.value && currentDetail.value?.id === row.id) await openDetailById(row.id)
}

async function handleDelete(row: PurQuote) {
  await ElMessageBox.confirm(`确认删除报价单 ${row.billNo}？`, '删除确认', { type: 'warning' })
  await deleteQuote(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentDetail.value?.id === row.id) drawerVisible.value = false
  await load()
}

function openTrace(row: PurQuote) {
  traceBillId.value = row.id
  traceBillNo.value = row.billNo
  traceVisible.value = true
}

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', label: '报价单号', locked: true },
  { key: 'rfqBillNo', label: '关联询价单' },
  { key: 'supplier', label: '供应商' },
  { key: 'quoteDate', label: '报价日期' },
  { key: 'validRange', label: '报价有效期' },
  { key: 'totalAmountWithTax', label: '含税总额' },
  { key: 'quoteStatus', label: '报价状态' },
  { key: 'itemCount', label: '行数' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.quote.list', listColumnDefs)

type RowActionKey = 'edit' | 'confirm' | 'reject' | 'pushOrder' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurQuote) {
  const candidates: RowActionItem[] = []
  const editable = row.quoteStatus === 'draft' || row.quoteStatus === 'rejected'
  if (editable && hasPerm('pur:quote:edit')) candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  if (editable && hasPerm('pur:quote:confirm')) candidates.push({ key: 'confirm', label: '确认报价', type: 'success' })
  if (row.quoteStatus === 'confirmed' && hasPerm('pur:quote:confirm')) candidates.push({ key: 'reject', label: '退回', type: 'warning' })
  if (row.quoteStatus === 'awarded' && row.rfqId && hasPerm('pur:order:add')) {
    candidates.push({ key: 'pushOrder', label: '下推订单', type: 'success' })
  }
  candidates.push({ key: 'trace', label: '单据追溯', type: 'info' })
  if (editable && hasPerm('pur:quote:remove')) candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })

  const primaryOrder: RowActionKey[] = ['confirm', 'pushOrder', 'edit']
  const idx = candidates.findIndex((c) => primaryOrder.includes(c.key))
  const primary = idx >= 0 ? candidates.splice(idx, 1)[0] : null
  if (candidates.length === 1) return { primary, inlineExtra: candidates[0], more: [] }
  return { primary, inlineExtra: null, more: candidates }
}

const rowActionMap = computed(() => {
  const m = new Map<string, ReturnType<typeof getRowActionLayout>>()
  for (const r of rows.value) m.set(r.id, getRowActionLayout(r))
  return m
})

function rowActionsOf(row: PurQuote) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurQuote, key: RowActionKey) {
  switch (key) {
    case 'edit':
      void openDetailById(row.id, true)
      break
    case 'confirm':
      void handleConfirm(row)
      break
    case 'reject':
      void handleReject(row)
      break
    case 'pushOrder':
      void handlePushOrderFromQuote(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

onMounted(async () => {
  await Promise.all([loadMaster(), load()])
  if (typeof route.query.id === 'string' && route.query.id) {
    await openDetailById(route.query.id)
  } else if (typeof route.query.rfqId === 'string' && route.query.rfqId) {
    const supId = typeof route.query.supplierId === 'string' ? route.query.supplierId : undefined
    await openCreate(route.query.rfqId, supId)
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
        <el-form-item label="单号">
          <el-input v-model="query.billNo" clearable placeholder="报价单号 / 询价单号" style="width: 195px" @keyup.enter="load" @clear="load" />
        </el-form-item>
        <el-form-item label="供应商">
          <el-select v-model="query.supplierId" filterable clearable placeholder="全部供应商" style="width: 200px" @change="load">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 115px" @change="load">
            <el-option v-for="o in QUOTE_UNIFIED_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="load">查询</el-button>
          <el-button :icon="Refresh" @click="resetQuery">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:quote:add'" type="primary" :icon="Plus" @click="openCreate()">新增供应商报价</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="报价单号" width="180" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetailById(row.id)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('rfqBillNo')" label="关联询价单" width="165">
        <template #default="{ row }">
          <el-link v-if="row.rfqId" type="primary" underline="never" @click="router.push({ path: '/pur/rfq', query: { id: row.rfqId } })">
            {{ row.rfqBillNo || '查看询价单' }}
          </el-link>
          <span v-else class="text-gray-400">主动报价</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplier')" label="供应商" min-width="190" show-overflow-tooltip>
        <template #default="{ row }">{{ row.supplierCode }} {{ row.supplierName }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('quoteDate')" label="报价日期" width="110" align="center">
        <template #default="{ row }">{{ formatDate(row.quoteDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('validRange')" label="有效期" min-width="180" align="center">
        <template #default="{ row }">{{ formatDate(row.validFrom) }} ~ {{ row.validTo ? formatDate(row.validTo) : '长期' }}</template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('totalAmountWithTax')" label="含税总额" width="130" align="right">
        <template #default="{ row }">
          <span class="font-mono font-medium">{{ row.currencyCode }} {{ formatPrice(row.totalAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('quoteStatus')" label="状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('itemCount')" prop="itemCount" label="行数" width="65" align="center" />
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetailById(row.id)">详情</el-button>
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
            <el-dropdown v-if="rowActionsOf(row).more.length" trigger="click" @command="triggerRowAction(row, $event)">
              <el-button link type="primary">更多<el-icon class="el-icon--right"><ArrowDown /></el-icon></el-button>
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
      <DocFormDrawer
        v-model="drawerVisible"
        title="供应商报价单"
        :mode="drawerMode"
        :loading="drawerLoading"
        bill-type="pur_quote"
        :bill-id="currentDetail?.id || ''"
        :bill-no="form.billNo"
        :doc-status="currentDetail?.docStatus || ''"
        :badges="headerBadges"
        :source-ref="sourceRef"
        detail-tab-label="报价分录明细"
        :totals="totalBarItems"
        :audit-doc="currentDetail"
        :show-trace-tab="true"
        size="90%"
      >
        <template #toolbar>
          <template v-if="!readonlyMode">
            <el-button size="small" :loading="saving" @click="handleSave(false)">暂存草稿</el-button>
            <el-button
              v-perm="'pur:quote:confirm'"
              size="small"
              type="primary"
              :loading="saving"
              @click="handleSave(true)"
            >
              保存并确认
            </el-button>
          </template>
          <template v-else-if="currentDetail">
            <el-button
              v-if="currentDetail.quoteStatus === 'draft' || currentDetail.quoteStatus === 'rejected'"
              v-perm="'pur:quote:edit'"
              size="small"
              type="primary"
              plain
              @click="readonlyMode = false"
            >
              编辑
            </el-button>
            <el-button
              v-if="currentDetail.quoteStatus === 'draft' || currentDetail.quoteStatus === 'rejected'"
              v-perm="'pur:quote:confirm'"
              size="small"
              type="success"
              @click="handleConfirm(currentDetail)"
            >
              确认报价
            </el-button>
            <el-button
              v-if="currentDetail.quoteStatus === 'awarded' && currentDetail.rfqId"
              v-perm="'pur:order:add'"
              size="small"
              type="primary"
              @click="handlePushOrderFromQuote(currentDetail)"
            >
              下推采购订单
            </el-button>
          </template>
        </template>

        <template #header>
          <el-form :model="form" label-width="84px" size="small" :disabled="readonlyMode">
            <div class="grid grid-cols-1 gap-x-4 md:grid-cols-3">
              <el-form-item label="关联询价单">
                <el-select v-model="form.rfqId" filterable clearable placeholder="留空表示供应商主动报价" style="width: 100%" @change="onRFQChange">
                  <el-option v-for="r in activeRFQs" :key="r.id" :label="`${r.billNo} ${r.title}`" :value="r.id" />
                </el-select>
              </el-form-item>
              <el-form-item label="供应商" required>
                <el-select v-model="form.supplierId" filterable placeholder="选择供应商" style="width: 100%">
                  <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
                </el-select>
              </el-form-item>
              <el-form-item label="报价日期" required>
                <el-date-picker v-model="form.quoteDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
              </el-form-item>
              <el-form-item label="有效开始" required>
                <el-date-picker v-model="form.validFrom" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
              </el-form-item>
              <el-form-item label="有效截止">
                <el-date-picker v-model="form.validTo" type="date" clearable value-format="YYYY-MM-DD" style="width: 100%" />
              </el-form-item>
              <el-form-item v-if="canViewPurPrice" label="币别 / 口径">
                <div class="flex w-full items-center gap-2">
                  <el-select v-model="form.currencyCode" style="width: 110px">
                    <el-option v-for="c in currencies" :key="c.currencyCode" :label="c.currencyCode" :value="c.currencyCode" />
                  </el-select>
                  <TaxModeSwitch v-model="form.taxIncluded" :perm="ERP_FIELD_PERMS.PUR_PRICE" :disabled="readonlyMode" label="" @change="onTaxModeChange" />
                </div>
              </el-form-item>
              <el-form-item label="备注" class="md:col-span-3">
                <el-input v-model="form.remark" placeholder="供应商报价条款、运费说明等" />
              </el-form-item>
            </div>
          </el-form>
        </template>

        <template #detail-toolbar>
          <el-button v-if="!readonlyMode" type="primary" plain size="small" @click="form.items.push(emptyLine())">
            + 新增报价物料
          </el-button>
        </template>

        <el-table :data="form.items" border stripe size="small">
          <el-table-column type="index" label="#" width="45" align="center" />
          <el-table-column label="物料" min-width="220">
            <template #default="{ row }">
              <el-select v-if="!readonlyMode" v-model="row.itemId" filterable placeholder="选择物料" style="width: 100%" @change="onItemChange(row)">
                <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
              </el-select>
              <div v-else>
                {{ itemMap.get(row.itemId)?.itemCode }} {{ itemMap.get(row.itemId)?.itemName }}
                <el-tag v-if="row.isWinner" type="success" size="small" class="ml-1">中标</el-tag>
              </div>
            </template>
          </el-table-column>
          <el-table-column label="报价数量" width="100" align="right">
            <template #default="{ row }">
              <el-input v-if="!readonlyMode" v-model="row.qty" size="small" />
              <span v-else class="tabular-nums">{{ formatQty(row.qty) }}</span>
            </template>
          </el-table-column>
          <el-table-column label="起订量(≥)" width="90" align="right">
            <template #default="{ row }">
              <el-input v-if="!readonlyMode" v-model="row.minQty" size="small" />
              <span v-else class="tabular-nums">{{ formatQty(row.minQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" label="未税单价" width="110" align="right">
            <template #default="{ row, $index }">
              <el-input v-if="!readonlyMode && !form.taxIncluded" v-model="row.price" size="small" @change="recalcLine(row, false)" />
              <span v-else class="font-mono text-gray-600">{{ formatPrice(linePricing.lines[$index]?.price ?? row.price) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" label="税率%" width="80" align="right">
            <template #default="{ row }">
              <el-input v-if="!readonlyMode" v-model="row.taxRate" size="small" @change="recalcLine(row, form.taxIncluded)" />
              <span v-else>{{ row.taxRate }}%</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" label="含税单价" width="110" align="right">
            <template #default="{ row, $index }">
              <el-input v-if="!readonlyMode && form.taxIncluded" v-model="row.priceWithTax" size="small" @change="recalcLine(row, true)" />
              <span v-else class="font-mono font-medium text-blue-600">{{ formatPrice(linePricing.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" label="未税金额" width="105" align="right">
            <template #default="{ $index }">
              <span class="font-mono">{{ formatMoney(linePricing.lines[$index]?.amount) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" label="税额" width="90" align="right">
            <template #default="{ $index }">
              <span class="font-mono text-gray-500">{{ formatMoney(linePricing.lines[$index]?.taxAmount) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" label="含税金额" width="110" align="right">
            <template #default="{ $index }">
              <span class="font-mono font-medium text-blue-600">{{ formatMoney(linePricing.lines[$index]?.amountWithTax) }}</span>
            </template>
          </el-table-column>
          <el-table-column label="交期(天)" width="85" align="center">
            <template #default="{ row }">
              <el-input-number v-if="!readonlyMode" v-model="row.leadTimeDays" :min="0" :controls="false" size="small" style="width: 68px" />
              <span v-else>{{ row.leadTimeDays }} 天</span>
            </template>
          </el-table-column>
          <el-table-column label="备注" min-width="120">
            <template #default="{ row }">
              <el-input v-if="!readonlyMode" v-model="row.remark" size="small" />
              <span v-else>{{ row.remark || '-' }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="!readonlyMode" label="操作" width="95" align="center" fixed="right">
            <template #default="{ $index }">
              <el-button link type="primary" size="small" @click="addTierLine($index)">+阶梯</el-button>
              <el-button link type="danger" size="small" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
            </template>
          </el-table-column>
        </el-table>
      </DocFormDrawer>

      <DocTraceDrawer v-model="traceVisible" bill-type="pur_quote" :bill-id="traceBillId" :bill-no="traceBillNo" />
    </template>
  </ListPageLayout>
</template>
