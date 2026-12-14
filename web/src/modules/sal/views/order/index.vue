<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { DocAuditInfo, DocTraceDrawer, ImpExpDialog, toRfc3339Date, useFieldPerm } from '@/erp-kit'
import {
  listCustomers,
  listItems,
  listWarehouses,
  unwrapList,
  type MdmCustomer,
  type MdmItem,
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
  getHistoryPrices,
  getOrder,
  listOrders,
  lookupSalesPrice,
  metaOf,
  pushOrderToOutbound,
  reopenOrder,
  todayStr,
  unauditOrder,
  updateOrder,
  type SalHistoryPriceItem,
  type SalOrder,
} from '../../api'

const { canViewSalPrice, canViewInvCost, canViewMargin } = useFieldPerm()
const customers = ref<MdmCustomer[]>([])
const warehouses = ref<MdmWarehouse[]>([])
const items = ref<MdmItem[]>([])
const itemMap = computed(() => new Map(items.value.map((it) => [it.id, it])))

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalOrder>(listOrders, { billNo: '', customerId: '', docStatus: '', execStatus: '' })

async function loadRefs() {
  const [cRes, wRes, iRes] = await Promise.all([
    listCustomers({ page: 1, pageSize: 500 }),
    listWarehouses(),
    listItems({ page: 1, pageSize: 500 }),
  ])
  customers.value = unwrapList<MdmCustomer>(cRes)
  warehouses.value = unwrapList<MdmWarehouse>(wRes)
  items.value = unwrapList<MdmItem>(iRes)
}

interface EditLine {
  itemId: string
  unitId: string
  qty: string
  price: string
  taxRate: string
  priceWithTax: string
  discountRate: string
  priceSource: string
  expectedDate: string
  remark: string
}

const dialogVisible = ref(false)
const impexpVisible = ref(false)
const saving = ref(false)
const editingId = ref('')
const form = reactive({
  billDate: todayStr(),
  customerId: '',
  warehouseId: '',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  expectedDate: addDaysStr(7),
  remark: '',
  items: [] as EditLine[],
})

function addLine() {
  form.items.push({
    itemId: '',
    unitId: '',
    qty: '1',
    price: '0',
    taxRate: '13',
    priceWithTax: '0',
    discountRate: '0',
    priceSource: 'manual',
    expectedDate: form.expectedDate || addDaysStr(7),
    remark: '',
  })
}

async function onItemChange(line: EditLine) {
  const it = itemMap.value.get(line.itemId)
  if (it) line.unitId = it.baseUnitId
  if (form.customerId && line.itemId) {
    try {
      const hit = await lookupSalesPrice({ customerId: form.customerId, itemId: line.itemId, qty: line.qty || '1' })
      if (hit.price) line.price = hit.price
      if (hit.priceWithTax) line.priceWithTax = hit.priceWithTax
      line.taxRate = hit.taxRate || '13'
      line.priceSource = hit.priceSource
    } catch {
      // ignore
    }
  }
}

// 历史售价弹窗
const historyVisible = ref(false)
const historyList = ref<SalHistoryPriceItem[]>([])
async function openHistoryPrice(line: EditLine) {
  if (!form.customerId || !line.itemId) {
    ElMessage.warning('请先选择客户与物料')
    return
  }
  historyList.value = await getHistoryPrices({ customerId: form.customerId, itemId: line.itemId, limit: 20 })
  historyVisible.value = true
}

function openCreate() {
  editingId.value = ''
  Object.assign(form, {
    billDate: todayStr(),
    customerId: '',
    warehouseId: warehouses.value[0]?.id || '',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    expectedDate: addDaysStr(7),
    remark: '',
    items: [],
  })
  addLine()
  dialogVisible.value = true
}

async function openEdit(row: SalOrder) {
  const detail = await getOrder(row.id)
  editingId.value = detail.id
  Object.assign(form, {
    billDate: formatDate(detail.billDate),
    customerId: detail.customerId,
    warehouseId: detail.warehouseId || '',
    currencyCode: detail.currencyCode || 'CNY',
    exchangeRate: detail.exchangeRate || '1',
    taxIncluded: detail.taxIncluded,
    expectedDate: detail.expectedDate ? formatDate(detail.expectedDate) : '',
    remark: detail.remark || '',
    items: (detail.items || []).map((it) => ({
      itemId: it.itemId,
      unitId: it.unitId,
      qty: String(it.qty || '1'),
      price: String(it.price || '0'),
      taxRate: String(it.taxRate || '13'),
      priceWithTax: String(it.priceWithTax || '0'),
      discountRate: String(it.discountRate || '0'),
      priceSource: it.priceSource || 'manual',
      expectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
      remark: it.remark || '',
    })),
  })
  dialogVisible.value = true
}

