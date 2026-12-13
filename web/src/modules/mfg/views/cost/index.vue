<template>
  <div class="p-4 space-y-4">
    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
        <div class="flex items-center gap-2">
          <el-input v-model="query.orderBillNo" placeholder="生产单号" clearable style="width: 200px" @keyup.enter="load" />
          <el-button type="primary" @click="load">查询</el-button>
        </div>
        <div class="text-xs text-gray-500">工单结案时自动汇总实际领料 − 退料 + 实际人工/制费，与分批已入库金额比对生成尾差供财务结转。</div>
      </div>

      <el-table :data="list" v-loading="loading" border stripe>
        <el-table-column prop="orderBillNo" label="生产单号" width="155" />
        <el-table-column label="产成品" min-width="160">
          <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column label="完工/计划" width="105" align="right">
          <template #default="{ row }">{{ row.completedQty }} / {{ row.planQty }}</template>
        </el-table-column>
        <el-table-column prop="estTotalCost" label="预估总成本" width="110" align="right" />
        <el-table-column prop="actualMaterialCost" label="实际材料" width="100" align="right" />
        <el-table-column prop="actualLaborCost" label="实际人工" width="100" align="right" />
        <el-table-column prop="actualOverheadCost" label="实际制费" width="100" align="right" />
        <el-table-column prop="actualTotalCost" label="实际总成本" width="110" align="right" />
        <el-table-column prop="receiptCostAmount" label="已入库成本" width="110" align="right" />
        <el-table-column prop="varianceAmount" label="结案尾差" width="105" align="right">
          <template #default="{ row }">
            <span :class="Number(row.varianceAmount || 0) !== 0 ? 'text-orange-600 font-semibold' : 'text-green-600'">
              {{ row.varianceAmount ?? '—' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="materialVariance" label="料耗差异" width="95" align="right" />
        <el-table-column label="结案时间" width="165">
          <template #default="{ row }">{{ (row.closedAt || '').replace('T', ' ').slice(0, 19) }}</template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { listMfgCostVariances, type MfgCostVarianceView } from '../../api'

const loading = ref(false)
const list = ref<MfgCostVarianceView[]>([])
const query = reactive({ orderBillNo: '', page: 1, pageSize: 20 })

const load = async () => {
  loading.value = true
  try {
    const res = await listMfgCostVariances(query)
    list.value = res.list || []
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>
