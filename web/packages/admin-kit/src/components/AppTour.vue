<script setup lang="ts">
import { useRouter } from 'vue-router'
import { useTour } from '../tour/useTour'

const router = useRouter()
const { open, currentIndex, activeScenario, resolvedTarget, activateStep, finish } = useTour(router)

async function handleChange(idx: number) {
  await activateStep(idx)
}
</script>

<template>
  <el-tour
    v-if="activeScenario"
    v-model="open"
    v-model:current="currentIndex"
    :mask="true"
    @change="handleChange"
    @finish="finish"
    @close="finish"
  >
    <el-tour-step
      v-for="(step, idx) in activeScenario.steps"
      :key="step.id"
      :target="idx === currentIndex ? resolvedTarget : undefined"
      :title="`${step.title} (${idx + 1}/${activeScenario.steps.length})`"
      :description="step.description"
      :placement="step.placement || 'bottom'"
    />
  </el-tour>
</template>
