<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox, type UploadFile } from 'element-plus'
import {
  CopyDocument,
  Delete,
  Document,
  Download,
  Edit,
  Link,
  Picture,
  Plus,
  Refresh,
  Search,
  Upload,
  UploadFilled,
  View,
} from '@element-plus/icons-vue'
import { formatDate, formatDateTime, ListPageLayout, sortNumeric, useColumnConfig } from '@/erp-kit'
import { currentLocale } from '@/kernel/i18n'
import { hasPerm } from '@/kernel/directives/perm'
import {
  addVoucherRef,
  batchDeleteVouchers,
  createVoucher,
  deleteVoucher,
  listBillTypes,
  listVouchers,
  removeVoucherRef,
  updateVoucher,
  uploadVoucherFile,
  voidVoucher,
  type BillTypeMeta,
  type BillVoucher,
  type BillVoucherRef,
} from '@/modules/erp/bill/api'
import {
  downloadFileBlob,
  fetchFileBlob,
  fetchFileObjectUrl,
  formatFileSize,
  isImageMime,
} from '@/modules/platform/api'

const { t } = useI18n()
const router = useRouter()
// 外部凭证管理台账采用独立的台账级管理权限（高于单据内 bill:attachment:upload）
const canVoucherEdit = computed(() => hasPerm('bill:voucher:edit'))
const canVoucherDelete = computed(() => hasPerm(['bill:voucher:delete', 'bill:attachment:delete']))
const selectedRows = ref<BillVoucher[]>([])
const batchDeleting = ref(false)
const hasDeletableRows = computed(() => canVoucherDelete.value || rows.value.some((r) => r.canDelete))

const BILL_TYPE_ROUTE_MAP: Record<string, string> = {
  pur_requisition: '/pur/requisition',
  pur_order: '/pur/order',
  pur_order_change: '/pur/order-change',
  pur_receive: '/pur/receive',
  pur_receipt: '/pur/receipt',
  pur_return: '/pur/return',
  sal_quotation: '/sal/quotation',
  sal_order: '/sal/order',
  sal_order_change: '/sal/order-change',
  sal_outbound: '/sal/outbound',
  sal_return: '/sal/return',
  mfg_order: '/mfg/order',
  mfg_order_change: '/mfg/order-change',
  mfg_pick: '/mfg/pick',
  mfg_return: '/mfg/return',
  mfg_receipt: '/mfg/receipt',
}

const CATEGORIES = computed(() => [
  { value: 'contract', label: t('bill.voucher.catContract'), tagType: 'primary' as const },
  { value: 'invoice', label: t('bill.voucher.catInvoice'), tagType: 'success' as const },
  { value: 'delivery_note', label: t('bill.voucher.catDeliveryNote'), tagType: 'warning' as const },
  { value: 'payment_voucher', label: t('bill.voucher.catPaymentVoucher'), tagType: 'info' as const },
  { value: 'quality_cert', label: t('bill.voucher.catQualityCert'), tagType: 'primary' as const },
  { value: 'ec_order', label: t('bill.voucher.catEcOrder'), tagType: 'warning' as const },
  { value: 'receipt_ticket', label: t('bill.voucher.catReceiptTicket'), tagType: 'info' as const },
  { value: 'other', label: t('bill.voucher.catOther'), tagType: 'info' as const },
])

const STATUS_META = computed<Record<string, { label: string; tagType: 'warning' | 'success' | 'info' }>>(() => ({
  pending_file: { label: t('bill.voucher.statusPendingFile'), tagType: 'warning' },
  archived: { label: t('bill.voucher.statusArchived'), tagType: 'success' },
  voided: { label: t('bill.voucher.statusVoided'), tagType: 'info' },
}))

const ACCEPT_EXTS = '.pdf,.ofd,.jpg,.jpeg,.png,.webp,.xlsx,.xls,.docx,.csv'

const loading = ref(false)
const rows = ref<BillVoucher[]>([])
const total = ref(0)
const pendingTotalCount = ref(0)
const pendingContractCount = ref(0)
const billTypes = ref<BillTypeMeta[]>([])
const billTypesLoaded = ref(false)
const billTypesLoading = ref(false)

