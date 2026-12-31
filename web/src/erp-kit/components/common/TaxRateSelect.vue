<script lang="ts">
export interface TaxRateOption {
  id?: string
  taxCode?: string
  taxName?: string
  rate: string | number
  isDefault?: boolean
}

/**
 * 将税率值归一化为去掉冗余尾零的字符串（如 "13.0000" -> "13", "13.50" -> "13.5"），
 * 确保下拉选项值与后端 decimal 字符串精准匹配。
 */
export function normalizeTaxRate(val: string | number | null | undefined): string {
  if (val === null || val === undefined) return ''
  const raw = String(val).trim().replace(/%$/, '')
  if (!raw) return ''
  const num = Number(raw)
  if (!Number.isFinite(num)) return raw
  // 保留最多 4 位小数并去除末尾无意义 0
  return num.toFixed(4).replace(/\.?0+$/, '') || '0'
}
</script>

<script setup lang="ts">
import { computed } from 'vue'

interface ResolvedTaxOption {
  value: string
  label: string
  name: string
  isLegacy?: boolean
}

const props = withDefaults(
  defineProps<{
    modelValue: string | number | null | undefined
    options?: TaxRateOption[]
    disabled?: boolean
    size?: 'large' | 'default' | 'small'
    placeholder?: string
    clearable?: boolean
  }>(),
  {
    options: () => [],
    disabled: false,
    size: 'small',
    placeholder: '',
    clearable: false,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'change', value: string): void
}>()

const normalizedValue = computed(() => normalizeTaxRate(props.modelValue))

const resolvedOptions = computed<ResolvedTaxOption[]>(() => {
  const list: ResolvedTaxOption[] = []
  const seen = new Set<string>()
  for (const item of props.options || []) {
    const val = normalizeTaxRate(item.rate)
    if (!val || seen.has(val)) continue
    seen.add(val)
    list.push({
      value: val,
      label: `${val}%`,
      name: item.taxName || '',
    })
  }
  const cur = normalizedValue.value
  if (cur && !seen.has(cur)) {
    list.push({
      value: cur,
      label: `${cur}%`,
      name: '',
      isLegacy: true,
    })
  }
  return list
})

function onSelectChange(val: string | number | null | undefined) {
  const next = normalizeTaxRate(val)
  emit('update:modelValue', next)
  emit('change', next)
}
</script>

<template>
  <el-select
    :model-value="normalizedValue"
    :disabled="disabled"
    :size="size"
    :placeholder="placeholder"
    :clearable="clearable"
    :fit-input-width="false"
    class="erp-tax-rate-select w-full"
    @change="onSelectChange"
  >
    <el-option
      v-for="opt in resolvedOptions"
      :key="opt.value"
      :label="opt.label"
      :value="opt.value"
    >
      <div class="flex items-center justify-between gap-3">
        <span class="font-mono font-medium">{{ opt.label }}</span>
        <span v-if="opt.name" class="text-xs text-slate-400">{{ opt.name }}</span>
      </div>
    </el-option>
  </el-select>
</template>

<style scoped>
.erp-tax-rate-select :deep(.el-select__wrapper) {
  padding-left: 6px;
  padding-right: 6px;
}
.erp-tax-rate-select :deep(.el-select__selected-item) {
  font-variant-numeric: tabular-nums;
}
</style>
