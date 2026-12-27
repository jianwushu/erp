<script setup lang="ts">
import type { ResolvedTourStep } from './usePageTour'

defineOptions({ name: 'PageTour' })

const open = defineModel<boolean>({ default: false })

withDefaults(
  defineProps<{
    steps: ResolvedTourStep[]
  }>(),
  {
    steps: () => [],
  },
)

const emit = defineEmits<{
  (e: 'finish'): void
  (e: 'close'): void
}>()
</script>

<template>
  <el-tour
    v-model="open"
    :scroll-into-view-options="{ behavior: 'smooth', block: 'center' }"
    @finish="emit('finish')"
    @close="emit('close')"
  >
    <el-tour-step
      v-for="(step, idx) in steps"
      :key="idx"
      :target="step.target"
      :title="step.title"
      :description="step.description"
      :placement="step.placement"
    />
  </el-tour>
</template>