async function ensureBillTypesLoaded() {
  if (billTypesLoaded.value || billTypesLoading.value) return
  billTypesLoading.value = true
  try {
    billTypes.value = (await listBillTypes()) || []
    billTypesLoaded.value = true
  } catch {
    // 忽略下拉加载失败，下次展开时可重试
  } finally {
    billTypesLoading.value = false
  }
}

const quickTab = ref<'all' | 'contract' | 'pending_file' | 'invoice' | 'delivery_note'>('all')
const dateRange = ref<[string, string] | null>(null)
const query = reactive({
  category: '',
  status: '',
  billType: '',
  keyword: '',
  page: 1,
  pageSize: 20,
})

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('bill.voucher.list', [
  { key: 'category', get label() { return t('bill.voucher.colCategory') }, locked: true },
  { key: 'docNo', get label() { return t('bill.voucher.colDocNo') }, locked: true },
  { key: 'status', get label() { return t('bill.voucher.colStatus') } },
  { key: 'file', get label() { return t('bill.voucher.colFile') } },
  { key: 'refs', get label() { return t('bill.voucher.colRefs') } },
  { key: 'docDate', get label() { return t('bill.voucher.colDocDate') } },
  { key: 'amount', get label() { return t('bill.voucher.colAmount') } },
  { key: 'remark', get label() { return t('bill.common.remark') } },
  { key: 'uploadedBy', get label() { return t('bill.voucher.colUploadedBy') } },
])

function categoryMeta(cat: string) {
  return CATEGORIES.value.find((c) => c.value === cat) || { value: cat, label: t('bill.voucher.catOther'), tagType: 'info' as const }
}

function statusMeta(st: string) {
  return STATUS_META.value[st] || { label: st || '-', tagType: 'info' as const }
}

function isPdfMime(mime?: string, name?: string) {
  return (mime || '').toLowerCase() === 'application/pdf' || (name || '').toLowerCase().endsWith('.pdf')
}

function canPreview(row: BillVoucher) {
  return Boolean(row.fileId) && (isImageMime(row.mimeType) || isPdfMime(row.mimeType, row.fileName))
}

function formatAmount(val?: string | number | null) {
  if (val === undefined || val === null || val === '') return '-'
  const num = Number(val)
  if (!Number.isFinite(num)) return String(val)
  return num.toLocaleString(currentLocale.value, { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

async function copyText(text: string, label = t('bill.voucher.copied')) {
  if (!text) return
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text)
    } else {
      const ta = document.createElement('textarea')
      ta.value = text
      ta.setAttribute('readonly', '')
      ta.style.position = 'fixed'
      ta.style.top = '-9999px'
      ta.style.left = '-9999px'
      ta.style.opacity = '0'
      document.body.appendChild(ta)
      ta.focus()
      ta.select()
      ta.setSelectionRange(0, text.length)
      const ok = document.execCommand('copy')
      document.body.removeChild(ta)
      if (!ok) throw new Error('execCommand copy failed')
    }
    ElMessage.success(t('bill.voucher.copySuccess', { label, text }))
  } catch {
    ElMessage.info(t('bill.voucher.copyFallback', { text }))
  }
}

function goToBill(refItem: BillVoucherRef) {
  const path = BILL_TYPE_ROUTE_MAP[refItem.billType]
  if (!path) {
    ElMessage.info(t('bill.voucher.unsupportedJump', { billTypeName: refItem.billTypeName }))
    return
  }
  router.push({ path, query: refItem.billNo ? { billNo: refItem.billNo } : undefined })
}

function handleQuickTabChange(tab: string | number | boolean | undefined) {
  const val = String(tab || 'all') as typeof quickTab.value
  quickTab.value = val
  if (val === 'all') {
    query.category = ''
    query.status = ''
  } else if (val === 'pending_file') {
    query.category = ''
    query.status = 'pending_file'
  } else {
    query.category = val
    query.status = ''
  }
  query.page = 1
  load()
}

