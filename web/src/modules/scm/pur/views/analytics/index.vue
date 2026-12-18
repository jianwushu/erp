<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Download, Refresh, Search } from '@element-plus/icons-vue'
import * as echarts from 'echarts'
import {
  formatPrice,
  formatQty,
  getCostAnalysis,
  getPriceCompare,
  getPriceTrend,
  listPurOrgOptions,
  todayStr,
  type CostAnalysisResp,
  type PriceCompareRow,
  type PriceTrendResp,
  type PurSupplierOption,
} from '../../api'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import { useFieldPerm } from '@/erp-kit'

const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const activeTab = ref<'trend' | 'compare' | 'cost'>('trend')
const items = ref<MdmItem[]>([])
const suppliers = ref<PurSupplierOption[]>([])

function yearAgoStr(): string {
  const d = new Date()
  d.setFullYear(d.getFullYear() - 1)
  return d.toISOString().slice(0, 10)
}

function halfYearAgoStr(): string {
  const d = new Date()
  d.setMonth(d.getMonth() - 6)
  return d.toISOString().slice(0, 10)
}

function yearStartStr(): string {
  const d = new Date()
  return `${d.getFullYear()}-01-01`
}

// ==================== Tab 1: 供应商价格趋势 ====================
const trendLoading = ref(false)
const trendData = ref<PriceTrendResp | null>(null)
const trendQuery = reactive({
  itemId: '',
  supplierIds: [] as string[],
  dateRange: [yearAgoStr(), todayStr()] as [string, string],
  granularity: 'month' as 'day' | 'week' | 'month',
  taxIncluded: true,
  sources: ['price_list', 'order', 'quote'] as string[],
})
const trendChartEl = ref<HTMLElement | null>(null)
let trendChart: echarts.ECharts | null = null

// ==================== Tab 2: 历史采购价格对比 ====================
const compareLoading = ref(false)
const compareRows = ref<PriceCompareRow[]>([])
const compareQuery = reactive({
  itemId: '',
  supplierId: '',
  dateRange: [halfYearAgoStr(), todayStr()] as [string, string],
  taxIncluded: true,
})
const compareChartEl = ref<HTMLElement | null>(null)
let compareChart: echarts.ECharts | null = null

// ==================== Tab 3: 采购成本分析 ====================
const costLoading = ref(false)
const costData = ref<CostAnalysisResp | null>(null)
const costQuery = reactive({
  dateRange: [yearStartStr(), todayStr()] as [string, string],
  basis: 'receipt_net' as 'receipt_net' | 'order',
  groupBy: 'supplier' as 'supplier' | 'item',
  taxIncluded: true,
})
const costTrendEl = ref<HTMLElement | null>(null)
const costPieEl = ref<HTMLElement | null>(null)
let costTrendChart: echarts.ECharts | null = null
let costPieChart: echarts.ECharts | null = null

