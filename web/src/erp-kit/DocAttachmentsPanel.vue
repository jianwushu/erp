<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox, type UploadFile } from 'element-plus'
import { Delete, Document, Download, Edit, Picture, Plus, Refresh, UploadFilled, View } from '@element-plus/icons-vue'
import {
  deleteBillAttachment,
  listBillAttachments,
  updateBillAttachment,
  uploadBillAttachment,
  type BillAttachment,
} from '@/modules/bill/api'
import {
  downloadFileBlob,
  fetchFileBlob,
  fetchFileObjectUrl,
  formatFileSize,
  isImageMime,
} from '@/modules/platform/api'
import { formatDate, formatDateTime } from './date'

const props = defineProps<{
  billType: string
  billId: string
  billNo?: string
}>()

const emit = defineEmits<{
  (e: 'change', count: number): void
}>()

const CATEGORIES = [
  { value: '', label: '全部', tagType: 'info' as const },
  { value: 'contract', label: '合同协议', tagType: 'primary' as const },
  { value: 'invoice', label: '发票凭证', tagType: 'success' as const },
  { value: 'delivery_note', label: '送货/物流回单', tagType: 'warning' as const },
  { value: 'payment_voucher', label: '收付款回单', tagType: 'info' as const },
  { value: 'quality_cert', label: '质检报告', tagType: 'primary' as const },
  { value: 'other', label: '其他附件', tagType: 'info' as const },
]

const UPLOAD_CATEGORIES = CATEGORIES.filter((c) => c.value !== '')

const ACCEPT_EXTS = '.pdf,.ofd,.jpg,.jpeg,.png,.webp,.xlsx,.xls,.docx,.csv'

const loading = ref(false)
const activeCategory = ref('')
const rows = ref<BillAttachment[]>([])
const total = ref(0)
const contractCount = ref(0)
const invoiceCount = ref(0)
const invoiceAmountTotal = ref<string | null>(null)

const thumbUrls = ref<Record<string, string>>({})

function revokeThumbs() {
  for (const url of Object.values(thumbUrls.value)) {
    URL.revokeObjectURL(url)
  }
  thumbUrls.value = {}
}

function categoryMeta(cat: string) {
  return CATEGORIES.find((c) => c.value === cat) || { value: cat, label: '其他附件', tagType: 'info' as const }
}

function isPdfMime(mime?: string, name?: string) {
  return (mime || '').toLowerCase() === 'application/pdf' || (name || '').toLowerCase().endsWith('.pdf')
}

function canPreview(row: BillAttachment) {
  return isImageMime(row.mimeType) || isPdfMime(row.mimeType, row.fileName)
}

async function load() {
  if (!props.billType || !props.billId) {
    rows.value = []
    total.value = 0
    return
  }
  loading.value = true
  try {
    const res = await listBillAttachments({
      billType: props.billType,
      billId: props.billId,
      category: activeCategory.value || undefined,
    })
    rows.value = res.list || []
    total.value = res.total || 0
    contractCount.value = res.contractCount || 0
    invoiceCount.value = res.invoiceCount || 0
    invoiceAmountTotal.value =
      res.invoiceAmountTotal !== undefined && res.invoiceAmountTotal !== null
        ? Number(res.invoiceAmountTotal).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
        : null
    emit('change', total.value)

    // 异步拉取图片缩略图
    for (const item of rows.value) {
      if (isImageMime(item.mimeType) && !thumbUrls.value[item.fileId]) {
        fetchFileObjectUrl(item.fileId, item.hasThumb ? 'thumb' : 'content')
          .then((url) => {
            thumbUrls.value = { ...thumbUrls.value, [item.fileId]: url }
          })
          .catch(() => {})
      }
    }
  } catch {
    rows.value = []
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.billType, props.billId, activeCategory.value],
  () => {
    load()
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  revokeThumbs()
  if (previewUrl.value) {
    URL.revokeObjectURL(previewUrl.value)
  }
})

// ==================== 上传凭证弹窗 ====================
const uploadDialogVisible = ref(false)
const uploading = ref(false)
const selectedFile = ref<File | null>(null)
const uploadForm = reactive({
  category: 'contract',
  docNo: '',
  docDate: '',
  amount: '',
  remark: '',
})

