<template>
  <div class="p-4 space-y-4">
    <el-card shadow="never">
      <el-tabs v-model="activeTab" @tab-change="onTabChange">
        <!-- 页签 1：计划订单列表与投放 -->
        <el-tab-pane label="计划订单" name="orders">
          <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
            <div class="flex flex-wrap items-center gap-2">
              <el-select v-model="query.supplyType" placeholder="补货方式" clearable style="width: 120px" @change="loadOrders">
                <el-option label="自制(MO)" value="make" />
                <el-option label="外购(PR/RFQ)" value="buy" />
              </el-select>
              <el-select v-model="query.status" placeholder="状态" clearable style="width: 120px" @change="loadOrders">
                <el-option label="建议" value="suggested" />
                <el-option label="已确认" value="confirmed" />
                <el-option label="已投放" value="released" />
                <el-option label="已取消" value="cancelled" />
              </el-select>
              <el-input v-model="query.planTrackNo" placeholder="MTO 跟踪号" clearable style="width: 170px" @keyup.enter="loadOrders" />
              <el-button type="primary" @click="loadOrders">查询</el-button>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <el-button v-perm="'plan:order:edit'" :disabled="!selectedIds.length" @click="handleConfirm">确认计划</el-button>
              <el-button v-perm="'plan:order:release'" type="primary" :disabled="!selectedIds.length" @click="handleRelease('pr')">
                投放（生产订单 / 合并采购申请）
              </el-button>
              <el-button v-perm="'plan:order:release'" type="warning" :disabled="!selectedIds.length" @click="handleRelease('rfq')">
                外购投放询价(RFQ)
              </el-button>
              <el-button v-perm="'plan:order:edit'" type="danger" plain :disabled="!selectedIds.length" @click="handleCancel">取消</el-button>
            </div>
          </div>

          <el-table :data="orders" v-loading="loading" border stripe @selection-change="onSelectChange">
            <el-table-column type="selection" width="48" />
            <el-table-column prop="billNo" label="计划单号" width="160" />
            <el-table-column prop="supplyType" label="类型" width="85">
              <template #default="{ row }">
                <el-tag :type="row.supplyType === 'make' ? 'warning' : 'success'" size="small">
                  {{ row.supplyType === 'make' ? '自制' : '外购' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="物料" min-width="190">
              <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
            </el-table-column>
            <el-table-column prop="qty" label="计划量" width="100" align="right" />
            <el-table-column label="开工/下单日" width="115">
              <template #default="{ row }">{{ (row.planStartDate || '').slice(0, 10) }}</template>
            </el-table-column>
            <el-table-column label="需求/完工日" width="115">
              <template #default="{ row }">{{ (row.planEndDate || '').slice(0, 10) }}</template>
            </el-table-column>
            <el-table-column prop="planTrackNo" label="MTO跟踪号" width="145" />
            <el-table-column prop="status" label="状态" width="95">
              <template #default="{ row }">
                <el-tag :type="statusTag(row.status)" size="small">{{ statusLabel(row.status) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="targetBillNo" label="已投放单据" width="160" />
          </el-table>
        </el-tab-pane>

        <!-- 页签 2：计划采购成本视图（未税与含税三套预算 + 供应商切换实时跳动） -->
        <el-tab-pane label="计划采购成本分析（未税/含税）" name="cost">
          <div v-loading="costLoading" class="space-y-4">
            <div class="flex items-center justify-between">
              <div class="text-sm text-gray-500">
                基于当前未投放外购计划订单，一次性拉取货比三家候选供应商报价，支持切换供应商实时测算未税与含税采购成本。
              </div>
              <el-button type="primary" size="small" @click="loadCost">刷新测算</el-button>
            </div>

            <!-- 三套预算汇总卡片 + 当前自选供应商动态汇总 -->
            <el-row :gutter="12" v-if="costData">
              <el-col :span="6">
                <el-card shadow="hover">
                  <div class="text-xs text-gray-500">最低价预算（未税 / 含税）</div>
                  <div class="text-lg font-bold text-green-600 mt-1">
                    ¥{{ costData.lowestPlan.amount ?? '—' }} / ¥{{ costData.lowestPlan.amountWithTax ?? '—' }}
                  </div>
                </el-card>
              </el-col>
              <el-col :span="6">
                <el-card shadow="hover">
                  <div class="text-xs text-gray-500">推荐供应商预算（未税 / 含税）</div>
                  <div class="text-lg font-bold text-blue-600 mt-1">
                    ¥{{ costData.recommendedPlan.amount ?? '—' }} / ¥{{ costData.recommendedPlan.amountWithTax ?? '—' }}
                  </div>
                </el-card>
              </el-col>
              <el-col :span="6">
                <el-card shadow="hover">
                  <div class="text-xs text-gray-500">参考/历史均价预算（未税 / 含税）</div>
                  <div class="text-lg font-bold text-gray-700 mt-1">
                    ¥{{ costData.referencePlan.amount ?? '—' }} / ¥{{ costData.referencePlan.amountWithTax ?? '—' }}
                  </div>
                </el-card>
              </el-col>
              <el-col :span="6">
                <el-card shadow="hover" class="border-blue-400">
                  <div class="text-xs text-blue-600 font-semibold">当前选定方案（动态汇总）</div>
                  <div class="text-lg font-bold text-orange-600 mt-1">
                    ¥{{ dynamicTotals.excl }} / ¥{{ dynamicTotals.incl }}
                  </div>
                </el-card>
              </el-col>
            </el-row>

            <el-table :data="costData?.items || []" border stripe size="small">
              <el-table-column label="物料" min-width="170">
                <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
              </el-table-column>
              <el-table-column prop="spec" label="规格" width="110" />
              <el-table-column prop="qty" label="净采购量" width="95" align="right" />
              <el-table-column label="候选供应商（切换实时重算）" min-width="250">
                <template #default="{ row }">
                  <el-select
                    v-if="row.candidates?.length"
                    v-model="selectedSupplierByItem[row.itemId]"
                    size="small"
                    style="width: 100%"
                  >
                    <el-option
                      v-for="c in row.candidates"
                      :key="c.supplierId"
                      :label="`${c.supplierName} [${c.grade || '-'}级] 含税¥${c.priceWithTax ?? '—'} (${c.leadTimeDays}天)`"
                      :value="c.supplierId"
                    />
                  </el-select>
                  <span v-else class="text-gray-400">暂无有效报价（按参考价）</span>
                </template>
              </el-table-column>
              <el-table-column label="未税单价" width="95" align="right">
                <template #default="{ row }">{{ activeCand(row)?.price ?? row.refPurPrice ?? '—' }}</template>
              </el-table-column>
              <el-table-column label="税率%" width="75" align="right">
                <template #default="{ row }">{{ activeCand(row)?.taxRate ?? '13' }}</template>
              </el-table-column>
              <el-table-column label="含税单价" width="95" align="right">
                <template #default="{ row }">{{ activeCand(row)?.priceWithTax ?? '—' }}</template>
              </el-table-column>
              <el-table-column label="未税小计" width="105" align="right">
                <template #default="{ row }">{{ activeCand(row)?.amount ?? row.refAmount ?? '—' }}</template>
              </el-table-column>
              <el-table-column label="含税小计" width="105" align="right">
                <template #default="{ row }">
                  <span class="font-semibold">{{ activeCand(row)?.amountWithTax ?? row.refAmountWithTax ?? '—' }}</span>
                </template>
              </el-table-column>
            </el-table>
          </div>
        </el-tab-pane>
      </el-tabs>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import {
  analyzePlanCost,
  cancelPlanOrders,
  confirmPlanOrders,
  listPlanOrders,
  releasePlanOrders,
  type CostAnalysisResp,
  type ItemPriceCandidates,
  type PlanOrderView,
} from '../../api'

const activeTab = ref('orders')
const loading = ref(false)
const orders = ref<PlanOrderView[]>([])
const selectedIds = ref<string[]>([])
const query = reactive({ supplyType: '', status: '', planTrackNo: '', page: 1, pageSize: 50 })

const costLoading = ref(false)
const costData = ref<CostAnalysisResp | null>(null)
const selectedSupplierByItem = reactive<Record<string, string>>({})

const statusLabel = (s: string) =>
  ({ suggested: '建议', confirmed: '已确认', released: '已投放', cancelled: '已取消' }[s] || s)

const statusTag = (s: string) =>
  ({ suggested: 'info', confirmed: 'primary', released: 'success', cancelled: 'danger' }[s] || 'info') as any

const onSelectChange = (rows: PlanOrderView[]) => {
  selectedIds.value = rows.map((r) => r.id)
}

const loadOrders = async () => {
  loading.value = true
  try {
    const res = await listPlanOrders(query)
    orders.value = res.list || []
  } finally {
    loading.value = false
  }
}

const loadCost = async () => {
  costLoading.value = true
  try {
    const res = await analyzePlanCost({ planOrderIds: selectedIds.value.length ? selectedIds.value : undefined })
    costData.value = res
    for (const item of res.items || []) {
      if (item.candidates?.length && !selectedSupplierByItem[item.itemId]) {
        const idx = item.recommendIdx >= 0 ? item.recommendIdx : 0
        selectedSupplierByItem[item.itemId] = item.candidates[idx].supplierId
      }
    }
  } finally {
    costLoading.value = false
  }
}

const onTabChange = (name: string | number) => {
  if (name === 'cost') loadCost()
}

const activeCand = (item: ItemPriceCandidates) => {
  const sid = selectedSupplierByItem[item.itemId]
  return item.candidates?.find((c) => c.supplierId === sid)
}

const dynamicTotals = computed(() => {
  let excl = 0
  let incl = 0
  for (const item of costData.value?.items || []) {
    const c = activeCand(item)
    excl += Number(c?.amount ?? item.refAmount ?? 0)
    incl += Number(c?.amountWithTax ?? item.refAmountWithTax ?? 0)
  }
  return { excl: excl.toFixed(2), incl: incl.toFixed(2) }
})

const handleConfirm = async () => {
  const res = await confirmPlanOrders(selectedIds.value)
  ElMessage.success(`已确认 ${res.confirmed} 条计划订单`)
  await loadOrders()
}

const handleCancel = async () => {
  const res = await cancelPlanOrders(selectedIds.value)
  ElMessage.success(`已取消 ${res.cancelled} 条计划订单`)
  await loadOrders()
}

const handleRelease = async (buyTarget: 'pr' | 'rfq') => {
  const res = await releasePlanOrders({
    orderIds: selectedIds.value,
    buyTarget,
    mergeBuy: true,
    supplierOverrides: { ...selectedSupplierByItem },
  })
  ElMessage.success(`投放成功，生成 ${res.length} 张单据`)
  await loadOrders()
}

onMounted(loadOrders)
</script>
