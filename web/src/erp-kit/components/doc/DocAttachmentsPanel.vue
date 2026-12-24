<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox, type UploadFile } from 'element-plus'
import {
  CopyDocument,
  Delete,
  Document,
  Download,
  Edit,
  Picture,
  Plus,
  Refresh,
  Ticket,
  Upload,
  UploadFilled,
  View,
} from '@element-plus/icons-vue'
import {
  batchDeleteVouchers,
  createVoucher,
  deleteVoucher,
  listVouchersByBill,
  quickGenerateContract,
  updateVoucher,
  uploadVoucherFile,
  voidVoucher,
  type BillVoucher,
} from '@/modules/bill/api'
import {
  downloadFileBlob,
  fetchFileBlob,
  fetchFileObjectUrl,
  formatFileSize,
  isImageMime,
} from '@/modules/platform/api'
import { hasPerm } from '@/kernel/directives/perm'
import { useFieldPerm } from '../../composables/useFieldPerm'
import { formatDate, formatDateTime } from '../../utils/date'

const { canViewPurPrice, canViewSalPrice } = useFieldPerm()
const canUploadPerm = computed(() => hasPerm(['bill:voucher:edit', 'bill:attachment:upload']))
const canViewAmount = computed(() => {
  if (props.billType.startsWith('pur_')) return canViewPurPrice.value
  if (props.billType.startsWith('sal_')) return canViewSalPrice.value
  return true
})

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
  { value: 'ec_order', label: '电商订单', tagType: 'warning' as const },
  { value: 'receipt_ticket', label: '实体小票', tagType: 'info' as const },
  { value: 'other', label: '其他附件', tagType: 'info' as const },
]

interface VoucherProfile {
  categories: string[]
  defaultCategory: string
  allowContract?: boolean
  allowInvoice?: boolean
}

const CONTRACT_PROFILE: VoucherProfile = {
  categories: ['contract', 'invoice', 'payment_voucher', 'other'],
  defaultCategory: 'contract',
  allowContract: true,
  allowInvoice: true,
}

const SHIPMENT_PROFILE: VoucherProfile = {
  categories: ['delivery_note', 'other'],
  defaultCategory: 'delivery_note',
}

const RECEIVE_PROFILE: VoucherProfile = {
  categories: ['delivery_note', 'ec_order', 'receipt_ticket', 'quality_cert', 'invoice', 'other'],
  defaultCategory: 'delivery_note',
  allowInvoice: true,
}

const WAREHOUSE_IO_PROFILE: VoucherProfile = {
  categories: ['delivery_note', 'quality_cert', 'invoice', 'other'],
  defaultCategory: 'delivery_note',
  allowInvoice: true,
}

const MFG_PROFILE: VoucherProfile = {
  categories: ['quality_cert', 'other'],
  defaultCategory: 'other',
}

const GENERAL_ATTACH_PROFILE: VoucherProfile = {
  categories: ['other'],
  defaultCategory: 'other',
}

const BILL_VOUCHER_PROFILES: Record<string, VoucherProfile> = {
  pur_order: CONTRACT_PROFILE,
  pur_order_change: CONTRACT_PROFILE,
  pur_price_list: CONTRACT_PROFILE,
  pur_price_change: CONTRACT_PROFILE,
  sal_order: CONTRACT_PROFILE,
  sal_order_change: CONTRACT_PROFILE,
  sal_price_list: CONTRACT_PROFILE,
  sal_price_change: CONTRACT_PROFILE,
  sal_quotation: CONTRACT_PROFILE,

  pur_shipment: SHIPMENT_PROFILE,
  sal_shipment: SHIPMENT_PROFILE,

  pur_receive: RECEIVE_PROFILE,
  pur_receipt: WAREHOUSE_IO_PROFILE,
  pur_return: WAREHOUSE_IO_PROFILE,
  sal_outbound: WAREHOUSE_IO_PROFILE,
  sal_return: WAREHOUSE_IO_PROFILE,

  mfg_order: MFG_PROFILE,
  mfg_order_change: MFG_PROFILE,
  mfg_receipt: MFG_PROFILE,
  mfg_pick: GENERAL_ATTACH_PROFILE,
  mfg_return: GENERAL_ATTACH_PROFILE,
  inv_init: GENERAL_ATTACH_PROFILE,
  inv_other_in: GENERAL_ATTACH_PROFILE,
  inv_other_out: GENERAL_ATTACH_PROFILE,
  inv_transfer: GENERAL_ATTACH_PROFILE,
  pur_requisition: GENERAL_ATTACH_PROFILE,
  pur_rfq: GENERAL_ATTACH_PROFILE,
  pur_quote: GENERAL_ATTACH_PROFILE,
}

