<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import {
  calcDocPricing,
  DocTraceDrawer,
  ImpExpDialog,
  TaskPreviewPanel,
  useFieldPerm,
} from '@/erp-kit'
import {
  listCurrencies,
  listItems,
  listSuppliers,
  listTaxRates,
  listWarehouses,
  unwrapList,
  type MdmCurrency,
  type MdmItem,
  type MdmSupplier,
  type MdmTaxRate,
  type MdmWarehouse,
} from '@/modules/mdm/api'
import { exportProvider } from '@/modules/impexp/api'
import {
  addDaysStr,
  auditOrder,
  closeOrder,
  createOrder,
  deleteOrder,
  DOC_STATUS_OPTIONS,
  EXEC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getOrder,
  listOrders,
  metaOf,
  previewPurchaseTask,
  pushOrderToReceipt,
  reopenOrder,
  todayStr,
  unauditOrder,
  updateOrder,
  type PurOrder,
  type PurPreviewResp,
} from '../../api'

const { canViewPurPrice } = useFieldPerm()

const suppliers = ref<MdmSupplier[]>([])
const warehouses = ref<MdmWarehouse[]>([])
const items = ref<MdmItem[]>([])
const currencies = ref<MdmCurrency[]>([])
const taxRates = ref<MdmTaxRate[]>([])

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const defaultTaxRate = computed(() => {
  const found = taxRates.value.find((t) => t.isDefault)
  return found ? String(found.rate) : '13'
})

const {
  list: rows,
  total,
  loading,
  page,
  pageSize,
  query,
  load: refresh,
  search,
  reset,
} = useTable<PurOrder>(listOrders, {
  billNo: '',
  supplierId: '',
  docStatus: '',
  execStatus: '',
})

async function loadRefs() {
  const [supRes, whRes, itemRes, curRes, trRes] = await Promise.all([
    listSuppliers({ page: 1, pageSize: 500 }),
    listWarehouses(),
    listItems({ page: 1, pageSize: 500 }),
    listCurrencies(),
    listTaxRates(),
  ])
  suppliers.value = unwrapList<MdmSupplier>(supRes)
  warehouses.value = unwrapList<MdmWarehouse>(whRes)
  items.value = unwrapList<MdmItem>(itemRes)
  currencies.value = unwrapList<MdmCurrency>(curRes)
  taxRates.value = unwrapList<MdmTaxRate>(trRes)
}

onMounted(() => {
  loadRefs()
  refresh()
})

// ==================== 编辑 / 详情抽屉 + 实时采购任务预览 ====================

interface FormLine {
  itemId: string
  unitId: string
  qty: string
  price: string
  taxRate: string
  priceWithTax: string
  discountRate: string
  expectedDate: string
  remark: string
}

const drawerVisible = ref(false)
const drawerMode = ref<'create' | 'edit' | 'view'>('create')
const saving = ref(false)
const editingId = ref('')
const currentOrder = ref<PurOrder | null>(null)
const latestPreview = ref<PurPreviewResp | null>(null)

const form = reactive({
  billDate: todayStr(),
  supplierId: '',
  warehouseId: '',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  expectedDate: addDaysStr(7),
  extraFee: '0',
  remark: '',
  items: [] as FormLine[],
})

function emptyLine(): FormLine {
  return {
    itemId: '',
    unitId: '',
    qty: '1',
    price: '0',
    taxRate: defaultTaxRate.value,
    priceWithTax: '0',
    discountRate: '0',
    expectedDate: form.expectedDate || addDaysStr(7),
    remark: '',
  }
}

function openCreate() {
  drawerMode.value = 'create'
  editingId.value = ''
  currentOrder.value = null
  latestPreview.value = null
  Object.assign(form, {
    billDate: todayStr(),
    supplierId: '',
    warehouseId: warehouses.value[0]?.id || '',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    expectedDate: addDaysStr(7),
    extraFee: '0',
    remark: '',
    items: [emptyLine()],
  })
  drawerVisible.value = true
}

