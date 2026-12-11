<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '@/api'
import { useAuthStore } from '@/stores/auth'

const authStore = useAuthStore()
const tab = ref<'stock_io' | 'alerts'>('stock_io')
const loading = ref(false)
const dateRange = ref<[string, string]>([
  new Date(new Date().getFullYear(), new Date().getMonth(), 1).toISOString().slice(0, 10),
  new Date().toISOString().slice(0, 10)
])

const stockIORows = ref<any[]>([])
const lowStockAlerts = ref<any[]>([])
const nearExpiryAlerts = ref<any[]>([])
const expiryDays = ref(30)

async function loadStockIO() {
  loading.value = true
  try {
    const [startDate, endDate] = dateRange.value || []
    stockIORows.value = (await api.reportStockIO({ startDate, endDate })) || []
  } finally {
    loading.value = false
  }
}

async function loadAlerts() {
  loading.value = true
  try {
    const res = await api.reportAlerts(expiryDays.value)
    lowStockAlerts.value = res?.lowStock || []
    nearExpiryAlerts.value = res?.nearExpiry || []
  } finally {
    loading.value = false
  }
}

function handleTabChange() {
  if (tab.value === 'stock_io') loadStockIO()
  else loadAlerts()
}

onMounted(() => {
  loadStockIO()
  loadAlerts()
})
</script>

<template>
  <div class="erp-card">
    <div class="flex flex-wrap items-center justify-between gap-3 mb-4">
      <el-radio-group v-model="tab" @change="handleTabChange">
        <el-radio-button value="stock_io">库存收发存汇总表</el-radio-button>
        <el-radio-button value="alerts">
          库存与效期预警 ({{ lowStockAlerts.length + nearExpiryAlerts.length }})
        </el-radio-button>
      </el-radio-group>

      <div v-if="tab === 'stock_io'" class="flex items-center gap-2">
        <el-date-picker
          v-model="dateRange"
          type="daterange"
          value-format="YYYY-MM-DD"
          start-placeholder="开始日期"
          end-placeholder="结束日期"
        />
        <el-button type="primary" @click="loadStockIO">查询</el-button>
      </div>
      <div v-else class="flex items-center gap-2">
        <span class="text-xs text-slate-500">近效期阈值(天):</span>
        <el-input-number v-model="expiryDays" :min="1" :max="365" />
        <el-button type="primary" @click="loadAlerts">刷新预警</el-button>
      </div>
    </div>

    <!-- 收发存汇总表 -->
    <el-table v-if="tab === 'stock_io'" :data="stockIORows" v-loading="loading" border stripe show-summary>
      <el-table-column prop="whName" label="仓库" width="130" />
      <el-table-column prop="itemCode" label="物料编码" width="130" />
      <el-table-column prop="itemName" label="物料名称" min-width="180" />
      <el-table-column prop="openingQty" label="期初数量" width="110" align="right" />
      <el-table-column prop="inQty" label="本期入库" width="110" align="right">
        <template #default="{ row }"><span class="text-emerald-600">+{{ row.inQty }}</span></template>
      </el-table-column>
      <el-table-column prop="outQty" label="本期出库" width="110" align="right">
        <template #default="{ row }"><span class="text-amber-600">-{{ row.outQty }}</span></template>
      </el-table-column>
      <el-table-column prop="closingQty" label="期末结存" width="110" align="right">
        <template #default="{ row }"><span class="font-bold">{{ row.closingQty }}</span></template>
      </el-table-column>
      <el-table-column v-if="authStore.fieldPerms.invCost" prop="avgCost" label="移动加权均价" width="120" align="right" />
      <el-table-column v-if="authStore.fieldPerms.invCost" prop="closingAmt" label="期末库存金额" width="120" align="right" />
    </el-table>

    <!-- 预警中心 -->
    <div v-else class="grid grid-cols-1 lg:grid-cols-2 gap-4">
      <div>
        <div class="font-medium text-sm text-red-600 mb-2">安全库存低位预警（{{ lowStockAlerts.length }}）</div>
        <el-table :data="lowStockAlerts" border stripe>
          <el-table-column prop="itemCode" label="物料编码" width="120" />
          <el-table-column prop="itemName" label="物料名称" min-width="140" />
          <el-table-column prop="minStock" label="安全下限" width="90" align="right" />
          <el-table-column prop="currentQty" label="当前库存" width="90" align="right" />
          <el-table-column prop="shortageQty" label="缺口" width="85" align="right">
            <template #default="{ row }"><span class="text-red-600 font-bold">{{ row.shortageQty }}</span></template>
          </el-table-column>
        </el-table>
      </div>

      <div>
        <div class="font-medium text-sm text-amber-600 mb-2">近效期批次预警（{{ expiryDays }} 天内：{{ nearExpiryAlerts.length }}）</div>
        <el-table :data="nearExpiryAlerts" border stripe>
          <el-table-column prop="batchNo" label="批次号" width="120" />
          <el-table-column prop="itemName" label="物料名称" min-width="130" />
          <el-table-column prop="whName" label="仓库" width="100" />
          <el-table-column prop="onHandQty" label="剩余量" width="85" align="right" />
          <el-table-column prop="daysLeft" label="剩余天数" width="90" align="center">
            <template #default="{ row }">
              <el-tag size="small" :type="row.daysLeft <= 7 ? 'danger' : 'warning'">{{ row.daysLeft }} 天</el-tag>
            </template>
          </el-table-column>
        </el-table>
      </div>
    </div>
  </div>
</template>
