<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/kernel/stores/auth'
import SlotMount from '@/kernel/components/SlotMount.vue'

const { t } = useI18n()
const auth = useAuthStore()
</script>

<template>
  <div class="space-y-4">
    <el-card shadow="never">
      <div class="flex items-center justify-between">
        <div>
          <h2 class="text-lg font-semibold text-slate-800">
            {{ t('layout.welcome', { name: auth.user?.nickname || auth.user?.username }) }}
          </h2>
          <p class="text-sm text-slate-500 mt-1">
            {{ t('layout.loadedModules') }}
            <el-tag v-for="m in auth.capabilities.modules" :key="m" size="small" class="mr-1.5">{{ m }}</el-tag>
          </p>
        </div>
      </div>
    </el-card>

    <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
      <SlotMount name="dashboard:cards" />
    </div>
  </div>
</template>
