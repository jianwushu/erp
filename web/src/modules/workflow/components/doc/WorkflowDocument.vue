<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { Refresh } from '@element-plus/icons-vue'
import {
  executePreload,
  type DeptOption,
  type FieldPerm,
  type FormField,
  type UserOption,
} from '@/modules/workflow/api'
import AttachmentField from './AttachmentField.vue'
import SubTableField from './SubTableField.vue'
import { formatDateTime } from '@/utils/time'

export interface ApplicantMeta {
  name: string
  deptName?: string
  instNo?: string
  startedAt?: string
  status?: string
  bizType?: string
}

const props = withDefaults(
  defineProps<{
    fields: FormField[]
    modelValue: Record<string, any>
    mode?: 'create' | 'approve' | 'view'
    fieldPerms?: Record<string, FieldPerm>
    applicant?: ApplicantMeta | null
    defCode?: string
    bizType?: string
    instanceId?: string
    users?: UserOption[]
    depts?: DeptOption[]
  }>(),
  {
    mode: 'view',
    fieldPerms: () => ({}),
    applicant: null,
    defCode: '',
    bizType: '',
    instanceId: '',
    users: () => [],
    depts: () => [],
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: Record<string, any>): void
}>()

const preloadLoading = ref<Record<string, boolean>>({})
const preloadErrors = ref<Record<string, string>>({})

function isFieldHidden(f: FormField): boolean {
  if (props.mode === 'approve' && props.fieldPerms?.[f.key] === 'hide') return true
  if (f.visibleWhen) {
    const cur = props.modelValue?.[f.visibleWhen.field]
    const target = f.visibleWhen.value
    switch (f.visibleWhen.operator) {
      case 'eq':
      case '==':
        return String(cur ?? '') !== String(target ?? '')
      case 'ne':
      case '!=':
        return String(cur ?? '') === String(target ?? '')
      case 'gt':
      case '>':
        return !(Number(cur) > Number(target))
      case 'gte':
      case '>=':
        return !(Number(cur) >= Number(target))
      case 'lt':
      case '<':
        return !(Number(cur) < Number(target))
      case 'lte':
      case '<=':
        return !(Number(cur) <= Number(target))
    }
  }
  return false
}

function isFieldReadonly(f: FormField): boolean {
  if (props.mode === 'view' || f.readonly || f.type === 'metric' || !!f.sumFrom) return true
  if (props.mode === 'approve') {
    return props.fieldPerms?.[f.key] !== 'edit'
  }
  return false
}

const visibleFields = computed(() => props.fields.filter((f) => !isFieldHidden(f)))
const metricFields = computed(() => visibleFields.value.filter((f) => f.type === 'metric'))
const subtableFields = computed(() => visibleFields.value.filter((f) => f.type === 'subtable'))
const attachmentFields = computed(() => visibleFields.value.filter((f) => f.type === 'attachment'))
const headerGroups = computed(() => {
  const normals = visibleFields.value.filter(
    (f) => f.type !== 'metric' && f.type !== 'subtable' && f.type !== 'attachment',
  )
  const groups: { title: string; fields: FormField[] }[] = []
  for (const f of normals) {
    const title = (f.group || '业务表单信息').trim()
    const hit = groups.find((g) => g.title === title)
    if (hit) hit.fields.push(f)
    else groups.push({ title, fields: [f] })
  }
  return groups
})

function setVal(key: string, val: any) {
  const next: Record<string, any> = { ...props.modelValue, [key]: val }
  // 联动更新 sumFrom 汇总字段
  for (const f of props.fields) {
    if (!f.sumFrom) continue
    const [tblKey, colKey] = f.sumFrom.split('.')
    if (tblKey === key && Array.isArray(val)) {
      let sum = 0
      for (const r of val) {
        const n = Number(r?.[colKey])
        if (Number.isFinite(n)) sum += n
      }
      next[f.key] = Number(sum.toFixed(f.precision ?? 2))
    }
  }
  emit('update:modelValue', next)

  // 触发依赖该字段的预加载数据源刷新
  if (props.mode === 'create') {
    const keys = new Set<string>()
    for (const f of props.fields) {
      if (f.preload?.key && f.preload.triggerFields?.includes(key)) {
        keys.add(f.preload.key)
      }
    }
    if (keys.size > 0) loadPreloads(Array.from(keys), next)
  }
}