const voucherProfile = computed<VoucherProfile>(() => BILL_VOUCHER_PROFILES[props.billType] || SHIPMENT_PROFILE)
const allowContract = computed(() => Boolean(voucherProfile.value.allowContract))
const allowInvoice = computed(() => Boolean(voucherProfile.value.allowInvoice))

const uploadCategories = computed(() => {
  const allowed = new Set(voucherProfile.value.categories)
  return CATEGORIES.filter((c) => c.value !== '' && allowed.has(c.value))
})

const editCategories = computed(() => {
  const list = uploadCategories.value
  const cur = editForm.category
  if (!cur || list.some((c) => c.value === cur)) return list
  const extra = CATEGORIES.find((c) => c.value === cur)
  return extra ? [...list, extra] : list
})

const filterCategories = computed(() => {
  if (uploadCategories.value.length <= 1) return []
  return [CATEGORIES[0], ...uploadCategories.value]
})

const ACCEPT_EXTS = '.pdf,.ofd,.jpg,.jpeg,.png,.webp,.xlsx,.xls,.docx,.csv'

const STATUS_META: Record<string, { label: string; tagType: 'warning' | 'success' | 'info' }> = {
  pending_file: { label: '待补传', tagType: 'warning' },
  archived: { label: '已归档', tagType: 'success' },
  voided: { label: '已作废', tagType: 'info' },
}

const loading = ref(false)
const quickGenerating = ref(false)
const batchDeleting = ref(false)
const activeCategory = ref('')
const rows = ref<BillVoucher[]>([])
const selectedRows = ref<BillVoucher[]>([])
const total = ref(0)
const hasDeletableRows = computed(() => rows.value.some((r) => r.canDelete))
const contractCount = ref(0)
const pendingContractCount = ref(0)
const invoiceCount = ref(0)
const invoiceAmountTotal = ref<string | null>(null)
const billLocked = ref(false)
const billLockedReason = ref('')
const canOverride = ref(false)

const canAddNew = computed(() => canUploadPerm.value && (!billLocked.value || canOverride.value))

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

function statusMeta(st: string) {
  return STATUS_META[st] || { label: st || '-', tagType: 'info' as const }
}

function isPdfMime(mime?: string, name?: string) {
  return (mime || '').toLowerCase() === 'application/pdf' || (name || '').toLowerCase().endsWith('.pdf')
}

function canPreview(row: BillVoucher) {
  return Boolean(row.fileId) && (isImageMime(row.mimeType) || isPdfMime(row.mimeType, row.fileName))
}

async function copyText(text: string, label = '已复制') {
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success(`${label}：${text}`)
  } catch {
    ElMessage.info(`编号：${text}`)
  }
}

