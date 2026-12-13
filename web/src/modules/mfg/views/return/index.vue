<template>
  <div class="p-4 space-y-4">
    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
        <div class="flex flex-wrap items-center gap-2">
          <el-input v-model="query.billNo" placeholder="退料单号 / 生产单号" clearable style="width: 200px" @keyup.enter="load" />
          <el-select v-model="query.docStatus" placeholder="单据状态" clearable style="width: 120px" @change="load">
            <el-option label="草稿" value="draft" />
            <el-option label="已审核" value="approved" />
          </el-select>
          <el-button type="primary" @click="load">查询</el-button>
        </div>
        <el-button v-perm="'mfg:return:add'" type="primary" @click="openCreate">新建生产退料单</el-button>
      </div>

      <el-table :data="list" v-loading="loading" border stripe>
        <el-table-column prop="billNo" label="退料单号" width="160" />
        <el-table-column prop="orderBillNo" label="生产单号" width="160" />
        <el-table-column prop="returnType" label="退料类型" width="110">
          <template #default="{ row }">
            <el-tag :type="row.returnType === 'defect' ? 'danger' : 'info'" size="small">
              {{ row.returnType === 'defect' ? '来料不良' : '余料退库' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="totalQty" label="退料总量" width="100" align="right" />
        <el-table-column prop="totalCostAmount" label="冲减成本金额" width="120" align="right" />
        <el-table-column prop="docStatus" label="状态" width="95">
          <template #default="{ row }">
            <el-tag :type="row.docStatus === 'approved' ? 'success' : 'info'" size="small">{{ row.docStatus }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="returnReason" label="退料原因" min-width="160" />
        <el-table-column label="操作" width="290" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openDetail(row.id)">详情/追溯</el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              v-perm="'mfg:return:edit'"
              link
              type="primary"
              size="small"
              @click="openEdit(row.id)"
            >
              编辑
            </el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'mfg:return:audit'" link type="success" size="small" @click="handleAudit(row.id)">
              审核过账
            </el-button>
            <el-button v-if="row.docStatus === 'approved'" v-perm="'mfg:return:unaudit'" link type="warning" size="small" @click="handleUnaudit(row.id)">
              反审核冲销
            </el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'mfg:return:remove'" link type="danger" size="small" @click="handleDelete(row.id)">
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" :title="editingId ? `编辑生产退料单 ${editingBillNo}` : '新建生产退料单'" width="960px">
      <el-form :model="form" label-width="100px">
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="生产订单" required>
              <el-select v-model="form.orderId" filterable :disabled="!!editingId" style="width: 100%" @change="loadOrderBoms">
                <el-option v-for="o in orders" :key="o.id" :label="`${o.billNo} - ${o.itemName}`" :value="o.id" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="退料类型">
              <el-radio-group v-model="form.returnType">
                <el-radio value="surplus">余料退库</el-radio>
                <el-radio value="defect">来料不良退库</el-radio>
              </el-radio-group>
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="退料原因">
          <el-input v-model="form.returnReason" placeholder="填写退料说明" />
        </el-form-item>
      </el-form>

      <el-table :data="form.items" border size="small">
        <el-table-column label="子件物料" min-width="160">
          <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column v-if="!editingId" prop="issuedQty" label="已领量" width="80" align="right" />
        <el-table-column label="本次退料量" width="125">
          <template #default="{ row }"><el-input-number v-model="row.qty" size="small" :min="0" style="width: 105px" /></template>
        </el-table-column>
        <el-table-column label="退入仓库" width="150">
          <template #default="{ row }">
            <el-select v-model="row.warehouseId" size="small" style="width: 100%" @change="ensureBatches(row.itemId)">
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="批次号（下拉/输入）" width="200">
          <template #default="{ row }">
            <el-select
              v-model="row.batchNo"
              size="small"
              filterable
              allow-create
              default-first-option
              clearable
              placeholder="选择或输入批次"
              style="width: 100%"
              @focus="ensureBatches(row.itemId)"
            >
              <el-option v-for="b in batchMap[row.itemId] || []" :key="b.batchNo" :label="b.label" :value="b.batchNo" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="105" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="primary" size="small" @click="splitRow($index)">+拆行</el-button>
            <el-button v-if="form.items.length > 1" link type="danger" size="small" @click="removeRow($index)">删</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="handleSave">{{ editingId ? '保存修改' : '保存退料草稿' }}</el-button>
      </template>
    </el-dialog>

    <DocDetailDrawer v-model="detailVisible" kind="return" :id="detailId" />
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  auditMfgReturn,
  createMfgReturn,
  deleteMfgReturn,
  getMfgOrder,
  getMfgReturn,
  listInvBatchesForPick,
  listMfgOrders,
  listMfgReturns,
  listWarehousesSimple,
  unauditMfgReturn,
  updateMfgReturn,
  type MfgOrderView,
  type MfgReturnView,
} from '../../api'
import DocDetailDrawer from '../../components/DocDetailDrawer.vue'

const loading = ref(false)
const saving = ref(false)
const detailVisible = ref(false)
const detailId = ref('')
const list = ref<MfgReturnView[]>([])
const query = reactive({ billNo: '', docStatus: '', page: 1, pageSize: 20 })

const dialogVisible = ref(false)
const editingId = ref('')
const editingBillNo = ref('')
const orders = ref<MfgOrderView[]>([])
const warehouses = ref<Array<{ id: string; whCode: string; whName: string }>>([])
const batchMap = reactive<Record<string, Array<{ batchNo: string; label: string }>>>({})
const form = reactive({ orderId: '', returnType: 'surplus', returnReason: '', remark: '', items: [] as any[] })

const ensureBatches = async (itemId: string, force = false) => {
  if (!itemId || (!force && batchMap[itemId])) return
  const res = await listInvBatchesForPick({ itemId, status: 'normal', pageSize: 100 }).catch(() => ({ list: [] }))
  batchMap[itemId] = (res.list || []).map((b) => ({
    batchNo: b.batchNo,
    label: b.expiryDate ? `${b.batchNo} · 效期${b.expiryDate.slice(0, 10)}` : b.batchNo,
  }))
}

const load = async () => {
  loading.value = true
  try {
    const res = await listMfgReturns(query)
    list.value = res.list || []
  } finally {
    loading.value = false
  }
}

const openCreate = async () => {
  const [oRes, wRes] = await Promise.all([listMfgOrders({ page: 1, pageSize: 100 }), listWarehousesSimple()])
  orders.value = (oRes.list || []).filter((o) => !o.closed)
  warehouses.value = wRes || []
  editingId.value = ''
  editingBillNo.value = ''
  form.orderId = ''
  form.returnType = 'surplus'
  form.returnReason = ''
  form.remark = ''
  form.items = []
  dialogVisible.value = true
}

const openEdit = async (id: string) => {
  const [ret, oRes, wRes] = await Promise.all([
    getMfgReturn(id),
    listMfgOrders({ page: 1, pageSize: 100 }),
    listWarehousesSimple(),
  ])
  orders.value = oRes.list || []
  warehouses.value = wRes || []
  editingId.value = ret.id
  editingBillNo.value = ret.billNo
  form.orderId = ret.orderId
  form.returnType = ret.returnType || 'surplus'
  form.returnReason = ret.returnReason || ''
  form.remark = ret.remark || ''
  form.items = (ret.items || []).map((it) => ({
    orderBomId: it.orderBomId,
    itemId: it.itemId,
    itemCode: it.itemCode,
    itemName: it.itemName,
    unitId: it.unitId,
    qty: Number(it.qty || 0),
    warehouseId: it.warehouseId,
    locationId: it.locationId,
    batchNo: it.batchNo || '',
    remark: it.remark || '',
  }))
  dialogVisible.value = true
  await Promise.all(form.items.map((it) => ensureBatches(it.itemId, true)))
}

const loadOrderBoms = async () => {
  if (!form.orderId) return
  const detail = await getMfgOrder(form.orderId)
  const defWh = warehouses.value[0]?.id || ''
  form.items = (detail.boms || [])
    .filter((b) => Number(b.issuedQty) > 0)
    .map((b) => ({
      orderBomId: b.id,
      itemId: b.childItemId,
      itemCode: b.itemCode,
      itemName: b.itemName,
      issuedQty: b.issuedQty,
      qty: 0,
      warehouseId: defWh,
      batchNo: '',
    }))
  await Promise.all(form.items.map((it) => ensureBatches(it.itemId, true)))
}

const splitRow = (index: number) => {
  const src = form.items[index]
  if (!src) return
  form.items.splice(index + 1, 0, { ...src, qty: 0, batchNo: '', locationId: undefined })
}

const removeRow = (index: number) => {
  if (form.items.length <= 1) return
  form.items.splice(index, 1)
}

const handleSave = async () => {
  const validItems = form.items.filter((i) => Number(i.qty) > 0)
  if (!form.orderId || !validItems.length) return ElMessage.warning('请选择生产订单并填写退料数量')
  const payload = {
    billDate: new Date().toISOString(),
    orderId: form.orderId,
    returnType: form.returnType,
    returnReason: form.returnReason,
    remark: form.remark,
    items: validItems.map((i) => ({
      orderBomId: i.orderBomId,
      itemId: i.itemId,
      unitId: i.unitId,
      qty: String(i.qty),
      warehouseId: i.warehouseId,
      locationId: i.locationId,
      batchNo: (i.batchNo || '').trim(),
      remark: i.remark || '',
    })),
  }
  saving.value = true
  try {
    if (editingId.value) {
      await updateMfgReturn(editingId.value, payload)
      ElMessage.success('退料单修改已保存')
    } else {
      await createMfgReturn(payload)
      ElMessage.success('退料草稿已创建')
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

const handleAudit = async (id: string) => {
  await auditMfgReturn(id)
  ElMessage.success('退料过账成功，已冲减工单材料成本')
  await load()
}

const openDetail = (id: string) => {
  detailId.value = id
  detailVisible.value = true
}

const handleUnaudit = async (id: string) => {
  await ElMessageBox.confirm('确认反审核并红字冲销该生产退料单？', '提示', { type: 'warning' })
  await unauditMfgReturn(id)
  ElMessage.success('已反审核冲销')
  await load()
}

const handleDelete = async (id: string) => {
  await ElMessageBox.confirm('确认删除该退料草稿？', '提示', { type: 'warning' })
  await deleteMfgReturn(id)
  ElMessage.success('已删除')
  await load()
}

onMounted(load)
</script>