async function openDetail(row: PurOrder, mode: 'edit' | 'view') {
  drawerMode.value = mode
  editingId.value = row.id
  latestPreview.value = null
  const detail = await getOrder(row.id)
  currentOrder.value = detail
  Object.assign(form, {
    billDate: formatDate(detail.billDate),
    supplierId: detail.supplierId,
    warehouseId: detail.warehouseId || '',
    currencyCode: detail.currencyCode || 'CNY',
    exchangeRate: String(detail.exchangeRate || '1'),
    taxIncluded: detail.taxIncluded,
    expectedDate: detail.expectedDate ? formatDate(detail.expectedDate) : '',
    extraFee: String(detail.extraFee || '0'),
    remark: detail.remark || '',
    items: (detail.items || []).map((it) => ({
      itemId: it.itemId,
      unitId: it.unitId || '',
      qty: String(it.qty || '1'),
      price: String(it.price ?? '0'),
      taxRate: String(it.taxRate ?? defaultTaxRate.value),
      priceWithTax: String(it.priceWithTax ?? '0'),
      discountRate: String(it.discountRate ?? '0'),
      expectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
      remark: it.remark || '',
    })),
  })
  if (!form.items.length) form.items.push(emptyLine())
  drawerVisible.value = true
}

function onCurrencyChange(code: string) {
  const cur = currencies.value.find((c) => c.currencyCode === code)
  form.exchangeRate = cur ? String(cur.exchangeRate) : '1'
}

function onItemChange(line: FormLine) {
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.unitId = info.baseUnitId || ''
  if (info.refPurPrice && Number(line.price) === 0 && Number(line.priceWithTax) === 0) {
    line.price = String(info.refPurPrice)
    const tr = Number(line.taxRate || 0)
    line.priceWithTax = (Number(info.refPurPrice) * (1 + tr / 100)).toFixed(4)
  }
}

const localPricing = computed(() => {
  try {
    return calcDocPricing({
      taxIncluded: form.taxIncluded,
      exchangeRate: form.exchangeRate || '1',
      lines: form.items.map((l) => ({
        qty: l.qty || '0',
        price: l.price || '0',
        priceWithTax: l.priceWithTax || '0',
        taxRate: l.taxRate || '0',
        discountRate: l.discountRate || '0',
      })),
    })
  } catch {
    return null
  }
})

// 传给 TaskPreviewPanel 的防抖入参
const previewPayload = computed(() => {
  const validLines = form.items
    .filter((l) => l.itemId && Number(l.qty) > 0)
    .map((l) => ({
      itemId: l.itemId,
      unitId: l.unitId || undefined,
      qty: l.qty,
      price: l.price || '0',
      taxRate: l.taxRate || '0',
      priceWithTax: l.priceWithTax || '0',
      discountRate: l.discountRate || '0',
      warehouseId: form.warehouseId || undefined,
    }))
  return {
    supplierId: form.supplierId || undefined,
    warehouseId: form.warehouseId || undefined,
    billDate: form.billDate ? `${form.billDate}T00:00:00Z` : undefined,
    currencyCode: form.currencyCode,
    exchangeRate: form.exchangeRate || '1',
    taxIncluded: form.taxIncluded,
    extraFee: form.extraFee || '0',
    hasCompare: Boolean(currentOrder.value?.hasCompare),
    lines: validLines,
  }
})

async function fetchPreview(payload: typeof previewPayload.value) {
  if (!payload.lines.length) {
    latestPreview.value = null
    return {
      totalAmount: '0.00',
      totalTax: '0.00',
      totalWithTax: '0.00',
      alerts: [],
    }
  }
  const res = await previewPurchaseTask(payload)
  latestPreview.value = res
  return res
}

