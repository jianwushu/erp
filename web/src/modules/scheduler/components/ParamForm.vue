<script setup lang="ts">
import type { JobParam } from '../api'

const props = defineProps<{
  schema: JobParam[]
  modelValue: Record<string, any>
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: Record<string, any>): void
}>()

function update(key: string, value: any) {
  emit('update:modelValue', { ...(props.modelValue || {}), [key]: value })
}
</script>

<template>
  <template v-for="p in schema" :key="p.key">
    <el-form-item :label="p.label || p.key" :required="p.required">
      <el-select
        v-if="p.type === 'select'"
        :model-value="modelValue?.[p.key]"
        :placeholder="p.placeholder || p.label"
        clearable
        style="width: 100%"
        @update:model-value="update(p.key, $event)"
      >
        <el-option
          v-for="opt in p.options || []"
          :key="opt.value"
          :label="opt.label"
          :value="opt.value"
        />
      </el-select>
      <el-switch
        v-else-if="p.type === 'boolean'"
        :model-value="Boolean(modelValue?.[p.key])"
        @update:model-value="update(p.key, $event)"
      />
      <el-input-number
        v-else-if="p.type === 'number'"
        :model-value="modelValue?.[p.key]"
        :placeholder="p.placeholder"
        style="width: 100%"
        @update:model-value="update(p.key, $event)"
      />
      <el-date-picker
        v-else-if="p.type === 'datetime'"
        :model-value="modelValue?.[p.key]"
        type="datetime"
        value-format="YYYY-MM-DD HH:mm:ss"
        :placeholder="p.placeholder || p.label"
        style="width: 100%"
        @update:model-value="update(p.key, $event)"
      />
      <el-input
        v-else
        :model-value="modelValue?.[p.key]"
        :placeholder="p.placeholder"
        clearable
        @update:model-value="update(p.key, $event)"
      />
      <div v-if="p.desc" class="scheduler-param-desc">{{ p.desc }}</div>
    </el-form-item>
  </template>
</template>

<style scoped>
.scheduler-param-desc {
  width: 100%;
  margin-top: 2px;
  font-size: 12px;
  line-height: 1.4;
  color: var(--el-text-color-secondary);
}
</style>
