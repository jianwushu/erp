<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { DocTraceDrawer, useFieldPerm } from '@/erp-kit'
import {
  listItems,
  listSuppliers,
  listWarehouses,
  unwrapList,
  type MdmItem,
  type MdmSupplier,
  type MdmWarehouse,
} from '@/modules/mdm/api'
import {
  auditReturn,
  createReturn,
  deleteReturn,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatQty,
  getReturn,
  listReturns,
  metaOf,
  todayStr,
  unauditReturn,
  updateReturn,
  type PurReturn,
} from '../../api'

const { canViewPurPrice } = useFieldPerm()

const suppliers = ref<MdmSupplier[]>([])
const warehouses = ref<MdmWarehouse[]>([])
const items = ref<MdmItem[]>([])

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } = useTable<PurReturn>(listReturns, {
  billNo: '',
  supplierId: '',
  warehouseId: '',
  docStatus: '',
})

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
  loadRefs()
  refresh()
})

interface ReturnFormLine {
  receiptId?: string | null
  receiptItemId?: string | null
  poId?: string | null
  poItemId?: string | null
  itemId: string
  unitId: string
  qty: string
  batchNo: string
  price: string
  taxRate: string
  priceWithTax: string
  remark: string
}

const drawerVisible = ref(false)
const drawerMode = ref<'create' | 'edit' | 'view'>('create')
const saving = ref(false)
const editingId = ref('')
const currentDoc = ref<PurReturn | null>(null)

const form = reactive({
  billDate: todayStr(),
  supplierId: '',
  warehouseId: '',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  returnReason: '',
  isQualityIssue: false,
  remark: '',
  items: [] as ReturnFormLine[],
})

function emptyLine(): ReturnFormLine {
  return {
    itemId: '',
    unitId: '',
    qty: '1',
    batchNo: '',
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
    warehouseId: warehouses.value[0]?.id || '',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    returnReason: '',
    isQualityIssue: false,
    remark: '',
    items: [emptyLine()],
  })
  drawerVisible.value = true
}

async function openDetail(row: PurReturn, mode: 'edit' | 'view') {
  drawerMode.value = mode
  editingId.value = row.id
  const detail = await getReturn(row.id)
  currentDoc.value = detail
  Object.assign(form, {
    billDate: formatDate(detail.billDate),
    supplierId: detail.supplierId,
    warehouseId: detail.warehouseId,
    currencyCode: detail.currencyCode || 'CNY',
    exchangeRate: String(detail.exchangeRate || '1'),
    taxIncluded: detail.taxIncluded,
    returnReason: detail.returnReason || '',
    isQualityIssue: detail.isQualityIssue,
    remark: detail.remark || '',
    items: (detail.items || []).map((it) => ({
      receiptId: it.receiptId,
      receiptItemId: it.receiptItemId,
      poId: it.poId,
      poItemId: it.poItemId,
      itemId: it.itemId,
      unitId: it.unitId || '',
      qty: String(it.qty || '1'),
      batchNo: it.batchNo || '',
      price: String(it.price ?? '0'),
      taxRate: String(it.taxRate ?? '13'),
      priceWithTax: String(it.priceWithTax ?? '0'),
      remark: it.remark || '',
    })),
  })
  if (!form.items.length) form.items.push(emptyLine())
  drawerVisible.value = true
}

function onItemChange(line: ReturnFormLine) {
  const info = itemMap.value.get(line.itemId)
  if (info) line.unitId = info.baseUnitId || ''
}

async function handleSave() {
  if (!form.supplierId || !form.warehouseId) {
    ElMessage.warning('请选择供应商与退料仓库')
    return
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效退料明细')
    return
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      supplierId: form.supplierId,
      warehouseId: form.warehouseId,
      currencyCode: form.currencyCode,
      exchangeRate: form.exchangeRate || '1',
      taxIncluded: form.taxIncluded,
      returnReason: form.returnReason,
      isQualityIssue: form.isQualityIssue,
      remark: form.remark,
      items: validLines.map((l) => ({
        receiptId: l.receiptId || null,
        receiptItemId: l.receiptItemId || null,
        poId: l.poId || null,
        poItemId: l.poItemId || null,
        itemId: l.itemId,
        unitId: l.unitId || undefined,
        qty: l.qty,
        batchNo: l.batchNo,
        price: l.price || '0',
        taxRate: l.taxRate || '0',
        priceWithTax: l.priceWithTax || '0',
        remark: l.remark,
      })),
    }
    if (drawerMode.value === 'create') {
      await createReturn(payload)
      ElMessage.success('采购退料单创建成功')
    } else {
      await updateReturn(editingId.value, payload)
      ElMessage.success('采购退料单已更新')
    }
    drawerVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: PurReturn) {
  await ElMessageBox.confirm(`确认审核采购退料单「${row.billNo}」？审核将立即扣减库存并反写入库单与订单。`, '审核出库确认')
  await auditReturn(row.id)
  ElMessage.success('审核出库成功')
  refresh()
}

async function handleUnaudit(row: PurReturn) {
  await ElMessageBox.confirm(`确认反审核采购退料单「${row.billNo}」？将自动冲销出库流水。`, '反审核确认', { type: 'warning' })
  await unauditReturn(row.id)
  ElMessage.success('已反审核冲销')
  refresh()
}

