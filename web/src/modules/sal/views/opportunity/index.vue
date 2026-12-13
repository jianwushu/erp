<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { DocTraceDrawer, TaskPreviewPanel, toRfc3339Date, useFieldPerm } from '@/erp-kit'
import { listCustomers, listItems, unwrapList, type MdmCustomer, type MdmItem } from '@/modules/mdm/api'
import {
  addDaysStr,
  advanceOpportunityStage,
  createOpportunity,
  deleteOpportunity,
  formatDate,
  formatMoney,
  formatQty,
  getOpportunity,
  listOpportunities,
  metaOf,
  OPP_STAGE_OPTIONS,
  previewSalesTask,
  pushOpportunityToOrder,
  pushOpportunityToQuotation,
  todayStr,
  updateOpportunity,
  type SalOpportunity,
} from '../../api'

const { canViewSalPrice, canViewMargin } = useFieldPerm()
const customers = ref<MdmCustomer[]>([])
const items = ref<MdmItem[]>([])
const itemMap = computed(() => new Map(items.value.map((it) => [it.id, it])))

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalOpportunity>(listOpportunities, { billNo: '', customerId: '', stage: '' })

async function loadRefs() {
  const [cRes, iRes] = await Promise.all([
    listCustomers({ page: 1, pageSize: 500 }),
    listItems({ page: 1, pageSize: 500 }),
  ])
  customers.value = unwrapList<MdmCustomer>(cRes)
  items.value = unwrapList<MdmItem>(iRes)
}

interface EditLine {
  itemId: string
  unitId: string
  qty: string
  estPrice: string
  taxRate: string
  estPriceWithTax: string
  expectedDate: string
  remark: string
}

const dialogVisible = ref(false)
const saving = ref(false)
const editingId = ref('')
const costBasis = ref('avg')
const form = reactive({
  billDate: todayStr(),
  title: '',
  customerId: '',
  stage: 'lead',
  expectedCloseDate: addDaysStr(30),
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  remark: '',
  items: [] as EditLine[],
})

const previewPayload = computed(() => ({
  customerId: form.customerId || undefined,
  billDate: toRfc3339Date(form.billDate) || undefined,
  currencyCode: form.currencyCode,
  exchangeRate: form.exchangeRate || '1',
  taxIncluded: form.taxIncluded,
  costBasis: costBasis.value,
  lines: form.items
    .filter((l) => l.itemId && Number(l.qty) > 0)
    .map((l) => ({
      itemId: l.itemId,
      unitId: l.unitId,
      qty: l.qty,
      price: l.estPrice || '0',
      taxRate: l.taxRate || '13',
      priceWithTax: l.estPriceWithTax || '0',
      discountRate: '0',
    })),
}))

async function fetchPreview(payload: any) {
  const res = await previewSalesTask(payload)
  return {
    ...res,
    creditUsed: res.credit?.usedCredit,
    creditLimit: res.credit?.creditLimit,
    creditExceeded: res.credit?.exceeded,
  }
}

function addLine() {
  form.items.push({
    itemId: '',
    unitId: '',
    qty: '1',
    estPrice: '0',
    taxRate: '13',
    estPriceWithTax: '0',
    expectedDate: form.expectedCloseDate || addDaysStr(30),
    remark: '',
  })
}

function onItemChange(line: EditLine) {
  const it = itemMap.value.get(line.itemId)
  if (it) {
    line.unitId = it.baseUnitId
    if (!Number(line.estPriceWithTax) && it.refSalPrice) {
      line.estPriceWithTax = String(it.refSalPrice)
    }
  }
}

function openCreate() {
  editingId.value = ''
  Object.assign(form, {
    billDate: todayStr(),
    title: '',
    customerId: '',
    stage: 'lead',
    expectedCloseDate: addDaysStr(30),
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    remark: '',
    items: [],
  })
  addLine()
  dialogVisible.value = true
}

async function openEdit(row: SalOpportunity) {
  const detail = await getOpportunity(row.id)
  editingId.value = detail.id
  Object.assign(form, {
    billDate: formatDate(detail.billDate),
    title: detail.title,
    customerId: detail.customerId,
    stage: detail.stage,
    expectedCloseDate: detail.expectedCloseDate ? formatDate(detail.expectedCloseDate) : '',
    currencyCode: detail.currencyCode || 'CNY',
    exchangeRate: detail.exchangeRate || '1',
    taxIncluded: detail.taxIncluded,
    remark: detail.remark || '',
    items: (detail.items || []).map((it) => ({
      itemId: it.itemId,
      unitId: it.unitId,
      qty: String(it.qty || '1'),
      estPrice: String(it.estPrice || '0'),
      taxRate: String(it.taxRate || '13'),
      estPriceWithTax: String(it.estPriceWithTax || '0'),
      expectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
      remark: it.remark || '',
    })),
  })
  dialogVisible.value = true
}

