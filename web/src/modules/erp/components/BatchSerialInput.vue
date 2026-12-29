<script setup lang="ts">
/**
 * 批次号 / 序列号统一录入单元格（SCM 各出入库明细表复用）。
 *
 * 设计要点：
 * 1. 录入控件「始终可见」：只要明细行有物料，就渲染可输入控件，不再因为物料追踪方式
 *    （trackMode）未取到而静默隐藏，避免出现「该列无法填充」的死角；
 * 2. 选项为增强而非必须：在库批次/在库序列号下拉依赖 inv 查询权限，取不到时
 *    自动退化为纯手工输入（allow-create），不影响录单；
 * 3. 序列号录入实时校验「数量 N / 已录 M」，过账前即可发现不匹配。
 */
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getInvBatchOptions, getInvSerialOptions } from '@/modules/erp/inv/api'
import SerialManagerDialog from './SerialManagerDialog.vue'

interface BatchOption {
  batchNo: string
  onHand: number
  avail: number
  expDate: string
}

const { t } = useI18n()

const props = withDefaults(
  defineProps<{
    /** batch=批次号，serial=序列号 */
    field?: 'batch' | 'serial'
    itemId?: string
    warehouseId?: string
    /** none | batch | serial；为空表示尚未取到物料追踪方式，此时仍渲染输入控件 */
    trackMode?: string
    qty?: string | number
    /** out=出库类（只推荐在库序列号），in=入库类 */
    direction?: 'in' | 'out'
    disabled?: boolean
    /** 启用大批量序列号池弹窗模式（支持 10w+ 序列号） */
    poolMode?: boolean
    poolId?: string | null
    serialCount?: number
    serialPreview?: string[]
    /** 同单其他明细行已占用的序列号池 ID（防止跨行重复录入） */
    excludePoolIds?: Array<string | null | undefined>
    /** 同单其他明细行已占用的旧数组序列号（防止跨行重复录入） */
    excludeSerialNos?: string[]
    /** 来源单据已发序列号候选列表（如销售退货单勾选原出库单已发序列号） */
    sourceSerialNos?: string[]
    /** 仅手工输入批次号（不显示下拉选择，适用于采购/生产/其他入库等新建批次场景） */
    manualBatch?: boolean
    /** 同单批次号重复告警态 */
    duplicateBatch?: boolean
  }>(),
  {
    field: 'batch',
    itemId: '',
    warehouseId: '',
    trackMode: '',
    qty: '0',
    direction: 'in',
    disabled: false,
    poolMode: false,
    poolId: null,
    serialCount: 0,
    serialPreview: () => [],
    excludePoolIds: () => [],
    excludeSerialNos: () => [],
    sourceSerialNos: () => [],
    manualBatch: false,
    duplicateBatch: false,
  },
)

const emit = defineEmits<{
  'update:poolId': [val: string | null]
  'update:serialCount': [val: number]
  'update:serialPreview': [val: string[]]
}>()

const dialogVisible = ref(false)

// 批次号为字符串、序列号为字符串数组，统一用一个 v-model 承载，避免各表单重复拆分
const model = defineModel<any>({ default: '' })

const toArray = (raw: unknown): string[] => {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') {
    return raw
      .split(/[,，;；\n]/)
      .map((s) => s.trim())
      .filter(Boolean)
  }
  return []
}

const batchValue = computed({
  get: () => (typeof model.value === 'string' ? model.value : toArray(model.value).join(',')),
  set: (v: string) => {
    model.value = v
  },
})

const serialValue = computed({
  get: () => toArray(model.value),
  set: (v: string[]) => {
    model.value = v
  },
})

const batchOptions = ref<BatchOption[]>([])
const serialOptions = ref<string[]>([])
const cache = new Map<string, { batch: BatchOption[]; serial: string[] }>()
const inflight = new Set<string>()

const optionKey = computed(
  () => `${props.itemId}|${props.warehouseId}|${props.direction}|${props.trackMode}`,
)

const applyCache = (entry: { batch: BatchOption[]; serial: string[] }) => {
  batchOptions.value = entry.batch
  serialOptions.value = entry.serial
}

