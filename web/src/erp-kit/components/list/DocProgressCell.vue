<script setup lang="ts">
/**
 * 明细行执行/转单/收货进度单元格：
 * - 迷你进度条（0% 不画填充，部分执行为青色，100% 为绿色）+ `已执行 / 总量`
 */
import { computed } from 'vue'
import { currentLocale } from '@/kernel/i18n'

const props = withDefaults(
  defineProps<{
    current?: string | number
    total?: string | number
    doneText?: string
    remainPrefix?: string
    tooltip?: string
  }>(),
  {
    current: 0,
    total: 0,
    doneText: '',
    remainPrefix: '',
    tooltip: '',
  },
)

const totalNum = computed(() => Math.max(0, Number(props.total) || 0))
const currNum = computed(() => Math.min(Math.max(0, Number(props.current) || 0), totalNum.value))
const pct = computed(() => (totalNum.value > 0 ? Math.min(100, Math.round((currNum.value / totalNum.value) * 100)) : 0))

function fmtNum(n: number): string {
  return n.toLocaleString(currentLocale.value, { maximumFractionDigits: 4 })
}
</script>

<template>
  <div class="flex items-center gap-2 whitespace-nowrap" :title="tooltip || undefined">
    <span
      class="h-1.5 w-12 shrink-0 overflow-hidden rounded-full"
      :class="totalNum > 0 ? 'bg-slate-200' : 'bg-slate-100'"
    >
      <i
        v-if="pct > 0"
        class="block h-full rounded-full"
        :class="pct >= 100 ? 'bg-emerald-700' : 'bg-teal-700'"
        :style="{ width: `${pct}%` }"
      />
    </span>
    <span class="erp-num text-xs font-medium text-slate-900">
      {{ fmtNum(currNum) }} / {{ fmtNum(totalNum) }}
    </span>
  </div>
</template>
