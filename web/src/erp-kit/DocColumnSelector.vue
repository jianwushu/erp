<script setup lang="ts">
import { computed } from 'vue'
import type { ColumnDef, ColumnPreset } from './useColumnConfig'

const props = withDefaults(
  defineProps<{
    columns: ColumnDef[]
    modelValue: string[]
    presets?: ColumnPreset[]
    activePreset?: string
  }>(),
  {
    presets: () => [],
    activePreset: '',
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: string[]): void
  (e: 'applyPreset', key: string): void
  (e: 'reset'): void
}>()

const lockedSet = computed(() => new Set(props.columns.filter((c) => c.locked).map((c) => c.key)))

const hiddenCount = computed(
  () => props.columns.filter((c) => !c.locked && !props.modelValue.includes(c.key)).length,
)

const groupedColumns = computed(() => {
  const map = new Map<string, ColumnDef[]>()
  for (const col of props.columns) {
    const g = col.group || '通用字段'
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
    <!-- 快捷预设分组切换 -->
    <el-radio-group
      v-if="presets.length"
      :model-value="activePreset"
      size="small"
      @update:model-value="(val: any) => emit('applyPreset', String(val))"
    >
      <el-radio-button v-for="p in presets" :key="p.key" :value="p.key">
        {{ p.label }}
      </el-radio-button>
    </el-radio-group>

    <!-- 逐列勾选浮层 -->
    <el-popover placement="bottom-end" :width="300" trigger="click">
      <template #reference>
        <el-button size="small" plain>
          <span>列筛选</span>
          <el-tag v-if="hiddenCount > 0" size="small" type="warning" class="ml-1" round>
            已隐藏 {{ hiddenCount }}
          </el-tag>
        </el-button>
      </template>

      <div class="space-y-3">
        <div class="flex items-center justify-between border-b border-gray-100 pb-2">
          <span class="text-xs font-semibold text-gray-700">明细字段显示设置</span>
          <div class="flex items-center gap-2">
            <el-button link type="primary" size="small" @click="selectAll">全选</el-button>
            <el-button link type="info" size="small" @click="emit('reset')">恢复默认</el-button>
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
