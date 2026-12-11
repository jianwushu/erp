<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import Decimal from 'decimal.js'
import { api } from '@/api'
import { useAuthStore } from '@/stores/auth'
import DocFlowSteps from '@/components/DocFlowSteps.vue'

const authStore = useAuthStore()
const loading = ref(false)
const list = ref<any[]>([])
const statusFilter = ref('')
const suppliers = ref<any[]>([])
const warehouses = ref<any[]>([])
const items = ref<any[]>([])

const createDrawer = ref(false)
const form = reactive({
  supplierId: '',
  warehouseId: '',
  remark: '',
  items: [{ itemId: '', unitId: '', qty: '1', priceExclTax: '0', taxRate: '13' }]
})

const totalAmountInclTax = computed(() => {
  return form.items
    .reduce((acc, row) => {
      try {
        const q = new Decimal(row.qty || 0)
        const p = new Decimal(row.priceExclTax || 0)
        const r = new Decimal(row.taxRate || 0).div(100).plus(1)
        return acc.plus(q.mul(p).mul(r))
      } catch {
        return acc
      }
    }, new Decimal(0))
    .toFixed(2)
})

const flowSteps = [
  { title: '1. 创建采购订单' },
  { title: '2. 提交并审核' },
  { title: '3. 下推采购收货' },
  { title: '4. 过账入库' }
]

async function loadOrders() {
  loading.value = true
  try {
    const res = await api.listPurOrders({ page: 1, pageSize: 50, status: statusFilter.value })
    list.value = res?.list || []
  } finally {
    loading.value = false
  }
}

async function openCreate() {
  const [sups, whs, its] = await Promise.all([
    api.listSuppliers({ page: 1, pageSize: 100 }),
    api.listWarehouses(),
    api.listItems({ page: 1, pageSize: 100 })
  ])
  suppliers.value = sups?.list || []
  warehouses.value = whs || []
  items.value = its?.list || []
  form.supplierId = suppliers.value[0]?.id || ''
  form.warehouseId = warehouses.value[0]?.id || ''
  form.remark = ''
  form.items = [{ itemId: items.value[0]?.id || '', unitId: items.value[0]?.baseUnitId || '', qty: '10', priceExclTax: '100', taxRate: '13' }]
  createDrawer.value = true
}

function addRow() {
  form.items.push({ itemId: '', unitId: '', qty: '1', priceExclTax: '0', taxRate: '13' })
}

function onItemSelect(row: any) {
  const found = items.value.find((i) => i.id === row.itemId)
  if (found) {
    row.unitId = found.baseUnitId
    row.priceExclTax = found.refPurPrice || '0'
    row.taxRate = found.defaultTaxRate || '13'
  }
}

async function submitCreate() {
  await api.createPurOrder(form)
  ElMessage.success('采购订单草稿已创建')
  createDrawer.value = false
  loadOrders()
}

async function handleSubmit(row: any) {
  await api.submitPurOrder(row.id)
  ElMessage.success('已提交审核')
  loadOrders()
}

async function handleDecide(row: any, decision: 'approved' | 'rejected') {
  await api.decidePurOrder(row.id, decision)
  ElMessage.success(decision === 'approved' ? '审核通过，可下推收货' : '已驳回')
  loadOrders()
}

async function handleQuickReceive(row: any) {
  const detail = await api.getPurOrder(row.id)
  const pendingItems = (detail.items || [])
    .map((it: any) => {
      const remain = new Decimal(it.baseQty).sub(it.receivedQty || 0)
      return { ...it, remain }
    })
    .filter((it: any) => it.remain.gt(0))

  if (pendingItems.length === 0) {
    ElMessage.info('该订单已全部收货完成')
    return
  }

  await ElMessageBox.confirm(`确认按剩余未收数量一键生成采购收货单并立即过账入库？`, `下推收货 · ${row.orderNo}`)
  const rec = await api.createPurReceipt({
    sourceOrderId: detail.id,
    supplierId: detail.supplierId,
    warehouseId: detail.warehouseId || pendingItems[0].warehouseId,
    remark: `由 ${detail.orderNo} 一键下推收货`,
    items: pendingItems.map((it: any) => ({
      sourceOrderItemId: it.id,
      itemId: it.itemId,
      unitId: it.unitId,
      qty: it.remain.toString(),
      unitCostExclTax: it.priceExclTax,
      taxRate: it.taxRate
    }))
  })
  await api.postPurReceipt(rec.id)
  ElMessage.success(`收货单 ${rec.receiptNo} 已过账，实时库存与移动加权成本已更新`)
  loadOrders()
}

