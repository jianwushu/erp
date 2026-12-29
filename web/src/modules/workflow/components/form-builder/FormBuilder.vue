<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowDown, ArrowUp, Delete, Plus, View } from '@element-plus/icons-vue'
import type { DataLoaderMeta, FormField, SubTableColumn } from '@/modules/workflow/api'
import WorkflowDocument from '@/modules/workflow/components/doc/WorkflowDocument.vue'

const props = withDefaults(
  defineProps<{
    modelValue: FormField[]
    dataLoaders?: DataLoaderMeta[]
    readonly?: boolean
  }>(),
  {
    dataLoaders: () => [],
    readonly: false,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: FormField[]): void
}>()

const { t } = useI18n()

const selectedIdx = ref(0)
const previewMode = ref(false)
const previewData = ref<Record<string, any>>({})

const fields = computed(() => props.modelValue || [])
const current = computed<FormField | null>(() => fields.value[selectedIdx.value] || null)

const fieldTemplates = computed<Array<{ label: string; type: FormField['type']; extra?: Partial<FormField> }>>(() => [
  { label: t('workflow.formBuilder.tplText'), type: 'text' },
  { label: t('workflow.formBuilder.tplTextarea'), type: 'textarea', extra: { span: 2 } },
  { label: t('workflow.formBuilder.tplNumber'), type: 'number', extra: { precision: 2 } },
  { label: t('workflow.formBuilder.tplMoney'), type: 'money', extra: { unit: '¥', precision: 2 } },
  { label: t('workflow.formBuilder.tplMetric'), type: 'metric', extra: { readonly: true } },
  { label: t('workflow.formBuilder.tplDate'), type: 'date' },
  { label: t('workflow.formBuilder.tplDateRange'), type: 'daterange', extra: { span: 2 } },
  { label: t('workflow.formBuilder.tplSelect'), type: 'select', extra: { options: [{ label: t('workflow.formBuilder.tplOption1'), value: 'opt1' }] } },
  { label: t('workflow.formBuilder.tplRadio'), type: 'radio', extra: { options: [{ label: t('workflow.common.yes'), value: 'yes' }, { label: t('workflow.common.no'), value: 'no' }] } },
  { label: t('workflow.formBuilder.tplSwitch'), type: 'switch' },
  { label: t('workflow.formBuilder.tplUser'), type: 'user' },
  { label: t('workflow.formBuilder.tplDept'), type: 'dept' },
  { label: t('workflow.formBuilder.tplAttachment'), type: 'attachment', extra: { maxCount: 5, maxSizeMB: 20, group: t('workflow.formBuilder.tplAttachGroup') } },
  {
    label: t('workflow.formBuilder.tplSubtable'),
    type: 'subtable',
    extra: {
      minRows: 1,
      maxRows: 100,
      columns: [
        { key: 'name', label: t('workflow.formBuilder.tplColName'), type: 'text', required: true },
        { key: 'qty', label: t('workflow.formBuilder.tplColQty'), type: 'number', required: true, precision: 2 },
        { key: 'price', label: t('workflow.formBuilder.tplColPrice'), type: 'money', required: true, precision: 2 },
        { key: 'subtotal', label: t('workflow.formBuilder.tplColSubtotal'), type: 'money', readonly: true, formula: 'qty * price', precision: 2 },
      ],
    },
  },
])

function addField(tpl: { label: string; type: FormField['type']; extra?: Partial<FormField> }) {
  const next = [...fields.value]
  const usedKeys = new Set(next.map((f) => f.key))
  let idx = next.length + 1
  while (usedKeys.has(`${tpl.type}_${idx}`)) idx += 1
  next.push({
    key: `${tpl.type}_${idx}`,
    label: tpl.label,
    type: tpl.type,
    group: tpl.extra?.group || t('workflow.doc.defaultGroup'),
    span: tpl.extra?.span || 1,
    ...JSON.parse(JSON.stringify(tpl.extra || {})),
  })
  emit('update:modelValue', next)
  selectedIdx.value = next.length - 1
}

function addOptionItem() {
  if (!current.value) return
  const opts = [...(current.value.options || [])]
  const n = opts.length + 1
  opts.push({ label: `${t('workflow.formBuilder.optionLabelPlaceholder')} ${n}`, value: `opt${n}` })
  patchCurrent({ options: opts })
}

function updateOptionItem(idx: number, patch: { label?: string; value?: string }) {
  if (!current.value) return
  const opts = (current.value.options || []).map((o, i) => (i === idx ? { ...o, ...patch } : o))
  patchCurrent({ options: opts })
}

