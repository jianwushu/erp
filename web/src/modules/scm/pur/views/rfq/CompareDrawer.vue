<script setup lang="ts">
/**
 * 采购询价单比价定标抽屉（供询价列表页与详情页复用）。
 */
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { useFieldPerm, type StatusTagType } from '@/erp-kit'
import {
  RFQ_STATUS_OPTIONS,
  awardRFQ,
  formatDateTime,
  formatPrice,
  formatQty,
  getRFQCompareMatrix,
  metaOf,
  pushRFQToOrder,
  pushRFQToPriceList,
  type RFQCompareMatrix,
} from '@/modules/scm/pur/api'

const props = defineProps<{
  modelValue: boolean
  rfqId: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'open-quote', rfqId: string): void
  (e: 'changed', rfqId: string): void
}>()

const { t } = useI18n()
const { canViewPurPrice } = useFieldPerm()

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const loading = ref(false)
const awarding = ref(false)
const pushing = ref(false)
const compareMatrix = ref<RFQCompareMatrix | null>(null)
const selectedWinners = reactive<Record<string, string>>({})
const selectedWinQtys = reactive<Record<string, string>>({})
const awardReason = ref('')
const pushPriceMode = ref<'new' | 'change'>('new')

const isAwardPending = computed(() => compareMatrix.value?.awardStatus === 'pending')
const isAwardRejected = computed(() => compareMatrix.value?.awardStatus === 'rejected')
const isCompareLocked = computed(() =>
  Boolean(
    compareMatrix.value &&
      (compareMatrix.value.rfqStatus === 'awarded' || compareMatrix.value.awardStatus === 'pending' || compareMatrix.value.closed),
  ),
)

function rfqStatusMeta(row: { closed?: boolean; rfqStatus?: string; awardStatus?: string }): {
  label: string
  tagType: StatusTagType
} {
  if (row.closed) {
    return row.rfqStatus === 'awarded'
      ? { label: t('pur.compare.statusFinished'), tagType: 'success' }
      : { label: t('pur.compare.statusTerminated'), tagType: 'danger' }
  }
  if (row.rfqStatus !== 'awarded') {
    if (row.awardStatus === 'pending') return { label: t('pur.rfq.statusPending'), tagType: 'warning' }
    if (row.awardStatus === 'rejected') return { label: t('pur.rfq.statusRejected'), tagType: 'danger' }
  }
  const m = metaOf(RFQ_STATUS_OPTIONS, row.rfqStatus || '')
  return { label: m.label, tagType: (m.tagType || 'info') as StatusTagType }
}

async function refresh(rfqId = props.rfqId) {
  if (!rfqId) return
  loading.value = true
  try {
    const m = await getRFQCompareMatrix(rfqId)
    compareMatrix.value = m
    awardReason.value = m.awardReason || ''
    for (const k of Object.keys(selectedWinners)) delete selectedWinners[k]
    for (const k of Object.keys(selectedWinQtys)) delete selectedWinQtys[k]
    for (const r of m.rows) {
      selectedWinQtys[r.rfqItemId] = String(r.qty ?? '1')
      if (r.awardedQuoteItemId) {
        selectedWinners[r.rfqItemId] = r.awardedQuoteItemId
        const wonCell = r.quotes.find((q) => q.quoteItemId === r.awardedQuoteItemId)
        if (wonCell && Number(wonCell.winQty || 0) > 0) {
          selectedWinQtys[r.rfqItemId] = String(wonCell.winQty)
        }
      } else if (m.rfqStatus !== 'awarded') {
        const lowest = r.quotes.find((q) => q.isLowest && q.meetsMoq !== false) || r.quotes.find((q) => q.isLowest)
        if (lowest) {
          selectedWinners[r.rfqItemId] = lowest.quoteItemId
          if (Number(lowest.minQty || 0) > Number(r.qty || 0)) {
            selectedWinQtys[r.rfqItemId] = String(lowest.minQty)
          }
        }
      }
    }
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.modelValue, props.rfqId] as const,
  ([open, id]) => {
    if (open && id) {
      compareMatrix.value = null
      void refresh(id)
    }
  },
)

function onSelectWinner(rfqItemId: string, cell: { quoteItemId: string; minQty: string | number }) {
  selectedWinners[rfqItemId] = cell.quoteItemId
  const minQ = Number(cell.minQty || 0)
  const curQ = Number(selectedWinQtys[rfqItemId] || 0)
  if (minQ > curQ) {
    selectedWinQtys[rfqItemId] = String(cell.minQty)
    ElMessage.info(t('pur.compare.moqAdjustedInfo', { minQty: formatQty(cell.minQty) }))
  }
}

