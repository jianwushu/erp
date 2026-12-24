<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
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
import { ListPageLayout, useColumnConfig } from '@/erp-kit'
import { formatDate, formatDateTime } from '@/erp-kit/date'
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
} from '../api'
import {
  downloadFileBlob,
  fetchFileBlob,
  fetchFileObjectUrl,
  formatFileSize,
  isImageMime,
} from '@/modules/platform/api'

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

const CATEGORIES = [
  { value: 'contract', label: '合同协议', tagType: 'primary' as const },
  { value: 'invoice', label: '发票凭证', tagType: 'success' as const },
  { value: 'delivery_note', label: '送货/物流回单', tagType: 'warning' as const },
  { value: 'payment_voucher', label: '收付款回单', tagType: 'info' as const },
  { value: 'quality_cert', label: '质检报告', tagType: 'primary' as const },
  { value: 'ec_order', label: '电商订单', tagType: 'warning' as const },
  { value: 'receipt_ticket', label: '实体小票', tagType: 'info' as const },
  { value: 'other', label: '其他附件', tagType: 'info' as const },
]

const STATUS_META: Record<string, { label: string; tagType: 'warning' | 'success' | 'info' }> = {
  pending_file: { label: '待补传', tagType: 'warning' },
  archived: { label: '已归档', tagType: 'success' },
  voided: { label: '已作废', tagType: 'info' },
}

const ACCEPT_EXTS = '.pdf,.ofd,.jpg,.jpeg,.png,.webp,.xlsx,.xls,.docx,.csv'

const loading = ref(false)
const rows = ref<BillVoucher[]>([])
const total = ref(0)
const pendingTotalCount = ref(0)
const pendingContractCount = ref(0)
const billTypes = ref<BillTypeMeta[]>([])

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
  { key: 'category', label: '分类', locked: true },
  { key: 'docNo', label: '合同/票据编号', locked: true },
  { key: 'status', label: '归档状态' },
  { key: 'file', label: '凭证文件' },
  { key: 'refs', label: '关联单据' },
  { key: 'docDate', label: '凭证日期' },
  { key: 'amount', label: '凭证金额' },
  { key: 'remark', label: '备注' },
  { key: 'uploadedBy', label: '操作人 / 时间' },
])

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

