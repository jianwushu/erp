<script setup lang="ts">
import { computed } from 'vue'
import { useDict } from '../composables/useDict'
import { resolveDictLabel } from '../i18n'

const props = defineProps<{
  code: string
  value: string | number | boolean | null | undefined
}>()

const items = useDict(props.code)
const matched = computed(() => {
  const v = props.value === null || props.value === undefined ? '' : String(props.value)
  return items.value.find((it) => it.value === v)
})
const label = computed(() => (matched.value ? resolveDictLabel(matched.value) : ''))
</script>

<template>
  <el-tag v-if="matched" :type="matched.tagType || 'info'" size="small">
    {{ label }}
  </el-tag>
  <span v-else>{{ value }}</span>
</template>
