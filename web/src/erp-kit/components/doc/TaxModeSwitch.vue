<script setup lang="ts">
import { computed } from 'vue'
import { useFieldPerm, type ErpFieldPermRequirement } from '../../composables/useFieldPerm'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    disabled?: boolean
    label?: string
    activeText?: string
    inactiveText?: string
    showHint?: boolean
    /** 所需字段权限（传数组表示任一满足即可见）；无权时自动隐藏整个开关 */
    perm?: ErpFieldPermRequirement
  }>(),
  {
    disabled: false,
    label: '计价口径',
    activeText: '含税录入',
    inactiveText: '未税录入',
    showHint: false,
    perm: undefined,
  },
)

const { hasFieldPerm } = useFieldPerm()
const canView = computed(() => hasFieldPerm(props.perm))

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
  <div v-if="canView" class="inline-flex items-center gap-2 text-xs">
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
