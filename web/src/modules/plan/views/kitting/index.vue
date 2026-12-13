<template>
  <div class="p-4 space-y-4">
    <el-card shadow="never">
      <div class="flex items-center justify-between mb-3">
        <div class="font-semibold text-base">齐套分析（Kitting Analysis · 多单优先级共享库存池模拟）</div>
        <div class="flex items-center gap-3">
          <el-checkbox v-model="includeExpectedIn">含预计入库（在途 PO / 在制 MO）</el-checkbox>
          <el-button @click="addTarget">添加待分析成品</el-button>
          <el-button type="primary" :loading="checking" @click="handleCheck">执行齐套分析</el-button>
        </div>
      </div>

      <el-table :data="targets" border size="small">
        <el-table-column label="标签/订单号" width="160">
          <template #default="{ row }"><el-input v-model="row.label" size="small" placeholder="可选标签" /></template>
        </el-table-column>
        <el-table-column label="成品物料" min-width="240">
          <template #default="{ row }">
            <el-select v-model="row.itemId" filterable size="small" style="width: 100%" placeholder="选择成品">
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} - ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="计划套数" width="140">
          <template #default="{ row }"><el-input-number v-model="row.planQty" size="small" :min="1" style="width: 115px" /></template>
        </el-table-column>
        <el-table-column label="优先级(1最高)" width="130">
          <template #default="{ row }"><el-input-number v-model="row.priority" size="small" :min="1" :max="9" style="width: 100px" /></template>
        </el-table-column>
        <el-table-column label="操作" width="80" align="center">
          <template #default="{ $index }">
            <el-button link type="danger" size="small" @click="targets.splice($index, 1)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card v-if="result" shadow="never">
      <template #header>
        <div class="flex items-center justify-between">
          <span>逐单齐套结果</span>
          <div class="flex items-center gap-3">
            <span class="text-sm text-gray-600">
              汇总缺料采购预估：未税 <b>¥{{ result.totalShortageExclTax ?? '—' }}</b> / 含税
              <b class="text-orange-600">¥{{ result.totalShortageInclTax ?? '—' }}</b>
            </span>
            <el-button v-if="result.aggregatedShortages?.length" type="primary" size="small" @click="handleToPur('pr')">
              全部缺料一键转采购申请
            </el-button>
            <el-button v-if="result.aggregatedShortages?.length" type="warning" size="small" @click="handleToPur('rfq')">
              一键转询价单
            </el-button>
          </div>
        </div>
      </template>

      <el-table :data="result.results" border stripe size="small" class="mb-4">
        <el-table-column prop="priority" label="优先级" width="75" align="center" />
        <el-table-column prop="label" label="标签" width="140" />
        <el-table-column label="成品" min-width="180">
          <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column prop="planQty" label="计划套数" width="95" align="right" />
        <el-table-column label="齐套率" width="170">
          <template #default="{ row }">
            <el-progress :percentage="Number(row.kittingRate || 0)" :status="Number(row.kittingRate) >= 100 ? 'success' : 'warning'" />
          </template>
        </el-table-column>
        <el-table-column prop="maxBuildableQty" label="最大可开工套数" width="130" align="right">
          <template #default="{ row }"><span class="font-semibold text-blue-600">{{ row.maxBuildableQty }}</span></template>
        </el-table-column>
        <el-table-column label="缺料种数" width="95" align="center">
          <template #default="{ row }">
            <el-tag :type="row.shortages?.length ? 'danger' : 'success'" size="small">{{ row.shortages?.length || 0 }}</el-tag>
          </template>
        </el-table-column>
      </el-table>

      <div class="font-semibold text-sm mb-2">汇总缺料明细</div>
      <el-table :data="result.aggregatedShortages" border stripe size="small">
        <el-table-column label="缺料物料" min-width="180">
          <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column prop="requiredQty" label="总需求" width="95" align="right" />
        <el-table-column prop="availableQty" label="可用现货" width="95" align="right" />
        <el-table-column prop="expectedInQty" label="预计入库" width="95" align="right" />
        <el-table-column prop="shortageQty" label="净缺口" width="95" align="right">
          <template #default="{ row }"><span class="font-semibold text-red-600">{{ row.shortageQty }}</span></template>
        </el-table-column>
        <el-table-column prop="estPurExclTax" label="预估未税花费" width="115" align="right" />
        <el-table-column prop="estPurInclTax" label="预估含税花费" width="115" align="right" />
        <el-table-column prop="leadTimeDays" label="采购提前期(天)" width="115" align="right" />
      </el-table>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { checkKitting, kittingToPur, searchItems, type KittingCheckResp } from '../../api'

const items = ref<any[]>([])
const includeExpectedIn = ref(true)
const checking = ref(false)
const result = ref<KittingCheckResp | null>(null)
const targets = ref<Array<{ label: string; itemId: string; planQty: number; priority: number }>>([
  { label: '批次1', itemId: '', planQty: 10, priority: 1 },
])

const addTarget = () => {
  targets.value.push({ label: `批次${targets.value.length + 1}`, itemId: '', planQty: 10, priority: targets.value.length + 1 })
}

const handleCheck = async () => {
  const valid = targets.value.filter((t) => t.itemId && t.planQty > 0)
  if (!valid.length) return ElMessage.warning('请至少选择一个成品')
  checking.value = true
  try {
    result.value = await checkKitting({
      includeExpectedIn: includeExpectedIn.value,
      targets: valid.map((t) => ({ label: t.label, itemId: t.itemId, planQty: String(t.planQty), priority: t.priority })),
    })
  } finally {
    checking.value = false
  }
}

const handleToPur = async (target: 'pr' | 'rfq') => {
  if (!result.value?.aggregatedShortages?.length) return
  const res = await kittingToPur({
    target,
    lines: result.value.aggregatedShortages.map((s) => ({
      itemId: s.childItemId,
      unitId: s.unitId,
      qty: s.shortageQty,
    })),
    remark: '齐套分析汇总缺料一键转采购',
  })
  ElMessage.success(`已生成 ${target === 'rfq' ? '询价单' : '采购申请单'}：${res.billNo}`)
}

onMounted(async () => {
  const res = await searchItems('')
  items.value = res.list || []
})
</script>
