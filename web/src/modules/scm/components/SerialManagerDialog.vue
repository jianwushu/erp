<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  appendSerialPool,
  fetchSerialPoolCsvBlob,
  importSerialPool,
  listInStockSerialOptions,
  listSerialPool,
  pickInStockSerials,
  removeSerialPoolItems,
  validateSerialPool,
  type InStockSerialOption,
  type SerialValidationIssue,
} from '@/modules/scm/inv/api'

const props = withDefaults(
  defineProps<{
    visible: boolean
    poolId?: string | null
    legacySerialNos?: string[]
    itemId?: string
    warehouseId?: string
    qty?: string | number
    direction?: 'in' | 'out'
    readonly?: boolean
    /** 同单其他明细行已占用的序列号池 ID（防止跨行重复录入） */
    excludePoolIds?: Array<string | null | undefined>
    /** 同单其他明细行已占用的旧数组序列号（防止跨行重复录入） */
    excludeSerialNos?: string[]
    /** 来源单据已发序列号候选列表（如销售退货单勾选原出库单已发序列号） */
    sourceSerialNos?: string[]
  }>(),
  {
    poolId: null,
    legacySerialNos: () => [],
    itemId: '',
    warehouseId: '',
    qty: 0,
    direction: 'in',
    readonly: false,
    excludePoolIds: () => [],
    excludeSerialNos: () => [],
    sourceSerialNos: () => [],
  },
)

const emit = defineEmits<{
  'update:visible': [val: boolean]
  change: [payload: { poolId: string | null; count: number; preview: string[]; migratedLegacy?: boolean }]
}>()

const { t } = useI18n()

function createUuid(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = (Math.random() * 16) | 0
    const v = c === 'x' ? r : (r & 0x3) | 0x8
    return v.toString(16)
  })
}

const activeTab = ref<'source' | 'scan' | 'import' | 'stock'>('scan')
const currentPoolId = ref<string | null>(null)
const poolTotal = ref(0)
const preview = ref<string[]>([])

// 已录列表分页
const listLoading = ref(false)
const listKeyword = ref('')
const listPage = ref(1)
const listPageSize = ref(50)
const listTotal = ref(0)
const listRows = ref<string[]>([])
const selectedRows = ref<string[]>([])

// 扫码 & 批量粘贴
const scanInputRef = ref<{ focus?: () => void } | null>(null)
const scanCode = ref('')
const pasteText = ref('')
const submitting = ref(false)

// 文件导入
const fileInputRef = ref<HTMLInputElement | null>(null)
const importing = ref(false)

// 原单已发选号（退货入库等来源单据候选模式）
const sourceKeyword = ref('')
const sourceSelected = ref<string[]>([])
const enteredSerialSet = computed(() => new Set(listRows.value))
const filteredSourceRows = computed(() => {
  const kw = sourceKeyword.value.trim().toLowerCase()
  const excluded = otherSerialSet.value
  return (props.sourceSerialNos || [])
    .filter((sn) => !excluded.has(sn) && (!kw || sn.toLowerCase().includes(kw)))
    .map((serialNo) => ({
      serialNo,
      entered: enteredSerialSet.value.has(serialNo),
    }))
})

function handleSourceSelectionChange(rows: Array<{ serialNo: string }>) {
  sourceSelected.value = rows.map((r) => r.serialNo)
}

function isSourceRowSelectable(row: { entered: boolean }) {
  return !row.entered
}

async function handlePickSelectedSource(serials?: string[]) {
  const targets = (serials ?? sourceSelected.value).filter((s) => !otherSerialSet.value.has(s))
  if (!targets.length || submitting.value) return
  submitting.value = true
  try {
    const pid = await ensurePoolId()
    const res = await appendSerialPool(pid, {
      serialNos: targets,
      excludePoolIds: otherPoolIds.value.length ? otherPoolIds.value : undefined,
    })
    poolTotal.value = res.total
    preview.value = res.preview || []
    sourceSelected.value = []
    notifyParent(false)
    if (res.added > 0) {
      ElMessage.success(`已加入 ${res.added} 个原单序列号（当前共 ${res.total} 个）`)
    } else {
      ElMessage.info('所选序列号均已在当前列表中')
    }
    listPage.value = 1
    await loadPoolPage()
  } finally {
    submitting.value = false
  }
}

