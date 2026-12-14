<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { DocAuditInfo, DocTraceDrawer, useFieldPerm } from '@/erp-kit'
import {
  listCustomers,
  listItems,
  listWarehouses,
  unwrapList,
  type MdmCustomer,
  type MdmItem,
  type MdmWarehouse,
} from '@/modules/mdm/api'
import {
  auditReturn,
  createReturn,
  deleteReturn,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatQty,
  getReturn,
  listReturns,
  metaOf,
  RETURN_TYPE_OPTIONS,
  todayStr,
  unauditReturn,
  updateReturn,
  type SalReturn,
} from '../../api'

const { canViewSalPrice, canViewInvCost } = useFieldPerm()
const customers = ref<MdmCustomer[]>([])
const warehouses = ref<MdmWarehouse[]>([])
const items = ref<MdmItem[]>([])
const itemMap = computed(() => new Map(items.value.map((it) => [it.id, it])))

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalReturn>(listReturns, { billNo: '', customerId: '', returnType: '', docStatus: '' })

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
  warehouseId: string
  priceWithTax: string
  taxRate: string
  costUnitPrice: string
  remark: string
}

const dialogVisible = ref(false)
const saving = ref(false)
const editingId = ref('')
const form = reactive({
  billDate: todayStr(),
  customerId: '',
  warehouseId: '',
  returnType: 'good',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  returnReason: '',
  isQualityIssue: false,
  remark: '',
  items: [] as EditLine[],
})

function addLine() {
  form.items.push({
    itemId: '',
    unitId: '',
    qty: '1',
    warehouseId: form.warehouseId,
    priceWithTax: '0',
    taxRate: '13',
    costUnitPrice: '0',
    remark: '',
  })
}

function onItemChange(line: EditLine) {
  const it = itemMap.value.get(line.itemId)
  if (it) {
    line.unitId = it.baseUnitId
    if (!Number(line.priceWithTax) && it.refSalPrice) line.priceWithTax = String(it.refSalPrice)
  }
}

function openCreate() {
  editingId.value = ''
  Object.assign(form, {
    billDate: todayStr(),
    customerId: '',
    warehouseId: warehouses.value[0]?.id || '',
    returnType: 'good',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    returnReason: '',
    isQualityIssue: false,
    remark: '',
    items: [],
  })
  addLine()
  dialogVisible.value = true
}

async function openEdit(row: SalReturn) {
  const detail = await getReturn(row.id)
  editingId.value = detail.id
  Object.assign(form, {
    billDate: formatDate(detail.billDate),
    customerId: detail.customerId,
    warehouseId: detail.warehouseId,
    returnType: detail.returnType || 'good',
    currencyCode: detail.currencyCode || 'CNY',
    exchangeRate: detail.exchangeRate || '1',
    taxIncluded: detail.taxIncluded,
    returnReason: detail.returnReason || '',
    isQualityIssue: detail.isQualityIssue,
    remark: detail.remark || '',
    items: (detail.items || []).map((it) => ({
      itemId: it.itemId,
      unitId: it.unitId,
      qty: String(it.qty || '1'),
      warehouseId: it.warehouseId || detail.warehouseId,
      priceWithTax: String(it.priceWithTax || '0'),
      taxRate: String(it.taxRate || '13'),
      costUnitPrice: String(it.costUnitPrice || '0'),
      remark: it.remark || '',
    })),
  })
  dialogVisible.value = true
}

