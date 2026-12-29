<script setup lang="ts">
import { computed, ref } from 'vue'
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

const selectedIdx = ref(0)
const previewMode = ref(false)
const previewData = ref<Record<string, any>>({})

const fields = computed(() => props.modelValue || [])
const current = computed<FormField | null>(() => fields.value[selectedIdx.value] || null)

const fieldTemplates: Array<{ label: string; type: FormField['type']; extra?: Partial<FormField> }> = [
  { label: '单行文本', type: 'text' },
  { label: '多行文本', type: 'textarea', extra: { span: 2 } },
  { label: '数字', type: 'number', extra: { precision: 2 } },
  { label: '金额', type: 'money', extra: { unit: '¥', precision: 2 } },
  { label: '预加载指标', type: 'metric', extra: { readonly: true } },
  { label: '日期', type: 'date' },
  { label: '日期范围', type: 'daterange', extra: { span: 2 } },
  { label: '下拉选择', type: 'select', extra: { options: [{ label: '选项1', value: 'opt1' }] } },
  { label: '单选', type: 'radio', extra: { options: [{ label: '是', value: 'yes' }, { label: '否', value: 'no' }] } },
  { label: '开关', type: 'switch' },
  { label: '人员选择', type: 'user' },
  { label: '部门选择', type: 'dept' },
  { label: '附件上传', type: 'attachment', extra: { maxCount: 5, maxSizeMB: 20, group: '附件材料' } },
  {
    label: '明细子表',
    type: 'subtable',
    extra: {
      minRows: 1,
      maxRows: 100,
      columns: [
        { key: 'name', label: '名称', type: 'text', required: true },
        { key: 'qty', label: '数量', type: 'number', required: true, precision: 2 },
        { key: 'price', label: '单价', type: 'money', required: true, precision: 2 },
        { key: 'subtotal', label: '小计', type: 'money', readonly: true, formula: 'qty * price', precision: 2 },
      ],
    },
  },
]

