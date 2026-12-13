<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { calcDocPricing, toRfc3339Date, useFieldPerm } from '@/erp-kit'
import {
  listCurrencies,
  listItems,
  listPaymentTerms,
  listSuppliers,
  listTaxRates,
  unwrapList,
  type MdmCurrency,
  type MdmItem,
  type MdmPaymentTerm,
  type MdmSupplier,
  type MdmTaxRate,
} from '@/modules/mdm/api'
import {
  addDaysStr,
  confirmQuote,
  createQuote,
  deleteQuote,
  formatDate,
  formatDateTime,
  formatMoney,
  formatPrice,
  formatQty,
  getQuote,
  getRfq,
  gradeTagType,
  listQuotes,
  listRfqs,
  metaOf,
  QUOTE_STATUS_OPTIONS,
  todayStr,
  toNumber,
  updateQuote,
  type PurQuote,
  type PurQuoteItem,
  type PurRfq,
} from '../../api'

const route = useRoute()
const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const rfqs = ref<PurRfq[]>([])
const rfqMap = computed(() => {
  const m = new Map<string, PurRfq>()
  for (const r of rfqs.value) m.set(r.id, r)
  return m
})
const suppliers = ref<MdmSupplier[]>([])
const items = ref<MdmItem[]>([])
const currencies = ref<MdmCurrency[]>([])
const taxRates = ref<MdmTaxRate[]>([])
const paymentTerms = ref<MdmPaymentTerm[]>([])

