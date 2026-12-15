<script setup lang="ts">
import { onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh, Search, Upload } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useTable } from '@/kernel/composables/useTable'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
import { formatDateTime } from '@/utils/time'
import {
  deleteFile,
  downloadFileBlob,
  fetchFileObjectUrl,
  formatFileSize,
  isImageMime,
  listFiles,
  uploadFile,
  type FileMeta,
} from '../api'

const { t } = useI18n()

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listFiles,
  { keyword: '', bizType: '', isTemp: '' },
)

const listColumnDefs: ColumnDef[] = [
  { key: 'origName', label: t('file.origName'), locked: true },
  { key: 'bizType', label: t('file.bizType') },
  { key: 'tag', label: t('file.tag') },
  { key: 'size', label: t('file.size') },
  { key: 'mimeType', label: t('file.mimeType') },
  { key: 'isTemp', label: t('file.tempFlag') },
  { key: 'createdAt', label: t('file.uploadedAt') },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('file.file.list', listColumnDefs)

const uploadVisible = ref(false)
const uploading = ref(false)
const fileInputRef = ref<HTMLInputElement | null>(null)
const selectedFile = ref<File | null>(null)
const uploadForm = reactive({ bizType: '', tag: '' })

const previewVisible = ref(false)
const previewLoading = ref(false)
const previewUrl = ref('')
const previewRow = ref<FileMeta | null>(null)

function openUpload() {
  selectedFile.value = null
  uploadForm.bizType = ''
  uploadForm.tag = ''
  if (fileInputRef.value) {
    fileInputRef.value.value = ''
  }
  uploadVisible.value = true
}

function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  selectedFile.value = input.files?.[0] || null
}

async function submitUpload() {
  if (!selectedFile.value) {
    ElMessage.warning(t('file.noFileSelected'))
    return
  }
  uploading.value = true
  try {
    await uploadFile(selectedFile.value, {
      bizType: uploadForm.bizType.trim() || undefined,
      tag: uploadForm.tag.trim() || undefined,
    })
    ElMessage.success(t('file.uploadSuccess'))
    uploadVisible.value = false
    await load()
  } finally {
    uploading.value = false
  }
}

function revokePreviewUrl() {
  if (previewUrl.value) {
    URL.revokeObjectURL(previewUrl.value)
    previewUrl.value = ''
  }
}

async function openPreview(row: FileMeta) {
  revokePreviewUrl()
  previewRow.value = row
  previewVisible.value = true
  previewLoading.value = true
  try {
    previewUrl.value = await fetchFileObjectUrl(row.id, 'content')
  } finally {
    previewLoading.value = false
  }
}

function closePreview() {
  previewVisible.value = false
  revokePreviewUrl()
}

async function onDownload(row: FileMeta) {
  await downloadFileBlob(row.id, row.origName)
}

async function onDelete(row: FileMeta) {
  try {
    await ElMessageBox.confirm(
      t('file.deleteConfirm', { name: row.origName }),
      t('common.confirmTitle'),
      { type: 'warning' },
    )
  } catch {
    return
  }
  await deleteFile(row.id)
  ElMessage.success(t('common.deleted'))
  await load()
}

onMounted(load)
onBeforeUnmount(revokePreviewUrl)
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="listColumnDefs"
    :total="total"
    @refresh="load"
    @page-change="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="search">
        <el-form-item :label="t('file.origName')">
          <el-input v-model="query.keyword" :placeholder="t('file.origNamePlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('file.bizType')">
          <el-input v-model="query.bizType" :placeholder="t('file.bizTypePlaceholder')" clearable style="width: 150px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('file.tempFlag')">
          <el-select v-model="query.isTemp" :placeholder="t('common.all')" clearable style="width: 120px">
            <el-option :label="t('file.temp')" value="true" />
            <el-option :label="t('file.bound')" value="false" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'file:upload'" type="primary" :icon="Upload" @click="openUpload">{{ t('file.upload') }}</el-button>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isColVisible('origName')" :label="t('file.origName')" min-width="220" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link v-if="isImageMime(row.mimeType)" type="primary" underline="never" @click="openPreview(row)">
            {{ row.origName }}
          </el-link>
          <span v-else>{{ row.origName }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('bizType')" prop="bizType" :label="t('file.bizType')" min-width="130" show-overflow-tooltip>
        <template #default="{ row }">{{ row.bizType || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('tag')" prop="tag" :label="t('file.tag')" width="110" show-overflow-tooltip>
        <template #default="{ row }">{{ row.tag || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('size')" :label="t('file.size')" width="110" align="right">
        <template #default="{ row }">{{ formatFileSize(row.sizeBytes) }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('mimeType')" :label="t('file.mimeType')" min-width="170" show-overflow-tooltip>
        <template #default="{ row }">
          <span>{{ row.mimeType }}</span>
          <span v-if="row.width > 0 && row.height > 0" class="ml-1 text-xs text-slate-400">
            ({{ row.width }}×{{ row.height }})
          </span>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('isTemp')" :label="t('file.tempFlag')" width="100" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="row.isTemp ? 'warning' : 'success'">
            {{ row.isTemp ? t('file.temp') : t('file.bound') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('createdAt')" :label="t('file.uploadedAt')" width="180">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="190" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button v-if="isImageMime(row.mimeType)" link type="primary" @click="openPreview(row)">
              {{ t('file.preview') }}
            </el-button>
            <el-button link type="primary" @click="onDownload(row)">{{ t('file.download') }}</el-button>
            <el-button v-perm="'file:remove'" link type="danger" @click="onDelete(row)">
              {{ t('common.delete') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="uploadVisible" :title="t('file.uploadDialogTitle')" width="480px">
        <el-form :model="uploadForm" label-width="96px">
          <el-form-item :label="t('file.chooseFile')" required>
            <input ref="fileInputRef" type="file" @change="onFileChange" />
          </el-form-item>
          <el-form-item :label="t('file.bizType')">
            <el-input v-model="uploadForm.bizType" :placeholder="t('file.bizTypePlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('file.tag')">
            <el-input v-model="uploadForm.tag" :placeholder="t('file.tagPlaceholder')" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="uploadVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="uploading" @click="submitUpload">{{ t('file.upload') }}</el-button>
        </template>
      </el-dialog>

      <el-dialog v-model="previewVisible" :title="previewRow?.origName || t('file.previewTitle')" width="680px" append-to-body @closed="revokePreviewUrl">
        <div v-loading="previewLoading" class="flex flex-col items-center justify-center min-h-[240px]">
          <img v-if="previewUrl" :src="previewUrl" :alt="previewRow?.origName" class="max-h-[480px] max-w-full object-contain rounded border border-slate-200" />
          <div v-if="previewRow" class="mt-3 text-xs text-slate-500 flex gap-4">
            <span>{{ t('file.size') }}: {{ formatFileSize(previewRow.sizeBytes) }}</span>
            <span v-if="previewRow.width > 0 && previewRow.height > 0">
              {{ t('file.dimensions') }}: {{ previewRow.width }}×{{ previewRow.height }}
            </span>
            <span>{{ previewRow.mimeType }}</span>
          </div>
        </div>
        <template #footer>
          <el-button @click="closePreview">{{ t('file.close') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
