<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { DocAuditInfo, DocTraceDrawer } from '@/erp-kit'
import {
  auditMfgOrderChange,
  createMfgOrderChange,
  deleteMfgOrderChange,
  getMfgOrder,
  getMfgOrderChange,
  listMfgOrderChanges,
  listMfgOrders,
  searchItems,
  type MfgOrderChange,
  type MfgOrderDetailResp,
  type MfgOrderView,
} from '../../api'

const route = useRoute()

const loading = ref(false)
const rows = ref<MfgOrderChange[]>([])
const total = ref(0)
const query = reactive({ orderBillNo: '', docStatus: '', page: 1, pageSize: 20 })

const approvedOrders = ref<MfgOrderView[]>([])
const mdmItems = ref<Array<{ id: string; itemCode: string; itemName: string; baseUnitId: string; baseUnitName: string }>>([])
const itemMap = computed(() => {
  const m = new Map<string, (typeof mdmItems.value)[number]>()
  for (const it of mdmItems.value) m.set(it.id, it)
  return m
})

const docStatusLabel = (s: string) =>
  ({ draft: '草稿', pending: '审批中', approved: '已审核', rejected: '已驳回', voided: '已作废' }[s] || s)
const docStatusTag = (s: string): any =>
  ({ draft: 'info', pending: 'warning', approved: 'success', rejected: 'danger' }[s] || 'info')