// 在库选号（出库模式）
const stockLoading = ref(false)
const stockKeyword = ref('')
const stockPage = ref(1)
const stockPageSize = ref(50)
const stockTotal = ref(0)
const stockRows = ref<InStockSerialOption[]>([])
const stockSelected = ref<string[]>([])
const fifoCount = ref<number>(0)

// 预校验结果
const validating = ref(false)
const validationResult = ref<{
  valid: boolean
  total: number
  errorCount: number
  errors: SerialValidationIssue[]
} | null>(null)

const qtyNum = computed(() => {
  const n = Number(props.qty || 0)
  return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0
})

const remainNeed = computed(() => Math.max(0, qtyNum.value - poolTotal.value))

const isCountMatched = computed(() => qtyNum.value > 0 && poolTotal.value === qtyNum.value)

const isLegacyOnly = computed(() => !currentPoolId.value && props.legacySerialNos.length > 0)

const otherPoolIds = computed(() =>
  Array.from(
    new Set(
      (props.excludePoolIds || []).filter((id): id is string => Boolean(id) && id !== currentPoolId.value),
    ),
  ),
)

const otherSerialSet = computed(
  () => new Set((props.excludeSerialNos || []).map((s) => s.trim()).filter(Boolean)),
)

function formatConflictSuffix(res: { conflicts?: number; conflictPreview?: string[] }): string {
  if (!res.conflicts) return ''
  const previewStr = res.conflictPreview?.length
    ? t('scm.serialManager.previewWrap', { list: res.conflictPreview.join(', ') })
    : ''
  return t('scm.serialManager.conflictSuffix', { count: res.conflicts, preview: previewStr })
}

function notifyParent(migratedLegacy = false) {
  emit('change', {
    poolId: currentPoolId.value,
    count: poolTotal.value,
    preview: preview.value,
    migratedLegacy,
  })
}

/** 确保存在可用的 poolId；若此前是旧数组数据则自动迁入池中。 */
async function ensurePoolId(): Promise<string> {
  if (currentPoolId.value) return currentPoolId.value
  const newId = createUuid()
  currentPoolId.value = newId
  let migrated = false
  if (props.legacySerialNos.length > 0) {
    const res = await appendSerialPool(newId, { serialNos: props.legacySerialNos })
    poolTotal.value = res.total
    preview.value = res.preview || []
    migrated = true
  }
  notifyParent(migrated)
  return newId
}

async function loadPoolPage() {
  validationResult.value = null
  if (isLegacyOnly.value) {
    const kw = listKeyword.value.trim().toLowerCase()
    const filtered = kw
      ? props.legacySerialNos.filter((sn) => sn.toLowerCase().includes(kw))
      : props.legacySerialNos
    poolTotal.value = props.legacySerialNos.length
    preview.value = props.legacySerialNos.slice(0, 3)
    listTotal.value = filtered.length
    const start = (listPage.value - 1) * listPageSize.value
    listRows.value = filtered.slice(start, start + listPageSize.value)
    return
  }
  if (!currentPoolId.value) {
    poolTotal.value = 0
    preview.value = []
    listTotal.value = 0
    listRows.value = []
    return
  }
  listLoading.value = true
  try {
    const res = await listSerialPool(currentPoolId.value, {
      keyword: listKeyword.value.trim() || undefined,
      page: listPage.value,
      pageSize: listPageSize.value,
    })
    listRows.value = res.list || []
    listTotal.value = res.total || 0
    poolTotal.value = res.poolTotal || 0
    preview.value = res.preview || []
    notifyParent(false)
  } finally {
    listLoading.value = false
  }
}