function openUpload(defaultCategory?: string) {
  selectedFile.value = null
  uploadForm.category = defaultCategory || (activeCategory.value || 'contract')
  uploadForm.docNo = ''
  uploadForm.docDate = ''
  uploadForm.amount = ''
  uploadForm.remark = ''
  uploadDialogVisible.value = true
}

function handleFileChange(uploadFile: UploadFile) {
  if (uploadFile.raw) {
    selectedFile.value = uploadFile.raw
  }
}

const docNoLabel = computed(() => {
  if (uploadForm.category === 'contract') return '合同编号'
  if (uploadForm.category === 'invoice') return '发票号码'
  if (uploadForm.category === 'delivery_note') return '运单/送货单号'
  if (uploadForm.category === 'payment_voucher') return '回单流水号'
  return '凭证编号'
})

const docDateLabel = computed(() => {
  if (uploadForm.category === 'contract') return '签约日期'
  if (uploadForm.category === 'invoice') return '开票日期'
  if (uploadForm.category === 'payment_voucher') return '付款/收款日期'
  return '凭证日期'
})

async function submitUpload() {
  if (!selectedFile.value) {
    ElMessage.warning('请先选择要上传的凭证文件')
    return
  }
  uploading.value = true
  try {
    await uploadBillAttachment({
      file: selectedFile.value,
      billType: props.billType,
      billId: props.billId,
      billNo: props.billNo,
      category: uploadForm.category,
      docNo: uploadForm.docNo.trim() || undefined,
      docDate: uploadForm.docDate || undefined,
      amount: uploadForm.amount.trim() || undefined,
      remark: uploadForm.remark.trim() || undefined,
    })
    ElMessage.success('凭证附件上传成功')
    uploadDialogVisible.value = false
    await load()
  } finally {
    uploading.value = false
  }
}

// ==================== 编辑凭证信息弹窗 ====================
const editDialogVisible = ref(false)
const editing = ref(false)
const editingId = ref('')
const editForm = reactive({
  category: 'other',
  docNo: '',
  docDate: '' as string | null,
  amount: '',
  remark: '',
})

function openEdit(row: BillAttachment) {
  editingId.value = row.id
  editForm.category = row.category || 'other'
  editForm.docNo = row.docNo || ''
  editForm.docDate = row.docDate ? formatDate(row.docDate) : ''
  editForm.amount = row.amount !== undefined && row.amount !== null ? String(row.amount) : ''
  editForm.remark = row.remark || ''
  editDialogVisible.value = true
}

async function submitEdit() {
  editing.value = true
  try {
    await updateBillAttachment(editingId.value, {
      category: editForm.category,
      docNo: editForm.docNo.trim(),
      docDate: editForm.docDate ? `${editForm.docDate}T00:00:00Z` : null,
      amount: editForm.amount.trim() ? editForm.amount.trim() : null,
      remark: editForm.remark.trim(),
    })
    ElMessage.success('凭证信息已更新')
    editDialogVisible.value = false
    await load()
  } finally {
    editing.value = false
  }
}

// ==================== 预览 / 下载 / 删除 ====================
const previewVisible = ref(false)
const previewTitle = ref('')
const previewUrl = ref('')
const previewKind = ref<'image' | 'pdf'>('image')

async function handlePreview(row: BillAttachment) {
  if (previewUrl.value) {
    URL.revokeObjectURL(previewUrl.value)
    previewUrl.value = ''
  }
  try {
    if (isImageMime(row.mimeType)) {
      previewUrl.value = await fetchFileObjectUrl(row.fileId, 'content')
      previewKind.value = 'image'
      previewTitle.value = row.fileName
      previewVisible.value = true
    } else if (isPdfMime(row.mimeType, row.fileName)) {
      const blob = await fetchFileBlob(row.fileId, 'content')
      const pdfBlob = new Blob([blob], { type: 'application/pdf' })
      previewUrl.value = URL.createObjectURL(pdfBlob)
      previewKind.value = 'pdf'
      previewTitle.value = row.fileName
      previewVisible.value = true
    } else {
      await handleDownload(row)
    }
  } catch {
    ElMessage.error('预览加载失败，请尝试下载查看')
  }
}

async function handleDownload(row: BillAttachment) {
  try {
    await downloadFileBlob(row.fileId, row.fileName)
  } catch {
    ElMessage.error('附件下载失败')
  }
}

