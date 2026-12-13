<template>
  <div class="p-4 space-y-4">
    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
        <div class="flex flex-wrap items-center gap-2">
          <el-input v-model="query.billNo" placeholder="入库单号 / 生产单号" clearable style="width: 200px" @keyup.enter="load" />
          <el-select v-model="query.docStatus" placeholder="单据状态" clearable style="width: 120px" @change="load">
            <el-option label="草稿" value="draft" />
            <el-option label="已审核" value="approved" />
          </el-select>
          <el-button type="primary" @click="load">查询</el-button>
        </div>
        <el-button v-perm="'mfg:receipt:add'" type="primary" @click="openCreate">新建完工入库单</el-button>
      </div>

      <el-table :data="list" v-loading="loading" border stripe>
        <el-table-column prop="billNo" label="入库单号" width="160" />
        <el-table-column prop="orderBillNo" label="生产单号" width="160" />
        <el-table-column prop="totalGoodQty" label="合格入库量" width="110" align="right" />
        <el-table-column prop="totalScrapQty" label="不良报废量" width="110" align="right" />
        <el-table-column prop="totalCostAmount" label="入库成本金额" width="125" align="right" />
        <el-table-column prop="docStatus" label="状态" width="95">
          <template #default="{ row }">
            <el-tag :type="row.docStatus === 'approved' ? 'success' : 'info'" size="small">{{ row.docStatus }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="150" />
        <el-table-column label="操作" width="290" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openDetail(row.id)">详情/追溯</el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              v-perm="'mfg:receipt:edit'"
              link
              type="primary"
              size="small"
              @click="openEdit(row.id)"
            >
              编辑
            </el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'mfg:receipt:audit'" link type="success" size="small" @click="handleAudit(row.id)">
              审核过账
            </el-button>
            <el-button v-if="row.docStatus === 'approved'" v-perm="'mfg:receipt:unaudit'" link type="warning" size="small" @click="handleUnaudit(row.id)">
              反审核冲销
            </el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'mfg:receipt:remove'" link type="danger" size="small" @click="handleDelete(row.id)">
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" :title="editingId ? `编辑生产完工入库单 ${editingBillNo}` : '新建生产完工入库单（支持分批入库）'" width="920px">
      <el-form :model="form" label-width="100px">
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="生产订单" required>
              <el-select v-model="form.orderId" filterable :disabled="!!editingId" style="width: 100%" @change="onOrderChange">
                <el-option v-for="o in orders" :key="o.id" :label="`${o.billNo} - ${o.itemName} (已完${o.completedQty}/${o.planQty})`" :value="o.id" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="备注">
              <el-input v-model="form.remark" placeholder="入库说明" />
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>

      <el-table :data="form.items" border size="small">
        <el-table-column label="入库仓库" width="160">
          <template #default="{ row }">
            <el-select v-model="row.warehouseId" size="small" style="width: 100%">
              <el-option v-for="w in warehouses" :key="w.id" :label="`${w.whCode} ${w.whName}`" :value="w.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="合格量" width="120">
          <template #default="{ row }"><el-input-number v-model="row.goodQty" size="small" :min="0" style="width: 100px" /></template>
        </el-table-column>
        <el-table-column label="不良量" width="115">
          <template #default="{ row }"><el-input-number v-model="row.scrapQty" size="small" :min="0" style="width: 95px" /></template>
        </el-table-column>
        <el-table-column label="批次号（可选/新输入）" width="210">
          <template #default="{ row }">
            <el-select
              v-model="row.batchNo"
              size="small"
              filterable
              allow-create
              default-first-option
              clearable
              placeholder="选择或输入新批号"
              style="width: 100%"
            >
              <el-option v-for="b in batchOpts" :key="b.batchNo" :label="b.label" :value="b.batchNo" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="序列号（多标签/逗号）" min-width="200">
          <template #default="{ row }">
            <el-select
              v-model="row.serialList"
              size="small"
              multiple
              filterable
              allow-create
              default-first-option
              collapse-tags
              collapse-tags-tooltip
              placeholder="输入序列号后回车"
              style="width: 100%"
            />
          </template>
        </el-table-column>
        <el-table-column label="操作" width="100" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="primary" size="small" @click="splitRow($index)">+拆行</el-button>
            <el-button v-if="form.items.length > 1" link type="danger" size="small" @click="removeRow($index)">删</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="handleSave">{{ editingId ? '保存修改' : '保存入库草稿' }}</el-button>
      </template>
    </el-dialog>

    <DocDetailDrawer v-model="detailVisible" kind="receipt" :id="detailId" />
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  auditMfgReceipt,
  createMfgReceipt,
  deleteMfgReceipt,
  getMfgReceipt,
  listInvBatchesForPick,
  listMfgOrders,
  listMfgReceipts,
  listWarehousesSimple,
  unauditMfgReceipt,
  updateMfgReceipt,
  type MfgOrderView,
  type MfgReceiptView,
} from '../../api'
import DocDetailDrawer from '../../components/DocDetailDrawer.vue'

const loading = ref(false)
const saving = ref(false)
const detailVisible = ref(false)
const detailId = ref('')
const list = ref<MfgReceiptView[]>([])
const query = reactive({ billNo: '', docStatus: '', page: 1, pageSize: 20 })