async function loadStockOptions() {
  if (props.direction !== 'out' || !props.itemId) return
  stockLoading.value = true
  try {
    const res = await listInStockSerialOptions({
      warehouseId: props.warehouseId || undefined,
      itemId: props.itemId,
      keyword: stockKeyword.value.trim() || undefined,
      excludePoolId: currentPoolId.value || undefined,
      excludePoolIds: otherPoolIds.value.length ? otherPoolIds.value : undefined,
      page: stockPage.value,
      pageSize: stockPageSize.value,
    })
    const excluded = otherSerialSet.value
    stockRows.value = excluded.size
      ? (res.list || []).filter((r) => !excluded.has(r.serialNo))
      : res.list || []
    stockTotal.value = res.total || 0
  } finally {
    stockLoading.value = false
  }
}

watch(
  () => props.visible,
  (open) => {
    if (!open) return
    currentPoolId.value = props.poolId || null
    activeTab.value = props.sourceSerialNos.length > 0 ? 'source' : props.direction === 'out' ? 'stock' : 'scan'
    sourceKeyword.value = ''
    sourceSelected.value = []
    listKeyword.value = ''
    listPage.value = 1
    selectedRows.value = []
    scanCode.value = ''
    pasteText.value = ''
    stockKeyword.value = ''
    stockPage.value = 1
    stockSelected.value = []
    validationResult.value = null
    void loadPoolPage().then(() => {
      fifoCount.value = remainNeed.value || 1
      if (props.direction === 'out' && !props.readonly) {
        void loadStockOptions()
      }
    })
  },
)

watch(activeTab, (tab) => {
  if (tab === 'stock' && props.direction === 'out' && !props.readonly) {
    void loadStockOptions()
  }
})

async function handleScanEnter() {
  const code = scanCode.value.trim()
  if (!code || submitting.value) return
  if (otherSerialSet.value.has(code)) {
    ElMessage.warning(t('scm.serialManager.msgConflictSkipped', { code }))
    scanCode.value = ''
    await nextTick()
    scanInputRef.value?.focus?.()
    return
  }
  submitting.value = true
  try {
    const pid = await ensurePoolId()
    const res = await appendSerialPool(pid, {
      serialNos: [code],
      excludePoolIds: otherPoolIds.value.length ? otherPoolIds.value : undefined,
    })
    poolTotal.value = res.total
    preview.value = res.preview || []
    notifyParent(false)
    if (res.added > 0) {
      ElMessage.success(t('scm.serialManager.msgScanAdded', { code, total: res.total }))
    } else if (res.conflicts && res.conflicts > 0) {
      ElMessage.warning(t('scm.serialManager.msgConflictAutoSkipped', { code }))
    } else if (res.duplicates > 0) {
      ElMessage.warning(t('scm.serialManager.msgDuplicateAutoSkipped', { code }))
    } else if (res.invalid > 0) {
      ElMessage.warning(t('scm.serialManager.msgTooLongIgnored'))
    }
    scanCode.value = ''
    listPage.value = 1
    await loadPoolPage()
    if (props.direction === 'out') {
      await loadStockOptions()
    }
    await nextTick()
    scanInputRef.value?.focus?.()
  } finally {
    submitting.value = false
  }
}