function exportCSV(filename: string, headers: string[], rows: (string | number | null | undefined)[][]) {
  const esc = (v: string | number | null | undefined) => {
    const s = v == null ? '' : String(v)
    return /[",\n\r]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s
  }
  const lines = [headers.map(esc).join(','), ...rows.map((r) => r.map(esc).join(','))]
  const blob = new Blob(['\uFEFF' + lines.join('\r\n')], { type: 'text/csv;charset=utf-8;' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.click()
  URL.revokeObjectURL(url)
}

function goBill(billType: string, billId: string) {
  const map: Record<string, string> = {
    pur_order: '/pur/order',
    pur_price_list: '/pur/price-list',
    pur_price_change: '/pur/price-change',
    pur_quote: '/pur/quote',
  }
  const path = map[billType]
  if (path && billId) {
    void router.push({ path, query: { id: billId } })
  }
}

async function loadTrend() {
  if (!trendQuery.itemId) {
    trendData.value = null
    return
  }
  trendLoading.value = true
  try {
    trendData.value = await getPriceTrend({
      itemId: trendQuery.itemId,
      supplierIds: trendQuery.supplierIds.length ? trendQuery.supplierIds.join(',') : undefined,
      dateFrom: trendQuery.dateRange?.[0],
      dateTo: trendQuery.dateRange?.[1],
      granularity: trendQuery.granularity,
      taxIncluded: trendQuery.taxIncluded,
      sources: trendQuery.sources.length ? trendQuery.sources.join(',') : undefined,
    })
    await nextTick()
    renderTrendChart()
  } finally {
    trendLoading.value = false
  }
}

function renderTrendChart() {
  if (!trendChartEl.value || !trendData.value) return
  if (!trendChart) trendChart = echarts.init(trendChartEl.value)
  const d = trendData.value
  trendChart.setOption(
    {
      tooltip: { trigger: 'axis' },
      legend: { type: 'scroll', bottom: 0 },
      grid: { left: 56, right: 24, top: 24, bottom: 42 },
      xAxis: { type: 'category', data: d.dates },
      yAxis: { type: 'value', scale: true, name: trendQuery.taxIncluded ? '含税单价(本币)' : '未税单价(本币)' },
      series: d.series.map((s) => ({
        name: `${s.supplierName} (${s.sourceLabel})`,
        type: 'line',
        smooth: false,
        connectNulls: true,
        symbolSize: 7,
        data: s.points.map((pt) => (pt.price != null ? Number(pt.price) : null)),
      })),
    },
    true,
  )
}

function exportTrendCSV() {
  if (!trendData.value) return
  exportCSV(
    `供应商价格趋势_${trendData.value.itemCode || '报表'}.csv`,
    ['日期', '供应商', '来源', '单据号', trendQuery.taxIncluded ? '含税单价' : '未税单价', '环比涨跌幅(%)'],
    trendData.value.records.map((r) => [r.date, r.supplierName, r.sourceLabel, r.billNo, r.price ?? '', r.momPct ?? '']),
  )
}

async function loadCompare() {
  compareLoading.value = true
  try {
    const res = await getPriceCompare({
      itemId: compareQuery.itemId || undefined,
      supplierId: compareQuery.supplierId || undefined,
      dateFrom: compareQuery.dateRange?.[0],
      dateTo: compareQuery.dateRange?.[1],
      taxIncluded: compareQuery.taxIncluded,
    })
    compareRows.value = res.list || []
    await nextTick()
    renderCompareChart()
  } finally {
    compareLoading.value = false
  }
}

function renderCompareChart() {
  if (!compareChartEl.value) return
  if (!compareChart) compareChart = echarts.init(compareChartEl.value)
  const top = compareRows.value.slice(0, 15)
  compareChart.setOption(
    {
      tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' } },
      legend: { bottom: 0 },
      grid: { left: 56, right: 20, top: 24, bottom: 52 },
      xAxis: {
        type: 'category',
        data: top.map((r) => `${r.itemCode}\n${r.supplierName.slice(0, 6)}`),
        axisLabel: { interval: 0, fontSize: 11 },
      },
      yAxis: { type: 'value', name: compareQuery.taxIncluded ? '含税单价' : '未税单价' },
      series: [
        { name: '现行价目价', type: 'bar', data: top.map((r) => (r.currentListPrice != null ? Number(r.currentListPrice) : null)) },
        { name: '区间加权均价', type: 'bar', data: top.map((r) => (r.weightedAvgPrice != null ? Number(r.weightedAvgPrice) : null)) },
        { name: '最近报价', type: 'bar', data: top.map((r) => (r.latestQuotePrice != null ? Number(r.latestQuotePrice) : null)) },
      ],
    },
    true,
  )
}

function exportCompareCSV() {
  exportCSV(
    `历史采购价格对比_${todayStr()}.csv`,
    ['物料编码', '物料名称', '供应商', '现行价目价', '最近PO价', '区间加权均价', '历史最低价', '最新报价', '基准最低价', '价差率(%)', '采购次数', '采购总量'],
    compareRows.value.map((r) => [
      r.itemCode,
      r.itemName,
      r.supplierName,
      r.currentListPrice ?? '',
      r.lastPoPrice ?? '',
      r.weightedAvgPrice ?? '',
      r.minPoPrice ?? '',
      r.latestQuotePrice ?? '',
      r.benchmarkLowestPrice ?? '',
      r.diffPct ?? '',
      r.poCount,
      r.totalQty,
    ]),
  )
}

async function loadCost() {
  costLoading.value = true
  try {
    costData.value = await getCostAnalysis({
      dateFrom: costQuery.dateRange?.[0],
      dateTo: costQuery.dateRange?.[1],
      basis: costQuery.basis,
      groupBy: costQuery.groupBy,
      taxIncluded: costQuery.taxIncluded,
    })
    await nextTick()
    renderCostCharts()
  } finally {
    costLoading.value = false
  }
}

function renderCostCharts() {
  if (!costData.value) return
  if (costTrendEl.value) {
    if (!costTrendChart) costTrendChart = echarts.init(costTrendEl.value)
    const mt = costData.value.monthlyTrend
    costTrendChart.setOption(
      {
        tooltip: { trigger: 'axis' },
        legend: { bottom: 0 },
        grid: { left: 64, right: 54, top: 24, bottom: 42 },
        xAxis: { type: 'category', data: mt.map((m) => m.month) },
        yAxis: [
          { type: 'value', name: '金额(本币)' },
          { type: 'value', name: '环比(%)', axisLabel: { formatter: '{value}%' } },
        ],
        series: [
          { name: '采购净额', type: 'bar', data: mt.map((m) => Number(m.netAmount || 0)) },
          { name: '退料冲减', type: 'bar', data: mt.map((m) => Number(m.returnAmount || 0)) },
          { name: '环比%', type: 'line', yAxisIndex: 1, data: mt.map((m) => (m.momPct ? Number(m.momPct) : null)) },
        ],
      },
      true,
    )
  }
  if (costPieEl.value) {
    if (!costPieChart) costPieChart = echarts.init(costPieEl.value)
    const bd = costData.value.breakdown.slice(0, 10)
    costPieChart.setOption(
      {
        tooltip: { trigger: 'item', formatter: '{b}: {c} ({d}%)' },
        legend: { type: 'scroll', bottom: 0 },
        series: [
          {
            type: 'pie',
            radius: ['42%', '68%'],
            center: ['50%', '44%'],
            data: bd.map((b) => ({ name: b.name || b.code || b.id.slice(0, 6), value: Number(b.amount || 0) })),
          },
        ],
      },
      true,
    )
  }
}

function exportCostPPVCSV() {
  if (!costData.value) return
  exportCSV(
    `采购成本PPV归因_${costData.value.dateFrom}_${costData.value.dateTo}.csv`,
    ['物料编码', '物料名称', '本期数量', '本期均价', '基准价', '基准来源', '单价差异', '成本影响额(负=节约/正=超支)'],
    costData.value.ppvItems.map((p) => [
      p.itemCode,
      p.itemName,
      p.qty,
      p.currentAvgPrice ?? '',
      p.baselinePrice ?? '',
      p.baselineSource === 'prev_period' ? '上期均价' : '现行价目表',
      p.priceDiff ?? '',
      p.costImpact ?? '',
    ]),
  )
}

function handleResize() {
  trendChart?.resize()
  compareChart?.resize()
  costTrendChart?.resize()
  costPieChart?.resize()
}

watch(activeTab, async (tab) => {
  await nextTick()
  if (tab === 'trend') {
    trendChart?.resize()
    if (!trendData.value && trendQuery.itemId) await loadTrend()
  } else if (tab === 'compare') {
    compareChart?.resize()
    if (!compareRows.value.length) await loadCompare()
  } else if (tab === 'cost') {
    costTrendChart?.resize()
    costPieChart?.resize()
    if (!costData.value) await loadCost()
  }
})

onMounted(async () => {
  window.addEventListener('resize', handleResize)
  const [itRes, orgRes] = await Promise.all([
    listItems({ pageSize: 500 }),
    listPurOrgOptions().catch(() => ({ suppliers: [] })),
  ])
  items.value = unwrapList(itRes)
  suppliers.value = orgRes?.suppliers || []
  if (items.value.length && !trendQuery.itemId) {
    trendQuery.itemId = items.value[0].id
  }
  if (canViewPurPrice.value) {
    await loadTrend()
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', handleResize)
  trendChart?.dispose()
  compareChart?.dispose()
  costTrendChart?.dispose()
  costPieChart?.dispose()
})
</script>

<template>
  <div class="flex h-full flex-col gap-3 p-3">
    <el-alert
      v-if="!canViewPurPrice"
      type="warning"
      :closable="false"
      title="当前账号缺少「查看采购价（erp:field:pur_price）」字段权限，无法查看价格趋势与采购成本分析报表。"
    />

    <el-tabs v-else v-model="activeTab" type="border-card" class="flex-1 overflow-auto">
      <!-- ==================== Tab 1: 供应商价格趋势 ==================== -->
      <el-tab-pane label="供应商价格趋势" name="trend">
        <div class="space-y-4">
          <el-form :inline="true" :model="trendQuery">
            <el-form-item label="物料">
              <el-select v-model="trendQuery.itemId" filterable placeholder="选择物料" style="width: 240px" @change="loadTrend">
                <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="供应商">
              <el-select v-model="trendQuery.supplierIds" multiple collapse-tags filterable clearable placeholder="全部供应商" style="width: 220px">
                <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="时间范围">
              <el-date-picker
                v-model="trendQuery.dateRange"
                type="daterange"
                value-format="YYYY-MM-DD"
                start-placeholder="开始日期"
                end-placeholder="结束日期"
                style="width: 240px"
              />
            </el-form-item>
            <el-form-item label="粒度">
              <el-select v-model="trendQuery.granularity" style="width: 90px">
                <el-option label="按月" value="month" />
                <el-option label="按周" value="week" />
                <el-option label="按日" value="day" />
              </el-select>
            </el-form-item>
            <el-form-item label="口径">
              <el-switch v-model="trendQuery.taxIncluded" active-text="含税" inactive-text="未税" />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :icon="Search" :loading="trendLoading" @click="loadTrend">查询</el-button>
              <el-button v-perm="'pur:analytics:export'" :icon="Download" :disabled="!trendData?.records.length" @click="exportTrendCSV">
                导出 CSV
              </el-button>
            </el-form-item>
          </el-form>

          <div v-if="trendData" class="grid grid-cols-2 gap-3 md:grid-cols-5">
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">最新单价({{ trendQuery.taxIncluded ? '含税' : '未税' }})</div>
              <div class="mt-1 font-mono text-lg font-bold text-blue-600">{{ formatPrice(trendData.summary.latestPrice) }}</div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">区间均价({{ trendQuery.taxIncluded ? '含税' : '未税' }})</div>
              <div class="mt-1 font-mono text-lg font-bold">{{ formatPrice(trendData.summary.avgPrice) }}</div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">区间最低 / 最高({{ trendQuery.taxIncluded ? '含税' : '未税' }})</div>
              <div class="mt-1 font-mono text-sm font-semibold">
                <span class="text-emerald-600">{{ formatPrice(trendData.summary.minPrice) }}</span>
                <span class="mx-1 text-gray-400">/</span>
                <span class="text-red-500">{{ formatPrice(trendData.summary.maxPrice) }}</span>
              </div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">区间首末涨跌幅</div>
              <div
                class="mt-1 font-mono text-lg font-bold"
                :class="Number(trendData.summary.changePct || 0) > 0 ? 'text-red-500' : 'text-emerald-600'"
              >
                {{ trendData.summary.changePct ? `${Number(trendData.summary.changePct) > 0 ? '+' : ''}${trendData.summary.changePct}%` : '-' }}
              </div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">采样记录数</div>
              <div class="mt-1 text-lg font-bold">{{ trendData.summary.sampleCount }}</div>
            </div>
          </div>

          <div ref="trendChartEl" v-loading="trendLoading" class="h-72 w-full rounded border bg-white p-2" />

          <el-table v-loading="trendLoading" :data="trendData?.records || []" border stripe size="small" max-height="320">
            <el-table-column prop="date" label="日期" width="110" align="center" />
            <el-table-column prop="supplierName" label="供应商" min-width="180" />
            <el-table-column prop="sourceLabel" label="价格来源" width="110" align="center" />
            <el-table-column label="关联单据" width="170">
              <template #default="{ row }">
                <el-link type="primary" underline="never" @click="goBill(row.billType, row.billId)">{{ row.billNo }}</el-link>
              </template>
            </el-table-column>
            <el-table-column :label="trendQuery.taxIncluded ? '含税单价(本币)' : '未税单价(本币)'" width="140" align="right">
              <template #default="{ row }"><span class="font-mono font-medium">{{ formatPrice(row.price) }}</span></template>
            </el-table-column>
            <el-table-column label="较上次涨跌" width="115" align="right">
              <template #default="{ row }">
                <span v-if="row.momPct" :class="Number(row.momPct) > 0 ? 'text-red-500' : 'text-emerald-600'">
                  {{ Number(row.momPct) > 0 ? '+' : '' }}{{ row.momPct }}%
                </span>
                <span v-else class="text-gray-400">-</span>
              </template>
            </el-table-column>
          </el-table>
        </div>
      </el-tab-pane>

      <!-- ==================== Tab 2: 历史采购价格对比 ==================== -->
      <el-tab-pane label="历史采购价格对比" name="compare">
        <div class="space-y-4">
          <el-form :inline="true" :model="compareQuery">
            <el-form-item label="物料">
              <el-select v-model="compareQuery.itemId" filterable clearable placeholder="全部物料" style="width: 220px" @change="loadCompare">
                <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="供应商">
              <el-select v-model="compareQuery.supplierId" filterable clearable placeholder="全部供应商" style="width: 200px" @change="loadCompare">
                <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="统计区间">
              <el-date-picker
                v-model="compareQuery.dateRange"
                type="daterange"
                value-format="YYYY-MM-DD"
                style="width: 240px"
              />
            </el-form-item>
            <el-form-item label="口径">
              <el-switch v-model="compareQuery.taxIncluded" active-text="含税" inactive-text="未税" />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :icon="Search" :loading="compareLoading" @click="loadCompare">查询</el-button>
              <el-button v-perm="'pur:analytics:export'" :icon="Download" :disabled="!compareRows.length" @click="exportCompareCSV">
                导出 CSV
              </el-button>
            </el-form-item>
          </el-form>

          <div ref="compareChartEl" v-loading="compareLoading" class="h-64 w-full rounded border bg-white p-2" />

          <el-table v-loading="compareLoading" :data="compareRows" border stripe size="small" max-height="380">
            <el-table-column label="物料" min-width="190" show-overflow-tooltip>
              <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
            </el-table-column>
            <el-table-column label="供应商" min-width="170" show-overflow-tooltip>
              <template #default="{ row }">{{ row.supplierCode }} {{ row.supplierName }}</template>
            </el-table-column>
            <el-table-column :label="`现行价目价(${compareQuery.taxIncluded ? '含税' : '未税'})`" width="128" align="right">
              <template #default="{ row }"><span class="font-mono">{{ row.currentListPrice != null ? formatPrice(row.currentListPrice) : '-' }}</span></template>
            </el-table-column>
            <el-table-column :label="`最近PO价(${compareQuery.taxIncluded ? '含税' : '未税'})`" width="120" align="right">
              <template #default="{ row }"><span class="font-mono">{{ row.lastPoPrice != null ? formatPrice(row.lastPoPrice) : '-' }}</span></template>
            </el-table-column>
            <el-table-column :label="`区间加权均价(${compareQuery.taxIncluded ? '含税' : '未税'})`" width="138" align="right">
              <template #default="{ row }"><span class="font-mono font-medium">{{ row.weightedAvgPrice != null ? formatPrice(row.weightedAvgPrice) : '-' }}</span></template>
            </el-table-column>
            <el-table-column :label="`最新报价(${compareQuery.taxIncluded ? '含税' : '未税'})`" width="120" align="right">
              <template #default="{ row }"><span class="font-mono">{{ row.latestQuotePrice != null ? formatPrice(row.latestQuotePrice) : '-' }}</span></template>
            </el-table-column>
            <el-table-column :label="`同物料最低基准(${compareQuery.taxIncluded ? '含税' : '未税'})`" width="142" align="right">
              <template #default="{ row }"><span class="font-mono text-emerald-600">{{ row.benchmarkLowestPrice != null ? formatPrice(row.benchmarkLowestPrice) : '-' }}</span></template>
            </el-table-column>
            <el-table-column label="价差率" width="105" align="right">
              <template #default="{ row }">
                <el-tag v-if="row.isHighWarning" type="danger" size="small">+{{ row.diffPct }}%</el-tag>
                <span v-else-if="row.diffPct && Number(row.diffPct) > 0" class="text-orange-600">+{{ row.diffPct }}%</span>
                <span v-else class="text-emerald-600">基准</span>
              </template>
            </el-table-column>
            <el-table-column prop="poCount" label="采购次数" width="80" align="center" />
            <el-table-column label="采购总量" width="95" align="right">
              <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
            </el-table-column>
          </el-table>
        </div>
      </el-tab-pane>

      <!-- ==================== Tab 3: 采购成本分析 ==================== -->
      <el-tab-pane label="采购成本分析" name="cost">
        <div class="space-y-4">
          <el-form :inline="true" :model="costQuery">
            <el-form-item label="统计周期">
              <el-date-picker
                v-model="costQuery.dateRange"
                type="daterange"
                value-format="YYYY-MM-DD"
                style="width: 240px"
              />
            </el-form-item>
            <el-form-item label="成本口径">
              <el-radio-group v-model="costQuery.basis" @change="loadCost">
                <el-radio-button value="receipt_net">实际入库净额(入库-退料)</el-radio-button>
                <el-radio-button value="order">采购订单金额(已关闭按实收)</el-radio-button>
              </el-radio-group>
            </el-form-item>
            <el-form-item label="结构维度">
              <el-radio-group v-model="costQuery.groupBy" @change="loadCost">
                <el-radio-button value="supplier">按供应商</el-radio-button>
                <el-radio-button value="item">按物料</el-radio-button>
              </el-radio-group>
            </el-form-item>
            <el-form-item label="税口径">
              <el-switch v-model="costQuery.taxIncluded" active-text="含税" inactive-text="未税" @change="loadCost" />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :icon="Refresh" :loading="costLoading" @click="loadCost">刷新分析</el-button>
              <el-button v-perm="'pur:analytics:export'" :icon="Download" :disabled="!costData?.ppvItems.length" @click="exportCostPPVCSV">
                导出 PPV 明细
              </el-button>
            </el-form-item>
          </el-form>

          <div v-if="costData" class="grid grid-cols-2 gap-3 md:grid-cols-5">
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">采购总成本(本币·{{ costQuery.taxIncluded ? '含税' : '未税' }})</div>
              <div class="mt-1 font-mono text-lg font-bold text-blue-600">{{ formatPrice(costData.kpi.totalCost) }}</div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">退料冲减金额({{ costQuery.taxIncluded ? '含税' : '未税' }})</div>
              <div class="mt-1 font-mono text-lg font-bold text-gray-700">{{ formatPrice(costData.kpi.returnAmount) }}</div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">环比增长</div>
              <div class="mt-1 font-mono text-lg font-bold" :class="Number(costData.kpi.momPct || 0) > 0 ? 'text-red-500' : 'text-emerald-600'">
                {{ costData.kpi.momPct ? `${Number(costData.kpi.momPct) > 0 ? '+' : ''}${costData.kpi.momPct}%` : '-' }}
              </div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">同比增长</div>
              <div class="mt-1 font-mono text-lg font-bold" :class="Number(costData.kpi.yoyPct || 0) > 0 ? 'text-red-500' : 'text-emerald-600'">
                {{ costData.kpi.yoyPct ? `${Number(costData.kpi.yoyPct) > 0 ? '+' : ''}${costData.kpi.yoyPct}%` : '-' }}
              </div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">PPV 价差影响(负=节约)</div>
              <div class="mt-1 font-mono text-lg font-bold" :class="Number(costData.kpi.totalPpv || 0) > 0 ? 'text-red-500' : 'text-emerald-600'">
                {{ Number(costData.kpi.totalPpv || 0) > 0 ? '+' : '' }}{{ formatPrice(costData.kpi.totalPpv) }}
              </div>
            </div>
          </div>

          <div class="grid grid-cols-1 gap-4 lg:grid-cols-3">
            <div class="rounded border bg-white p-3 lg:col-span-2">
              <div class="mb-2 text-sm font-medium text-gray-700">月度采购成本走势</div>
              <div ref="costTrendEl" v-loading="costLoading" class="h-64 w-full" />
            </div>
            <div class="rounded border bg-white p-3">
              <div class="mb-2 text-sm font-medium text-gray-700">Top 10 {{ costQuery.groupBy === 'supplier' ? '供应商' : '物料' }}成本占比</div>
              <div ref="costPieEl" v-loading="costLoading" class="h-64 w-full" />
            </div>
          </div>

          <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <div>
              <div class="mb-2 text-sm font-medium text-gray-700">ABC 成本结构排行（Top 20）</div>
              <el-table v-loading="costLoading" :data="costData?.breakdown || []" border stripe size="small" max-height="320">
                <el-table-column type="index" label="#" width="45" align="center" />
                <el-table-column label="名称" min-width="170" show-overflow-tooltip>
                  <template #default="{ row }">{{ row.code }} {{ row.name }}</template>
                </el-table-column>
                <el-table-column :label="`采购净额(${costQuery.taxIncluded ? '含税' : '未税'})`" width="135" align="right">
                  <template #default="{ row }"><span class="font-mono">{{ formatPrice(row.amount) }}</span></template>
                </el-table-column>
                <el-table-column label="占比" width="80" align="right">
                  <template #default="{ row }">{{ row.sharePct }}%</template>
                </el-table-column>
                <el-table-column label="累计" width="80" align="right">
                  <template #default="{ row }">{{ row.cumSharePct }}%</template>
                </el-table-column>
                <el-table-column label="ABC" width="65" align="center">
                  <template #default="{ row }">
                    <el-tag :type="row.abcClass === 'A' ? 'danger' : row.abcClass === 'B' ? 'warning' : 'info'" size="small">
                      {{ row.abcClass }}
                    </el-tag>
                  </template>
                </el-table-column>
              </el-table>
            </div>

            <div>
              <div class="mb-2 text-sm font-medium text-gray-700">PPV 采购价格差异归因（降本 / 超支 Top 50）</div>
              <el-table v-loading="costLoading" :data="costData?.ppvItems || []" border stripe size="small" max-height="320">
                <el-table-column label="物料" min-width="160" show-overflow-tooltip>
                  <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
                </el-table-column>
                <el-table-column label="数量" width="80" align="right">
                  <template #default="{ row }">{{ formatQty(row.qty) }}</template>
                </el-table-column>
                <el-table-column :label="`本期均价(${costQuery.taxIncluded ? '含税' : '未税'})`" width="115" align="right">
                  <template #default="{ row }"><span class="font-mono">{{ formatPrice(row.currentAvgPrice) }}</span></template>
                </el-table-column>
                <el-table-column :label="`基准价(${costQuery.taxIncluded ? '含税' : '未税'})`" width="110" align="right">
                  <template #default="{ row }"><span class="font-mono text-gray-500">{{ formatPrice(row.baselinePrice) }}</span></template>
                </el-table-column>
                <el-table-column :label="`成本影响(${costQuery.taxIncluded ? '含税' : '未税'})`" width="125" align="right">
                  <template #default="{ row }">
                    <span class="font-mono font-medium" :class="Number(row.costImpact || 0) > 0 ? 'text-red-500' : 'text-emerald-600'">
                      {{ Number(row.costImpact || 0) > 0 ? '+' : '' }}{{ formatPrice(row.costImpact) }}
                    </span>
                  </template>
                </el-table-column>
              </el-table>
            </div>
          </div>
        </div>
      </el-tab-pane>
    </el-tabs>
  </div>
</template>
