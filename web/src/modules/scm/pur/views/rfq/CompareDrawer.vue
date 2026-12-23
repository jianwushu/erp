<script setup lang="ts">
/**
 * 采购询价单比价定标抽屉（供询价列表页与详情页复用）。
 */
import { computed, reactive, ref, watch } from 'vue'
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
} from '../../api'

const props = defineProps<{
  modelValue: boolean
  rfqId: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'open-quote', rfqId: string): void
  (e: 'changed', rfqId: string): void
}>()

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
      ? { label: '已完结', tagType: 'success' }
      : { label: '已终止', tagType: 'danger' }
  }
  if (row.rfqStatus !== 'awarded') {
    if (row.awardStatus === 'pending') return { label: '定标审批中', tagType: 'warning' }
    if (row.awardStatus === 'rejected') return { label: '定标驳回', tagType: 'danger' }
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
    ElMessage.info(`该报价阶梯起订量为 ${formatQty(cell.minQty)}，已自动将本行中标数量调整至起订量`)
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
    ElMessage.warning('请至少为一条询价物料选择中标报价')
    return
  }
  await ElMessageBox.confirm(
    '确认按当前方案提交定标审批？审批通过后将锁定中标结果并开放下推采购订单或沉淀价目表（未启用定标审批流时将直接生效）。',
    '提交定标审批',
    { type: 'warning', confirmButtonText: '提交定标审批', cancelButtonText: '再核对一下' },
  )
  awarding.value = true
  try {
    const id = compareMatrix.value.rfqId
    const res = await awardRFQ(id, { awardReason: awardReason.value.trim(), lines })
    if (res.awardStatus === 'pending') {
      ElMessage.success('定标方案已提交审批，请等待审批通过')
    } else {
      ElMessage.success('比价定标已完成，结果已锁定')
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
  const modeLabel = mode === 'change' ? '生成价目变更单（已有生效价目表时）' : '沉淀为新采购价目表'
  await ElMessageBox.confirm(`确认将中标结果${modeLabel}？`, '沉淀价目')
  pushing.value = true
  try {
    const id = compareMatrix.value.rfqId
    const res = await pushRFQToPriceList(id, { mode })
    ElMessage.success(`已生成：${res.createdBillNos.join('、')}`)
    emit('changed', id)
  } finally {
    pushing.value = false
  }
}

async function handlePushOrder() {
  if (!compareMatrix.value) return
  const id = compareMatrix.value.rfqId
  await ElMessageBox.confirm(
    `确认将询价单 ${compareMatrix.value.billNo || ''} 的中标结果按中标供应商自动拆单生成采购订单草稿？`,
    '下推采购订单',
    { confirmButtonText: '确认下推', cancelButtonText: '取消' },
  )
  pushing.value = true
  try {
    const res = await pushRFQToOrder(id)
    ElMessage.success(`已拆单生成采购订单：${res.createdBillNos.join('、')}`)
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
    :title="`${isCompareLocked ? '比价定标结果' : '比价定标'} · ${compareMatrix?.billNo || ''}`"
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
            定标时间：{{ formatDateTime(compareMatrix.awardedAt) }}
          </span>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <template v-if="!isCompareLocked && hasPerm('pur:quote:add')">
            <el-button size="small" type="primary" plain @click="emit('open-quote', compareMatrix.rfqId)">
              + 补录报价
            </el-button>
          </template>
          <template v-if="compareMatrix.rfqStatus === 'awarded'">
            <el-radio-group v-model="pushPriceMode" size="small">
              <el-radio-button value="new">沉淀新价目表</el-radio-button>
              <el-radio-button value="change">生成价目变更单</el-radio-button>
            </el-radio-group>
            <el-button
              v-perm="'pur:price_list:add'"
              type="success"
              size="small"
              :loading="pushing"
              @click="handlePushPriceList"
            >
              沉淀价目
            </el-button>
            <el-button
              v-if="!compareMatrix.closed && !compareMatrix.pushedOrderNos?.length"
              v-perm="'pur:order:add'"
              type="primary"
              size="small"
              :loading="pushing"
              @click="handlePushOrder"
            >
              下推采购订单
            </el-button>
            <el-tag v-else type="success" size="small">
              已下推订单：{{ compareMatrix.pushedOrderNos?.join('、') || '' }}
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
            ? compareMatrix.rfqStatus === 'awarded'
              ? '该询价单已完结，定标结果已锁定，仅供查看比价记录。'
              : '该询价单已终止，仅供查看比价记录。'
            : isAwardPending
              ? '定标方案正在审批中，当前方案已锁定只读；审批通过后将自动生效并开放下推采购订单与沉淀价目。'
              : compareMatrix.rfqStatus === 'awarded'
                ? '该询价单已完成定标，中标结果已锁定，不可再次更改。'
                : '该询价单尚未定标，请选择中标报价。'
        "
      />
      <el-alert
        v-else-if="compareMatrix && isAwardRejected"
        type="error"
        :closable="false"
        show-icon
        title="上次定标审批已被驳回或撤回，请核对并调整中标方案或定标理由后重新提交审批。"
      />
      <el-alert
        v-else-if="compareMatrix && (compareMatrix.supplierCount || 0) > (compareMatrix.quotedCount || 0)"
        type="info"
        :closable="false"
        show-icon
        :title="`受邀 ${compareMatrix.supplierCount} 家供应商中已有 ${compareMatrix.quotedCount || 0} 家确认报价，尚有 ${(compareMatrix.supplierCount || 0) - (compareMatrix.quotedCount || 0)} 家未报价。`"
      />

      <div v-for="row in compareMatrix?.rows || []" :key="row.rfqItemId" class="rounded border border-gray-200 p-3">
        <div class="mb-2 flex flex-wrap items-center justify-between gap-2 text-sm">
          <div class="flex flex-wrap items-center gap-3">
            <div>
              <span class="font-semibold">{{ row.lineNo }}. {{ row.itemCode }} {{ row.itemName }}</span>
              <span v-if="row.spec" class="ml-1 text-xs text-gray-400">({{ row.spec }})</span>
            </div>
            <span class="text-gray-600">询价数量：{{ formatQty(row.qty) }} {{ row.unitName }}</span>
            <div class="flex items-center gap-1 text-xs text-gray-600">
              <span>中标数量：</span>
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
            <span>现行价目价(含税)：<b class="text-gray-700">{{ row.currentListPrice ? formatPrice(row.currentListPrice) : '-' }}</b></span>
            <span>目标价(含税)：<b class="text-gray-700">{{ row.targetPrice ? formatPrice(row.targetPrice) : '-' }}</b></span>
            <span>最低报价(含税)：<b class="text-emerald-600">{{ row.lowestPriceWithTax ? formatPrice(row.lowestPriceWithTax) : '-' }}</b></span>
          </div>
        </div>

        <el-table :data="row.quotes" border size="small" empty-text="暂无已确认的供应商报价">
          <el-table-column label="中标" width="65" align="center">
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
          <el-table-column label="供应商" min-width="200">
            <template #default="{ row: cell }">
              <span class="font-medium">{{ cell.supplierCode }} {{ cell.supplierName }}</span>
              <el-tag v-if="cell.isLowest" type="success" size="small" class="ml-1">最低价</el-tag>
              <el-tag v-if="cell.isMatchedTier" type="primary" effect="plain" size="small" class="ml-1">命中阶梯</el-tag>
              <el-tag v-if="cell.meetsMoq === false" type="warning" effect="plain" size="small" class="ml-1">高于需求量</el-tag>
              <el-tag v-if="cell.isWinner" type="warning" size="small" class="ml-1">已中标</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="quoteBillNo" label="报价单号" width="150" />
          <el-table-column label="起订量(≥)" width="95" align="right">
            <template #default="{ row: cell }">
              <span :class="cell.meetsMoq === false ? 'font-medium text-orange-600' : ''">{{ formatQty(cell.minQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" label="未税单价" width="105" align="right">
            <template #default="{ row: cell }"><span class="font-mono">{{ formatPrice(cell.price) }}</span></template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" label="税率%" width="70" align="right">
            <template #default="{ row: cell }">{{ cell.taxRate }}%</template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" label="含税单价" width="110" align="right">
            <template #default="{ row: cell }">
              <span class="font-mono font-semibold" :class="cell.isLowest ? 'text-emerald-600' : 'text-blue-600'">
                {{ formatPrice(cell.priceWithTax) }}
              </span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" label="距最低价" width="105" align="right">
            <template #default="{ row: cell }">
              <span v-if="cell.isLowest" class="text-emerald-600">基准</span>
              <span v-else class="text-orange-600">+{{ cell.diffFromLowestPct || '0' }}%</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" label="较现行价目" width="105" align="right">
            <template #default="{ row: cell }">
              <span v-if="cell.diffFromRefPct" :class="Number(cell.diffFromRefPct) > 0 ? 'text-red-500' : 'text-emerald-600'">
                {{ Number(cell.diffFromRefPct) > 0 ? '+' : '' }}{{ cell.diffFromRefPct }}%
              </span>
              <span v-else class="text-gray-400">-</span>
            </template>
          </el-table-column>
          <el-table-column label="交期(天)" width="85" align="center">
            <template #default="{ row: cell }">{{ cell.leadTimeDays }} 天</template>
          </el-table-column>
        </el-table>
      </div>

      <div class="rounded border border-gray-200 p-3">
        <div class="mb-1 text-xs font-medium text-gray-600">
          {{ isCompareLocked ? '定标说明' : '定标说明（存在非最低价中标时必填）' }}
        </div>
        <el-input
          v-if="!isCompareLocked"
          v-model="awardReason"
          type="textarea"
          :rows="2"
          placeholder="如：交期更短、质量历史评分更优、含运费包送到厂等"
        />
        <div v-else class="rounded bg-gray-50 px-3 py-2 text-sm text-gray-700">
          {{ awardReason || '无定标说明（最低价中标）' }}
        </div>
        <div class="mt-3 flex justify-end gap-2">
          <el-button @click="visible = false">关闭</el-button>
          <el-button
            v-if="!isCompareLocked"
            v-perm="'pur:rfq:award'"
            type="primary"
            :loading="awarding"
            @click="confirmAward"
          >
            {{ isAwardRejected ? '重新提交定标审批' : '提交定标审批' }}
          </el-button>
        </div>
      </div>
    </div>
  </el-drawer>
</template>