async function handleSave() {
  if (!form.supplierId) {
    ElMessage.warning('请选择供应商')
    return
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效采购明细')
    return
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      supplierId: form.supplierId,
      warehouseId: form.warehouseId || null,
      currencyCode: form.currencyCode,
      exchangeRate: form.exchangeRate || '1',
      taxIncluded: form.taxIncluded,
      expectedDate: form.expectedDate ? `${form.expectedDate}T00:00:00Z` : null,
      extraFee: form.extraFee || '0',
      remark: form.remark,
      items: validLines.map((l) => ({
        itemId: l.itemId,
        unitId: l.unitId || undefined,
        qty: l.qty,
        price: l.price || '0',
        taxRate: l.taxRate || '0',
        priceWithTax: l.priceWithTax || '0',
        discountRate: l.discountRate || '0',
        expectedDate: l.expectedDate ? `${l.expectedDate}T00:00:00Z` : null,
        remark: l.remark,
      })),
    }
    if (drawerMode.value === 'create') {
      await createOrder(payload)
      ElMessage.success('采购订单创建成功')
    } else {
      await updateOrder(editingId.value, payload)
      ElMessage.success('采购订单已更新')
    }
    drawerVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: PurOrder) {
  await ElMessageBox.confirm(`确认审核采购订单「${row.billNo}」？审核后将纳入在途供应。`, '审核确认')
  await auditOrder(row.id)
  ElMessage.success('审核成功')
  refresh()
}

async function handleUnaudit(row: PurOrder) {
  await ElMessageBox.confirm(`确认反审核采购订单「${row.billNo}」？`, '反审核确认')
  await unauditOrder(row.id)
  ElMessage.success('已反审核')
  refresh()
}

async function handleClose(row: PurOrder) {
  const { value } = await ElMessageBox.prompt('请输入关闭原因（选填）', `关闭采购订单 ${row.billNo}`, {
    inputPlaceholder: '例如：供应商尾料不再交货',
  })
  await closeOrder(row.id, { reason: value || '' })
  ElMessage.success('订单已关闭')
  refresh()
}

async function handleReopen(row: PurOrder) {
  await reopenOrder(row.id)
  ElMessage.success('订单已重新打开')
  refresh()
}