async function handleDelete(row: BillAttachment) {
  try {
    await ElMessageBox.confirm(`确认删除凭证附件「${row.fileName}」？删除操作将记入单据日志。`, '确认删除', {
      type: 'warning',
    })
    await deleteBillAttachment(row.id, props.billNo)
    ElMessage.success('凭证附件已删除')
    await load()
  } catch {
    // 取消
  }
}

function formatAmount(val?: string | number | null) {
  if (val === undefined || val === null || val === '') return '-'
  const num = Number(val)
  if (!Number.isFinite(num)) return String(val)
  return num.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}
</script>

<template>
  <div v-loading="loading" class="space-y-3 py-1">
    <!-- 顶部统计与快捷操作栏 -->
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex flex-wrap items-center gap-2">
        <el-radio-group v-model="activeCategory" size="small">
          <el-radio-button v-for="c in CATEGORIES" :key="c.value" :value="c.value">
            {{ c.label }}
          </el-radio-button>
        </el-radio-group>
        <el-tag v-if="invoiceAmountTotal" size="small" type="success" effect="plain">
          已登发票合计：¥{{ invoiceAmountTotal }}（{{ invoiceCount }} 张）
        </el-tag>
        <el-tag v-else-if="contractCount || invoiceCount" size="small" type="info" effect="plain">
          合同 {{ contractCount }} 份 · 发票 {{ invoiceCount }} 张
        </el-tag>
      </div>

      <div class="flex items-center gap-2">
        <el-button size="small" :icon="Refresh" @click="load">刷新</el-button>
        <el-button size="small" type="primary" :icon="Plus" @click="openUpload()">上传凭证</el-button>
      </div>
    </div>

    <!-- 凭证附件表格 -->
    <el-empty
      v-if="!loading && !rows.length"
      description="暂无凭证附件（支持在单据审核前后随时上传合同、发票、物流回单等）"
      :image-size="64"
    >
      <div class="flex justify-center gap-2">
        <el-button size="small" type="primary" plain @click="openUpload('contract')">上传合同</el-button>
        <el-button size="small" type="success" plain @click="openUpload('invoice')">上传发票</el-button>
        <el-button size="small" plain @click="openUpload('delivery_note')">上传物流回单</el-button>
      </div>
    </el-empty>

    <el-table v-else :data="rows" border size="small" class="w-full">
      <el-table-column label="凭证分类" width="120">
        <template #default="{ row }">
          <el-tag :type="categoryMeta(row.category).tagType" size="small" effect="light">
            {{ categoryMeta(row.category).label }}
          </el-tag>
        </template>
      </el-table-column>

      <el-table-column label="凭证文件" min-width="220">
        <template #default="{ row }">
          <div class="flex items-center gap-2">
            <img
              v-if="isImageMime(row.mimeType) && thumbUrls[row.fileId]"
              :src="thumbUrls[row.fileId]"
              class="h-8 w-8 shrink-0 cursor-pointer rounded border border-gray-200 object-cover"
              @click="handlePreview(row)"
            />
            <el-icon v-else class="shrink-0 text-base text-slate-400">
              <Picture v-if="isImageMime(row.mimeType)" />
              <Document v-else />
            </el-icon>
            <div class="min-w-0 flex-1">
              <el-link
                type="primary"
                class="block truncate text-xs font-medium"
                :title="row.fileName"
                @click="canPreview(row) ? handlePreview(row) : handleDownload(row)"
              >
                {{ row.fileName }}
              </el-link>
              <div class="text-[11px] text-gray-400">{{ formatFileSize(row.sizeBytes) }}</div>
            </div>
          </div>
        </template>
      </el-table-column>

      <el-table-column prop="docNo" label="合同/发票号" width="150" show-overflow-tooltip>
        <template #default="{ row }">{{ row.docNo || '-' }}</template>
      </el-table-column>

      <el-table-column label="凭证日期" width="110">
        <template #default="{ row }">{{ row.docDate ? formatDate(row.docDate) : '-' }}</template>
      </el-table-column>

      <el-table-column label="凭证金额" width="120" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatAmount(row.amount) }}</span>
        </template>
      </el-table-column>

      <el-table-column prop="remark" label="备注" min-width="140" show-overflow-tooltip>
        <template #default="{ row }">{{ row.remark || '-' }}</template>
      </el-table-column>

      <el-table-column label="上传人 / 时间" width="165">
        <template #default="{ row }">
          <div class="text-xs text-gray-700">{{ row.uploadedByName || '-' }}</div>
          <div class="text-[11px] text-gray-400 tabular-nums">{{ formatDateTime(row.createdAt) }}</div>
        </template>
      </el-table-column>

      <el-table-column label="操作" width="165" fixed="right">
        <template #default="{ row }">
          <el-button v-if="canPreview(row)" link type="primary" size="small" :icon="View" @click="handlePreview(row)">
            预览
          </el-button>
          <el-button link type="primary" size="small" :icon="Download" @click="handleDownload(row)">
            下载
          </el-button>
          <el-button link type="warning" size="small" :icon="Edit" @click="openEdit(row)">
            编辑
          </el-button>
          <el-button v-if="row.canDelete" link type="danger" size="small" :icon="Delete" @click="handleDelete(row)">
            删除
          </el-button>
        </template>
      </el-table-column>
    </el-table>

    <!-- 上传凭证弹窗 -->
    <el-dialog v-model="uploadDialogVisible" title="上传单据凭证附件" width="520px" append-to-body destroy-on-close>
      <el-form label-width="96px" size="small">
        <el-form-item label="凭证分类" required>
          <el-select v-model="uploadForm.category" class="w-full">
            <el-option v-for="c in UPLOAD_CATEGORIES" :key="c.value" :label="c.label" :value="c.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="选择文件" required>
          <el-upload
            drag
            class="w-full"
            :auto-upload="false"
            :limit="1"
            :accept="ACCEPT_EXTS"
            :on-change="handleFileChange"
            :on-remove="() => (selectedFile = null)"
          >
            <el-icon class="el-icon--upload"><UploadFilled /></el-icon>
            <div class="el-upload__text">拖拽文件到此处，或 <em>点击上传</em></div>
            <template #tip>
              <div class="el-upload__tip">支持 PDF、OFD（数电票）、图片（JPG/PNG/WEBP）、Excel、Word，单文件不超过 20MB</div>
            </template>
          </el-upload>
        </el-form-item>
        <el-form-item :label="docNoLabel">
          <el-input v-model="uploadForm.docNo" placeholder="选填，如合同编号或发票号码" />
        </el-form-item>
        <div class="grid grid-cols-2 gap-3">
          <el-form-item :label="docDateLabel">
            <el-date-picker
              v-model="uploadForm.docDate"
              type="date"
              value-format="YYYY-MM-DD"
              placeholder="选填"
              class="!w-full"
            />
          </el-form-item>
          <el-form-item label="凭证金额">
            <el-input v-model="uploadForm.amount" placeholder="选填（含税额）" />
          </el-form-item>
        </div>
        <el-form-item label="备注">
          <el-input v-model="uploadForm.remark" type="textarea" :rows="2" placeholder="选填" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button size="small" @click="uploadDialogVisible = false">取消</el-button>
        <el-button size="small" type="primary" :loading="uploading" @click="submitUpload">确认上传</el-button>
      </template>
    </el-dialog>

    <!-- 编辑凭证元数据弹窗 -->
    <el-dialog v-model="editDialogVisible" title="编辑凭证信息" width="460px" append-to-body destroy-on-close>
      <el-form label-width="88px" size="small">
        <el-form-item label="凭证分类">
          <el-select v-model="editForm.category" class="w-full">
            <el-option v-for="c in UPLOAD_CATEGORIES" :key="c.value" :label="c.label" :value="c.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="合同/发票号">
          <el-input v-model="editForm.docNo" placeholder="选填" />
        </el-form-item>
        <el-form-item label="凭证日期">
          <el-date-picker
            v-model="editForm.docDate"
            type="date"
            value-format="YYYY-MM-DD"
            placeholder="选填"
            class="!w-full"
          />
        </el-form-item>
        <el-form-item label="凭证金额">
          <el-input v-model="editForm.amount" placeholder="选填" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="editForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button size="small" @click="editDialogVisible = false">取消</el-button>
        <el-button size="small" type="primary" :loading="editing" @click="submitEdit">保存</el-button>
      </template>
    </el-dialog>

    <!-- 图片 / PDF 在线预览弹窗 -->
    <el-dialog v-model="previewVisible" :title="previewTitle" width="80%" top="4vh" append-to-body destroy-on-close>
      <div class="flex justify-center">
        <img v-if="previewKind === 'image'" :src="previewUrl" class="max-h-[76vh] max-w-full object-contain" />
        <iframe v-else :src="previewUrl" class="h-[76vh] w-full border-0" />
      </div>
    </el-dialog>
  </div>
</template>
