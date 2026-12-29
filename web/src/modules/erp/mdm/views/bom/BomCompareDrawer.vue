<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { useFieldPerm } from '@/erp-kit'
import { fetchFileObjectUrl } from '@/modules/platform/api'
import {
  BOM_DOC_STATUS_OPTIONS,
  BOM_TYPE_OPTIONS,
  compareBoms,
  labelOf,
  type BomCompareCell,
  type BomCompareHeader,
  type BomCompareResult,
} from '@/modules/erp/mdm/api'

const props = defineProps<{
  modelValue: boolean
  bomIds: string[]
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
}>()

const { t } = useI18n()
const { canViewInvCost } = useFieldPerm()

const loading = ref(false)
const onlyDiff = ref(false)
const result = ref<BomCompareResult | null>(null)

const thumbUrls = reactive<Record<string, string>>({})
const previewVisible = ref(false)
const previewTitle = ref('')
const previewUrl = ref('')

const visibleRows = computed(() => {
  const rows = result.value?.rows || []
  return onlyDiff.value ? rows.filter((r) => r.hasDiff) : rows
})

const diffCount = computed(() => (result.value?.rows || []).filter((r) => r.hasDiff).length)

async function ensureThumb(fileId?: string | null) {
  if (!fileId || thumbUrls[fileId]) return
  try {
    thumbUrls[fileId] = await fetchFileObjectUrl(fileId, 'thumb')
  } catch {
    try {
      thumbUrls[fileId] = await fetchFileObjectUrl(fileId, 'content')
    } catch {
      // ignore
    }
  }
}

async function openLightbox(fileId: string, title: string) {
  if (previewUrl.value) {
    URL.revokeObjectURL(previewUrl.value)
    previewUrl.value = ''
  }
  previewTitle.value = title
  try {
    previewUrl.value = await fetchFileObjectUrl(fileId, 'content')
    previewVisible.value = true
  } catch {
    ElMessage.error(t('mdm.bom.compare.previewFailed'))
  }
}

async function loadCompare() {
  if (!props.bomIds || props.bomIds.length < 2) {
    result.value = null
    return
  }
  loading.value = true
  try {
    const res = await compareBoms(props.bomIds)
    result.value = res
    for (const h of res.headers) {
      ensureThumb(h.coverFileId)
    }
    for (const r of res.rows) {
      ensureThumb(r.coverFileId)
    }
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.modelValue, props.bomIds] as const,
  ([open]) => {
    if (open) {
      loadCompare()
    }
  },
  { deep: true },
)

onUnmounted(() => {
  for (const url of Object.values(thumbUrls)) {
    URL.revokeObjectURL(url)
  }
  if (previewUrl.value) URL.revokeObjectURL(previewUrl.value)
})

function bomTypeTag(type: string) {
  return (BOM_TYPE_OPTIONS.find((o) => o.value === type)?.tagType || 'info') as
    | 'primary'
    | 'success'
    | 'warning'
    | 'info'
    | 'danger'
}

function docStatusTag(status: string) {
  return (BOM_DOC_STATUS_OPTIONS.find((o) => o.value === status)?.tagType || 'info') as
    | 'primary'
    | 'success'
    | 'warning'
    | 'info'
    | 'danger'
}

function cellClass(cell?: BomCompareCell): string {
  if (!cell) return ''
  switch (cell.diffType) {
    case 'added':
      return 'bg-emerald-50 text-emerald-800 border border-emerald-200 rounded px-2 py-1'
    case 'removed':
      return 'bg-rose-50 text-rose-700 border border-rose-200 rounded px-2 py-1'
    case 'changed':
      return 'bg-amber-50 text-amber-800 border border-amber-200 rounded px-2 py-1'
    default:
      return 'text-gray-500 px-2 py-1'
  }
}

function diffLabel(diffType: BomCompareCell['diffType']): string {
  switch (diffType) {
    case 'added':
      return t('mdm.bom.compare.diffAdded')
    case 'removed':
      return t('mdm.bom.compare.diffRemoved')
    case 'changed':
      return t('mdm.bom.compare.diffChanged')
    default:
      return t('mdm.bom.compare.diffSame')
  }
}

