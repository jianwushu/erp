<script setup lang="ts">
/**
 * 单据表头 KV 字段单元：
 * - 查看态（readonly=true）渲染高可读纯文本（空值统一为 —），消除禁用输入框灰框噪音；
 * - 编辑态渲染默认插槽控件；系统只读字段（locked=true）在编辑态渲染等高带锁只读框。
 */
import { computed } from 'vue'
import { Lock, QuestionFilled } from '@element-plus/icons-vue'

const props = withDefaults(
  defineProps<{
    label: string
    readonly?: boolean
    value?: string | number | null
    placeholder?: string
    hint?: string
    required?: boolean
    locked?: boolean
    error?: string
    span?: 1 | 2 | 3 | 4
    num?: boolean
    mono?: boolean
    multiline?: boolean
  }>(),
  {
    readonly: false,
    value: '',
    placeholder: '—',
    hint: '',
    required: false,
    locked: false,
    error: '',
    span: 1,
    num: false,
    mono: false,
    multiline: false,
  },
)

const spanClass = computed(() => (props.span > 1 ? `span-${props.span}` : ''))

const displayText = computed(() => {
  if (props.value === null || props.value === undefined || props.value === '') {
    return props.placeholder || '—'
  }
  return String(props.value)
})

const isEmpty = computed(
  () => props.value === null || props.value === undefined || props.value === '',
)
</script>

<template>
  <div class="erp-kv-item" :class="[spanClass, { 'has-error': Boolean(error) }]">
    <span class="erp-kv-label">
      <span v-if="required && !readonly" class="req-star">*</span>
      <span>{{ label }}</span>
      <el-tooltip v-if="hint" placement="top" :show-after="120">
        <template #content>
          <div class="max-w-[280px] whitespace-pre-line leading-5">{{ hint }}</div>
        </template>
        <el-icon class="cursor-help text-slate-400 hover:text-slate-600" :size="13"><QuestionFilled /></el-icon>
      </el-tooltip>
    </span>

    <div
      class="erp-kv-val"
      :class="{
        'is-plain': readonly,
        'is-multiline': multiline,
        'erp-num': num,
        'font-mono': mono,
      }"
    >
      <template v-if="readonly">
        <slot name="view">
          <span :class="{ 'text-slate-400 font-normal': isEmpty }">{{ displayText }}</span>
        </slot>
      </template>
      <template v-else-if="locked">
        <div class="erp-readonly-box">
          <el-icon :size="13" class="text-slate-400"><Lock /></el-icon>
          <span class="truncate">{{ displayText }}</span>
        </div>
      </template>
      <template v-else>
        <slot />
      </template>
    </div>

    <div v-if="error && !readonly" class="erp-field-hint">{{ error }}</div>
  </div>
</template>
