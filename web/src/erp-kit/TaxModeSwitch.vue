<script setup lang="ts">
const props = withDefaults(
  defineProps<{
    modelValue: boolean
    disabled?: boolean
    label?: string
    activeText?: string
    inactiveText?: string
    showHint?: boolean
  }>(),
  {
    disabled: false,
    label: '计价口径',
    activeText: '含税录入',
    inactiveText: '未税录入',
    showHint: false,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
  (e: 'change', nextVal: boolean, prevVal: boolean): void
}>()

function onSwitchChange(val: string | number | boolean) {
  const next = Boolean(val)
  const prev = props.modelValue
  emit('update:modelValue', next)
  if (next !== prev) {
    emit('change', next, prev)
  }
}
</script>

<template>
  <div class="inline-flex items-center gap-2 text-xs">
    <span v-if="label" class="text-slate-500">{{ label }}：</span>
    <el-switch
      :model-value="modelValue"
      :disabled="disabled"
      size="small"
      :active-text="activeText"
      :inactive-text="inactiveText"
      @change="onSwitchChange"
    />
    <span v-if="showHint" class="text-slate-400">
      （{{ modelValue ? '填含税单价，自动反算未税' : '填未税单价，自动反算含税' }}）
    </span>
  </div>
</template>
