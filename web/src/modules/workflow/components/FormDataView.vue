<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import {
  listDeptOptions,
  listUserOptions,
  normalizeFieldOptions,
  type DeptOption,
  type FormField,
  type UserOption,
} from '@/modules/workflow/api'

const props = withDefaults(
  defineProps<{
    schema?: FormField[]
    data?: Record<string, any>
    users?: UserOption[]
    depts?: DeptOption[]
    columns?: number
  }>(),
  {
    schema: () => [],
    data: () => ({}),
    users: () => [],
    depts: () => [],
    columns: 2,
  },
)

const { t } = useI18n()
const internalUsers = ref<UserOption[]>([])
const internalDepts = ref<DeptOption[]>([])

const effectiveUsers = computed(() => (props.users.length > 0 ? props.users : internalUsers.value))
const effectiveDepts = computed(() => (props.depts.length > 0 ? props.depts : internalDepts.value))

const needsUsers = computed(() => props.schema.some((f) => f.type === 'user'))
const needsDepts = computed(() => props.schema.some((f) => f.type === 'dept'))

const userMap = computed(() => {
  const m = new Map<string, string>()
  for (const u of effectiveUsers.value) {
    m.set(u.id, u.nickname || u.username)
  }
  return m
})

const deptMap = computed(() => {
  const m = new Map<string, string>()
  for (const d of effectiveDepts.value) {
    m.set(d.id, d.name)
  }
  return m
})

let usersLoaded = false
let deptsLoaded = false

async function ensureRefsLoaded() {
  const tasks: Promise<void>[] = []
  if (needsUsers.value && props.users.length === 0 && !usersLoaded) {
    usersLoaded = true
    tasks.push(
      listUserOptions()
        .then((res) => {
          internalUsers.value = res || []
        })
        .catch(() => {
          usersLoaded = false
        }),
    )
  }
  if (needsDepts.value && props.depts.length === 0 && !deptsLoaded) {
    deptsLoaded = true
    tasks.push(
      listDeptOptions()
        .then((res) => {
          internalDepts.value = res || []
        })
        .catch(() => {
          deptsLoaded = false
        }),
    )
  }
  if (tasks.length > 0) await Promise.all(tasks)
}

watch(
  () => [needsUsers.value, needsDepts.value],
  () => {
    void ensureRefsLoaded()
  },
  { immediate: true },
)

const COMMON_ENUM_LABELS: Record<string, Record<string, string>> = {
  scope: {
    supplier: '供应商专属',
    general: '通用价目表',
    customer: '客户专属',
  },
  priceType: {
    purchase: '采购价',
    outsource: '委外价',
    vmi: 'VMI 价',
  },
  sourceChannel: {
    manual: '手工创建',
    push: '单据下推',
    import: 'Excel 导入',
    mcp: 'AI / MCP 创建',
    api: '接口创建',
  },
}

const groupedFields = computed(() => {
  const sorted = [...props.schema].sort((a, b) => (a.sort ?? 0) - (b.sort ?? 0))
  const groups: Array<{ title: string; fields: FormField[] }> = []
  const idxMap = new Map<string, number>()
  for (const f of sorted) {
    const title = (f.group || '').trim()
    let idx = idxMap.get(title)
    if (idx === undefined) {
      idx = groups.length
      idxMap.set(title, idx)
      groups.push({ title, fields: [] })
    }
    groups[idx].fields.push(f)
  }
  return groups
})

const extraEntries = computed(() => {
  const covered = new Set(props.schema.map((f) => f.key))
  const entries = Object.entries(props.data || {})
  return entries.filter(([k]) => !covered.has(k))
})

function isEmptyVal(val: any): boolean {
  return val === null || val === undefined || val === ''
}

function isUuidLike(val: any): boolean {
  return (
    typeof val === 'string' &&
    /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(val.trim())
  )
}

