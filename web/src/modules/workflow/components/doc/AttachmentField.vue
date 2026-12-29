<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, type UploadRequestOptions } from 'element-plus'
import { Delete, Document, Download, UploadFilled, View } from '@element-plus/icons-vue'
import { fetchAttachmentBlob, uploadWorkflowFile, type AttachmentRef } from '@/modules/workflow/api'
import { fetchFileBlob } from '@/modules/platform/api/file'

const props = withDefaults(
  defineProps<{
    modelValue?: AttachmentRef[]
    readonly?: boolean
    instanceId?: string
    maxCount?: number
    maxSizeMB?: number
    accept?: string
  }>(),
  {
    modelValue: () => [],
    readonly: false,
    instanceId: '',
    maxCount: 5,
    maxSizeMB: 20,
    accept: '',
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: AttachmentRef[]): void
}>()

const { t } = useI18n()

const uploadingCount = ref(0)
const previewVisible = ref(false)
const previewUrl = ref('')
const previewName = ref('')
const localUrlMap = new Map<string, string>()

onBeforeUnmount(() => {
  for (const url of localUrlMap.values()) {
    URL.revokeObjectURL(url)
  }
  localUrlMap.clear()
})

function beforeUpload(file: File): boolean {
  const currentLen = (props.modelValue || []).length + uploadingCount.value
  if (currentLen >= props.maxCount) {
    ElMessage.warning(t('workflow.doc.uploadMaxCount', { count: props.maxCount }))
    return false
  }
  if (props.maxSizeMB > 0 && file.size > props.maxSizeMB * 1024 * 1024) {
    ElMessage.warning(t('workflow.doc.uploadMaxSize', { name: file.name, size: props.maxSizeMB }))
    return false
  }
  return true
}

async function handleUpload(options: UploadRequestOptions) {
  const file = options.file as File
  uploadingCount.value += 1
  try {
    const refItem = await uploadWorkflowFile(file)
    // 缓存本地预览地址，保证草稿/未提交态也可立即预览或下载
    if (refItem.fileId) {
      localUrlMap.set(refItem.fileId, URL.createObjectURL(file))
    }
    const next = [...(props.modelValue || []), refItem]
    emit('update:modelValue', next)
    options.onSuccess?.(refItem as any)
  } catch (err: any) {
    options.onError?.(err)
  } finally {
    uploadingCount.value = Math.max(0, uploadingCount.value - 1)
  }
}

function removeAt(idx: number) {
  const next = [...(props.modelValue || [])]
  const [removed] = next.splice(idx, 1)
  if (removed?.fileId && localUrlMap.has(removed.fileId)) {
    URL.revokeObjectURL(localUrlMap.get(removed.fileId)!)
    localUrlMap.delete(removed.fileId)
  }
  emit('update:modelValue', next)
}

function formatSize(bytes?: number): string {
  if (!bytes) return ''
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}

function isImage(mime?: string): boolean {
  return Boolean(mime && mime.toLowerCase().startsWith('image/'))
}

function canPreview(mime?: string): boolean {
  if (!mime) return false
  return isImage(mime) || mime === 'application/pdf'
}

async function resolveFileUrl(item: AttachmentRef, inline: boolean): Promise<{ url: string; shouldRevoke: boolean }> {
  const localUrl = localUrlMap.get(item.fileId)
  if (localUrl) {
    return { url: localUrl, shouldRevoke: false }
  }
  const blob = props.instanceId
    ? await fetchAttachmentBlob(props.instanceId, item.fileId, inline)
    : await fetchFileBlob(item.fileId, inline ? 'content' : 'download')
  return { url: URL.createObjectURL(blob), shouldRevoke: true }
}

