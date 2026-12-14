<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import {
  calcDocPricing,
  DocColumnSelector,
  DocFormDrawer,
  DocTraceDrawer,
  useColumnConfig,
  useFieldPerm,
  type DocBadgeItem,
  type DocTabItem,
  type DocTotalItem,
} from '@/erp-kit'
import {
  listItems,
  listSuppliers,
  listWarehouses,
  pickDefaultWarehouse,
  unwrapList,
  type MdmItem,
  type MdmSupplier,
  type MdmWarehouse,
} from '@/modules/mdm/api'
import {
  auditReceipt,
  createReceipt,
  deleteReceipt,
  DOC_STATUS_OPTIONS,
  EXEC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getReceipt,
  listReceipts,
  metaOf,
  pushReceiptToReturn,
  todayStr,
  unauditReceipt,
  updateReceipt,
  type PurReceipt,
} from '../../api'

const route = useRoute()
const { canViewPurPrice, canViewInvCost } = useFieldPerm()

const suppliers = ref<MdmSupplier[]>([])
const warehouses = ref<MdmWarehouse[]>([])
const items = ref<MdmItem[]>([])

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } = useTable<PurReceipt>(
  listReceipts,
  {
    billNo: '',
    supplierId: '',
    warehouseId: '',
    docStatus: '',
  },
)

async function loadRefs() {
  const [supRes, whRes, itemRes] = await Promise.all([
    listSuppliers({ page: 1, pageSize: 500 }),
    listWarehouses(),
    listItems({ page: 1, pageSize: 500 }),
  ])
  suppliers.value = unwrapList<MdmSupplier>(supRes)
  warehouses.value = unwrapList<MdmWarehouse>(whRes)
  items.value = unwrapList<MdmItem>(itemRes)
}

onMounted(() => {
  const qBillNo = typeof route.query.billNo === 'string' ? route.query.billNo : ''
  if (qBillNo) query.billNo = qBillNo
  loadRefs()
  refresh()
})

// ==================== 明细列筛选配置 ====================

const {
  columns: lineColumns,
  presets: linePresets,
  visibleKeys: lineVisibleKeys,
  activePresetKey: lineActivePreset,
  isVisible: isColVisible,
  applyPreset: applyLinePreset,
  resetColumns: resetLineColumns,
} = useColumnConfig(
  'pur_receipt_lines',
  [
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'qty', label: '实收数量', group: '核心字段', locked: true },
    { key: 'batchNo', label: '批次号', group: '仓储与追溯', defaultVisible: true },
    { key: 'expiryDate', label: '有效期至', group: '仓储与追溯', defaultVisible: true },
    { key: 'serialText', label: '序列号', group: '仓储与追溯', defaultVisible: false },
    { key: 'price', label: '未税单价', group: '价税成本', defaultVisible: true },
    { key: 'priceWithTax', label: '含税单价', group: '价税成本', defaultVisible: true },
    { key: 'taxRate', label: '税率(%)', group: '价税成本', defaultVisible: true },
    { key: 'amount', label: '未税金额', group: '价税成本', defaultVisible: true },
    { key: 'taxAmount', label: '税额', group: '价税成本', defaultVisible: false },
    { key: 'amountWithTax', label: '含税金额', group: '价税成本', defaultVisible: true },
    { key: 'invUnitCost', label: '入库成本单价', group: '价税成本', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'warehouse', label: '仓储批次', keys: ['item', 'qty', 'batchNo', 'expiryDate', 'serialText', 'remark'] },
    {
      key: 'finance',
      label: '价税成本',
      keys: ['item', 'qty', 'price', 'priceWithTax', 'taxRate', 'amount', 'taxAmount', 'amountWithTax', 'invUnitCost'],
    },
  ],
)

// ==================== 6 段式抽屉状态 ====================

interface ReceiptFormLine {
  poId?: string | null
  poItemId?: string | null
  itemId: string
  unitId: string
  qty: string
  batchNo: string
  prodDate: string
  expiryDate: string
  serialText: string
  price: string
  taxRate: string
  priceWithTax: string
  remark: string
}

const drawerVisible = ref(false)
const drawerLoading = ref(false)
const drawerMode = ref<'create' | 'edit' | 'view'>('create')
const saving = ref(false)
const editingId = ref('')
const currentDoc = ref<PurReceipt | null>(null)

const form = reactive({
  billDate: todayStr(),
  supplierId: '',
  warehouseId: '',
  orderId: '',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  remark: '',
  items: [] as ReceiptFormLine[],
})

