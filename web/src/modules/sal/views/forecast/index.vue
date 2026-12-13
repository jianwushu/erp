<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { useFieldPerm } from '@/erp-kit'
import { listCustomers, listItems, unwrapList, type MdmCustomer, type MdmItem } from '@/modules/mdm/api'
import {
  addDaysStr,
  auditForecast,
  closeForecast,
  createForecast,
  deleteForecast,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatQty,
  getForecast,
  listForecasts,
  metaOf,
  PERIOD_TYPE_OPTIONS,
  todayStr,
  unauditForecast,
  updateForecast,
  type SalForecast,
} from '../../api'

const { canViewSalPrice } = useFieldPerm()
const customers = ref<MdmCustomer[]>([])
const items = ref<MdmItem[]>([])
const itemMap = computed(() => new Map(items.value.map((it) => [it.id, it])))

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalForecast>(listForecasts, { billNo: '', periodType: '', docStatus: '' })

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
  targetPriceWithTax: string
  taxRate: string
  expectedDate: string
  remark: string
}

const dialogVisible = ref(false)
const saving = ref(false)
const editingId = ref('')
const form = reactive({
  billDate: todayStr(),
  title: '',
  periodType: 'month',
  periodStart: todayStr(),
  periodEnd: addDaysStr(30),
  customerId: '',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  remark: '',
  items: [] as EditLine[],
})

function addLine() {
  form.items.push({
    itemId: '',
    unitId: '',
    qty: '10',
    targetPriceWithTax: '0',
    taxRate: '13',
    expectedDate: form.periodEnd,
    remark: '',
  })
}

function onItemChange(line: EditLine) {
  const it = itemMap.value.get(line.itemId)
  if (it) {
    line.unitId = it.baseUnitId
    if (!Number(line.targetPriceWithTax) && it.refSalPrice) {
      line.targetPriceWithTax = String(it.refSalPrice)
    }
  }
}

function openCreate() {
  editingId.value = ''
  Object.assign(form, {
    billDate: todayStr(),
    title: '',
    periodType: 'month',
    periodStart: todayStr(),
    periodEnd: addDaysStr(30),
    customerId: '',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    remark: '',
    items: [],
  })
  addLine()
  dialogVisible.value = true
}

async function openEdit(row: SalForecast) {
  const detail = await getForecast(row.id)
  editingId.value = detail.id
  Object.assign(form, {
    billDate: formatDate(detail.billDate),
    title: detail.title,
    periodType: detail.periodType,
    periodStart: formatDate(detail.periodStart),
    periodEnd: formatDate(detail.periodEnd),
    customerId: detail.customerId || '',
    currencyCode: detail.currencyCode || 'CNY',
    exchangeRate: detail.exchangeRate || '1',
    taxIncluded: detail.taxIncluded,
    remark: detail.remark || '',
    items: (detail.items || []).map((it) => ({
      itemId: it.itemId,
      unitId: it.unitId,
      qty: String(it.qty || '1'),
      targetPriceWithTax: String(it.targetPriceWithTax || '0'),
      taxRate: String(it.taxRate || '13'),
      expectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
      remark: it.remark || '',
    })),
  })
  dialogVisible.value = true
}

