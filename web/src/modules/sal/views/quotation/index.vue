<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { DocTraceDrawer, TaskPreviewPanel, toRfc3339Date, useFieldPerm } from '@/erp-kit'
import { listCustomers, listItems, unwrapList, type MdmCustomer, type MdmItem } from '@/modules/mdm/api'
import {
  addDaysStr,
  auditQuotation,
  createQuotation,
  deleteQuotation,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  getQuotation,
  listQuotations,
  lookupSalesPrice,
  metaOf,
  previewSalesTask,
  pushQuotationToOrder,
  todayStr,
  unauditQuotation,
  updateQuotation,
  type SalQuotation,
} from '../../api'

const { canViewSalPrice, canViewMargin } = useFieldPerm()
const customers = ref<MdmCustomer[]>([])
const items = ref<MdmItem[]>([])
const itemMap = computed(() => new Map(items.value.map((it) => [it.id, it])))

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalQuotation>(listQuotations, { billNo: '', customerId: '', docStatus: '' })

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
  price: string
  taxRate: string
  priceWithTax: string
  discountRate: string
  priceSource: string
  remark: string
}

const dialogVisible = ref(false)
const saving = ref(false)
const editingId = ref('')
const costBasis = ref('avg')
const form = reactive({
  billDate: todayStr(),
  customerId: '',
  validFrom: todayStr(),
  validTo: addDaysStr(30),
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
      price: l.price || '0',
      taxRate: l.taxRate || '13',
      priceWithTax: l.priceWithTax || '0',
      discountRate: l.discountRate || '0',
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
    price: '0',
    taxRate: '13',
    priceWithTax: '0',
    discountRate: '0',
    priceSource: 'manual',
    remark: '',
  })
}

async function onItemChange(line: EditLine) {
  const it = itemMap.value.get(line.itemId)
  if (it) {
    line.unitId = it.baseUnitId
  }
  if (form.customerId && line.itemId) {
    try {
      const hit = await lookupSalesPrice({ customerId: form.customerId, itemId: line.itemId, qty: line.qty || '1' })
      if (hit.price) line.price = hit.price
      if (hit.priceWithTax) line.priceWithTax = hit.priceWithTax
      line.taxRate = hit.taxRate || '13'
      line.priceSource = hit.priceSource
    } catch {
      // ignore
    }
  }
}

function openCreate() {
  editingId.value = ''
  Object.assign(form, {
    billDate: todayStr(),
    customerId: '',
    validFrom: todayStr(),
    validTo: addDaysStr(30),
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    remark: '',
    items: [],
  })
  addLine()
  dialogVisible.value = true
}

async function openEdit(row: SalQuotation) {
  const detail = await getQuotation(row.id)
  editingId.value = detail.id
  Object.assign(form, {
    billDate: formatDate(detail.billDate),
    customerId: detail.customerId,
    validFrom: formatDate(detail.validFrom),
    validTo: formatDate(detail.validTo),
    currencyCode: detail.currencyCode || 'CNY',
    exchangeRate: detail.exchangeRate || '1',
    taxIncluded: detail.taxIncluded,
    remark: detail.remark || '',
    items: (detail.items || []).map((it) => ({
      itemId: it.itemId,
      unitId: it.unitId,
      qty: String(it.qty || '1'),
      price: String(it.price || '0'),
      taxRate: String(it.taxRate || '13'),
      priceWithTax: String(it.priceWithTax || '0'),
      discountRate: String(it.discountRate || '0'),
      priceSource: it.priceSource || 'manual',
      remark: it.remark || '',
    })),
  })
  dialogVisible.value = true
}