function extractPath(obj: Record<string, any> | undefined, path?: string): any {
  if (!obj) return undefined
  if (!path) return obj
  if (path in obj) return obj[path]
  return path.split('.').reduce<any>((acc, k) => (acc && typeof acc === 'object' ? acc[k] : undefined), obj)
}

async function loadPreloads(keys: string[], formDataSnapshot?: Record<string, any>) {
  if (!keys.length) return
  for (const k of keys) {
    preloadLoading.value[k] = true
    preloadErrors.value[k] = ''
  }
  try {
    const items = await executePreload({
      defCode: props.defCode,
      bizType: props.bizType,
      keys,
      formData: formDataSnapshot || props.modelValue,
    })
    const patch: Record<string, any> = { ...(formDataSnapshot || props.modelValue) }
    let changed = false
    for (const it of items || []) {
      preloadLoading.value[it.key] = false
      if (it.error) {
        preloadErrors.value[it.key] = it.error
        continue
      }
      for (const f of props.fields) {
        if (f.preload?.key === it.key) {
          const v = extractPath(it.data, f.preload.path)
          if (v !== undefined) {
            patch[f.key] = v
            changed = true
          }
        }
      }
    }
    if (changed) emit('update:modelValue', patch)
  } catch (e: any) {
    for (const k of keys) {
      preloadLoading.value[k] = false
      preloadErrors.value[k] = e?.message || '预加载失败'
    }
  }
}

function initPreloads() {
  if (props.mode !== 'create') return
  const keys = Array.from(new Set(props.fields.map((f) => f.preload?.key).filter(Boolean) as string[]))
  if (keys.length) loadPreloads(keys)
}

onMounted(initPreloads)
watch(() => props.fields, initPreloads)

function isUnregisteredPreloadError(msg?: string): boolean {
  return Boolean(msg && (msg.includes('未注册') || msg.includes('尚未注册')))
}

function displayText(f: FormField): string {
  const v = props.modelValue?.[f.key]
  if (v === undefined || v === null || v === '') return '-'
  if (f.type === 'switch') return v ? '是' : '否'
  if (f.type === 'money') return `${f.unit || '¥'} ${v}`
  if (f.type === 'select' || f.type === 'radio') {
    return f.options?.find((o) => o.value === String(v))?.label || String(v)
  }
  if (f.type === 'user') {
    const u = props.users.find((x) => x.id === v)
    return u ? u.nickname || u.username : String(v)
  }
  if (f.type === 'dept') {
    return props.depts.find((x) => x.id === v)?.name || String(v)
  }
  if (Array.isArray(v)) return v.join(' ~ ')
  return f.unit ? `${v} ${f.unit}` : String(v)
}
</script>

