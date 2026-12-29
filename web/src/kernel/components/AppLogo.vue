<script setup lang="ts">
import { ref, watch } from 'vue'
import { useAppearanceStore } from '../stores/appearance'

const props = withDefaults(
  defineProps<{
    size?: number
    src?: string
  }>(),
  {
    size: 28,
    src: '',
  },
)

const appearance = useAppearanceStore()
const imgError = ref(false)

watch(
  () => props.src || appearance.logo,
  () => {
    imgError.value = false
  },
)
</script>

<template>
  <img
    v-if="(src || appearance.logo) && !imgError"
    :src="src || appearance.logo"
    :alt="appearance.title"
    :style="{ width: `${size}px`, height: `${size}px` }"
    class="rounded-md object-contain shrink-0 select-none"
    @error="imgError = true"
  />
  <svg
    v-else
    :width="size"
    :height="size"
    viewBox="0 0 32 32"
    fill="none"
    xmlns="http://www.w3.org/2000/svg"
    class="shrink-0 select-none"
    aria-hidden="true"
  >
    <rect width="32" height="32" rx="8" fill="var(--el-color-primary, #409eff)" />
    <path
      d="M9 10.5C9 9.67 9.67 9 10.5 9H17.5C20.26 9 22.5 11.24 22.5 14C22.5 15.32 21.99 16.52 21.15 17.42C22.27 18.23 23 19.53 23 21C23 23.21 21.21 25 19 25H10.5C9.67 25 9 24.33 9 23.5V10.5ZM12.5 12.25V15.75H17C18.1 15.75 19 14.97 19 14C19 13.03 18.1 12.25 17 12.25H12.5ZM12.5 18.5V21.75H18.25C19.22 21.75 20 21.02 20 20.12C20 19.23 19.22 18.5 18.25 18.5H12.5Z"
      fill="white"
    />
  </svg>
</template>
