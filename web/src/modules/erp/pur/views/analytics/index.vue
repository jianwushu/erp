<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Download, Refresh, Search } from '@element-plus/icons-vue'
import * as echarts from 'echarts'
import {
  formatMoney,
  formatPrice,
  formatQty,
  getCostAnalysis,
  getPriceCompare,
  getPriceTrend,
  listPurOrgOptions,
  pagePurItems,
  pagePurSuppliers,
  todayStr,
  type CostAnalysisResp,
  type PriceCompareRow,
  type PriceTrendResp,
  type PurItemOption,
  type PurSupplierOption,
} from '@/modules/erp/pur/api'
import { RemoteSelect, sortNumeric, useFieldPerm } from '@/erp-kit'

const router = useRouter()
const { t } = useI18n()
const { canViewPurPrice } = useFieldPerm()

function taxModeText(included: boolean) {
  return t(included ? 'pur.common.fields.taxIncluded' : 'pur.common.fields.taxExcluded')
}

const activeTab = ref<'trend' | 'compare' | 'cost'>('trend')
const suppliers = ref<PurSupplierOption[]>([])
const suppliersLoaded = ref(false)
const suppliersLoading = ref(false)
const trendInitialItem = ref<PurItemOption | null>(null)

function fetchItemPage(params: { keyword: string; page: number; pageSize: number }) {
  return pagePurItems(params)
}

function fetchSupplierPage(params: { keyword: string; page: number; pageSize: number }) {
  return pagePurSuppliers(params)
}

async function ensureSuppliersLoaded(visible: boolean) {
  if (!visible || suppliersLoaded.value || suppliersLoading.value) return
  suppliersLoading.value = true
  try {
    const orgRes = await listPurOrgOptions(['suppliers']).catch(() => ({ suppliers: [] as PurSupplierOption[] }))
    suppliers.value = orgRes?.suppliers || []
    suppliersLoaded.value = true
  } finally {
    suppliersLoading.value = false
  }
}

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
      yAxis: {
        type: 'value',
        scale: true,
        name: t(trendQuery.taxIncluded ? 'pur.analytics.unitPriceWithTaxBase' : 'pur.analytics.unitPriceExcludedBase'),
      },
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
    t('pur.analytics.trendCsvFile', { code: trendData.value.itemCode || t('pur.analytics.trendCsvReportFallback') }),
    [
      t('pur.analytics.date'),
      t('pur.common.fields.supplier'),
      t('pur.analytics.trendCsvSource'),
      t('pur.analytics.trendCsvBillNo'),
      t(trendQuery.taxIncluded ? 'pur.common.fields.priceWithTax' : 'pur.common.fields.price'),
      t('pur.analytics.trendCsvMomPct'),
    ],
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
      yAxis: { type: 'value', name: t(compareQuery.taxIncluded ? 'pur.common.fields.priceWithTax' : 'pur.common.fields.price') },
      series: [
        { name: t('pur.analytics.currentListPrice'), type: 'bar', data: top.map((r) => (r.currentListPrice != null ? Number(r.currentListPrice) : null)) },
        { name: t('pur.analytics.weightedAvgPrice'), type: 'bar', data: top.map((r) => (r.weightedAvgPrice != null ? Number(r.weightedAvgPrice) : null)) },
        { name: t('pur.analytics.latestQuotePrice'), type: 'bar', data: top.map((r) => (r.latestQuotePrice != null ? Number(r.latestQuotePrice) : null)) },
      ],
    },
    true,
  )
}