async function submitForm() {
  if (!form.customerId || form.items.length === 0) {
    ElMessage.warning('请选择客户并添加至少一条报价明细')
    return
  }
  saving.value = true
  try {
    const payload = {
      ...form,
      billDate: `${form.billDate}T00:00:00Z`,
      validFrom: `${form.validFrom}T00:00:00Z`,
      validTo: `${form.validTo}T00:00:00Z`,
    }
    if (editingId.value) {
      await updateQuotation(editingId.value, payload)
    } else {
      await createQuotation(payload)
    }
    ElMessage.success('保存成功')
    dialogVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: SalQuotation) {
  await auditQuotation(row.id)
  ElMessage.success('审核成功')
  refresh()
}

async function handleUnaudit(row: SalQuotation) {
  await unauditQuotation(row.id)
  ElMessage.success('已反审核')
  refresh()
}

async function handlePushOrder(row: SalQuotation) {
  const so = await pushQuotationToOrder(row.id)
  ElMessage.success(`已下推生成销售订单 ${so.billNo}`)
  refresh()
}

async function handleDelete(row: SalQuotation) {
  await ElMessageBox.confirm(`确认删除报价单 ${row.billNo}？`, '删除确认', { type: 'warning' })
  await deleteQuotation(row.id)
  ElMessage.success('已删除')
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalQuotation) {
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
        <el-form-item label="报价单号">
          <el-input v-model="query.billNo" placeholder="报价单号" clearable style="width: 170px" />
        </el-form-item>
        <el-form-item label="客户">
          <el-select v-model="query.customerId" clearable filterable placeholder="全部客户" style="width: 180px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.docStatus" clearable placeholder="全部" style="width: 120px">
            <el-option v-for="o in DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
          <el-button v-perm="'sal:quotation:add'" type="success" @click="openCreate">新增报价单</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <el-table v-loading="loading" :data="rows" border stripe>
        <el-table-column prop="billNo" label="报价单号" width="160" />
        <el-table-column prop="customerName" label="客户" min-width="150" show-overflow-tooltip />
        <el-table-column label="有效期" width="195">
          <template #default="{ row }">{{ formatDate(row.validFrom) }} ~ {{ formatDate(row.validTo) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" label="含税总额" width="120" align="right">
          <template #default="{ row }">{{ formatMoney(row.totalAmountWithTax) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewMargin" label="预计毛利(率)" width="140" align="right">
          <template #default="{ row }">
            <span :class="row.lowMargin ? 'text-red-500 font-medium' : ''">
              {{ formatMoney(row.estProfit) }} ({{ Number(row.estMarginRate || 0).toFixed(1) }}%)
            </span>
          </template>
        </el-table-column>
        <el-table-column label="红线警示" width="120">
          <template #default="{ row }">
            <el-tag v-if="row.belowFloorPrice" type="danger" size="small">破底价</el-tag>
            <el-tag v-else-if="row.lowMargin" type="warning" size="small">低毛利</el-tag>
            <span v-else class="text-gray-400">正常</span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="95">
          <template #default="{ row }">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).type" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="250" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:quotation:edit'" link type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:quotation:audit'" link type="success" @click="handleAudit(row)">审核</el-button>
            <el-button v-if="row.docStatus === 'approved'" v-perm="'sal:quotation:unaudit'" link type="warning" @click="handleUnaudit(row)">反审核</el-button>
            <el-button v-if="row.docStatus === 'approved'" v-perm="'sal:quotation:push'" link type="success" @click="handlePushOrder(row)">下推订单</el-button>
            <el-button link @click="openTrace(row)">追溯</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:quotation:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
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

    <el-dialog v-model="dialogVisible" :title="editingId ? '编辑销售报价单' : '新增销售报价单'" width="1180px" destroy-on-close>
      <div class="flex gap-4">
        <div class="flex-1 min-w-0">
          <el-form :model="form" label-width="85px">
            <el-row :gutter="12">
              <el-col :span="10">
                <el-form-item label="客户" required>
                  <el-select v-model="form.customerId" filterable style="width: 100%">
                    <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
                  </el-select>
                </el-form-item>
              </el-col>
              <el-col :span="7">
                <el-form-item label="有效起日" required>
                  <el-date-picker v-model="form.validFrom" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
                </el-form-item>
              </el-col>
              <el-col :span="7">
                <el-form-item label="有效止日" required>
                  <el-date-picker v-model="form.validTo" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
                </el-form-item>
              </el-col>
            </el-row>
          </el-form>
          <div class="mb-2 flex justify-between items-center">
            <span class="font-medium">报价明细（自动匹配 4 级价目与底价）</span>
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
            <el-table-column label="数量" width="95"><template #default="{ row }"><el-input v-model="row.qty" size="small" /></template></el-table-column>
            <el-table-column label="含税价" width="110"><template #default="{ row }"><el-input v-model="row.priceWithTax" size="small" /></template></el-table-column>
            <el-table-column label="折扣%" width="80"><template #default="{ row }"><el-input v-model="row.discountRate" size="small" /></template></el-table-column>
            <el-table-column label="税率%" width="75"><template #default="{ row }"><el-input v-model="row.taxRate" size="small" /></template></el-table-column>
            <el-table-column label="" width="55">
              <template #default="{ $index }"><el-button link type="danger" size="small" @click="form.items.splice($index, 1)">删</el-button></template>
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

    <DocTraceDrawer v-model="traceVisible" bill-type="sal_quotation" :bill-id="traceBillId" />
  </div>
</template>