async function load() {
  loading.value = true
  try {
    const res = await listVouchers({
      category: query.category || undefined,
      status: query.status || undefined,
      billType: query.billType || undefined,
      keyword: query.keyword.trim() || undefined,
      dateFrom: dateRange.value?.[0] || undefined,
      dateTo: dateRange.value?.[1] || undefined,
      page: query.page,
      pageSize: query.pageSize,
    })
    rows.value = res.list || []
    selectedRows.value = []
    total.value = res.total || 0
    pendingTotalCount.value = res.pendingTotalCount || 0
    pendingContractCount.value = res.pendingContractCount || 0
  } finally {
    loading.value = false
  }
}

function handleSearch() {
  query.page = 1
  load()
}

function handleReset() {
  quickTab.value = 'all'
  query.category = ''
  query.status = ''
  query.billType = ''
  query.keyword = ''
  dateRange.value = null
  query.page = 1
  load()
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
    ElMessage.success(t('bill.voucher.fileUploadedArchived'))
    await load()
  } finally {
    quickUploadingRowId.value = ''
  }
}

// ==================== 新建 / 登记凭证弹窗 ====================
const createDialogVisible = ref(false)
const creating = ref(false)
const selectedFile = ref<File | null>(null)
const createForm = reactive({
  category: 'contract',
  codeMode: 'auto' as 'auto' | 'manual',
  docNo: '',
  docDate: '',
  amount: '',
  remark: '',
})

function openCreate() {
  selectedFile.value = null
  createForm.category = 'contract'
  createForm.codeMode = 'auto'
  createForm.docNo = ''
  createForm.docDate = ''
  createForm.amount = ''
  createForm.remark = ''
  createDialogVisible.value = true
}

function handleCreateFileChange(uploadFile: UploadFile) {
  if (uploadFile.raw) {
    selectedFile.value = uploadFile.raw
  }
}

async function submitCreate() {
  const isAutoContract = createForm.category === 'contract' && createForm.codeMode === 'auto'
  if (!selectedFile.value && !isAutoContract && !createForm.docNo.trim()) {
    ElMessage.warning(t('bill.voucher.msgFileOrDocNoRequired'))
    return
  }
  creating.value = true
  try {
    const res = await createVoucher({
      file: selectedFile.value,
      category: createForm.category,
      codeMode: isAutoContract ? 'auto' : createForm.docNo.trim() ? 'manual' : 'none',
      docNo: isAutoContract ? undefined : createForm.docNo.trim() || undefined,
      docDate: createForm.docDate || undefined,
      amount: createForm.amount.trim() || undefined,
      remark: createForm.remark.trim() || undefined,
    })
    if (isAutoContract && res?.docNo) {
      await copyText(
        res.docNo,
        selectedFile.value ? t('bill.voucher.msgAutoContractArchived') : t('bill.voucher.msgAutoContractCopied'),
      )
    } else {
      ElMessage.success(selectedFile.value ? t('bill.voucher.msgUploadedArchived') : t('bill.voucher.msgRegisteredPending'))
    }
    createDialogVisible.value = false
    await load()
  } finally {
    creating.value = false
  }
}

// ==================== 编辑弹窗 ====================
const editDialogVisible = ref(false)
const editing = ref(false)
const editingId = ref('')
const editForm = reactive({
  category: 'contract',
  docNo: '',
  docDate: '',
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
    ElMessage.success(t('bill.common.saved'))
    editDialogVisible.value = false
    await load()
  } finally {
    editing.value = false
  }
}

// ==================== 管理关联单据弹窗（一证多单） ====================
const refDialogVisible = ref(false)
const refSaving = ref(false)
const activeVoucher = ref<BillVoucher | null>(null)
const refForm = reactive({
  billType: 'pur_order',
  billId: '',
  billNo: '',
})

function openRefDialog(row: BillVoucher) {
  ensureBillTypesLoaded()
  activeVoucher.value = row
  refForm.billType = 'pur_order'
  refForm.billId = ''
  refForm.billNo = ''
  refDialogVisible.value = true
}