async function submitForm() {
  if (!form.title || !form.customerId || form.items.length === 0) {
    ElMessage.warning('请填写商机名称、客户和至少一条需求物料')
    return
  }
  saving.value = true
  try {
    const payload = {
      ...form,
      billDate: `${form.billDate}T00:00:00Z`,
      expectedCloseDate: form.expectedCloseDate ? `${form.expectedCloseDate}T00:00:00Z` : null,
      items: form.items.map((l) => ({
        ...l,
        expectedDate: l.expectedDate ? `${l.expectedDate}T00:00:00Z` : null,
      })),
    }
    if (editingId.value) {
      await updateOpportunity(editingId.value, payload)
    } else {
      await createOpportunity(payload)
    }
    ElMessage.success('保存成功')
    dialogVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

const stageDialog = ref(false)
const stageTarget = ref<SalOpportunity | null>(null)
const stageForm = reactive({ stage: 'qualified', lossReason: '' })

function openStage(row: SalOpportunity) {
  stageTarget.value = row
  stageForm.stage = row.stage
  stageForm.lossReason = row.lossReason || ''
  stageDialog.value = true
}

async function confirmStage() {
  if (!stageTarget.value) return
  await advanceOpportunityStage(stageTarget.value.id, {
    stage: stageForm.stage,
    lossReason: stageForm.lossReason,
  })
  ElMessage.success('商机阶段已更新')
  stageDialog.value = false
  refresh()
}

async function handlePushQuote(row: SalOpportunity) {
  const q = await pushOpportunityToQuotation(row.id)
  ElMessage.success(`已转化生成报价单 ${q.billNo}`)
  refresh()
}

async function handlePushOrder(row: SalOpportunity) {
  await ElMessageBox.confirm(`确认将商机 ${row.billNo} 赢单转化为销售订单？`, '商机赢单转化')
  const so = await pushOpportunityToOrder(row.id)
  ElMessage.success(`已生成销售订单 ${so.billNo}`)
  refresh()
}

async function handleDelete(row: SalOpportunity) {
  await ElMessageBox.confirm(`确认删除商机 ${row.billNo}？`, '删除确认', { type: 'warning' })
  await deleteOpportunity(row.id)
  ElMessage.success('已删除')
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalOpportunity) {
  traceBillId.value = row.id
  traceVisible.value = true
}

onMounted(() => {
  loadRefs()
  refresh()
})
</script>

<template>
  <div class="p-4">
    <el-card shadow="never" class="mb-3">
      <el-form :inline="true" :model="query">
        <el-form-item label="单号/商机">
          <el-input v-model="query.billNo" placeholder="单号或名称" clearable style="width: 180px" />
        </el-form-item>
        <el-form-item label="客户">
          <el-select v-model="query.customerId" clearable filterable placeholder="全部客户" style="width: 180px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="阶段">
          <el-select v-model="query.stage" clearable placeholder="全部阶段" style="width: 150px">
            <el-option v-for="o in OPP_STAGE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
          <el-button v-perm="'sal:opportunity:add'" type="success" @click="openCreate">新增商机</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <el-table v-loading="loading" :data="rows" border stripe>
        <el-table-column prop="billNo" label="商机编号" width="160" />
        <el-table-column prop="title" label="商机名称" min-width="180" show-overflow-tooltip />
        <el-table-column prop="customerName" label="客户" min-width="150" show-overflow-tooltip />
        <el-table-column label="阶段 / 赢单率" width="140">
          <template #default="{ row }">
            <el-tag :type="metaOf(OPP_STAGE_OPTIONS, row.stage).type" size="small">
              {{ metaOf(OPP_STAGE_OPTIONS, row.stage).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="预计签约日" width="115">
          <template #default="{ row }">{{ formatDate(row.expectedCloseDate) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" label="预计含税额" width="120" align="right">
          <template #default="{ row }">{{ formatMoney(row.totalAmountWithTax) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" label="加权预测额" width="120" align="right">
          <template #default="{ row }">{{ formatMoney(row.weightedAmountWithTax) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewMargin" label="预计毛利(率)" width="135" align="right">
          <template #default="{ row }">
            {{ formatMoney(row.estProfit) }} ({{ Number(row.estMarginRate || 0).toFixed(1) }}%)
          </template>
        </el-table-column>
        <el-table-column label="数量" width="90" align="right">
          <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="290" fixed="right">
          <template #default="{ row }">
            <el-button v-perm="'sal:opportunity:edit'" link type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button v-perm="'sal:opportunity:stage'" link type="warning" @click="openStage(row)">推进</el-button>
            <el-button v-if="row.stage !== 'lost'" v-perm="'sal:opportunity:push'" link type="success" @click="handlePushQuote(row)">转报价</el-button>
            <el-button v-if="row.stage !== 'lost'" v-perm="'sal:opportunity:push'" link type="success" @click="handlePushOrder(row)">转订单</el-button>
            <el-button link @click="openTrace(row)">追溯</el-button>
            <el-button v-perm="'sal:opportunity:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="mt-3 flex justify-end">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          layout="total, sizes, prev, pager, next"
          @change="refresh"
        />
      </div>
    </el-card>

    <el-dialog v-model="dialogVisible" :title="editingId ? '编辑商机' : '新增商机'" width="1180px" destroy-on-close>
      <div class="flex gap-4">
        <div class="flex-1 min-w-0">
          <el-form :model="form" label-width="92px">
            <el-row :gutter="12">
              <el-col :span="12">
                <el-form-item label="商机名称" required>
                  <el-input v-model="form.title" placeholder="请输入商机项目名称" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="客户" required>
                  <el-select v-model="form.customerId" filterable style="width: 100%">
                    <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
                  </el-select>
                </el-form-item>
              </el-col>
              <el-col :span="8">
                <el-form-item label="商机阶段">
                  <el-select v-model="form.stage" style="width: 100%">
                    <el-option v-for="o in OPP_STAGE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
                  </el-select>
                </el-form-item>
              </el-col>
              <el-col :span="8">
                <el-form-item label="预计签约日">
                  <el-date-picker v-model="form.expectedCloseDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
                </el-form-item>
              </el-col>
              <el-col :span="8">
                <el-form-item label="含税录入">
                  <el-switch v-model="form.taxIncluded" />
                </el-form-item>
              </el-col>
            </el-row>
          </el-form>

          <div class="mb-2 flex justify-between items-center">
            <span class="font-medium">需求物料明细</span>
            <el-button size="small" type="primary" plain @click="addLine">+ 添加行</el-button>
          </div>
          <el-table :data="form.items" border size="small">
            <el-table-column label="物料" min-width="180">
              <template #default="{ row }">
                <el-select v-model="row.itemId" filterable size="small" style="width: 100%" @change="onItemChange(row)">
                  <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="数量" width="100">
              <template #default="{ row }"><el-input v-model="row.qty" size="small" /></template>
            </el-table-column>
            <el-table-column :label="form.taxIncluded ? '预计含税价' : '预计未税价'" width="120">
              <template #default="{ row }">
                <el-input v-if="form.taxIncluded" v-model="row.estPriceWithTax" size="small" />
                <el-input v-else v-model="row.estPrice" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="税率%" width="80">
              <template #default="{ row }"><el-input v-model="row.taxRate" size="small" /></template>
            </el-table-column>
            <el-table-column label="期望交期" width="135">
              <template #default="{ row }">
                <el-date-picker v-model="row.expectedDate" type="date" value-format="YYYY-MM-DD" size="small" style="width: 100%" />
              </template>
            </el-table-column>
            <el-table-column label="" width="60">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="form.items.splice($index, 1)">删</el-button>
              </template>
            </el-table-column>
          </el-table>
        </div>
        <div class="w-80 shrink-0">
          <TaskPreviewPanel
            mode="sales"
            :payload="previewPayload"
            :fetcher="fetchPreview"
            show-cost-basis-switch
            @update:cost-basis="(v) => (costBasis = v)"
          />
        </div>
      </div>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submitForm">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="stageDialog" title="推进商机阶段" width="420px">
      <el-form :model="stageForm" label-width="80px">
        <el-form-item label="目标阶段">
          <el-select v-model="stageForm.stage" style="width: 100%">
            <el-option v-for="o in OPP_STAGE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="stageForm.stage === 'lost'" label="丢单原因">
          <el-input v-model="stageForm.lossReason" type="textarea" rows="3" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="stageDialog = false">取消</el-button>
        <el-button type="primary" @click="confirmStage">确定</el-button>
      </template>
    </el-dialog>

    <DocTraceDrawer v-model="traceVisible" bill-type="sal_opportunity" :bill-id="traceBillId" />
  </div>
</template>
