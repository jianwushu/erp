<script setup lang="ts">
import type { MenuNode } from '@/kernel/stores/auth'
import { resolveMenuTitle } from '@/kernel/i18n'

defineOptions({ name: 'SidebarMenuItem' })

const props = defineProps<{
  item: MenuNode
  parentPath?: string
}>()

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