const headerTabs: DocTabItem[] = [{ name: 'finance', label: '计价口径与备注' }]

const docBadges = computed<DocBadgeItem[]>(() => {
  const arr: DocBadgeItem[] = []
  if (currentDoc.value?.onTimeDelivery === true) {
    arr.push({ label: '准时交货', type: 'success' })
  } else if (currentDoc.value?.onTimeDelivery === false) {
    arr.push({ label: '逾期交货', type: 'danger' })
  }
  return arr
})

const execStatusMeta = computed(() => {
  if (!currentDoc.value) return { label: '', tagType: 'info' as const }
  const m = metaOf(EXEC_STATUS_OPTIONS, currentDoc.value.execStatus)
  return { label: `退料：${m.label}`, tagType: m.tagType || ('info' as const) }
})

function emptyLine(): ReceiptFormLine {
  return {
    itemId: '',
    unitId: '',
    qty: '1',
    batchNo: '',
    prodDate: '',
    expiryDate: '',
    serialText: '',
    price: '0',
    taxRate: '13',
    priceWithTax: '0',
    remark: '',
  }
}

function openCreate() {
  drawerMode.value = 'create'
  editingId.value = ''
  currentDoc.value = null
  Object.assign(form, {
    billDate: todayStr(),
    supplierId: '',
    warehouseId: pickDefaultWarehouse(warehouses.value)?.id || '',
    orderId: '',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    remark: '',
    items: [emptyLine()],
  })
  drawerVisible.value = true
}

async function openDetail(row: PurReceipt, mode: 'edit' | 'view') {
  drawerMode.value = mode
  editingId.value = row.id
  drawerVisible.value = true
  drawerLoading.value = true
  try {
    const detail = await getReceipt(row.id)
    currentDoc.value = detail
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      supplierId: detail.supplierId,
      warehouseId: detail.warehouseId,
      orderId: detail.orderId || '',
      currencyCode: detail.currencyCode || 'CNY',
      exchangeRate: String(detail.exchangeRate || '1'),
      taxIncluded: detail.taxIncluded,
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        poId: it.poId,
        poItemId: it.poItemId,
        itemId: it.itemId,
        unitId: it.unitId || '',
        qty: String(it.qty || '1'),
        batchNo: it.batchNo || '',
        prodDate: it.prodDate ? formatDate(it.prodDate) : '',
        expiryDate: it.expiryDate ? formatDate(it.expiryDate) : '',
        serialText: (it.serialNos || []).join(','),
        price: String(it.price ?? '0'),
        taxRate: String(it.taxRate ?? '13'),
        priceWithTax: String(it.priceWithTax ?? '0'),
        remark: it.remark || '',
      })),
    })
    if (!form.items.length) form.items.push(emptyLine())
  } finally {
    drawerLoading.value = false
  }
}

async function reloadCurrentIfOpen(id: string) {
  if (drawerVisible.value && currentDoc.value?.id === id) {
    await openDetail(currentDoc.value, 'view')
  }
}

function onItemChange(line: ReceiptFormLine) {
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.unitId = info.baseUnitId || ''
}

const localPricing = computed(() => {
  try {
    return calcDocPricing({
      taxIncluded: form.taxIncluded,
      exchangeRate: form.exchangeRate || '1',
      lines: form.items.map((l) => ({
        qty: l.qty || '0',
        price: l.price || '0',
        priceWithTax: l.priceWithTax || '0',
        taxRate: l.taxRate || '0',
        discountRate: '0',
      })),
    })
  } catch {
    return null
  }
})

