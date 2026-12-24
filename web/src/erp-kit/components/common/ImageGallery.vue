<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, type UploadRequestOptions } from 'element-plus'
import {
  deleteFile,
  downloadFileBlob,
  fetchFileObjectUrl,
  formatFileSize,
  isImageMime,
  uploadFile,
  type FileMeta,
} from '@/modules/platform/api'

export interface GalleryItem {
  fileId: string
  origName: string
  mimeType: string
  sizeBytes?: number
  tag?: string
  isCover?: boolean
}

const props = withDefaults(
  defineProps<{
    modelValue: GalleryItem[]
    bizType: string
    bizId?: string
    readonly?: boolean
    canUpload?: boolean
    canDelete?: boolean
    uploadFn?: (file: File, opts: { bizType: string; bizId?: string; tag: string }) => Promise<FileMeta>
    deleteFn?: (fileId: string) => Promise<void>
    tags?: string[]
    allowCover?: boolean
  }>(),
  {
    bizId: '',
    readonly: false,
    canUpload: true,
    canDelete: true,
    uploadFn: undefined,
    deleteFn: undefined,
    tags: () => ['appearance', 'drawing', 'spec', 'attachment'],
    allowCover: true,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', items: GalleryItem[]): void
  (e: 'uploaded', meta: FileMeta): void
}>()

const { t } = useI18n()

const activeTag = ref('all')
const uploadTag = ref(props.tags[0] || 'appearance')
const uploading = ref(false)

const thumbUrls = reactive<Record<string, string>>({})
const previewVisible = ref(false)
const previewTitle = ref('')
const previewUrl = ref('')
const previewIsPdf = ref(false)

function tagLabel(tag: string): string {
  const key = `erpKit.gallery.tags.${tag}`
  return t(key) !== key ? t(key) : tag
}

const filteredItems = computed(() =>
  activeTag.value === 'all'
    ? props.modelValue
    : props.modelValue.filter((i) => (i.tag || 'attachment') === activeTag.value),
)

async function ensureThumb(item: GalleryItem) {
  if (!isImageMime(item.mimeType) || thumbUrls[item.fileId]) return
  try {
    thumbUrls[item.fileId] = await fetchFileObjectUrl(item.fileId, 'thumb')
  } catch {
    try {
      thumbUrls[item.fileId] = await fetchFileObjectUrl(item.fileId, 'content')
    } catch {
      // ignore load failure
    }
  }
}

watch(
  () => props.modelValue,
  (items) => {
    for (const item of items) {
      ensureThumb(item)
    }
  },
  { deep: true, immediate: true },
)

onUnmounted(() => {
  for (const url of Object.values(thumbUrls)) {
    URL.revokeObjectURL(url)
  }
  if (previewUrl.value) URL.revokeObjectURL(previewUrl.value)
})

async function handleCustomUpload(opts: UploadRequestOptions) {
  uploading.value = true
  try {
    const uploadOpts = {
      bizType: props.bizType,
      bizId: props.bizId || undefined,
      tag: uploadTag.value,
    }
    const meta = props.uploadFn
      ? await props.uploadFn(opts.file as File, uploadOpts)
      : await uploadFile(opts.file as File, uploadOpts)
    const next: GalleryItem[] = [
      ...props.modelValue,
      {
        fileId: meta.id,
        origName: meta.origName,
        mimeType: meta.mimeType,
        sizeBytes: meta.sizeBytes,
        tag: meta.tag || uploadTag.value,
        isCover: props.modelValue.length === 0 && isImageMime(meta.mimeType),
      },
    ]
    emit('update:modelValue', next)
    emit('uploaded', meta)
    ElMessage.success(t('erpKit.gallery.uploadSuccess'))
  } finally {
    uploading.value = false
  }
}

async function openPreview(item: GalleryItem) {
  if (previewUrl.value) {
    URL.revokeObjectURL(previewUrl.value)
    previewUrl.value = ''
  }
  previewTitle.value = item.origName
  previewIsPdf.value = item.mimeType === 'application/pdf'
  previewUrl.value = await fetchFileObjectUrl(item.fileId, 'content')
  previewVisible.value = true
}

function setCover(fileId: string) {
  const next = props.modelValue.map((i) => ({
    ...i,
    isCover: i.fileId === fileId,
  }))
  emit('update:modelValue', next)
}

async function handleRemove(item: GalleryItem) {
  if (props.deleteFn) {
    await props.deleteFn(item.fileId)
  } else {
    try {
      await deleteFile(item.fileId)
    } catch {
      // 若仅从业务引用解除或后端已清理则继续移除列表项
    }
  }
  const next = props.modelValue.filter((i) => i.fileId !== item.fileId)
  emit('update:modelValue', next)
}
</script>

<template>
  <div class="erp-image-gallery space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <el-radio-group v-model="activeTag" size="small">
        <el-radio-button value="all">{{ t('erpKit.gallery.all', { count: modelValue.length }) }}</el-radio-button>
        <el-radio-button v-for="tag in tags" :key="tag" :value="tag">
          {{ tagLabel(tag) }}
        </el-radio-button>
      </el-radio-group>

      <div v-if="!readonly && canUpload" class="flex items-center gap-2">
        <el-select v-model="uploadTag" size="small" style="width: 110px">
          <el-option v-for="tag in tags" :key="tag" :label="tagLabel(tag)" :value="tag" />
        </el-select>
        <el-upload
          action=""
          :show-file-list="false"
          :http-request="handleCustomUpload"
          accept="image/*,.pdf"
        >
          <el-button type="primary" size="small" :loading="uploading">{{ t('erpKit.gallery.uploadBtn') }}</el-button>
        </el-upload>
      </div>
    </div>

    <el-empty v-if="filteredItems.length === 0" :description="t('erpKit.gallery.empty')" :image-size="60" />

    <div v-else class="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4">
      <div
        v-for="item in filteredItems"
        :key="item.fileId"
        class="group relative overflow-hidden rounded-lg border border-gray-200 bg-white"
      >
        <div
          class="flex h-32 cursor-pointer items-center justify-center bg-gray-50"
          @click="openPreview(item)"
        >
          <img
            v-if="isImageMime(item.mimeType) && thumbUrls[item.fileId]"
            :src="thumbUrls[item.fileId]"
            :alt="item.origName"
            class="h-full w-full object-cover"
          />
          <div v-else class="px-2 text-center text-xs text-gray-500">
            <div class="font-semibold">{{ item.mimeType === 'application/pdf' ? t('erpKit.gallery.pdfDrawing') : t('erpKit.gallery.file') }}</div>
            <div class="mt-1 truncate">{{ item.origName }}</div>
          </div>
        </div>

        <el-tag
          v-if="item.isCover"
          size="small"
          type="success"
          effect="dark"
          class="absolute left-1.5 top-1.5"
        >
          {{ t('erpKit.gallery.cover') }}
        </el-tag>

        <div class="p-2 text-xs">
          <div class="truncate font-medium text-gray-700" :title="item.origName">{{ item.origName }}</div>
          <div class="mt-1 flex items-center justify-between text-gray-400">
            <span>{{ item.sizeBytes ? formatFileSize(item.sizeBytes) : '-' }}</span>
            <div class="flex items-center gap-1.5">
              <el-button
                v-if="!readonly && allowCover && isImageMime(item.mimeType) && !item.isCover"
                link
                type="primary"
                size="small"
                @click="setCover(item.fileId)"
              >
                {{ t('erpKit.gallery.cover') }}
              </el-button>
              <el-button
                link
                type="info"
                size="small"
                @click="downloadFileBlob(item.fileId, item.origName)"
              >
                {{ t('erpKit.gallery.download') }}
              </el-button>
              <el-button
                v-if="!readonly && canDelete"
                link
                type="danger"
                size="small"
                @click="handleRemove(item)"
              >
                {{ t('erpKit.gallery.remove') }}
              </el-button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <el-dialog v-model="previewVisible" :title="previewTitle" width="800px" top="5vh">
      <div class="flex max-h-[75vh] items-center justify-center overflow-auto">
        <iframe
          v-if="previewIsPdf && previewUrl"
          :src="previewUrl"
          class="h-[70vh] w-full border-0"
        />
        <img
          v-else-if="previewUrl"
          :src="previewUrl"
          :alt="previewTitle"
          class="max-h-[72vh] max-w-full object-contain"
        />
      </div>
    </el-dialog>
  </div>
</template>
