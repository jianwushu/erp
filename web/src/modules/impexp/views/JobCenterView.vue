<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ElMessage, type UploadFile } from 'element-plus'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { formatDateTime } from '@/utils/time'
import {
  commitImport,
  downloadJobFile,
  downloadTemplate,
  exportProvider,
  listJobs,
  listProviders,
  previewImport,
  type ImpexpJob,
  type PreviewResponse,
  type ProviderInfo,
} from '../api'

const { t } = useI18n()
const jobTypeDict = useDict('impexp_job_type')
const jobStatusDict = useDict('impexp_job_status')

const providers = ref<ProviderInfo[]>([])
const providersLoading = ref(false)
const selectedProviderKey = ref('')
const actionLoading = ref(false)

const selectedProvider = computed(
  () => providers.value.find((p) => p.key === selectedProviderKey.value) || null,
)

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<ImpexpJob>(
  listJobs,
  { jobType: '', providerKey: '', status: '' },
)

// 两阶段导入弹窗状态
const importDialogVisible = ref(false)
const importStep = ref<0 | 1>(0)
const selectedFile = ref<File | null>(null)
const selectedFileName = ref('')
const importMode = ref<'atomic' | 'partial'>('atomic')
const dedupByExtNo = ref(false)
const previewLoading = ref(false)
const commitLoading = ref(false)
const previewResult = ref<PreviewResponse | null>(null)

const previewErrors = computed(() => (previewResult.value?.errors || []).slice(0, 100))
const canCommit = computed(() => {
  if (!previewResult.value) return false
  if (importMode.value === 'atomic' && previewResult.value.failedRows > 0) return false
  return true
})

let pollTimer: number | null = null

async function loadProviders() {
  providersLoading.value = true
  try {
    providers.value = await listProviders()
    if (!selectedProviderKey.value && providers.value.length > 0) {
      selectedProviderKey.value = providers.value[0].key
    }
  } finally {
    providersLoading.value = false
  }
}

async function onDownloadTemplate() {
  if (!selectedProvider.value) return
  actionLoading.value = true
  try {
    await downloadTemplate(selectedProvider.value.key, `${selectedProvider.value.key}_template.xlsx`)
    ElMessage.success(t('impexp.templateDownloaded'))
  } finally {
    actionLoading.value = false
  }
}

function openImportDialog() {
  if (!selectedProvider.value) return
  importStep.value = 0
  selectedFile.value = null
  selectedFileName.value = ''
  importMode.value = 'atomic'
  dedupByExtNo.value = false
  previewResult.value = null
  importDialogVisible.value = true
}

function onFileChange(uploadFile: UploadFile) {
  if (uploadFile.raw) {
    selectedFile.value = uploadFile.raw
    selectedFileName.value = uploadFile.name
  }
}

async function runPreview() {
  if (!selectedProvider.value) return
  if (!selectedFile.value) {
    ElMessage.warning(t('impexp.selectFileFirst'))
    return
  }
  previewLoading.value = true
  try {
    const res = await previewImport(selectedProvider.value.key, selectedFile.value, {
      mode: importMode.value,
      dedupByExtNo: dedupByExtNo.value,
    })
    previewResult.value = res
    importStep.value = 1
    await load()
  } finally {
    previewLoading.value = false
  }
}

async function runCommit() {
  if (!selectedProvider.value || !previewResult.value) return
  if (!canCommit.value) {
    ElMessage.warning(t('impexp.atomicBlocked'))
    return
  }
  commitLoading.value = true
  try {
    const res = await commitImport(selectedProvider.value.key, {
      file: previewResult.value.fileId ? null : selectedFile.value,
      fileId: previewResult.value.fileId,
      origName: selectedFileName.value,
      mode: importMode.value,
      dedupByExtNo: dedupByExtNo.value,
    })
    if (res.async) {
      ElMessage.success(t('impexp.importAsyncTip'))
    } else {
      ElMessage.success(
        t('impexp.importSuccess', {
          successRows: res.successRows,
          failedRows: res.failedRows,
        }),
      )
    }
    importDialogVisible.value = false
    await load()
  } finally {
    commitLoading.value = false
  }
}

async function onExport(asyncMode: boolean) {
  if (!selectedProvider.value) return
  actionLoading.value = true
  try {
    const res = await exportProvider(selectedProvider.value.key, {}, asyncMode)
    if (res.async) {
      ElMessage.success(t('impexp.exportStartedAsync'))
    } else {
      ElMessage.success(t('impexp.exportSuccess'))
    }
    await load()
  } finally {
    actionLoading.value = false
  }
}

async function onDownloadJobFile(row: ImpexpJob, kind: 'result' | 'error') {
  const id = kind === 'error' ? row.errorFileId : row.fileId
  if (!id) return
  const suffix = kind === 'error' ? 'errors' : row.jobType
  await downloadJobFile(id, `${row.providerKey}_${suffix}.xlsx`)
}