async function handleDelete(row: PurOrder) {
  await ElMessageBox.confirm(`确认删除草稿采购订单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteOrder(row.id)
  ElMessage.success('已删除')
  refresh()
}

// ==================== 下推采购入库单 ====================

const pushDialogVisible = ref(false)
const pushOrderRow = ref<PurOrder | null>(null)
const pushForm = reactive({
  warehouseId: '',
  billDate: todayStr(),
  remark: '',
})
const pushing = ref(false)

function openPushReceipt(row: PurOrder) {
  pushOrderRow.value = row
  pushForm.warehouseId = row.warehouseId || warehouses.value[0]?.id || ''
  pushForm.billDate = todayStr()
  pushForm.remark = `由采购订单 ${row.billNo} 下推入库`
  pushDialogVisible.value = true
}

async function confirmPushReceipt() {
  if (!pushOrderRow.value) return
  if (!pushForm.warehouseId) {
    ElMessage.warning('请选择收货仓库')
    return
  }
  pushing.value = true
  try {
    const grn = await pushOrderToReceipt(pushOrderRow.value.id, {
      warehouseId: pushForm.warehouseId,
      billDate: `${pushForm.billDate}T00:00:00Z`,
      remark: pushForm.remark,
    })
    ElMessage.success(`已生成采购入库单草稿：${grn.billNo}`)
    pushDialogVisible.value = false
    refresh()
  } finally {
    pushing.value = false
  }
}

// ==================== 追溯与导入导出 ====================

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurOrder) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const importVisible = ref(false)
async function handleExport() {
  await exportProvider('pur.order', { docStatus: query.docStatus || '' })
  ElMessage.success('导出任务已完成')
}
</script>

<template>
  <div class="space-y-4 p-4">
    <!-- 顶部查询栏 -->
    <el-card shadow="never">
      <el-form :inline="true" :model="query" class="flex flex-wrap items-center gap-y-2">
        <el-form-item label="订单号">
          <el-input v-model="query.billNo" placeholder="PO..." clearable style="width: 170px" />
        </el-form-item>
        <el-form-item label="供应商">
          <el-select v-model="query.supplierId" placeholder="全部供应商" clearable filterable style="width: 180px">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="审批状态">
          <el-select v-model="query.docStatus" placeholder="全部" clearable style="width: 120px">
            <el-option v-for="o in DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="执行状态">
          <el-select v-model="query.execStatus" placeholder="全部" clearable style="width: 120px">
            <el-option v-for="o in EXEC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
        </el-form-item>
        <div class="ml-auto flex gap-2">
          <el-button v-perm="'pur:order:import'" @click="importVisible = true">导入</el-button>
          <el-button v-perm="'pur:order:export'" @click="handleExport">导出</el-button>
          <el-button v-perm="'pur:order:add'" type="primary" @click="openCreate">新建采购订单</el-button>
        </div>
      </el-form>
    </el-card>

    <!-- 采购订单表格 -->
    <el-card shadow="never">
      <el-table v-loading="loading" :data="rows" border stripe>
        <el-table-column prop="billNo" label="订单号" width="170" fixed="left">
          <template #default="{ row }">
            <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
          </template>
        </el-table-column>
        <el-table-column label="订单日期" width="110">
          <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
        </el-table-column>
        <el-table-column prop="supplierName" label="供应商" min-width="160" show-overflow-tooltip />
        <el-table-column prop="warehouseName" label="收货仓" width="120" show-overflow-tooltip />
        <el-table-column prop="currencyCode" label="币种" width="70" align="center" />
        <el-table-column label="总数量" width="95" align="right">
          <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="预计总花费(含税)" width="145" align="right">
          <template #default="{ row }">
            <span class="font-medium tabular-nums">¥{{ formatMoney(row.estAmountWithTax || row.baseAmountWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="实际净花费(入-退)" width="145" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-emerald-700">¥{{ formatMoney(row.actualNetSpendWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="审批状态" width="95" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="收货进度" width="95" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.closed" type="info" size="small">已关闭</el-tag>
            <el-tag v-else :type="metaOf(EXEC_STATUS_OPTIONS, row.execStatus).tagType" size="small">
              {{ metaOf(EXEC_STATUS_OPTIONS, row.execStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="280" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.docStatus === 'draft'" v-perm="'pur:order:edit'" link type="primary" @click="openDetail(row, 'edit')">编辑</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'pur:order:audit'" link type="success" @click="handleAudit(row)">审核</el-button>
            <el-button v-if="row.docStatus === 'approved' && !row.closed" v-perm="'pur:order:push'" link type="primary" @click="openPushReceipt(row)">下推入库</el-button>
            <el-button v-if="row.docStatus === 'approved' && row.execStatus === 'none'" v-perm="'pur:order:unaudit'" link type="warning" @click="handleUnaudit(row)">反审核</el-button>
            <el-button v-if="row.docStatus === 'approved' && !row.closed" v-perm="'pur:order:close'" link type="info" @click="handleClose(row)">关闭</el-button>
            <el-button v-if="row.closed" v-perm="'pur:order:close'" link type="primary" @click="handleReopen(row)">反关闭</el-button>
            <el-button link type="primary" @click="openTrace(row)">追溯</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'pur:order:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="mt-4 flex justify-end">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          layout="total, sizes, prev, pager, next"
          @change="refresh"
        />
      </div>
    </el-card>

    <!-- 新建/编辑/查看大抽屉：左侧单据表单 + 右侧采购任务动态预览（花多少钱） -->
    <el-drawer
      v-model="drawerVisible"
      :title="drawerMode === 'create' ? '新建采购订单' : drawerMode === 'edit' ? '编辑采购订单' : `采购订单详情 ${currentOrder?.billNo || ''}`"
      size="90%"
      destroy-on-close
    >
      <div class="grid grid-cols-12 gap-4">
        <!-- 左侧 8 列：表头与明细 -->
        <div class="col-span-8 space-y-4">
          <el-form :model="form" label-width="90px" :disabled="drawerMode === 'view'">
            <div class="grid grid-cols-3 gap-x-4">
              <el-form-item label="供应商" required>
                <el-select v-model="form.supplierId" filterable placeholder="选择供应商" style="width: 100%">
                  <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
                </el-select>
              </el-form-item>
              <el-form-item label="订单日期">
                <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
              </el-form-item>
              <el-form-item label="默认收货仓">
                <el-select v-model="form.warehouseId" filterable clearable placeholder="选择仓库" style="width: 100%">
                  <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
                </el-select>
              </el-form-item>
              <el-form-item label="币种">
                <el-select v-model="form.currencyCode" style="width: 100%" @change="onCurrencyChange">
                  <el-option v-for="c in currencies" :key="c.currencyCode" :label="`${c.currencyCode} ${c.currencyName}`" :value="c.currencyCode" />
                  <el-option v-if="!currencies.length" label="CNY 人民币" value="CNY" />
                </el-select>
              </el-form-item>
              <el-form-item label="汇率">
                <el-input v-model="form.exchangeRate" />
              </el-form-item>
              <el-form-item label="预计交期">
                <el-date-picker v-model="form.expectedDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
              </el-form-item>
              <el-form-item label="计价口径">
                <el-switch v-model="form.taxIncluded" active-text="含税" inactive-text="未税" />
              </el-form-item>
              <el-form-item label="运费/杂费">
                <el-input v-model="form.extraFee" />
              </el-form-item>
              <el-form-item label="备注">
                <el-input v-model="form.remark" />
              </el-form-item>
            </div>
          </el-form>

          <!-- 明细表格 -->
          <div class="flex items-center justify-between">
            <span class="font-medium text-gray-700">采购订单明细</span>
            <el-button v-if="drawerMode !== 'view'" size="small" type="primary" plain @click="form.items.push(emptyLine())">
              + 添加行
            </el-button>
          </div>
          <el-table :data="form.items" border size="small">
            <el-table-column type="index" label="#" width="45" />
            <el-table-column label="物料" min-width="200">
              <template #default="{ row }">
                <el-select
                  v-model="row.itemId"
                  filterable
                  placeholder="选择物料"
                  :disabled="drawerMode === 'view'"
                  style="width: 100%"
                  @change="onItemChange(row)"
                >
                  <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="数量" width="100">
              <template #default="{ row }">
                <el-input v-model="row.qty" :disabled="drawerMode === 'view'" size="small" />
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" :label="form.taxIncluded ? '含税单价' : '未税单价'" width="120">
              <template #default="{ row }">
                <el-input v-if="form.taxIncluded" v-model="row.priceWithTax" :disabled="drawerMode === 'view'" size="small" />
                <el-input v-else v-model="row.price" :disabled="drawerMode === 'view'" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="税率%" width="85">
              <template #default="{ row }">
                <el-input v-model="row.taxRate" :disabled="drawerMode === 'view'" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="折扣%" width="80">
              <template #default="{ row }">
                <el-input v-model="row.discountRate" :disabled="drawerMode === 'view'" size="small" />
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="含税小计" width="115" align="right">
              <template #default="{ $index }">
                <span class="tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amountWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="drawerMode !== 'view'" label="" width="55" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
              </template>
            </el-table-column>
          </el-table>

          <!-- 详情态：预估 vs 实际偏差卡片 -->
          <el-card v-if="drawerMode === 'view' && currentOrder && canViewPurPrice" shadow="never" class="bg-gray-50">
            <div class="mb-2 font-medium text-gray-700">预估花费 vs 实际执行偏差</div>
            <div class="grid grid-cols-4 gap-4 text-sm">
              <div>
                <div class="text-xs text-gray-500">提交固化预计花费(含税)</div>
                <div class="mt-1 font-bold tabular-nums">¥{{ formatMoney(currentOrder.estAmountWithTax) }}</div>
              </div>
              <div>
                <div class="text-xs text-gray-500">已入库金额(含税)</div>
                <div class="mt-1 font-semibold tabular-nums text-blue-700">¥{{ formatMoney(currentOrder.actualReceiptAmountWithTax) }}</div>
              </div>
              <div>
                <div class="text-xs text-gray-500">已退料金额(含税)</div>
                <div class="mt-1 font-semibold tabular-nums text-amber-700">¥{{ formatMoney(currentOrder.actualReturnAmountWithTax) }}</div>
              </div>
              <div>
                <div class="text-xs text-gray-500">实际净花费(含税)</div>
                <div class="mt-1 font-bold tabular-nums text-emerald-700">¥{{ formatMoney(currentOrder.actualNetSpendWithTax) }}</div>
              </div>
            </div>
          </el-card>
        </div>

        <!-- 右侧 4 列：采购任务动态预览面板（花多少钱，300ms 防抖） -->
        <div class="col-span-4 space-y-3 border-l border-gray-100 pl-4">
          <div class="flex items-center justify-between">
            <span class="font-semibold text-gray-800">采购任务动态预览（花多少钱）</span>
            <el-tag size="small" type="info">本位币实时测算</el-tag>
          </div>
          <TaskPreviewPanel
            mode="purchase"
            :payload="previewPayload"
            :fetcher="fetchPreview"
            :debounce-ms="300"
          >
            <!-- 预计付款节奏 -->
            <div v-if="latestPreview?.paymentSchedule?.length && canViewPurPrice" class="rounded border border-gray-100 p-2.5 text-xs">
              <div class="mb-1.5 font-medium text-gray-600">预计付款计划</div>
              <div
                v-for="(ps, idx) in latestPreview.paymentSchedule"
                :key="idx"
                class="flex items-center justify-between py-0.5 text-gray-700"
              >
                <span>{{ ps.stage }} ({{ ps.dueDate }})</span>
                <span class="font-semibold tabular-nums">¥{{ formatMoney(ps.amount) }}</span>
              </div>
            </div>

            <!-- 逐行库存与价格诊断 -->
            <div v-if="latestPreview?.lines?.length" class="rounded border border-gray-100 p-2.5 text-xs">
              <div class="mb-1.5 font-medium text-gray-600">逐行到货后预计库存</div>
              <div
                v-for="ln in latestPreview.lines"
                :key="ln.lineNo"
                class="flex items-center justify-between border-t border-gray-50 py-1"
              >
                <span class="truncate pr-2" :title="ln.itemName">{{ ln.itemName || ln.itemCode }}</span>
                <div class="flex items-center gap-1.5 tabular-nums">
                  <span>预计 {{ formatQty(ln.projectedStock) }}</span>
                  <el-tag v-if="ln.overStock" type="warning" size="small">超储</el-tag>
                  <span v-if="ln.priceDiffPct" class="text-gray-500">({{ Number(ln.priceDiffPct) > 0 ? '+' : '' }}{{ ln.priceDiffPct }}%)</span>
                </div>
              </div>
            </div>
          </TaskPreviewPanel>
        </div>
      </div>

      <template v-if="drawerMode !== 'view'" #footer>
        <el-button @click="drawerVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="handleSave">保存采购订单</el-button>
      </template>
    </el-drawer>

    <!-- 下推采购入库弹窗 -->
    <el-dialog v-model="pushDialogVisible" title="下推生成采购入库单" width="460px">
      <el-form label-width="90px">
        <el-form-item label="源采购订单">
          <el-input :model-value="pushOrderRow?.billNo" disabled />
        </el-form-item>
        <el-form-item label="收货仓库" required>
          <el-select v-model="pushForm.warehouseId" filterable style="width: 100%">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="入库日期">
          <el-date-picker v-model="pushForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="pushForm.remark" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pushDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="pushing" @click="confirmPushReceipt">生成入库单草稿</el-button>
      </template>
    </el-dialog>

    <DocTraceDrawer v-model="traceVisible" bill-type="pur_order" :bill-id="traceBillId" />
    <ImpExpDialog v-model="importVisible" provider-key="pur.order" title="导入采购订单" @imported="refresh" />
  </div>
</template>