<template>
  <div class="space-y-4">
    <!-- 区块 1：申请人信息（标准化固定卡片） -->
    <section v-if="applicant" class="rounded-xl border border-slate-200 bg-white px-5 py-4 shadow-2xs">
      <div class="mb-3 flex items-center justify-between">
        <span class="text-xs font-semibold tracking-wide text-slate-500 uppercase">申请人信息</span>
        <span v-if="applicant.instNo" class="font-mono text-xs text-slate-400">单号：{{ applicant.instNo }}</span>
      </div>
      <div class="grid grid-cols-2 gap-x-6 gap-y-2 text-sm sm:grid-cols-3">
        <div>
          <span class="text-xs text-slate-400">申请人</span>
          <div class="mt-0.5 font-medium text-slate-800">{{ applicant.name || '-' }}</div>
        </div>
        <div>
          <span class="text-xs text-slate-400">所属部门</span>
          <div class="mt-0.5 font-medium text-slate-800">{{ applicant.deptName || '-' }}</div>
        </div>
        <div v-if="applicant.startedAt">
          <span class="text-xs text-slate-400">发起时间</span>
          <div class="mt-0.5 font-medium text-slate-800">{{ formatDateTime(applicant.startedAt) }}</div>
        </div>
      </div>
    </section>

    <!-- 区块 2：预加载指标提示条（如当前剩余年假天数） -->
    <section v-if="metricFields.length > 0" class="grid grid-cols-1 gap-3 sm:grid-cols-3">
      <div
        v-for="m in metricFields"
        :key="m.key"
        class="flex items-center justify-between rounded-xl border border-blue-100 dark:border-slate-700 bg-gradient-to-br from-blue-50/80 to-indigo-50/40 dark:from-slate-800 dark:to-slate-800/80 px-4 py-3"
      >
        <div>
          <div class="text-xs text-slate-500">{{ m.label }}</div>
          <div class="mt-1 flex items-baseline gap-1">
            <span v-if="m.preload?.key && preloadLoading[m.preload.key]" class="text-sm text-slate-400">加载中...</span>
            <span
              v-else-if="m.preload?.key && isUnregisteredPreloadError(preloadErrors[m.preload.key])"
              class="text-xs text-slate-400"
              :title="preloadErrors[m.preload.key]"
            >
              数据源暂未接入
            </span>
            <span v-else-if="m.preload?.key && preloadErrors[m.preload.key]" class="text-xs text-red-500">
              {{ preloadErrors[m.preload.key] }}
            </span>
            <template v-else>
              <span class="text-xl font-bold text-blue-700 dark:text-blue-400">{{ modelValue?.[m.key] ?? '-' }}</span>
              <span v-if="m.unit" class="text-xs text-slate-500">{{ m.unit }}</span>
            </template>
          </div>
        </div>
        <el-button
          v-if="mode === 'create' && m.preload?.key && !isUnregisteredPreloadError(preloadErrors[m.preload.key])"
          size="small"
          text
          :icon="Refresh"
          :loading="preloadLoading[m.preload.key]"
          @click="loadPreloads([m.preload.key])"
        />
      </div>
    </section>

    <!-- 区块 3：业务表单表头信息（按 group 分区） -->
    <section
      v-for="grp in headerGroups"
      :key="grp.title"
      class="rounded-xl border border-slate-200 dark:border-slate-700 bg-white px-3.5 sm:px-5 py-4 shadow-2xs"
    >
      <div class="mb-3.5 flex items-center gap-2 border-b border-slate-100 pb-2">
        <span class="h-3.5 w-1 rounded-full bg-[var(--el-color-primary)]" />
        <span class="text-sm font-semibold text-slate-800">{{ grp.title }}</span>
      </div>

      <div class="grid grid-cols-1 gap-x-5 gap-y-4 sm:grid-cols-2">
        <div
          v-for="f in grp.fields"
          :key="f.key"
          :class="[
            (f.span || 1) >= 2 || f.type === 'textarea' ? 'sm:col-span-2' : '',
            mode === 'approve' && fieldPerms?.[f.key] === 'edit'
              ? 'rounded-lg bg-amber-50/70 dark:bg-amber-950/30 p-2.5 ring-1 ring-amber-200 dark:ring-amber-700/60'
              : '',
          ]"
        >
          <label class="mb-1.5 flex items-center gap-1 text-xs font-medium text-slate-500">
            <span v-if="f.required && !isFieldReadonly(f)" class="text-red-500">*</span>
            <span>{{ f.label }}</span>
            <span v-if="mode === 'approve' && fieldPerms?.[f.key] === 'edit'" class="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] text-amber-700">
              当前节点可编辑
            </span>
          </label>

          <!-- 只读展示 -->
          <div v-if="isFieldReadonly(f)" class="min-h-[32px] rounded-md bg-slate-50/70 dark:bg-slate-800/60 px-3 py-1.5 text-sm text-slate-800">
            {{ displayText(f) }}
          </div>

          <!-- 可编辑控件 -->
          <template v-else>
            <el-input
              v-if="f.type === 'textarea'"
              type="textarea"
              :rows="3"
              :model-value="String(modelValue?.[f.key] ?? '')"
              :placeholder="f.placeholder || `请输入${f.label}`"
              @update:model-value="(v: string) => setVal(f.key, v)"
            />
            <el-input-number
              v-else-if="f.type === 'number' || f.type === 'money'"
              :model-value="modelValue?.[f.key] !== undefined ? Number(modelValue[f.key]) : undefined"
              :precision="f.precision ?? 2"
              :min="f.min"
              :max="f.max"
              :controls="false"
              class="!w-full"
              @update:model-value="(v: number | undefined) => setVal(f.key, v)"
            />
            <el-date-picker
              v-else-if="f.type === 'date'"
              :model-value="modelValue?.[f.key]"
              type="date"
              value-format="YYYY-MM-DD"
              class="!w-full"
              @update:model-value="(v: any) => setVal(f.key, v)"
            />
            <el-date-picker
              v-else-if="f.type === 'datetime'"
              :model-value="modelValue?.[f.key]"
              type="datetime"
              value-format="YYYY-MM-DD HH:mm:ss"
              class="!w-full"
              @update:model-value="(v: any) => setVal(f.key, v)"
            />
            <el-date-picker
              v-else-if="f.type === 'daterange'"
              :model-value="modelValue?.[f.key]"
              type="daterange"
              value-format="YYYY-MM-DD"
              range-separator="至"
              start-placeholder="开始日期"
              end-placeholder="结束日期"
              class="!w-full"
              @update:model-value="(v: any) => setVal(f.key, v)"
            />
            <el-select
              v-else-if="f.type === 'select'"
              :model-value="modelValue?.[f.key]"
              class="w-full"
              :placeholder="f.placeholder || `请选择${f.label}`"
              @update:model-value="(v: any) => setVal(f.key, v)"
            >
              <el-option v-for="o in f.options || []" :key="o.value" :label="o.label" :value="o.value" />
            </el-select>
            <el-radio-group
              v-else-if="f.type === 'radio'"
              :model-value="modelValue?.[f.key]"
              @update:model-value="(v: any) => setVal(f.key, v)"
            >
              <el-radio v-for="o in f.options || []" :key="o.value" :value="o.value">{{ o.label }}</el-radio>
            </el-radio-group>
            <el-checkbox-group
              v-else-if="f.type === 'checkbox'"
              :model-value="Array.isArray(modelValue?.[f.key]) ? modelValue[f.key] : []"
              @update:model-value="(v: any) => setVal(f.key, v)"
            >
              <el-checkbox v-for="o in f.options || []" :key="o.value" :value="o.value">{{ o.label }}</el-checkbox>
            </el-checkbox-group>
            <el-switch
              v-else-if="f.type === 'switch'"
              :model-value="Boolean(modelValue?.[f.key])"
              @update:model-value="(v: any) => setVal(f.key, Boolean(v))"
            />
            <el-select
              v-else-if="f.type === 'user'"
              :model-value="modelValue?.[f.key]"
              filterable
              class="w-full"
              @update:model-value="(v: any) => setVal(f.key, v)"
            >
              <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
            </el-select>
            <el-select
              v-else-if="f.type === 'dept'"
              :model-value="modelValue?.[f.key]"
              filterable
              class="w-full"
              @update:model-value="(v: any) => setVal(f.key, v)"
            >
              <el-option v-for="d in depts" :key="d.id" :label="d.name" :value="d.id" />
            </el-select>
            <el-input
              v-else
              :model-value="String(modelValue?.[f.key] ?? '')"
              :placeholder="f.placeholder || `请输入${f.label}`"
              @update:model-value="(v: string) => setVal(f.key, v)"
            >
              <template v-if="f.unit" #append>{{ f.unit }}</template>
            </el-input>
          </template>
        </div>
      </div>
    </section>

    <!-- 区块 4：明细子表区（独立全宽卡片） -->
    <SubTableField
      v-for="st in subtableFields"
      :key="st.key"
      :field="st"
      :model-value="modelValue?.[st.key]"
      :readonly="isFieldReadonly(st)"
      @update:model-value="(v) => setVal(st.key, v)"
    />

    <!-- 区块 5：附件区（独立卡片） -->
    <section
      v-for="af in attachmentFields"
      :key="af.key"
      class="rounded-xl border border-slate-200 bg-white px-5 py-4 shadow-2xs"
    >
      <div class="mb-3 flex items-center gap-2">
        <span class="h-3.5 w-1 rounded-full bg-indigo-500" />
        <span class="text-sm font-semibold text-slate-800">{{ af.label }}</span>
      </div>
      <AttachmentField
        :model-value="modelValue?.[af.key]"
        :readonly="isFieldReadonly(af)"
        :instance-id="instanceId"
        :max-count="af.maxCount || 5"
        :max-size-m-b="af.maxSizeMB || 20"
        :accept="af.accept || ''"
        @update:model-value="(v) => setVal(af.key, v)"
      />
    </section>
  </div>
</template>