async function onDownloadPreviewError() {
  if (!previewResult.value?.errorFileId || !selectedProvider.value) return
  await downloadJobFile(
    previewResult.value.errorFileId,
    `${selectedProvider.value.key}_preview_errors.xlsx`,
  )
}

function schedulePoll() {
  if (pollTimer !== null) return
  pollTimer = window.setInterval(() => {
    const hasRunning = list.value.some((j) => j.status === 'queued' || j.status === 'running')
    if (hasRunning) {
      void load()
    }
  }, 5000)
}

onMounted(async () => {
  await Promise.all([loadProviders(), load()])
  schedulePoll()
})

onUnmounted(() => {
  if (pollTimer !== null) {
    window.clearInterval(pollTimer)
    pollTimer = null
  }
})
</script>

<template>
  <div class="space-y-4">
    <!-- 顶部：快捷导入导出卡片 -->
    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div class="text-base font-semibold text-slate-800">{{ t('impexp.quickTitle') }}</div>
          <div class="text-xs text-slate-500 mt-0.5">{{ t('impexp.quickSubtitle') }}</div>
        </div>
        <div v-if="providers.length > 0" class="flex flex-wrap items-center gap-2">
          <el-select
            v-model="selectedProviderKey"
            :loading="providersLoading"
            :placeholder="t('impexp.selectProviderPlaceholder')"
            style="width: 240px"
            filterable
          >
            <el-option
              v-for="p in providers"
              :key="p.key"
              :label="`${p.name} (${p.key})`"
              :value="p.key"
            />
          </el-select>
          <el-button
            v-if="selectedProvider?.canImport"
            :loading="actionLoading"
            @click="onDownloadTemplate"
          >
            {{ t('impexp.downloadTemplate') }}
          </el-button>
          <el-button
            v-if="selectedProvider?.canImport"
            type="primary"
            :loading="actionLoading"
            @click="openImportDialog"
          >
            {{ t('impexp.openImport') }}
          </el-button>
          <el-button
            v-if="selectedProvider?.canExport"
            type="success"
            plain
            :loading="actionLoading"
            @click="onExport(false)"
          >
            {{ t('impexp.exportNow') }}
          </el-button>
          <el-button
            v-if="selectedProvider?.canExport"
            plain
            :loading="actionLoading"
            @click="onExport(true)"
          >
            {{ t('impexp.exportAsync') }}
          </el-button>
        </div>
        <el-alert
          v-else-if="!providersLoading"
          :title="t('impexp.noProviders')"
          type="info"
          :closable="false"
          show-icon
          class="w-full mt-2"
        />
      </div>
    </el-card>

    <!-- 下方：任务记录分页表格 -->
    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
        <el-form inline @submit.prevent="search">
          <el-form-item :label="t('impexp.jobType')">
            <el-select
              v-model="query.jobType"
              :placeholder="t('common.all')"
              clearable
              style="width: 120px"
            >
              <el-option
                v-for="d in jobTypeDict"
                :key="d.value"
                :label="resolveDictLabel(d)"
                :value="d.value"
              />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('impexp.status')">
            <el-select
              v-model="query.status"
              :placeholder="t('common.all')"
              clearable
              style="width: 140px"
            >
              <el-option
                v-for="d in jobStatusDict"
                :key="d.value"
                :label="resolveDictLabel(d)"
                :value="d.value"
              />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('impexp.provider')">
            <el-select
              v-model="query.providerKey"
              :placeholder="t('common.all')"
              clearable
              filterable
              style="width: 180px"
            >
              <el-option
                v-for="p in providers"
                :key="p.key"
                :label="p.name"
                :value="p.key"
              />
            </el-select>
          </el-form-item>
          <el-form-item>
            <el-button type="primary" native-type="submit">{{ t('common.search') }}</el-button>
            <el-button @click="reset">{{ t('common.reset') }}</el-button>
          </el-form-item>
        </el-form>
        <el-button @click="load">{{ t('impexp.refresh') }}</el-button>
      </div>

      <el-table :data="list" v-loading="loading" border stripe>
        <el-table-column :label="t('impexp.jobType')" width="100">
          <template #default="{ row }">
            <DictTag code="impexp_job_type" :value="row.jobType" />
          </template>
        </el-table-column>
        <el-table-column :label="t('impexp.provider')" min-width="180">
          <template #default="{ row }">
            <span class="font-medium text-slate-800">{{ row.providerName || row.providerKey }}</span>
            <span class="text-xs text-slate-400 ml-1">({{ row.providerKey }})</span>
            <el-tag v-if="row.summary?.dryRun" size="small" type="info" class="ml-1">Dry-Run</el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('impexp.status')" width="120">
          <template #default="{ row }">
            <DictTag code="impexp_job_status" :value="row.status" />
          </template>
        </el-table-column>
        <el-table-column :label="t('impexp.progress')" width="220">
          <template #default="{ row }">
            <span class="text-xs text-slate-600">
              {{ t('impexp.totalRows') }}: {{ row.totalRows }} /
              <span class="text-emerald-600">{{ t('impexp.successRows') }}: {{ row.successRows }}</span> /
              <span :class="row.failedRows > 0 ? 'text-rose-600 font-medium' : 'text-slate-400'">
                {{ t('impexp.failedRows') }}: {{ row.failedRows }}
              </span>
            </span>
          </template>
        </el-table-column>
        <el-table-column :label="t('common.createdAt')" width="180">
          <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
        </el-table-column>
        <el-table-column :label="t('impexp.finishedAt')" width="180">
          <template #default="{ row }">{{ row.finishedAt ? formatDateTime(row.finishedAt) : '-' }}</template>
        </el-table-column>
        <el-table-column :label="t('common.actions')" width="220" fixed="right">
          <template #default="{ row }">
            <el-button
              v-if="row.fileId"
              link
              type="primary"
              @click="onDownloadJobFile(row, 'result')"
            >
              {{ t('impexp.downloadResult') }}
            </el-button>
            <el-button
              v-if="row.errorFileId"
              link
              type="danger"
              @click="onDownloadJobFile(row, 'error')"
            >
              {{ t('impexp.downloadError') }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="flex justify-end mt-4">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          layout="total, prev, pager, next"
          @change="load"
        />
      </div>
    </el-card>

    <!-- 两阶段导入弹窗 -->
    <el-dialog
      v-model="importDialogVisible"
      :title="`${t('impexp.importDialogTitle')} - ${selectedProvider?.name || ''}`"
      width="720px"
      destroy-on-close
    >
      <el-steps :active="importStep" finish-status="success" simple class="mb-4">
        <el-step :title="t('impexp.stepUpload')" />
        <el-step :title="t('impexp.stepConfirm')" />
      </el-steps>

      <!-- Stage 1: 上传与预检 -->
      <div v-if="importStep === 0" class="space-y-4">
        <el-upload
          drag
          :auto-upload="false"
          :limit="1"
          accept=".xlsx"
          :on-change="onFileChange"
        >
          <div class="py-4">
            <div class="text-sm font-medium text-slate-700">{{ t('impexp.chooseFile') }}</div>
            <div class="text-xs text-slate-400 mt-1">{{ t('impexp.uploadTip') }}</div>
            <div v-if="selectedFileName" class="text-xs text-blue-600 mt-2">{{ selectedFileName }}</div>
          </div>
        </el-upload>
        <el-checkbox v-model="dedupByExtNo">{{ t('impexp.dedupByExtNo') }}</el-checkbox>
      </div>

      <!-- Stage 2: 预检结果与确认落库 -->
      <div v-else-if="previewResult" class="space-y-4">
        <el-alert
          :type="previewResult.failedRows > 0 ? 'warning' : 'success'"
          :closable="false"
          show-icon
          :title="
            t('impexp.previewSummary', {
              totalRows: previewResult.totalRows,
              totalDocs: previewResult.totalDocs,
              successRows: previewResult.successRows,
              failedRows: previewResult.failedRows,
            })
          "
        />

        <div v-if="previewErrors.length > 0" class="space-y-2">
          <div class="flex items-center justify-between">
            <span class="text-sm font-medium text-slate-700">{{ t('impexp.errorListTitle') }}</span>
            <el-button
              v-if="previewResult.errorFileId"
              type="danger"
              plain
              size="small"
              @click="onDownloadPreviewError"
            >
              {{ t('impexp.downloadError') }}
            </el-button>
          </div>
          <el-table :data="previewErrors" border size="small" max-height="240">
            <el-table-column prop="rowNum" :label="t('impexp.rowNum')" width="80" />
            <el-table-column prop="field" :label="t('impexp.field')" width="150" />
            <el-table-column prop="message" :label="t('impexp.errorMessage')" min-width="260" />
          </el-table>
        </div>

        <el-form label-width="110px">
          <el-form-item :label="t('impexp.importMode')">
            <el-radio-group v-model="importMode">
              <el-radio value="atomic">{{ t('impexp.modeAtomic') }}</el-radio>
              <el-radio value="partial">{{ t('impexp.modePartial') }}</el-radio>
            </el-radio-group>
          </el-form-item>
          <el-form-item>
            <el-checkbox v-model="dedupByExtNo">{{ t('impexp.dedupByExtNo') }}</el-checkbox>
          </el-form-item>
        </el-form>
      </div>

      <template #footer>
        <template v-if="importStep === 0">
          <el-button @click="importDialogVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="previewLoading" @click="runPreview">
            {{ t('impexp.runPreview') }}
          </el-button>
        </template>
        <template v-else>
          <el-button @click="importStep = 0">{{ t('impexp.reupload') }}</el-button>
          <el-button
            type="primary"
            :disabled="!canCommit"
            :loading="commitLoading"
            @click="runCommit"
          >
            {{ t('impexp.confirmCommit') }}
          </el-button>
        </template>
      </template>
    </el-dialog>
  </div>
</template>
