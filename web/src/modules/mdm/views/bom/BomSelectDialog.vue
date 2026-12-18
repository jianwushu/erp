<script setup lang="ts">
import { onUnmounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useFieldPerm } from '@/erp-kit'
import { fetchFileObjectUrl } from '@/modules/platform/api'
import {
  BOM_DOC_STATUS_OPTIONS,
  BOM_TYPE_OPTIONS,
  labelOf,
  listBomsByParent,
  type MdmBom,
} from '../../api'
import BomCompareDrawer from './BomCompareDrawer.vue'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    parentItemId: string
    parentItemName?: string
    selectedBomId?: string
    onlyApproved?: boolean
  }>(),
  {
    parentItemName: '',
    selectedBomId: '',
    onlyApproved: false,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'select', bom: MdmBom): void
}>()

const { canViewInvCost } = useFieldPerm()

const loading = ref(false)
const boms = ref<MdmBom[]>([])
const compareIds = ref<string[]>([])
const compareVisible = ref(false)

const thumbUrls = reactive<Record<string, string>>({})
const previewVisible = ref(false)
const previewTitle = ref('')
const previewUrl = ref('')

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
    ElMessage.error('图片加载失败')
  }
}

async function loadBoms() {
  if (!props.parentItemId) {
    boms.value = []
    return
  }
  loading.value = true
  compareIds.value = []
  try {
    const list = await listBomsByParent(props.parentItemId)
    boms.value = props.onlyApproved ? list.filter((b) => b.docStatus === 'approved') : list
    for (const b of boms.value) {
      ensureThumb(b.coverFileId)
    }
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.modelValue, props.parentItemId] as const,
  ([open]) => {
    if (open) {
      loadBoms()
    }
  },
)

onUnmounted(() => {
  for (const url of Object.values(thumbUrls)) {
    URL.revokeObjectURL(url)
  }
  if (previewUrl.value) URL.revokeObjectURL(previewUrl.value)
})

function toggleCompare(id: string) {
  const idx = compareIds.value.indexOf(id)
  if (idx >= 0) {
    compareIds.value.splice(idx, 1)
  } else {
    if (compareIds.value.length >= 4) {
      ElMessage.warning('最多同时对比 4 个 BOM')
      return
    }
    compareIds.value.push(id)
  }
}

function handleSelect(bom: MdmBom) {
  emit('select', bom)
  emit('update:modelValue', false)
}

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

function fmtMoney(v?: string | number | null): string {
  if (v === null || v === undefined || v === '') return '-'
  const n = Number(v)
  return Number.isNaN(n) ? String(v) : n.toFixed(2)
}
</script>

<template>
  <el-dialog
    :model-value="modelValue"
    :title="parentItemName ? `选择 BOM — ${parentItemName}` : '选择 BOM 版本'"
    width="920px"
    top="6vh"
    destroy-on-close
    @update:model-value="(v: boolean) => emit('update:modelValue', v)"
  >
    <div v-loading="loading" class="space-y-3">
      <div class="flex items-center justify-between">
        <span class="text-xs text-gray-500">
          共找到 <strong>{{ boms.length }}</strong> 个 BOM，可同时预览图纸与预计成本，或勾选 2~4 个 BOM 进行差异矩阵对比
        </span>
        <el-button
          type="primary"
          plain
          size="small"
          :disabled="compareIds.length < 2"
          @click="compareVisible = true"
        >
          并排对比 ({{ compareIds.length }})
        </el-button>
      </div>

      <el-empty v-if="!loading && boms.length === 0" description="该成品暂无可选 BOM" :image-size="70" />

      <div v-else class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
        <div
          v-for="b in boms"
          :key="b.id"
          class="flex flex-col overflow-hidden rounded-lg border bg-white transition hover:shadow-md"
          :class="b.id === selectedBomId ? 'border-blue-500 ring-2 ring-blue-100' : 'border-gray-200'"
        >
          <div
            class="relative flex h-36 cursor-pointer items-center justify-center bg-gray-50"
            @click="b.coverFileId && openLightbox(b.coverFileId, `${b.bomName} (${b.version})`)"
          >
            <img
              v-if="b.coverFileId && thumbUrls[b.coverFileId]"
              :src="thumbUrls[b.coverFileId]"
              :alt="b.bomName"
              class="h-full w-full object-cover"
            />
            <span v-else class="text-xs text-gray-400">暂无封面图</span>

            <div class="absolute left-2 top-2 flex gap-1">
              <el-tag v-if="b.isDefault" size="small" type="success" effect="dark">默认</el-tag>
              <el-tag size="small" type="primary" effect="dark">{{ b.version }}</el-tag>
            </div>
            <div class="absolute right-2 top-2" @click.stop>
              <el-checkbox
                :model-value="compareIds.includes(b.id)"
                @change="toggleCompare(b.id)"
              />
            </div>
          </div>

          <div class="flex flex-1 flex-col justify-between p-3">
            <div class="space-y-1.5">
              <div class="truncate font-semibold text-gray-800" :title="b.bomName">{{ b.bomName }}</div>
              <div class="flex flex-wrap items-center gap-1 text-xs">
                <span class="font-mono text-gray-400">{{ b.bomCode }}</span>
                <el-tag size="small" :type="bomTypeTag(b.bomType)">{{ labelOf(BOM_TYPE_OPTIONS, b.bomType) }}</el-tag>
                <el-tag size="small" :type="docStatusTag(b.docStatus)">
                  {{ labelOf(BOM_DOC_STATUS_OPTIONS, b.docStatus) }}
                </el-tag>
              </div>
              <div class="text-xs text-gray-500">
                子件 {{ b.itemCount }} 项 · 图纸 {{ b.imageCount }} 张
              </div>
              <div v-if="canViewInvCost" class="space-y-0.5 text-xs">
                <div>未税材料成本：<strong class="text-blue-600">¥{{ fmtMoney(b.estCostExclTax) }}</strong></div>
                <div>含税材料成本：<strong class="text-orange-600">¥{{ fmtMoney(b.estCostInclTax) }}</strong></div>
              </div>
            </div>

            <div class="mt-3 flex justify-end border-t border-gray-100 pt-2">
              <el-button type="primary" size="small" @click="handleSelect(b)">选用此 BOM</el-button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <BomCompareDrawer v-model="compareVisible" :bom-ids="compareIds" />

    <el-dialog v-model="previewVisible" :title="previewTitle" width="760px" top="5vh" append-to-body>
      <div class="flex max-h-[70vh] items-center justify-center overflow-auto">
        <img v-if="previewUrl" :src="previewUrl" :alt="previewTitle" class="max-h-[68vh] max-w-full object-contain" />
      </div>
    </el-dialog>
  </el-dialog>
</template>