function formatNumberVal(val: any, precision?: number, thousand = false): string {
  const n = Number(val)
  if (!Number.isFinite(n)) return String(val)
  const digits = precision ?? (thousand ? 2 : undefined)
  return n.toLocaleString(undefined, {
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  })
}

function formatValue(field: FormField): string {
  const raw = props.data?.[field.key]
  if (isEmptyVal(raw)) return '-'
  switch (field.type) {
    case 'money': {
      const formatted = formatNumberVal(raw, field.precision ?? 2, true)
      return field.unit ? `${field.unit} ${formatted}` : formatted
    }
    case 'number': {
      const formatted = formatNumberVal(raw, field.precision, false)
      return field.unit ? `${formatted} ${field.unit}` : formatted
    }
    case 'select': {
      const opts = normalizeFieldOptions(field.options)
      const hit = opts.find((o) => o.value === String(raw))
      return hit ? hit.label : String(raw)
    }
    case 'user':
      return userMap.value.get(String(raw)) || (isUuidLike(raw) ? '-' : String(raw))
    case 'dept':
      return deptMap.value.get(String(raw)) || (isUuidLike(raw) ? '-' : String(raw))
    case 'switch':
      return raw === true || raw === 'true' || raw === 1 ? t('workflow.formView.yes') : t('workflow.formView.no')
    case 'date':
    case 'datetime':
    case 'textarea':
    case 'text':
    default: {
      if (typeof raw === 'object') return JSON.stringify(raw)
      const str = String(raw)
      const enumMap = COMMON_ENUM_LABELS[field.key]
      if (enumMap && enumMap[str]) return enumMap[str]
      return str
    }
  }
}

function fieldSpan(field: FormField): number {
  if (field.type === 'textarea') return props.columns
  if (field.span && field.span > 0) return Math.min(field.span, props.columns)
  return 1
}

function formatExtraVal(v: any): string {
  if (isEmptyVal(v)) return '-'
  if (typeof v === 'object') return JSON.stringify(v)
  if (isUuidLike(v)) return '-'
  return String(v)
}
</script>

<template>
  <div class="space-y-3">
    <div v-for="(grp, gIdx) in groupedFields" :key="grp.title || gIdx">
      <div v-if="grp.title" class="text-xs font-semibold text-slate-500 mb-1.5">{{ grp.title }}</div>
      <el-descriptions :column="columns" border size="small">
        <el-descriptions-item
          v-for="field in grp.fields"
          :key="field.key"
          :label="field.label"
          :span="fieldSpan(field)"
        >
          <DictTag
            v-if="field.type === 'dict' && field.dictCode && !isEmptyVal(data?.[field.key])"
            :code="field.dictCode"
            :value="String(data?.[field.key])"
          />
          <el-tag
            v-else-if="field.type === 'switch' && !isEmptyVal(data?.[field.key])"
            size="small"
            :type="data?.[field.key] === true || data?.[field.key] === 'true' || data?.[field.key] === 1 ? 'success' : 'info'"
          >
            {{ formatValue(field) }}
          </el-tag>
          <span v-else class="whitespace-pre-wrap break-all">{{ formatValue(field) }}</span>
        </el-descriptions-item>
      </el-descriptions>
    </div>

    <el-collapse v-if="extraEntries.length > 0 && schema.length > 0">
      <el-collapse-item :title="t('workflow.formView.otherInfo')" name="extra">
        <el-descriptions :column="columns" border size="small">
          <el-descriptions-item v-for="[k, v] in extraEntries" :key="k" :label="k">
            <span class="break-all">{{ formatExtraVal(v) }}</span>
          </el-descriptions-item>
        </el-descriptions>
      </el-collapse-item>
    </el-collapse>

    <el-descriptions v-else-if="extraEntries.length > 0" :column="columns" border size="small">
      <el-descriptions-item v-for="[k, v] in extraEntries" :key="k" :label="k">
        <span class="break-all">{{ formatExtraVal(v) }}</span>
      </el-descriptions-item>
    </el-descriptions>
  </div>
</template>
