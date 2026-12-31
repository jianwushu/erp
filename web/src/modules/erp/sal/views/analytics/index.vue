<script setup lang="ts">
import { computed, getCurrentInstance, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Printer, Refresh, Search } from '@element-plus/icons-vue'
import { openPrintDialog, RemoteSelect, sortNumeric, unifiedStatusMeta, useFieldPerm, usePrintRegistry } from '@/erp-kit'
import {
  formatMoney,
  formatPrice,
  formatQty,
  getSalCustomerOrders,
  getSalMarginAnalysis,
  getSalPriceCompare,
  getSalPriceTrend,
  listSalOrgOptions,
  pageSalCustomerOptions,
  pageSalItemOptions,
  type SalCustomerOption,
  type SalCustomerOrderRow,
  type SalCustomerOrdersResp,
  type SalItemOption,
  type SalMarginAnalysisResp,
  type SalPriceCompareRow,
  type SalPriceTrendResp,
} from '@/modules/erp/sal/api'

const { t } = useI18n()
const router = useRouter()
const { canViewSalPrice, canViewInvCost, canViewMargin } = useFieldPerm()
const { getPrintMeta } = usePrintRegistry()
const appContext = getCurrentInstance()?.appContext
const canPrintStatement = computed(() => Boolean(getPrintMeta('sal.statement')))

const activeTab = ref<'margin' | 'customerOrders' | 'compare' | 'trend'>('margin')
const customers = ref<SalCustomerOption[]>([])
const customersLoaded = ref(false)
const customersLoading = ref(false)

function fetchCustomerPage(params: { keyword: string; page: number; pageSize: number }) {
  return pageSalCustomerOptions(params)
}

function fetchItemPage(params: { keyword: string; page: number; pageSize: number }) {
  return pageSalItemOptions(params)
}

async function ensureCustomersLoaded(visible: boolean) {
  if (!visible || customersLoaded.value || customersLoading.value) return
  customersLoading.value = true
  try {
    const res = await listSalOrgOptions(['customers']).catch(() => ({ customers: [] as SalCustomerOption[] }))
    customers.value = res?.customers || []
    customersLoaded.value = true
  } finally {
    customersLoading.value = false
  }
}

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

const customerOrdersLoading = ref(false)
const customerOrdersQuery = reactive({
  customerId: '',
  dateFrom: '',
  dateTo: '',
  docType: 'all',
  docStatus: '',
  taxIncluded: true,
})
const customerOrdersResp = ref<SalCustomerOrdersResp | null>(null)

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

async function loadCustomerOrders(warnIfEmpty = false) {
  if (!customerOrdersQuery.customerId) {
    if (warnIfEmpty) ElMessage.warning(t('sal.common.selectCustomerWarning'))
    customerOrdersResp.value = null
    return
  }
  customerOrdersLoading.value = true
  try {
    customerOrdersResp.value = await getSalCustomerOrders({
      customerId: customerOrdersQuery.customerId,
      dateFrom: customerOrdersQuery.dateFrom || undefined,
      dateTo: customerOrdersQuery.dateTo || undefined,
      docType: customerOrdersQuery.docType,
      docStatus: customerOrdersQuery.docStatus || undefined,
      taxIncluded: customerOrdersQuery.taxIncluded,
    })
  } finally {
    customerOrdersLoading.value = false
  }
}

function openCustomerDoc(row: SalCustomerOrderRow) {
  const path = row.docType === 'return' ? '/sal/return/edit' : '/sal/order/edit'
  router.push({ path, query: { id: row.id, mode: 'view' } })
}

function printCustomerOrdersStatement() {
  if (!customerOrdersQuery.customerId) {
    ElMessage.warning(t('sal.common.selectCustomerWarning'))
    return
  }
  const rows = customerOrdersResp.value?.rows || []
  if (!rows.length) return
  const orderIds = rows.filter((r) => r.docType === 'order').map((r) => r.id)
  const returnIds = rows.filter((r) => r.docType === 'return').map((r) => r.id)
  const name = customerOrdersResp.value?.customerName || ''
  openPrintDialog(
    {
      bizType: 'sal.statement',
      ids: [customerOrdersQuery.customerId],
      title: name
        ? `${t('sal.analytics.printStatementTitle')} - ${name}`
        : t('sal.analytics.printStatementTitle'),
      editableLineRemark: true,
      params: {
        source: 'customerOrders',
        orderIds,
        returnIds,
        dateFrom: customerOrdersQuery.dateFrom || undefined,
        dateTo: customerOrdersQuery.dateTo || undefined,
        taxIncluded: customerOrdersQuery.taxIncluded,
      },
    },
    appContext,
  )
}

