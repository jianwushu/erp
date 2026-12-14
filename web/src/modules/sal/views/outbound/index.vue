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
  auditOutbound,
  createOutbound,
  createShipment,
  deleteOutbound,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getOutbound,
  listOutbounds,
  listShipments,
  metaOf,
  pushOutboundToReturn,
  SHIP_STATUS_OPTIONS,
  todayStr,
  unauditOutbound,
  updateOutbound,
  type SalOutbound,
  type SalShipment,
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

// ==================== 详情抽屉 + 关联发运单（支持分批发货） ====================

const detailVisible = ref(false)
const detailLoading = ref(false)
const currentDetail = ref<SalOutbound | null>(null)
const linkedShipments = ref<SalShipment[]>([])

async function openDetail(row: SalOutbound) {
  detailVisible.value = true
  detailLoading.value = true
  try {
    const [detail, shipRes] = await Promise.all([
      getOutbound(row.id),
      listShipments({ outboundId: row.id, page: 1, pageSize: 50 }),
    ])
    currentDetail.value = detail
    linkedShipments.value = shipRes.list || []
  } finally {
    detailLoading.value = false
  }
}

const shipDialogVisible = ref(false)
const shipSaving = ref(false)
const shipForm = reactive({
  outboundId: '',
  customerId: '',
  carrier: '',
  trackingNo: '',
  receiverName: '',
  receiverPhone: '',
  shippingAddress: '',
  freightAmount: '0',
  remark: '',
})

function openQuickShipment(row: SalOutbound) {
  shipForm.outboundId = row.id
  shipForm.customerId = row.customerId
  shipForm.carrier = ''
  shipForm.trackingNo = ''
  shipForm.receiverName = ''
  shipForm.receiverPhone = ''
  shipForm.shippingAddress = ''
  shipForm.freightAmount = '0'
  shipForm.remark = `关联出库单 ${row.billNo}`
  shipDialogVisible.value = true
}

