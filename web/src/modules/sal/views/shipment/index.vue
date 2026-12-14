<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { DocTraceDrawer } from '@/erp-kit'
import { listCustomers, unwrapList, type MdmCustomer } from '@/modules/mdm/api'
import {
  createShipment,
  deleteShipment,
  deliverShipment,
  dispatchShipment,
  formatDate,
  formatMoney,
  listOutbounds,
  listShipments,
  metaOf,
  SHIP_STATUS_OPTIONS,
  updateShipment,
  type SalOutbound,
  type SalShipment,
} from '../../api'

const customers = ref<MdmCustomer[]>([])
const outbounds = ref<SalOutbound[]>([])

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalShipment>(listShipments, { keyword: '', customerId: '', shipStatus: '' })

async function loadRefs() {
  const [cRes, obRes] = await Promise.all([
    listCustomers({ page: 1, pageSize: 500 }),
    listOutbounds({ page: 1, pageSize: 200, docStatus: 'approved' }),
  ])
  customers.value = unwrapList<MdmCustomer>(cRes)
  outbounds.value = obRes.list || []
}

const dialogVisible = ref(false)
const saving = ref(false)
const editingId = ref('')
const form = reactive({
  customerId: '',
  outboundIds: [] as string[],
  carrier: '',
  trackingNo: '',
  receiverName: '',
  receiverPhone: '',
  shippingAddress: '',
  freightAmount: '0',
  remark: '',
})

function openCreate() {
  editingId.value = ''
  Object.assign(form, {
    customerId: '',
    outboundIds: [],
    carrier: '',
    trackingNo: '',
    receiverName: '',
    receiverPhone: '',
    shippingAddress: '',
    freightAmount: '0',
    remark: '',
  })
  dialogVisible.value = true
}

function openEdit(row: SalShipment) {
  editingId.value = row.id
  Object.assign(form, {
    customerId: row.customerId,
    outboundIds: row.outboundIds || [],
    carrier: row.carrier || '',
    trackingNo: row.trackingNo || '',
    receiverName: row.receiverName || '',
    receiverPhone: row.receiverPhone || '',
    shippingAddress: row.shippingAddress || '',
    freightAmount: String(row.freightAmount || '0'),
    remark: row.remark || '',
  })
  dialogVisible.value = true
}

