<script setup lang="ts">
import { computed, ref } from 'vue'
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
    title: '数据导入',
    tip: '请先下载标准 Excel 模板，按列头填写数据后上传（单据类导入默认生成草稿）。',
    showDedup: true,
  },
)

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
    ElMessage.warning('请先选择需要导入的 Excel 文件')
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
    ElMessage.success(res.async ? '导入任务已转入后台异步执行' : `导入完成：成功 ${res.successRows} 行`)
    visible.value = false
    resetState()
    emit('imported')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <el-dialog v-model="visible" :title="title" width="680px" @closed="resetState">
    <el-steps :active="step" finish-status="success" simple class="mb-4">
      <el-step title="1. 上传并预检" />
      <el-step title="2. 核对结果并确认导入" />
    </el-steps>

    <div v-if="step === 0" class="space-y-4">
      <div class="flex items-center justify-between rounded bg-blue-50 px-3 py-2 text-xs text-blue-700">
        <span>{{ tip }}</span>
        <el-button type="primary" link size="small" @click="handleDownloadTemplate">下载模板</el-button>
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
        <div class="py-4 text-sm text-gray-600">将 Excel 文件拖到此处，或点击选择文件</div>
      </el-upload>

      <div class="flex flex-wrap items-center gap-6 text-sm">
        <el-radio-group v-model="mode" size="small">
          <el-radio-button value="atomic">原子模式（任一错误全部拒绝）</el-radio-button>
          <el-radio-button value="partial">部分导入（跳过错误行）</el-radio-button>
        </el-radio-group>
        <el-checkbox v-if="showDedup" v-model="dedupByExtNo">按外部单号去重</el-checkbox>
      </div>
    </div>

    <div v-else-if="previewResult" class="space-y-3">
      <div class="grid grid-cols-3 gap-3 text-center">
        <div class="rounded bg-gray-50 p-3">
          <div class="text-xs text-gray-500">总行数</div>
          <div class="text-xl font-bold tabular-nums">{{ previewResult.totalRows }}</div>
        </div>
        <div class="rounded bg-emerald-50 p-3">
          <div class="text-xs text-emerald-700">预检通过</div>
          <div class="text-xl font-bold tabular-nums text-emerald-700">{{ previewResult.successRows }}</div>
        </div>
        <div class="rounded bg-red-50 p-3">
          <div class="text-xs text-red-700">预检失败</div>
          <div class="text-xl font-bold tabular-nums text-red-700">{{ previewResult.failedRows }}</div>
        </div>
      </div>

      <div v-if="previewResult.errors?.length" class="space-y-2">
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-red-600">错误明细（前 100 条）</span>
          <el-button
            v-if="previewResult.errorFileId"
            link
            type="danger"
            size="small"
            @click="handleDownloadError"
          >
            下载错误报告 Excel
          </el-button>
        </div>
        <el-table :data="previewResult.errors.slice(0, 100)" border size="small" max-height="220">
          <el-table-column prop="rowNum" label="行号" width="80" align="center" />
          <el-table-column prop="field" label="字段" width="130" />
          <el-table-column prop="message" label="错误原因" min-width="220" />
        </el-table>
      </div>
    </div>

    <template #footer>
      <template v-if="step === 0">
        <el-button @click="visible = false">取消</el-button>
        <el-button type="primary" :loading="loading" @click="handlePreview">开始预检</el-button>
      </template>
      <template v-else>
        <el-button @click="step = 0">重新上传</el-button>
        <el-button
          type="primary"
          :loading="loading"
          :disabled="!previewResult || (mode === 'atomic' && previewResult.failedRows > 0) || previewResult.successRows === 0"
          @click="handleCommit"
        >
          确认正式导入
        </el-button>
      </template>
    </template>
  </el-dialog>
</template>
