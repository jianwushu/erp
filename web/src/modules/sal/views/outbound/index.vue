<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { DocTraceDrawer, useFieldPerm } from '@/erp-kit'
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
  auditOutbound,
  createOutbound,
  deleteOutbound,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatQty,
  getOutbound,
  listOutbounds,
  metaOf,
  pushOutboundToReturn,
  todayStr,
  unauditOutbound,
  updateOutbound,
  type SalOutbound,
} from '../../api'

const { canViewSalPrice, canViewInvCost, canViewMargin } = useFieldPerm()
const customers = ref<MdmCustomer[]>([])
const warehouses = ref<MdmWarehouse[]>([])
const items = ref<MdmItem[]>([])
const itemMap = computed(() => new Map(items.value.map((it) => [it.id, it])))

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalOutbound>(listOutbounds, { billNo: '', customerId: '', warehouseId: '', docStatus: '' })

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
  batchNo: string
  priceWithTax: string
  taxRate: string
  remark: string
}

const dialogVisible = ref(false)
const saving = ref(false)
const editingId = ref('')
const form = reactive({
  billDate: todayStr(),
  customerId: '',
  warehouseId: '',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  remark: '',
  items: [] as EditLine[],
})

function addLine() {
  form.items.push({
    itemId: '',
    unitId: '',
    qty: '1',
    warehouseId: form.warehouseId,
    batchNo: '',
    priceWithTax: '0',
    taxRate: '13',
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
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    remark: '',
    items: [],
  })
  addLine()
  dialogVisible.value = true
}

async function openEdit(row: SalOutbound) {
  const detail = await getOutbound(row.id)
  editingId.value = detail.id
  Object.assign(form, {
    billDate: formatDate(detail.billDate),
    customerId: detail.customerId,
    warehouseId: detail.warehouseId,
    currencyCode: detail.currencyCode || 'CNY',
    exchangeRate: detail.exchangeRate || '1',
    taxIncluded: detail.taxIncluded,
    remark: detail.remark || '',
    items: (detail.items || []).map((it) => ({
      itemId: it.itemId,
      unitId: it.unitId,
      qty: String(it.qty || '1'),
      warehouseId: it.warehouseId || detail.warehouseId,
      batchNo: it.batchNo || '',
      priceWithTax: String(it.priceWithTax || '0'),
      taxRate: String(it.taxRate || '13'),
      remark: it.remark || '',
    })),
  })
  dialogVisible.value = true
}

async function submitForm() {
  if (!form.customerId || !form.warehouseId || form.items.length === 0) {
    ElMessage.warning('请选择客户、仓库并添加出库明细')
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
      await updateOutbound(editingId.value, payload)
    } else {
      await createOutbound(payload)
    }
    ElMessage.success('保存成功')
    dialogVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: SalOutbound) {
  await auditOutbound(row.id)
  ElMessage.success('出库审核过账成功（已核销锁库并结转实际成本）')
  refresh()
}

async function handleUnaudit(row: SalOutbound) {
  await unauditOutbound(row.id)
  ElMessage.success('已反审核并冲销出库流水')
  refresh()
}

async function handlePushReturn(row: SalOutbound) {
  const ret = await pushOutboundToReturn(row.id, { returnType: 'good', warehouseId: row.warehouseId })
  ElMessage.success(`已下推生成销售退货单 ${ret.billNo}`)
  refresh()
}

async function handleDelete(row: SalOutbound) {
  await ElMessageBox.confirm(`确认删除销售出库单 ${row.billNo}？`, '删除确认', { type: 'warning' })
  await deleteOutbound(row.id)
  ElMessage.success('已删除')
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalOutbound) {
  traceBillId.value = row.id
  traceVisible.value = true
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
        <el-form-item label="出库单号"><el-input v-model="query.billNo" placeholder="SOT 单号" clearable style="width: 160px" /></el-form-item>
        <el-form-item label="客户">
          <el-select v-model="query.customerId" clearable filterable placeholder="全部" style="width: 170px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="仓库">
          <el-select v-model="query.warehouseId" clearable filterable placeholder="全部" style="width: 150px">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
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
          <el-button v-perm="'sal:outbound:add'" type="success" @click="openCreate">新增出库单</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <el-table v-loading="loading" :data="rows" border stripe>
        <el-table-column prop="billNo" label="出库单号" width="160" />
        <el-table-column prop="customerName" label="客户" min-width="150" show-overflow-tooltip />
        <el-table-column prop="warehouseName" label="发货仓库" width="130" />
        <el-table-column label="出库日期" width="105"><template #default="{ row }">{{ formatDate(row.billDate) }}</template></el-table-column>
        <el-table-column label="数量" width="85" align="right"><template #default="{ row }">{{ formatQty(row.totalQty) }}</template></el-table-column>
        <el-table-column v-if="canViewSalPrice" label="含税总额" width="115" align="right"><template #default="{ row }">{{ formatMoney(row.totalAmountWithTax) }}</template></el-table-column>
        <el-table-column v-if="canViewInvCost" label="结转成本" width="110" align="right"><template #default="{ row }">{{ formatMoney(row.totalCostAmount) }}</template></el-table-column>
        <el-table-column v-if="canViewMargin" label="实际毛利(率)" width="145" align="right">
          <template #default="{ row }">{{ formatMoney(row.actualProfit) }} ({{ Number(row.actualMarginRate || 0).toFixed(1) }}%)</template>
        </el-table-column>
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).type" size="small">{{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="240" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:outbound:edit'" link type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:outbound:audit'" link type="success" @click="handleAudit(row)">审核过账</el-button>
            <el-button v-if="row.docStatus === 'approved'" v-perm="'sal:outbound:unaudit'" link type="warning" @click="handleUnaudit(row)">反审核</el-button>
            <el-button v-if="row.docStatus === 'approved'" v-perm="'sal:outbound:push'" link type="success" @click="handlePushReturn(row)">下推退货</el-button>
            <el-button link @click="openTrace(row)">追溯</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:outbound:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="mt-3 flex justify-end">
        <el-pagination v-model:current-page="page" v-model:page-size="pageSize" :total="total" layout="total, sizes, prev, pager, next" @change="refresh" />
      </div>
    </el-card>

    <el-dialog v-model="dialogVisible" :title="editingId ? '编辑销售出库单' : '新增销售出库单'" width="960px" destroy-on-close>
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
            <el-form-item label="发货仓库" required>
              <el-select v-model="form.warehouseId" filterable style="width: 100%">
                <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="出库日期">
              <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>
      <div class="mb-2 flex justify-between items-center">
        <span class="font-medium">出库明细</span>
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
        <el-table-column label="数量" width="95"><template #default="{ row }"><el-input v-model="row.qty" size="small" /></template></el-table-column>
        <el-table-column label="批次号" width="120"><template #default="{ row }"><el-input v-model="row.batchNo" size="small" placeholder="可选" /></template></el-table-column>
        <el-table-column label="含税单价" width="110"><template #default="{ row }"><el-input v-model="row.priceWithTax" size="small" /></template></el-table-column>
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

    <DocTraceDrawer v-model="traceVisible" bill-type="sal_outbound" :bill-id="traceBillId" />
  </div>
</template>