async function submitAddRef() {
  if (!activeVoucher.value) return
  if (!refForm.billId.trim()) {
    ElMessage.warning(t('bill.voucher.msgBillIdRequired'))
    return
  }
  refSaving.value = true
  try {
    const updated = await addVoucherRef(activeVoucher.value.id, {
      billType: refForm.billType,
      billId: refForm.billId.trim(),
      billNo: refForm.billNo.trim() || undefined,
    })
    activeVoucher.value = updated
    refForm.billId = ''
    refForm.billNo = ''
    ElMessage.success(t('bill.voucher.msgRefAdded'))
    await load()
  } finally {
    refSaving.value = false
  }
}

async function handleRemoveRef(refItem: BillVoucherRef) {
  if (!activeVoucher.value) return
  try {
    await ElMessageBox.confirm(
      t('bill.voucher.msgRemoveRefConfirm', { billNo: refItem.billNo || refItem.billId }),
      t('bill.voucher.msgRemoveRefTitle'),
      {
        type: 'warning',
      },
    )
    await removeVoucherRef(activeVoucher.value.id, refItem.id)
    activeVoucher.value.refs = activeVoucher.value.refs.filter((r) => r.id !== refItem.id)
    ElMessage.success(t('bill.voucher.msgRefRemoved'))
    await load()
  } catch {
    // 取消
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
    ElMessage.error(t('bill.voucher.msgPreviewFailed'))
  }
}

async function handleDownload(row: BillVoucher) {
  if (!row.fileId) return
  try {
    await downloadFileBlob(row.fileId, row.fileName)
  } catch {
    ElMessage.error(t('bill.voucher.msgDownloadFailed'))
  }
}

async function handleVoid(row: BillVoucher) {
  try {
    const { value } = await ElMessageBox.prompt(
      t('bill.voucher.msgVoidConfirm', { name: row.docNo || row.fileName || t('bill.voucher.defaultRecordName') }),
      t('bill.voucher.msgVoidTitle'),
      {
        inputPlaceholder: t('bill.voucher.voidReasonPlaceholder'),
        confirmButtonText: t('bill.voucher.voidConfirmBtn'),
        cancelButtonText: t('bill.common.cancel'),
        type: 'warning',
      },
    )
    await voidVoucher(row.id, value || '')
    ElMessage.success(t('bill.common.voided'))
    await load()
  } catch {
    // 取消
  }
}

async function handleDelete(row: BillVoucher) {
  try {
    await ElMessageBox.confirm(
      t('bill.voucher.msgDeleteConfirm', { name: row.docNo || row.fileName || t('bill.voucher.defaultRecordName') }),
      t('bill.voucher.msgDeleteTitle'),
      {
        type: 'warning',
      },
    )
    await deleteVoucher(row.id)
    ElMessage.success(t('bill.common.deleted'))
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
      t('bill.voucher.msgBatchDeleteConfirm', { count: selectedRows.value.length }),
      t('bill.voucher.msgBatchDeleteTitle'),
      {
        type: 'warning',
        confirmButtonText: t('bill.voucher.batchDeleteConfirmBtn'),
        cancelButtonText: t('bill.common.cancel'),
      },
    )
    batchDeleting.value = true
    const res = await batchDeleteVouchers(selectedRows.value.map((r) => r.id))
    ElMessage.success(t('bill.voucher.msgBatchDeleted', { count: res?.deletedCount ?? selectedRows.value.length }))
    selectedRows.value = []
    await load()
  } catch {
    // 取消或接口提示错误
  } finally {
    batchDeleting.value = false
  }
}

onBeforeUnmount(() => {
  if (previewUrl.value) {
    URL.revokeObjectURL(previewUrl.value)
  }
})

onMounted(load)
</script>

