<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '@/api'
import { useAuthStore } from '@/stores/auth'

const authStore = useAuthStore()
const loading = ref(false)
const list = ref<any[]>([])
const warehouses = ref<any[]>([])
const items = ref<any[]>([])
const query = reactive({ page: 1, pageSize: 20, keyword: '', warehouseId: '' })

const initDrawer = ref(false)
const initForm = reactive({
  warehouseId: '',
  itemId: '',
  batchNo: '',
  qty: '10',
  unitCost: '0',
  remark: '期初库存录入'
})

async function loadData() {
  loading.value = true
  try {
    const res = await api.listStocks(query)
    list.value = res?.list || []
  } finally {
    loading.value = false
  }
}

async function openQuickIn() {
  const [whs, its] = await Promise.all([api.listWarehouses(), api.listItems({ page: 1, pageSize: 100 })])
  warehouses.value = whs || []
  items.value = its?.list || []
  initForm.warehouseId = warehouses.value[0]?.id || ''
  initForm.itemId = items.value[0]?.id || ''
  initDrawer.value = true
}

async function submitQuickIn() {
  await api.quickStockIn(initForm)
  ElMessage.success('入库过账成功，实时库存与流水已同步更新')
  initDrawer.value = false
  loadData()
}

onMounted(async () => {
  warehouses.value = (await api.listWarehouses()) || []
  loadData()
})
</script>

<template>
  <div class="erp-card">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
      <div class="flex gap-2">
        <el-select v-model="query.warehouseId" placeholder="全部仓库" clearable class="!w-44" @change="loadData">
          <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
        </el-select>
        <el-input v-model="query.keyword" placeholder="物料编码 / 名称" clearable class="!w-56" @keyup.enter="loadData" />
        <el-button type="primary" plain @click="loadData">查询</el-button>
      </div>
      <el-button type="primary" @click="openQuickIn">+ 期初 / 快捷入库</el-button>
    </div>

    <el-table data-tour="stock-table" :data="list" v-loading="loading" border stripe>
      <el-table-column prop="whName" label="仓库" width="130" />
      <el-table-column prop="itemCode" label="物料编码" width="130" />
      <el-table-column prop="itemName" label="物料名称" min-width="170" />
      <el-table-column prop="spec" label="规格" width="120" />
      <el-table-column prop="batchNo" label="批次号" width="120" />
      <el-table-column prop="onHandQty" label="现有库存" width="110" align="right" />
      <el-table-column prop="lockedQty" label="预留锁定" width="110" align="right">
        <template #default="{ row }">
          <span class="text-amber-600 font-medium">{{ row.lockedQty }}</span>
        </template>
      </el-table-column>
      <el-table-column prop="inTransitQty" label="在途库存" width="100" align="right" />
      <el-table-column prop="availableQty" label="可用库存" width="110" align="right">
        <template #default="{ row }">
          <span class="text-emerald-600 font-bold">{{ row.availableQty }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="authStore.fieldPerms.invCost" prop="avgCost" label="移动加权均价" width="120" align="right" />
    </el-table>

    <el-drawer v-model="initDrawer" title="期初 / 快捷入库过账" size="420px">
      <el-form :model="initForm" label-width="90px">
        <el-form-item label="目标仓库" required>
          <el-select v-model="initForm.warehouseId" class="w-full">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="物料" required>
          <el-select v-model="initForm.itemId" filterable class="w-full">
            <el-option v-for="i in items" :key="i.id" :label="`${i.itemCode} - ${i.itemName}`" :value="i.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="批次号"><el-input v-model="initForm.batchNo" placeholder="选填" /></el-form-item>
        <el-form-item label="入库数量" required><el-input v-model="initForm.qty" /></el-form-item>
        <el-form-item label="单位成本"><el-input v-model="initForm.unitCost" /></el-form-item>
        <el-form-item label="备注"><el-input v-model="initForm.remark" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="initDrawer = false">取消</el-button>
        <el-button type="primary" @click="submitQuickIn">确认过账入库</el-button>
      </template>
    </el-drawer>
  </div>
</template>
