<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useFieldPerm } from '@/erp-kit'
import { formatDateTime, formatPrice, formatQty, listLineChanges, type PurLineChange } from '../api'

const props = defineProps<{
  modelValue: boolean
  /** pur_order 采购订单行 / pur_requisition 采购申请行 / pur_price_list 采购价目表行 */
  srcType: 'pur_order' | 'pur_requisition' | 'pur_price_list'
  srcLineId: string
  itemLabel?: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
}>()

const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const rows = ref<PurLineChange[]>([])

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const isPriceList = computed(() => props.srcType === 'pur_price_list')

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
  if (t === 'cancel') return isPriceList.value ? '停用' : '取消'
  return '变更'
}

function typeTag(t: string): 'success' | 'danger' | 'warning' {
  if (t === 'add') return 'success'
  if (t === 'cancel') return 'danger'
  return 'warning'
}

function closedLabel(closed: boolean): string {
  if (isPriceList.value) return closed ? '已停用' : '生效中'
  return closed ? '终止' : '正常'
}
</script>

<template>
  <el-drawer v-model="visible" :title="`变更明细${itemLabel ? ' - ' + itemLabel : ''}`" size="76%" destroy-on-close>
    <div v-loading="loading" class="space-y-3">
      <el-text type="info" size="small">
        {{
          srcType === 'pur_requisition'
            ? '采购申请行由关联采购订单的变更单反写，以下为该申请行关联订单行的变更历史。'
            : srcType === 'pur_price_list'
              ? '以下为该价目表物料分录经历的全部已审核价目变更明细（按变更次序倒序）。'
              : '以下为该采购订单行经历的全部已审核变更单明细（按变更次序倒序）。'
        }}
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
        <el-table-column v-if="isPriceList" label="起订量" width="95" align="right">
          <template #default="{ row }">{{ formatQty(row.minQty) }}</template>
        </el-table-column>
        <el-table-column v-if="!isPriceList" label="数量变化" width="135" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatQty(row.oldQty) }} → {{ formatQty(row.newQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!isPriceList" label="已执行量" width="95" align="right">
          <template #default="{ row }">{{ formatQty(row.executedQty) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="未税单价变化" width="150" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatPrice(row.oldPrice) }} → {{ formatPrice(row.newPrice) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="含税单价变化" width="150" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">
              {{ formatPrice(row.oldPriceWithTax) }} → {{ formatPrice(row.newPriceWithTax) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="税率变化" width="105" align="right">
          <template #default="{ row }">{{ row.oldTaxRate }}% → {{ row.newTaxRate }}%</template>
        </el-table-column>
        <el-table-column v-if="isPriceList" label="交期变化(天)" width="120" align="center">
          <template #default="{ row }">
            {{ row.oldLeadTimeDays ?? 0 }} → {{ row.newLeadTimeDays ?? 0 }}
          </template>
        </el-table-column>
        <el-table-column v-else label="交期变化" width="175" align="center">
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