onMounted(loadOrders)
</script>

<template>
  <div>
    <DocFlowSteps
      data-tour="po-flow-steps"
      :steps="flowSteps"
      :active="1"
      next-label="+ 新建采购订单"
      @next="openCreate"
    />

    <div class="erp-card">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
        <el-radio-group data-tour="po-status-tabs" v-model="statusFilter" @change="loadOrders">
          <el-radio-button value="">全部</el-radio-button>
          <el-radio-button value="draft">草稿</el-radio-button>
          <el-radio-button value="pending">待审核</el-radio-button>
          <el-radio-button value="approved">待收货</el-radio-button>
          <el-radio-button value="partial_received">部分收货</el-radio-button>
          <el-radio-button value="completed">已完成</el-radio-button>
        </el-radio-group>
        <el-button v-permission="'scm:po:add'" data-tour="po-btn-create" type="primary" @click="openCreate">+ 新建采购订单</el-button>
      </div>

      <el-table :data="list" v-loading="loading" border stripe>
        <el-table-column prop="orderNo" label="采购订单号" width="180" />
        <el-table-column prop="orderDate" label="下单日期" width="120" />
        <el-table-column v-if="authStore.fieldPerms.purPrice" prop="amountExclTax" label="未税总额" width="110" align="right" />
        <el-table-column v-if="authStore.fieldPerms.purPrice" prop="amountInclTax" label="含税总额" width="110" align="right" />
        <el-table-column prop="status" label="状态" width="120">
          <template #default="{ row }">
            <el-tag size="small" :type="row.status === 'completed' ? 'success' : row.status === 'pending' ? 'warning' : 'primary'">
              {{ row.status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="createdBy" label="制单人" width="100" />
        <el-table-column label="操作" min-width="240" fixed="right">
          <template #default="{ row }">
            <el-button v-if="(row.status === 'draft' || row.status === 'rejected') && authStore.hasPerm('scm:po:add')" link type="primary" @click="handleSubmit(row)">提交审核</el-button>
            <el-button v-if="row.status === 'pending' && authStore.hasPerm('scm:po:approve')" link type="success" @click="handleDecide(row, 'approved')">审核通过</el-button>
            <el-button v-if="row.status === 'pending' && authStore.hasPerm('scm:po:approve')" link type="danger" @click="handleDecide(row, 'rejected')">驳回</el-button>
            <el-button v-if="(row.status === 'approved' || row.status === 'partial_received') && authStore.hasPerm('scm:grn:post')" link type="warning" @click="handleQuickReceive(row)">一键下推收货入库</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <el-drawer v-model="createDrawer" title="新建采购订单" size="780px">
      <el-form :model="form" label-width="90px">
        <div class="grid grid-cols-2 gap-3">
          <el-form-item label="供应商" required>
            <el-select v-model="form.supplierId" filterable class="w-full">
              <el-option v-for="s in suppliers" :key="s.id" :label="s.supplierName" :value="s.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="收货仓库" required>
            <el-select v-model="form.warehouseId" class="w-full">
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
          </el-form-item>
        </div>

        <div class="flex justify-between items-center mb-2 mt-2">
          <span class="font-medium text-sm">采购明细行</span>
          <el-button type="primary" plain @click="addRow">+ 加一行</el-button>
        </div>

        <el-table :data="form.items" border>
          <el-table-column label="物料" min-width="180">
            <template #default="{ row }">
              <el-select v-model="row.itemId" filterable class="w-full" @change="onItemSelect(row)">
                <el-option v-for="i in items" :key="i.id" :label="`${i.itemCode} - ${i.itemName}`" :value="i.id" />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column label="数量" width="100">
            <template #default="{ row }"><el-input v-model="row.qty" /></template>
          </el-table-column>
          <el-table-column label="未税单价" width="110">
            <template #default="{ row }"><el-input v-model="row.priceExclTax" /></template>
          </el-table-column>
          <el-table-column label="税率(%)" width="90">
            <template #default="{ row }"><el-input v-model="row.taxRate" /></template>
          </el-table-column>
          <el-table-column label="操作" width="70">
            <template #default="{ $index }">
              <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
            </template>
          </el-table-column>
        </el-table>

        <div class="text-right mt-3 text-sm font-semibold text-blue-600">
          含税总额预估：¥ {{ totalAmountInclTax }}
        </div>
      </el-form>
      <template #footer>
        <el-button @click="createDrawer = false">取消</el-button>
        <el-button type="primary" @click="submitCreate">保存草稿</el-button>
      </template>
    </el-drawer>
  </div>
</template>