async function loadOptions(force = false) {
  if (!props.itemId) return
  const key = optionKey.value
  const hit = cache.get(key)
  if (hit && !force) {
    applyCache(hit)
    return
  }
  if (inflight.has(key)) return
  inflight.add(key)
  try {
    const needSerial = props.trackMode !== 'batch' && props.trackMode !== 'none'
    const [batchOpts, serialOpts] = await Promise.all([
      getInvBatchOptions({
        itemId: props.itemId,
        warehouseId: props.warehouseId || undefined,
      }).catch(() => []),
      needSerial
        ? getInvSerialOptions({
            itemId: props.itemId,
            warehouseId: props.warehouseId || undefined,
            status: props.direction === 'out' ? 'in_stock' : undefined,
          }).catch(() => [])
        : Promise.resolve([]),
    ])

    const opts: BatchOption[] = []
    for (const b of batchOpts || []) {
      const bno = String(b.batchNo || '').trim()
      if (!bno) continue
      const onHand = Number(b.qty || 0)
      const avail = Math.max(0, Number(b.availableQty || 0))
      const expDate = b.expDate ? String(b.expDate).slice(0, 10) : ''
      opts.push({ batchNo: bno, onHand, avail, expDate })
    }
    const sns = (serialOpts || [])
      .map((s) => String(s.serialNo || '').trim())
      .filter(Boolean)
    const entry = { batch: opts, serial: sns }
    cache.set(key, entry)
    applyCache(entry)
  } finally {
    inflight.delete(key)
  }
}

const filteredSerialOptions = computed(() => {
  const excluded = new Set((props.excludeSerialNos || []).map((s) => s.trim()).filter(Boolean))
  if (!excluded.size) return serialOptions.value
  return serialOptions.value.filter((sn) => !excluded.has(sn))
})

const qtyNum = computed(() => Number(props.qty || 0))
const serialCount = computed(() =>
  props.poolMode
    ? props.poolId
      ? Number(props.serialCount || 0)
      : Math.max(Number(props.serialCount || 0), serialValue.value.length)
    : serialValue.value.length,
)
function formatBatchLabel(opt: BatchOption): string {
  const exp = opt.expDate ? t('scm.batchSerial.expDateSuffix', { date: opt.expDate }) : ''
  if (opt.onHand > 0) {
    return t('scm.batchSerial.batchOptionOnHand', {
      batchNo: opt.batchNo,
      onHand: opt.onHand,
      avail: opt.avail,
      exp,
    })
  }
  return t('scm.batchSerial.batchOptionMaster', { batchNo: opt.batchNo, exp })
}

const previewText = computed(() => {
  const list = props.serialPreview?.length ? props.serialPreview : serialValue.value.slice(0, 3)
  if (!list.length) return ''
  return serialCount.value > list.length
    ? t('scm.batchSerial.serialPreviewMore', { list: list.join(', '), count: serialCount.value })
    : list.join(', ')
})

function handlePoolDialogChange(payload: {
  poolId: string | null
  count: number
  preview: string[]
  migratedLegacy?: boolean
}) {
  emit('update:poolId', payload.poolId)
  emit('update:serialCount', payload.count)
  emit('update:serialPreview', payload.preview)
  if (payload.migratedLegacy) {
    model.value = []
  }
}
const serialMismatch = computed(
  () =>
    props.trackMode === 'serial' &&
    (qtyNum.value <= 0 || !Number.isInteger(qtyNum.value) || serialCount.value !== qtyNum.value),
)

/** 只有明确是批次管理物料时才提示「无序列号」，物料追踪方式未知时仍渲染输入控件 */
const serialEditable = computed(() => props.trackMode !== 'batch' && props.trackMode !== 'none')
const trackHint = computed(() =>
  props.trackMode === 'batch'
    ? t('scm.batchSerial.trackHintBatch')
    : t('scm.batchSerial.trackHintNonSerial'),
)
const batchPlaceholder = computed(() => {
  if (props.manualBatch) {
    return props.trackMode === 'batch'
      ? t('scm.batchSerial.batchPlaceholderManualRequired')
      : t('scm.batchSerial.batchPlaceholderManualOptional')
  }
  return props.trackMode === 'batch'
    ? t('scm.batchSerial.batchPlaceholderRequired')
    : t('scm.batchSerial.batchPlaceholderOptional')
})
const serialPlaceholder = computed(() =>
  props.direction === 'out'
    ? t('scm.batchSerial.serialPlaceholderOut')
    : t('scm.batchSerial.serialPlaceholderIn'),
)
</script>

