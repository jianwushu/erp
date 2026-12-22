<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useFieldPerm } from '@/erp-kit'
import {
  formatMoney,
  formatPrice,
  formatQty,
  getSalMarginAnalysis,
  getSalPriceCompare,
  getSalPriceTrend,
  listSalOrgOptions,
  type SalCustomerOption,
  type SalItemOption,
  type SalMarginAnalysisResp,
  type SalPriceCompareRow,
  type SalPriceTrendResp,
} from '../../api'

const { canViewSalPrice, canViewInvCost, canViewMargin } = useFieldPerm()

const activeTab = ref<'trend' | 'compare' | 'margin'>('margin')
const items = ref<SalItemOption[]>([])
const customers = ref<SalCustomerOption[]>([])

const trendLoading = ref(false)
const trendQuery = reactive({
  itemId: '',
  customerIds: [] as string[],
  granularity: 'month',
  taxIncluded: true,
  dateFrom: '',
  dateTo: '',
})
const trendResp = ref<SalPriceTrendResp | null>(null)

const compareLoading = ref(false)
const compareQuery = reactive({
  itemId: '',
  customerId: '',
  taxIncluded: true,
  dateFrom: '',
  dateTo: '',
})
const compareRows = ref<SalPriceCompareRow[]>([])

const marginLoading = ref(false)
const marginQuery = reactive({
  basis: 'outbound_net',
  groupBy: 'customer',
  taxIncluded: false,
  dateFrom: '',
  dateTo: '',
})
const marginResp = ref<SalMarginAnalysisResp | null>(null)

async function loadRefs() {
  const orgRes = await listSalOrgOptions().catch(() => ({
    users: [],
    depts: [],
    customers: [],
    taxRates: [],
    currencies: [],
    paymentTerms: [],
    items: [],
    warehouses: [],
    locations: [],
  }))
  items.value = orgRes?.items || []
  customers.value = orgRes?.customers || []
  if (!trendQuery.itemId && items.value.length) {
    trendQuery.itemId = items.value[0].id
  }
}

async function loadTrend() {
  if (!trendQuery.itemId) return
  trendLoading.value = true
  try {
    trendResp.value = await getSalPriceTrend({
      itemId: trendQuery.itemId,
      customerIds: trendQuery.customerIds.join(','),
      granularity: trendQuery.granularity,
      taxIncluded: trendQuery.taxIncluded,
      dateFrom: trendQuery.dateFrom || undefined,
      dateTo: trendQuery.dateTo || undefined,
    })
  } finally {
    trendLoading.value = false
  }
}

async function loadCompare() {
  compareLoading.value = true
  try {
    const res = await getSalPriceCompare({
      itemId: compareQuery.itemId || undefined,
      customerId: compareQuery.customerId || undefined,
      taxIncluded: compareQuery.taxIncluded,
      dateFrom: compareQuery.dateFrom || undefined,
      dateTo: compareQuery.dateTo || undefined,
    })
    compareRows.value = res.list || []
  } finally {
    compareLoading.value = false
  }
}

async function loadMargin() {
  marginLoading.value = true
  try {
    marginResp.value = await getSalMarginAnalysis({
      basis: marginQuery.basis,
      groupBy: marginQuery.groupBy,
      taxIncluded: marginQuery.taxIncluded,
      dateFrom: marginQuery.dateFrom || undefined,
      dateTo: marginQuery.dateTo || undefined,
    })
  } finally {
    marginLoading.value = false
  }
}

function handleTabChange() {
  if (activeTab.value === 'trend' && !trendResp.value) void loadTrend()
  if (activeTab.value === 'compare' && !compareRows.value.length) void loadCompare()
  if (activeTab.value === 'margin' && !marginResp.value) void loadMargin()
}

onMounted(async () => {
  await loadRefs()
  await loadMargin()
})
</script>

