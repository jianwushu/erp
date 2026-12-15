<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { formatDateTime, useFieldPerm } from '@/erp-kit'
import { formatPrice, formatQty, listLineChanges, type SalLineChange } from '../api'

const props = defineProps<{
  modelValue: boolean
  /** sal_order 销售订单行 */
  srcType: 'sal_order'
  srcLineId: string
  itemLabel?: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
}>()

const { canViewSalPrice } = useFieldPerm()

const loading = ref(false)
const rows = ref<SalLineChange[]>([])

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

async function load() {
  if (!props.srcLineId) {
    rows.value = []
    return
  }
  loading.value = true
  try {
    const res = await listLineChanges(props.srcType, props.srcLineId)
    rows.value = res.list || []
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.modelValue, props.srcType, props.srcLineId],
  ([open]) => {
    if (open) load()
  },
  { immediate: true },
)

function typeLabel(t: string): string {
  if (t === 'add') return '新增'
  if (t === 'cancel') return '取消'
  return '变更'
}

function typeTag(t: string): 'success' | 'danger' | 'warning' {
  if (t === 'add') return 'success'
  if (t === 'cancel') return 'danger'
  return 'warning'
}

function closedLabel(closed: boolean): string {
  return closed ? '终止' : '正常'
}
</script>

<template>
  <el-drawer v-model="visible" :title="`变更明细${itemLabel ? ' - ' + itemLabel : ''}`" size="76%" destroy-on-close>
    <div v-loading="loading" class="space-y-3">
      <el-text type="info" size="small">
        以下为该销售订单行经历的全部已审核变更单明细（按变更次序倒序）。
      </el-text>

      <el-table :data="rows" border stripe size="small">
        <el-table-column prop="changeBillNo" label="变更单号" width="160" />
        <el-table-column label="次序" width="75" align="center">
          <template #default="{ row }">第 {{ row.changeSeq }} 次</template>
        </el-table-column>
        <el-table-column label="类型" width="75" align="center">
          <template #default="{ row }">
            <el-tag :type="typeTag(row.changeType)" size="small">{{ typeLabel(row.changeType) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="changeReason" label="变更原因" min-width="150" show-overflow-tooltip />
        <el-table-column label="审核时间" width="155">
          <template #default="{ row }">{{ formatDateTime(row.approvedAt) }}</template>
        </el-table-column>
        <el-table-column label="数量变化" width="135" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatQty(row.oldQty) }} → {{ formatQty(row.newQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="已执行量" width="95" align="right">
          <template #default="{ row }">{{ formatQty(row.executedQty) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" label="未税单价变化" width="150" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatPrice(row.oldPrice) }} → {{ formatPrice(row.newPrice) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" label="含税单价变化" width="150" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">
              {{ formatPrice(row.oldPriceWithTax) }} → {{ formatPrice(row.newPriceWithTax) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="税率变化" width="105" align="right">
          <template #default="{ row }">{{ row.oldTaxRate }}% → {{ row.newTaxRate }}%</template>
        </el-table-column>
        <el-table-column label="交期变化" width="175" align="center">
          <template #default="{ row }">
            {{ row.oldExpectedDate || '-' }} → {{ row.newExpectedDate || '-' }}
          </template>
        </el-table-column>
        <el-table-column label="状态变化" width="125" align="center">
          <template #default="{ row }">
            {{ closedLabel(row.oldClosed) }} → {{ closedLabel(row.newClosed) }}
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="110" show-overflow-tooltip />
      </el-table>

      <el-empty v-if="!loading && !rows.length" description="暂无变更明细" />
    </div>
  </el-drawer>
</template>
