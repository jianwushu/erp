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
const customers = ref<any[]>([])
const warehouses = ref<any[]>([])
const items = ref<any[]>([])

const createDrawer = ref(false)
const shortageDialog = ref(false)
const shortages = ref<any[]>([])

const form = reactive({
  customerId: '',
  warehouseId: '',
  lockStock: true,
  remark: '',
  items: [{ itemId: '', unitId: '', qty: '1', priceExclTax: '0', discountRate: '0', taxRate: '13' }]
})

const totalAmountInclTax = computed(() => {
  return form.items
    .reduce((acc, row) => {
      try {
        const q = new Decimal(row.qty || 0)
        const p = new Decimal(row.priceExclTax || 0)
        const d = new Decimal(1).sub(new Decimal(row.discountRate || 0).div(100))
        const t = new Decimal(1).plus(new Decimal(row.taxRate || 0).div(100))
        return acc.plus(q.mul(p).mul(d).mul(t))
      } catch {
        return acc
      }
    }, new Decimal(0))
    .toFixed(2)
})

const flowSteps = [
  { title: '1. 创建销售订单' },
  { title: '2. 审核并自动锁库' },
  { title: '3. 下推销售出库' },
  { title: '4. 核销锁库与发货' }
]

async function loadOrders() {
  loading.value = true
  try {
    const res = await api.listSalOrders({ page: 1, pageSize: 50, status: statusFilter.value })
    list.value = res?.list || []
  } finally {
    loading.value = false
  }
}

async function openCreate() {
  const [custs, whs, its] = await Promise.all([
    api.listCustomers({ page: 1, pageSize: 100 }),
    api.listWarehouses(),
    api.listItems({ page: 1, pageSize: 100 })
  ])
  customers.value = custs?.list || []
  warehouses.value = whs || []
  items.value = its?.list || []
  form.customerId = customers.value[0]?.id || ''
  form.warehouseId = warehouses.value[0]?.id || ''
  form.lockStock = true
  form.remark = ''
  form.items = [{ itemId: items.value[0]?.id || '', unitId: items.value[0]?.baseUnitId || '', qty: '5', priceExclTax: '150', discountRate: '0', taxRate: '13' }]
  createDrawer.value = true
}

function addRow() {
  form.items.push({ itemId: '', unitId: '', qty: '1', priceExclTax: '0', discountRate: '0', taxRate: '13' })
}

function onItemSelect(row: any) {
  const found = items.value.find((i) => i.id === row.itemId)
  if (found) {
    row.unitId = found.baseUnitId
    row.priceExclTax = found.refSalPrice || '0'
    row.taxRate = found.defaultTaxRate || '13'
  }
}

async function submitCreate() {
  await api.createSalOrder(form)
  ElMessage.success('销售订单草稿已创建')
  createDrawer.value = false
  loadOrders()
}

async function handleSubmit(row: any) {
  await api.submitSalOrder(row.id)
  ElMessage.success('已提交审核')
  loadOrders()
}

async function handleDecide(row: any, decision: 'approved' | 'rejected') {
  try {
    await api.decideSalOrder(row.id, decision)
    ElMessage.success(decision === 'approved' ? '审核通过并已完成库存预留锁定' : '已驳回')
    loadOrders()
  } catch (err: any) {
    if (Array.isArray(err?.detail) && err.detail.length > 0) {
      shortages.value = err.detail
      shortageDialog.value = true
    }
  }
}

async function handleClose(row: any) {
  await ElMessageBox.confirm('结案后将立即释放该订单未发货部分的库存预留，确认继续？', '结案并释放锁库')
  await api.closeSalOrder(row.id)
  ElMessage.success('订单已结案，预留库存已释放')
  loadOrders()
}

async function handleQuickDeliver(row: any) {
  const detail = await api.getSalOrder(row.id)
  const pendingItems = (detail.items || [])
    .map((it: any) => ({ ...it, remain: new Decimal(it.baseQty).sub(it.shippedQty || 0) }))
    .filter((it: any) => it.remain.gt(0))

  if (pendingItems.length === 0) {
    ElMessage.info('该订单已全部发货完成')
    return
  }

  await ElMessageBox.confirm('确认按剩余未发数量生成销售出库单并立即过账核销锁库？', `下推出库 · ${row.orderNo}`)
  const dn = await api.createSalDelivery({
    sourceOrderId: detail.id,
    warehouseId: detail.warehouseId || pendingItems[0].warehouseId,
    remark: `由 ${detail.orderNo} 一键下推出库`,
    items: pendingItems.map((it: any) => ({
      sourceOrderItemId: it.id,
      itemId: it.itemId,
      unitId: it.unitId,
      qty: it.remain.toString()
    }))
  })
  await api.postSalDelivery(dn.id)
  ElMessage.success(`出库单 ${dn.deliveryNo} 已过账，库存已扣减并核销锁库`)
  loadOrders()
}

onMounted(loadOrders)
</script>

