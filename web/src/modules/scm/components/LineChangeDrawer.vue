<script setup lang="ts">
/**
 * 采购 / 销售单据行级变更历史抽屉（合并自 pur 与 sal 公共逻辑）。
 * 根据 srcType 自动路由至采购或销售变更记录接口及对应价格脱敏权限。
 */
import { computed, ref, watch } from 'vue'
import { formatDateTime, useFieldPerm } from '@/erp-kit'
import { formatPrice, formatQty, listLineChanges as listPurLineChanges } from '../pur/api'
import { listLineChanges as listSalLineChanges } from '../sal/api'

export type LineChangeSrcType = 'pur_order' | 'pur_requisition' | 'pur_price_list' | 'sal_order'

interface LineChangeRow {
  changeBillNo: string
  changeSeq: number
  changeType: string
  changeReason?: string
  approvedAt?: string | null
  minQty?: string
  oldQty?: string
  newQty?: string
  executedQty?: string
  oldPrice?: string
  newPrice?: string
  oldPriceWithTax?: string
  newPriceWithTax?: string
  oldTaxRate?: string
  newTaxRate?: string
  oldLeadTimeDays?: number
  newLeadTimeDays?: number
  oldExpectedDate?: string | null
  newExpectedDate?: string | null
  oldClosed: boolean
  newClosed: boolean
  remark?: string
}

const props = defineProps<{
  modelValue: boolean
  srcType: LineChangeSrcType
  srcLineId: string
  itemLabel?: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
}>()

const { canViewPurPrice, canViewSalPrice } = useFieldPerm()

const loading = ref(false)
const rows = ref<LineChangeRow[]>([])

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const isSales = computed(() => props.srcType === 'sal_order')
const isPriceList = computed(() => props.srcType === 'pur_price_list')
const canViewPrice = computed(() => (isSales.value ? canViewSalPrice.value : canViewPurPrice.value))

const descText = computed(() => {
  switch (props.srcType) {
    case 'pur_requisition':
      return '采购申请行由关联采购订单的变更单反写，以下为该申请行关联订单行的变更历史。'
    case 'pur_price_list':
      return '以下为该价目表物料分录经历的全部已审核价目变更明细（按变更次序倒序）。'
    case 'sal_order':
      return '以下为该销售订单行经历的全部已审核变更单明细（按变更次序倒序）。'
    default:
      return '以下为该采购订单行经历的全部已审核变更单明细（按变更次序倒序）。'
  }
})

async function load() {
  if (!props.srcLineId) {
    rows.value = []
    return
  }
  loading.value = true
  try {
    const res = isSales.value
      ? await listSalLineChanges('sal_order', props.srcLineId)
      : await listPurLineChanges(props.srcType as 'pur_order' | 'pur_requisition' | 'pur_price_list', props.srcLineId)
    rows.value = (res.list || []) as LineChangeRow[]
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.modelValue, props.srcType, props.srcLineId],
  ([open]) => {
    if (open) void load()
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
      <el-text type="info" size="small">{{ descText }}</el-text>

      <div v-if="rows.length" class="overflow-hidden rounded-[10px] border border-slate-200">
        <el-table :data="rows" class="erp-bill-table" size="small" style="width: 100%">
          <el-table-column prop="changeBillNo" label="变更单号" width="160">
            <template #default="{ row }">
              <span class="font-mono text-xs">{{ row.changeBillNo }}</span>
            </template>
          </el-table-column>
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
            <template #default="{ row }">
              <span class="erp-num">{{ formatDateTime(row.approvedAt) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="isPriceList" label="起订量" width="95" align="right">
            <template #default="{ row }">
              <span class="erp-num">{{ formatQty(row.minQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="!isPriceList" label="数量变化" width="135" align="right">
            <template #default="{ row }">
              <span class="erp-num">{{ formatQty(row.oldQty) }} → {{ formatQty(row.newQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="!isPriceList" label="已执行量" width="95" align="right">
            <template #default="{ row }">
              <span class="erp-num">{{ formatQty(row.executedQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPrice" label="未税单价变化" width="150" align="right">
            <template #default="{ row }">
              <span class="erp-num">{{ formatPrice(row.oldPrice) }} → {{ formatPrice(row.newPrice) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPrice" label="含税单价变化" width="150" align="right">
            <template #default="{ row }">
              <span class="erp-num">
                {{ formatPrice(row.oldPriceWithTax) }} → {{ formatPrice(row.newPriceWithTax) }}
              </span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPrice" label="税率变化" width="105" align="right">
            <template #default="{ row }">
              <span class="erp-num">{{ row.oldTaxRate }}% → {{ row.newTaxRate }}%</span>
            </template>
          </el-table-column>
          <el-table-column v-if="isPriceList" label="交期变化(天)" width="120" align="center">
            <template #default="{ row }">
              <span class="erp-num">{{ row.oldLeadTimeDays ?? 0 }} → {{ row.newLeadTimeDays ?? 0 }}</span>
            </template>
          </el-table-column>
          <el-table-column v-else label="交期变化" width="175" align="center">
            <template #default="{ row }">
              <span class="erp-num">{{ row.oldExpectedDate || '—' }} → {{ row.newExpectedDate || '—' }}</span>
            </template>
          </el-table-column>
          <el-table-column label="状态变化" width="125" align="center">
            <template #default="{ row }">
              {{ closedLabel(row.oldClosed) }} → {{ closedLabel(row.newClosed) }}
            </template>
          </el-table-column>
          <el-table-column prop="remark" label="备注" min-width="110" show-overflow-tooltip />
        </el-table>
      </div>

      <el-empty v-if="!loading && !rows.length" description="暂无变更明细" :image-size="60" />
    </div>
  </el-drawer>
</template>
