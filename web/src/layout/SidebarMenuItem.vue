<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { MenuNode } from '@/kernel/stores/auth'

defineOptions({ name: 'SidebarMenuItem' })

const props = defineProps<{
  item: MenuNode
  parentPath?: string
}>()

const { t, te } = useI18n()

function resolveMenuTitle(m: MenuNode): string {
  if (m.i18nKey && te(m.i18nKey)) return t(m.i18nKey)
  return m.name
}

function joinPath(parent: string, child: string): string {
  if (!child) return parent || '/'
  if (child.startsWith('/')) return child
  return `${parent.replace(/\/$/, '')}/${child.replace(/^\//, '')}`
}

const fullPath = () => joinPath(props.parentPath || '', props.item.path)
</script>

<template>
  <el-sub-menu
    v-if="item.menuType === 'D' && item.children?.length"
    :index="fullPath() || item.id"
  >
    <template #title>
      <el-icon v-if="item.icon"><component :is="item.icon" /></el-icon>
      <span>{{ resolveMenuTitle(item) }}</span>
    </template>
    <SidebarMenuItem
      v-for="child in item.children"
      :key="child.id"
      :item="child"
      :parent-path="fullPath()"
    />
  </el-sub-menu>

  <el-menu-item v-else-if="item.menuType === 'M'" :index="fullPath()">
    <el-icon v-if="item.icon"><component :is="item.icon" /></el-icon>
    <template #title>{{ resolveMenuTitle(item) }}</template>
  </el-menu-item>
</template>
