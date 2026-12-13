<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import { getSlotLoaders, type SlotName } from '../module'

const props = defineProps<{
  name: SlotName
  payload?: Record<string, any>
}>()

const components = computed(() => getSlotLoaders(props.name).map((loader) => defineAsyncComponent(loader)))
</script>

<template>
  <component
    :is="Comp"
    v-for="(Comp, idx) in components"
    :key="idx"
    v-bind="payload !== undefined ? { payload } : {}"
  />
</template>