async function load() {
  loading.value = true
  try {
    const res = await listMfgOrderChanges(query)
    rows.value = res.list || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

async function loadRefs() {
  const [ordRes, itemRes] = await Promise.all([
    listMfgOrders({ docStatus: 'approved', page: 1, pageSize: 200 }),
    searchItems(''),
  ])
  approvedOrders.value = (ordRes.list || []).filter((o) => !o.closed && o.mfgStatus !== 'finished' && o.mfgStatus !== 'closed')
  mdmItems.value = itemRes.list || []
}

onMounted(async () => {
  await loadRefs()
  await load()
  const prefillOrderId = typeof route.query.orderId === 'string' ? route.query.orderId : ''
  if (prefillOrderId) {
    await openCreate(prefillOrderId)
  }
})

interface ChangeBomLine {
  changeType: 'modify' | 'add'
  orderBomId?: string
  childItemId: string
  itemLabel: string
  unitId: string
  oldRequiredQty: string
  issuedQty: string
  newRequiredQty: string
  remark: string
}

const createVisible = ref(false)
const saving = ref(false)
const selectedOrder = ref<MfgOrderDetailResp | null>(null)
const form = reactive({
  orderId: '',
  billDate: new Date().toISOString().slice(0, 10),
  changeReason: '',
  newPlanQty: '1',
  newPlanStartDate: '',
  newPlanEndDate: '',
  remark: '',
  items: [] as ChangeBomLine[],
})

async function onSelectOrder(orderId: string) {
  if (!orderId) {
    selectedOrder.value = null
    form.items = []
    return
  }
  const detail = await getMfgOrder(orderId)
  selectedOrder.value = detail
  form.newPlanQty = String(detail.planQty || '1')
  form.newPlanStartDate = detail.planStartDate ? detail.planStartDate.slice(0, 10) : ''
  form.newPlanEndDate = detail.planEndDate ? detail.planEndDate.slice(0, 10) : ''
  form.items = (detail.boms || []).map((b) => ({
    changeType: 'modify',
    orderBomId: b.id,
    childItemId: b.childItemId,
    itemLabel: `${b.itemCode || ''} ${b.itemName || ''}`.trim(),
    unitId: (b as any).unitId || '',
    oldRequiredQty: String(b.requiredQty || '0'),
    issuedQty: String(b.issuedQty || '0'),
    newRequiredQty: String(b.requiredQty || '0'),
    remark: '',
  }))
}

async function openCreate(prefillOrderId = '') {
  form.orderId = prefillOrderId
  form.billDate = new Date().toISOString().slice(0, 10)
  form.changeReason = ''
  form.newPlanQty = '1'
  form.newPlanStartDate = ''
  form.newPlanEndDate = ''
  form.remark = ''
  form.items = []
  selectedOrder.value = null
  createVisible.value = true
  if (prefillOrderId) {
    await onSelectOrder(prefillOrderId)
  }
}

function addNewBomLine() {
  form.items.push({
    changeType: 'add',
    childItemId: '',
    itemLabel: '',
    unitId: '',
    oldRequiredQty: '0',
    issuedQty: '0',
    newRequiredQty: '1',
    remark: '',
  })
}

function onNewItemChange(line: ChangeBomLine) {
  const info = itemMap.value.get(line.childItemId)
  if (!info) return
  line.unitId = info.baseUnitId
  line.itemLabel = `${info.itemCode} ${info.itemName}`
}

async function handleCreate() {
  if (!form.orderId) return ElMessage.warning('请选择原生产订单')
  if (!form.changeReason.trim()) return ElMessage.warning('请填写变更原因')
  saving.value = true
  try {
    await createMfgOrderChange({
      orderId: form.orderId,
      billDate: `${form.billDate}T00:00:00Z`,
      changeReason: form.changeReason.trim(),
      newPlanQty: form.newPlanQty,
      newPlanStartDate: form.newPlanStartDate ? `${form.newPlanStartDate}T00:00:00Z` : undefined,
      newPlanEndDate: form.newPlanEndDate ? `${form.newPlanEndDate}T00:00:00Z` : undefined,
      remark: form.remark.trim(),
      items: form.items.map((l) => ({
        changeType: l.changeType,
        orderBomId: l.orderBomId || undefined,
        childItemId: l.childItemId,
        unitId: l.unitId,
        newRequiredQty: l.newRequiredQty,
        remark: l.remark,
      })),
    })
    ElMessage.success('生产订单变更单已创建')
    createVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

const detailVisible = ref(false)
const detailLoading = ref(false)
const currentDetail = ref<MfgOrderChange | null>(null)

async function openDetail(row: MfgOrderChange) {
  detailVisible.value = true
  detailLoading.value = true
  try {
    currentDetail.value = await getMfgOrderChange(row.id)
  } finally {
    detailLoading.value = false
  }
}

async function handleAudit(row: MfgOrderChange) {
  await ElMessageBox.confirm(
    `确认审核生产订单变更单「${row.billNo}」？审核后将原子更新原工单「${row.orderBillNo}」产量与 BOM，并重新对齐库存预扣与齐套率。`,
    '审核确认',
    { type: 'warning' },
  )
  await auditMfgOrderChange(row.id)
  ElMessage.success('变更单已审核生效')
  detailVisible.value = false
  await load()
}

async function handleDelete(row: MfgOrderChange) {
  await ElMessageBox.confirm(`确认删除草稿变更单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteMfgOrderChange(row.id)
  ElMessage.success('已删除')
  await load()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: MfgOrderChange) {
  traceBillId.value = row.id
  traceVisible.value = true
}
</script>

<template>
  <div class="space-y-4 p-4">
    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex flex-wrap items-center gap-2">
          <el-input v-model="query.orderBillNo" placeholder="变更单号 / 原工单号" clearable style="width: 200px" @keyup.enter="load" />
          <el-select v-model="query.docStatus" placeholder="审批状态" clearable style="width: 120px" @change="load">
            <el-option label="草稿" value="draft" />
            <el-option label="已审核" value="approved" />
          </el-select>
          <el-button type="primary" @click="load">查询</el-button>
        </div>
        <el-button v-perm="'mfg:order_change:add'" type="primary" @click="openCreate()">发起生产订单变更</el-button>
      </div>
    </el-card>

    <el-card shadow="never">
      <el-table v-loading="loading" :data="rows" border stripe>
        <el-table-column prop="billNo" label="变更单号" width="170" fixed="left">
          <template #default="{ row }">
            <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
          </template>
        </el-table-column>
        <el-table-column prop="orderBillNo" label="原生产订单" width="165" />
        <el-table-column label="产成品" min-width="170">
          <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column prop="changeSeq" label="变更次序" width="85" align="center">
          <template #default="{ row }">第 {{ row.changeSeq }} 次</template>
        </el-table-column>
        <el-table-column label="计划产量变化" width="145" align="right">
          <template #default="{ row }">{{ row.oldPlanQty }} → {{ row.newPlanQty }}</template>
        </el-table-column>
        <el-table-column prop="changeReason" label="变更原因" min-width="160" show-overflow-tooltip />
        <el-table-column label="状态" width="90" align="center">
          <template #default="{ row }">
            <el-tag :type="docStatusTag(row.docStatus)" size="small">{{ docStatusLabel(row.docStatus) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="240" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row)">详情</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'mfg:order_change:audit'" link type="success" @click="handleAudit(row)">审核生效</el-button>
            <el-button link type="primary" @click="openTrace(row)">追溯</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'mfg:order_change:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="mt-4 flex justify-end">
        <el-pagination v-model:current-page="query.page" v-model:page-size="query.pageSize" :total="total" layout="total, prev, pager, next" @current-change="load" />
      </div>
    </el-card>

    <el-drawer v-model="createVisible" title="发起生产订单变更" size="80%" destroy-on-close>
      <el-form :model="form" label-width="100px" class="mb-4">
        <div class="grid grid-cols-3 gap-x-4">
          <el-form-item label="原生产订单" required>
            <el-select v-model="form.orderId" filterable placeholder="选择执行中工单" style="width: 100%" @change="onSelectOrder">
              <el-option v-for="o in approvedOrders" :key="o.id" :label="`${o.billNo} (${o.itemName || ''})`" :value="o.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="新计划产量" required>
            <el-input v-model="form.newPlanQty" :placeholder="`>= 已完工 ${selectedOrder?.completedQty || 0}`" />
          </el-form-item>
          <el-form-item label="变更原因" required>
            <el-input v-model="form.changeReason" placeholder="如：客户加急改产 / 工程变更 BOM" />
          </el-form-item>
          <el-form-item label="新计划开工">
            <el-date-picker v-model="form.newPlanStartDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="新计划完工">
            <el-date-picker v-model="form.newPlanEndDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="备注">
            <el-input v-model="form.remark" />
          </el-form-item>
        </div>
      </el-form>

      <div class="mb-2 flex items-center justify-between">
        <span class="font-medium text-gray-700">BOM 用料变更明细（新需求量不得小于已领料量）</span>
        <el-button v-if="form.orderId" size="small" type="primary" plain @click="addNewBomLine">+ 新增用料行</el-button>
      </div>
      <el-table :data="form.items" border size="small">
        <el-table-column label="类型" width="70" align="center">
          <template #default="{ row }">
            <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">{{ row.changeType === 'add' ? '新增' : '修改' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="子件物料" min-width="200">
          <template #default="{ row }">
            <span v-if="row.changeType === 'modify'">{{ row.itemLabel }}</span>
            <el-select v-else v-model="row.childItemId" filterable placeholder="选择物料" size="small" style="width: 100%" @change="onNewItemChange(row)">
              <el-option v-for="it in mdmItems" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="原需求 / 已领料" width="135" align="right">
          <template #default="{ row }">{{ row.oldRequiredQty }} / {{ row.issuedQty }}</template>
        </el-table-column>
        <el-table-column label="新需求量" width="120">
          <template #default="{ row }"><el-input v-model="row.newRequiredQty" size="small" /></template>
        </el-table-column>
        <el-table-column label="备注" min-width="140">
          <template #default="{ row }"><el-input v-model="row.remark" size="small" /></template>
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

    <el-drawer v-model="detailVisible" :title="`生产订单变更详情 ${currentDetail?.billNo || ''}`" size="76%" destroy-on-close>
      <div v-loading="detailLoading" class="space-y-4">
        <el-descriptions v-if="currentDetail" :column="3" border size="small">
          <el-descriptions-item label="变更单号">{{ currentDetail.billNo }}</el-descriptions-item>
          <el-descriptions-item label="原生产订单">{{ currentDetail.orderBillNo }}</el-descriptions-item>
          <el-descriptions-item label="产成品">{{ currentDetail.itemCode }} {{ currentDetail.itemName }}</el-descriptions-item>
          <el-descriptions-item label="计划产量变化">{{ currentDetail.oldPlanQty }} → {{ currentDetail.newPlanQty }}</el-descriptions-item>
          <el-descriptions-item label="开工日变化">{{ currentDetail.oldPlanStartDate || '-' }} → {{ currentDetail.newPlanStartDate || '-' }}</el-descriptions-item>
          <el-descriptions-item label="完工日变化">{{ currentDetail.oldPlanEndDate || '-' }} → {{ currentDetail.newPlanEndDate || '-' }}</el-descriptions-item>
          <el-descriptions-item label="审批状态">
            <el-tag :type="docStatusTag(currentDetail.docStatus)" size="small">{{ docStatusLabel(currentDetail.docStatus) }}</el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="变更原因" :span="2">{{ currentDetail.changeReason || '-' }}</el-descriptions-item>
        </el-descriptions>

        <el-table :data="currentDetail?.items || []" border size="small">
          <el-table-column prop="lineNo" label="#" width="45" />
          <el-table-column label="类型" width="70" align="center">
            <template #default="{ row }">
              <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">{{ row.changeType === 'add' ? '新增' : '修改' }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="子件物料" min-width="190">
            <template #default="{ row }">{{ row.childItemCode }} {{ row.childItemName }}</template>
          </el-table-column>
          <el-table-column label="需求量变化" width="145" align="right">
            <template #default="{ row }">{{ row.oldRequiredQty }} → {{ row.newRequiredQty }}</template>
          </el-table-column>
          <el-table-column prop="issuedQty" label="已领料量" width="95" align="right" />
          <el-table-column prop="remark" label="备注" min-width="140" />
        </el-table>

        <DocAuditInfo :doc="currentDetail" />
      </div>
      <template v-if="currentDetail" #footer>
        <el-button @click="openTrace(currentDetail)">单据追溯</el-button>
        <el-button v-if="currentDetail.docStatus === 'draft'" v-perm="'mfg:order_change:audit'" type="success" @click="handleAudit(currentDetail)">审核生效</el-button>
      </template>
    </el-drawer>

    <DocTraceDrawer v-model="traceVisible" bill-type="mfg_order_change" :bill-id="traceBillId" />
  </div>
</template>