<template>
  <ListPageLayout
    :loading="loading"
    :columns="columns"
    v-model:visible-keys="visibleKeys"
    :total="total"
    v-model:page="query.page"
    v-model:page-size="query.pageSize"
    @reset-columns="resetColumns"
    @refresh="load"
    @page-change="load"
  >
    <template #search>
      <div class="space-y-2">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <el-radio-group :model-value="quickTab" size="small" @change="handleQuickTabChange">
            <el-radio-button value="all">{{ t('bill.common.all') }}</el-radio-button>
            <el-radio-button value="contract">{{ t('bill.voucher.catContract') }}</el-radio-button>
            <el-radio-button value="pending_file">
              {{ t('bill.voucher.tabPendingFile') }}
              <el-badge v-if="pendingTotalCount > 0" :value="pendingTotalCount" class="ml-1" type="warning" />
            </el-radio-button>
            <el-radio-button value="invoice">{{ t('bill.voucher.catInvoice') }}</el-radio-button>
            <el-radio-button value="delivery_note">{{ t('bill.voucher.catDeliveryNote') }}</el-radio-button>
          </el-radio-group>

          <div v-if="pendingContractCount > 0" class="text-xs text-amber-600">
            {{ t('bill.voucher.pendingContractHint', { count: pendingContractCount }) }}
          </div>
        </div>

        <el-form :inline="true" @submit.prevent="handleSearch">
          <el-form-item :label="t('bill.common.keyword')">
            <el-input
              v-model="query.keyword"
              :placeholder="t('bill.voucher.keywordPlaceholder')"
              clearable
              style="width: 240px"
              @clear="handleSearch"
            />
          </el-form-item>
          <el-form-item :label="t('bill.voucher.billType')">
            <el-select
              v-model="query.billType"
              :placeholder="t('bill.voucher.allBills')"
              clearable
              :loading="billTypesLoading"
              style="width: 150px"
              @visible-change="(v: boolean) => v && ensureBillTypesLoaded()"
            >
              <el-option v-for="bt in billTypes" :key="bt.Code" :label="bt.Name" :value="bt.Code" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('bill.common.status')">
            <el-select v-model="query.status" :placeholder="t('bill.voucher.allStatus')" clearable style="width: 120px">
              <el-option :label="t('bill.voucher.statusPendingFile')" value="pending_file" />
              <el-option :label="t('bill.voucher.statusArchived')" value="archived" />
              <el-option :label="t('bill.voucher.statusVoided')" value="voided" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('bill.voucher.date')">
            <el-date-picker
              v-model="dateRange"
              type="daterange"
              value-format="YYYY-MM-DD"
              :start-placeholder="t('bill.voucher.startDate')"
              :end-placeholder="t('bill.voucher.endDate')"
              style="width: 230px"
            />
          </el-form-item>
          <el-form-item>
            <el-button type="primary" :icon="Search" native-type="submit">{{ t('bill.common.search') }}</el-button>
            <el-button :icon="Refresh" @click="handleReset">{{ t('bill.common.reset') }}</el-button>
          </el-form-item>
        </el-form>
      </div>
    </template>

    <template #toolbar>
      <div class="flex items-center gap-2">
        <el-button v-if="canVoucherEdit" type="primary" :icon="Plus" @click="openCreate">{{ t('bill.voucher.createBtn') }}</el-button>
        <el-button
          v-if="hasDeletableRows"
          type="danger"
          plain
          :icon="Delete"
          :disabled="selectedRows.length === 0"
          :loading="batchDeleting"
          @click="handleBatchDelete"
        >
          {{ t('bill.voucher.batchDelete') }}{{ selectedRows.length ? ` (${selectedRows.length})` : '' }}
        </el-button>
      </div>
    </template>

    <input
      ref="quickFileInputRef"
      type="file"
      :accept="ACCEPT_EXTS"
      class="hidden"
      @change="onQuickFileSelected"
    />

    <el-table v-loading="loading" :data="rows" border stripe height="100%" @selection-change="handleSelectionChange">
      <el-table-column
        v-if="hasDeletableRows"
        type="selection"
        width="44"
        align="center"
        :selectable="(row: BillVoucher) => Boolean(row.canDelete)"
      />
      <el-table-column prop="category" :label="t('bill.voucher.colCategory')" width="115" sortable>
        <template #default="{ row }">
          <el-tag :type="categoryMeta(row.category).tagType" size="small" effect="light">
            {{ categoryMeta(row.category).label }}
          </el-tag>
        </template>
      </el-table-column>

      <el-table-column prop="docNo" :label="t('bill.voucher.colDocNo')" min-width="170" sortable show-overflow-tooltip>
        <template #default="{ row }">
          <div v-if="row.docNo" class="flex items-center gap-1">
            <span class="font-mono text-xs font-medium text-slate-800">{{ row.docNo }}</span>
            <el-button
              link
              type="info"
              size="small"
              :icon="CopyDocument"
              :title="t('bill.voucher.copyDocNo')"
              @click="copyText(row.docNo, t('bill.voucher.copiedDocNo'))"
            />
          </div>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>

      <el-table-column v-if="isVisible('status')" prop="status" :label="t('bill.voucher.colStatus')" width="95" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="statusMeta(row.status).tagType" size="small" effect="light">
            {{ statusMeta(row.status).label }}
          </el-tag>
        </template>
      </el-table-column>

      <el-table-column v-if="isVisible('file')" prop="fileName" :label="t('bill.voucher.colFile')" min-width="210" sortable>
        <template #default="{ row }">
          <div v-if="row.fileId" class="flex items-center gap-2">
            <el-icon class="shrink-0 text-base text-slate-400">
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
            <span>{{ t('bill.voucher.statusPendingFile') }}</span>
            <el-button
              v-if="row.canUploadFile"
              link
              type="primary"
              size="small"
              :icon="Upload"
              :loading="quickUploadingRowId === row.id"
              @click="triggerQuickUpload(row)"
            >
              {{ t('bill.voucher.uploadFile') }}
            </el-button>
          </div>
        </template>
      </el-table-column>

      <el-table-column v-if="isVisible('refs')" :label="t('bill.voucher.colRefs')" min-width="200">
        <template #default="{ row }">
          <div v-if="row.refs?.length" class="flex flex-wrap gap-1">
            <el-tag
              v-for="r in row.refs"
              :key="r.id"
              size="small"
              :type="r.billLocked ? 'info' : 'primary'"
              effect="plain"
              class="cursor-pointer"
              :title="`${r.billTypeName} ${r.billNo || r.billId}${r.billLocked ? t('bill.voucher.billLockedSuffix') : ''}`"
              @click="goToBill(r)"
            >
              {{ r.billNo || r.billTypeName }}
            </el-tag>
          </div>
          <span v-else class="text-xs text-gray-400">{{ t('bill.voucher.unlinked') }}</span>
        </template>
      </el-table-column>

      <el-table-column v-if="isVisible('docDate')" prop="docDate" :label="t('bill.voucher.colDocDate')" width="110" sortable>
        <template #default="{ row }">{{ row.docDate ? formatDate(row.docDate) : '-' }}</template>
      </el-table-column>

      <el-table-column v-if="isVisible('amount')" prop="amount" :label="t('bill.voucher.colAmount')" width="120" align="right" sortable :sort-method="sortNumeric('amount')">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatAmount(row.amount) }}</span>
        </template>
      </el-table-column>

      <el-table-column v-if="isVisible('remark')" prop="remark" :label="t('bill.common.remark')" min-width="140" show-overflow-tooltip>
        <template #default="{ row }">{{ row.remark || '-' }}</template>
      </el-table-column>

      <el-table-column v-if="isVisible('uploadedBy')" prop="uploadedByName" :label="t('bill.voucher.colUploadedBy')" width="160" sortable>
        <template #default="{ row }">
          <div class="text-xs text-gray-700">{{ row.uploadedByName || '-' }}</div>
          <div class="text-[11px] text-gray-400 tabular-nums">{{ formatDateTime(row.createdAt) }}</div>
        </template>
      </el-table-column>

      <el-table-column :label="t('bill.common.actions')" width="245" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-if="canPreview(row)" link type="primary" size="small" :icon="View" @click="handlePreview(row)">
              {{ t('bill.voucher.preview') }}
            </el-button>
            <el-button v-if="row.fileId" link type="primary" size="small" :icon="Download" @click="handleDownload(row)">
              {{ t('bill.voucher.download') }}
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
              {{ row.fileId ? t('bill.voucher.replaceFile') : t('bill.voucher.supplementFile') }}
            </el-button>
            <el-button
              v-if="canVoucherEdit && row.status !== 'voided'"
              link
              type="primary"
              size="small"
              :icon="Link"
              @click="openRefDialog(row)"
            >
              {{ t('bill.voucher.linkRef') }}
            </el-button>
            <el-button v-if="row.canEdit" link type="warning" size="small" :icon="Edit" @click="openEdit(row)">
              {{ t('bill.common.edit') }}
            </el-button>
            <el-button v-if="row.canVoid && row.status !== 'voided'" link type="info" size="small" @click="handleVoid(row)">
              {{ t('bill.voucher.voidAction') }}
            </el-button>
            <el-button v-if="row.canDelete" link type="danger" size="small" :icon="Delete" @click="handleDelete(row)">
              {{ t('bill.common.delete') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <!-- 登记 / 上传凭证弹窗 -->
      <el-dialog v-model="createDialogVisible" :title="t('bill.voucher.createDialogTitle')" width="540px" destroy-on-close>
        <el-form label-width="96px" size="small">
          <el-form-item :label="t('bill.voucher.voucherCategory')" required>
            <el-select v-model="createForm.category" class="w-full">
              <el-option v-for="c in CATEGORIES" :key="c.value" :label="c.label" :value="c.value" />
            </el-select>
          </el-form-item>
          <el-form-item v-if="createForm.category === 'contract'" :label="t('bill.voucher.codeMode')">
            <el-radio-group v-model="createForm.codeMode">
              <el-radio-button value="auto">{{ t('bill.voucher.codeModeAuto') }}</el-radio-button>
              <el-radio-button value="manual">{{ t('bill.voucher.codeModeManual') }}</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <el-form-item
            v-if="!(createForm.category === 'contract' && createForm.codeMode === 'auto')"
            :label="t('bill.voucher.docNoLabel')"
          >
            <el-input v-model="createForm.docNo" :placeholder="t('bill.voucher.docNoPlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('bill.voucher.uploadFile')">
            <el-upload
              drag
              class="w-full"
              :auto-upload="false"
              :limit="1"
              :accept="ACCEPT_EXTS"
              :on-change="handleCreateFileChange"
              :on-remove="() => (selectedFile = null)"
            >
              <el-icon class="el-icon--upload"><UploadFilled /></el-icon>
              <div class="el-upload__text">
                {{ t('bill.voucher.uploadDragPrefix') }}<em>{{ t('bill.voucher.uploadDragClick') }}</em>{{ t('bill.voucher.uploadDragSuffix') }}
              </div>
            </el-upload>
          </el-form-item>
          <div class="grid grid-cols-2 gap-3">
            <el-form-item :label="t('bill.voucher.colDocDate')">
              <el-date-picker
                v-model="createForm.docDate"
                type="date"
                value-format="YYYY-MM-DD"
                :placeholder="t('bill.common.optional')"
                class="!w-full"
              />
            </el-form-item>
            <el-form-item :label="t('bill.voucher.colAmount')">
              <el-input v-model="createForm.amount" :placeholder="t('bill.common.optional')" />
            </el-form-item>
          </div>
          <el-form-item :label="t('bill.common.remark')">
            <el-input v-model="createForm.remark" type="textarea" :rows="2" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button size="small" @click="createDialogVisible = false">{{ t('bill.common.cancel') }}</el-button>
          <el-button size="small" type="primary" :loading="creating" @click="submitCreate">{{ t('bill.common.confirm') }}</el-button>
        </template>
      </el-dialog>

      <!-- 编辑弹窗 -->
      <el-dialog v-model="editDialogVisible" :title="t('bill.voucher.editDialogTitle')" width="460px" destroy-on-close>
        <el-form label-width="88px" size="small">
          <el-form-item :label="t('bill.voucher.voucherCategory')">
            <el-select v-model="editForm.category" class="w-full">
              <el-option v-for="c in CATEGORIES" :key="c.value" :label="c.label" :value="c.value" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('bill.voucher.docNoLabel')">
            <el-input v-model="editForm.docNo" :placeholder="t('bill.common.optional')" />
          </el-form-item>
          <el-form-item :label="t('bill.voucher.colDocDate')">
            <el-date-picker
              v-model="editForm.docDate"
              type="date"
              value-format="YYYY-MM-DD"
              :placeholder="t('bill.common.optional')"
              class="!w-full"
            />
          </el-form-item>
          <el-form-item :label="t('bill.voucher.colAmount')">
            <el-input v-model="editForm.amount" :placeholder="t('bill.common.optional')" />
          </el-form-item>
          <el-form-item :label="t('bill.common.remark')">
            <el-input v-model="editForm.remark" type="textarea" :rows="2" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button size="small" @click="editDialogVisible = false">{{ t('bill.common.cancel') }}</el-button>
          <el-button size="small" type="primary" :loading="editing" @click="submitEdit">{{ t('bill.common.save') }}</el-button>
        </template>
      </el-dialog>

      <!-- 关联单据管理弹窗（一证多单） -->
      <el-dialog v-model="refDialogVisible" :title="t('bill.voucher.refDialogTitle')" width="540px" destroy-on-close>
        <div v-if="activeVoucher" class="space-y-4">
          <div class="rounded bg-slate-50 p-2.5 text-xs text-slate-600">
            {{ t('bill.voucher.currentVoucher') }}<strong>{{ activeVoucher.docNo || activeVoucher.fileName || activeVoucher.id }}</strong>
          </div>

          <div>
            <div class="mb-2 text-xs font-medium text-slate-700">{{ t('bill.voucher.linkedBillsTitle', { count: activeVoucher.refs?.length || 0 }) }}</div>
            <el-empty v-if="!activeVoucher.refs?.length" :description="t('bill.voucher.noLinkedBills')" :image-size="48" />
            <div v-else class="space-y-1.5">
              <div
                v-for="r in activeVoucher.refs"
                :key="r.id"
                class="flex items-center justify-between rounded border border-slate-200 px-3 py-1.5 text-xs"
              >
                <div class="flex items-center gap-2">
                  <el-tag size="small" effect="plain">{{ r.billTypeName }}</el-tag>
                  <el-link type="primary" @click="goToBill(r)">{{ r.billNo || r.billId }}</el-link>
                  <el-tag v-if="r.billLocked" size="small" type="info">{{ t('bill.voucher.billLockedTag') }}</el-tag>
                </div>
                <el-button
                  v-if="!r.billLocked"
                  link
                  type="danger"
                  size="small"
                  @click="handleRemoveRef(r)"
                >
                  {{ t('bill.voucher.unlink') }}
                </el-button>
              </div>
            </div>
          </div>

          <el-divider class="!my-3" />

          <el-form label-width="80px" size="small">
            <div class="mb-2 text-xs font-medium text-slate-700">{{ t('bill.voucher.addRefTitle') }}</div>
            <el-form-item :label="t('bill.voucher.billType')" required>
              <el-select v-model="refForm.billType" class="w-full">
                <el-option v-for="bt in billTypes" :key="bt.Code" :label="bt.Name" :value="bt.Code" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('bill.voucher.billIdLabel')" required>
              <el-input v-model="refForm.billId" :placeholder="t('bill.voucher.billIdPlaceholder')" />
            </el-form-item>
            <el-form-item :label="t('bill.voucher.billNoLabel')">
              <el-input v-model="refForm.billNo" :placeholder="t('bill.voucher.billNoPlaceholder')" />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :loading="refSaving" @click="submitAddRef">{{ t('bill.voucher.addRefBtn') }}</el-button>
            </el-form-item>
          </el-form>
        </div>
      </el-dialog>

      <!-- 在线预览弹窗 -->
      <el-dialog v-model="previewVisible" :title="previewTitle" width="80%" top="4vh" destroy-on-close @closed="cleanupPreviewUrl">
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
            {{ t('bill.voucher.downloadOriginal') }}
          </el-button>
          <el-button size="small" @click="previewVisible = false">{{ t('bill.common.close') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