async function handlePasteAppend() {
  const text = pasteText.value.trim()
  if (!text || submitting.value) return
  submitting.value = true
  try {
    const pid = await ensurePoolId()
    const rawTokens = text
      .split(/[\r\n,，;；\t ]+/)
      .map((s) => s.trim())
      .filter(Boolean)
    const excluded = otherSerialSet.value
    const allowedTokens = excluded.size ? rawTokens.filter((s) => !excluded.has(s)) : rawTokens
    const localConflicts = rawTokens.length - allowedTokens.length
    if (!allowedTokens.length) {
      ElMessage.warning(t('scm.serialManager.msgAllConflicts', { count: localConflicts }))
      pasteText.value = ''
      return
    }
    const res = await appendSerialPool(pid, {
      serialNos: allowedTokens,
      excludePoolIds: otherPoolIds.value.length ? otherPoolIds.value : undefined,
    })
    poolTotal.value = res.total
    preview.value = res.preview || []
    notifyParent(false)
    const totalConflicts = (res.conflicts || 0) + localConflicts
    const conflictSuffix = totalConflicts
      ? formatConflictSuffix({ conflicts: totalConflicts, conflictPreview: res.conflictPreview })
      : ''
    ElMessage.success(
      t('scm.serialManager.msgPasteDone', {
        added: res.added,
        dup: res.duplicates ? t('scm.serialManager.dupSkippedSuffix', { count: res.duplicates }) : '',
        conflict: conflictSuffix,
        invalid: res.invalid ? t('scm.serialManager.invalidIgnoredSuffix', { count: res.invalid }) : '',
      }),
    )
    pasteText.value = ''
    listPage.value = 1
    await loadPoolPage()
    if (props.direction === 'out') {
      await loadStockOptions()
    }
  } finally {
    submitting.value = false
  }
}

function triggerFilePick() {
  fileInputRef.value?.click()
}

async function handleFileChange(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  importing.value = true
  try {
    const pid = await ensurePoolId()
    const res = await importSerialPool(
      pid,
      file,
      otherPoolIds.value.length ? otherPoolIds.value : undefined,
    )
    poolTotal.value = res.total
    preview.value = res.preview || []
    notifyParent(false)
    ElMessage.success(
      t('scm.serialManager.msgImportDone', {
        added: res.added,
        dup: res.duplicates ? t('scm.serialManager.dupSkippedSuffix', { count: res.duplicates }) : '',
        conflict: formatConflictSuffix(res),
        invalid: res.invalid ? t('scm.serialManager.invalidIgnoredSuffix', { count: res.invalid }) : '',
      }),
    )
    listPage.value = 1
    await loadPoolPage()
    if (props.direction === 'out') {
      await loadStockOptions()
    }
  } finally {
    importing.value = false
  }
}

