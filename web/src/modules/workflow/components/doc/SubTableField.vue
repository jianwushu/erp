<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Delete, Plus } from '@element-plus/icons-vue'
import type { FormField, SubTableColumn } from '@/modules/workflow/api'
import { evalRowFormula } from '@/modules/workflow/utils/tree'

const props = withDefaults(
  defineProps<{
    field: FormField
    modelValue?: Record<string, any>[]
    readonly?: boolean
  }>(),
  {
    modelValue: () => [],
    readonly: false,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: Record<string, any>[]): void
}>()

const { t } = useI18n()

const rows = computed(() => (Array.isArray(props.modelValue) ? props.modelValue : []))
const columns = computed<SubTableColumn[]>(() => props.field.columns || [])
const maxRows = computed(() => props.field.maxRows || 200)

function recalcRow(row: Record<string, any>): Record<string, any> {
  const next = { ...row }
  for (const col of columns.value) {
    if (col.formula) {
      const val = evalRowFormula(col.formula, next)
      const prec = col.precision ?? 2
      next[col.key] = Number(val.toFixed(prec))
    }
  }
  return next
}

function addRow() {
  if (rows.value.length >= maxRows.value) return
  const empty: Record<string, any> = {}
  for (const col of columns.value) {
    empty[col.key] = col.type === 'number' || col.type === 'money' ? 0 : ''
  }
  emit('update:modelValue', [...rows.value, recalcRow(empty)])
}

function removeRow(idx: number) {
  const next = [...rows.value]
  next.splice(idx, 1)
  emit('update:modelValue', next)
}

function setCell(rowIdx: number, colKey: string, val: any) {
  const next = rows.value.map((r, i) => (i === rowIdx ? recalcRow({ ...r, [colKey]: val }) : r))
  emit('update:modelValue', next)
}

function colSum(col: SubTableColumn): string {
  if (col.type !== 'number' && col.type !== 'money') return ''
  let sum = 0
  for (const r of rows.value) {
    const n = Number(r[col.key])
    if (Number.isFinite(n)) sum += n
  }
  const prec = col.precision ?? 2
  const text = sum.toFixed(prec)
  return col.type === 'money' ? `¥ ${text}` : text
}

const hasNumericCol = computed(() => columns.value.some((c) => c.type === 'number' || c.type === 'money'))
</script>

<template>
  <div class="rounded-xl border border-slate-200 bg-white">
    <div class="flex items-center justify-between border-b border-slate-100 px-4 py-2.5">
      <div class="flex items-center gap-2">
        <span class="text-sm font-semibold text-slate-800">
          <span v-if="field.required && !readonly" class="mr-0.5 text-red-500">*</span>{{ field.label }}
        </span>
        <span class="text-xs text-slate-400">{{ t('workflow.doc.subtableRows', { count: rows.length }) }}</span>
        <span v-if="field.minRows" class="text-xs text-amber-600">{{ t('workflow.doc.subtableMinRows', { count: field.minRows }) }}</span>
      </div>
      <el-button
        v-if="!readonly"
        size="small"
        type="primary"
        plain
        :icon="Plus"
        :disabled="rows.length >= maxRows"
        @click="addRow"
      >
        {{ t('workflow.doc.subtableAddRow') }}
      </el-button>
    </div>

    <div class="overflow-x-auto">
      <table class="w-full border-collapse text-left text-xs">
        <thead>
          <tr class="border-b border-slate-100 bg-slate-50/80 text-slate-500">
            <th class="w-10 px-3 py-2 text-center font-medium">#</th>
            <th
              v-for="col in columns"
              :key="col.key"
              class="px-3 py-2 font-medium"
              :style="col.width ? { width: `${col.width}px` } : undefined"
            >
              <span v-if="col.required && !readonly" class="mr-0.5 text-red-500">*</span>
              {{ col.label }}
              <span v-if="col.unit" class="text-slate-400">({{ col.unit }})</span>
            </th>
            <th v-if="!readonly" class="w-14 px-2 py-2 text-center font-medium">{{ t('workflow.common.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="rows.length === 0">
            <td :colspan="columns.length + (readonly ? 1 : 2)" class="py-6 text-center text-slate-400">
              {{ t('workflow.doc.subtableEmpty') }}
            </td>
          </tr>
          <tr v-for="(row, rIdx) in rows" :key="rIdx" class="border-b border-slate-100 hover:bg-slate-50/40">
            <td class="px-3 py-2 text-center text-slate-400">{{ rIdx + 1 }}</td>
            <td v-for="col in columns" :key="col.key" class="px-2.5 py-1.5">
              <template v-if="readonly || col.readonly">
                <span class="font-medium text-slate-700">
                  {{ col.type === 'money' && row[col.key] !== '' && row[col.key] !== undefined ? `¥ ${row[col.key]}` : row[col.key] ?? '-' }}
                </span>
              </template>
              <el-input-number
                v-else-if="col.type === 'number' || col.type === 'money'"
                :model-value="Number(row[col.key] ?? 0)"
                :precision="col.precision ?? 2"
                :controls="false"
                size="small"
                class="!w-full"
                @update:model-value="(v: number | undefined) => setCell(rIdx, col.key, v ?? 0)"
              />
              <el-select
                v-else-if="col.type === 'select'"
                :model-value="row[col.key]"
                size="small"
                class="w-full"
                @update:model-value="(v: any) => setCell(rIdx, col.key, v)"
              >
                <el-option v-for="o in col.options || []" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
              <el-date-picker
                v-else-if="col.type === 'date'"
                :model-value="row[col.key]"
                type="date"
                value-format="YYYY-MM-DD"
                size="small"
                class="!w-full"
                @update:model-value="(v: any) => setCell(rIdx, col.key, v)"
              />
              <el-input
                v-else
                :model-value="String(row[col.key] ?? '')"
                size="small"
                @update:model-value="(v: string) => setCell(rIdx, col.key, v)"
              />
            </td>
            <td v-if="!readonly" class="px-2 py-1.5 text-center">
              <el-button size="small" text type="danger" :icon="Delete" @click="removeRow(rIdx)" />
            </td>
          </tr>
        </tbody>
        <tfoot v-if="rows.length > 0 && hasNumericCol">
          <tr class="bg-slate-50/90 font-semibold text-slate-700">
            <td class="px-3 py-2 text-center text-slate-500">{{ t('workflow.doc.subtableTotal') }}</td>
            <td v-for="col in columns" :key="col.key" class="px-3 py-2">
              {{ colSum(col) }}
            </td>
            <td v-if="!readonly" />
          </tr>
        </tfoot>
      </table>
    </div>
  </div>
</template>
