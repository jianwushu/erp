<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Grid } from '@element-plus/icons-vue'
import type { ColumnDef, ColumnPreset } from '../../composables/useColumnConfig'

const props = withDefaults(
  defineProps<{
    columns: ColumnDef[]
    modelValue: string[]
    presets?: ColumnPreset[]
    activePreset?: string
    /** 精简模式：隐藏预设按钮组，仅展示「列设置」浮层入口 */
    compact?: boolean
    lockedNote?: string
  }>(),
  {
    presets: () => [],
    activePreset: '',
    compact: false,
    lockedNote: '',
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: string[]): void
  (e: 'applyPreset', key: string): void
  (e: 'reset'): void
}>()

const { t } = useI18n()

const lockedSet = computed(() => new Set(props.columns.filter((c) => c.locked).map((c) => c.key)))

const optionalColumns = computed(() => props.columns.filter((c) => !c.locked))
const visibleOptionalCount = computed(
  () => optionalColumns.value.filter((c) => props.modelValue.includes(c.key)).length,
)
const hiddenCount = computed(
  () => optionalColumns.value.length - visibleOptionalCount.value,
)

const groupedColumns = computed(() => {
  const map = new Map<string, ColumnDef[]>()
  for (const col of props.columns) {
    const g = col.group || t('erpKit.columns.commonGroup')
    if (!map.has(g)) map.set(g, [])
    map.get(g)!.push(col)
  }
  return Array.from(map.entries()).map(([group, items]) => ({ group, items }))
})

function toggleKey(key: string, checked: boolean) {
  if (lockedSet.value.has(key)) return
  const next = new Set(props.modelValue)
  if (checked) next.add(key)
  else next.delete(key)
  emit('update:modelValue', Array.from(next))
}

function selectAll() {
  emit(
    'update:modelValue',
    props.columns.map((c) => c.key),
  )
}
</script>

<template>
  <div class="inline-flex items-center gap-1.5">
    <!-- 快捷预设分组切换（非精简模式） -->
    <el-radio-group
      v-if="!compact && presets.length"
      :model-value="activePreset"
      size="small"
      @update:model-value="(val: any) => emit('applyPreset', String(val))"
    >
      <el-radio-button v-for="p in presets" :key="p.key" :value="p.key">
        {{ p.label }}
      </el-radio-button>
    </el-radio-group>

    <!-- 逐列勾选浮层 -->
    <el-popover placement="bottom-end" :width="compact ? 256 : 300" trigger="click">
      <template #reference>
        <el-button size="small" plain :icon="compact ? Grid : undefined">
          <span>{{ compact ? t('erpKit.columns.settings') : t('erpKit.columns.filter') }}</span>
          <span
            v-if="compact && hiddenCount > 0"
            class="ml-1.5 rounded-full border border-amber-200 bg-amber-50 px-1.5 text-[11px] font-semibold leading-4 text-amber-700"
          >
            {{ visibleOptionalCount }}/{{ optionalColumns.length }}
          </span>
          <el-tag v-else-if="!compact && hiddenCount > 0" size="small" type="warning" class="ml-1" round>
            {{ t('erpKit.columns.hiddenCount', { count: hiddenCount }) }}
          </el-tag>
        </el-button>
      </template>

      <div v-if="compact" class="space-y-2">
        <div class="text-xs font-semibold text-slate-900">{{ t('erpKit.columns.visibleColumns') }}</div>
        <div class="max-h-64 space-y-1 overflow-y-auto">
          <label
            v-for="col in optionalColumns"
            :key="col.key"
            class="flex cursor-pointer items-center gap-2 py-0.5 text-xs text-slate-700"
          >
            <el-checkbox
              :model-value="modelValue.includes(col.key)"
              size="small"
              @change="(v: any) => toggleKey(col.key, Boolean(v))"
            >
              <span class="text-xs">{{ col.label }}</span>
            </el-checkbox>
          </label>
        </div>
        <div class="flex items-center justify-between border-t border-slate-100 pt-2">
          <el-button link type="primary" size="small" @click="emit('reset')">{{ t('erpKit.columns.resetDefault') }}</el-button>
          <el-button link type="info" size="small" @click="selectAll">{{ t('erpKit.columns.showAll') }}</el-button>
        </div>
      </div>

      <div v-else class="space-y-3">
        <div class="flex items-center justify-between border-b border-gray-100 pb-2">
          <span class="text-xs font-semibold text-gray-700">{{ t('erpKit.columns.detailSettings') }}</span>
          <div class="flex items-center gap-2">
            <el-button link type="primary" size="small" @click="selectAll">{{ t('erpKit.columns.selectAll') }}</el-button>
            <el-button link type="info" size="small" @click="emit('reset')">{{ t('erpKit.columns.resetDefault') }}</el-button>
          </div>
        </div>

        <div class="max-h-72 space-y-2.5 overflow-y-auto pr-1">
          <div v-for="grp in groupedColumns" :key="grp.group">
            <div class="mb-1 text-xs font-medium text-gray-400">{{ grp.group }}</div>
            <div class="grid grid-cols-2 gap-x-2 gap-y-1">
              <el-checkbox
                v-for="col in grp.items"
                :key="col.key"
                :model-value="col.locked || modelValue.includes(col.key)"
                :disabled="col.locked"
                size="small"
                @change="(v: any) => toggleKey(col.key, Boolean(v))"
              >
                <span class="text-xs">{{ col.label }}</span>
              </el-checkbox>
            </div>
          </div>
        </div>
      </div>
    </el-popover>
  </div>
</template>
