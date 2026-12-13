<script setup lang="ts">
import { elLocale } from '@/kernel/i18n'
</script>

<template>
  <el-config-provider :locale="elLocale">
    <router-view />
  </el-config-provider>
</template>