async function handleDelete(row: PurReturn) {
  await ElMessageBox.confirm(`确认删除退料单草稿「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteReturn(row.id)
  ElMessage.success('已删除')
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurReturn) {
  traceBillId.value = row.id
  traceVisible.value = true
}
</script>

<template>
  <div class="space-y-4 p-4">
    <el-card shadow="never">
      <el-form :inline="true" :model="query" class="flex flex-wrap items-center gap-y-2">
        <el-form-item label="退料单号">
          <el-input v-model="query.billNo" placeholder="PRT..." clearable style="width: 170px" />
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
          <el-button v-perm="'pur:return:add'" type="primary" @click="openCreate">新建采购退料</el-button>
        </div>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <el-table v-loading="loading" :data="rows" border stripe>
        <el-table-column prop="billNo" label="退料单号" width="170" fixed="left">
          <template #default="{ row }">
            <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
          </template>
        </el-table-column>
        <el-table-column label="退料日期" width="110">
          <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
        </el-table-column>
        <el-table-column prop="supplierName" label="供应商" min-width="160" show-overflow-tooltip />
        <el-table-column prop="warehouseName" label="退料仓库" width="130" />
        <el-table-column label="退料总量" width="100" align="right">
          <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="退料含税额(本位币)" width="145" align="right">
          <template #default="{ row }">¥{{ formatMoney(row.baseAmountWithTax) }}</template>
        </el-table-column>
        <el-table-column label="质量退货" width="90" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.isQualityIssue" type="danger" size="small">质量问题</el-tag>
            <el-tag v-else type="info" size="small">普通退料</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="returnReason" label="退料原因" min-width="140" show-overflow-tooltip />
        <el-table-column label="状态" width="95" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="210" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.docStatus === 'draft'" v-perm="'pur:return:edit'" link type="primary" @click="openDetail(row, 'edit')">编辑</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'pur:return:audit'" link type="success" @click="handleAudit(row)">审核出库</el-button>
            <el-button v-if="row.docStatus === 'approved'" v-perm="'pur:return:unaudit'" link type="warning" @click="handleUnaudit(row)">反审核</el-button>
            <el-button link type="primary" @click="openTrace(row)">追溯</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'pur:return:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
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

    <el-drawer
      v-model="drawerVisible"
      :title="drawerMode === 'create' ? '新建采购退料单' : drawerMode === 'edit' ? '编辑采购退料单' : `采购退料单 ${currentDoc?.billNo || ''}`"
      size="78%"
      destroy-on-close
    >
      <el-form :model="form" label-width="95px" :disabled="drawerMode === 'view'">
        <div class="grid grid-cols-3 gap-x-4">
          <el-form-item label="供应商" required>
            <el-select v-model="form.supplierId" filterable style="width: 100%">
              <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="退料仓库" required>
            <el-select v-model="form.warehouseId" filterable style="width: 100%">
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="退料日期">
            <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="质量问题退货">
            <el-switch v-model="form.isQualityIssue" active-text="是" inactive-text="否" />
          </el-form-item>
          <el-form-item label="退料原因" class="col-span-2">
            <el-input v-model="form.returnReason" />
          </el-form-item>
        </div>
      </el-form>

      <div class="mb-2 mt-4 flex items-center justify-between">
        <span class="font-medium text-gray-700">退料明细</span>
        <el-button v-if="drawerMode !== 'view'" size="small" type="primary" plain @click="form.items.push(emptyLine())">+ 添加行</el-button>
      </div>
      <el-table :data="form.items" border size="small">
        <el-table-column type="index" label="#" width="45" />
        <el-table-column label="物料" min-width="200">
          <template #default="{ row }">
            <el-select v-model="row.itemId" filterable :disabled="drawerMode === 'view'" style="width: 100%" @change="onItemChange(row)">
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="退料数量" width="100">
          <template #default="{ row }"><el-input v-model="row.qty" :disabled="drawerMode === 'view'" size="small" /></template>
        </el-table-column>
        <el-table-column label="批次号" width="120">
          <template #default="{ row }"><el-input v-model="row.batchNo" :disabled="drawerMode === 'view'" size="small" /></template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" :label="form.taxIncluded ? '含税单价' : '未税单价'" width="115">
          <template #default="{ row }">
            <el-input v-if="form.taxIncluded" v-model="row.priceWithTax" :disabled="drawerMode === 'view'" size="small" />
            <el-input v-else v-model="row.price" :disabled="drawerMode === 'view'" size="small" />
          </template>
        </el-table-column>
        <el-table-column label="税率%" width="80">
          <template #default="{ row }"><el-input v-model="row.taxRate" :disabled="drawerMode === 'view'" size="small" /></template>
        </el-table-column>
        <el-table-column v-if="drawerMode !== 'view'" label="" width="55" align="center">
          <template #default="{ $index }">
            <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template v-if="drawerMode !== 'view'" #footer>
        <el-button @click="drawerVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="handleSave">保存采购退料单</el-button>
      </template>
    </el-drawer>

    <DocTraceDrawer v-model="traceVisible" bill-type="pur_return" :bill-id="traceBillId" />
  </div>
</template>
