<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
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
    label: '',
    activeText: '',
    inactiveText: '',
    showHint: false,
    perm: undefined,
  },
)

const { t } = useI18n()
const resolvedLabel = computed(() => props.label || t('erpKit.taxSwitch.label'))
const resolvedActiveText = computed(() => props.activeText || t('erpKit.taxSwitch.activeText'))
const resolvedInactiveText = computed(() => props.inactiveText || t('erpKit.taxSwitch.inactiveText'))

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
    <span v-if="resolvedLabel" class="text-slate-500">{{ resolvedLabel }}:</span>
    <el-switch
      :model-value="modelValue"
      :disabled="disabled"
      size="small"
      :active-text="resolvedActiveText"
      :inactive-text="resolvedInactiveText"
      @change="onSwitchChange"
    />
    <span v-if="showHint" class="text-slate-400">
      ({{ modelValue ? t('erpKit.taxSwitch.hintIncluded') : t('erpKit.taxSwitch.hintExcluded') }})
    </span>
  </div>
</template>
