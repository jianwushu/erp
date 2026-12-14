<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { DocAuditInfo, DocTraceDrawer, useFieldPerm } from '@/erp-kit'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  auditOrderChange,
  createOrderChange,
  deleteOrderChange,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getOrder,
  getOrderChange,
  listOrderChanges,
  listOrders,
  metaOf,
  todayStr,
  type SalOrder,
  type SalOrderChange,
} from '../../api'

const route = useRoute()
const { canViewSalPrice } = useFieldPerm()

const approvedOrders = ref<SalOrder[]>([])
const mdmItems = ref<MdmItem[]>([])
const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of mdmItems.value) m.set(it.id, it)
  return m
})

const {
  list: rows,
  total,
  loading,
  page,
  pageSize,
  query,
  load: refresh,
  search,
  reset,
} = useTable<SalOrderChange>(listOrderChanges, {
  orderBillNo: '',
  docStatus: '',
})

async function loadRefs() {
  const [ordRes, itemRes] = await Promise.all([
    listOrders({ docStatus: 'approved', page: 1, pageSize: 200 }),
    listItems({ page: 1, pageSize: 500 }),
  ])
  approvedOrders.value = (ordRes.list || []).filter((o) => !o.closed)
  mdmItems.value = unwrapList<MdmItem>(itemRes)
}

onMounted(async () => {
  await loadRefs()
  refresh()
  const prefillOrderId = typeof route.query.orderId === 'string' ? route.query.orderId : ''
  if (prefillOrderId) {
    await openCreate(prefillOrderId)
  }
})

interface ChangeFormLine {
  changeType: 'modify' | 'add'
  orderItemId?: string
  itemId: string
  itemLabel: string
  unitId: string
  oldQty: string
  executedQty: string
  newQty: string
  oldPrice: string
  newPrice: string
  oldPriceWithTax: string
  newPriceWithTax: string
  oldTaxRate: string
  newTaxRate: string
  oldExpectedDate: string
  newExpectedDate: string
  oldClosed: boolean
  newClosed: boolean
  remark: string
}

const createVisible = ref(false)
const saving = ref(false)
const selectedOrder = ref<SalOrder | null>(null)
const form = reactive({
  orderId: '',
  billDate: todayStr(),
  changeReason: '',
  remark: '',
  items: [] as ChangeFormLine[],
})

async function onSelectOrder(orderId: string) {
  if (!orderId) {
    selectedOrder.value = null
    form.items = []
    return
  }
  const detail = await getOrder(orderId)
  selectedOrder.value = detail
  form.items = (detail.items || []).map((it) => ({
    changeType: 'modify',
    orderItemId: it.id,
    itemId: it.itemId,
    itemLabel: `${it.itemCode || ''} ${it.itemName || ''}`.trim(),
    unitId: it.unitId || '',
    oldQty: String(it.qty ?? '0'),
    executedQty: String(it.executedQty ?? '0'),
    newQty: String(it.qty ?? '0'),
    oldPrice: String(it.price ?? '0'),
    newPrice: String(it.price ?? '0'),
    oldPriceWithTax: String(it.priceWithTax ?? '0'),
    newPriceWithTax: String(it.priceWithTax ?? '0'),
    oldTaxRate: String(it.taxRate ?? '13'),
    newTaxRate: String(it.taxRate ?? '13'),
    oldExpectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
    newExpectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
    oldClosed: Boolean(it.closed),
    newClosed: Boolean(it.closed),
    remark: it.remark || '',
  }))
}

async function openCreate(prefillOrderId = '') {
  form.orderId = prefillOrderId
  form.billDate = todayStr()
  form.changeReason = ''
  form.remark = ''
  form.items = []
  selectedOrder.value = null
  createVisible.value = true
  if (prefillOrderId) {
    await onSelectOrder(prefillOrderId)
  }
}