function exportCompareCSV() {
  exportCSV(
    t('pur.analytics.compareCsvFile', { date: todayStr() }),
    [
      t('pur.common.fields.itemCode'),
      t('pur.common.fields.itemName'),
      t('pur.common.fields.supplier'),
      t('pur.analytics.currentListPrice'),
      t('pur.analytics.compareCsvLastPo'),
      t('pur.analytics.weightedAvgPrice'),
      t('pur.analytics.compareCsvMinPo'),
      t('pur.analytics.compareCsvLatestQuote'),
      t('pur.analytics.compareCsvBenchmark'),
      t('pur.analytics.compareCsvDiffPct'),
      t('pur.analytics.poCount'),
      t('pur.analytics.totalPurQty'),
    ],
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
          { type: 'value', name: t('pur.analytics.amountBaseCurrency') },
          { type: 'value', name: t('pur.analytics.momAxisLabel'), axisLabel: { formatter: '{value}%' } },
        ],
        series: [
          { name: t('pur.analytics.netPurchaseAmount'), type: 'bar', data: mt.map((m) => Number(m.netAmount || 0)) },
          { name: t('pur.analytics.returnDeduction'), type: 'bar', data: mt.map((m) => Number(m.returnAmount || 0)) },
          { name: t('pur.analytics.momSeriesName'), type: 'line', yAxisIndex: 1, data: mt.map((m) => (m.momPct ? Number(m.momPct) : null)) },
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
    t('pur.analytics.ppvCsvFile', { from: costData.value.dateFrom, to: costData.value.dateTo }),
    [
      t('pur.common.fields.itemCode'),
      t('pur.common.fields.itemName'),
      t('pur.analytics.ppvCsvQty'),
      t('pur.analytics.ppvCsvAvgPrice'),
      t('pur.analytics.ppvCsvBaseline'),
      t('pur.analytics.ppvCsvBaselineSource'),
      t('pur.analytics.ppvCsvPriceDiff'),
      t('pur.analytics.ppvCsvCostImpact'),
    ],
    costData.value.ppvItems.map((p) => [
      p.itemCode,
      p.itemName,
      p.qty,
      p.currentAvgPrice ?? '',
      p.baselinePrice ?? '',
      p.baselineSource === 'prev_period' ? t('pur.analytics.ppvCsvPrevPeriod') : t('pur.analytics.ppvCsvPriceList'),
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
  if (!trendQuery.itemId) {
    const firstPage = await pagePurItems({ page: 1, pageSize: 1 }).catch(() => ({ list: [] as PurItemOption[] }))
    if (firstPage?.list?.length) {
      trendInitialItem.value = firstPage.list[0]
      trendQuery.itemId = firstPage.list[0].id
    }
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
      :title="t('pur.analytics.noPricePermAlert')"
    />

    <el-tabs v-else v-model="activeTab" type="border-card" class="flex-1 overflow-auto">
      <!-- ==================== Tab 1: 供应商价格趋势 ==================== -->
      <el-tab-pane :label="t('pur.analytics.tabTrend')" name="trend">
        <div class="space-y-4">
          <el-form :inline="true" :model="trendQuery">
            <el-form-item :label="t('pur.common.fields.item')">
              <div style="width: 240px">
                <RemoteSelect
                  v-model="trendQuery.itemId"
                  :fetcher="fetchItemPage"
                  :page-size="10"
                  :label-formatter="(it: PurItemOption) => `${it.itemCode} ${it.itemName}`"
                  :fallback-option="trendInitialItem ? { value: trendInitialItem.id, label: `${trendInitialItem.itemCode} ${trendInitialItem.itemName}` } : null"
                  :placeholder="t('pur.analytics.selectItemPlaceholder')"
                  @change="loadTrend"
                />
              </div>
            </el-form-item>
            <el-form-item :label="t('pur.common.fields.supplier')">
              <el-select
                v-model="trendQuery.supplierIds"
                multiple
                collapse-tags
                filterable
                clearable
                :loading="suppliersLoading"
                :placeholder="t('pur.analytics.allSuppliersPlaceholder')"
                style="width: 220px"
                @visible-change="ensureSuppliersLoaded"
              >
                <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('pur.common.fields.dateRange')">
              <el-date-picker
                v-model="trendQuery.dateRange"
                type="daterange"
                value-format="YYYY-MM-DD"
                :start-placeholder="t('pur.common.fields.startDate')"
                :end-placeholder="t('pur.common.fields.endDate')"
                style="width: 240px"
              />
            </el-form-item>
            <el-form-item :label="t('pur.analytics.granularity')">
              <el-select v-model="trendQuery.granularity" style="width: 90px">
                <el-option :label="t('pur.analytics.byMonth')" value="month" />
                <el-option :label="t('pur.analytics.byWeek')" value="week" />
                <el-option :label="t('pur.analytics.byDay')" value="day" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('pur.analytics.taxModeLabel')">
              <el-switch v-model="trendQuery.taxIncluded" :active-text="t('pur.common.fields.taxIncluded')" :inactive-text="t('pur.common.fields.taxExcluded')" />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :icon="Search" :loading="trendLoading" @click="loadTrend">{{ t('pur.common.actions.search') }}</el-button>
              <el-button v-perm="'pur:analytics:export'" :icon="Download" :disabled="!trendData?.records.length" @click="exportTrendCSV">
                {{ t('pur.common.actions.exportCsv') }}
              </el-button>
            </el-form-item>
          </el-form>

          <div v-if="trendData" class="grid grid-cols-2 gap-3 md:grid-cols-5">
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">{{ t('pur.analytics.latestPrice', { mode: taxModeText(trendQuery.taxIncluded) }) }}</div>
              <div class="mt-1 font-mono text-lg font-bold text-blue-600">{{ formatPrice(trendData.summary.latestPrice) }}</div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">{{ t('pur.analytics.avgPrice', { mode: taxModeText(trendQuery.taxIncluded) }) }}</div>
              <div class="mt-1 font-mono text-lg font-bold">{{ formatPrice(trendData.summary.avgPrice) }}</div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">{{ t('pur.analytics.minMaxPrice', { mode: taxModeText(trendQuery.taxIncluded) }) }}</div>
              <div class="mt-1 font-mono text-sm font-semibold">
                <span class="text-emerald-600">{{ formatPrice(trendData.summary.minPrice) }}</span>
                <span class="mx-1 text-gray-400">/</span>
                <span class="text-red-500">{{ formatPrice(trendData.summary.maxPrice) }}</span>
              </div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">{{ t('pur.analytics.periodChangePct') }}</div>
              <div
                class="mt-1 font-mono text-lg font-bold"
                :class="Number(trendData.summary.changePct || 0) > 0 ? 'text-red-500' : 'text-emerald-600'"
              >
                {{ trendData.summary.changePct ? `${Number(trendData.summary.changePct) > 0 ? '+' : ''}${trendData.summary.changePct}%` : '-' }}
              </div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">{{ t('pur.analytics.sampleCount') }}</div>
              <div class="mt-1 text-lg font-bold">{{ trendData.summary.sampleCount }}</div>
            </div>
          </div>

          <div ref="trendChartEl" v-loading="trendLoading" class="h-72 w-full rounded border bg-white p-2" />

          <el-table v-loading="trendLoading" :data="trendData?.records || []" border stripe size="small" max-height="320">
            <el-table-column prop="date" :label="t('pur.analytics.date')" width="110" align="center" sortable />
            <el-table-column prop="supplierName" :label="t('pur.common.fields.supplier')" min-width="180" sortable />
            <el-table-column prop="sourceLabel" :label="t('pur.analytics.priceSource')" width="110" align="center" sortable />
            <el-table-column prop="billNo" :label="t('pur.analytics.relatedBill')" width="170" sortable>
              <template #default="{ row }">
                <el-link type="primary" underline="never" @click="goBill(row.billType, row.billId)">{{ row.billNo }}</el-link>
              </template>
            </el-table-column>
            <el-table-column prop="price" :label="t(trendQuery.taxIncluded ? 'pur.analytics.unitPriceWithTaxBase' : 'pur.analytics.unitPriceExcludedBase')" width="140" align="right" sortable :sort-method="sortNumeric('price')">
              <template #default="{ row }"><span class="font-mono font-medium">{{ formatPrice(row.price) }}</span></template>
            </el-table-column>
            <el-table-column prop="momPct" :label="t('pur.analytics.momChange')" width="115" align="right" sortable :sort-method="sortNumeric('momPct')">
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
      <el-tab-pane :label="t('pur.analytics.tabCompare')" name="compare">
        <div class="space-y-4">
          <el-form :inline="true" :model="compareQuery">
            <el-form-item :label="t('pur.common.fields.item')">
              <div style="width: 220px">
                <RemoteSelect
                  v-model="compareQuery.itemId"
                  :fetcher="fetchItemPage"
                  :page-size="10"
                  :label-formatter="(it: PurItemOption) => `${it.itemCode} ${it.itemName}`"
                  :placeholder="t('pur.analytics.allItemsPlaceholder')"
                  clearable
                  @change="loadCompare"
                />
              </div>
            </el-form-item>
            <el-form-item :label="t('pur.common.fields.supplier')">
              <div style="width: 200px">
                <RemoteSelect
                  v-model="compareQuery.supplierId"
                  :fetcher="fetchSupplierPage"
                  :page-size="10"
                  :label-formatter="(s: PurSupplierOption) => `${s.supplierCode} ${s.supplierName}`"
                  :placeholder="t('pur.analytics.allSuppliersPlaceholder')"
                  clearable
                  @change="loadCompare"
                />
              </div>
            </el-form-item>
            <el-form-item :label="t('pur.analytics.statPeriod')">
              <el-date-picker
                v-model="compareQuery.dateRange"
                type="daterange"
                value-format="YYYY-MM-DD"
                style="width: 240px"
              />
            </el-form-item>
            <el-form-item :label="t('pur.analytics.taxModeLabel')">
              <el-switch v-model="compareQuery.taxIncluded" :active-text="t('pur.common.fields.taxIncluded')" :inactive-text="t('pur.common.fields.taxExcluded')" />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :icon="Search" :loading="compareLoading" @click="loadCompare">{{ t('pur.common.actions.search') }}</el-button>
              <el-button v-perm="'pur:analytics:export'" :icon="Download" :disabled="!compareRows.length" @click="exportCompareCSV">
                {{ t('pur.common.actions.exportCsv') }}
              </el-button>
            </el-form-item>
          </el-form>

          <div ref="compareChartEl" v-loading="compareLoading" class="h-64 w-full rounded border bg-white p-2" />

          <el-table v-loading="compareLoading" :data="compareRows" border stripe size="small" max-height="380">
            <el-table-column prop="itemCode" :label="t('pur.common.fields.item')" min-width="190" show-overflow-tooltip sortable>
              <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
            </el-table-column>
            <el-table-column prop="supplierCode" :label="t('pur.common.fields.supplier')" min-width="170" show-overflow-tooltip sortable>
              <template #default="{ row }">{{ row.supplierCode }} {{ row.supplierName }}</template>
            </el-table-column>
            <el-table-column prop="currentListPrice" :label="t('pur.analytics.currentListPriceCol', { mode: taxModeText(compareQuery.taxIncluded) })" width="128" align="right" sortable :sort-method="sortNumeric('currentListPrice')">
              <template #default="{ row }"><span class="font-mono">{{ row.currentListPrice != null ? formatPrice(row.currentListPrice) : '-' }}</span></template>
            </el-table-column>
            <el-table-column prop="lastPoPrice" :label="t('pur.analytics.lastPoPriceCol', { mode: taxModeText(compareQuery.taxIncluded) })" width="120" align="right" sortable :sort-method="sortNumeric('lastPoPrice')">
              <template #default="{ row }"><span class="font-mono">{{ row.lastPoPrice != null ? formatPrice(row.lastPoPrice) : '-' }}</span></template>
            </el-table-column>
            <el-table-column prop="weightedAvgPrice" :label="t('pur.analytics.weightedAvgPriceCol', { mode: taxModeText(compareQuery.taxIncluded) })" width="138" align="right" sortable :sort-method="sortNumeric('weightedAvgPrice')">
              <template #default="{ row }"><span class="font-mono font-medium">{{ row.weightedAvgPrice != null ? formatPrice(row.weightedAvgPrice) : '-' }}</span></template>
            </el-table-column>
            <el-table-column prop="latestQuotePrice" :label="t('pur.analytics.latestQuotePriceCol', { mode: taxModeText(compareQuery.taxIncluded) })" width="120" align="right" sortable :sort-method="sortNumeric('latestQuotePrice')">
              <template #default="{ row }"><span class="font-mono">{{ row.latestQuotePrice != null ? formatPrice(row.latestQuotePrice) : '-' }}</span></template>
            </el-table-column>
            <el-table-column prop="benchmarkLowestPrice" :label="t('pur.analytics.benchmarkLowestCol', { mode: taxModeText(compareQuery.taxIncluded) })" width="142" align="right" sortable :sort-method="sortNumeric('benchmarkLowestPrice')">
              <template #default="{ row }"><span class="font-mono text-emerald-600">{{ row.benchmarkLowestPrice != null ? formatPrice(row.benchmarkLowestPrice) : '-' }}</span></template>
            </el-table-column>
            <el-table-column prop="diffPct" :label="t('pur.analytics.diffPctCol')" width="105" align="right" sortable :sort-method="sortNumeric('diffPct')">
              <template #default="{ row }">
                <el-tag v-if="row.isHighWarning" type="danger" size="small">+{{ row.diffPct }}%</el-tag>
                <span v-else-if="row.diffPct && Number(row.diffPct) > 0" class="text-orange-600">+{{ row.diffPct }}%</span>
                <span v-else class="text-emerald-600">{{ t('pur.analytics.benchmarkTag') }}</span>
              </template>
            </el-table-column>
            <el-table-column prop="poCount" :label="t('pur.analytics.poCount')" width="80" align="center" sortable />
            <el-table-column prop="totalQty" :label="t('pur.analytics.totalPurQty')" width="95" align="right" sortable :sort-method="sortNumeric('totalQty')">
              <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
            </el-table-column>
          </el-table>
        </div>
      </el-tab-pane>

      <!-- ==================== Tab 3: 采购成本分析 ==================== -->
      <el-tab-pane :label="t('pur.analytics.tabCost')" name="cost">
        <div class="space-y-4">
          <el-form :inline="true" :model="costQuery">
            <el-form-item :label="t('pur.analytics.costPeriod')">
              <el-date-picker
                v-model="costQuery.dateRange"
                type="daterange"
                value-format="YYYY-MM-DD"
                style="width: 240px"
              />
            </el-form-item>
            <el-form-item :label="t('pur.analytics.costBasis')">
              <el-radio-group v-model="costQuery.basis" @change="loadCost">
                <el-radio-button value="receipt_net">{{ t('pur.analytics.basisReceiptNet') }}</el-radio-button>
                <el-radio-button value="order">{{ t('pur.analytics.basisOrder') }}</el-radio-button>
              </el-radio-group>
            </el-form-item>
            <el-form-item :label="t('pur.analytics.groupByDim')">
              <el-radio-group v-model="costQuery.groupBy" @change="loadCost">
                <el-radio-button value="supplier">{{ t('pur.analytics.groupBySupplier') }}</el-radio-button>
                <el-radio-button value="item">{{ t('pur.analytics.groupByItem') }}</el-radio-button>
              </el-radio-group>
            </el-form-item>
            <el-form-item :label="t('pur.common.fields.taxMode')">
              <el-switch v-model="costQuery.taxIncluded" :active-text="t('pur.common.fields.taxIncluded')" :inactive-text="t('pur.common.fields.taxExcluded')" @change="loadCost" />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :icon="Refresh" :loading="costLoading" @click="loadCost">{{ t('pur.analytics.refreshAnalysis') }}</el-button>
              <el-button v-perm="'pur:analytics:export'" :icon="Download" :disabled="!costData?.ppvItems.length" @click="exportCostPPVCSV">
                {{ t('pur.analytics.exportPpv') }}
              </el-button>
            </el-form-item>
          </el-form>

          <div v-if="costData" class="grid grid-cols-2 gap-3 md:grid-cols-5">
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">{{ t('pur.analytics.totalCostKpi', { mode: taxModeText(costQuery.taxIncluded) }) }}</div>
              <div class="mt-1 font-mono text-lg font-bold text-blue-600">{{ formatMoney(costData.kpi.totalCost) }}</div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">{{ t('pur.analytics.returnAmountKpi', { mode: taxModeText(costQuery.taxIncluded) }) }}</div>
              <div class="mt-1 font-mono text-lg font-bold text-gray-700">{{ formatMoney(costData.kpi.returnAmount) }}</div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">{{ t('pur.analytics.momGrowth') }}</div>
              <div class="mt-1 font-mono text-lg font-bold" :class="Number(costData.kpi.momPct || 0) > 0 ? 'text-red-500' : 'text-emerald-600'">
                {{ costData.kpi.momPct ? `${Number(costData.kpi.momPct) > 0 ? '+' : ''}${costData.kpi.momPct}%` : '-' }}
              </div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">{{ t('pur.analytics.yoyGrowth') }}</div>
              <div class="mt-1 font-mono text-lg font-bold" :class="Number(costData.kpi.yoyPct || 0) > 0 ? 'text-red-500' : 'text-emerald-600'">
                {{ costData.kpi.yoyPct ? `${Number(costData.kpi.yoyPct) > 0 ? '+' : ''}${costData.kpi.yoyPct}%` : '-' }}
              </div>
            </div>
            <div class="rounded border bg-gray-50 p-3">
              <div class="text-xs text-gray-500">{{ t('pur.analytics.ppvImpactKpi') }}</div>
              <div class="mt-1 font-mono text-lg font-bold" :class="Number(costData.kpi.totalPpv || 0) > 0 ? 'text-red-500' : 'text-emerald-600'">
                {{ Number(costData.kpi.totalPpv || 0) > 0 ? '+' : '' }}{{ formatMoney(costData.kpi.totalPpv) }}
              </div>
            </div>
          </div>

          <div class="grid grid-cols-1 gap-4 lg:grid-cols-3">
            <div class="rounded border bg-white p-3 lg:col-span-2">
              <div class="mb-2 text-sm font-medium text-gray-700">{{ t('pur.analytics.monthlyCostTrend') }}</div>
              <div ref="costTrendEl" v-loading="costLoading" class="h-64 w-full" />
            </div>
            <div class="rounded border bg-white p-3">
              <div class="mb-2 text-sm font-medium text-gray-700">{{ t('pur.analytics.top10CostShare', { dim: t(costQuery.groupBy === 'supplier' ? 'pur.common.fields.supplier' : 'pur.common.fields.item') }) }}</div>
              <div ref="costPieEl" v-loading="costLoading" class="h-64 w-full" />
            </div>
          </div>

          <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <div>
              <div class="mb-2 text-sm font-medium text-gray-700">{{ t('pur.analytics.abcRankingTitle') }}</div>
              <el-table v-loading="costLoading" :data="costData?.breakdown || []" border stripe size="small" max-height="320">
                <el-table-column type="index" label="#" width="45" align="center" />
                <el-table-column prop="code" :label="t('pur.analytics.nameCol')" min-width="170" show-overflow-tooltip sortable>
                  <template #default="{ row }">{{ row.code }} {{ row.name }}</template>
                </el-table-column>
                <el-table-column prop="amount" :label="t('pur.analytics.netAmountCol', { mode: taxModeText(costQuery.taxIncluded) })" width="135" align="right" sortable :sort-method="sortNumeric('amount')">
                  <template #default="{ row }"><span class="font-mono">{{ formatMoney(row.amount) }}</span></template>
                </el-table-column>
                <el-table-column prop="sharePct" :label="t('pur.analytics.shareCol')" width="80" align="right" sortable :sort-method="sortNumeric('sharePct')">
                  <template #default="{ row }">{{ row.sharePct }}%</template>
                </el-table-column>
                <el-table-column prop="cumSharePct" :label="t('pur.analytics.cumShareCol')" width="80" align="right" sortable :sort-method="sortNumeric('cumSharePct')">
                  <template #default="{ row }">{{ row.cumSharePct }}%</template>
                </el-table-column>
                <el-table-column prop="abcClass" label="ABC" width="65" align="center" sortable>
                  <template #default="{ row }">
                    <el-tag :type="row.abcClass === 'A' ? 'danger' : row.abcClass === 'B' ? 'warning' : 'info'" size="small">
                      {{ row.abcClass }}
                    </el-tag>
                  </template>
                </el-table-column>
              </el-table>
            </div>

            <div>
              <div class="mb-2 text-sm font-medium text-gray-700">{{ t('pur.analytics.ppvAttributionTitle') }}</div>
              <el-table v-loading="costLoading" :data="costData?.ppvItems || []" border stripe size="small" max-height="320">
                <el-table-column prop="itemCode" :label="t('pur.common.fields.item')" min-width="160" show-overflow-tooltip sortable>
                  <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
                </el-table-column>
                <el-table-column prop="qty" :label="t('pur.common.fields.qty')" width="80" align="right" sortable :sort-method="sortNumeric('qty')">
                  <template #default="{ row }">{{ formatQty(row.qty) }}</template>
                </el-table-column>
                <el-table-column prop="currentAvgPrice" :label="t('pur.analytics.currentAvgPriceCol', { mode: taxModeText(costQuery.taxIncluded) })" width="115" align="right" sortable :sort-method="sortNumeric('currentAvgPrice')">
                  <template #default="{ row }"><span class="font-mono">{{ formatPrice(row.currentAvgPrice) }}</span></template>
                </el-table-column>
                <el-table-column prop="baselinePrice" :label="t('pur.analytics.baselinePriceCol', { mode: taxModeText(costQuery.taxIncluded) })" width="110" align="right" sortable :sort-method="sortNumeric('baselinePrice')">
                  <template #default="{ row }"><span class="font-mono text-gray-500">{{ formatPrice(row.baselinePrice) }}</span></template>
                </el-table-column>
                <el-table-column prop="costImpact" :label="t('pur.analytics.costImpactCol', { mode: taxModeText(costQuery.taxIncluded) })" width="125" align="right" sortable :sort-method="sortNumeric('costImpact')">
                  <template #default="{ row }">
                    <span class="font-mono font-medium" :class="Number(row.costImpact || 0) > 0 ? 'text-red-500' : 'text-emerald-600'">
                      {{ Number(row.costImpact || 0) > 0 ? '+' : '' }}{{ formatMoney(row.costImpact) }}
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