function addField(tpl: (typeof fieldTemplates)[number]) {
  const next = [...fields.value]
  const idx = next.length + 1
  next.push({
    key: `${tpl.type}_${idx}`,
    label: tpl.label,
    type: tpl.type,
    group: tpl.extra?.group || '业务表单信息',
    span: tpl.extra?.span || 1,
    ...JSON.parse(JSON.stringify(tpl.extra || {})),
  })
  emit('update:modelValue', next)
  selectedIdx.value = next.length - 1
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
  cols.push({ key: `col_${cols.length + 1}`, label: `列 ${cols.length + 1}`, type: 'text' })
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
      <div class="mb-2 text-xs font-semibold text-slate-500">点击添加表单控件</div>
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
          <span class="text-xs font-medium text-slate-500">共 {{ fields.length }} 个表单字段（支持表头分区、明细子表、附件与预加载指标）</span>
          <el-button size="small" :type="previewMode ? 'primary' : 'default'" :icon="View" @click="previewMode = !previewMode">
            {{ previewMode ? '返回编排' : '单据预览' }}
          </el-button>
        </div>

        <WorkflowDocument
          v-if="previewMode"
          v-model="previewData"
          :fields="fields"
          mode="create"
          :applicant="{ name: '示例申请人', deptName: '研发中心' }"
        />

        <div v-else class="space-y-2">
          <el-empty v-if="fields.length === 0" description="点击左侧控件或使用顶部「AI JSON 导入」快速生成表单" />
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
                <el-tag v-if="f.preload?.key" size="small" type="success" effect="plain">预加载</el-tag>
                <el-tag v-if="f.sumFrom" size="small" type="warning" effect="plain">自动汇总</el-tag>
              </div>
              <div class="mt-0.5 text-xs text-slate-400">
                分组：{{ f.group || '业务表单信息' }} · {{ f.required ? '必填' : '选填' }}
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
      <div class="mb-3 text-sm font-semibold text-slate-800">字段属性</div>
      <el-form label-position="top" size="small" :disabled="readonly">
        <el-form-item label="字段键 (key)">
          <el-input :model-value="current.key" @update:model-value="(v: string) => patchCurrent({ key: v })" />
        </el-form-item>
        <el-form-item label="显示标题 (label)">
          <el-input :model-value="current.label" @update:model-value="(v: string) => patchCurrent({ label: v })" />
        </el-form-item>
        <div class="grid grid-cols-2 gap-2">
          <el-form-item label="表头分组">
            <el-input :model-value="current.group || ''" @update:model-value="(v: string) => patchCurrent({ group: v })" />
          </el-form-item>
          <el-form-item label="占列宽度">
            <el-select :model-value="current.span || 1" @update:model-value="(v: any) => patchCurrent({ span: v })">
              <el-option label="半行 (1列)" :value="1" />
              <el-option label="整行 (2列)" :value="2" />
            </el-select>
          </el-form-item>
        </div>
        <div class="mb-3 flex gap-4">
          <el-checkbox :model-value="Boolean(current.required)" @update:model-value="(v: any) => patchCurrent({ required: Boolean(v) })">
            必填
          </el-checkbox>
          <el-checkbox :model-value="Boolean(current.readonly)" @update:model-value="(v: any) => patchCurrent({ readonly: Boolean(v) })">
            只读
          </el-checkbox>
        </div>

        <el-form-item v-if="current.type === 'number' || current.type === 'money' || current.type === 'metric'" label="单位 (如 天 / ¥)">
          <el-input :model-value="current.unit || ''" @update:model-value="(v: string) => patchCurrent({ unit: v })" />
        </el-form-item>

        <el-form-item v-if="current.type === 'number' || current.type === 'money'" label="汇总来源 (sumFrom，如 items.subtotal)">
          <el-input :model-value="current.sumFrom || ''" placeholder="子表key.列key" @update:model-value="(v: string) => patchCurrent({ sumFrom: v })" />
        </el-form-item>

        <!-- 预加载数据绑定 -->
        <el-divider content-position="left">预加载数据绑定</el-divider>
        <el-form-item label="数据源 (DataLoader)">
          <el-select
            :model-value="current.preload?.key || ''"
            clearable
            filterable
            allow-create
            placeholder="不绑定预加载"
            class="w-full"
            @update:model-value="(v: any) => patchCurrent({ preload: v ? { key: v, snapshotOnSubmit: true } : undefined })"
          >
            <el-option v-for="dl in dataLoaders" :key="dl.key" :label="`${dl.name} (${dl.key})`" :value="dl.key" />
          </el-select>
        </el-form-item>
        <template v-if="current.preload?.key">
          <el-form-item label="提取字段路径 (path)">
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
              placeholder="如 remainingDays"
              @update:model-value="(v: string) => patchCurrent({ preload: { ...current!.preload!, path: v } })"
            />
          </el-form-item>
          <el-checkbox
            :model-value="Boolean(current.preload.snapshotOnSubmit)"
            @update:model-value="(v: any) => patchCurrent({ preload: { ...current!.preload!, snapshotOnSubmit: Boolean(v) } })"
          >
            提交时服务端二次拉取固化快照
          </el-checkbox>
        </template>

        <!-- 明细子表列配置 -->
        <template v-if="current.type === 'subtable'">
          <el-divider content-position="left">明细列配置</el-divider>
          <div class="mb-2 flex justify-end">
            <el-button size="small" type="primary" link :icon="Plus" @click="addSubCol">新增列</el-button>
          </div>
          <div
            v-for="(col, cIdx) in current.columns || []"
            :key="cIdx"
            class="mb-2 space-y-1.5 rounded-lg border border-slate-200 bg-slate-50 p-2"
          >
            <div class="flex gap-1.5">
              <el-input :model-value="col.key" placeholder="key" @update:model-value="(v: string) => updateSubCol(cIdx, { key: v })" />
              <el-input :model-value="col.label" placeholder="列名" @update:model-value="(v: string) => updateSubCol(cIdx, { label: v })" />
              <el-button text type="danger" :icon="Delete" @click="removeSubCol(cIdx)" />
            </div>
            <div class="flex gap-1.5">
              <el-select :model-value="col.type" class="w-28" @update:model-value="(v: any) => updateSubCol(cIdx, { type: v })">
                <el-option label="文本" value="text" />
                <el-option label="数字" value="number" />
                <el-option label="金额" value="money" />
                <el-option label="日期" value="date" />
                <el-option label="下拉" value="select" />
              </el-select>
              <el-input
                :model-value="col.formula || ''"
                placeholder="公式如 qty * price"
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
