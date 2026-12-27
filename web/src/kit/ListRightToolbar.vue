<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Grid, Guide, Refresh, Search } from '@element-plus/icons-vue'
import type { ColumnDef, ColumnPreset } from './useColumnConfig'

defineOptions({ name: 'ListRightToolbar' })

const { t } = useI18n()

const props = withDefaults(
  defineProps<{
    /** 是否显示搜索区 */
    showSearch?: boolean
    /** 是否显示「显隐搜索」按钮 */
    enableSearchToggle?: boolean
    /** 是否显示「刷新」按钮 */
    showRefresh?: boolean
    /** 是否显示「操作引导」按钮 */
    showTour?: boolean
    /** 刷新加载态 */
    loading?: boolean
    /** 列定义（传了即显示列显隐按钮） */
    columns?: ColumnDef[]
    /** 当前可见列 key 列表（与 useColumnConfig 配合） */
    visibleKeys?: string[]
    /** 可选预设方案 */
    presets?: ColumnPreset[]
    /** 当前激活的预设 key */
    activePreset?: string
  }>(),
  {
    showSearch: true,
    enableSearchToggle: true,
    showRefresh: true,
    showTour: false,
    loading: false,
    columns: () => [],
    visibleKeys: () => [],
    presets: () => [],
    activePreset: '',
  },
)

const emit = defineEmits<{
  (e: 'update:showSearch', val: boolean): void
  (e: 'update:visibleKeys', val: string[]): void
  (e: 'applyPreset', key: string): void
  (e: 'resetColumns'): void
  (e: 'refresh'): void
  (e: 'startTour'): void
}>()

const hasColumns = computed(() => props.columns.length > 0)

const lockedSet = computed(
  () => new Set(props.columns.filter((c) => c.locked).map((c) => c.key)),
)

const visibleSet = computed(() => new Set(props.visibleKeys))

const toggleableColumns = computed(() => props.columns.filter((c) => !c.locked))

const checkedToggleableCount = computed(
  () => toggleableColumns.value.filter((c) => visibleSet.value.has(c.key)).length,
)

const allChecked = computed(
  () =>
    toggleableColumns.value.length > 0 &&
    checkedToggleableCount.value === toggleableColumns.value.length,
)

const indeterminate = computed(
  () =>
    checkedToggleableCount.value > 0 &&
    checkedToggleableCount.value < toggleableColumns.value.length,
)

const hiddenCount = computed(
  () => toggleableColumns.value.length - checkedToggleableCount.value,
)

const hasGroups = computed(() => props.columns.some((c) => Boolean(c.group)))

const groupedColumns = computed(() => {
  const map = new Map<string, ColumnDef[]>()
  for (const col of props.columns) {
    const g = col.group || t('common.generalFields')
    if (!map.has(g)) map.set(g, [])
    map.get(g)!.push(col)
  }
  return Array.from(map.entries()).map(([group, items]) => ({ group, items }))
})

function handleToggleSearch() {
  emit('update:showSearch', !props.showSearch)
}

function handleRefresh() {
  emit('refresh')
}

function handleCheckAll(val: boolean | string | number) {
  const checked = Boolean(val)
  if (checked) {
    emit(
      'update:visibleKeys',
      props.columns.map((c) => c.key),
    )
  } else {
    emit(
      'update:visibleKeys',
      props.columns.filter((c) => c.locked).map((c) => c.key),
    )
  }
}

function handleToggleColumn(key: string, checked: boolean) {
  if (lockedSet.value.has(key)) return
  const next = new Set(props.visibleKeys)
  if (checked) next.add(key)
  else next.delete(key)
  for (const lk of lockedSet.value) next.add(lk)
  emit('update:visibleKeys', Array.from(next))
}
</script>

<template>
  <div class="ba-list-right-toolbar">
    <slot />

    <el-tooltip
      v-if="enableSearchToggle"
      :content="showSearch ? t('common.hideSearch') : t('common.showSearch')"
      placement="top"
    >
      <el-button
        circle
        :icon="Search"
        :type="showSearch ? undefined : 'primary'"
        :plain="!showSearch"
        @click="handleToggleSearch"
      />
    </el-tooltip>

    <el-tooltip v-if="showRefresh" :content="t('common.refresh')" placement="top">
      <el-button circle :icon="Refresh" :loading="loading" @click="handleRefresh" />
    </el-tooltip>

    <el-tooltip v-if="showTour" :content="t('common.pageGuide')" placement="top">
      <el-button circle :icon="Guide" @click="emit('startTour')" />
    </el-tooltip>

    <el-popover v-if="hasColumns" trigger="click" placement="bottom-end" :width="260">
      <template #reference>
        <span class="ba-col-trigger">
          <el-tooltip :content="t('common.columnSettings')" placement="top">
            <el-badge :is-dot="hiddenCount > 0" type="warning">
              <el-button circle :icon="Grid" />
            </el-badge>
          </el-tooltip>
        </span>
      </template>

      <div class="space-y-2.5">
        <div class="flex items-center justify-between border-b border-slate-100 pb-2">
          <el-checkbox
            :model-value="allChecked"
            :indeterminate="indeterminate"
            size="small"
            @change="handleCheckAll"
          >
            <span class="text-xs font-medium text-slate-700">{{ t('common.columnSettings') }}</span>
          </el-checkbox>
          <el-button link type="primary" size="small" @click="emit('resetColumns')">
            {{ t('common.resetDefault') }}
          </el-button>
        </div>

        <div v-if="presets.length" class="flex flex-wrap gap-1 border-b border-slate-100 pb-2">
          <el-tag
            v-for="p in presets"
            :key="p.key"
            size="small"
            :effect="activePreset === p.key ? 'dark' : 'plain'"
            class="cursor-pointer select-none"
            @click="emit('applyPreset', p.key)"
          >
            {{ p.label }}
          </el-tag>
        </div>

        <div v-if="hasGroups" class="max-h-72 space-y-2 overflow-y-auto pr-1">
          <div v-for="grp in groupedColumns" :key="grp.group">
            <div class="mb-1 text-xs font-medium text-slate-400">{{ grp.group }}</div>
            <div class="flex flex-col gap-1">
              <el-checkbox
                v-for="col in grp.items"
                :key="col.key"
                :model-value="col.locked || visibleSet.has(col.key)"
                :disabled="col.locked"
                size="small"
                @change="(v: any) => handleToggleColumn(col.key, Boolean(v))"
              >
                <span class="text-xs">{{ col.label }}</span>
              </el-checkbox>
            </div>
          </div>
        </div>

        <div v-else class="flex max-h-72 flex-col gap-1 overflow-y-auto pr-1">
          <el-checkbox
            v-for="col in columns"
            :key="col.key"
            :model-value="col.locked || visibleSet.has(col.key)"
            :disabled="col.locked"
            size="small"
            @change="(v: any) => handleToggleColumn(col.key, Boolean(v))"
          >
            <span class="text-xs">{{ col.label }}</span>
          </el-checkbox>
        </div>
      </div>
    </el-popover>
  </div>
</template>

<style scoped>
.ba-list-right-toolbar {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.ba-list-right-toolbar :deep(.el-button + .el-button) {
  margin-left: 0;
}

.ba-col-trigger {
  display: inline-flex;
}
</style>