async function submitForm() {
  if (!form.customerId || form.items.length === 0) {
    ElMessage.warning('请选择客户并添加至少一条订单明细')
    return
  }
  saving.value = true
  try {
    const payload = {
      ...form,
      warehouseId: form.warehouseId || null,
      billDate: `${form.billDate}T00:00:00Z`,
      expectedDate: form.expectedDate ? `${form.expectedDate}T00:00:00Z` : null,
      items: form.items.map((l) => ({
        ...l,
        expectedDate: l.expectedDate ? `${l.expectedDate}T00:00:00Z` : null,
      })),
    }
    if (editingId.value) {
      await updateOrder(editingId.value, payload)
    } else {
      await createOrder(payload)
    }
    ElMessage.success('保存成功')
    dialogVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: SalOrder) {
  await auditOrder(row.id)
  ElMessage.success('销售订单审核成功（已自动校验信用并锁定可用库存）')
  refresh()
}

async function handleUnaudit(row: SalOrder) {
  await unauditOrder(row.id)
  ElMessage.success('已反审核并释放预留库存')
  refresh()
}

async function handleClose(row: SalOrder) {
  await ElMessageBox.confirm(`确认关闭销售订单 ${row.billNo}？关闭后将释放剩余锁库。`, '关闭确认')
  await closeOrder(row.id, '手工关闭')
  ElMessage.success('已关闭')
  refresh()
}

async function handleReopen(row: SalOrder) {
  await reopenOrder(row.id)
  ElMessage.success('已反关闭')
  refresh()
}

async function handlePushOutbound(row: SalOrder) {
  const ob = await pushOrderToOutbound(row.id, row.warehouseId || warehouses.value[0]?.id)
  ElMessage.success(`已下推生成销售出库单 ${ob.billNo}`)
  refresh()
}

async function handleDelete(row: SalOrder) {
  await ElMessageBox.confirm(`确认删除销售订单 ${row.billNo}？`, '删除确认', { type: 'warning' })
  await deleteOrder(row.id)
  ElMessage.success('已删除')
  refresh()
}

async function handleExport() {
  await exportProvider('sal.order', { docStatus: query.docStatus || '' })
  ElMessage.success('导出任务已提交，完成后可在「附件管理」下载')
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalOrder) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const router = useRouter()
const detailVisible = ref(false)
const detailLoading = ref(false)
const currentDetail = ref<SalOrder | null>(null)

async function openDetail(row: SalOrder) {
  detailVisible.value = true
  detailLoading.value = true
  try {
    currentDetail.value = await getOrder(row.id)
  } finally {
    detailLoading.value = false
  }
}

function goOrderChange(row: SalOrder) {
  router.push({ path: '/sal/order-change', query: { orderId: row.id } })
}

onMounted(() => {
  loadRefs()
  refresh()
})
</script>

<template>
  <div class="p-4">
    <el-card shadow="never" class="mb-3">
      <el-form :inline="true" :model="query">
        <el-form-item label="订单编号">
          <el-input v-model="query.billNo" placeholder="SO 单号" clearable style="width: 160px" />
        </el-form-item>
        <el-form-item label="客户">
          <el-select v-model="query.customerId" clearable filterable placeholder="全部客户" style="width: 170px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="审批状态">
          <el-select v-model="query.docStatus" clearable placeholder="全部" style="width: 110px">
            <el-option v-for="o in DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="执行状态">
          <el-select v-model="query.execStatus" clearable placeholder="全部" style="width: 110px">
            <el-option v-for="o in EXEC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
          <el-button v-perm="'sal:order:add'" type="success" @click="openCreate">新增销售订单</el-button>
          <el-button v-perm="'sal:order:import'" @click="impexpVisible = true">导入</el-button>
          <el-button v-perm="'sal:order:export'" @click="handleExport">导出</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <el-table v-loading="loading" :data="rows" border stripe>
        <el-table-column prop="billNo" label="销售订单号" width="160">
          <template #default="{ row }">
            <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
          </template>
        </el-table-column>
        <el-table-column prop="customerName" label="客户" min-width="150" show-overflow-tooltip />
        <el-table-column label="订单日期" width="105"><template #default="{ row }">{{ formatDate(row.billDate) }}</template></el-table-column>
        <el-table-column label="数量" width="85" align="right"><template #default="{ row }">{{ formatQty(row.totalQty) }}</template></el-table-column>
        <el-table-column v-if="canViewSalPrice" label="含税总额" width="115" align="right">
          <template #default="{ row }">{{ formatMoney(row.totalAmountWithTax) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewMargin" label="预估毛利 / 实际毛利" width="175" align="right">
          <template #default="{ row }">
            <div>预: {{ formatMoney(row.estProfit) }} ({{ Number(row.estMarginRate || 0).toFixed(1) }}%)</div>
            <div class="text-xs text-gray-500">实: {{ formatMoney(row.actualNetProfit) }}</div>
          </template>
        </el-table-column>
        <el-table-column label="风控 / 锁库" width="135">
          <template #default="{ row }">
            <el-tag v-if="row.creditExceeded" type="danger" size="small" class="mr-1">超信用</el-tag>
            <el-tag v-if="row.belowFloorPrice" type="danger" size="small" class="mr-1">破底价</el-tag>
            <el-tag v-if="row.reserved" type="success" size="small">已锁库</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="145">
          <template #default="{ row }">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).type" size="small" class="mr-1">
              {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
            </el-tag>
            <el-tag :type="metaOf(EXEC_STATUS_OPTIONS, row.execStatus).type" size="small">
              {{ metaOf(EXEC_STATUS_OPTIONS, row.execStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="330" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row)">详情</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:order:edit'" link type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:order:audit'" link type="success" @click="handleAudit(row)">审核</el-button>
            <el-button v-if="row.docStatus === 'approved' && !row.closed" v-perm="'sal:order_change:add'" link type="warning" @click="goOrderChange(row)">发起变更</el-button>
            <el-button v-if="row.docStatus === 'approved' && row.execStatus === 'none'" v-perm="'sal:order:unaudit'" link type="warning" @click="handleUnaudit(row)">反审核</el-button>
            <el-button v-if="row.docStatus === 'approved' && !row.closed && row.execStatus !== 'done'" v-perm="'sal:order:push'" link type="success" @click="handlePushOutbound(row)">下推出库</el-button>
            <el-button v-if="!row.closed" v-perm="'sal:order:close'" link @click="handleClose(row)">关闭</el-button>
            <el-button v-else v-perm="'sal:order:close'" link @click="handleReopen(row)">反关闭</el-button>
            <el-button link @click="openTrace(row)">追溯</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:order:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="mt-3 flex justify-end">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          layout="total, sizes, prev, pager, next"
          @change="refresh"
        />
      </div>
    </el-card>

    <el-dialog v-model="dialogVisible" :title="editingId ? '编辑销售订单' : '新增销售订单'" width="1220px" destroy-on-close>
      <div class="flex gap-4">
        <div class="flex-1 min-w-0">
          <el-form :model="form" label-width="85px">
            <el-row :gutter="12">
              <el-col :span="8">
                <el-form-item label="客户" required>
                  <el-select v-model="form.customerId" filterable style="width: 100%">
                    <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
                  </el-select>
                </el-form-item>
              </el-col>
              <el-col :span="8">
                <el-form-item label="发货仓库">
                  <el-select v-model="form.warehouseId" clearable filterable style="width: 100%">
                    <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
                  </el-select>
                </el-form-item>
              </el-col>
              <el-col :span="8">
                <el-form-item label="承诺交期">
                  <el-date-picker v-model="form.expectedDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
                </el-form-item>
              </el-col>
            </el-row>
          </el-form>
          <div class="mb-2 flex justify-between items-center">
            <span class="font-medium">订单明细（选料自动取价，支持查看历史售价）</span>
            <el-button size="small" type="primary" plain @click="addLine">+ 添加行</el-button>
          </div>
          <el-table :data="form.items" border size="small">
            <el-table-column label="物料" min-width="180">
              <template #default="{ row }">
                <el-select v-model="row.itemId" filterable size="small" style="width: 100%" @change="onItemChange(row)">
                  <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="数量" width="90"><template #default="{ row }"><el-input v-model="row.qty" size="small" /></template></el-table-column>
            <el-table-column label="含税单价" width="110"><template #default="{ row }"><el-input v-model="row.priceWithTax" size="small" /></template></el-table-column>
            <el-table-column label="折扣%" width="75"><template #default="{ row }"><el-input v-model="row.discountRate" size="small" /></template></el-table-column>
            <el-table-column label="税率%" width="70"><template #default="{ row }"><el-input v-model="row.taxRate" size="small" /></template></el-table-column>
            <el-table-column label="历史价" width="75">
              <template #default="{ row }">
                <el-button link type="primary" size="small" @click="openHistoryPrice(row)">查询</el-button>
              </template>
            </el-table-column>
            <el-table-column label="" width="50">
              <template #default="{ $index }"><el-button link type="danger" size="small" @click="form.items.splice($index, 1)">删</el-button></template>
            </el-table-column>
          </el-table>
        </div>
      </div>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submitForm">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="historyVisible" title="客户近 12 个月历史成交价" width="680px">
      <el-table :data="historyList" border size="small">
        <el-table-column prop="billNo" label="订单号" width="160" />
        <el-table-column prop="billDate" label="日期" width="110" />
        <el-table-column label="数量" width="90" align="right"><template #default="{ row }">{{ formatQty(row.qty) }}</template></el-table-column>
        <el-table-column v-if="canViewSalPrice" label="未税单价" width="110" align="right"><template #default="{ row }">{{ formatPrice(row.price) }}</template></el-table-column>
        <el-table-column v-if="canViewSalPrice" label="含税单价" width="110" align="right"><template #default="{ row }">{{ formatPrice(row.priceWithTax) }}</template></el-table-column>
        <el-table-column v-if="canViewInvCost" prop="currencyCode" label="币种" width="70" />
      </el-table>
    </el-dialog>

    <el-drawer v-model="detailVisible" :title="`销售订单详情 ${currentDetail?.billNo || ''}`" size="78%" destroy-on-close>
      <div v-loading="detailLoading" class="space-y-4">
        <el-descriptions v-if="currentDetail" :column="3" border size="small">
          <el-descriptions-item label="销售订单号">{{ currentDetail.billNo }}</el-descriptions-item>
          <el-descriptions-item label="客户">{{ currentDetail.customerName }}</el-descriptions-item>
          <el-descriptions-item label="订单日期">{{ formatDate(currentDetail.billDate) }}</el-descriptions-item>
          <el-descriptions-item label="状态">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, currentDetail.docStatus).type" size="small" class="mr-1">
              {{ metaOf(DOC_STATUS_OPTIONS, currentDetail.docStatus).label }}
            </el-tag>
            <el-tag :type="metaOf(EXEC_STATUS_OPTIONS, currentDetail.execStatus).type" size="small">
              {{ metaOf(EXEC_STATUS_OPTIONS, currentDetail.execStatus).label }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="总数量">{{ formatQty(currentDetail.totalQty) }}</el-descriptions-item>
          <el-descriptions-item v-if="canViewSalPrice" label="含税总额">{{ formatMoney(currentDetail.totalAmountWithTax) }}</el-descriptions-item>
          <el-descriptions-item label="锁库状态">{{ currentDetail.reserved ? '已锁库' : '未锁库' }}</el-descriptions-item>
          <el-descriptions-item label="备注" :span="2">{{ currentDetail.remark || '-' }}</el-descriptions-item>
        </el-descriptions>

        <el-table :data="currentDetail?.items || []" border size="small">
          <el-table-column prop="lineNo" label="#" width="45" />
          <el-table-column label="物料" min-width="180">
            <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
          </el-table-column>
          <el-table-column label="订单数量" width="90" align="right"><template #default="{ row }">{{ formatQty(row.qty) }}</template></el-table-column>
          <el-table-column label="已出库" width="85" align="right"><template #default="{ row }">{{ formatQty(row.executedQty) }}</template></el-table-column>
          <el-table-column label="待出库" width="85" align="right">
            <template #default="{ row }">{{ formatQty(Math.max(0, Number(row.qty || 0) - Number(row.executedQty || 0))) }}</template>
          </el-table-column>
          <el-table-column label="已锁库" width="85" align="right"><template #default="{ row }">{{ formatQty(row.reservedQty) }}</template></el-table-column>
          <el-table-column v-if="canViewSalPrice" label="含税单价" width="105" align="right"><template #default="{ row }">{{ formatPrice(row.priceWithTax) }}</template></el-table-column>
          <el-table-column v-if="canViewSalPrice" label="含税金额" width="110" align="right"><template #default="{ row }">{{ formatMoney(row.amountWithTax) }}</template></el-table-column>
          <el-table-column label="行关闭" width="70" align="center"><template #default="{ row }">{{ row.closed ? '已关' : '-' }}</template></el-table-column>
        </el-table>

        <DocAuditInfo :doc="currentDetail" />
      </div>
      <template v-if="currentDetail" #footer>
        <el-button @click="openTrace(currentDetail)">单据追溯</el-button>
        <el-button
          v-if="currentDetail.docStatus === 'approved' && !currentDetail.closed"
          v-perm="'sal:order_change:add'"
          type="warning"
          @click="detailVisible = false; goOrderChange(currentDetail)"
        >
          发起变更
        </el-button>
        <el-button
          v-if="currentDetail.docStatus === 'approved' && !currentDetail.closed && currentDetail.execStatus !== 'done'"
          v-perm="'sal:order:push'"
          type="success"
          @click="detailVisible = false; handlePushOutbound(currentDetail)"
        >
          下推出库
        </el-button>
      </template>
    </el-drawer>

    <ImpExpDialog v-model="impexpVisible" provider-key="sal.order" title="销售订单导入" @imported="refresh" />
    <DocTraceDrawer v-model="traceVisible" bill-type="sal_order" :bill-id="traceBillId" />
  </div>
</template>