async function confirmAward() {
  if (!compareMatrix.value || isCompareLocked.value) return
  const lines = compareMatrix.value.rows
    .filter((r) => selectedWinners[r.rfqItemId])
    .map((r) => ({
      rfqItemId: r.rfqItemId,
      quoteItemId: selectedWinners[r.rfqItemId],
      winQty: selectedWinQtys[r.rfqItemId] || r.qty,
    }))
  if (!lines.length) {
    ElMessage.warning(t('pur.compare.selectAtLeastOneWinner'))
    return
  }
  await ElMessageBox.confirm(
    t('pur.compare.awardConfirmText'),
    t('pur.compare.awardConfirmTitle'),
    { type: 'warning', confirmButtonText: t('pur.compare.awardConfirmTitle'), cancelButtonText: t('pur.compare.recheckBtn') },
  )
  awarding.value = true
  try {
    const id = compareMatrix.value.rfqId
    const res = await awardRFQ(id, { awardReason: awardReason.value.trim(), lines })
    if (res.awardStatus === 'pending') {
      ElMessage.success(t('pur.compare.awardPendingSuccess'))
    } else {
      ElMessage.success(t('pur.compare.awardDoneSuccess'))
    }
    await refresh(id)
    emit('changed', id)
  } finally {
    awarding.value = false
  }
}

async function handlePushPriceList() {
  if (!compareMatrix.value) return
  const mode = pushPriceMode.value
  const modeLabel = t(mode === 'change' ? 'pur.rfq.pushPriceModeChange' : 'pur.rfq.pushPriceModeNew')
  await ElMessageBox.confirm(t('pur.rfq.pushPriceConfirm', { mode: modeLabel }), t('pur.rfq.pushPriceTitle'))
  pushing.value = true
  try {
    const id = compareMatrix.value.rfqId
    const res = await pushRFQToPriceList(id, { mode })
    ElMessage.success(t('pur.rfq.generatedSuccess', { billNos: res.createdBillNos.join(', ') }))
    emit('changed', id)
  } finally {
    pushing.value = false
  }
}

async function handlePushOrder() {
  if (!compareMatrix.value) return
  const id = compareMatrix.value.rfqId
  await ElMessageBox.confirm(
    t('pur.rfq.pushOrderConfirm', { billNo: compareMatrix.value.billNo || '' }),
    t('pur.rfq.pushOrderTitle'),
    { confirmButtonText: t('pur.rfq.confirmPushBtn'), cancelButtonText: t('pur.common.actions.cancel') },
  )
  pushing.value = true
  try {
    const res = await pushRFQToOrder(id)
    ElMessage.success(t('pur.rfq.pushedOrdersSuccess', { billNos: res.createdBillNos.join(', ') }))
    await refresh(id)
    emit('changed', id)
  } finally {
    pushing.value = false
  }
}

defineExpose({ refresh })
</script>

