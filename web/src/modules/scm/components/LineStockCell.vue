<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { LineStockDetail } from '../composables/useLineAvailableStock'

const props = withDefaults(
  defineProps<{
    itemId?: string | null
    detail?: Partial<LineStockDetail> | null
    reqQty?: string | number | null
    mode?: 'out' | 'in'
    /** 已完成出库/领用时弱化展示（不报缺货） */
    done?: boolean
    doneText?: string
    /** 本单已锁库数量（如销售订单/生产工单锁库场景） */
    selfReserved?: number
    /** 净缺口数量（可选覆盖，默认按 reqQty 与可用+在途自动计算） */
    shortage?: number | null
    /** 是否在同行右侧展示「明细」按钮（点击触发 @detail） */
    showDetailLink?: boolean
    detailLabel?: string
    loading?: boolean
    error?: string
    placeholder?: string
  }>(),
  {
    itemId: '',
    detail: null,
    reqQty: 0,
    mode: 'out',
    done: false,
    doneText: '',
    selfReserved: 0,
    shortage: null,
    showDetailLink: false,
    detailLabel: '',
    loading: false,
    error: '',
    placeholder: '',
  },
)

const emit = defineEmits<{
  (e: 'detail'): void
}>()

const { t } = useI18n()

function fmt(n?: number | null): string {
  const v = Number(n ?? 0)
  return Number.isFinite(v) ? v.toLocaleString(undefined, { maximumFractionDigits: 4 }) : '0'
}

const resolvedDoneText = computed(() => props.doneText || t('scm.lineStock.done'))
const resolvedDetailLabel = computed(() => props.detailLabel || t('scm.lineStock.detailBtn'))

const avail = computed(() => Number(props.detail?.availableQty ?? 0))
const onHand = computed(() => Number(props.detail?.onHandQty ?? 0))
const reserved = computed(() => Number(props.detail?.reservedQty ?? 0))
const inTransit = computed(() => Number(props.detail?.inTransitQty ?? 0))
const expectedIn = computed(() => Number(props.detail?.expectedInQty ?? 0))
const incoming = computed(() => inTransit.value + expectedIn.value)
const totalSupply = computed(() => avail.value + incoming.value)
const selfRes = computed(() => Math.max(0, Number(props.selfReserved ?? 0)))

const effectiveShortage = computed(() => {
  if (props.shortage !== null && props.shortage !== undefined) {
    return Math.max(0, Number(props.shortage))
  }
  const q = Number(props.reqQty ?? 0)
  return Math.max(0, q - totalSupply.value)
})

const colorClass = computed(() => {
  if (!props.itemId) return 'text-slate-400'
  if (props.mode === 'in') {
    return avail.value > 0 ? 'text-emerald-700' : 'text-slate-500'
  }
  const q = Number(props.reqQty ?? 0)
  if (totalSupply.value <= 0 || q > totalSupply.value) return 'text-rose-600'
  if (q > avail.value) return 'text-amber-600'
  return 'text-emerald-700'
})
</script>

<template>
  <span v-if="!itemId" class="text-xs text-slate-400">—</span>
  <span v-else-if="placeholder" class="text-xs text-slate-400">{{ placeholder }}</span>
  <span v-else-if="loading" class="text-xs text-slate-400">{{ t('scm.lineStock.loading') }}</span>
  <span v-else-if="!detail" class="inline-flex items-center justify-end gap-1.5 whitespace-nowrap">
    <el-tooltip v-if="error" placement="top" :content="error">
      <span class="cursor-help text-xs text-slate-400">—</span>
    </el-tooltip>
    <span v-else class="text-xs text-slate-400">—</span>
    <el-button v-if="showDetailLink" link type="primary" size="small" @click="emit('detail')">
      {{ resolvedDetailLabel }}
    </el-button>
  </span>
  <span v-else class="inline-flex items-center justify-end gap-1.5 whitespace-nowrap">
    <el-tooltip placement="top" :show-after="120">
      <template #content>
        <div class="min-w-[176px] space-y-1 text-xs leading-5">
          <div v-if="selfRes > 0" class="flex items-center justify-between gap-4">
            <span class="text-sky-300">{{ t('scm.lineStock.selfReserved') }}</span>
            <span class="font-semibold tabular-nums text-sky-200">{{ fmt(selfRes) }}</span>
          </div>
          <div class="flex items-center justify-between gap-4">
            <span class="text-slate-300">{{ t('scm.lineStock.available') }}</span>
            <span class="font-semibold tabular-nums">{{ fmt(avail) }}</span>
          </div>
          <div class="flex items-center justify-between gap-4">
            <span class="text-slate-300">{{ t('scm.lineStock.onHand') }}</span>
            <span class="tabular-nums">{{ fmt(onHand) }}</span>
          </div>
          <div v-if="reserved > 0" class="flex items-center justify-between gap-4">
            <span class="text-slate-300">{{ t('scm.lineStock.reserved') }}</span>
            <span class="tabular-nums text-amber-300">{{ fmt(reserved) }}</span>
          </div>
          <div class="my-1 border-t border-white/15" />
          <div class="flex items-center justify-between gap-4">
            <span class="text-slate-300">{{ t('scm.lineStock.inTransit') }}</span>
            <span class="tabular-nums text-sky-300">{{ fmt(inTransit) }}</span>
          </div>
          <div class="flex items-center justify-between gap-4">
            <span class="text-slate-300">{{ t('scm.lineStock.expectedIn') }}</span>
            <span class="tabular-nums text-teal-300">{{ fmt(expectedIn) }}</span>
          </div>
        </div>
      </template>

      <span class="inline-flex cursor-help items-center gap-1 whitespace-nowrap">
        <span v-if="done" class="text-xs text-slate-400">{{ resolvedDoneText }}</span>
        <template v-else-if="selfRes > 0">
          <span class="erp-status-badge is-primary !py-0 !text-[11px]">
            <i class="dot" />{{ t('scm.lineStock.reservedBadge', { qty: fmt(selfRes) }) }}
          </span>
          <span
            v-if="effectiveShortage > 0"
            class="rounded bg-rose-50 px-1 py-0.5 text-[11px] font-medium leading-none text-rose-600 tabular-nums"
          >
            {{ t('scm.lineStock.shortageBadge', { qty: fmt(effectiveShortage) }) }}
          </span>
        </template>
        <template v-else>
          <span class="tabular-nums font-medium" :class="colorClass">{{ fmt(avail) }}</span>
          <span
            v-if="incoming > 0"
            class="rounded bg-sky-50 px-1 py-0.5 text-[11px] font-medium leading-none text-sky-700 tabular-nums"
          >
            {{ t('scm.lineStock.incomingBadge', { qty: fmt(incoming) }) }}
          </span>
        </template>
      </span>
    </el-tooltip>

    <el-button v-if="showDetailLink" link type="primary" size="small" @click="emit('detail')">
      {{ resolvedDetailLabel }}
    </el-button>
  </span>
</template>