function fmtNum(v?: string | number | null): string {
  if (v === null || v === undefined || v === '') return '-'
  const n = Number(v)
  if (Number.isNaN(n)) return String(v)
  return Number(n.toFixed(4)).toString()
}

function fmtMoney(v?: string | number | null): string {
  if (v === null || v === undefined || v === '') return '-'
  const n = Number(v)
  if (Number.isNaN(n)) return String(v)
  return n.toFixed(2)
}

function headerTitle(h: BomCompareHeader): string {
  return `${h.bomName} (${h.version})`
}
</script>

<template>
  <el-drawer
    :model-value="modelValue"
    :title="t('mdm.bom.compare.title')"
    size="88%"
    destroy-on-close
    @update:model-value="(v: boolean) => emit('update:modelValue', v)"
  >
    <div v-loading="loading" class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-gray-50 px-4 py-2.5">
        <div class="flex flex-wrap items-center gap-4 text-xs">
          <span class="font-medium text-gray-700">{{ t('mdm.bom.compare.legend') }}</span>
          <span class="inline-flex items-center gap-1.5">
            <span class="inline-block h-3 w-3 rounded border border-emerald-300 bg-emerald-100" />
            {{ t('mdm.bom.compare.added') }}
          </span>
          <span class="inline-flex items-center gap-1.5">
            <span class="inline-block h-3 w-3 rounded border border-rose-300 bg-rose-100" />
            {{ t('mdm.bom.compare.removed') }}
          </span>
          <span class="inline-flex items-center gap-1.5">
            <span class="inline-block h-3 w-3 rounded border border-amber-300 bg-amber-100" />
            {{ t('mdm.bom.compare.changed') }}
          </span>
          <span class="inline-flex items-center gap-1.5">
            <span class="inline-block h-3 w-3 rounded border border-gray-300 bg-gray-100" />
            {{ t('mdm.bom.compare.same') }}
          </span>
          <span class="text-gray-400">{{ t('mdm.bom.compare.baseNote', { count: diffCount }) }}</span>
        </div>

        <div class="flex items-center gap-2">
          <el-switch v-model="onlyDiff" :active-text="t('mdm.bom.compare.onlyDiff')" />
        </div>
      </div>

      <!-- 顶部并排 BOM 头部卡片 -->
      <div
        v-if="result && result.headers.length > 0"
        class="grid gap-3"
        :style="{ gridTemplateColumns: `repeat(${result.headers.length}, minmax(220px, 1fr))` }"
      >
        <div
          v-for="(h, idx) in result.headers"
          :key="h.id"
          class="flex gap-3 rounded-lg border border-gray-200 bg-white p-3 shadow-xs"
        >
          <div
            class="flex h-20 w-20 shrink-0 cursor-pointer items-center justify-center overflow-hidden rounded border border-gray-100 bg-gray-50"
            @click="h.coverFileId && openLightbox(h.coverFileId, headerTitle(h))"
          >
            <img
              v-if="h.coverFileId && thumbUrls[h.coverFileId]"
              :src="thumbUrls[h.coverFileId]"
              :alt="h.bomName"
              class="h-full w-full object-cover"
            />
            <span v-else class="text-xs text-gray-400">{{ t('mdm.bom.noCover') }}</span>
          </div>

          <div class="min-w-0 flex-1 space-y-1">
            <div class="flex items-center gap-1.5">
              <el-tag v-if="idx === 0" size="small" type="info" effect="dark">{{ t('mdm.bom.compare.baseTag') }}</el-tag>
              <span class="truncate font-semibold text-gray-800" :title="h.bomName">{{ h.bomName }}</span>
            </div>
            <div class="flex flex-wrap items-center gap-1 text-xs">
              <span class="font-mono text-gray-500">{{ h.bomCode }}</span>
              <el-tag size="small" type="primary" effect="plain">{{ h.version }}</el-tag>
              <el-tag size="small" :type="bomTypeTag(h.bomType)">{{ labelOf(BOM_TYPE_OPTIONS, h.bomType) }}</el-tag>
              <el-tag v-if="h.isDefault" size="small" type="success" effect="dark">{{ t('mdm.common.default') }}</el-tag>
              <el-tag size="small" :type="docStatusTag(h.docStatus)">
                {{ labelOf(BOM_DOC_STATUS_OPTIONS, h.docStatus) }}
              </el-tag>
            </div>
            <div class="text-xs text-gray-500">
              {{ t('mdm.bom.compare.headerMeta', { baseQty: fmtNum(h.baseQty), itemCount: h.itemCount }) }}
            </div>
            <div v-if="canViewInvCost" class="flex flex-wrap gap-3 pt-0.5 text-xs">
              <span class="text-gray-600">
                {{ t('mdm.bom.compare.exclTaxLabel') }}<strong class="text-blue-600">¥{{ fmtMoney(h.estCostExclTax) }}</strong>
              </span>
              <span class="text-gray-600">
                {{ t('mdm.bom.compare.inclTaxLabel') }}<strong class="text-orange-600">¥{{ fmtMoney(h.estCostInclTax) }}</strong>
              </span>
            </div>
          </div>
        </div>
      </div>

      <!-- 子件并集差异矩阵表 -->
      <el-table
        v-if="result"
        :data="visibleRows"
        border
        stripe
        max-height="560"
        :empty-text="t('mdm.bom.compare.empty')"
      >
        <el-table-column :label="t('mdm.bom.compare.childItemCol')" min-width="230" fixed="left">
          <template #default="{ row }">
            <div class="flex items-center gap-2">
              <div
                class="flex h-9 w-9 shrink-0 cursor-pointer items-center justify-center overflow-hidden rounded border border-gray-100 bg-gray-50"
                @click="row.coverFileId && openLightbox(row.coverFileId, row.itemName)"
              >
                <img
                  v-if="row.coverFileId && thumbUrls[row.coverFileId]"
                  :src="thumbUrls[row.coverFileId]"
                  :alt="row.itemName"
                  class="h-full w-full object-cover"
                />
                <span v-else class="text-[10px] text-gray-400">{{ t('mdm.bom.noImage') }}</span>
              </div>
              <div class="min-w-0">
                <div class="truncate font-medium text-gray-800">{{ row.itemName }}</div>
                <div class="truncate text-xs text-gray-400">
                  {{ row.itemCode }}<span v-if="row.spec"> · {{ row.spec }}</span>
                </div>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="unitName" :label="t('mdm.item.unitShort')" width="70" align="center" fixed="left" />

        <el-table-column
          v-for="(h, colIdx) in result.headers"
          :key="h.id"
          :label="`${h.bomName} (${h.version})`"
          min-width="200"
        >
          <template #default="{ row }">
            <div :class="cellClass(row.cells[colIdx])">
              <template v-if="row.cells[colIdx]?.present">
                <div class="flex items-center justify-between text-xs">
                  <span>{{ t('mdm.bom.compare.qtyLabel') }}<strong>{{ fmtNum(row.cells[colIdx].qty) }}</strong></span>
                  <span v-if="colIdx > 0 && row.cells[colIdx].diffType !== 'same'" class="font-semibold">
                    [{{ diffLabel(row.cells[colIdx].diffType) }}]
                  </span>
                </div>
                <div class="mt-0.5 flex items-center justify-between text-xs opacity-80">
                  <span>{{ t('mdm.bom.compare.scrapLabel', { val: fmtNum(row.cells[colIdx].scrapRate) }) }}</span>
                  <span>{{ t('mdm.bom.compare.netQtyLabel', { val: fmtNum(row.cells[colIdx].netQty) }) }}</span>
                </div>
                <div v-if="canViewInvCost" class="mt-0.5 text-xs opacity-80">
                  {{ t('mdm.bom.compare.costLabel', { val: fmtMoney(row.cells[colIdx].estCost) }) }}
                </div>
              </template>
              <template v-else>
                <div class="py-1 text-center text-xs">
                  {{ colIdx > 0 && row.cells[colIdx]?.diffType === 'removed' ? t('mdm.bom.compare.removedCell') : '—' }}
                </div>
              </template>
            </div>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <!-- 封面图高清灯箱 -->
    <el-dialog v-model="previewVisible" :title="previewTitle" width="800px" top="5vh" append-to-body>
      <div class="flex max-h-[75vh] items-center justify-center overflow-auto">
        <img
          v-if="previewUrl"
          :src="previewUrl"
          :alt="previewTitle"
          class="max-h-[72vh] max-w-full object-contain"
        />
      </div>
    </el-dialog>
  </el-drawer>
</template>
