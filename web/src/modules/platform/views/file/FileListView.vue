<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh, Search, Upload } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useTable } from '@/kernel/composables/useTable'
import { AuditColumns, ListPageLayout, sortNumeric, useColumnConfig, type ColumnDef } from '@/kit'
import {
  deleteFile,
  downloadFileBlob,
  fetchFileObjectUrl,
  formatFileSize,
  isImageMime,
  listFiles,
  uploadFile,
  type FileMeta,
} from '@/modules/platform/api'

const { t } = useI18n()

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listFiles,
  { keyword: '', bizType: '', isTemp: '' },
)

const listColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'origName', label: t('platform.file.origName'), locked: true },
  { key: 'bizType', label: t('platform.file.bizType') },
  { key: 'tag', label: t('platform.file.tag') },
  { key: 'size', label: t('platform.file.size') },
  { key: 'mimeType', label: t('platform.file.mimeType') },
  { key: 'isTemp', label: t('platform.file.tempFlag') },
  { key: 'createdBy', label: t('common.createdBy'), defaultVisible: false },
  { key: 'createdAt', label: t('common.createdAt'), defaultVisible: false },
  { key: 'updatedBy', label: t('common.updatedBy'), defaultVisible: false },
  { key: 'updatedAt', label: t('common.updatedAt'), defaultVisible: false },
]))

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
    ElMessage.warning(t('platform.file.noFileSelected'))
    return
  }
  uploading.value = true
  try {
    await uploadFile(selectedFile.value, {
      bizType: uploadForm.bizType.trim() || undefined,
      tag: uploadForm.tag.trim() || undefined,
    })
    ElMessage.success(t('platform.file.uploadSuccess'))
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

let previewSeq = 0

async function openPreview(row: FileMeta) {
  revokePreviewUrl()
  const seq = ++previewSeq
  previewRow.value = row
  previewVisible.value = true
  previewLoading.value = true
  try {
    const url = await fetchFileObjectUrl(row.id, 'content')
    if (seq !== previewSeq) {
      URL.revokeObjectURL(url)
      return
    }
    previewUrl.value = url
  } catch {
    if (seq === previewSeq) previewVisible.value = false
  } finally {
    if (seq === previewSeq) previewLoading.value = false
  }
}

function closePreview() {
  previewSeq++
  previewVisible.value = false
  revokePreviewUrl()
}

async function onDownload(row: FileMeta) {
  await downloadFileBlob(row.id, row.origName)
}

async function onDelete(row: FileMeta) {
  try {
    await ElMessageBox.confirm(
      t('platform.file.deleteConfirm', { name: row.origName }),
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
        <el-form-item :label="t('platform.file.origName')">
          <el-input v-model="query.keyword" :placeholder="t('platform.file.origNamePlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('platform.file.bizType')">
          <el-input v-model="query.bizType" :placeholder="t('platform.file.bizTypePlaceholder')" clearable style="width: 150px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('platform.file.tempFlag')">
          <el-select v-model="query.isTemp" :placeholder="t('common.all')" clearable style="width: 120px">
            <el-option :label="t('platform.file.temp')" value="true" />
            <el-option :label="t('platform.file.bound')" value="false" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'file:upload'" type="primary" :icon="Upload" @click="openUpload">{{ t('platform.file.upload') }}</el-button>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isColVisible('origName')" prop="origName" :label="t('platform.file.origName')" min-width="220" show-overflow-tooltip sortable>
        <template #default="{ row }">
          <el-link v-if="isImageMime(row.mimeType)" type="primary" underline="never" @click="openPreview(row)">
            {{ row.origName }}
          </el-link>
          <span v-else>{{ row.origName }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('bizType')" prop="bizType" :label="t('platform.file.bizType')" min-width="130" show-overflow-tooltip sortable>
        <template #default="{ row }">{{ row.bizType || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('tag')" prop="tag" :label="t('platform.file.tag')" width="110" show-overflow-tooltip sortable>
        <template #default="{ row }">{{ row.tag || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('size')" prop="sizeBytes" :label="t('platform.file.size')" width="110" align="right" sortable :sort-method="sortNumeric('sizeBytes')">
        <template #default="{ row }">{{ formatFileSize(row.sizeBytes) }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('mimeType')" prop="mimeType" :label="t('platform.file.mimeType')" min-width="170" show-overflow-tooltip sortable>
        <template #default="{ row }">
          <span>{{ row.mimeType }}</span>
          <span v-if="row.width > 0 && row.height > 0" class="ml-1 text-xs text-slate-400">
            ({{ row.width }}×{{ row.height }})
          </span>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('isTemp')" prop="isTemp" :label="t('platform.file.tempFlag')" width="100" align="center" sortable>
        <template #default="{ row }">
          <el-tag size="small" :type="row.isTemp ? 'warning' : 'success'">
            {{ row.isTemp ? t('platform.file.temp') : t('platform.file.bound') }}
          </el-tag>
        </template>
      </el-table-column>
      <AuditColumns :is-visible="isColVisible" />
      <el-table-column :label="t('common.actions')" width="190" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-if="isImageMime(row.mimeType)" link type="primary" @click="openPreview(row)">
              {{ t('platform.file.preview') }}
            </el-button>
            <el-button link type="primary" @click="onDownload(row)">{{ t('platform.file.download') }}</el-button>
            <el-button v-perm="'file:remove'" link type="danger" @click="onDelete(row)">
              {{ t('common.delete') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="uploadVisible" :title="t('platform.file.uploadDialogTitle')" width="480px">
        <el-form :model="uploadForm" label-width="96px">
          <el-form-item :label="t('platform.file.chooseFile')" required>
            <input ref="fileInputRef" type="file" @change="onFileChange" />
          </el-form-item>
          <el-form-item :label="t('platform.file.bizType')">
            <el-input v-model="uploadForm.bizType" :placeholder="t('platform.file.bizTypePlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('platform.file.tag')">
            <el-input v-model="uploadForm.tag" :placeholder="t('platform.file.tagPlaceholder')" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="uploadVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="uploading" @click="submitUpload">{{ t('platform.file.upload') }}</el-button>
        </template>
      </el-dialog>

      <el-dialog v-model="previewVisible" :title="previewRow?.origName || t('platform.file.previewTitle')" width="680px" append-to-body @closed="revokePreviewUrl">
        <div v-loading="previewLoading" class="flex flex-col items-center justify-center min-h-[240px]">
          <img v-if="previewUrl" :src="previewUrl" :alt="previewRow?.origName" class="max-h-[480px] max-w-full object-contain rounded border border-slate-200" />
          <div v-if="previewRow" class="mt-3 text-xs text-slate-500 flex gap-4">
            <span>{{ t('platform.file.size') }}: {{ formatFileSize(previewRow.sizeBytes) }}</span>
            <span v-if="previewRow.width > 0 && previewRow.height > 0">
              {{ t('platform.file.dimensions') }}: {{ previewRow.width }}×{{ previewRow.height }}
            </span>
            <span>{{ previewRow.mimeType }}</span>
          </div>
        </div>
        <template #footer>
          <el-button @click="closePreview">{{ t('platform.file.close') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
