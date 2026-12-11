<script setup lang="ts">
export interface FlowStepItem {
  title: string
  desc?: string
}

defineProps<{
  steps: FlowStepItem[]
  active: number
  nextLabel?: string
}>()

defineEmits<{
  (e: 'next'): void
}>()
</script>

<template>
  <div class="erp-card mb-3 flex flex-wrap items-center justify-between gap-4 bg-gradient-to-r from-slate-50 to-blue-50/40">
    <el-steps :active="active" finish-status="success" simple class="flex-1 min-w-[360px] !bg-transparent !py-1">
      <el-step v-for="(s, i) in steps" :key="i" :title="s.title" />
    </el-steps>
    <el-button v-if="nextLabel" type="primary" @click="$emit('next')">
      {{ nextLabel }}
    </el-button>
  </div>
</template>
