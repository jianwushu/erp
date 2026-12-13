<script setup lang="ts">
import { useI18n } from 'vue-i18n'
const { t } = useI18n()
</script>

<template>
  <div class="flex flex-col items-center justify-center py-20 text-slate-500">
    <div class="text-5xl font-bold text-slate-300">404</div>
    <p class="mt-3">{{ t('notFound.desc') }}</p>
    <el-button type="primary" class="mt-4" @click="$router.push('/dashboard')">{{ t('notFound.backHome') }}</el-button>
  </div>
</template>