function addNewLine() {
  form.items.push({
    changeType: 'add',
    itemId: '',
    itemLabel: '',
    unitId: '',
    oldQty: '0',
    executedQty: '0',
    newQty: '1',
    oldPrice: '0',
    newPrice: '0',
    oldPriceWithTax: '0',
    newPriceWithTax: '0',
    oldTaxRate: '13',
    newTaxRate: '13',
    oldExpectedDate: '',
    newExpectedDate: '',
    oldClosed: false,
    newClosed: false,
    remark: '',
  })
}

function onNewLineItemChange(line: ChangeFormLine) {
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.unitId = info.baseUnitId || ''
  line.itemLabel = `${info.itemCode} ${info.itemName}`
  if (info.refSalPrice && Number(line.newPrice) === 0 && Number(line.newPriceWithTax) === 0) {
    line.newPrice = String(info.refSalPrice)
    line.newPriceWithTax = (Number(info.refSalPrice) * (1 + Number(line.newTaxRate || 0) / 100)).toFixed(4)
  }
}

async function handleCreate() {
  if (!form.orderId) {
    ElMessage.warning('请选择需要变更的销售订单')
    return
  }
  if (!form.changeReason.trim()) {
    ElMessage.warning('请填写变更原因')
    return
  }
  if (!form.items.length) {
    ElMessage.warning('请至少保留一条变更明细')
    return
  }
  saving.value = true
  try {
    await createOrderChange({
      orderId: form.orderId,
      billDate: `${form.billDate}T00:00:00Z`,
      changeReason: form.changeReason.trim(),
      remark: form.remark.trim(),
      items: form.items.map((l) => ({
        changeType: l.changeType,
        orderItemId: l.orderItemId || undefined,
        itemId: l.itemId,
        unitId: l.unitId,
        newQty: l.newQty,
        newPrice: l.newPrice,
        newPriceWithTax: l.newPriceWithTax,
        newTaxRate: l.newTaxRate,
        newExpectedDate: l.newExpectedDate ? `${l.newExpectedDate}T00:00:00Z` : undefined,
        newClosed: l.newClosed,
        remark: l.remark,
      })),
    })
    ElMessage.success('销售订单变更单已创建')
    createVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

const detailVisible = ref(false)
const detailLoading = ref(false)
const currentDetail = ref<SalOrderChange | null>(null)

async function openDetail(row: SalOrderChange) {
  detailVisible.value = true
  detailLoading.value = true
  try {
    currentDetail.value = await getOrderChange(row.id)
  } finally {
    detailLoading.value = false
  }
}

async function handleAudit(row: SalOrderChange) {
  await ElMessageBox.confirm(
    `确认审核销售订单变更单「${row.billNo}」？审核后变更将立即生效至原订单「${row.orderBillNo}」，并自动联动重算库存锁库。`,
    '审核确认',
    { type: 'warning' },
  )
  await auditOrderChange(row.id)
  ElMessage.success('变更单已审核生效')
  detailVisible.value = false
  refresh()
}

async function handleDelete(row: SalOrderChange) {
  await ElMessageBox.confirm(`确认删除草稿变更单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteOrderChange(row.id)
  ElMessage.success('已删除')
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalOrderChange) {
  traceBillId.value = row.id
  traceVisible.value = true
}
</script>

<template>
  <div class="space-y-4 p-4">
    <el-card shadow="never">
      <el-form :inline="true" :model="query" class="flex flex-wrap items-center gap-y-2">
        <el-form-item label="单号">
          <el-input v-model="query.orderBillNo" placeholder="变更单号 / 原订单号" clearable style="width: 200px" />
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
          <el-button v-perm="'sal:order_change:add'" type="primary" @click="openCreate()">发起销售订单变更</el-button>
        </div>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <el-table v-loading="loading" :data="rows" border stripe>
        <el-table-column prop="billNo" label="变更单号" width="170" fixed="left">
          <template #default="{ row }">
            <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
          </template>
        </el-table-column>
        <el-table-column prop="orderBillNo" label="原销售订单" width="165" />
        <el-table-column prop="changeSeq" label="变更次序" width="85" align="center">
          <template #default="{ row }">第 {{ row.changeSeq }} 次</template>
        </el-table-column>
        <el-table-column prop="customerName" label="客户" min-width="150" show-overflow-tooltip />
        <el-table-column label="数量变化" width="145" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatQty(row.oldTotalQty) }} → {{ formatQty(row.newTotalQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" label="含税总额变化" width="185" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">¥{{ formatMoney(row.oldAmountWithTax) }} → ¥{{ formatMoney(row.newAmountWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="changeReason" label="变更原因" min-width="160" show-overflow-tooltip />
        <el-table-column label="审批状态" width="95" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).type" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="210" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row)">详情</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:order_change:audit'" link type="success" @click="handleAudit(row)">审核生效</el-button>
            <el-button link type="primary" @click="openTrace(row)">追溯</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:order_change:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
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

    <el-drawer v-model="createVisible" title="发起销售订单变更" size="82%" destroy-on-close>
      <el-form :model="form" label-width="95px" class="mb-4">
        <div class="grid grid-cols-3 gap-x-4">
          <el-form-item label="原销售订单" required>
            <el-select v-model="form.orderId" filterable placeholder="选择已审核未关闭订单" style="width: 100%" @change="onSelectOrder">
              <el-option v-for="o in approvedOrders" :key="o.id" :label="`${o.billNo} (${o.customerName || ''})`" :value="o.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="变更日期">
            <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="变更原因" required>
            <el-input v-model="form.changeReason" placeholder="如：客户加单 / 价格调整 / 交期变更" />
          </el-form-item>
        </div>
        <el-form-item label="备注">
          <el-input v-model="form.remark" />
        </el-form-item>
      </el-form>

      <div class="mb-2 flex items-center justify-between">
        <span class="font-medium text-gray-700">变更明细（审核后将自动联动调整锁库预留量）</span>
        <el-button v-if="form.orderId" size="small" type="primary" plain @click="addNewLine">+ 新增销售行</el-button>
      </div>
      <el-table :data="form.items" border size="small">
        <el-table-column label="类型" width="70" align="center">
          <template #default="{ row }">
            <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">
              {{ row.changeType === 'add' ? '新增' : '修改' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="物料" min-width="190">
          <template #default="{ row }">
            <span v-if="row.changeType === 'modify'">{{ row.itemLabel }}</span>
            <el-select v-else v-model="row.itemId" filterable placeholder="选择物料" size="small" style="width: 100%" @change="onNewLineItemChange(row)">
              <el-option v-for="it in mdmItems" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="原数量 / 已出库" width="120" align="right">
          <template #default="{ row }">{{ formatQty(row.oldQty) }} / {{ formatQty(row.executedQty) }}</template>
        </el-table-column>
        <el-table-column label="新数量" width="105">
          <template #default="{ row }"><el-input v-model="row.newQty" size="small" /></template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" :label="selectedOrder?.taxIncluded ? '新含税单价' : '新未税单价'" width="115">
          <template #default="{ row }">
            <el-input v-if="selectedOrder?.taxIncluded" v-model="row.newPriceWithTax" size="small" />
            <el-input v-else v-model="row.newPrice" size="small" />
          </template>
        </el-table-column>
        <el-table-column label="税率%" width="80">
          <template #default="{ row }"><el-input v-model="row.newTaxRate" size="small" /></template>
        </el-table-column>
        <el-table-column label="新交期" width="135">
          <template #default="{ row }">
            <el-date-picker v-model="row.newExpectedDate" type="date" value-format="YYYY-MM-DD" size="small" style="width: 100%" />
          </template>
        </el-table-column>
        <el-table-column label="行关闭" width="75" align="center">
          <template #default="{ row }"><el-switch v-model="row.newClosed" size="small" /></template>
        </el-table-column>
        <el-table-column label="" width="55" align="center">
          <template #default="{ row, $index }">
            <el-button v-if="row.changeType === 'add'" link type="danger" @click="form.items.splice($index, 1)">删</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer>
        <el-button @click="createVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="handleCreate">保存变更单草稿</el-button>
      </template>
    </el-drawer>

    <el-drawer v-model="detailVisible" :title="`销售订单变更详情 ${currentDetail?.billNo || ''}`" size="78%" destroy-on-close>
      <div v-loading="detailLoading" class="space-y-4">
        <el-descriptions v-if="currentDetail" :column="3" border size="small">
          <el-descriptions-item label="变更单号">{{ currentDetail.billNo }}</el-descriptions-item>
          <el-descriptions-item label="原销售订单">{{ currentDetail.orderBillNo }}</el-descriptions-item>
          <el-descriptions-item label="客户">{{ currentDetail.customerName }}</el-descriptions-item>
          <el-descriptions-item label="变更次序">第 {{ currentDetail.changeSeq }} 次</el-descriptions-item>
          <el-descriptions-item label="变更日期">{{ formatDate(currentDetail.billDate) }}</el-descriptions-item>
          <el-descriptions-item label="审批状态">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, currentDetail.docStatus).type" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, currentDetail.docStatus).label }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="总数量对比">{{ formatQty(currentDetail.oldTotalQty) }} → {{ formatQty(currentDetail.newTotalQty) }}</el-descriptions-item>
          <el-descriptions-item v-if="canViewSalPrice" label="含税总额对比">¥{{ formatMoney(currentDetail.oldAmountWithTax) }} → ¥{{ formatMoney(currentDetail.newAmountWithTax) }}</el-descriptions-item>
          <el-descriptions-item label="变更原因">{{ currentDetail.changeReason || '-' }}</el-descriptions-item>
        </el-descriptions>

        <el-table :data="currentDetail?.items || []" border size="small">
          <el-table-column prop="lineNo" label="#" width="45" />
          <el-table-column label="类型" width="70" align="center">
            <template #default="{ row }">
              <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">{{ row.changeType === 'add' ? '新增' : '修改' }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="物料" min-width="180">
            <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
          </el-table-column>
          <el-table-column label="数量变化" width="135" align="right">
            <template #default="{ row }">{{ formatQty(row.oldQty) }} → {{ formatQty(row.newQty) }}</template>
          </el-table-column>
          <el-table-column label="已出库量" width="90" align="right">
            <template #default="{ row }">{{ formatQty(row.executedQty) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" label="含税单价变化" width="150" align="right">
            <template #default="{ row }">{{ formatPrice(row.oldPriceWithTax) }} → {{ formatPrice(row.newPriceWithTax) }}</template>
          </el-table-column>
          <el-table-column label="交期变化" width="175" align="center">
            <template #default="{ row }">{{ row.oldExpectedDate || '-' }} → {{ row.newExpectedDate || '-' }}</template>
          </el-table-column>
          <el-table-column label="行关闭" width="100" align="center">
            <template #default="{ row }">{{ row.oldClosed ? '关' : '开' }} → {{ row.newClosed ? '关' : '开' }}</template>
          </el-table-column>
        </el-table>

        <DocAuditInfo :doc="currentDetail" />
      </div>
      <template v-if="currentDetail" #footer>
        <el-button @click="openTrace(currentDetail)">单据追溯</el-button>
        <el-button v-if="currentDetail.docStatus === 'draft'" v-perm="'sal:order_change:audit'" type="success" @click="handleAudit(currentDetail)">审核生效</el-button>
      </template>
    </el-drawer>

    <DocTraceDrawer v-model="traceVisible" bill-type="sal_order_change" :bill-id="traceBillId" />
  </div>
</template>
