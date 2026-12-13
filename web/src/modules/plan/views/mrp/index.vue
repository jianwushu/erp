<template>
  <div class="p-4 space-y-4">
    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
        <div class="font-semibold text-base">MRP 供需平衡运算引擎（低层码 LLC · MTO/MTS 隔离）</div>
        <div class="flex flex-wrap items-center gap-2">
          <el-checkbox v-model="mrpOpts.includeExpectedIn">纳入在途 PO / 在制 MO</el-checkbox>
          <el-checkbox v-model="mrpOpts.includeSafetyStock">考虑安全库存补足</el-checkbox>
          <el-button v-perm="'plan:mrp:run'" type="primary" :loading="running" @click="handleRunMrp">
            执行全量 MRP 运算
          </el-button>
          <el-button v-perm="'plan:quick:run'" type="success" @click="quickVisible = true">
            销售一键下达生产向导
          </el-button>
        </div>
      </div>

      <el-table :data="runs" v-loading="loading" border stripe>
        <el-table-column prop="runNo" label="运算批次号" width="170" />
        <el-table-column prop="runMode" label="模式" width="90">
          <template #default="{ row }">
            <el-tag :type="row.runMode === 'mto' ? 'warning' : 'primary'" size="small">{{ row.runMode.toUpperCase() }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="scopeDesc" label="运算范围" min-width="220" />
        <el-table-column prop="demandCount" label="需求数" width="85" align="right" />
        <el-table-column prop="makeCount" label="建议生产" width="95" align="right" />
        <el-table-column prop="buyCount" label="建议采购" width="95" align="right" />
        <el-table-column prop="durationMs" label="耗时(ms)" width="95" align="right" />
        <el-table-column prop="startedAt" label="运算时间" width="170">
          <template #default="{ row }">{{ (row.startedAt || '').replace('T', ' ').slice(0, 19) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="120" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openDetail(row.id)">算账溯源</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-drawer v-model="detailVisible" title="MRP 供需平衡算账明细与来源溯源" size="82%">
      <div v-if="detail" class="space-y-4">
        <el-descriptions :column="4" border size="small">
          <el-descriptions-item label="批次号">{{ detail.run.runNo }}</el-descriptions-item>
          <el-descriptions-item label="模式">{{ detail.run.runMode.toUpperCase() }}</el-descriptions-item>
          <el-descriptions-item label="建议生产 / 采购">{{ detail.run.makeCount }} / {{ detail.run.buyCount }}</el-descriptions-item>
          <el-descriptions-item label="耗时">{{ detail.run.durationMs }} ms</el-descriptions-item>
        </el-descriptions>

        <el-table :data="detail.details" border stripe size="small">
          <el-table-column prop="llc" label="低层码" width="75" align="center" />
          <el-table-column label="物料" min-width="180">
            <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
          </el-table-column>
          <el-table-column prop="supplyType" label="补货方式" width="90">
            <template #default="{ row }">
              <el-tag :type="row.supplyType === 'make' ? 'warning' : 'success'" size="small">
                {{ row.supplyType === 'make' ? '自制' : '外购' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="planTrackNo" label="跟踪号" width="130" />
          <el-table-column prop="grossQty" label="毛需求" width="90" align="right" />
          <el-table-column prop="availStockQty" label="抵扣现货" width="90" align="right" />
          <el-table-column prop="expectedInQty" label="抵扣在途" width="90" align="right" />
          <el-table-column prop="netQty" label="净需求" width="90" align="right" />
          <el-table-column prop="plannedQty" label="计划批量" width="95" align="right">
            <template #default="{ row }"><span class="font-semibold text-blue-600">{{ row.plannedQty }}</span></template>
          </el-table-column>
          <el-table-column label="来源溯源" min-width="200">
            <template #default="{ row }">
              <el-tag v-for="(s, idx) in row.sourceDemands || []" :key="idx" size="small" class="mr-1 mb-1">
                {{ s.sourceBillNo || s.demandNo }} ({{ s.qty }})
              </el-tag>
            </template>
          </el-table-column>
        </el-table>
      </div>
    </el-drawer>

    <el-dialog v-model="quickVisible" title="销售一键下达生产向导" width="560px">
      <el-form :model="quickForm" label-width="120px">
        <el-form-item label="来源单据类型">
          <el-select v-model="quickForm.sourceType" style="width: 100%">
            <el-option label="销售订单 (sal_order)" value="sal_order" />
            <el-option label="销售计划 (sal_forecast)" value="sal_forecast" />
            <el-option label="商机预测 (sal_opportunity)" value="sal_opportunity" />
          </el-select>
        </el-form-item>
        <el-form-item label="来源单据 ID" required>
          <el-input v-model="quickForm.sourceId" placeholder="输入销售单据 UUID" />
        </el-form-item>
        <el-form-item label="计划策略">
          <el-radio-group v-model="quickForm.planStrategy">
            <el-radio value="mto">按单生产 (MTO 专属跟踪号)</el-radio>
            <el-radio value="mts">按库存生产 (MTS)</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="缺料联动">
          <el-checkbox v-model="quickForm.autoCreateShortPr">同时投放缺料采购申请草稿</el-checkbox>
          <el-checkbox v-model="quickForm.autoAuditMo">自动审核并下达生产订单</el-checkbox>
        </el-form-item>
      </el-form>
      <el-alert v-if="quickPreview" type="info" :closable="false" class="mt-2">
        预览：跟踪号 {{ quickPreview.planTrackNo }} | 计划自制 {{ quickPreview.makePlanCount }} 项 / 外购 {{ quickPreview.buyPlanCount }} 项 |
        预计采购未税 {{ quickPreview.estPurExclTax ?? '—' }} / 含税 {{ quickPreview.estPurInclTax ?? '—' }}
      </el-alert>
      <template #footer>
        <el-button @click="quickVisible = false">关闭</el-button>
        <el-button :loading="quickLoading" @click="handleQuick(true)">预览测算</el-button>
        <el-button type="primary" :loading="quickLoading" @click="handleQuick(false)">确认一键下达</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import {
  getMrpRun,
  listMrpRuns,
  quickPlanFromSales,
  runMrp,
  type MrpRunDetailResp,
  type PlanMrpRun,
  type QuickPlanFromSalesResp,
} from '../../api'

const loading = ref(false)
const running = ref(false)
const runs = ref<PlanMrpRun[]>([])
const mrpOpts = reactive({ includeExpectedIn: true, includeSafetyStock: false })

const detailVisible = ref(false)
const detail = ref<MrpRunDetailResp | null>(null)

const quickVisible = ref(false)
const quickLoading = ref(false)
const quickPreview = ref<QuickPlanFromSalesResp | null>(null)
const quickForm = reactive({
  sourceType: 'sal_order',
  sourceId: '',
  planStrategy: 'mto',
  autoCreateShortPr: true,
  autoAuditMo: false,
})

const load = async () => {
  loading.value = true
  try {
    const res = await listMrpRuns({ page: 1, pageSize: 30 })
    runs.value = res.list || []
  } finally {
    loading.value = false
  }
}

const handleRunMrp = async () => {
  running.value = true
  try {
    const res = await runMrp({
      runMode: 'mts',
      includeExpectedIn: mrpOpts.includeExpectedIn,
      includeSafetyStock: mrpOpts.includeSafetyStock,
    })
    ElMessage.success(`MRP 运算完成：生成 ${res.run.makeCount} 条生产计划、${res.run.buyCount} 条采购计划`)
    detail.value = res
    detailVisible.value = true
    await load()
  } finally {
    running.value = false
  }
}

const openDetail = async (id: string) => {
  detail.value = await getMrpRun(id)
  detailVisible.value = true
}

const handleQuick = async (dryRun: boolean) => {
  if (!quickForm.sourceId) return ElMessage.warning('请输入来源销售单据 ID')
  quickLoading.value = true
  try {
    const res = await quickPlanFromSales({ ...quickForm, dryRun })
    quickPreview.value = res
    if (!dryRun) {
      ElMessage.success(`已一键下达，生成 ${res.generatedOrders?.length || 0} 张执行单据`)
      quickVisible.value = false
      await load()
    }
  } finally {
    quickLoading.value = false
  }
}

onMounted(load)
</script>