function removeOptionItem(idx: number) {
  if (!current.value) return
  const opts = [...(current.value.options || [])]
  opts.splice(idx, 1)
  patchCurrent({ options: opts })
}

function patchCurrent(patch: Partial<FormField>) {
  if (!current.value) return
  const next = fields.value.map((f, i) => (i === selectedIdx.value ? { ...f, ...patch } : f))
  emit('update:modelValue', next)
}

function removeField(idx: number) {
  const next = [...fields.value]
  next.splice(idx, 1)
  emit('update:modelValue', next)
  selectedIdx.value = Math.max(0, Math.min(selectedIdx.value, next.length - 1))
}

function moveField(idx: number, delta: -1 | 1) {
  const target = idx + delta
  if (target < 0 || target >= fields.value.length) return
  const next = [...fields.value]
  const [item] = next.splice(idx, 1)
  next.splice(target, 0, item)
  emit('update:modelValue', next)
  selectedIdx.value = target
}

function addSubCol() {
  if (!current.value) return
  const cols: SubTableColumn[] = [...(current.value.columns || [])]
  cols.push({ key: `col_${cols.length + 1}`, label: t('workflow.formBuilder.newColLabel', { n: cols.length + 1 }), type: 'text' })
  patchCurrent({ columns: cols })
}

function updateSubCol(idx: number, patch: Partial<SubTableColumn>) {
  if (!current.value) return
  const cols = (current.value.columns || []).map((c, i) => (i === idx ? { ...c, ...patch } : c))
  patchCurrent({ columns: cols })
}

function removeSubCol(idx: number) {
  if (!current.value) return
  const cols = [...(current.value.columns || [])]
  cols.splice(idx, 1)
  patchCurrent({ columns: cols })
}

const activeLoader = computed(() =>
  current.value?.preload?.key
    ? props.dataLoaders.find((d) => d.key === current.value?.preload?.key) || null
    : null,
)
</script>

