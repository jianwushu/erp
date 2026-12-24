<script setup lang="ts">
/**
 * 单据详情页表头卡片（风格 A+ 双卡布局第一卡）：
 * 整合关闭原因提示、4 列 KV 网格、整单执行进度条（exec-strip）与单行高对比审计条（audit-bar）。
 */
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { currentLocale } from '@/kernel/i18n'
import DocAuditInfo, { type AuditInfoDoc } from './DocAuditInfo.vue'

const props = withDefaults(
  defineProps<{
    closed?: boolean
    closeReason?: string
    auditDoc?: AuditInfoDoc | null
    /** 整单执行进度配置 */
    progressLabel?: string
    progressCurrent?: number
    progressTotal?: number
    progressDoneText?: string
    showProgress?: boolean
  }>(),
  {
    closed: false,
    closeReason: '',
    auditDoc: null,
    progressLabel: '',
    progressCurrent: 0,
    progressTotal: 0,
    progressDoneText: '',
    showProgress: false,
  },
)

const { t } = useI18n()
const resolvedProgressLabel = computed(() => props.progressLabel || t('erpKit.header.defaultProgressLabel'))

const pct = computed(() => {
  const t = Number(props.progressTotal) || 0
  const c = Math.max(0, Math.min(Number(props.progressCurrent) || 0, t))
  return t > 0 ? Math.min(100, Math.round((c / t) * 100)) : 0
})

function fmtIntOrDec(n: number): string {
  const v = Number(n || 0)
  return v.toLocaleString(currentLocale.value, { maximumFractionDigits: 4 })
}
</script>

<template>
  <section
    class="erp-bill-card erp-header-card"
    :class="{ 'has-audit': Boolean(auditDoc || $slots['audit-extra']) }"
  >
    <div
      v-if="closed && closeReason"
      class="mb-3 flex items-center gap-2 rounded-md border border-amber-200 bg-amber-50/80 px-3 py-1.5 text-xs text-amber-900"
    >
      <span class="shrink-0 font-semibold text-amber-700">{{ t('erpKit.header.closeReason') }}</span>
      <span class="min-w-0 break-all">{{ closeReason }}</span>
    </div>

    <div class="erp-kv-grid">
      <slot />
    </div>

    <div v-if="showProgress || $slots.progress" class="erp-exec-strip">
      <slot name="progress">
        <div class="flex flex-wrap items-center gap-2.5 text-xs text-slate-600">
          <span class="text-slate-500">{{ resolvedProgressLabel }}</span>
          <template v-if="progressTotal > 0">
            <span class="erp-exec-bar">
              <i :class="{ 'is-partial': pct < 100 }" :style="{ width: `${pct}%` }" />
            </span>
            <span class="erp-num text-[13px] font-semibold text-slate-900">
              {{ fmtIntOrDec(progressCurrent) }}
              <span class="font-normal text-slate-500">/ {{ fmtIntOrDec(progressTotal) }}</span>
            </span>
            <span class="text-slate-300">·</span>
            <span class="erp-num font-medium" :class="pct >= 100 ? 'text-emerald-700' : 'text-teal-700'">
              {{ pct }}%
            </span>
          </template>
          <span v-else class="font-medium text-teal-700">{{ t('erpKit.header.noItems') }}</span>
        </div>
      </slot>
      <slot name="progress-extra" />
    </div>

    <div v-if="auditDoc || $slots['audit-extra']" class="erp-audit-bar">
      <DocAuditInfo v-if="auditDoc" :doc="auditDoc" variant="strip" />
      <div v-else />
      <slot name="audit-extra" />
    </div>
  </section>
</template>
