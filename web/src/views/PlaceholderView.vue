<script setup lang="ts">
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
const route = useRoute()
const { t } = useI18n()
</script>

<template>
  <el-card shadow="never">
    <el-empty :description="t('placeholder.unregisteredView', { key: route.meta.componentKey || '' })" />
  </el-card>
</template>