const supplierMap = computed(() => {
  const m = new Map<string, MdmSupplier>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const paymentTermMap = computed(() => {
  const m = new Map<string, MdmPaymentTerm>()
  for (const pt of paymentTerms.value) m.set(pt.id, pt)
  return m
})

const defaultTaxRate = computed(() => {
  const found = taxRates.value.find((t) => t.isDefault)
  return found ? String(found.rate) : '13'
})

const initialRfqId = typeof route.query.rfqId === 'string' ? route.query.rfqId : ''

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  PurQuote,
  { rfqId: string; supplierId: string; billNo: string; status: string }
>(listQuotes, {
  rfqId: initialRfqId,
  supplierId: '',
  billNo: '',
  status: '',
})

const drawerVisible = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const readonlyMode = ref(false)
const rfqCandidateSupplierIds = ref<string[]>([])

interface EditableQuoteLine extends PurQuoteItem {
  qty: string
  price: string
  taxRate: string
  priceWithTax: string
  amount: string
  taxAmount: string
  amountWithTax: string
}

const form = reactive({
  id: '',
  billNo: '',
  rfqId: '',
  supplierId: '',
  quoteDate: todayStr(),
  validUntil: addDaysStr(30),
  currencyCode: 'CNY',
  taxIncluded: true,
  paymentTermId: '' as string | null,
  leadTimeDays: 7,
  remark: '',
  items: [] as EditableQuoteLine[],
})

const orderedSuppliers = computed(() => {
  if (!rfqCandidateSupplierIds.value.length) return suppliers.value
  const candSet = new Set(rfqCandidateSupplierIds.value)
  const inCand = suppliers.value.filter((s) => candSet.has(s.id))
  const others = suppliers.value.filter((s) => !candSet.has(s.id))
  return [...inCand, ...others]
})

const docTotals = computed(() =>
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

function emptyLine(): EditableQuoteLine {
  return {
    rfqItemId: null,
    itemId: '',
    itemCode: '',
    itemName: '',
    spec: '',
    unitName: '',
    rfqQty: '0',
    qty: '1',
    price: '0',
    taxRate: defaultTaxRate.value,
    priceWithTax: '0',
    amount: '0',
    taxAmount: '0',
    amountWithTax: '0',
    leadTimeDays: form.leadTimeDays || 7,
    remark: '',
  }
}

function recalcLine(line: EditableQuoteLine, useTaxIncluded = form.taxIncluded) {
  const res = calcDocPricing({
    taxIncluded: useTaxIncluded,
    lines: [
      {
        qty: line.qty || '0',
        price: line.price || '0',
        priceWithTax: line.priceWithTax || '0',
        taxRate: line.taxRate || '0',
      },
    ],
  })
  const calc = res.lines[0]
  if (calc) {
    line.price = calc.price
    line.priceWithTax = calc.priceWithTax
    line.amount = calc.amount
    line.taxAmount = calc.taxAmount
    line.amountWithTax = calc.amountWithTax
  }
}

function recalcAllLines() {
  for (const line of form.items) {
    recalcLine(line, form.taxIncluded)
  }
}

function applyDefaultLeadTime() {
  for (const line of form.items) {
    line.leadTimeDays = form.leadTimeDays
  }
}

function onSupplierChange(supplierId: string) {
  const sup = supplierMap.value.get(supplierId)
  if (!sup) return
  if (sup.currencyCode) form.currencyCode = sup.currencyCode
  if (sup.paymentTermId) form.paymentTermId = sup.paymentTermId
}

async function onRfqChange(rfqId: string) {
  rfqCandidateSupplierIds.value = []
  if (!rfqId) return
  const detail = await getRfq(rfqId)
  const supIds =
    detail.supplierIds && detail.supplierIds.length
      ? detail.supplierIds
      : (detail.suppliers || []).map((s) => s.supplierId)
  rfqCandidateSupplierIds.value = supIds
  const rawLines = detail.items || detail.lines || []
  if (rawLines.length) {
    form.items = rawLines.map((rl) => {
      const it = itemMap.value.get(rl.itemId)
      const refP = it?.refPurPrice ? String(it.refPurPrice) : '0'
      const line: EditableQuoteLine = {
        rfqItemId: rl.id || null,
        itemId: rl.itemId,
        itemCode: rl.itemCode || it?.itemCode || '',
        itemName: rl.itemName || it?.itemName || '',
        spec: rl.spec || it?.spec || '',
        unitName: rl.unitName || it?.baseUnitName || '',
        rfqQty: String(rl.qty ?? '0'),
        qty: String(rl.qty ?? '1'),
        price: refP,
        taxRate: defaultTaxRate.value,
        priceWithTax: '0',
        amount: '0',
        taxAmount: '0',
        amountWithTax: '0',
        leadTimeDays: form.leadTimeDays || it?.leadTimeDays || 7,
        remark: '',
      }
      recalcLine(line, false)
      return line
    })
  }
}

function onItemChange(line: EditableQuoteLine) {
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.itemCode = it.itemCode
  line.itemName = it.itemName
  line.spec = it.spec
  line.unitName = it.baseUnitName || ''
  if (toNumber(line.price) === 0 && toNumber(line.priceWithTax) === 0 && it.refPurPrice) {
    line.price = String(it.refPurPrice)
    recalcLine(line, false)
  }
}

function addLine() {
  form.items.push(emptyLine())
}

function removeLine(idx: number) {
  form.items.splice(idx, 1)
}

async function openCreate(presetRfqId = '') {
  isEdit.value = false
  readonlyMode.value = false
  rfqCandidateSupplierIds.value = []
  const baseCur = currencies.value.find((c) => c.isBase)?.currencyCode || 'CNY'
  Object.assign(form, {
    id: '',
    billNo: '',
    rfqId: presetRfqId || query.rfqId || '',
    supplierId: '',
    quoteDate: todayStr(),
    validUntil: addDaysStr(30),
    currencyCode: baseCur,
    taxIncluded: true,
    paymentTermId: null,
    leadTimeDays: 7,
    remark: '',
    items: [emptyLine()],
  })
  drawerVisible.value = true
  if (form.rfqId) {
    await onRfqChange(form.rfqId)
  }
}

async function openDetail(row: PurQuote, readonly: boolean) {
  isEdit.value = true
  readonlyMode.value = readonly
  rfqCandidateSupplierIds.value = []
  const detail = await getQuote(row.id)
  const rawLines = detail.items || detail.lines || []
  Object.assign(form, {
    id: detail.id,
    billNo: detail.billNo,
    rfqId: detail.rfqId || '',
    supplierId: detail.supplierId,
    quoteDate:
      formatDate(detail.billDate || detail.quoteDate) === '-'
        ? todayStr()
        : formatDate(detail.billDate || detail.quoteDate),
    validUntil:
      detail.validTo || detail.validUntil
        ? formatDate(detail.validTo || detail.validUntil)
        : '',
    currencyCode: detail.currencyCode || 'CNY',
    taxIncluded: detail.taxIncluded ?? true,
    paymentTermId: detail.paymentTermId || null,
    leadTimeDays: Number(detail.leadTimeDays ?? 7),
    remark: detail.remark || '',
    items: rawLines.map((l) => {
      const it = itemMap.value.get(l.itemId)
      const line: EditableQuoteLine = {
        ...l,
        itemCode: l.itemCode || it?.itemCode || '',
        itemName: l.itemName || it?.itemName || '',
        spec: l.spec || it?.spec || '',
        unitName: l.unitName || it?.baseUnitName || '',
        qty: String(l.qty ?? '1'),
        price: l.price !== null && l.price !== undefined ? String(l.price) : '0',
        taxRate: String(l.taxRate ?? defaultTaxRate.value),
        priceWithTax:
          l.priceWithTax !== null && l.priceWithTax !== undefined ? String(l.priceWithTax) : '0',
        amount: l.amount !== null && l.amount !== undefined ? String(l.amount) : '0',
        taxAmount: l.taxAmount !== null && l.taxAmount !== undefined ? String(l.taxAmount) : '0',
        amountWithTax:
          l.amountWithTax !== null && l.amountWithTax !== undefined ? String(l.amountWithTax) : '0',
        leadTimeDays: Number(l.leadTimeDays ?? detail.leadTimeDays ?? 7),
        remark: l.remark || '',
      }
      if (toNumber(line.amountWithTax) === 0 && (toNumber(line.price) > 0 || toNumber(line.priceWithTax) > 0)) {
        recalcLine(line, form.taxIncluded)
      }
      return line
    }),
  })
  if (!form.items.length && !readonly) form.items.push(emptyLine())
  drawerVisible.value = true
  if (detail.rfqId && !readonly) {
    getRfq(detail.rfqId)
      .then((rfqDetail) => {
        rfqCandidateSupplierIds.value =
          rfqDetail.supplierIds && rfqDetail.supplierIds.length
            ? rfqDetail.supplierIds
            : (rfqDetail.suppliers || []).map((s) => s.supplierId)
      })
      .catch(() => {})
  }
}

async function handleSave() {
  if (!form.supplierId) {
    ElMessage.warning('请选择报价供应商')
    return
  }
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning('请至少录入一条有效的物料报价明细')
    return
  }

  saving.value = true
  try {
    const payload = {
      rfqId: form.rfqId || null,
      supplierId: form.supplierId,
      billDate: toRfc3339Date(form.quoteDate) || toRfc3339Date(todayStr())!,
      validFrom: toRfc3339Date(form.quoteDate),
      validTo: toRfc3339Date(form.validUntil),
      currencyCode: form.currencyCode || 'CNY',
      taxIncluded: form.taxIncluded,
      paymentTermId: form.paymentTermId || null,
      leadTimeDays: Number(form.leadTimeDays || 0),
      remark: form.remark,
      items: validItems.map((l, idx) => ({
        lineNo: idx + 1,
        rfqItemId: l.rfqItemId || null,
        itemId: l.itemId,
        unitId: l.unitId || itemMap.value.get(l.itemId)?.baseUnitId || undefined,
        qty: String(l.qty),
        price: String(l.price || '0'),
        taxRate: String(l.taxRate || '0'),
        priceWithTax: String(l.priceWithTax || '0'),
        leadTimeDays: Number(l.leadTimeDays || form.leadTimeDays || 0),
        remark: l.remark || '',
      })),
    }
    if (isEdit.value) {
      await updateQuote(form.id, payload)
      ElMessage.success('供应商报价已更新')
    } else {
      await createQuote(payload)
      ElMessage.success('供应商报价已创建')
    }
    drawerVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleConfirm(row: PurQuote) {
  await ElMessageBox.confirm(
    `确认报价单「${row.billNo}」生效？确认后将参与比价定标矩阵评分与候选价聚合。`,
    '确认生效',
    { type: 'warning' },
  )
  await confirmQuote(row.id)
  ElMessage.success('报价单已确认生效')
  await load()
}

async function handleDelete(row: PurQuote) {
  await ElMessageBox.confirm(`确认删除草稿报价单「${row.billNo}」？`, '删除确认', {
    type: 'warning',
  })
  await deleteQuote(row.id)
  ElMessage.success('已删除')
  await load()
}

function goCompare(rfqId?: string | null) {
  router.push({ path: '/pur/compare', query: rfqId ? { rfqId } : {} })
}

async function loadOptions() {
  const [rfqRes, supRes, itemRes, curRes, taxRes, ptRes] = await Promise.all([
    listRfqs({ page: 1, pageSize: 200 }),
    listSuppliers({ page: 1, pageSize: 200 }),
    listItems({ page: 1, pageSize: 200 }),
    listCurrencies(),
    listTaxRates(),
    listPaymentTerms(),
  ])
  rfqs.value = unwrapList(rfqRes)
  suppliers.value = unwrapList(supRes)
  items.value = unwrapList(itemRes)
  currencies.value = unwrapList(curRes)
  taxRates.value = unwrapList(taxRes)
  paymentTerms.value = unwrapList(ptRes)
}

onMounted(async () => {
  await loadOptions()
  await load()
})

watch(
  () => route.query.rfqId,
  (val) => {
    if (route.path !== '/pur/quote') return
    const nextRfqId = typeof val === 'string' ? val : ''
    if (nextRfqId && nextRfqId !== query.rfqId) {
      query.rfqId = nextRfqId
      search()
    }
  },
)
</script>

<template>
  <div class="p-4 space-y-3">
    <el-card shadow="never">
      <el-form :inline="true" :model="query" class="flex flex-wrap items-center gap-y-2">
        <el-form-item label="关联询价单">
          <el-select
            v-model="query.rfqId"
            clearable
            filterable
            placeholder="全部询价单"
            style="width: 210px"
          >
            <el-option
              v-for="r in rfqs"
              :key="r.id"
              :label="`${r.billNo} ${r.title}`"
              :value="r.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="供应商">
          <el-select
            v-model="query.supplierId"
            clearable
            filterable
            placeholder="全部供应商"
            style="width: 190px"
          >
            <el-option
              v-for="s in suppliers"
              :key="s.id"
              :label="`${s.supplierCode} ${s.supplierName}`"
              :value="s.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="报价单号">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="QT 单号"
            style="width: 150px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 115px">
            <el-option
              v-for="opt in QUOTE_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          <el-button v-perm="'pur:quote:add'" type="primary" @click="openCreate()">
            录入供应商报价
          </el-button>
          <el-button
            v-if="query.rfqId"
            type="success"
            plain
            @click="goCompare(query.rfqId)"
          >
            进入货比三家定标矩阵
          </el-button>
        </div>
        <el-text type="info" size="small">
          确认生效的报价单将自动进入比价定标矩阵，并在有效期内作为候选供应商参考价
        </el-text>
      </div>

      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column prop="billNo" label="报价单号" min-width="150" fixed="left" />
        <el-table-column label="关联询价单" min-width="155" show-overflow-tooltip>
          <template #default="{ row }">
            <span>{{ row.rfqBillNo || (row.rfqId ? rfqMap.get(row.rfqId)?.billNo : '') || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column label="报价供应商" min-width="200" show-overflow-tooltip>
          <template #default="{ row }">
            <span>{{ row.supplierName || supplierMap.get(row.supplierId)?.supplierName || '-' }}</span>
            <el-tag
              v-if="row.supplierGrade || supplierMap.get(row.supplierId)?.grade"
              :type="gradeTagType(row.supplierGrade || supplierMap.get(row.supplierId)?.grade)"
              size="small"
              class="ml-1"
            >
              {{ row.supplierGrade || supplierMap.get(row.supplierId)?.grade }}级
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="报价日期" width="105" align="center">
          <template #default="{ row }">{{ formatDate(row.billDate || row.quoteDate) }}</template>
        </el-table-column>
        <el-table-column label="有效期至" width="105" align="center">
          <template #default="{ row }">{{ formatDate(row.validTo || row.validUntil) }}</template>
        </el-table-column>
        <el-table-column label="交期" width="75" align="center">
          <template #default="{ row }">{{ row.leadTimeDays ?? '-' }} 天</template>
        </el-table-column>
        <el-table-column label="付款条件" min-width="115" show-overflow-tooltip>
          <template #default="{ row }">
            {{
              row.paymentTermName ||
              (row.paymentTermId ? paymentTermMap.get(row.paymentTermId)?.termName : '-') ||
              '-'
            }}
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="未税总额" width="120" align="right">
          <template #default="{ row }">
            <span class="font-mono">{{ formatMoney(row.totalAmount ?? row.amount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="含税总额" width="120" align="right">
          <template #default="{ row }">
            <span class="font-mono font-medium text-blue-600">
              {{ formatMoney(row.totalAmountWithTax ?? row.amountWithTax) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="90" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(QUOTE_STATUS_OPTIONS, row.quoteStatus || row.status).tagType" size="small">
              {{ metaOf(QUOTE_STATUS_OPTIONS, row.quoteStatus || row.status).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="确认时间" width="155">
          <template #default="{ row }">{{ formatDateTime(row.confirmedAt) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="230" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openDetail(row, true)">
              查看
            </el-button>
            <el-button
              v-if="(row.quoteStatus || row.status) === 'draft'"
              v-perm="'pur:quote:edit'"
              link
              type="primary"
              size="small"
              @click="openDetail(row, false)"
            >
              编辑
            </el-button>
            <el-button
              v-if="(row.quoteStatus || row.status) === 'draft'"
              v-perm="'pur:quote:confirm'"
              link
              type="success"
              size="small"
              @click="handleConfirm(row)"
            >
              确认生效
            </el-button>
            <el-button
              v-if="row.rfqId && (row.quoteStatus || row.status) === 'confirmed'"
              link
              type="success"
              size="small"
              @click="goCompare(row.rfqId)"
            >
              去比价
            </el-button>
            <el-button
              v-if="(row.quoteStatus || row.status) === 'draft'"
              v-perm="'pur:quote:remove'"
              link
              type="danger"
              size="small"
              @click="handleDelete(row)"
            >
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="mt-3 flex justify-end">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[20, 50, 100]"
          layout="total, sizes, prev, pager, next"
          @change="load"
        />
      </div>
    </el-card>

    <el-drawer
      v-model="drawerVisible"
      :title="
        readonlyMode
          ? `供应商报价详情 - ${form.billNo}`
          : isEdit
            ? `编辑供应商报价 - ${form.billNo}`
            : '录入供应商报价'
      "
      size="86%"
      destroy-on-close
    >
      <el-form :model="form" label-width="95px" :disabled="readonlyMode">
        <el-row :gutter="16">
          <el-col :span="8">
            <el-form-item label="关联询价单">
              <el-select
                v-model="form.rfqId"
                clearable
                filterable
                placeholder="选择询价单自动带出明细"
                style="width: 100%"
                @change="onRfqChange"
              >
                <el-option
                  v-for="r in rfqs"
                  :key="r.id"
                  :label="`${r.billNo} ${r.title}`"
                  :value="r.id"
                />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="报价供应商" required>
              <el-select
                v-model="form.supplierId"
                filterable
                placeholder="选择供应商"
                style="width: 100%"
                @change="onSupplierChange"
              >
                <el-option
                  v-for="s in orderedSuppliers"
                  :key="s.id"
                  :label="`${rfqCandidateSupplierIds.includes(s.id) ? '[受邀] ' : ''}${s.supplierCode} ${s.supplierName} (${s.grade || '-'}级)`"
                  :value="s.id"
                />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="计价方式">
              <el-switch
                v-model="form.taxIncluded"
                active-text="按含税单价录入"
                inactive-text="按未税单价录入"
                @change="recalcAllLines"
              />
            </el-form-item>
          </el-col>
        </el-row>

        <el-row :gutter="16">
          <el-col :span="6">
            <el-form-item label="报价日期" required>
              <el-date-picker
                v-model="form.quoteDate"
                type="date"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
          <el-col :span="6">
            <el-form-item label="有效期至">
              <el-date-picker
                v-model="form.validUntil"
                type="date"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
          <el-col :span="6">
            <el-form-item label="付款条件">
              <el-select
                v-model="form.paymentTermId"
                clearable
                filterable
                placeholder="选择付款条件"
                style="width: 100%"
              >
                <el-option
                  v-for="pt in paymentTerms"
                  :key="pt.id"
                  :label="`${pt.termCode} ${pt.termName}`"
                  :value="pt.id"
                />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="6">
            <el-form-item label="默认交期(天)">
              <div class="flex items-center gap-2 w-full">
                <el-input-number
                  v-model="form.leadTimeDays"
                  :min="0"
                  :max="365"
                  :controls="false"
                  style="width: 90px"
                />
                <el-button
                  v-if="!readonlyMode"
                  link
                  type="primary"
                  size="small"
                  @click="applyDefaultLeadTime"
                >
                  应用到全部行
                </el-button>
              </div>
            </el-form-item>
          </el-col>
        </el-row>

        <el-row :gutter="16">
          <el-col :span="6">
            <el-form-item label="币种">
              <el-select v-model="form.currencyCode" style="width: 100%">
                <el-option
                  v-for="c in currencies"
                  :key="c.currencyCode"
                  :label="`${c.currencyCode} ${c.currencyName}`"
                  :value="c.currencyCode"
                />
                <el-option v-if="!currencies.length" label="CNY 人民币" value="CNY" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="18">
            <el-form-item label="备注">
              <el-input v-model="form.remark" placeholder="运费承担、质保条款、交货地点等说明" />
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>

      <div class="mb-2 mt-1 flex flex-wrap items-center justify-between gap-2">
        <span class="font-medium text-sm">报价明细</span>
        <div class="flex items-center gap-4">
          <div v-if="canViewPurPrice" class="text-xs text-gray-600 flex items-center gap-3">
            <span>
              未税总额：<b class="font-mono text-gray-900">{{ formatMoney(docTotals.amount) }}</b>
            </span>
            <span>
              税额：<b class="font-mono text-gray-900">{{ formatMoney(docTotals.taxAmount) }}</b>
            </span>
            <span>
              含税总额：<b class="font-mono text-blue-600 text-sm">{{ formatMoney(docTotals.amountWithTax) }}</b>
            </span>
          </div>
          <el-button v-if="!readonlyMode" type="primary" plain size="small" @click="addLine">
            + 新增行
          </el-button>
        </div>
      </div>

      <el-table :data="form.items" border size="small">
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
        <el-table-column label="单位" width="65" align="center">
          <template #default="{ row }">
            {{ row.unitName || itemMap.get(row.itemId)?.baseUnitName || '-' }}
          </template>
        </el-table-column>
        <el-table-column label="报价数量" width="105" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.qty"
              size="small"
              @change="recalcLine(row)"
            />
            <span v-else>{{ formatQty(row.qty) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="税率%" width="80" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.taxRate"
              size="small"
              @change="recalcLine(row)"
            />
            <span v-else>{{ row.taxRate }}%</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="未税单价" width="115" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode && !form.taxIncluded"
              v-model="row.price"
              size="small"
              @change="recalcLine(row, false)"
            />
            <span v-else class="font-mono">{{ formatPrice(row.price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="含税单价" width="115" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode && form.taxIncluded"
              v-model="row.priceWithTax"
              size="small"
              @change="recalcLine(row, true)"
            />
            <span v-else class="font-mono font-medium text-blue-600">
              {{ formatPrice(row.priceWithTax) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="未税小计" width="110" align="right">
          <template #default="{ row }">
            <span class="font-mono">{{ formatMoney(row.amount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="含税小计" width="115" align="right">
          <template #default="{ row }">
            <span class="font-mono font-semibold text-blue-700">
              {{ formatMoney(row.amountWithTax) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="交期(天)" width="85" align="center">
          <template #default="{ row }">
            <el-input-number
              v-if="!readonlyMode"
              v-model="row.leadTimeDays"
              :min="0"
              :max="365"
              :controls="false"
              size="small"
              style="width: 65px"
            />
            <span v-else>{{ row.leadTimeDays }} 天</span>
          </template>
        </el-table-column>
        <el-table-column label="备注" min-width="110">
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
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer>
        <div class="flex justify-end gap-2">
          <el-button @click="drawerVisible = false">取消</el-button>
          <el-button v-if="!readonlyMode" type="primary" :loading="saving" @click="handleSave">
            保存
          </el-button>
        </div>
      </template>
    </el-drawer>
  </div>
</template>