function printCustomerStatement(
  customerId: string,
  dateFrom?: string,
  dateTo?: string,
  taxIncluded = true,
  customerName?: string,
) {
  if (!customerId) {
    ElMessage.warning(t('sal.common.selectCustomerWarning'))
    return
  }
  const name = customerName || customerOrdersResp.value?.customerName || ''
  openPrintDialog(
    {
      bizType: 'sal.statement',
      ids: [customerId],
      title: name
        ? `${t('sal.analytics.printStatementTitle')} - ${name}`
        : t('sal.analytics.printStatementTitle'),
      editableLineRemark: true,
      params: {
        dateFrom: dateFrom || undefined,
        dateTo: dateTo || undefined,
        taxIncluded,
      },
    },
    appContext,
  )
}

function handleTabChange() {
  if (activeTab.value === 'trend' && !trendResp.value) void loadTrend()
  if (activeTab.value === 'compare' && !compareRows.value.length) void loadCompare()
  if (activeTab.value === 'margin' && !marginResp.value) void loadMargin()
  if (activeTab.value === 'customerOrders' && customerOrdersQuery.customerId && !customerOrdersResp.value) {
    void loadCustomerOrders()
  }
}

onMounted(async () => {
  await loadMargin()
})
</script>

<template>
  <div class="p-4 h-full flex flex-col gap-3">
    <el-tabs v-model="activeTab" type="border-card" class="flex-1 flex flex-col" @tab-change="handleTabChange">
      <el-tab-pane :label="t('sal.analytics.tabMargin')" name="margin">
        <el-form :inline="true" size="small" class="mb-3">
          <el-form-item :label="t('sal.analytics.basis')">
            <el-select v-model="marginQuery.basis" style="width: 150px">
              <el-option :label="t('sal.analytics.basisOutboundNet')" value="outbound_net" />
              <el-option :label="t('sal.analytics.basisOrder')" value="order" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('sal.analytics.groupBy')">
            <el-select v-model="marginQuery.groupBy" style="width: 110px">
              <el-option :label="t('sal.analytics.groupByCustomer')" value="customer" />
              <el-option :label="t('sal.analytics.groupByItem')" value="item" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('sal.common.taxIncludedMode')">
            <el-switch v-model="marginQuery.taxIncluded" :active-text="t('sal.common.taxIncluded')" :inactive-text="t('sal.common.taxExcluded')" />
          </el-form-item>
          <el-form-item :label="t('sal.common.startDate')">
            <el-date-picker v-model="marginQuery.dateFrom" type="date" value-format="YYYY-MM-DD" clearable style="width: 135px" />
          </el-form-item>
          <el-form-item :label="t('sal.common.endDate')">
            <el-date-picker v-model="marginQuery.dateTo" type="date" value-format="YYYY-MM-DD" clearable style="width: 135px" />
          </el-form-item>
          <el-form-item>
            <el-button type="primary" :icon="Search" :loading="marginLoading" @click="loadMargin">{{ t('sal.common.search') }}</el-button>
          </el-form-item>
        </el-form>

        <div v-if="marginResp && (canViewSalPrice || canViewInvCost || canViewMargin)" class="grid grid-cols-2 md:grid-cols-4 gap-3 mb-3">
          <el-card v-if="canViewSalPrice" shadow="never">
            <div class="text-xs text-gray-500">{{ t('sal.analytics.kpiTotalRevenue') }}</div>
            <div class="text-lg font-semibold tabular-nums mt-1">¥{{ formatMoney(marginResp.totalRevenue) }}</div>
          </el-card>
          <el-card v-if="canViewInvCost" shadow="never">
            <div class="text-xs text-gray-500">{{ t('sal.analytics.kpiTotalCost') }}</div>
            <div class="text-lg font-semibold tabular-nums mt-1">¥{{ formatMoney(marginResp.totalCost) }}</div>
          </el-card>
          <el-card v-if="canViewMargin" shadow="never">
            <div class="text-xs text-gray-500">{{ t('sal.analytics.kpiTotalProfit') }}</div>
            <div class="text-lg font-semibold tabular-nums text-emerald-600 mt-1">¥{{ formatMoney(marginResp.totalProfit) }}</div>
          </el-card>
          <el-card v-if="canViewMargin" shadow="never">
            <div class="text-xs text-gray-500">{{ t('sal.analytics.kpiMarginRate') }}</div>
            <div class="text-lg font-semibold tabular-nums mt-1">{{ Number(marginResp.marginRate || 0).toFixed(2) }}%</div>
          </el-card>
        </div>

        <el-table v-loading="marginLoading" :data="marginResp?.rows || []" border stripe size="small">
          <el-table-column prop="keyCode" :label="marginQuery.groupBy === 'item' ? t('sal.common.itemCode') : t('sal.analytics.customerCode')" width="140" sortable />
          <el-table-column prop="keyName" :label="marginQuery.groupBy === 'item' ? t('sal.common.itemName') : t('sal.analytics.customerName')" min-width="180" show-overflow-tooltip sortable />
          <el-table-column prop="docCount" :label="t('sal.analytics.docCount')" width="85" align="right" sortable />
          <el-table-column prop="totalQty" :label="t('sal.analytics.netQty')" width="110" align="right" sortable :sort-method="sortNumeric('totalQty')">
            <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" prop="revenue" :label="t('sal.analytics.revenue')" width="130" align="right" sortable :sort-method="sortNumeric('revenue')">
            <template #default="{ row }">¥{{ formatMoney(row.revenue) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" prop="cost" :label="t('sal.analytics.cost')" width="130" align="right" sortable :sort-method="sortNumeric('cost')">
            <template #default="{ row }">¥{{ formatMoney(row.cost) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewMargin" prop="profit" :label="t('sal.analytics.profit')" width="130" align="right" sortable :sort-method="sortNumeric('profit')">
            <template #default="{ row }">¥{{ formatMoney(row.profit) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewMargin" prop="marginRate" :label="t('sal.analytics.marginRate')" width="95" align="right" sortable :sort-method="sortNumeric('marginRate')">
            <template #default="{ row }">{{ Number(row.marginRate || 0).toFixed(2) }}%</template>
          </el-table-column>
          <el-table-column prop="sharePct" :label="t('sal.analytics.sharePct')" width="90" align="right" sortable :sort-method="sortNumeric('sharePct')">
            <template #default="{ row }">{{ Number(row.sharePct || 0).toFixed(2) }}%</template>
          </el-table-column>
          <el-table-column
            v-if="marginQuery.groupBy === 'customer' && canPrintStatement"
            :label="t('sal.common.action')"
            width="115"
            align="center"
            fixed="right"
          >
            <template #default="{ row }">
              <el-button
                link
                type="primary"
                size="small"
                :icon="Printer"
                @click="printCustomerStatement(row.keyId, marginQuery.dateFrom, marginQuery.dateTo, marginQuery.taxIncluded, row.keyName)"
              >
                {{ t('sal.analytics.printStatement') }}
              </el-button>
            </template>
          </el-table-column>
        </el-table>
      </el-tab-pane>

      <el-tab-pane :label="t('sal.analytics.tabCustomerOrders')" name="customerOrders">
        <el-form :inline="true" size="small" class="mb-3">
          <el-form-item :label="t('sal.common.customer')" required>
            <div style="width: 220px">
              <RemoteSelect
                v-model="customerOrdersQuery.customerId"
                :fetcher="fetchCustomerPage"
                :page-size="10"
                :label-formatter="(c: SalCustomerOption) => `${c.customerCode} ${c.customerName}`"
                :placeholder="t('sal.common.selectCustomer')"
                clearable
                @change="loadCustomerOrders(false)"
              />
            </div>
          </el-form-item>
          <el-form-item :label="t('sal.common.startDate')">
            <el-date-picker v-model="customerOrdersQuery.dateFrom" type="date" value-format="YYYY-MM-DD" clearable style="width: 135px" />
          </el-form-item>
          <el-form-item :label="t('sal.common.endDate')">
            <el-date-picker v-model="customerOrdersQuery.dateTo" type="date" value-format="YYYY-MM-DD" clearable style="width: 135px" />
          </el-form-item>
          <el-form-item :label="t('sal.analytics.docType')">
            <el-select v-model="customerOrdersQuery.docType" style="width: 110px">
              <el-option :label="t('sal.analytics.docTypeAll')" value="all" />
              <el-option :label="t('sal.analytics.docTypeOrder')" value="order" />
              <el-option :label="t('sal.analytics.docTypeReturn')" value="return" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('sal.common.approvalStatus')">
            <el-select v-model="customerOrdersQuery.docStatus" clearable :placeholder="t('sal.common.all')" style="width: 105px">
              <el-option :label="t('sal.common.docStatus.approved')" value="approved" />
              <el-option :label="t('sal.common.docStatus.pending')" value="pending" />
              <el-option :label="t('sal.common.docStatus.draft')" value="draft" />
              <el-option :label="t('sal.common.docStatus.rejected')" value="rejected" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('sal.common.taxIncludedMode')">
            <el-switch v-model="customerOrdersQuery.taxIncluded" :active-text="t('sal.common.taxIncluded')" :inactive-text="t('sal.common.taxExcluded')" />
          </el-form-item>
          <el-form-item>
            <el-button type="primary" :icon="Search" :loading="customerOrdersLoading" @click="loadCustomerOrders(true)">{{ t('sal.common.search') }}</el-button>
            <el-button :icon="Refresh" @click="loadCustomerOrders(true)">{{ t('sal.common.refresh') }}</el-button>
            <el-button
              v-if="canPrintStatement"
              :icon="Printer"
              :disabled="!customerOrdersQuery.customerId || !(customerOrdersResp?.rows?.length)"
              @click="printCustomerOrdersStatement"
            >
              {{ t('sal.analytics.printStatement') }}
            </el-button>
          </el-form-item>
        </el-form>

        <div v-if="customerOrdersResp" class="grid grid-cols-1 md:grid-cols-3 gap-3 mb-3">
          <el-card shadow="never">
            <div class="flex items-center justify-between text-xs text-gray-500">
              <span>{{ t('sal.analytics.kpiOrderSummary') }}</span>
              <span>{{ t('sal.analytics.kpiDocsUnit', { count: customerOrdersResp.orderCount }) }} · {{ t('sal.analytics.kpiQtySummary', { qty: formatQty(customerOrdersResp.orderQty) }) }}</span>
            </div>
            <div v-if="canViewSalPrice" class="text-lg font-semibold tabular-nums mt-1">¥{{ formatMoney(customerOrdersResp.orderAmount) }}</div>
          </el-card>
          <el-card shadow="never">
            <div class="flex items-center justify-between text-xs text-gray-500">
              <span>{{ t('sal.analytics.kpiReturnSummary') }}</span>
              <span>{{ t('sal.analytics.kpiDocsUnit', { count: customerOrdersResp.returnCount }) }} · {{ t('sal.analytics.kpiQtySummary', { qty: formatQty(customerOrdersResp.returnQty) }) }}</span>
            </div>
            <div v-if="canViewSalPrice" class="text-lg font-semibold tabular-nums text-rose-600 mt-1">-¥{{ formatMoney(customerOrdersResp.returnAmount) }}</div>
          </el-card>
          <el-card shadow="never">
            <div class="flex items-center justify-between text-xs text-gray-500">
              <span>{{ t('sal.analytics.kpiNetSummary') }}</span>
              <span>{{ t('sal.analytics.kpiQtySummary', { qty: formatQty(customerOrdersResp.netQty) }) }}</span>
            </div>
            <div v-if="canViewSalPrice" class="text-lg font-semibold tabular-nums text-emerald-600 mt-1">¥{{ formatMoney(customerOrdersResp.netAmount) }}</div>
          </el-card>
        </div>

        <el-alert v-if="!customerOrdersQuery.customerId" type="info" :closable="false" show-icon class="mb-3" :title="t('sal.analytics.selectCustomerHint')" />

        <el-table v-loading="customerOrdersLoading" :data="customerOrdersResp?.rows || []" border stripe size="small">
          <el-table-column prop="docType" :label="t('sal.analytics.docType')" width="100" align="center" sortable>
            <template #default="{ row }">
              <el-tag :type="row.docType === 'return' ? 'danger' : 'primary'" size="small" effect="light">
                {{ row.docType === 'return' ? t('sal.analytics.docTypeReturn') : t('sal.analytics.docTypeOrder') }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="billNo" :label="t('sal.common.billNo')" width="170" sortable>
            <template #default="{ row }">
              <el-link type="primary" :underline="false" @click="openCustomerDoc(row)">{{ row.billNo }}</el-link>
            </template>
          </el-table-column>
          <el-table-column prop="billDate" :label="t('sal.common.date')" width="110" sortable />
          <el-table-column prop="status" :label="t('sal.common.status')" width="105" align="center" sortable>
            <template #default="{ row }">
              <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small" effect="light">
                {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="sourceBillNo" :label="t('sal.analytics.sourceOrder')" width="160" show-overflow-tooltip>
            <template #default="{ row }">{{ row.sourceBillNo || '-' }}</template>
          </el-table-column>
          <el-table-column prop="warehouseName" :label="t('sal.common.warehouse')" min-width="120" show-overflow-tooltip>
            <template #default="{ row }">{{ row.warehouseName || '-' }}</template>
          </el-table-column>
          <el-table-column prop="ownerName" :label="t('sal.common.salesOwner')" width="100" show-overflow-tooltip>
            <template #default="{ row }">{{ row.ownerName || '-' }}</template>
          </el-table-column>
          <el-table-column prop="currencyCode" :label="t('sal.common.currency')" width="75" align="center" />
          <el-table-column prop="signedQty" :label="t('sal.common.qty')" width="110" align="right" sortable :sort-method="sortNumeric('signedQty')">
            <template #default="{ row }">
              <span :class="row.docType === 'return' ? 'text-rose-600 tabular-nums' : 'tabular-nums'">
                {{ row.docType === 'return' ? '-' : '' }}{{ formatQty(row.totalQty) }}
              </span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" prop="signedBaseAmount" :label="t('sal.analytics.signedBaseAmount')" width="140" align="right" sortable :sort-method="sortNumeric('signedBaseAmount')">
            <template #default="{ row }">
              <span :class="row.docType === 'return' ? 'text-rose-600 tabular-nums' : 'tabular-nums'">
                {{ row.docType === 'return' ? '-¥' : '¥' }}{{ formatMoney(customerOrdersQuery.taxIncluded ? row.baseAmountWithTax : row.baseAmount) }}
              </span>
            </template>
          </el-table-column>
          <el-table-column prop="remark" :label="t('sal.common.remark')" min-width="160" show-overflow-tooltip />
          <el-table-column :label="t('sal.common.action')" width="75" align="center" fixed="right">
            <template #default="{ row }">
              <el-button link type="primary" size="small" @click="openCustomerDoc(row)">{{ t('sal.common.detail') }}</el-button>
            </template>
          </el-table-column>
        </el-table>
      </el-tab-pane>

      <el-tab-pane :label="t('sal.analytics.tabCompare')" name="compare">
        <el-form :inline="true" size="small" class="mb-3">
          <el-form-item :label="t('sal.common.item')">
            <div style="width: 220px">
              <RemoteSelect
                v-model="compareQuery.itemId"
                :fetcher="fetchItemPage"
                :page-size="10"
                :label-formatter="(it: SalItemOption) => `${it.itemCode} ${it.itemName}`"
                :placeholder="t('sal.common.allItems')"
                clearable
              />
            </div>
          </el-form-item>
          <el-form-item :label="t('sal.common.customer')">
            <div style="width: 180px">
              <RemoteSelect
                v-model="compareQuery.customerId"
                :fetcher="fetchCustomerPage"
                :page-size="10"
                :label-formatter="(c: SalCustomerOption) => c.customerName"
                :placeholder="t('sal.common.allCustomers')"
                clearable
              />
            </div>
          </el-form-item>
          <el-form-item :label="t('sal.common.taxIncludedMode')">
            <el-switch v-model="compareQuery.taxIncluded" :active-text="t('sal.common.taxIncluded')" :inactive-text="t('sal.common.taxExcluded')" />
          </el-form-item>
          <el-form-item>
            <el-button type="primary" :icon="Search" :loading="compareLoading" @click="loadCompare">{{ t('sal.common.search') }}</el-button>
          </el-form-item>
        </el-form>

        <el-table v-loading="compareLoading" :data="compareRows" border stripe size="small">
          <el-table-column prop="itemCode" :label="t('sal.common.itemCode')" width="130" sortable />
          <el-table-column prop="itemName" :label="t('sal.common.itemName')" min-width="160" show-overflow-tooltip sortable />
          <el-table-column prop="customerName" :label="t('sal.common.customer')" min-width="150" show-overflow-tooltip sortable />
          <el-table-column prop="orderCount" :label="t('sal.analytics.orderCount')" width="80" align="right" sortable />
          <el-table-column prop="totalQty" :label="t('sal.common.totalQty')" width="100" align="right" sortable :sort-method="sortNumeric('totalQty')">
            <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" prop="avgPrice" :label="t('sal.analytics.avgPrice')" width="110" align="right" sortable :sort-method="sortNumeric('avgPrice')">
            <template #default="{ row }">{{ formatPrice(row.avgPrice) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" prop="minPrice" :label="t('sal.analytics.minPrice')" width="105" align="right" sortable :sort-method="sortNumeric('minPrice')">
            <template #default="{ row }">{{ formatPrice(row.minPrice) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" prop="maxPrice" :label="t('sal.analytics.maxPrice')" width="105" align="right" sortable :sort-method="sortNumeric('maxPrice')">
            <template #default="{ row }">{{ formatPrice(row.maxPrice) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" prop="lastPrice" :label="t('sal.analytics.lastPrice')" width="110" align="right" sortable :sort-method="sortNumeric('lastPrice')">
            <template #default="{ row }">{{ formatPrice(row.lastPrice) }}</template>
          </el-table-column>
          <el-table-column prop="lastBillDate" :label="t('sal.analytics.lastBillDate')" width="110" sortable />
        </el-table>
      </el-tab-pane>

      <el-tab-pane :label="t('sal.analytics.tabTrend')" name="trend">
        <el-form :inline="true" size="small" class="mb-3">
          <el-form-item :label="t('sal.common.item')" required>
            <div style="width: 240px">
              <RemoteSelect
                v-model="trendQuery.itemId"
                :fetcher="fetchItemPage"
                :page-size="10"
                :label-formatter="(it: SalItemOption) => `${it.itemCode} ${it.itemName}`"
                :placeholder="t('sal.common.selectItem')"
                @change="loadTrend"
              />
            </div>
          </el-form-item>
          <el-form-item :label="t('sal.common.customer')">
            <el-select
              v-model="trendQuery.customerIds"
              multiple
              collapse-tags
              clearable
              filterable
              :loading="customersLoading"
              :placeholder="t('sal.common.allCustomers')"
              style="width: 200px"
              @visible-change="ensureCustomersLoaded"
            >
              <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('sal.analytics.granularity')">
            <el-select v-model="trendQuery.granularity" style="width: 95px">
              <el-option :label="t('sal.analytics.granularityMonth')" value="month" />
              <el-option :label="t('sal.analytics.granularityWeek')" value="week" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('sal.common.taxIncludedMode')">
            <el-switch v-model="trendQuery.taxIncluded" :active-text="t('sal.common.taxIncluded')" :inactive-text="t('sal.common.taxExcluded')" />
          </el-form-item>
          <el-form-item>
            <el-button type="primary" :icon="Search" :loading="trendLoading" @click="loadTrend">{{ t('sal.common.search') }}</el-button>
            <el-button :icon="Refresh" @click="loadTrend">{{ t('sal.common.refresh') }}</el-button>
          </el-form-item>
        </el-form>

        <el-table v-loading="trendLoading" :data="trendResp?.points || []" border stripe size="small">
          <el-table-column prop="period" :label="t('sal.analytics.period')" width="120" sortable />
          <el-table-column prop="orderCount" :label="t('sal.analytics.orderCount')" width="90" align="right" sortable />
          <el-table-column prop="totalQty" :label="t('sal.common.totalQty')" width="110" align="right" sortable :sort-method="sortNumeric('totalQty')">
            <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" prop="avgPrice" :label="t('sal.analytics.avgSalPrice')" width="130" align="right" sortable :sort-method="sortNumeric('avgPrice')">
            <template #default="{ row }">{{ formatPrice(row.avgPrice) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" prop="minPrice" :label="t('sal.analytics.minSalPrice')" width="115" align="right" sortable :sort-method="sortNumeric('minPrice')">
            <template #default="{ row }">{{ formatPrice(row.minPrice) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" prop="maxPrice" :label="t('sal.analytics.maxSalPrice')" width="115" align="right" sortable :sort-method="sortNumeric('maxPrice')">
            <template #default="{ row }">{{ formatPrice(row.maxPrice) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" prop="totalAmount" :label="t('sal.analytics.totalSalAmount')" width="140" align="right" sortable :sort-method="sortNumeric('totalAmount')">
            <template #default="{ row }">¥{{ formatMoney(row.totalAmount) }}</template>
          </el-table-column>
        </el-table>
      </el-tab-pane>
    </el-tabs>
  </div>
</template>