function downloadImportTemplate() {
  const content = `\uFEFF${t('scm.serialManager.csvHeader')}\nSN2026000001\nSN2026000002\nSN2026000003\n`
  const blob = new Blob([content], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = t('scm.serialManager.templateFileName')
  a.click()
  URL.revokeObjectURL(url)
}

async function handlePickSelectedStock() {
  if (!stockSelected.value.length || submitting.value) return
  submitting.value = true
  try {
    const pid = await ensurePoolId()
    const res = await pickInStockSerials(pid, {
      serialNos: stockSelected.value,
      excludePoolIds: otherPoolIds.value.length ? otherPoolIds.value : undefined,
    })
    poolTotal.value = res.total
    preview.value = res.preview || []
    notifyParent(false)
    ElMessage.success(
      t('scm.serialManager.msgPickedStock', { added: res.added, conflict: formatConflictSuffix(res) }),
    )
    stockSelected.value = []
    listPage.value = 1
    await Promise.all([loadPoolPage(), loadStockOptions()])
  } finally {
    submitting.value = false
  }
}

async function handleAutoPickFifo() {
  if (!props.warehouseId || !props.itemId) {
    ElMessage.warning(t('scm.serialManager.msgSelectWhAndItem'))
    return
  }
  const cnt = Number(fifoCount.value || 0)
  if (!Number.isInteger(cnt) || cnt <= 0) {
    ElMessage.warning(t('scm.serialManager.msgInvalidFifoCount'))
    return
  }
  submitting.value = true
  try {
    const pid = await ensurePoolId()
    const res = await pickInStockSerials(pid, {
      warehouseId: props.warehouseId,
      itemId: props.itemId,
      keyword: stockKeyword.value.trim() || undefined,
      count: cnt,
      excludePoolIds: otherPoolIds.value.length ? otherPoolIds.value : undefined,
    })
    poolTotal.value = res.total
    preview.value = res.preview || []
    notifyParent(false)
    if (res.added === 0) {
      ElMessage.warning(t('scm.serialManager.msgNoStockSerials'))
    } else {
      ElMessage.success(t('scm.serialManager.msgFifoPicked', { added: res.added }))
    }
    listPage.value = 1
    await Promise.all([loadPoolPage(), loadStockOptions()])
    fifoCount.value = remainNeed.value || 1
  } finally {
    submitting.value = false
  }
}

async function handleRemoveSelected(target?: string[]) {
  const sns = target ?? selectedRows.value
  if (!sns.length) return
  const pid = await ensurePoolId()
  const res = await removeSerialPoolItems(pid, { serialNos: sns })
  poolTotal.value = res.total
  preview.value = res.preview || []
  selectedRows.value = []
  notifyParent(false)
  ElMessage.success(t('scm.serialManager.msgRemoved', { count: sns.length }))
  await loadPoolPage()
  if (props.direction === 'out') {
    await loadStockOptions()
  }
}

async function handleClearAll() {
  if (poolTotal.value === 0) return
  await ElMessageBox.confirm(
    t('scm.serialManager.confirmClearMessage', { total: poolTotal.value }),
    t('scm.serialManager.confirmClearTitle'),
    {
      type: 'warning',
    },
  )
  const pid = await ensurePoolId()
  const res = await removeSerialPoolItems(pid, { clearAll: true })
  poolTotal.value = res.total
  preview.value = res.preview || []
  selectedRows.value = []
  validationResult.value = null
  notifyParent(false)
  ElMessage.success(t('scm.serialManager.msgCleared'))
  await loadPoolPage()
  if (props.direction === 'out') {
    await loadStockOptions()
  }
}

async function handleValidate() {
  if (poolTotal.value === 0) {
    ElMessage.warning(t('scm.serialManager.msgEnterSerialsFirst'))
    return
  }
  validating.value = true
  try {
    const pid = await ensurePoolId()
    validationResult.value = await validateSerialPool(pid, {
      direction: props.direction,
      warehouseId: props.warehouseId || undefined,
      itemId: props.itemId || undefined,
      excludePoolIds: otherPoolIds.value.length ? otherPoolIds.value : undefined,
    })
    if (validationResult.value.valid) {
      ElMessage.success(t('scm.serialManager.msgValidatePassed', { total: validationResult.value.total }))
    } else {
      ElMessage.warning(t('scm.serialManager.msgValidateFailed', { count: validationResult.value.errorCount }))
    }
  } finally {
    validating.value = false
  }
}

async function handleExportCsv() {
  if (poolTotal.value === 0) {
    ElMessage.warning(t('scm.serialManager.msgNoExportSerials'))
    return
  }
  if (isLegacyOnly.value) {
    const csv = `\uFEFF${t('scm.serialManager.csvHeader')}\n${props.legacySerialNos.join('\n')}\n`
    const blob = new Blob([csv], { type: 'text/csv;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = 'serials.csv'
    a.click()
    URL.revokeObjectURL(url)
    return
  }
  if (!currentPoolId.value) return
  const blob = await fetchSerialPoolCsvBlob(currentPoolId.value)
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `serials_${currentPoolId.value.slice(0, 8)}.csv`
  a.click()
  URL.revokeObjectURL(url)
}

function handleListSelectionChange(rows: Array<{ serialNo: string }>) {
  selectedRows.value = rows.map((r) => r.serialNo)
}

function handleStockSelectionChange(rows: InStockSerialOption[]) {
  stockSelected.value = rows.map((r) => r.serialNo)
}

const listTableData = computed(() =>
  listRows.value.map((sn, idx) => ({
    index: (listPage.value - 1) * listPageSize.value + idx + 1,
    serialNo: sn,
  })),
)
</script>

<template>
  <el-dialog
    :model-value="visible"
    :title="
      readonly
        ? t('scm.serialManager.titleReadonly')
        : direction === 'out'
          ? t('scm.serialManager.titleOut')
          : t('scm.serialManager.titleIn')
    "
    width="860px"
    destroy-on-close
    append-to-body
    @update:model-value="emit('update:visible', $event)"
  >
    <!-- 顶部状态摘要栏 -->
    <div class="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-md border border-gray-200 bg-gray-50 px-3 py-2 text-sm">
      <div class="flex items-center gap-4">
        <span>
          {{ t('scm.serialManager.expectedQty') }}<strong class="tabular-nums">{{ qtyNum }}</strong>
        </span>
        <span>
          {{ t('scm.serialManager.enteredQty') }}
          <strong
            class="tabular-nums"
            :class="isCountMatched ? 'text-green-600' : 'text-orange-500'"
          >
            {{ poolTotal }}
          </strong>
        </span>
        <el-tag v-if="qtyNum > 0 && isCountMatched" type="success" size="small">
          {{ t('scm.serialManager.qtyMatched') }}
        </el-tag>
        <el-tag v-else-if="qtyNum > 0" type="warning" size="small">
          {{
            poolTotal < qtyNum
              ? t('scm.serialManager.qtyShort', { count: qtyNum - poolTotal })
              : t('scm.serialManager.qtyExcess', { count: poolTotal - qtyNum })
          }}
        </el-tag>
      </div>
      <div class="flex items-center gap-2">
        <el-button v-if="!readonly" size="small" :loading="validating" @click="handleValidate">
          {{ t('scm.serialManager.btnPreValidate') }}
        </el-button>
        <el-button size="small" :disabled="poolTotal === 0" @click="handleExportCsv">
          {{ t('scm.serialManager.btnExportCsv') }}
        </el-button>
        <el-button
          v-if="!readonly"
          size="small"
          type="danger"
          plain
          :disabled="poolTotal === 0"
          @click="handleClearAll"
        >
          {{ t('scm.serialManager.btnClearAll') }}
        </el-button>
      </div>
    </div>

    <!-- 预校验异常提示 -->
    <el-alert
      v-if="validationResult && !validationResult.valid"
      type="error"
      :closable="true"
      class="mb-3"
      @close="validationResult = null"
    >
      <template #title>
        {{
          t('scm.serialManager.validateErrorTitle', {
            errorCount: validationResult.errorCount,
            shownCount: validationResult.errors.length,
          })
        }}
      </template>
      <div class="mt-1 max-h-28 overflow-auto text-xs">
        <div v-for="err in validationResult.errors" :key="err.serialNo">
          <span class="font-mono font-medium">{{ err.serialNo }}</span>: {{ err.reason }}
        </div>
      </div>
    </el-alert>

    <!-- 编辑态录入区 -->
    <el-tabs v-if="!readonly" v-model="activeTab" class="mb-3">
      <el-tab-pane v-if="sourceSerialNos.length > 0" :label="`原单已发选号 (${sourceSerialNos.length})`" name="source">
        <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <el-input
              v-model="sourceKeyword"
              size="small"
              clearable
              placeholder="筛选原出库单已发序列号"
              style="width: 220px"
            />
            <el-button
              size="small"
              type="primary"
              :disabled="!sourceSelected.length"
              :loading="submitting"
              @click="handlePickSelectedSource()"
            >
              加入已选 ({{ sourceSelected.length }})
            </el-button>
          </div>
          <el-button
            size="small"
            type="success"
            plain
            :disabled="!filteredSourceRows.some((r) => !r.entered)"
            :loading="submitting"
            @click="handlePickSelectedSource(filteredSourceRows.filter((r) => !r.entered).map((r) => r.serialNo))"
          >
            一键全选未录
          </el-button>
        </div>
        <el-table
          :data="filteredSourceRows"
          size="small"
          border
          height="210"
          @selection-change="handleSourceSelectionChange"
        >
          <el-table-column type="selection" width="44" :selectable="isSourceRowSelectable" />
          <el-table-column prop="serialNo" label="原出库单序列号" min-width="240">
            <template #default="{ row }">
              <span class="font-mono">{{ row.serialNo }}</span>
            </template>
          </el-table-column>
          <el-table-column label="状态" width="100" align="center">
            <template #default="{ row }">
              <el-tag :type="row.entered ? 'success' : 'info'" size="small">
                {{ row.entered ? '已录入' : '待勾选' }}
              </el-tag>
            </template>
          </el-table-column>
        </el-table>
      </el-tab-pane>

      <el-tab-pane v-if="direction === 'out'" :label="t('scm.serialManager.tabStock')" name="stock">
        <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <el-input
              v-model="stockKeyword"
              size="small"
              clearable
              :placeholder="t('scm.serialManager.stockSearchPlaceholder')"
              style="width: 220px"
              @keyup.enter="stockPage = 1; loadStockOptions()"
              @clear="stockPage = 1; loadStockOptions()"
            />
            <el-button size="small" @click="stockPage = 1; loadStockOptions()">
              {{ t('scm.serialManager.btnSearch') }}
            </el-button>
            <el-button
              size="small"
              type="primary"
              :disabled="!stockSelected.length"
              :loading="submitting"
              @click="handlePickSelectedStock"
            >
              {{ t('scm.serialManager.btnAddSelected', { count: stockSelected.length }) }}
            </el-button>
          </div>
          <div class="flex items-center gap-2">
            <span class="text-xs text-gray-500">{{ t('scm.serialManager.fifoLabel') }}</span>
            <el-input-number v-model="fifoCount" :min="1" :max="100000" size="small" style="width: 110px" />
            <el-button size="small" type="success" plain :loading="submitting" @click="handleAutoPickFifo">
              {{ t('scm.serialManager.btnFifoPick') }}
            </el-button>
          </div>
        </div>
        <el-table
          v-loading="stockLoading"
          :data="stockRows"
          size="small"
          border
          height="210"
          @selection-change="handleStockSelectionChange"
        >
          <el-table-column type="selection" width="44" />
          <el-table-column prop="serialNo" :label="t('scm.serialManager.colInStockSerial')" min-width="220">
            <template #default="{ row }">
              <span class="font-mono">{{ row.serialNo }}</span>
            </template>
          </el-table-column>
          <el-table-column prop="createdAt" :label="t('scm.serialManager.colInboundTime')" width="180">
            <template #default="{ row }">
              <span class="tabular-nums text-xs text-gray-500">
                {{ String(row.createdAt || '').replace('T', ' ').slice(0, 19) }}
              </span>
            </template>
          </el-table-column>
        </el-table>
        <div class="mt-2 flex justify-end">
          <el-pagination
            v-model:current-page="stockPage"
            v-model:page-size="stockPageSize"
            :total="stockTotal"
            :page-sizes="[50, 100, 200]"
            layout="total, sizes, prev, pager, next"
            size="small"
            @current-change="loadStockOptions"
            @size-change="stockPage = 1; loadStockOptions()"
          />
        </div>
      </el-tab-pane>

      <el-tab-pane :label="t('scm.serialManager.tabScan')" name="scan">
        <div class="mb-2 flex items-center gap-2">
          <el-input
            ref="scanInputRef"
            v-model="scanCode"
            size="small"
            clearable
            :placeholder="t('scm.serialManager.scanPlaceholder')"
            @keyup.enter="handleScanEnter"
          />
          <el-button size="small" type="primary" :loading="submitting" @click="handleScanEnter">
            {{ t('scm.serialManager.btnEnter') }}
          </el-button>
        </div>
        <el-input
          v-model="pasteText"
          type="textarea"
          :rows="4"
          :placeholder="t('scm.serialManager.pastePlaceholder')"
        />
        <div class="mt-2 flex items-center justify-between">
          <span class="text-xs text-gray-400">
            {{ t('scm.serialManager.pasteHint') }}
          </span>
          <el-button size="small" type="primary" :loading="submitting" :disabled="!pasteText.trim()" @click="handlePasteAppend">
            {{ t('scm.serialManager.btnBatchAppend') }}
          </el-button>
        </div>
      </el-tab-pane>

      <el-tab-pane :label="t('scm.serialManager.tabImport')" name="import">
        <div class="flex flex-col items-center justify-center rounded-md border border-dashed border-gray-300 bg-gray-50 p-6 text-center">
          <p class="mb-2 text-sm text-gray-700">
            {{ t('scm.serialManager.importDescPrefix') }}<strong>.xlsx / .csv / .txt</strong>{{ t('scm.serialManager.importDescSuffix') }}
          </p>
          <div class="flex items-center gap-3">
            <input
              ref="fileInputRef"
              type="file"
              accept=".xlsx,.csv,.txt"
              class="hidden"
              @change="handleFileChange"
            />
            <el-button type="primary" size="small" :loading="importing" @click="triggerFilePick">
              {{ t('scm.serialManager.btnSelectAndImport') }}
            </el-button>
            <el-button size="small" @click="downloadImportTemplate">
              {{ t('scm.serialManager.btnDownloadTemplate') }}
            </el-button>
          </div>
        </div>
      </el-tab-pane>
    </el-tabs>

    <!-- 已录序列号列表（后端分页，任意规模流畅查看） -->
    <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2">
        <span class="text-sm font-medium text-gray-700">{{ t('scm.serialManager.enteredListTitle') }}</span>
        <el-input
          v-model="listKeyword"
          size="small"
          clearable
          :placeholder="t('scm.serialManager.listSearchPlaceholder')"
          style="width: 220px"
          @keyup.enter="listPage = 1; loadPoolPage()"
          @clear="listPage = 1; loadPoolPage()"
        />
        <el-button size="small" @click="listPage = 1; loadPoolPage()">
          {{ t('scm.serialManager.btnFilter') }}
        </el-button>
      </div>
      <el-button
        v-if="!readonly"
        size="small"
        type="danger"
        plain
        :disabled="!selectedRows.length"
        @click="handleRemoveSelected()"
      >
        {{ t('scm.serialManager.btnDeleteSelected', { count: selectedRows.length }) }}
      </el-button>
    </div>

    <el-table
      v-loading="listLoading"
      :data="listTableData"
      size="small"
      border
      :height="readonly ? 380 : 230"
      @selection-change="handleListSelectionChange"
    >
      <el-table-column v-if="!readonly" type="selection" width="44" />
      <el-table-column prop="index" label="#" width="68" align="center" />
      <el-table-column prop="serialNo" :label="t('scm.serialManager.colSerialNo')" min-width="260">
        <template #default="{ row }">
          <span class="font-mono">{{ row.serialNo }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="!readonly" :label="t('scm.serialManager.colAction')" width="84" align="center">
        <template #default="{ row }">
          <el-button link type="danger" size="small" @click="handleRemoveSelected([row.serialNo])">
            {{ t('scm.serialManager.btnRemove') }}
          </el-button>
        </template>
      </el-table-column>
    </el-table>

    <div class="mt-2 flex justify-end">
      <el-pagination
        v-model:current-page="listPage"
        v-model:page-size="listPageSize"
        :total="listTotal"
        :page-sizes="[50, 100, 200, 500]"
        layout="total, sizes, prev, pager, next"
        size="small"
        @current-change="loadPoolPage"
        @size-change="listPage = 1; loadPoolPage()"
      />
    </div>

    <template #footer>
      <el-button type="primary" @click="emit('update:visible', false)">
        {{ t('scm.serialManager.btnDone') }}
      </el-button>
    </template>
  </el-dialog>
</template>