const totalQty = computed(() => form.items.reduce((acc, l) => acc + (Number(l.qty) || 0), 0))

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '实收总量', value: formatQty(totalQty.value) },
  ]
  if (canViewPurPrice.value && localPricing.value) {
    arr.push(
      { label: '未税金额', value: `¥${formatMoney(localPricing.value.amount)}` },
      { label: '税额', value: `¥${formatMoney(localPricing.value.taxAmount)}`, muted: true },
      { label: '价税合计', value: `¥${formatMoney(localPricing.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
})

async function handleSave() {
  if (!form.supplierId || !form.warehouseId) {
    ElMessage.warning('请选择供应商与收货仓库')
    return
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效入库明细')
    return
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      supplierId: form.supplierId,
      warehouseId: form.warehouseId,
      orderId: form.orderId || null,
      currencyCode: form.currencyCode,
      exchangeRate: form.exchangeRate || '1',
      taxIncluded: form.taxIncluded,
      remark: form.remark,
      items: validLines.map((l) => ({
        poId: l.poId || null,
        poItemId: l.poItemId || null,
        itemId: l.itemId,
        unitId: l.unitId || undefined,
        qty: l.qty,
        batchNo: l.batchNo,
        prodDate: l.prodDate ? `${l.prodDate}T00:00:00Z` : null,
        expiryDate: l.expiryDate ? `${l.expiryDate}T00:00:00Z` : null,
        serialNos: l.serialText
          ? l.serialText
              .split(',')
              .map((s) => s.trim())
              .filter(Boolean)
          : undefined,
        price: l.price || '0',
        taxRate: l.taxRate || '0',
        priceWithTax: l.priceWithTax || '0',
        remark: l.remark,
      })),
    }
    if (drawerMode.value === 'create') {
      await createReceipt(payload)
      ElMessage.success('采购入库单创建成功')
    } else {
      await updateReceipt(editingId.value, payload)
      ElMessage.success('采购入库单已更新')
    }
    drawerVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: PurReceipt) {
  await ElMessageBox.confirm(`确认审核采购入库单「${row.billNo}」？审核将立即过账增加库存并反写采购订单。`, '审核过账确认')
  await auditReceipt(row.id)
  ElMessage.success('审核过账成功')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleUnaudit(row: PurReceipt) {
  await ElMessageBox.confirm(`确认反审核采购入库单「${row.billNo}」？将自动红字冲销库存流水。`, '反审核确认', { type: 'warning' })
  await unauditReceipt(row.id)
  ElMessage.success('已反审核冲销')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleDelete(row: PurReceipt) {
  await ElMessageBox.confirm(`确认删除采购入库单草稿「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteReceipt(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentDoc.value?.id === row.id) {
    drawerVisible.value = false
  }
  refresh()
}

// ==================== 下推采购退料单 ====================

const retDialogVisible = ref(false)
const retSourceRow = ref<PurReceipt | null>(null)
const retForm = reactive({
  billDate: todayStr(),
  returnReason: '',
  isQualityIssue: false,
})
const pushingRet = ref(false)

function openPushReturn(row: PurReceipt) {
  retSourceRow.value = row
  retForm.billDate = todayStr()
  retForm.returnReason = ''
  retForm.isQualityIssue = false
  retDialogVisible.value = true
}

async function confirmPushReturn() {
  if (!retSourceRow.value) return
  pushingRet.value = true
  try {
    const prt = await pushReceiptToReturn(retSourceRow.value.id, {
      billDate: `${retForm.billDate}T00:00:00Z`,
      returnReason: retForm.returnReason,
      isQualityIssue: retForm.isQualityIssue,
    })
    ElMessage.success(`已生成采购退料单草稿：${prt.billNo}`)
    retDialogVisible.value = false
    refresh()
    await reloadCurrentIfOpen(retSourceRow.value.id)
  } finally {
    pushingRet.value = false
  }
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurReceipt) {
  traceBillId.value = row.id
  traceVisible.value = true
}
</script>

<template>
  <div class="space-y-4 p-4">
    <el-card shadow="never">
      <el-form :inline="true" :model="query" class="flex flex-wrap items-center gap-y-2">
        <el-form-item label="入库单号">
          <el-input v-model="query.billNo" placeholder="GRN..." clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="供应商">
          <el-select v-model="query.supplierId" placeholder="全部" clearable filterable style="width: 180px">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="仓库">
          <el-select v-model="query.warehouseId" placeholder="全部" clearable filterable style="width: 150px">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.docStatus" placeholder="全部" clearable style="width: 120px">
            <el-option v-for="o in DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
        </el-form-item>
        <div class="ml-auto">
          <el-button v-perm="'pur:receipt:add'" type="primary" @click="openCreate">新建采购入库</el-button>
        </div>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <el-table v-loading="loading" :data="rows" border stripe>
        <el-table-column prop="billNo" label="入库单号" width="170" fixed="left">
          <template #default="{ row }">
            <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
          </template>
        </el-table-column>
        <el-table-column label="入库日期" width="110">
          <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
        </el-table-column>
        <el-table-column prop="supplierName" label="供应商" min-width="160" show-overflow-tooltip />
        <el-table-column prop="warehouseName" label="收货仓库" width="130" />
        <el-table-column label="实收总量" width="100" align="right">
          <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="含税总额(本位币)" width="140" align="right">
          <template #default="{ row }">¥{{ formatMoney(row.baseAmountWithTax) }}</template>
        </el-table-column>
        <el-table-column label="准时交货" width="95" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.onTimeDelivery === true" type="success" size="small">准时</el-tag>
            <el-tag v-else-if="row.onTimeDelivery === false" type="danger" size="small">逾期</el-tag>
            <span v-else class="text-gray-400">-</span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="95" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="退料状态" width="95" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(EXEC_STATUS_OPTIONS, row.execStatus).tagType" size="small">
              {{ metaOf(EXEC_STATUS_OPTIONS, row.execStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="280" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row, 'view')">详情</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'pur:receipt:edit'" link type="primary" @click="openDetail(row, 'edit')">编辑</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'pur:receipt:audit'" link type="success" @click="handleAudit(row)">审核过账</el-button>
            <el-button v-if="row.docStatus === 'approved'" v-perm="'pur:receipt:push'" link type="primary" @click="openPushReturn(row)">下推退料</el-button>
            <el-button v-if="row.docStatus === 'approved' && row.execStatus === 'none'" v-perm="'pur:receipt:unaudit'" link type="warning" @click="handleUnaudit(row)">反审核</el-button>
            <el-button link type="primary" @click="openTrace(row)">追溯</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'pur:receipt:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="mt-4 flex justify-end">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          layout="total, sizes, prev, pager, next"
          @change="refresh"
        />
      </div>
    </el-card>

    <!-- 6 段式采购入库单表单抽屉 -->
    <DocFormDrawer
      v-model="drawerVisible"
      title="采购入库单"
      :mode="drawerMode"
      :loading="drawerLoading"
      bill-type="pur_receipt"
      :bill-id="currentDoc?.id || ''"
      :bill-no="currentDoc?.billNo || ''"
      :doc-status="currentDoc?.docStatus || ''"
      :exec-label="currentDoc ? execStatusMeta.label : ''"
      :exec-tag-type="execStatusMeta.tagType"
      :badges="docBadges"
      :header-tabs="headerTabs"
      detail-tab-label="入库明细"
      :totals="totalBarItems"
      :audit-doc="currentDoc"
      size="90%"
    >
      <template #toolbar>
        <template v-if="drawerMode !== 'view'">
          <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        </template>
        <template v-else-if="currentDoc">
          <el-button
            v-if="currentDoc.docStatus === 'draft'"
            v-perm="'pur:receipt:edit'"
            size="small"
            type="primary"
            plain
            @click="drawerMode = 'edit'"
          >
            编辑
          </el-button>
          <el-button
            v-if="currentDoc.docStatus === 'draft'"
            v-perm="'pur:receipt:audit'"
            size="small"
            type="success"
            @click="handleAudit(currentDoc)"
          >
            审核过账
          </el-button>
          <el-button
            v-if="currentDoc.docStatus === 'approved'"
            v-perm="'pur:receipt:push'"
            size="small"
            type="primary"
            @click="openPushReturn(currentDoc)"
          >
            下推退料
          </el-button>
          <el-button
            v-if="currentDoc.docStatus === 'approved' && currentDoc.execStatus === 'none'"
            v-perm="'pur:receipt:unaudit'"
            size="small"
            type="warning"
            plain
            @click="handleUnaudit(currentDoc)"
          >
            反审核
          </el-button>
          <el-button
            v-if="currentDoc.docStatus === 'draft'"
            v-perm="'pur:receipt:remove'"
            size="small"
            type="danger"
            plain
            @click="handleDelete(currentDoc)"
          >
            删除
          </el-button>
        </template>
      </template>

      <template #header>
        <el-form :model="form" label-width="86px" size="small" :disabled="drawerMode === 'view'">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-3">
            <el-form-item label="供应商" required>
              <el-select v-model="form.supplierId" filterable style="width: 100%">
                <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="收货仓库" required>
              <el-select v-model="form.warehouseId" filterable style="width: 100%">
                <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="入库日期">
              <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
          </div>
        </el-form>
      </template>

      <template #header-tab-finance>
        <el-form :model="form" label-width="86px" size="small" :disabled="drawerMode === 'view'">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
            <el-form-item label="计价口径">
              <el-switch v-model="form.taxIncluded" active-text="含税" inactive-text="未税" />
            </el-form-item>
            <el-form-item label="币种 / 汇率">
              <span class="text-xs text-gray-600">{{ form.currencyCode }} · {{ form.exchangeRate }}</span>
            </el-form-item>
            <el-form-item label="整单备注" class="md:col-span-2">
              <el-input v-model="form.remark" />
            </el-form-item>
          </div>
        </el-form>
      </template>

      <template #detail-toolbar>
        <div class="flex items-center gap-2">
          <el-button
            v-if="drawerMode !== 'view'"
            size="small"
            type="primary"
            plain
            @click="form.items.push(emptyLine())"
          >
            + 添加明细行
          </el-button>
          <span class="text-xs text-gray-500">支持批次 / 效期 / 序列号管理</span>
        </div>
        <DocColumnSelector
          v-model="lineVisibleKeys"
          :columns="lineColumns"
          :presets="linePresets"
          :active-preset="lineActivePreset"
          @apply-preset="applyLinePreset"
          @reset="resetLineColumns"
        />
      </template>

      <el-table :data="form.items" border stripe size="small">
        <el-table-column type="index" label="#" width="45" align="center" />
        <el-table-column label="物料" min-width="190">
          <template #default="{ row }">
            <el-select v-model="row.itemId" filterable :disabled="drawerMode === 'view'" style="width: 100%" @change="onItemChange(row)">
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="实收数量" width="95" align="right">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.qty" size="small" />
            <span v-else class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('batchNo')" label="批次号" width="120">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.batchNo" size="small" placeholder="可选" />
            <span v-else>{{ row.batchNo || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('expiryDate')" label="有效期至" width="135">
          <template #default="{ row }">
            <el-date-picker
              v-if="drawerMode !== 'view'"
              v-model="row.expiryDate"
              type="date"
              value-format="YYYY-MM-DD"
              size="small"
              style="width: 100%"
            />
            <span v-else class="tabular-nums">{{ row.expiryDate || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('serialText')" label="序列号" width="140">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.serialText" size="small" placeholder="SN1,SN2" />
            <span v-else>{{ row.serialText || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isColVisible('price')" label="未税单价" width="110" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!form.taxIncluded && drawerMode !== 'view'" v-model="row.price" size="small" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isColVisible('priceWithTax')" label="含税单价" width="110" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="form.taxIncluded && drawerMode !== 'view'" v-model="row.priceWithTax" size="small" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="75" align="right">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.taxRate" size="small" />
            <span v-else class="tabular-nums">{{ row.taxRate }}%</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isColVisible('amount')" label="未税金额" width="105" align="right">
          <template #default="{ $index }"><span class="tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amount) }}</span></template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isColVisible('taxAmount')" label="税额" width="90" align="right">
          <template #default="{ $index }"><span class="tabular-nums text-gray-500">{{ formatMoney(localPricing?.lines[$index]?.taxAmount) }}</span></template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isColVisible('amountWithTax')" label="含税金额" width="105" align="right">
          <template #default="{ $index }"><span class="font-medium tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amountWithTax) }}</span></template>
        </el-table-column>
        <el-table-column v-if="drawerMode === 'view' && canViewInvCost && isColVisible('invUnitCost')" label="入库成本单价" width="110" align="right">
          <template #default="{ $index }">{{ formatPrice(currentDoc?.items?.[$index]?.invUnitCost) }}</template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="110">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.remark" size="small" />
            <span v-else>{{ row.remark || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="drawerMode !== 'view'" label="" width="55" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #totals-note>
        注：库存入账成本默认按未税金额核算（可在「业务参数 → pur.tax.deductible」调整）
      </template>
    </DocFormDrawer>

    <!-- 下推采购退料单弹窗 -->
    <el-dialog v-model="retDialogVisible" title="下推生成采购退料单" width="460px">
      <el-form label-width="95px">
        <el-form-item label="源采购入库单">
          <el-input :model-value="retSourceRow?.billNo" disabled />
        </el-form-item>
        <el-form-item label="退料日期">
          <el-date-picker v-model="retForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </el-form-item>
        <el-form-item label="质量问题退货">
          <el-switch v-model="retForm.isQualityIssue" active-text="是" inactive-text="否" />
        </el-form-item>
        <el-form-item label="退料原因">
          <el-input v-model="retForm.returnReason" placeholder="如：来料质检不合格" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="retDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="pushingRet" @click="confirmPushReturn">生成退料单草稿</el-button>
      </template>
    </el-dialog>

    <DocTraceDrawer v-model="traceVisible" bill-type="pur_receipt" :bill-id="traceBillId" />
  </div>
</template>