async function openFile(item: AttachmentRef, inline: boolean) {
  const { url, shouldRevoke } = await resolveFileUrl(item, inline)
  if (inline && isImage(item.mime)) {
    previewName.value = item.name || t('workflow.doc.imagePreview')
    previewUrl.value = url
    previewVisible.value = true
    if (shouldRevoke) {
      setTimeout(() => URL.revokeObjectURL(url), 120_000)
    }
    return
  }
  if (inline) {
    window.open(url, '_blank')
  } else {
    const a = document.createElement('a')
    a.href = url
    a.download = item.name || 'attachment'
    a.click()
  }
  if (shouldRevoke) {
    setTimeout(() => URL.revokeObjectURL(url), 60_000)
  }
}
</script>

<template>
  <div class="w-full space-y-2.5">
    <!-- 拖拽 + 点击上传区 -->
    <el-upload
      v-if="!readonly"
      drag
      multiple
      :accept="accept"
      :show-file-list="false"
      :before-upload="beforeUpload"
      :http-request="handleUpload"
      :disabled="(modelValue || []).length >= maxCount"
      class="wf-upload-dragger"
    >
      <div class="flex flex-col items-center justify-center py-2.5">
        <el-icon class="text-slate-400 mb-1.5" :size="26">
          <UploadFilled />
        </el-icon>
        <div class="text-xs text-slate-600 dark:text-slate-300">
          {{ t('workflow.doc.uploadDragPrefix') }}<span class="text-[var(--el-color-primary)] font-medium">{{ t('workflow.doc.uploadClick') }}</span>
          <span v-if="uploadingCount > 0" class="ml-1.5 text-[var(--el-color-primary)]">
            {{ t('workflow.doc.uploadingCount', { count: uploadingCount }) }}
          </span>
        </div>
        <div class="mt-1 text-[11px] text-slate-400">
          {{ t('workflow.doc.uploadHint', { maxCount, maxSizeMB }) }}{{ accept ? ` (${accept})` : '' }}
        </div>
      </div>
    </el-upload>

    <div v-if="(modelValue || []).length === 0 && readonly" class="text-xs text-slate-400">{{ t('workflow.doc.noAttachment') }}</div>

    <div v-else class="space-y-1.5">
      <div
        v-for="(item, idx) in modelValue || []"
        :key="item.fileId || idx"
        class="flex items-center justify-between gap-2 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50/70 dark:bg-slate-800/60 px-3 py-2 text-xs"
      >
        <div class="flex min-w-0 items-center gap-2">
          <el-icon class="shrink-0 text-[var(--el-color-primary)]" :size="15"><Document /></el-icon>
          <span class="truncate font-medium text-slate-700 dark:text-slate-200">{{ item.name }}</span>
          <span v-if="item.size" class="shrink-0 text-slate-400">{{ formatSize(item.size) }}</span>
          <el-tag v-if="!instanceId" size="small" type="info" effect="plain" class="!h-4 !px-1 !text-[10px]">
            {{ t('workflow.doc.pendingSubmit') }}
          </el-tag>
        </div>
        <div class="flex shrink-0 items-center gap-0.5 sm:gap-1">
          <el-button
            v-if="canPreview(item.mime)"
            size="small"
            text
            type="primary"
            :icon="View"
            @click="openFile(item, true)"
          >
            <span class="hidden sm:inline">{{ t('workflow.doc.preview') }}</span>
          </el-button>
          <el-button
            size="small"
            text
            type="primary"
            :icon="Download"
            @click="openFile(item, false)"
          >
            <span class="hidden sm:inline">{{ t('workflow.doc.download') }}</span>
          </el-button>
          <el-button
            v-if="!readonly"
            size="small"
            text
            type="danger"
            :icon="Delete"
            @click="removeAt(idx)"
          />
        </div>
      </div>
    </div>

    <el-dialog v-model="previewVisible" :title="previewName" width="min(760px, 95vw)" append-to-body>
      <div class="flex items-center justify-center max-h-[70vh] overflow-auto">
        <img v-if="previewUrl" :src="previewUrl" :alt="previewName" class="max-w-full max-h-[66vh] rounded object-contain" />
      </div>
    </el-dialog>
  </div>
</template>

<style scoped>
.wf-upload-dragger :deep(.el-upload-dragger) {
  padding: 10px 16px;
}
</style>
