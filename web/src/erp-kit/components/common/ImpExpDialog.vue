<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, type UploadFile } from 'element-plus'
import {
  commitImport,
  downloadJobFile,
  downloadTemplate,
  previewImport,
  type PreviewResponse,
} from '@/modules/platform/api'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    providerKey: string
    title?: string
    tip?: string
    extra?: Record<string, any>
    showDedup?: boolean
  }>(),
  {
    title: '',
    tip: '',
    showDedup: true,
  },
)

const { t } = useI18n()
const resolvedTitle = computed(() => props.title || t('erpKit.impexp.defaultTitle'))
const resolvedTip = computed(() => props.tip || t('erpKit.impexp.defaultTip'))

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'imported'): void
}>()

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const step = ref<0 | 1>(0)
const loading = ref(false)
const mode = ref<'atomic' | 'partial'>('atomic')
const dedupByExtNo = ref(true)
const selectedFile = ref<File | null>(null)
const previewResult = ref<PreviewResponse | null>(null)

function resetState() {
  step.value = 0
  selectedFile.value = null
  previewResult.value = null
}

function handleFileChange(uploadFile: UploadFile) {
  selectedFile.value = uploadFile.raw || null
}

async function handleDownloadTemplate() {
  await downloadTemplate(props.providerKey, `${props.providerKey}_template.xlsx`)
}

async function handlePreview() {
  if (!selectedFile.value) {
    ElMessage.warning(t('erpKit.impexp.selectFileFirst'))
    return
  }
  loading.value = true
  try {
    previewResult.value = await previewImport(props.providerKey, selectedFile.value, {
      mode: mode.value,
      dedupByExtNo: dedupByExtNo.value,
      extra: props.extra,
    })
    step.value = 1
  } finally {
    loading.value = false
  }
}

async function handleDownloadError() {
  if (!previewResult.value?.errorFileId) return
  await downloadJobFile(previewResult.value.errorFileId, `${props.providerKey}_errors.xlsx`)
}

async function handleCommit() {
  if (!previewResult.value) return
  loading.value = true
  try {
    const res = await commitImport(props.providerKey, {
      file: previewResult.value.fileId ? undefined : selectedFile.value,
      fileId: previewResult.value.fileId,
      origName: selectedFile.value?.name,
      mode: mode.value,
      dedupByExtNo: dedupByExtNo.value,
      extra: props.extra,
    })
    ElMessage.success(res.async ? t('erpKit.impexp.asyncStarted') : t('erpKit.impexp.importDone', { count: res.successRows }))
    visible.value = false
    resetState()
    emit('imported')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <el-dialog v-model="visible" :title="resolvedTitle" width="680px" @closed="resetState">
    <el-steps :active="step" finish-status="success" simple class="mb-4">
      <el-step :title="t('erpKit.impexp.step1')" />
      <el-step :title="t('erpKit.impexp.step2')" />
    </el-steps>

    <div v-if="step === 0" class="space-y-4">
      <div class="flex items-center justify-between rounded bg-blue-50 px-3 py-2 text-xs text-blue-700">
        <span>{{ resolvedTip }}</span>
        <el-button type="primary" link size="small" @click="handleDownloadTemplate">{{ t('erpKit.impexp.downloadTemplate') }}</el-button>
      </div>

      <slot name="options" />

      <el-upload
        drag
        action=""
        :auto-upload="false"
        :limit="1"
        accept=".xlsx,.xls"
        :on-change="handleFileChange"
      >
        <div class="py-4 text-sm text-gray-600">{{ t('erpKit.impexp.dragTip') }}</div>
      </el-upload>

      <div class="flex flex-wrap items-center gap-6 text-sm">
        <el-radio-group v-model="mode" size="small">
          <el-radio-button value="atomic">{{ t('erpKit.impexp.modeAtomic') }}</el-radio-button>
          <el-radio-button value="partial">{{ t('erpKit.impexp.modePartial') }}</el-radio-button>
        </el-radio-group>
        <el-checkbox v-if="showDedup" v-model="dedupByExtNo">{{ t('erpKit.impexp.dedupByExtNo') }}</el-checkbox>
      </div>
    </div>

    <div v-else-if="previewResult" class="space-y-3">
      <div class="grid grid-cols-3 gap-3 text-center">
        <div class="rounded bg-gray-50 p-3">
          <div class="text-xs text-gray-500">{{ t('erpKit.impexp.totalRows') }}</div>
          <div class="text-xl font-bold tabular-nums">{{ previewResult.totalRows }}</div>
        </div>
        <div class="rounded bg-emerald-50 p-3">
          <div class="text-xs text-emerald-700">{{ t('erpKit.impexp.successRows') }}</div>
          <div class="text-xl font-bold tabular-nums text-emerald-700">{{ previewResult.successRows }}</div>
        </div>
        <div class="rounded bg-red-50 p-3">
          <div class="text-xs text-red-700">{{ t('erpKit.impexp.failedRows') }}</div>
          <div class="text-xl font-bold tabular-nums text-red-700">{{ previewResult.failedRows }}</div>
        </div>
      </div>

      <div v-if="previewResult.errors?.length" class="space-y-2">
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-red-600">{{ t('erpKit.impexp.errorDetailTitle') }}</span>
          <el-button
            v-if="previewResult.errorFileId"
            link
            type="danger"
            size="small"
            @click="handleDownloadError"
          >
            {{ t('erpKit.impexp.downloadErrorReport') }}
          </el-button>
        </div>
        <el-table :data="previewResult.errors.slice(0, 100)" border size="small" max-height="220">
          <el-table-column prop="rowNum" :label="t('erpKit.impexp.colRowNum')" width="80" align="center" />
          <el-table-column prop="field" :label="t('erpKit.impexp.colField')" width="130" />
          <el-table-column prop="message" :label="t('erpKit.impexp.colMessage')" min-width="220" />
        </el-table>
      </div>
    </div>

    <template #footer>
      <template v-if="step === 0">
        <el-button @click="visible = false">{{ t('erpKit.impexp.cancel') }}</el-button>
        <el-button type="primary" :loading="loading" @click="handlePreview">{{ t('erpKit.impexp.startPreview') }}</el-button>
      </template>
      <template v-else>
        <el-button @click="step = 0">{{ t('erpKit.impexp.reupload') }}</el-button>
        <el-button
          type="primary"
          :loading="loading"
          :disabled="!previewResult || (mode === 'atomic' && previewResult.failedRows > 0) || previewResult.successRows === 0"
          @click="handleCommit"
        >
          {{ t('erpKit.impexp.confirmCommit') }}
        </el-button>
      </template>
    </template>
  </el-dialog>
</template>
