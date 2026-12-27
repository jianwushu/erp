<script setup lang="ts">
/**
 * 通用「字段标签 + ? 属性说明」组件：
 * 适用于 el-form-item #label、el-table-column #header 及普通表单/卡片标题。
 */
import { QuestionFilled } from '@element-plus/icons-vue'

defineOptions({ name: 'FieldLabel' })

withDefaults(
  defineProps<{
    label: string
    hint?: string
    placement?: 'top' | 'top-start' | 'top-end' | 'bottom' | 'left' | 'right'
    maxWidth?: number
    iconSize?: number
  }>(),
  {
    hint: '',
    placement: 'top',
    maxWidth: 280,
    iconSize: 13,
  },
)
</script>

<template>
  <span class="ba-field-label">
    <span>{{ label }}</span>
    <el-tooltip v-if="hint" :placement="placement" :show-after="120">
      <template #content>
        <div class="whitespace-pre-line leading-5" :style="{ maxWidth: `${maxWidth}px` }">
          {{ hint }}
        </div>
      </template>
      <el-icon class="ba-field-label-icon" :size="iconSize" @click.stop>
        <QuestionFilled />
      </el-icon>
    </el-tooltip>
  </span>
</template>

<style scoped>
.ba-field-label {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  line-height: inherit;
}

.ba-field-label-icon {
  color: #94a3b8;
  cursor: help;
  flex-shrink: 0;
  transition: color 0.15s ease;
}

.ba-field-label-icon:hover {
  color: #475569;
}
</style>