<template>
  <div>
    <DocFlowSteps
      data-tour="so-flow-steps"
      :steps="flowSteps"
      :active="1"
      next-label="+ 新建销售订单"
      @next="openCreate"
    />

    <div class="erp-card">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
        <el-radio-group v-model="statusFilter" @change="loadOrders">
          <el-radio-button value="">全部</el-radio-button>
          <el-radio-button value="draft">草稿</el-radio-button>
          <el-radio-button value="pending">待审核</el-radio-button>
          <el-radio-button value="approved">待发货(已锁库)</el-radio-button>
          <el-radio-button value="partial_shipped">部分发货</el-radio-button>
          <el-radio-button value="completed">已完成</el-radio-button>
        </el-radio-group>
        <el-button v-permission="'scm:so:add'" data-tour="so-btn-create" type="primary" @click="openCreate">+ 新建销售订单</el-button>
      </div>

      <el-table :data="list" v-loading="loading" border stripe>
        <el-table-column prop="orderNo" label="销售订单号" width="180" />
        <el-table-column prop="orderDate" label="下单日期" width="120" />
        <el-table-column v-if="authStore.fieldPerms.salPrice" prop="amountInclTax" label="含税总额" width="110" align="right" />
        <el-table-column label="自动锁库" width="90" align="center">
          <template #default="{ row }">
            <el-tag size="small" :type="row.lockStock ? 'success' : 'info'">{{ row.lockStock ? '开启' : '关闭' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="130">
          <template #default="{ row }">
            <el-tag size="small" :type="row.status === 'completed' ? 'success' : row.status === 'pending' ? 'warning' : 'primary'">
              {{ row.status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" min-width="260" fixed="right">
          <template #default="{ row }">
            <el-button v-if="(row.status === 'draft' || row.status === 'rejected') && authStore.hasPerm('scm:so:add')" link type="primary" @click="handleSubmit(row)">提交审核</el-button>
            <el-button v-if="row.status === 'pending' && authStore.hasPerm('scm:so:approve')" link type="success" @click="handleDecide(row, 'approved')">审核并锁库</el-button>
            <el-button v-if="row.status === 'pending' && authStore.hasPerm('scm:so:approve')" link type="danger" @click="handleDecide(row, 'rejected')">驳回</el-button>
            <el-button v-if="(row.status === 'approved' || row.status === 'partial_shipped') && authStore.hasPerm('scm:dn:post')" link type="warning" @click="handleQuickDeliver(row)">一键下推出库</el-button>
            <el-button v-if="(row.status === 'approved' || row.status === 'partial_shipped') && authStore.hasPerm('scm:so:approve')" link type="info" @click="handleClose(row)">结案释放</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <!-- 新建销售订单抽屉 -->
    <el-drawer v-model="createDrawer" title="新建销售订单" size="780px">
      <el-form :model="form" label-width="90px">
        <div class="grid grid-cols-3 gap-3">
          <el-form-item label="客户" required>
            <el-select v-model="form.customerId" filterable class="w-full">
              <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="发货仓库" required>
            <el-select v-model="form.warehouseId" class="w-full">
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="审核锁库">
            <el-switch v-model="form.lockStock" />
          </el-form-item>
        </div>

        <div class="flex justify-between items-center mb-2 mt-2">
          <span class="font-medium text-sm">销售明细行</span>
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
          <el-table-column label="数量" width="90"><template #default="{ row }"><el-input v-model="row.qty" /></template></el-table-column>
          <el-table-column label="未税单价" width="100"><template #default="{ row }"><el-input v-model="row.priceExclTax" /></template></el-table-column>
          <el-table-column label="折扣(%)" width="85"><template #default="{ row }"><el-input v-model="row.discountRate" /></template></el-table-column>
          <el-table-column label="税率(%)" width="85"><template #default="{ row }"><el-input v-model="row.taxRate" /></template></el-table-column>
          <el-table-column label="删" width="60">
            <template #default="{ $index }">
              <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
            </template>
          </el-table-column>
        </el-table>

        <div class="text-right mt-3 text-sm font-semibold text-emerald-600">
          含税总额预估：¥ {{ totalAmountInclTax }}
        </div>
      </el-form>
      <template #footer>
        <el-button @click="createDrawer = false">取消</el-button>
        <el-button type="primary" @click="submitCreate">保存草稿</el-button>
      </template>
    </el-drawer>

    <!-- 锁库不足结构化缺口弹窗 -->
    <el-dialog v-model="shortageDialog" title="可用库存不足，锁库失败" width="620px">
      <p class="text-xs text-slate-500 mb-3">以下物料在目标仓库的可用库存不足，您可以调整数量、切换发货仓库或先进行采购入库：</p>
      <el-table :data="shortages" border>
        <el-table-column prop="itemId" label="物料 ID" min-width="180" show-overflow-tooltip />
        <el-table-column prop="requiredQty" label="需求量" width="90" align="right" />
        <el-table-column prop="availableQty" label="当前可用" width="90" align="right" />
        <el-table-column prop="shortageQty" label="缺口数量" width="90" align="right">
          <template #default="{ row }">
            <span class="text-red-600 font-bold">{{ row.shortageQty }}</span>
          </template>
        </el-table-column>
      </el-table>
    </el-dialog>
  </div>
</template>