const dialogVisible = ref(false)
const editingId = ref('')
const editingBillNo = ref('')
const orders = ref<MfgOrderView[]>([])
const warehouses = ref<Array<{ id: string; whCode: string; whName: string }>>([])
const batchOpts = ref<Array<{ batchNo: string; label: string }>>([])
const form = reactive({ orderId: '', remark: '', items: [] as any[] })

const loadBatchesForOrder = async (orderId: string) => {
  const ord = orders.value.find((o) => o.id === orderId)
  if (!ord?.itemId) {
    batchOpts.value = []
    return
  }
  const res = await listInvBatchesForPick({ itemId: ord.itemId, status: 'normal', pageSize: 100 }).catch(() => ({ list: [] }))
  batchOpts.value = (res.list || []).map((b) => ({
    batchNo: b.batchNo,
    label: b.expiryDate ? `${b.batchNo} · 效期${b.expiryDate.slice(0, 10)}` : b.batchNo,
  }))
}

const onOrderChange = async () => {
  const ord = orders.value.find((o) => o.id === form.orderId)
  if (ord && form.items.length === 1 && !editingId.value) {
    const rem = Math.max(0, Number(ord.planQty || 0) - Number(ord.completedQty || 0))
    if (rem > 0) form.items[0].goodQty = rem
    if (ord.targetWhId) form.items[0].warehouseId = ord.targetWhId
  }
  await loadBatchesForOrder(form.orderId)
}

const load = async () => {
  loading.value = true
  try {
    const res = await listMfgReceipts(query)
    list.value = res.list || []
  } finally {
    loading.value = false
  }
}

const openCreate = async () => {
  const [oRes, wRes] = await Promise.all([listMfgOrders({ page: 1, pageSize: 100 }), listWarehousesSimple()])
  orders.value = (oRes.list || []).filter((o) => o.docStatus === 'approved' && !o.closed)
  warehouses.value = wRes || []
  editingId.value = ''
  editingBillNo.value = ''
  form.orderId = ''
  form.remark = ''
  form.items = [{
    warehouseId: warehouses.value[0]?.id || '',
    goodQty: 1,
    scrapQty: 0,
    batchNo: '',
    serialList: [] as string[],
  }]
  batchOpts.value = []
  dialogVisible.value = true
}

const openEdit = async (id: string) => {
  const [rec, oRes, wRes] = await Promise.all([
    getMfgReceipt(id),
    listMfgOrders({ page: 1, pageSize: 100 }),
    listWarehousesSimple(),
  ])
  orders.value = oRes.list || []
  warehouses.value = wRes || []
  editingId.value = rec.id
  editingBillNo.value = rec.billNo
  form.orderId = rec.orderId
  form.remark = rec.remark || ''
  form.items = (rec.items || []).map((it) => ({
    warehouseId: it.warehouseId,
    locationId: it.locationId,
    goodQty: Number(it.goodQty || 0),
    scrapQty: Number(it.scrapQty || 0),
    batchNo: it.batchNo || '',
    serialList: (it.serialNos || '')
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean),
    remark: it.remark || '',
  }))
  dialogVisible.value = true
  await loadBatchesForOrder(rec.orderId)
}

const splitRow = (index: number) => {
  const src = form.items[index]
  if (!src) return
  form.items.splice(index + 1, 0, { ...src, goodQty: 0, scrapQty: 0, batchNo: '', serialList: [], locationId: undefined })
}

const removeRow = (index: number) => {
  if (form.items.length <= 1) return
  form.items.splice(index, 1)
}

const handleSave = async () => {
  const validItems = form.items.filter((i) => Number(i.goodQty) > 0 || Number(i.scrapQty) > 0)
  if (!form.orderId || !validItems.length || validItems.some((i) => !i.warehouseId)) {
    return ElMessage.warning('请选择生产订单、入库仓并填写数量')
  }
  const payload = {
    billDate: new Date().toISOString(),
    orderId: form.orderId,
    warehouseId: validItems[0].warehouseId,
    remark: form.remark,
    items: validItems.map((i) => ({
      goodQty: String(i.goodQty || 0),
      scrapQty: String(i.scrapQty || 0),
      warehouseId: i.warehouseId,
      locationId: i.locationId,
      batchNo: (i.batchNo || '').trim(),
      serialNos: Array.isArray(i.serialList) ? i.serialList.join(',') : '',
      remark: i.remark || '',
    })),
  }
  saving.value = true
  try {
    if (editingId.value) {
      await updateMfgReceipt(editingId.value, payload)
      ElMessage.success('入库单修改已保存')
    } else {
      await createMfgReceipt(payload)
      ElMessage.success('完工入库草稿已创建')
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

const handleAudit = async (id: string) => {
  await auditMfgReceipt(id)
  ElMessage.success('完工入库过账成功，已按分批成本入账')
  await load()
}

const openDetail = (id: string) => {
  detailId.value = id
  detailVisible.value = true
}

const handleUnaudit = async (id: string) => {
  await ElMessageBox.confirm('确认反审核并红字冲销该完工入库单？', '提示', { type: 'warning' })
  await unauditMfgReceipt(id)
  ElMessage.success('已反审核冲销')
  await load()
}

const handleDelete = async (id: string) => {
  await ElMessageBox.confirm('确认删除该入库草稿？', '提示', { type: 'warning' })
  await deleteMfgReceipt(id)
  ElMessage.success('已删除')
  await load()
}

onMounted(load)
</script>