<template>
  <el-drawer
    v-model="visible"
    :title="t(isCompareLocked ? 'pur.compare.drawerResultTitle' : 'pur.compare.drawerTitle', { billNo: compareMatrix?.billNo || '' })"
    size="88%"
    destroy-on-close
  >
    <div v-loading="loading" class="space-y-4">
      <div v-if="compareMatrix" class="flex flex-wrap items-center justify-between gap-2 rounded bg-gray-50 px-3 py-2 text-sm">
        <div class="flex flex-wrap items-center gap-2">
          <span class="font-medium">{{ compareMatrix.title || compareMatrix.billNo }}</span>
          <el-tag size="small" :type="rfqStatusMeta(compareMatrix).tagType">
            {{ rfqStatusMeta(compareMatrix).label }}
          </el-tag>
          <span v-if="compareMatrix.awardedAt" class="text-xs text-gray-500">
            {{ t('pur.compare.awardedAtLabel', { time: formatDateTime(compareMatrix.awardedAt) }) }}
          </span>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <template v-if="!isCompareLocked && hasPerm('pur:quote:add')">
            <el-button size="small" type="primary" plain @click="emit('open-quote', compareMatrix.rfqId)">
              {{ t('pur.compare.addQuoteBtn') }}
            </el-button>
          </template>
          <template v-if="compareMatrix.rfqStatus === 'awarded'">
            <el-radio-group v-model="pushPriceMode" size="small">
              <el-radio-button value="new">{{ t('pur.compare.pushPriceNewRadio') }}</el-radio-button>
              <el-radio-button value="change">{{ t('pur.compare.pushPriceChangeRadio') }}</el-radio-button>
            </el-radio-group>
            <el-button
              v-perm="'pur:price_list:add'"
              type="success"
              size="small"
              :loading="pushing"
              @click="handlePushPriceList"
            >
              {{ t('pur.rfq.pushPriceTitle') }}
            </el-button>
            <el-button
              v-if="!compareMatrix.closed && !compareMatrix.pushedOrderNos?.length"
              v-perm="'pur:order:add'"
              type="primary"
              size="small"
              :loading="pushing"
              @click="handlePushOrder"
            >
              {{ t('pur.rfq.pushOrderTitle') }}
            </el-button>
            <el-tag v-else type="success" size="small">
              {{ t('pur.compare.pushedOrdersTag', { billNos: compareMatrix.pushedOrderNos?.join(', ') || '' }) }}
            </el-tag>
          </template>
        </div>
      </div>

      <el-alert
        v-if="compareMatrix && isCompareLocked"
        :type="isAwardPending ? 'warning' : 'success'"
        :closable="false"
        show-icon
        :title="
          compareMatrix.closed
            ? t(compareMatrix.rfqStatus === 'awarded' ? 'pur.compare.alertClosedAwarded' : 'pur.compare.alertClosedTerminated')
            : isAwardPending
              ? t('pur.compare.alertAwardPending')
              : t(compareMatrix.rfqStatus === 'awarded' ? 'pur.compare.alertAwarded' : 'pur.compare.alertNotAwarded')
        "
      />
      <el-alert
        v-else-if="compareMatrix && isAwardRejected"
        type="error"
        :closable="false"
        show-icon
        :title="t('pur.compare.alertAwardRejected')"
      />
      <el-alert
        v-else-if="compareMatrix && (compareMatrix.supplierCount || 0) > (compareMatrix.quotedCount || 0)"
        type="info"
        :closable="false"
        show-icon
        :title="t('pur.compare.alertPartialQuoted', { total: compareMatrix.supplierCount, quoted: compareMatrix.quotedCount || 0, pending: (compareMatrix.supplierCount || 0) - (compareMatrix.quotedCount || 0) })"
      />

      <div v-for="row in compareMatrix?.rows || []" :key="row.rfqItemId" class="rounded border border-gray-200 p-3">
        <div class="mb-2 flex flex-wrap items-center justify-between gap-2 text-sm">
          <div class="flex flex-wrap items-center gap-3">
            <div>
              <span class="font-semibold">{{ row.lineNo }}. {{ row.itemCode }} {{ row.itemName }}</span>
              <span v-if="row.spec" class="ml-1 text-xs text-gray-400">({{ row.spec }})</span>
            </div>
            <span class="text-gray-600">{{ t('pur.compare.rfqQtyLabel') }}{{ formatQty(row.qty) }} {{ row.unitName }}</span>
            <div class="flex items-center gap-1 text-xs text-gray-600">
              <span>{{ t('pur.compare.winQtyLabel') }}</span>
              <el-input
                v-if="!isCompareLocked"
                v-model="selectedWinQtys[row.rfqItemId]"
                size="small"
                style="width: 82px"
              />
              <b v-else class="text-gray-800">{{ formatQty(selectedWinQtys[row.rfqItemId] || row.qty) }}</b>
              <span>{{ row.unitName }}</span>
            </div>
          </div>
          <div v-if="canViewPurPrice" class="flex gap-4 text-xs text-gray-500">
            <span>{{ t('pur.compare.currentListPriceLabel') }}<b class="text-gray-700">{{ row.currentListPrice ? formatPrice(row.currentListPrice) : '-' }}</b></span>
            <span>{{ t('pur.compare.targetPriceLabel') }}<b class="text-gray-700">{{ row.targetPrice ? formatPrice(row.targetPrice) : '-' }}</b></span>
            <span>{{ t('pur.compare.lowestQuoteLabel') }}<b class="text-emerald-600">{{ row.lowestPriceWithTax ? formatPrice(row.lowestPriceWithTax) : '-' }}</b></span>
          </div>
        </div>

        <el-table :data="row.quotes" border size="small" :empty-text="t('pur.compare.noConfirmedQuotes')">
          <el-table-column :label="t('pur.compare.colAward')" width="65" align="center">
            <template #default="{ row: cell }">
              <el-radio
                :model-value="selectedWinners[row.rfqItemId]"
                :value="cell.quoteItemId"
                :disabled="isCompareLocked"
                @change="onSelectWinner(row.rfqItemId, cell)"
              >
                {{ '' }}
              </el-radio>
            </template>
          </el-table-column>
          <el-table-column :label="t('pur.common.fields.supplier')" min-width="200">
            <template #default="{ row: cell }">
              <span class="font-medium">{{ cell.supplierCode }} {{ cell.supplierName }}</span>
              <el-tag v-if="cell.isLowest" type="success" size="small" class="ml-1">{{ t('pur.compare.tagLowest') }}</el-tag>
              <el-tag v-if="cell.isMatchedTier" type="primary" effect="plain" size="small" class="ml-1">{{ t('pur.compare.tagMatchedTier') }}</el-tag>
              <el-tag v-if="cell.meetsMoq === false" type="warning" effect="plain" size="small" class="ml-1">{{ t('pur.compare.tagAboveDemand') }}</el-tag>
              <el-tag v-if="cell.isWinner" type="warning" size="small" class="ml-1">{{ t('pur.compare.tagAwarded') }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="quoteBillNo" :label="t('pur.compare.colQuoteBillNo')" width="150" />
          <el-table-column :label="t('pur.quickQuote.minQty')" width="95" align="right">
            <template #default="{ row: cell }">
              <span :class="cell.meetsMoq === false ? 'font-medium text-orange-600' : ''">{{ formatQty(cell.minQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.price')" width="105" align="right">
            <template #default="{ row: cell }"><span class="font-mono">{{ formatPrice(cell.price) }}</span></template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.taxRate')" width="70" align="right">
            <template #default="{ row: cell }">{{ cell.taxRate }}%</template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.priceWithTax')" width="110" align="right">
            <template #default="{ row: cell }">
              <span class="font-mono font-semibold" :class="cell.isLowest ? 'text-emerald-600' : 'text-blue-600'">
                {{ formatPrice(cell.priceWithTax) }}
              </span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" :label="t('pur.compare.colDiffLowest')" width="105" align="right">
            <template #default="{ row: cell }">
              <span v-if="cell.isLowest" class="text-emerald-600">{{ t('pur.analytics.benchmarkTag') }}</span>
              <span v-else class="text-orange-600">+{{ cell.diffFromLowestPct || '0' }}%</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" :label="t('pur.compare.colDiffListPrice')" width="105" align="right">
            <template #default="{ row: cell }">
              <span v-if="cell.diffFromRefPct" :class="Number(cell.diffFromRefPct) > 0 ? 'text-red-500' : 'text-emerald-600'">
                {{ Number(cell.diffFromRefPct) > 0 ? '+' : '' }}{{ cell.diffFromRefPct }}%
              </span>
              <span v-else class="text-gray-400">-</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('pur.quickQuote.leadTimeDays')" width="85" align="center">
            <template #default="{ row: cell }">{{ cell.leadTimeDays }} {{ t('pur.common.fields.daysUnit') }}</template>
          </el-table-column>
        </el-table>
      </div>

      <div class="rounded border border-gray-200 p-3">
        <div class="mb-1 text-xs font-medium text-gray-600">
          {{ t(isCompareLocked ? 'pur.compare.awardReasonLockedLabel' : 'pur.compare.awardReasonInputLabel') }}
        </div>
        <el-input
          v-if="!isCompareLocked"
          v-model="awardReason"
          type="textarea"
          :rows="2"
          :placeholder="t('pur.compare.awardReasonPlaceholder')"
        />
        <div v-else class="rounded bg-gray-50 px-3 py-2 text-sm text-gray-700">
          {{ awardReason || t('pur.compare.noAwardReasonFallback') }}
        </div>
        <div class="mt-3 flex justify-end gap-2">
          <el-button @click="visible = false">{{ t('pur.common.actions.close') }}</el-button>
          <el-button
            v-if="!isCompareLocked"
            v-perm="'pur:rfq:award'"
            type="primary"
            :loading="awarding"
            @click="confirmAward"
          >
            {{ t(isAwardRejected ? 'pur.compare.resubmitAwardBtn' : 'pur.compare.awardConfirmTitle') }}
          </el-button>
        </div>
      </div>
    </div>
  </el-drawer>
</template>