async function submitForm() {
  if (!form.periodStart || !form.periodEnd || form.items.length === 0) {
    ElMessage.warning('请填写计划周期与至少一条预测明细')
    return
  }
  saving.value = true
  try {
    const payload = {
      ...form,
      customerId: form.customerId || null,
      billDate: `${form.billDate}T00:00:00Z`,
      periodStart: `${form.periodStart}T00:00:00Z`,
      periodEnd: `${form.periodEnd}T00:00:00Z`,
      items: form.items.map((l) => ({
        ...l,
        targetPrice: '0',
        expectedDate: l.expectedDate ? `${l.expectedDate}T00:00:00Z` : null,
      })),
    }
    if (editingId.value) {
      await updateForecast(editingId.value, payload)
    } else {
      await createForecast(payload)
    }
    ElMessage.success('保存成功')
    dialogVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: SalForecast) {
  await auditForecast(row.id)
  ElMessage.success('审核成功')
  refresh()
}

async function handleUnaudit(row: SalForecast) {
  await unauditForecast(row.id)
  ElMessage.success('已反审核')
  refresh()
}

async function handleClose(row: SalForecast) {
  await ElMessageBox.confirm(`确认关闭销售计划 ${row.billNo}？`, '关闭确认')
  await closeForecast(row.id, '手工关闭')
  ElMessage.success('已关闭')
  refresh()
}

async function handleDelete(row: SalForecast) {
  await ElMessageBox.confirm(`确认删除销售计划 ${row.billNo}？`, '删除确认', { type: 'warning' })
  await deleteForecast(row.id)
  ElMessage.success('已删除')
  refresh()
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
        <el-form-item label="单号/标题">
          <el-input v-model="query.billNo" placeholder="单号或标题" clearable style="width: 180px" />
        </el-form-item>
        <el-form-item label="计划周期">
          <el-select v-model="query.periodType" clearable placeholder="全部" style="width: 130px">
            <el-option v-for="o in PERIOD_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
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
          <el-button v-perm="'sal:forecast:add'" type="success" @click="openCreate">新增销售计划</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <el-table v-loading="loading" :data="rows" border stripe>
        <el-table-column prop="billNo" label="计划单号" width="160" />
        <el-table-column prop="title" label="计划标题" min-width="170" show-overflow-tooltip />
        <el-table-column label="周期类型" width="100">
          <template #default="{ row }">
            <el-tag :type="metaOf(PERIOD_TYPE_OPTIONS, row.periodType).type" size="small">
              {{ metaOf(PERIOD_TYPE_OPTIONS, row.periodType).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="计划区间" width="195">
          <template #default="{ row }">{{ formatDate(row.periodStart) }} ~ {{ formatDate(row.periodEnd) }}</template>
        </el-table-column>
        <el-table-column prop="customerName" label="目标客户" width="150" show-overflow-tooltip />
        <el-table-column label="计划总量" width="100" align="right">
          <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" label="目标含税额" width="120" align="right">
          <template #default="{ row }">{{ formatMoney(row.totalAmountWithTax) }}</template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).type" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="230" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:forecast:edit'" link type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:forecast:audit'" link type="success" @click="handleAudit(row)">审核</el-button>
            <el-button v-if="row.docStatus === 'approved'" v-perm="'sal:forecast:unaudit'" link type="warning" @click="handleUnaudit(row)">反审核</el-button>
            <el-button v-if="!row.closed" v-perm="'sal:forecast:close'" link @click="handleClose(row)">关闭</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:forecast:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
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

    <el-dialog v-model="dialogVisible" :title="editingId ? '编辑销售计划' : '新增销售计划'" width="920px" destroy-on-close>
      <el-form :model="form" label-width="90px">
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="计划标题"><el-input v-model="form.title" /></el-form-item></el-col>
          <el-col :span="6">
            <el-form-item label="周期类型">
              <el-select v-model="form.periodType" style="width: 100%">
                <el-option v-for="o in PERIOD_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="6">
            <el-form-item label="客户(可选)">
              <el-select v-model="form.customerId" clearable filterable style="width: 100%">
                <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="开始日期" required>
              <el-date-picker v-model="form.periodStart" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="结束日期" required>
              <el-date-picker v-model="form.periodEnd" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>
      <div class="mb-2 flex justify-between items-center">
        <span class="font-medium">预测明细</span>
        <el-button size="small" type="primary" plain @click="addLine">+ 添加行</el-button>
      </div>
      <el-table :data="form.items" border size="small">
        <el-table-column label="物料" min-width="200">
          <template #default="{ row }">
            <el-select v-model="row.itemId" filterable size="small" style="width: 100%" @change="onItemChange(row)">
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="预测数量" width="110"><template #default="{ row }"><el-input v-model="row.qty" size="small" /></template></el-table-column>
        <el-table-column label="目标含税价" width="120"><template #default="{ row }"><el-input v-model="row.targetPriceWithTax" size="small" /></template></el-table-column>
        <el-table-column label="税率%" width="80"><template #default="{ row }"><el-input v-model="row.taxRate" size="small" /></template></el-table-column>
        <el-table-column label="预计交期" width="140">
          <template #default="{ row }"><el-date-picker v-model="row.expectedDate" type="date" value-format="YYYY-MM-DD" size="small" style="width: 100%" /></template>
        </el-table-column>
        <el-table-column label="" width="60">
          <template #default="{ $index }"><el-button link type="danger" size="small" @click="form.items.splice($index, 1)">删</el-button></template>
        </el-table-column>
      </el-table>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submitForm">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>