async function load() {
  if (!props.billType || !props.billId) {
    rows.value = []
    total.value = 0
    return
  }
  loading.value = true
  try {
    const res = await listVouchersByBill({
      billType: props.billType,
      billId: props.billId,
      category: activeCategory.value || undefined,
    })
    rows.value = res.list || []
    selectedRows.value = []
    total.value = res.total || 0
    contractCount.value = res.contractCount || 0
    pendingContractCount.value = res.pendingContractCount || 0
    invoiceCount.value = res.invoiceCount || 0
    billLocked.value = Boolean(res.billLocked)
    billLockedReason.value = res.billLockedReason || ''
    canOverride.value = Boolean(res.canOverride)
    invoiceAmountTotal.value =
      res.invoiceAmountTotal !== undefined && res.invoiceAmountTotal !== null
        ? Number(res.invoiceAmountTotal).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
        : null
    emit('change', total.value)

    for (const item of rows.value) {
      if (item.fileId && isImageMime(item.mimeType) && !thumbUrls.value[item.fileId]) {
        const fid = item.fileId
        fetchFileObjectUrl(fid, item.hasThumb ? 'thumb' : 'content')
          .then((url) => {
            thumbUrls.value = { ...thumbUrls.value, [fid]: url }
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

// ==================== 一键生成合同号 ====================
async function handleQuickGenerateContract() {
  quickGenerating.value = true
  try {
    const created = await quickGenerateContract({
      billType: props.billType,
      billId: props.billId,
      billNo: props.billNo,
    })
    if (created?.docNo) {
      await copyText(created.docNo, '已生成合同编号并复制')
    } else {
      ElMessage.success('合同编号已生成')
    }
    await load()
  } finally {
    quickGenerating.value = false
  }
}

// ==================== 行内一键补传文件 ====================
const quickFileInputRef = ref<HTMLInputElement | null>(null)
const quickUploadingRowId = ref('')
let pendingUploadTarget: BillVoucher | null = null

function triggerQuickUpload(row: BillVoucher) {
  pendingUploadTarget = row
  if (quickFileInputRef.value) {
    quickFileInputRef.value.value = ''
    quickFileInputRef.value.click()
  }
}

async function onQuickFileSelected(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  const target = pendingUploadTarget
  pendingUploadTarget = null
  if (!file || !target) return

  quickUploadingRowId.value = target.id
  try {
    await uploadVoucherFile(target.id, file)
    ElMessage.success('凭证文件已上传并归档')
    await load()
  } finally {
    quickUploadingRowId.value = ''
  }
}

// ==================== 登记 / 上传凭证弹窗 ====================
const uploadDialogVisible = ref(false)
const uploading = ref(false)
const selectedFile = ref<File | null>(null)
const uploadForm = reactive({
  category: 'contract',
  codeMode: 'auto' as 'auto' | 'manual',
  docNo: '',
  docDate: '',
  amount: '',
  remark: '',
})

function openUpload(defaultCategory?: string) {
  selectedFile.value = null
  const cat = defaultCategory || activeCategory.value || voucherProfile.value.defaultCategory
  uploadForm.category = cat
  uploadForm.codeMode = cat === 'contract' ? 'auto' : 'manual'
  uploadForm.docNo = ''
  uploadForm.docDate = ''
  uploadForm.amount = ''
  uploadForm.remark = ''
  uploadDialogVisible.value = true
}

watch(
  () => uploadForm.category,
  (cat) => {
    if (cat !== 'contract') {
      uploadForm.codeMode = 'manual'
    }
  },
)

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
  if (uploadForm.category === 'ec_order') return '电商订单号'
  if (uploadForm.category === 'receipt_ticket') return '小票流水号'
  return '凭证编号'
})

const docDateLabel = computed(() => {
  if (uploadForm.category === 'contract') return '签约日期'
  if (uploadForm.category === 'invoice') return '开票日期'
  if (uploadForm.category === 'payment_voucher') return '付款/收款日期'
  if (uploadForm.category === 'ec_order') return '下单日期'
  if (uploadForm.category === 'receipt_ticket') return '购买日期'
  return '凭证日期'
})

async function submitUpload() {
  const isAutoContract = uploadForm.category === 'contract' && uploadForm.codeMode === 'auto'
  if (!selectedFile.value && !isAutoContract && !uploadForm.docNo.trim()) {
    ElMessage.warning('请上传凭证文件，或填写/自动生成编号后再登记')
    return
  }
  uploading.value = true
  try {
    const res = await createVoucher({
      file: selectedFile.value,
      billType: props.billType,
      billId: props.billId,
      billNo: props.billNo,
      category: uploadForm.category,
      codeMode: isAutoContract ? 'auto' : uploadForm.docNo.trim() ? 'manual' : 'none',
      docNo: isAutoContract ? undefined : uploadForm.docNo.trim() || undefined,
      docDate: uploadForm.docDate || undefined,
      amount: uploadForm.amount.trim() || undefined,
      remark: uploadForm.remark.trim() || undefined,
    })
    if (isAutoContract && res?.docNo) {
      await copyText(res.docNo, selectedFile.value ? '已生成合同号并归档' : '已生成合同号并复制')
    } else {
      ElMessage.success(selectedFile.value ? '凭证上传并归档成功' : '凭证编号已登记（待补传文件）')
    }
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

function openEdit(row: BillVoucher) {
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
    await updateVoucher(editingId.value, {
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

// ==================== 预览 / 下载 / 作废 / 删除 ====================
const previewVisible = ref(false)
const previewTitle = ref('')
const previewUrl = ref('')
const previewKind = ref<'image' | 'pdf'>('image')
const previewRow = ref<BillVoucher | null>(null)

function cleanupPreviewUrl() {
  if (previewUrl.value) {
    URL.revokeObjectURL(previewUrl.value)
    previewUrl.value = ''
  }
}

async function handlePreview(row: BillVoucher) {
  if (!row.fileId) return
  cleanupPreviewUrl()
  previewRow.value = row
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

async function handleDownload(row: BillVoucher) {
  if (!row.fileId) return
  try {
    await downloadFileBlob(row.fileId, row.fileName)
  } catch {
    ElMessage.error('附件下载失败')
  }
}

async function handleVoid(row: BillVoucher) {
  try {
    const { value } = await ElMessageBox.prompt(
      `确认作废「${row.docNo || row.fileName || '该凭证'}」？作废后保留留痕且合同序号不会回收。`,
      '作废凭证/合同',
      {
        inputPlaceholder: '可选填写作废原因',
        confirmButtonText: '确认作废',
        cancelButtonText: '取消',
        type: 'warning',
      },
    )
    await voidVoucher(row.id, value || '')
    ElMessage.success('已作废')
    await load()
  } catch {
    // 取消
  }
}

async function handleDelete(row: BillVoucher) {
  try {
    await ElMessageBox.confirm(`确认删除凭证「${row.docNo || row.fileName || '该记录'}」？删除操作将记入单据日志。`, '确认删除', {
      type: 'warning',
    })
    await deleteVoucher(row.id)
    ElMessage.success('凭证已删除')
    await load()
  } catch {
    // 取消
  }
}

function handleSelectionChange(val: BillVoucher[]) {
  selectedRows.value = val
}

async function handleBatchDelete() {
  if (!selectedRows.value.length) return
  try {
    await ElMessageBox.confirm(
      `确认批量删除已勾选的 ${selectedRows.value.length} 条凭证记录？删除操作将记入单据日志。`,
      '确认批量删除',
      { type: 'warning', confirmButtonText: '确认删除', cancelButtonText: '取消' },
    )
    batchDeleting.value = true
    const res = await batchDeleteVouchers(selectedRows.value.map((r) => r.id))
    ElMessage.success(`已删除 ${res?.deletedCount ?? selectedRows.value.length} 条凭证`)
    selectedRows.value = []
    await load()
  } catch {
    // 取消或接口提示错误
  } finally {
    batchDeleting.value = false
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
    <!-- 隐藏的快捷补传文件选择器 -->
    <input
      ref="quickFileInputRef"
      type="file"
      :accept="ACCEPT_EXTS"
      class="hidden"
      @change="onQuickFileSelected"
    />

    <!-- 单据完结锁定轻提示 -->
    <el-alert
      v-if="billLocked && !canOverride"
      :title="billLockedReason || '当前单据已完结，凭证已锁定为只读（仅可预览与下载）'"
      type="info"
      :closable="false"
      show-icon
    />

    <!-- 顶部统计与快捷操作栏 -->
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex flex-wrap items-center gap-2">
        <el-radio-group v-if="filterCategories.length" v-model="activeCategory" size="small">
          <el-radio-button v-for="c in filterCategories" :key="c.value" :value="c.value">
            {{ c.label }}
          </el-radio-button>
        </el-radio-group>
        <el-tag v-if="allowContract && pendingContractCount > 0" size="small" type="warning" effect="plain">
          待补传合同 {{ pendingContractCount }} 份
        </el-tag>
        <el-tag v-if="allowInvoice && invoiceAmountTotal" size="small" type="success" effect="plain">
          已登发票合计：¥{{ invoiceAmountTotal }}（{{ invoiceCount }} 张）
        </el-tag>
        <el-tag v-else-if="(allowContract && contractCount) || (allowInvoice && invoiceCount)" size="small" type="info" effect="plain">
          <template v-if="allowContract && contractCount">合同 {{ contractCount }} 份</template>
          <template v-if="allowContract && contractCount && allowInvoice && invoiceCount"> · </template>
          <template v-if="allowInvoice && invoiceCount">发票 {{ invoiceCount }} 张</template>
        </el-tag>
      </div>

      <div class="flex items-center gap-2">
        <el-button size="small" :icon="Refresh" @click="load">刷新</el-button>
        <el-button
          v-if="hasDeletableRows"
          size="small"
          type="danger"
          plain
          :icon="Delete"
          :disabled="selectedRows.length === 0"
          :loading="batchDeleting"
          @click="handleBatchDelete"
        >
          批量删除{{ selectedRows.length ? ` (${selectedRows.length})` : '' }}
        </el-button>
        <el-button
          v-if="canAddNew && allowContract"
          size="small"
          type="primary"
          plain
          :icon="Ticket"
          :loading="quickGenerating"
          @click="handleQuickGenerateContract"
        >
          一键生成合同号
        </el-button>
        <el-button v-if="canAddNew" size="small" type="primary" :icon="Plus" @click="openUpload()">
          {{ allowContract || allowInvoice ? '登记 / 上传凭证' : '上传附件' }}
        </el-button>
      </div>
    </div>

    <!-- 凭证表格 -->
    <el-empty
      v-if="!loading && !rows.length"
      :description="
        allowContract
          ? '暂无凭证或合同（可先一键生成合同号用于拟定合同，盖章后再回传扫描件）'
          : '暂无凭证附件'
      "
      :image-size="64"
    >
      <div v-if="canAddNew" class="flex justify-center gap-2">
        <template v-if="allowContract">
          <el-button size="small" type="primary" :loading="quickGenerating" @click="handleQuickGenerateContract">
            一键生成合同号
          </el-button>
          <el-button size="small" type="primary" plain @click="openUpload('contract')">登记/上传合同</el-button>
          <el-button v-if="allowInvoice" size="small" type="success" plain @click="openUpload('invoice')">上传发票</el-button>
        </template>
        <template v-else>
          <el-button size="small" type="primary" plain @click="openUpload()">
            {{ uploadCategories[0]?.value === 'delivery_note' ? '上传物流/送货回单' : '上传附件' }}
          </el-button>
          <el-button v-if="allowInvoice" size="small" type="success" plain @click="openUpload('invoice')">上传发票</el-button>
        </template>
      </div>
    </el-empty>

    <el-table v-else :data="rows" border size="small" class="w-full" @selection-change="handleSelectionChange">
      <el-table-column
        v-if="hasDeletableRows"
        type="selection"
        width="40"
        align="center"
        :selectable="(row: BillVoucher) => Boolean(row.canDelete)"
      />
      <el-table-column label="凭证分类" width="110">
        <template #default="{ row }">
          <el-tag :type="categoryMeta(row.category).tagType" size="small" effect="light">
            {{ categoryMeta(row.category).label }}
          </el-tag>
        </template>
      </el-table-column>

      <el-table-column label="合同/票据编号" min-width="165" show-overflow-tooltip>
        <template #default="{ row }">
          <div v-if="row.docNo" class="flex items-center gap-1">
            <span class="font-mono text-xs font-medium text-slate-800">{{ row.docNo }}</span>
            <el-button
              link
              type="info"
              size="small"
              :icon="CopyDocument"
              title="复制编号"
              @click="copyText(row.docNo, '已复制编号')"
            />
          </div>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>

      <el-table-column label="归档状态" width="90" align="center">
        <template #default="{ row }">
          <el-tag :type="statusMeta(row.status).tagType" size="small" effect="light">
            {{ statusMeta(row.status).label }}
          </el-tag>
        </template>
      </el-table-column>

      <el-table-column label="凭证文件" min-width="200">
        <template #default="{ row }">
          <div v-if="row.fileId" class="flex items-center gap-2">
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
          <div v-else class="flex items-center gap-2 text-xs text-amber-600">
            <span>尚未上传文件</span>
            <el-button
              v-if="row.canUploadFile"
              link
              type="primary"
              size="small"
              :icon="Upload"
              :loading="quickUploadingRowId === row.id"
              @click="triggerQuickUpload(row)"
            >
              上传文件
            </el-button>
          </div>
        </template>
      </el-table-column>

      <el-table-column label="凭证日期" width="105">
        <template #default="{ row }">{{ row.docDate ? formatDate(row.docDate) : '-' }}</template>
      </el-table-column>

      <el-table-column v-if="canViewAmount" label="凭证金额" width="115" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatAmount(row.amount) }}</span>
        </template>
      </el-table-column>

      <el-table-column prop="remark" label="备注" min-width="120" show-overflow-tooltip>
        <template #default="{ row }">{{ row.remark || '-' }}</template>
      </el-table-column>

      <el-table-column label="操作人 / 时间" width="155">
        <template #default="{ row }">
          <div class="text-xs text-gray-700">{{ row.uploadedByName || '-' }}</div>
          <div class="text-[11px] text-gray-400 tabular-nums">{{ formatDateTime(row.createdAt) }}</div>
        </template>
      </el-table-column>

      <el-table-column label="操作" width="210" fixed="right">
        <template #default="{ row }">
          <el-button v-if="canPreview(row)" link type="primary" size="small" :icon="View" @click="handlePreview(row)">
            预览
          </el-button>
          <el-button v-if="row.fileId" link type="primary" size="small" :icon="Download" @click="handleDownload(row)">
            下载
          </el-button>
          <el-button
            v-if="row.canUploadFile"
            link
            type="success"
            size="small"
            :icon="Upload"
            :loading="quickUploadingRowId === row.id"
            @click="triggerQuickUpload(row)"
          >
            {{ row.fileId ? '替换' : '补传' }}
          </el-button>
          <el-button v-if="row.canEdit" link type="warning" size="small" :icon="Edit" @click="openEdit(row)">
            编辑
          </el-button>
          <el-button v-if="row.canVoid && row.status !== 'voided'" link type="info" size="small" @click="handleVoid(row)">
            作废
          </el-button>
          <el-button v-if="row.canDelete" link type="danger" size="small" :icon="Delete" @click="handleDelete(row)">
            删除
          </el-button>
        </template>
      </el-table-column>
    </el-table>

    <!-- 登记 / 上传凭证弹窗 -->
    <el-dialog v-model="uploadDialogVisible" title="登记 / 上传单据凭证" width="540px" append-to-body destroy-on-close>
      <el-form label-width="96px" size="small">
        <el-form-item label="凭证分类" required>
          <el-select v-model="uploadForm.category" class="w-full">
            <el-option v-for="c in uploadCategories" :key="c.value" :label="c.label" :value="c.value" />
          </el-select>
        </el-form-item>

        <el-form-item v-if="uploadForm.category === 'contract'" label="编号方式">
          <el-radio-group v-model="uploadForm.codeMode">
            <el-radio-button value="auto">按规则自动生成（ZCW+日期+序号）</el-radio-button>
            <el-radio-button value="manual">手动输入</el-radio-button>
          </el-radio-group>
        </el-form-item>

        <el-form-item
          v-if="!(uploadForm.category === 'contract' && uploadForm.codeMode === 'auto')"
          :label="docNoLabel"
        >
          <el-input v-model="uploadForm.docNo" placeholder="选填，如对方合同编号或发票号码" />
        </el-form-item>

        <el-form-item label="上传文件">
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
            <div class="el-upload__text">拖拽文件到此处，或 <em>点击上传</em>（选填，可后续补传）</div>
            <template #tip>
              <div class="el-upload__tip">支持 PDF、OFD（数电票）、图片（JPG/PNG/WEBP）、Excel、Word，单文件不超过 20MB</div>
            </template>
          </el-upload>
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
        <el-button size="small" type="primary" :loading="uploading" @click="submitUpload">
          {{ selectedFile ? '确认上传归档' : '确认登记编号' }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 编辑凭证元数据弹窗 -->
    <el-dialog v-model="editDialogVisible" title="编辑凭证信息" width="460px" append-to-body destroy-on-close>
      <el-form label-width="88px" size="small">
        <el-form-item label="凭证分类">
          <el-select v-model="editForm.category" class="w-full">
            <el-option v-for="c in editCategories" :key="c.value" :label="c.label" :value="c.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="合同/票据号">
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
    <el-dialog v-model="previewVisible" :title="previewTitle" width="80%" top="4vh" append-to-body destroy-on-close @closed="cleanupPreviewUrl">
      <div class="flex justify-center">
        <img v-if="previewKind === 'image'" :src="previewUrl" class="max-h-[76vh] max-w-full object-contain" />
        <iframe v-else :src="previewUrl" class="h-[76vh] w-full border-0" />
      </div>
      <template #footer>
        <el-button
          v-if="previewRow?.fileId"
          type="primary"
          size="small"
          :icon="Download"
          @click="previewRow && handleDownload(previewRow)"
        >
          下载原文件
        </el-button>
        <el-button size="small" @click="previewVisible = false">关闭</el-button>
      </template>
    </el-dialog>
  </div>
</template>