async function submitForm() {
  if (!form.customerId || !form.warehouseId || form.items.length === 0) {
    ElMessage.warning('请选择客户、入库仓库并添加退货明细')
    return
  }
  saving.value = true
  try {
    const payload = {
      ...form,
      billDate: `${form.billDate}T00:00:00Z`,
      items: form.items.map((l) => ({ ...l, warehouseId: l.warehouseId || form.warehouseId, price: '0' })),
    }
    if (editingId.value) {
      await updateReturn(editingId.value, payload)
    } else {
      await createReturn(payload)
    }
    ElMessage.success('保存成功')
    dialogVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: SalReturn) {
  await auditReturn(row.id)
  ElMessage.success('销售退货审核过账成功（已按原出库成本冲回库存）')
  refresh()
}

async function handleUnaudit(row: SalReturn) {
  await unauditReturn(row.id)
  ElMessage.success('已反审核并冲销退货入库流水')
  refresh()
}

async function handleDelete(row: SalReturn) {
  await ElMessageBox.confirm(`确认删除销售退货单 ${row.billNo}？`, '删除确认', { type: 'warning' })
  await deleteReturn(row.id)
  ElMessage.success('已删除')
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalReturn) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const detailVisible = ref(false)
const detailLoading = ref(false)
const currentDetail = ref<SalReturn | null>(null)
async function openDetail(row: SalReturn) {
  detailVisible.value = true
  detailLoading.value = true
  try {
    currentDetail.value = await getReturn(row.id)
  } finally {
    detailLoading.value = false
  }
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
        <el-form-item label="退货单号"><el-input v-model="query.billNo" placeholder="SRT 单号" clearable style="width: 160px" /></el-form-item>
        <el-form-item label="退货类型">
          <el-select v-model="query.returnType" clearable placeholder="全部" style="width: 160px">
            <el-option v-for="o in RETURN_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.docStatus" clearable placeholder="全部" style="width: 110px">
            <el-option v-for="o in DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
          <el-button v-perm="'sal:return:add'" type="success" @click="openCreate">新增退货单</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <el-table v-loading="loading" :data="rows" border stripe>
        <el-table-column prop="billNo" label="退货单号" width="160">
          <template #default="{ row }">
            <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
          </template>
        </el-table-column>
        <el-table-column prop="customerName" label="客户" min-width="150" show-overflow-tooltip />
        <el-table-column label="退货类型" width="150">
          <template #default="{ row }">
            <el-tag :type="metaOf(RETURN_TYPE_OPTIONS, row.returnType).type" size="small">
              {{ metaOf(RETURN_TYPE_OPTIONS, row.returnType).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="warehouseName" label="入库仓" width="130" />
        <el-table-column label="退货日期" width="105"><template #default="{ row }">{{ formatDate(row.billDate) }}</template></el-table-column>
        <el-table-column label="数量" width="85" align="right"><template #default="{ row }">{{ formatQty(row.totalQty) }}</template></el-table-column>
        <el-table-column v-if="canViewSalPrice" label="退货含税额" width="115" align="right"><template #default="{ row }">{{ formatMoney(row.totalAmountWithTax) }}</template></el-table-column>
        <el-table-column v-if="canViewInvCost" label="冲回成本" width="110" align="right"><template #default="{ row }">{{ formatMoney(row.totalCostAmount) }}</template></el-table-column>
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).type" size="small">{{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="250" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row)">详情</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:return:edit'" link type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:return:audit'" link type="success" @click="handleAudit(row)">审核过账</el-button>
            <el-button v-if="row.docStatus === 'approved'" v-perm="'sal:return:unaudit'" link type="warning" @click="handleUnaudit(row)">反审核</el-button>
            <el-button link @click="openTrace(row)">追溯</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:return:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="mt-3 flex justify-end">
        <el-pagination v-model:current-page="page" v-model:page-size="pageSize" :total="total" layout="total, sizes, prev, pager, next" @change="refresh" />
      </div>
    </el-card>

    <el-dialog v-model="dialogVisible" :title="editingId ? '编辑销售退货单' : '新增销售退货单'" width="960px" destroy-on-close>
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
            <el-form-item label="退货类型">
              <el-select v-model="form.returnType" style="width: 100%">
                <el-option v-for="o in RETURN_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="入库仓库" required>
              <el-select v-model="form.warehouseId" filterable style="width: 100%">
                <el-option v-for="w in warehouses" :key="w.id" :label="`${w.whName} (${w.whType})`" :value="w.id" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="16"><el-form-item label="退货原因"><el-input v-model="form.returnReason" /></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="质量问题"><el-switch v-model="form.isQualityIssue" /></el-form-item></el-col>
        </el-row>
      </el-form>
      <div class="mb-2 flex justify-between items-center">
        <span class="font-medium">退货明细（按原出库成本冲回）</span>
        <el-button size="small" type="primary" plain @click="addLine">+ 添加行</el-button>
      </div>
      <el-table :data="form.items" border size="small">
        <el-table-column label="物料" min-width="190">
          <template #default="{ row }">
            <el-select v-model="row.itemId" filterable size="small" style="width: 100%" @change="onItemChange(row)">
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="数量" width="90"><template #default="{ row }"><el-input v-model="row.qty" size="small" /></template></el-table-column>
        <el-table-column label="含税退货价" width="110"><template #default="{ row }"><el-input v-model="row.priceWithTax" size="small" /></template></el-table-column>
        <el-table-column label="冲回单位成本" width="115"><template #default="{ row }"><el-input v-model="row.costUnitPrice" size="small" placeholder="留空自动取" /></template></el-table-column>
        <el-table-column label="税率%" width="75"><template #default="{ row }"><el-input v-model="row.taxRate" size="small" /></template></el-table-column>
        <el-table-column label="" width="55">
          <template #default="{ $index }"><el-button link type="danger" size="small" @click="form.items.splice($index, 1)">删</el-button></template>
        </el-table-column>
      </el-table>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submitForm">保存</el-button>
      </template>
    </el-dialog>

    <el-drawer v-model="detailVisible" :title="`销售退货单详情 ${currentDetail?.billNo || ''}`" size="76%" destroy-on-close>
      <div v-loading="detailLoading" class="space-y-4">
        <el-descriptions v-if="currentDetail" :column="3" border size="small">
          <el-descriptions-item label="退货单号">{{ currentDetail.billNo }}</el-descriptions-item>
          <el-descriptions-item label="客户">{{ currentDetail.customerName }}</el-descriptions-item>
          <el-descriptions-item label="入库仓">{{ currentDetail.warehouseName }}</el-descriptions-item>
          <el-descriptions-item label="退货日期">{{ formatDate(currentDetail.billDate) }}</el-descriptions-item>
          <el-descriptions-item label="退货类型">{{ metaOf(RETURN_TYPE_OPTIONS, currentDetail.returnType).label }}</el-descriptions-item>
          <el-descriptions-item v-if="canViewSalPrice" label="退货含税额">{{ formatMoney(currentDetail.totalAmountWithTax) }}</el-descriptions-item>
          <el-descriptions-item label="退货原因" :span="3">{{ currentDetail.returnReason || '-' }}</el-descriptions-item>
        </el-descriptions>

        <el-table :data="currentDetail?.items || []" border size="small">
          <el-table-column prop="lineNo" label="#" width="45" />
          <el-table-column label="物料" min-width="180">
            <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
          </el-table-column>
          <el-table-column label="退货数量" width="90" align="right"><template #default="{ row }">{{ formatQty(row.qty) }}</template></el-table-column>
          <el-table-column v-if="canViewSalPrice" label="含税退货价" width="105" align="right"><template #default="{ row }">{{ formatMoney(row.priceWithTax) }}</template></el-table-column>
          <el-table-column v-if="canViewSalPrice" label="退货含税额" width="110" align="right"><template #default="{ row }">{{ formatMoney(row.amountWithTax) }}</template></el-table-column>
          <el-table-column v-if="canViewInvCost" label="冲回成本" width="105" align="right"><template #default="{ row }">{{ formatMoney(row.costAmount) }}</template></el-table-column>
        </el-table>

        <DocAuditInfo :doc="currentDetail" />
      </div>
      <template v-if="currentDetail" #footer>
        <el-button @click="openTrace(currentDetail)">单据追溯</el-button>
      </template>
    </el-drawer>

    <DocTraceDrawer v-model="traceVisible" bill-type="sal_return" :bill-id="traceBillId" />
  </div>
</template>