function formatAmount(val?: string | number | null) {
  if (val === undefined || val === null || val === '') return '-'
  const num = Number(val)
  if (!Number.isFinite(num)) return String(val)
  return num.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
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

function goToBill(refItem: BillVoucherRef) {
  const path = BILL_TYPE_ROUTE_MAP[refItem.billType]
  if (!path) {
    ElMessage.info(`暂不支持直接跳转到 ${refItem.billTypeName}`)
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
    ElMessage.success('文件已上传并归档')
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
    ElMessage.warning('请上传凭证文件，或填写/自动生成编号后再登记')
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
      await copyText(res.docNo, selectedFile.value ? '已生成合同号并归档' : '已生成合同号并复制')
    } else {
      ElMessage.success(selectedFile.value ? '凭证已上传归档' : '凭证已登记（待补传）')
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
    ElMessage.success('已保存')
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
  activeVoucher.value = row
  refForm.billType = 'pur_order'
  refForm.billId = ''
  refForm.billNo = ''
  refDialogVisible.value = true
}

async function submitAddRef() {
  if (!activeVoucher.value) return
  if (!refForm.billId.trim()) {
    ElMessage.warning('请填写要关联的单据 ID')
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
    ElMessage.success('已关联单据')
    await load()
  } finally {
    refSaving.value = false
  }
}

async function handleRemoveRef(refItem: BillVoucherRef) {
  if (!activeVoucher.value) return
  try {
    await ElMessageBox.confirm(`确认解除与单据「${refItem.billNo || refItem.billId}」的关联？`, '解除关联', {
      type: 'warning',
    })
    await removeVoucherRef(activeVoucher.value.id, refItem.id)
    activeVoucher.value.refs = activeVoucher.value.refs.filter((r) => r.id !== refItem.id)
    ElMessage.success('已解除关联')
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
    ElMessage.error('预览加载失败，请尝试下载查看')
  }
}

async function handleDownload(row: BillVoucher) {
  if (!row.fileId) return
  try {
    await downloadFileBlob(row.fileId, row.fileName)
  } catch {
    ElMessage.error('下载失败')
  }
}

async function handleVoid(row: BillVoucher) {
  try {
    const { value } = await ElMessageBox.prompt(
      `确认作废「${row.docNo || row.fileName || '该记录'}」？作废后保留留痕，合同序号不会回收。`,
      '作废票据/合同',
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
    await ElMessageBox.confirm(`确认删除「${row.docNo || row.fileName || '该记录'}」？删除操作将记入单据日志。`, '确认删除', {
      type: 'warning',
    })
    await deleteVoucher(row.id)
    ElMessage.success('已删除')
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
      `确认批量删除已勾选的 ${selectedRows.value.length} 条票据/合同记录？删除后将同步解绑关联单据并记入操作日志。`,
      '确认批量删除',
      { type: 'warning', confirmButtonText: '确认删除', cancelButtonText: '取消' },
    )
    batchDeleting.value = true
    const res = await batchDeleteVouchers(selectedRows.value.map((r) => r.id))
    ElMessage.success(`已删除 ${res?.deletedCount ?? selectedRows.value.length} 条记录`)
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

onMounted(async () => {
  listBillTypes()
    .then((res) => {
      billTypes.value = res || []
    })
    .catch(() => {})
  await load()
})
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
            <el-radio-button value="all">全部</el-radio-button>
            <el-radio-button value="contract">合同协议</el-radio-button>
            <el-radio-button value="pending_file">
              待补传文件
              <el-badge v-if="pendingTotalCount > 0" :value="pendingTotalCount" class="ml-1" type="warning" />
            </el-radio-button>
            <el-radio-button value="invoice">发票凭证</el-radio-button>
            <el-radio-button value="delivery_note">送货/物流回单</el-radio-button>
          </el-radio-group>

          <div v-if="pendingContractCount > 0" class="text-xs text-amber-600">
            当前有 <strong>{{ pendingContractCount }}</strong> 份合同已编号待回传扫描件
          </div>
        </div>

        <el-form :inline="true" @submit.prevent="handleSearch">
          <el-form-item label="关键词">
            <el-input
              v-model="query.keyword"
              placeholder="合同/票据号、单据号、文件名"
              clearable
              style="width: 240px"
              @clear="handleSearch"
            />
          </el-form-item>
          <el-form-item label="单据类型">
            <el-select v-model="query.billType" placeholder="全部单据" clearable style="width: 150px">
              <el-option v-for="bt in billTypes" :key="bt.Code" :label="bt.Name" :value="bt.Code" />
            </el-select>
          </el-form-item>
          <el-form-item label="状态">
            <el-select v-model="query.status" placeholder="全部状态" clearable style="width: 120px">
              <el-option label="待补传" value="pending_file" />
              <el-option label="已归档" value="archived" />
              <el-option label="已作废" value="voided" />
            </el-select>
          </el-form-item>
          <el-form-item label="日期">
            <el-date-picker
              v-model="dateRange"
              type="daterange"
              value-format="YYYY-MM-DD"
              start-placeholder="开始日期"
              end-placeholder="结束日期"
              style="width: 230px"
            />
          </el-form-item>
          <el-form-item>
            <el-button type="primary" :icon="Search" native-type="submit">查询</el-button>
            <el-button :icon="Refresh" @click="handleReset">重置</el-button>
          </el-form-item>
        </el-form>
      </div>
    </template>

    <template #toolbar>
      <div class="flex items-center gap-2">
        <el-button v-if="canVoucherEdit" type="primary" :icon="Plus" @click="openCreate">登记 / 上传凭证</el-button>
        <el-button
          v-if="hasDeletableRows"
          type="danger"
          plain
          :icon="Delete"
          :disabled="selectedRows.length === 0"
          :loading="batchDeleting"
          @click="handleBatchDelete"
        >
          批量删除{{ selectedRows.length ? ` (${selectedRows.length})` : '' }}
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
      <el-table-column label="分类" width="115">
        <template #default="{ row }">
          <el-tag :type="categoryMeta(row.category).tagType" size="small" effect="light">
            {{ categoryMeta(row.category).label }}
          </el-tag>
        </template>
      </el-table-column>

      <el-table-column label="合同/票据编号" min-width="170" show-overflow-tooltip>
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

      <el-table-column v-if="isVisible('status')" label="归档状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="statusMeta(row.status).tagType" size="small" effect="light">
            {{ statusMeta(row.status).label }}
          </el-tag>
        </template>
      </el-table-column>

      <el-table-column v-if="isVisible('file')" label="凭证文件" min-width="210">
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
            <span>待补传</span>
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

      <el-table-column v-if="isVisible('refs')" label="关联单据" min-width="200">
        <template #default="{ row }">
          <div v-if="row.refs?.length" class="flex flex-wrap gap-1">
            <el-tag
              v-for="r in row.refs"
              :key="r.id"
              size="small"
              :type="r.billLocked ? 'info' : 'primary'"
              effect="plain"
              class="cursor-pointer"
              :title="`${r.billTypeName} ${r.billNo || r.billId}${r.billLocked ? '（已完结锁定）' : ''}`"
              @click="goToBill(r)"
            >
              {{ r.billNo || r.billTypeName }}
            </el-tag>
          </div>
          <span v-else class="text-xs text-gray-400">未关联单据</span>
        </template>
      </el-table-column>

      <el-table-column v-if="isVisible('docDate')" label="凭证日期" width="110">
        <template #default="{ row }">{{ row.docDate ? formatDate(row.docDate) : '-' }}</template>
      </el-table-column>

      <el-table-column v-if="isVisible('amount')" label="凭证金额" width="120" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatAmount(row.amount) }}</span>
        </template>
      </el-table-column>

      <el-table-column v-if="isVisible('remark')" prop="remark" label="备注" min-width="140" show-overflow-tooltip>
        <template #default="{ row }">{{ row.remark || '-' }}</template>
      </el-table-column>

      <el-table-column v-if="isVisible('uploadedBy')" label="操作人 / 时间" width="160">
        <template #default="{ row }">
          <div class="text-xs text-gray-700">{{ row.uploadedByName || '-' }}</div>
          <div class="text-[11px] text-gray-400 tabular-nums">{{ formatDateTime(row.createdAt) }}</div>
        </template>
      </el-table-column>

      <el-table-column label="操作" width="245" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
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
            <el-button
              v-if="canVoucherEdit && row.status !== 'voided'"
              link
              type="primary"
              size="small"
              :icon="Link"
              @click="openRefDialog(row)"
            >
              关联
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
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <!-- 登记 / 上传凭证弹窗 -->
      <el-dialog v-model="createDialogVisible" title="登记 / 上传票据或合同" width="540px" destroy-on-close>
        <el-form label-width="96px" size="small">
          <el-form-item label="凭证分类" required>
            <el-select v-model="createForm.category" class="w-full">
              <el-option v-for="c in CATEGORIES" :key="c.value" :label="c.label" :value="c.value" />
            </el-select>
          </el-form-item>
          <el-form-item v-if="createForm.category === 'contract'" label="编号方式">
            <el-radio-group v-model="createForm.codeMode">
              <el-radio-button value="auto">按规则自动生成</el-radio-button>
              <el-radio-button value="manual">手动输入</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <el-form-item
            v-if="!(createForm.category === 'contract' && createForm.codeMode === 'auto')"
            label="合同/票据号"
          >
            <el-input v-model="createForm.docNo" placeholder="选填，如合同编号或发票号码" />
          </el-form-item>
          <el-form-item label="上传文件">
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
              <div class="el-upload__text">拖拽文件到此处，或 <em>点击上传</em>（选填，可后续补传）</div>
            </el-upload>
          </el-form-item>
          <div class="grid grid-cols-2 gap-3">
            <el-form-item label="凭证日期">
              <el-date-picker
                v-model="createForm.docDate"
                type="date"
                value-format="YYYY-MM-DD"
                placeholder="选填"
                class="!w-full"
              />
            </el-form-item>
            <el-form-item label="凭证金额">
              <el-input v-model="createForm.amount" placeholder="选填" />
            </el-form-item>
          </div>
          <el-form-item label="备注">
            <el-input v-model="createForm.remark" type="textarea" :rows="2" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button size="small" @click="createDialogVisible = false">取消</el-button>
          <el-button size="small" type="primary" :loading="creating" @click="submitCreate">确认</el-button>
        </template>
      </el-dialog>

      <!-- 编辑弹窗 -->
      <el-dialog v-model="editDialogVisible" title="编辑票据/合同信息" width="460px" destroy-on-close>
        <el-form label-width="88px" size="small">
          <el-form-item label="凭证分类">
            <el-select v-model="editForm.category" class="w-full">
              <el-option v-for="c in CATEGORIES" :key="c.value" :label="c.label" :value="c.value" />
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

      <!-- 关联单据管理弹窗（一证多单） -->
      <el-dialog v-model="refDialogVisible" title="管理关联单据" width="540px" destroy-on-close>
        <div v-if="activeVoucher" class="space-y-4">
          <div class="rounded bg-slate-50 p-2.5 text-xs text-slate-600">
            当前凭证：<strong>{{ activeVoucher.docNo || activeVoucher.fileName || activeVoucher.id }}</strong>
          </div>

          <div>
            <div class="mb-2 text-xs font-medium text-slate-700">已关联单据（{{ activeVoucher.refs?.length || 0 }}）</div>
            <el-empty v-if="!activeVoucher.refs?.length" description="暂未关联任何业务单据" :image-size="48" />
            <div v-else class="space-y-1.5">
              <div
                v-for="r in activeVoucher.refs"
                :key="r.id"
                class="flex items-center justify-between rounded border border-slate-200 px-3 py-1.5 text-xs"
              >
                <div class="flex items-center gap-2">
                  <el-tag size="small" effect="plain">{{ r.billTypeName }}</el-tag>
                  <el-link type="primary" @click="goToBill(r)">{{ r.billNo || r.billId }}</el-link>
                  <el-tag v-if="r.billLocked" size="small" type="info">已完结锁定</el-tag>
                </div>
                <el-button
                  v-if="!r.billLocked"
                  link
                  type="danger"
                  size="small"
                  @click="handleRemoveRef(r)"
                >
                  解绑
                </el-button>
              </div>
            </div>
          </div>

          <el-divider class="!my-3" />

          <el-form label-width="80px" size="small">
            <div class="mb-2 text-xs font-medium text-slate-700">新增关联单据</div>
            <el-form-item label="单据类型" required>
              <el-select v-model="refForm.billType" class="w-full">
                <el-option v-for="bt in billTypes" :key="bt.Code" :label="bt.Name" :value="bt.Code" />
              </el-select>
            </el-form-item>
            <el-form-item label="单据 ID" required>
              <el-input v-model="refForm.billId" placeholder="输入单据 UUID" />
            </el-form-item>
            <el-form-item label="单据编号">
              <el-input v-model="refForm.billNo" placeholder="选填，留空时系统自动补全" />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :loading="refSaving" @click="submitAddRef">添加关联</el-button>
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
            下载原文件
          </el-button>
          <el-button size="small" @click="previewVisible = false">关闭</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