<template>
  <!-- 只读态 -->
  <template v-if="disabled">
    <span v-if="field === 'batch'" class="text-xs">{{ batchValue || '-' }}</span>
    <template v-else-if="poolMode">
      <template v-if="serialCount > 0">
        <el-tooltip v-if="previewText" :content="previewText" placement="top">
          <el-button link type="primary" size="small" @click="dialogVisible = true">
            {{ t('scm.batchSerial.viewSerials', { count: serialCount }) }}
          </el-button>
        </el-tooltip>
        <el-button v-else link type="primary" size="small" @click="dialogVisible = true">
          {{ t('scm.batchSerial.viewSerials', { count: serialCount }) }}
        </el-button>
        <SerialManagerDialog
          v-model:visible="dialogVisible"
          :pool-id="poolId"
          :legacy-serial-nos="serialValue"
          :item-id="itemId"
          :warehouse-id="warehouseId"
          :qty="qty"
          :direction="direction"
          readonly
        />
      </template>
      <span v-else class="text-xs text-gray-400">-</span>
    </template>
    <span v-else class="text-xs">{{ serialValue.join(', ') || '-' }}</span>
  </template>

  <!-- 批次号（手工输入模式，不下拉） -->
  <template v-else-if="field === 'batch' && manualBatch">
    <el-input
      v-model="batchValue"
      size="small"
      clearable
      :placeholder="batchPlaceholder"
      :class="{ 'batch-dup-input': duplicateBatch }"
      style="width: 100%"
    />
    <div v-if="duplicateBatch" class="mt-0.5 text-xs text-red-500">
      {{ t('scm.batchSerial.duplicateBatchError') }}
    </div>
  </template>

  <!-- 批次号（下拉选择/输入模式） -->
  <el-select
    v-else-if="field === 'batch'"
    v-model="batchValue"
    size="small"
    filterable
    allow-create
    default-first-option
    clearable
    :placeholder="batchPlaceholder"
    style="width: 100%"
    @focus="loadOptions()"
  >
    <el-option v-for="opt in batchOptions" :key="opt.batchNo" :label="formatBatchLabel(opt)" :value="opt.batchNo" />
  </el-select>

  <!-- 序列号：大批量池模式（单元格摘要 + 专用弹窗） -->
  <template v-else-if="poolMode">
    <template v-if="serialEditable">
      <div class="flex items-center gap-1.5">
        <el-tooltip v-if="previewText" :content="previewText" placement="top">
          <el-button
            size="small"
            :type="serialMismatch ? 'warning' : serialCount > 0 ? 'success' : 'default'"
            plain
            @click="dialogVisible = true"
          >
            {{
              serialCount > 0
                ? t('scm.batchSerial.enteredProgress', { count: serialCount, qty: qtyNum || 0 })
                : t('scm.batchSerial.enterSerials')
            }}
          </el-button>
        </el-tooltip>
        <el-button
          v-else
          size="small"
          :type="serialMismatch ? 'warning' : 'default'"
          plain
          @click="dialogVisible = true"
        >
          {{
            serialCount > 0
              ? t('scm.batchSerial.enteredProgress', { count: serialCount, qty: qtyNum || 0 })
              : t('scm.batchSerial.enterSerials')
          }}
        </el-button>
      </div>
      <div v-if="serialMismatch" class="mt-0.5 text-xs text-orange-500">
        {{ t('scm.batchSerial.serialMismatchHint', { expected: qtyNum, entered: serialCount }) }}
      </div>
      <SerialManagerDialog
        v-model:visible="dialogVisible"
        :pool-id="poolId"
        :legacy-serial-nos="serialValue"
        :item-id="itemId"
        :warehouse-id="warehouseId"
        :qty="qty"
        :direction="direction"
        :exclude-pool-ids="excludePoolIds"
        :exclude-serial-nos="excludeSerialNos"
        :source-serial-nos="sourceSerialNos"
        @change="handlePoolDialogChange"
      />
    </template>
    <span v-else class="text-xs text-gray-400">{{ trackHint }}</span>
  </template>

  <!-- 序列号：传统轻量多选模式（兼容未改造页面） -->
  <template v-else>
    <el-select
      v-if="serialEditable"
      v-model="serialValue"
      size="small"
      multiple
      filterable
      allow-create
      default-first-option
      collapse-tags
      collapse-tags-tooltip
      :placeholder="serialPlaceholder"
      style="width: 100%"
      @focus="loadOptions()"
    >
      <el-option v-for="sn in filteredSerialOptions" :key="sn" :label="sn" :value="sn" />
    </el-select>
    <span v-else class="text-xs text-gray-400">{{ trackHint }}</span>
    <div v-if="serialEditable && serialMismatch" class="mt-0.5 text-xs text-orange-500">
      {{ t('scm.batchSerial.serialMismatchHint', { expected: qtyNum, entered: serialCount }) }}
    </div>
  </template>
</template>

<style scoped>
.batch-dup-input :deep(.el-input__wrapper) {
  box-shadow: 0 0 0 1px var(--el-color-danger) inset;
}
</style>