async function submitForm() {
  if (!form.customerId) {
    ElMessage.warning('请选择客户')
    return
  }
  saving.value = true
  try {
    if (editingId.value) {
      await updateShipment(editingId.value, form)
    } else {
      await createShipment(form)
    }
    ElMessage.success('保存成功')
    dialogVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleDispatch(row: SalShipment) {
  await dispatchShipment(row.id)
  ElMessage.success('已标记发运在途')
  refresh()
}

async function handleDeliver(row: SalShipment) {
  const { value } = await ElMessageBox.prompt('请输入签收回执备注（可选）', '确认签收', { inputValue: '客户已正常签收' })
  await deliverShipment(row.id, value || '')
  ElMessage.success('已签收')
  refresh()
}

async function handleDelete(row: SalShipment) {
  await ElMessageBox.confirm(`确认删除发运记录 ${row.shipmentNo}？`, '删除确认', { type: 'warning' })
  await deleteShipment(row.id)
  ElMessage.success('已删除')
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalShipment) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const detailVisible = ref(false)
const currentDetail = ref<SalShipment | null>(null)
function openDetail(row: SalShipment) {
  currentDetail.value = row
  detailVisible.value = true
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
        <el-form-item label="关键词"><el-input v-model="query.keyword" placeholder="发运单/运单号/承运商" clearable style="width: 190px" /></el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.shipStatus" clearable placeholder="全部" style="width: 120px">
            <el-option v-for="o in SHIP_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
          <el-button v-perm="'sal:shipment:add'" type="success" @click="openCreate">新增发运</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <el-table v-loading="loading" :data="rows" border stripe>
        <el-table-column prop="shipmentNo" label="发运单号" width="160">
          <template #default="{ row }">
            <el-link type="primary" @click="openDetail(row)">{{ row.shipmentNo }}</el-link>
          </template>
        </el-table-column>
        <el-table-column prop="customerName" label="客户" width="150" show-overflow-tooltip />
        <el-table-column prop="outboundNos" label="关联出库单" min-width="180" show-overflow-tooltip />
        <el-table-column prop="carrier" label="承运商" width="120" />
        <el-table-column prop="trackingNo" label="运单号" width="150" />
        <el-table-column label="运费" width="95" align="right"><template #default="{ row }">{{ formatMoney(row.freightAmount) }}</template></el-table-column>
        <el-table-column label="状态" width="95">
          <template #default="{ row }">
            <el-tag :type="metaOf(SHIP_STATUS_OPTIONS, row.shipStatus).type" size="small">{{ metaOf(SHIP_STATUS_OPTIONS, row.shipStatus).label }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="发运/签收日" width="115">
          <template #default="{ row }">{{ formatDate(row.deliveredAt || row.shippedAt) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="260" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row)">详情</el-button>
            <el-button v-if="row.shipStatus !== 'delivered'" v-perm="'sal:shipment:edit'" link type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button v-if="row.shipStatus === 'pending'" v-perm="'sal:shipment:deliver'" link type="primary" @click="handleDispatch(row)">发货</el-button>
            <el-button v-if="row.shipStatus === 'shipped'" v-perm="'sal:shipment:deliver'" link type="success" @click="handleDeliver(row)">签收</el-button>
            <el-button link @click="openTrace(row)">追溯</el-button>
            <el-button v-if="row.shipStatus === 'pending'" v-perm="'sal:shipment:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="mt-3 flex justify-end">
        <el-pagination v-model:current-page="page" v-model:page-size="pageSize" :total="total" layout="total, sizes, prev, pager, next" @change="refresh" />
      </div>
    </el-card>

    <el-dialog v-model="dialogVisible" :title="editingId ? '编辑发运记录' : '新增发运记录'" width="680px" destroy-on-close>
      <el-form :model="form" label-width="95px">
        <el-form-item label="客户" required>
          <el-select v-model="form.customerId" filterable style="width: 100%">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="关联出库单">
          <el-select v-model="form.outboundIds" multiple filterable style="width: 100%">
            <el-option v-for="ob in outbounds" :key="ob.id" :label="`${ob.billNo} (${ob.customerName || ''})`" :value="ob.id" />
          </el-select>
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="承运商"><el-input v-model="form.carrier" /></el-form-item></el-col>
          <el-col :span="12"><el-form-item label="运单号"><el-input v-model="form.trackingNo" /></el-form-item></el-col>
          <el-col :span="12"><el-form-item label="收货人"><el-input v-model="form.receiverName" /></el-form-item></el-col>
          <el-col :span="12"><el-form-item label="联系电话"><el-input v-model="form.receiverPhone" /></el-form-item></el-col>
          <el-col :span="12"><el-form-item label="运费"><el-input v-model="form.freightAmount" /></el-form-item></el-col>
        </el-row>
        <el-form-item label="收货地址"><el-input v-model="form.shippingAddress" /></el-form-item>
        <el-form-item label="备注"><el-input v-model="form.remark" type="textarea" rows="2" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submitForm">保存</el-button>
      </template>
    </el-dialog>

    <el-drawer v-model="detailVisible" :title="`发运单详情 ${currentDetail?.shipmentNo || ''}`" size="640px" destroy-on-close>
      <el-descriptions v-if="currentDetail" :column="2" border size="small">
        <el-descriptions-item label="发运单号">{{ currentDetail.shipmentNo }}</el-descriptions-item>
        <el-descriptions-item label="物流状态">
          <el-tag :type="metaOf(SHIP_STATUS_OPTIONS, currentDetail.shipStatus).type" size="small">
            {{ metaOf(SHIP_STATUS_OPTIONS, currentDetail.shipStatus).label }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="客户">{{ currentDetail.customerName }}</el-descriptions-item>
        <el-descriptions-item label="运费">{{ formatMoney(currentDetail.freightAmount) }}</el-descriptions-item>
        <el-descriptions-item label="关联出库单" :span="2">{{ currentDetail.outboundNos || '-' }}</el-descriptions-item>
        <el-descriptions-item label="承运商">{{ currentDetail.carrier || '-' }}</el-descriptions-item>
        <el-descriptions-item label="运单号">{{ currentDetail.trackingNo || '-' }}</el-descriptions-item>
        <el-descriptions-item label="收货人">{{ currentDetail.receiverName || '-' }}</el-descriptions-item>
        <el-descriptions-item label="联系电话">{{ currentDetail.receiverPhone || '-' }}</el-descriptions-item>
        <el-descriptions-item label="收货地址" :span="2">{{ currentDetail.shippingAddress || '-' }}</el-descriptions-item>
        <el-descriptions-item label="发货时间">{{ formatDate(currentDetail.shippedAt) }}</el-descriptions-item>
        <el-descriptions-item label="签收时间">{{ formatDate(currentDetail.deliveredAt) }}</el-descriptions-item>
        <el-descriptions-item label="签收回执" :span="2">{{ currentDetail.receiptNote || '-' }}</el-descriptions-item>
        <el-descriptions-item label="备注" :span="2">{{ currentDetail.remark || '-' }}</el-descriptions-item>
      </el-descriptions>
      <template v-if="currentDetail" #footer>
        <el-button @click="openTrace(currentDetail)">单据追溯</el-button>
        <el-button v-if="currentDetail.shipStatus === 'pending'" v-perm="'sal:shipment:deliver'" type="primary" @click="detailVisible = false; handleDispatch(currentDetail)">标记发货</el-button>
        <el-button v-if="currentDetail.shipStatus === 'shipped'" v-perm="'sal:shipment:deliver'" type="success" @click="detailVisible = false; handleDeliver(currentDetail)">确认签收</el-button>
      </template>
    </el-drawer>

    <DocTraceDrawer v-model="traceVisible" bill-type="sal_shipment" :bill-id="traceBillId" />
  </div>
</template>