async function submitQuickShipment() {
  if (!shipForm.outboundId || !shipForm.customerId) return
  shipSaving.value = true
  try {
    await createShipment({
      customerId: shipForm.customerId,
      outboundIds: [shipForm.outboundId],
      carrier: shipForm.carrier,
      trackingNo: shipForm.trackingNo,
      receiverName: shipForm.receiverName,
      receiverPhone: shipForm.receiverPhone,
      shippingAddress: shipForm.shippingAddress,
      freightAmount: shipForm.freightAmount || '0',
      remark: shipForm.remark,
    })
    ElMessage.success('发运单已创建并关联')
    shipDialogVisible.value = false
    if (currentDetail.value && currentDetail.value.id === shipForm.outboundId) {
      const shipRes = await listShipments({ outboundId: shipForm.outboundId, page: 1, pageSize: 50 })
      linkedShipments.value = shipRes.list || []
    }
  } finally {
    shipSaving.value = false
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
        <el-table-column prop="billNo" label="出库单号" width="160">
          <template #default="{ row }">
            <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
          </template>
        </el-table-column>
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
        <el-table-column label="操作" width="310" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row)">详情</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:outbound:edit'" link type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:outbound:audit'" link type="success" @click="handleAudit(row)">审核过账</el-button>
            <el-button v-if="row.docStatus === 'approved'" v-perm="'sal:shipment:add'" link type="primary" @click="openQuickShipment(row)">创建发运</el-button>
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

    <!-- 出库单详情抽屉（含明细 + 关联发运/签收记录） -->
    <el-drawer v-model="detailVisible" :title="`销售出库单详情 ${currentDetail?.billNo || ''}`" size="78%" destroy-on-close>
      <div v-loading="detailLoading" class="space-y-4">
        <el-descriptions v-if="currentDetail" :column="3" border size="small">
          <el-descriptions-item label="出库单号">{{ currentDetail.billNo }}</el-descriptions-item>
          <el-descriptions-item label="客户">{{ currentDetail.customerName }}</el-descriptions-item>
          <el-descriptions-item label="发货仓库">{{ currentDetail.warehouseName }}</el-descriptions-item>
          <el-descriptions-item label="出库日期">{{ formatDate(currentDetail.billDate) }}</el-descriptions-item>
          <el-descriptions-item label="总数量">{{ formatQty(currentDetail.totalQty) }}</el-descriptions-item>
          <el-descriptions-item v-if="canViewSalPrice" label="含税总额">{{ formatMoney(currentDetail.totalAmountWithTax) }}</el-descriptions-item>
        </el-descriptions>

        <div class="font-medium text-sm text-gray-700">出库明细</div>
        <el-table :data="currentDetail?.items || []" border size="small">
          <el-table-column prop="lineNo" label="#" width="45" />
          <el-table-column label="物料" min-width="180">
            <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
          </el-table-column>
          <el-table-column label="出库数量" width="90" align="right"><template #default="{ row }">{{ formatQty(row.qty) }}</template></el-table-column>
          <el-table-column label="已退货" width="80" align="right"><template #default="{ row }">{{ formatQty(row.returnedQty) }}</template></el-table-column>
          <el-table-column prop="batchNo" label="批次号" width="120" />
          <el-table-column v-if="canViewSalPrice" label="含税单价" width="100" align="right"><template #default="{ row }">{{ formatPrice(row.priceWithTax) }}</template></el-table-column>
          <el-table-column v-if="canViewSalPrice" label="含税金额" width="110" align="right"><template #default="{ row }">{{ formatMoney(row.amountWithTax) }}</template></el-table-column>
          <el-table-column v-if="canViewInvCost" label="结转成本" width="105" align="right"><template #default="{ row }">{{ formatMoney(row.costAmount) }}</template></el-table-column>
        </el-table>

        <div class="flex items-center justify-between pt-2">
          <span class="font-medium text-sm text-gray-700">关联发运与物流签收记录（支持分批发货）</span>
          <el-button
            v-if="currentDetail?.docStatus === 'approved'"
            v-perm="'sal:shipment:add'"
            size="small"
            type="primary"
            @click="openQuickShipment(currentDetail)"
          >
            + 快捷创建发运单
          </el-button>
        </div>
        <el-table :data="linkedShipments" border size="small" empty-text="暂无发运记录">
          <el-table-column prop="shipmentNo" label="发运单号" width="160" />
          <el-table-column prop="carrier" label="承运商" width="120" />
          <el-table-column prop="trackingNo" label="运单号" width="160" />
          <el-table-column label="物流状态" width="100" align="center">
            <template #default="{ row }">
              <el-tag :type="metaOf(SHIP_STATUS_OPTIONS, row.shipStatus).type" size="small">
                {{ metaOf(SHIP_STATUS_OPTIONS, row.shipStatus).label }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="receiverName" label="收货人" width="100" />
          <el-table-column prop="receiptNote" label="签收回执" min-width="140" show-overflow-tooltip />
        </el-table>

        <DocAuditInfo :doc="currentDetail" />
      </div>
      <template v-if="currentDetail" #footer>
        <el-button @click="openTrace(currentDetail)">单据追溯</el-button>
        <el-button
          v-if="currentDetail.docStatus === 'approved'"
          v-perm="'sal:outbound:push'"
          type="success"
          @click="detailVisible = false; handlePushReturn(currentDetail)"
        >
          下推退货
        </el-button>
      </template>
    </el-drawer>

    <!-- 快捷创建发运单弹窗 -->
    <el-dialog v-model="shipDialogVisible" title="快捷创建发运单" width="520px" destroy-on-close>
      <el-form :model="shipForm" label-width="90px">
        <el-form-item label="承运商"><el-input v-model="shipForm.carrier" placeholder="如：顺丰 / 德邦 / 自提" /></el-form-item>
        <el-form-item label="运单号"><el-input v-model="shipForm.trackingNo" placeholder="物流单号" /></el-form-item>
        <el-form-item label="收货人"><el-input v-model="shipForm.receiverName" /></el-form-item>
        <el-form-item label="联系电话"><el-input v-model="shipForm.receiverPhone" /></el-form-item>
        <el-form-item label="收货地址"><el-input v-model="shipForm.shippingAddress" /></el-form-item>
        <el-form-item label="运费"><el-input v-model="shipForm.freightAmount" /></el-form-item>
        <el-form-item label="备注"><el-input v-model="shipForm.remark" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="shipDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="shipSaving" @click="submitQuickShipment">创建发运单</el-button>
      </template>
    </el-dialog>

    <DocTraceDrawer v-model="traceVisible" bill-type="sal_outbound" :bill-id="traceBillId" />
  </div>
</template>