<template>
  <div class="p-4 h-full flex flex-col gap-3">
    <el-tabs v-model="activeTab" type="border-card" class="flex-1 flex flex-col" @tab-change="handleTabChange">
      <el-tab-pane label="销售毛利与业绩分析" name="margin">
        <el-form :inline="true" size="small" class="mb-3">
          <el-form-item label="统计口径">
            <el-select v-model="marginQuery.basis" style="width: 150px">
              <el-option label="实际出库净额(减退货)" value="outbound_net" />
              <el-option label="销售订单口径" value="order" />
            </el-select>
          </el-form-item>
          <el-form-item label="分组维度">
            <el-select v-model="marginQuery.groupBy" style="width: 110px">
              <el-option label="按客户" value="customer" />
              <el-option label="按物料" value="item" />
            </el-select>
          </el-form-item>
          <el-form-item label="含税口径">
            <el-switch v-model="marginQuery.taxIncluded" active-text="含税" inactive-text="未税" />
          </el-form-item>
          <el-form-item label="开始日期">
            <el-date-picker v-model="marginQuery.dateFrom" type="date" value-format="YYYY-MM-DD" clearable style="width: 135px" />
          </el-form-item>
          <el-form-item label="结束日期">
            <el-date-picker v-model="marginQuery.dateTo" type="date" value-format="YYYY-MM-DD" clearable style="width: 135px" />
          </el-form-item>
          <el-form-item>
            <el-button type="primary" :icon="Search" :loading="marginLoading" @click="loadMargin">查询</el-button>
          </el-form-item>
        </el-form>

        <div v-if="marginResp && (canViewSalPrice || canViewInvCost || canViewMargin)" class="grid grid-cols-2 md:grid-cols-4 gap-3 mb-3">
          <el-card v-if="canViewSalPrice" shadow="never">
            <div class="text-xs text-gray-500">总销售额</div>
            <div class="text-lg font-semibold tabular-nums mt-1">¥{{ formatMoney(marginResp.totalRevenue) }}</div>
          </el-card>
          <el-card v-if="canViewInvCost" shadow="never">
            <div class="text-xs text-gray-500">总结转成本</div>
            <div class="text-lg font-semibold tabular-nums mt-1">¥{{ formatMoney(marginResp.totalCost) }}</div>
          </el-card>
          <el-card v-if="canViewMargin" shadow="never">
            <div class="text-xs text-gray-500">总毛利</div>
            <div class="text-lg font-semibold tabular-nums text-emerald-600 mt-1">¥{{ formatMoney(marginResp.totalProfit) }}</div>
          </el-card>
          <el-card v-if="canViewMargin" shadow="never">
            <div class="text-xs text-gray-500">综合毛利率</div>
            <div class="text-lg font-semibold tabular-nums mt-1">{{ Number(marginResp.marginRate || 0).toFixed(2) }}%</div>
          </el-card>
        </div>

        <el-table v-loading="marginLoading" :data="marginResp?.rows || []" border stripe size="small">
          <el-table-column prop="keyCode" :label="marginQuery.groupBy === 'item' ? '物料编码' : '客户编码'" width="140" />
          <el-table-column prop="keyName" :label="marginQuery.groupBy === 'item' ? '物料名称' : '客户名称'" min-width="180" show-overflow-tooltip />
          <el-table-column prop="docCount" label="单据数" width="85" align="right" />
          <el-table-column label="净数量" width="110" align="right">
            <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" label="销售额" width="130" align="right">
            <template #default="{ row }">¥{{ formatMoney(row.revenue) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" label="成本" width="130" align="right">
            <template #default="{ row }">¥{{ formatMoney(row.cost) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewMargin" label="毛利" width="130" align="right">
            <template #default="{ row }">¥{{ formatMoney(row.profit) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewMargin" label="毛利率" width="95" align="right">
            <template #default="{ row }">{{ Number(row.marginRate || 0).toFixed(2) }}%</template>
          </el-table-column>
          <el-table-column label="占比" width="90" align="right">
            <template #default="{ row }">{{ Number(row.sharePct || 0).toFixed(2) }}%</template>
          </el-table-column>
        </el-table>
      </el-tab-pane>

      <el-tab-pane label="客户历史售价对比" name="compare">
        <el-form :inline="true" size="small" class="mb-3">
          <el-form-item label="物料">
            <el-select v-model="compareQuery.itemId" clearable filterable placeholder="全部物料" style="width: 220px">
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="客户">
            <el-select v-model="compareQuery.customerId" clearable filterable placeholder="全部客户" style="width: 180px">
              <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="含税口径">
            <el-switch v-model="compareQuery.taxIncluded" active-text="含税" inactive-text="未税" />
          </el-form-item>
          <el-form-item>
            <el-button type="primary" :icon="Search" :loading="compareLoading" @click="loadCompare">查询</el-button>
          </el-form-item>
        </el-form>

        <el-table v-loading="compareLoading" :data="compareRows" border stripe size="small">
          <el-table-column prop="itemCode" label="物料编码" width="130" />
          <el-table-column prop="itemName" label="物料名称" min-width="160" show-overflow-tooltip />
          <el-table-column prop="customerName" label="客户" min-width="150" show-overflow-tooltip />
          <el-table-column prop="orderCount" label="订单数" width="80" align="right" />
          <el-table-column label="总数量" width="100" align="right">
            <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" label="加权均价" width="110" align="right">
            <template #default="{ row }">{{ formatPrice(row.avgPrice) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" label="最低价" width="105" align="right">
            <template #default="{ row }">{{ formatPrice(row.minPrice) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" label="最高价" width="105" align="right">
            <template #default="{ row }">{{ formatPrice(row.maxPrice) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" label="最近成交价" width="110" align="right">
            <template #default="{ row }">{{ formatPrice(row.lastPrice) }}</template>
          </el-table-column>
          <el-table-column prop="lastBillDate" label="最近成交日" width="110" />
        </el-table>
      </el-tab-pane>

      <el-tab-pane label="销售价格趋势" name="trend">
        <el-form :inline="true" size="small" class="mb-3">
          <el-form-item label="物料" required>
            <el-select v-model="trendQuery.itemId" filterable placeholder="选择物料" style="width: 240px">
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="客户">
            <el-select v-model="trendQuery.customerIds" multiple collapse-tags clearable filterable placeholder="全部客户" style="width: 200px">
              <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="粒度">
            <el-select v-model="trendQuery.granularity" style="width: 95px">
              <el-option label="按月" value="month" />
              <el-option label="按周" value="week" />
            </el-select>
          </el-form-item>
          <el-form-item label="含税口径">
            <el-switch v-model="trendQuery.taxIncluded" active-text="含税" inactive-text="未税" />
          </el-form-item>
          <el-form-item>
            <el-button type="primary" :icon="Search" :loading="trendLoading" @click="loadTrend">查询</el-button>
            <el-button :icon="Refresh" @click="loadTrend">刷新</el-button>
          </el-form-item>
        </el-form>

        <el-table v-loading="trendLoading" :data="trendResp?.points || []" border stripe size="small">
          <el-table-column prop="period" label="期间" width="120" />
          <el-table-column prop="orderCount" label="订单数" width="90" align="right" />
          <el-table-column label="总数量" width="110" align="right">
            <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" label="加权平均售价" width="130" align="right">
            <template #default="{ row }">{{ formatPrice(row.avgPrice) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" label="最低售价" width="115" align="right">
            <template #default="{ row }">{{ formatPrice(row.minPrice) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" label="最高售价" width="115" align="right">
            <template #default="{ row }">{{ formatPrice(row.maxPrice) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" label="销售总额" width="140" align="right">
            <template #default="{ row }">¥{{ formatMoney(row.totalAmount) }}</template>
          </el-table-column>
        </el-table>
      </el-tab-pane>
    </el-tabs>
  </div>
</template>
