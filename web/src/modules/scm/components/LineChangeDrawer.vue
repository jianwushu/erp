<script setup lang="ts">
/**
 * 采购 / 销售单据行级变更历史抽屉（合并自 pur 与 sal 公共逻辑）。
 * 根据 srcType 自动路由至采购或销售变更记录接口及对应价格脱敏权限。
 */
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatDateTime, useFieldPerm } from '@/erp-kit'
import { formatPrice, formatQty, listLineChanges as listPurLineChanges } from '@/modules/scm/pur/api'
import { listLineChanges as listSalLineChanges } from '@/modules/scm/sal/api'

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

const { t } = useI18n()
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
      return t('scm.lineChange.descPurRequisition')
    case 'pur_price_list':
      return t('scm.lineChange.descPurPriceList')
    case 'sal_order':
      return t('scm.lineChange.descSalOrder')
    default:
      return t('scm.lineChange.descPurOrder')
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

function typeLabel(changeType: string): string {
  if (changeType === 'add') return t('scm.lineChange.typeAdd')
  if (changeType === 'cancel') {
    return isPriceList.value ? t('scm.lineChange.typeDisable') : t('scm.lineChange.typeCancel')
  }
  return t('scm.lineChange.typeModify')
}

function typeTag(changeType: string): 'success' | 'danger' | 'warning' {
  if (changeType === 'add') return 'success'
  if (changeType === 'cancel') return 'danger'
  return 'warning'
}

function closedLabel(closed: boolean): string {
  if (isPriceList.value) {
    return closed ? t('scm.lineChange.statusDisabled') : t('scm.lineChange.statusActive')
  }
  return closed ? t('scm.lineChange.statusClosed') : t('scm.lineChange.statusNormal')
}
</script>

<template>
  <el-drawer
    v-model="visible"
    :title="`${t('scm.lineChange.title')}${itemLabel ? ' - ' + itemLabel : ''}`"
    size="76%"
    destroy-on-close
  >
    <div v-loading="loading" class="space-y-3">
      <el-text type="info" size="small">{{ descText }}</el-text>

      <div v-if="rows.length" class="overflow-hidden rounded-[10px] border border-slate-200">
        <el-table :data="rows" class="erp-bill-table" size="small" style="width: 100%">
          <el-table-column prop="changeBillNo" :label="t('scm.lineChange.colChangeBillNo')" width="160">
            <template #default="{ row }">
              <span class="font-mono text-xs">{{ row.changeBillNo }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('scm.lineChange.colChangeSeq')" width="75" align="center">
            <template #default="{ row }">{{ t('scm.lineChange.seqText', { seq: row.changeSeq }) }}</template>
          </el-table-column>
          <el-table-column :label="t('scm.lineChange.colChangeType')" width="75" align="center">
            <template #default="{ row }">
              <el-tag :type="typeTag(row.changeType)" size="small">{{ typeLabel(row.changeType) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="changeReason" :label="t('scm.lineChange.colChangeReason')" min-width="150" show-overflow-tooltip />
          <el-table-column :label="t('scm.lineChange.colApprovedAt')" width="155">
            <template #default="{ row }">
              <span class="erp-num">{{ formatDateTime(row.approvedAt) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="isPriceList" :label="t('scm.lineChange.colMinQty')" width="95" align="right">
            <template #default="{ row }">
              <span class="erp-num">{{ formatQty(row.minQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="!isPriceList" :label="t('scm.lineChange.colQtyChange')" width="135" align="right">
            <template #default="{ row }">
              <span class="erp-num">{{ formatQty(row.oldQty) }} → {{ formatQty(row.newQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="!isPriceList" :label="t('scm.lineChange.colExecutedQty')" width="95" align="right">
            <template #default="{ row }">
              <span class="erp-num">{{ formatQty(row.executedQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPrice" :label="t('scm.lineChange.colPriceChange')" width="150" align="right">
            <template #default="{ row }">
              <span class="erp-num">{{ formatPrice(row.oldPrice) }} → {{ formatPrice(row.newPrice) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPrice" :label="t('scm.lineChange.colPriceWithTaxChange')" width="150" align="right">
            <template #default="{ row }">
              <span class="erp-num">
                {{ formatPrice(row.oldPriceWithTax) }} → {{ formatPrice(row.newPriceWithTax) }}
              </span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPrice" :label="t('scm.lineChange.colTaxRateChange')" width="105" align="right">
            <template #default="{ row }">
              <span class="erp-num">{{ row.oldTaxRate }}% → {{ row.newTaxRate }}%</span>
            </template>
          </el-table-column>
          <el-table-column v-if="isPriceList" :label="t('scm.lineChange.colLeadTimeChange')" width="120" align="center">
            <template #default="{ row }">
              <span class="erp-num">{{ row.oldLeadTimeDays ?? 0 }} → {{ row.newLeadTimeDays ?? 0 }}</span>
            </template>
          </el-table-column>
          <el-table-column v-else :label="t('scm.lineChange.colExpectedDateChange')" width="175" align="center">
            <template #default="{ row }">
              <span class="erp-num">{{ row.oldExpectedDate || '—' }} → {{ row.newExpectedDate || '—' }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('scm.lineChange.colStatusChange')" width="125" align="center">
            <template #default="{ row }">
              {{ closedLabel(row.oldClosed) }} → {{ closedLabel(row.newClosed) }}
            </template>
          </el-table-column>
          <el-table-column prop="remark" :label="t('scm.lineChange.colRemark')" min-width="110" show-overflow-tooltip />
        </el-table>
      </div>

      <el-empty v-if="!loading && !rows.length" :description="t('scm.lineChange.empty')" :image-size="60" />
    </div>
  </el-drawer>
</template>