<template>
  <div class="flex h-full overflow-hidden bg-slate-50">
    <!-- 左栏：轻量控件库 -->
    <aside v-if="!readonly" class="w-56 shrink-0 overflow-y-auto border-r border-slate-200 bg-white p-3">
      <div class="mb-2 text-xs font-semibold text-slate-500">{{ t('workflow.formBuilder.paletteTitle') }}</div>
      <div class="grid grid-cols-2 gap-1.5">
        <button
          v-for="tpl in fieldTemplates"
          :key="tpl.type"
          type="button"
          class="rounded-lg border border-slate-200 bg-slate-50/70 px-2 py-2 text-left text-xs text-slate-700 transition hover:border-blue-400 hover:bg-blue-50"
          @click="addField(tpl)"
        >
          {{ tpl.label }}
        </button>
      </div>
    </aside>

    <!-- 中栏：字段清单 / 实时单据预览 -->
    <main class="flex-1 overflow-y-auto p-5">
      <div class="mx-auto max-w-3xl">
        <div class="mb-3 flex items-center justify-between">
          <span class="text-xs font-medium text-slate-500">{{ t('workflow.formBuilder.fieldCount', { count: fields.length }) }}</span>
          <el-button size="small" :type="previewMode ? 'primary' : 'default'" :icon="View" @click="previewMode = !previewMode">
            {{ previewMode ? t('workflow.formBuilder.backToEdit') : t('workflow.formBuilder.previewDoc') }}
          </el-button>
        </div>

        <WorkflowDocument
          v-if="previewMode"
          v-model="previewData"
          :fields="fields"
          mode="create"
          :applicant="{ name: t('workflow.formBuilder.sampleApplicant'), deptName: t('workflow.formBuilder.sampleDept') }"
        />

        <div v-else class="space-y-2">
          <el-empty v-if="fields.length === 0" :description="t('workflow.formBuilder.emptyFields')" />
          <div
            v-for="(f, idx) in fields"
            :key="f.key + '_' + idx"
            class="flex cursor-pointer items-center justify-between rounded-xl border bg-white px-4 py-3 transition"
            :class="selectedIdx === idx ? 'border-blue-500 ring-2 ring-blue-100' : 'border-slate-200 hover:border-slate-300'"
            @click="selectedIdx = idx"
          >
            <div class="min-w-0 flex-1">
              <div class="flex items-center gap-2">
                <span class="text-sm font-semibold text-slate-800">{{ f.label }}</span>
                <el-tag size="small" effect="plain">{{ f.type }}</el-tag>
                <span class="font-mono text-xs text-slate-400">{{ f.key }}</span>
                <el-tag v-if="f.preload?.key" size="small" type="success" effect="plain">{{ t('workflow.formBuilder.tagPreload') }}</el-tag>
                <el-tag v-if="f.sumFrom" size="small" type="warning" effect="plain">{{ t('workflow.formBuilder.tagSum') }}</el-tag>
              </div>
              <div class="mt-0.5 text-xs text-slate-400">
                {{ t('workflow.formBuilder.groupMeta', { group: f.group || t('workflow.doc.defaultGroup'), req: f.required ? t('workflow.formBuilder.required') : t('workflow.formBuilder.optional') }) }}
              </div>
            </div>
            <div v-if="!readonly" class="flex items-center gap-1" @click.stop>
              <el-button size="small" text :icon="ArrowUp" :disabled="idx === 0" @click="moveField(idx, -1)" />
              <el-button size="small" text :icon="ArrowDown" :disabled="idx === fields.length - 1" @click="moveField(idx, 1)" />
              <el-button size="small" text type="danger" :icon="Delete" @click="removeField(idx)" />
            </div>
          </div>
        </div>
      </div>
    </main>

    <!-- 右栏：当前字段属性面板 -->
    <aside v-if="current" class="w-80 shrink-0 overflow-y-auto border-l border-slate-200 bg-white p-4">
      <div class="mb-3 text-sm font-semibold text-slate-800">{{ t('workflow.formBuilder.propsTitle') }}</div>
      <el-form label-position="top" size="small" :disabled="readonly">
        <el-form-item :label="t('workflow.formBuilder.fieldKey')">
          <el-input :model-value="current.key" @update:model-value="(v: string) => patchCurrent({ key: v })" />
        </el-form-item>
        <el-form-item :label="t('workflow.formBuilder.fieldLabel')">
          <el-input :model-value="current.label" @update:model-value="(v: string) => patchCurrent({ label: v })" />
        </el-form-item>
        <div class="grid grid-cols-2 gap-2">
          <el-form-item :label="t('workflow.formBuilder.headerGroup')">
            <el-input :model-value="current.group || ''" @update:model-value="(v: string) => patchCurrent({ group: v })" />
          </el-form-item>
          <el-form-item :label="t('workflow.formBuilder.colSpan')">
            <el-select :model-value="current.span || 1" @update:model-value="(v: any) => patchCurrent({ span: v })">
              <el-option :label="t('workflow.formBuilder.halfRow')" :value="1" />
              <el-option :label="t('workflow.formBuilder.fullRow')" :value="2" />
            </el-select>
          </el-form-item>
        </div>
        <div class="mb-3 flex flex-wrap gap-4">
          <el-checkbox :model-value="Boolean(current.required)" @update:model-value="(v: any) => patchCurrent({ required: Boolean(v) })">
            {{ t('workflow.formBuilder.required') }}
          </el-checkbox>
          <el-checkbox :model-value="Boolean(current.readonly)" @update:model-value="(v: any) => patchCurrent({ readonly: Boolean(v) })">
            {{ t('workflow.formBuilder.readonly') }}
          </el-checkbox>
          <el-checkbox :model-value="Boolean(current.hidden)" @update:model-value="(v: any) => patchCurrent({ hidden: Boolean(v) })">
            {{ t('workflow.formBuilder.hidden') }}
          </el-checkbox>
        </div>

        <!-- 下拉 / 单选 / 多选的可选项配置 -->
        <template v-if="current.type === 'select' || current.type === 'radio' || current.type === 'checkbox'">
          <el-divider content-position="left">{{ t('workflow.formBuilder.optionsTitle') }}</el-divider>
          <div class="mb-2 flex justify-end">
            <el-button size="small" type="primary" link :icon="Plus" @click="addOptionItem">{{ t('workflow.formBuilder.addOption') }}</el-button>
          </div>
          <div
            v-for="(opt, oIdx) in current.options || []"
            :key="oIdx"
            class="mb-1.5 flex items-center gap-1.5"
          >
            <el-input
              :model-value="opt.label"
              :placeholder="t('workflow.formBuilder.optionLabelPlaceholder')"
              @update:model-value="(v: string) => updateOptionItem(oIdx, { label: v })"
            />
            <el-input
              :model-value="opt.value"
              :placeholder="t('workflow.formBuilder.optionValuePlaceholder')"
              @update:model-value="(v: string) => updateOptionItem(oIdx, { value: v })"
            />
            <el-button text type="danger" :icon="Delete" @click="removeOptionItem(oIdx)" />
          </div>
        </template>

        <el-form-item v-if="current.type === 'number' || current.type === 'money' || current.type === 'metric'" :label="t('workflow.formBuilder.unitLabel')">
          <el-input :model-value="current.unit || ''" @update:model-value="(v: string) => patchCurrent({ unit: v })" />
        </el-form-item>

        <el-form-item v-if="current.type === 'number' || current.type === 'money'" :label="t('workflow.formBuilder.sumFromLabel')">
          <el-input :model-value="current.sumFrom || ''" :placeholder="t('workflow.formBuilder.sumFromPlaceholder')" @update:model-value="(v: string) => patchCurrent({ sumFrom: v })" />
        </el-form-item>

        <!-- 预加载数据绑定 -->
        <el-divider content-position="left">{{ t('workflow.formBuilder.preloadSection') }}</el-divider>
        <el-form-item :label="t('workflow.formBuilder.dataLoaderLabel')">
          <el-select
            :model-value="current.preload?.key || ''"
            clearable
            filterable
            allow-create
            :placeholder="t('workflow.formBuilder.noPreload')"
            class="w-full"
            @update:model-value="(v: any) => patchCurrent({ preload: v ? { key: v, snapshotOnSubmit: true } : undefined })"
          >
            <el-option v-for="dl in dataLoaders" :key="dl.key" :label="`${dl.name} (${dl.key})`" :value="dl.key" />
          </el-select>
        </el-form-item>
        <template v-if="current.preload?.key">
          <el-form-item :label="t('workflow.formBuilder.extractPathLabel')">
            <el-select
              v-if="activeLoader?.outputFields?.length"
              :model-value="current.preload.path || ''"
              clearable
              filterable
              allow-create
              class="w-full"
              @update:model-value="(v: any) => patchCurrent({ preload: { ...current!.preload!, path: v } })"
            >
              <el-option v-for="of in activeLoader.outputFields" :key="of.key" :label="`${of.label} (${of.key})`" :value="of.key" />
            </el-select>
            <el-input
              v-else
              :model-value="current.preload.path || ''"
              :placeholder="t('workflow.formBuilder.extractPathPlaceholder')"
              @update:model-value="(v: string) => patchCurrent({ preload: { ...current!.preload!, path: v } })"
            />
          </el-form-item>
          <el-checkbox
            :model-value="Boolean(current.preload.snapshotOnSubmit)"
            @update:model-value="(v: any) => patchCurrent({ preload: { ...current!.preload!, snapshotOnSubmit: Boolean(v) } })"
          >
            {{ t('workflow.formBuilder.snapshotOnSubmit') }}
          </el-checkbox>
        </template>

        <!-- 明细子表列配置 -->
        <template v-if="current.type === 'subtable'">
          <el-divider content-position="left">{{ t('workflow.formBuilder.subtableColsTitle') }}</el-divider>
          <div class="mb-2 flex justify-end">
            <el-button size="small" type="primary" link :icon="Plus" @click="addSubCol">{{ t('workflow.formBuilder.addCol') }}</el-button>
          </div>
          <div
            v-for="(col, cIdx) in current.columns || []"
            :key="cIdx"
            class="mb-2 space-y-1.5 rounded-lg border border-slate-200 bg-slate-50 p-2"
          >
            <div class="flex gap-1.5">
              <el-input :model-value="col.key" placeholder="key" @update:model-value="(v: string) => updateSubCol(cIdx, { key: v })" />
              <el-input :model-value="col.label" :placeholder="t('workflow.formBuilder.colLabelPlaceholder')" @update:model-value="(v: string) => updateSubCol(cIdx, { label: v })" />
              <el-button text type="danger" :icon="Delete" @click="removeSubCol(cIdx)" />
            </div>
            <div class="flex gap-1.5">
              <el-select :model-value="col.type" class="w-28" @update:model-value="(v: any) => updateSubCol(cIdx, { type: v })">
                <el-option :label="t('workflow.formBuilder.colTypeText')" value="text" />
                <el-option :label="t('workflow.formBuilder.colTypeNumber')" value="number" />
                <el-option :label="t('workflow.formBuilder.colTypeMoney')" value="money" />
                <el-option :label="t('workflow.formBuilder.colTypeDate')" value="date" />
                <el-option :label="t('workflow.formBuilder.colTypeSelect')" value="select" />
              </el-select>
              <el-input
                :model-value="col.formula || ''"
                :placeholder="t('workflow.formBuilder.formulaPlaceholder')"
                class="flex-1"
                @update:model-value="(v: string) => updateSubCol(cIdx, { formula: v })"
              />
            </div>
          </div>
        </template>
      </el-form>
    </aside>
  </div>
</template>
