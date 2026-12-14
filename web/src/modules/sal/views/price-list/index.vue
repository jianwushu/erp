<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { DocAuditInfo, ImpExpDialog } from '@/erp-kit'
import { listCustomers, listItems, unwrapList, type MdmCustomer, type MdmItem } from '@/modules/mdm/api'
import { exportProvider } from '@/modules/impexp/api'
import {
  addDaysStr,
  auditPriceList,
  createPriceList,
  deletePriceList,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatPrice,
  formatQty,
  getPriceList,
  listPriceLists,
  metaOf,
  todayStr,
  unauditPriceList,
  updatePriceList,
  type SalPriceList,
} from '../../api'

const customers = ref<MdmCustomer[]>([])
const items = ref<MdmItem[]>([])
const itemMap = computed(() => new Map(items.value.map((it) => [it.id, it])))

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalPriceList>(listPriceLists, { billNo: '', customerId: '', priceLevel: '', docStatus: '' })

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
  minQty: string
  price: string
  priceWithTax: string
  floorPrice: string
  floorPriceWithTax: string
  taxRate: string
  remark: string
}

const dialogVisible = ref(false)
const impexpVisible = ref(false)
const saving = ref(false)
const editingId = ref('')
const form = reactive({
  name: '',
  customerId: '',
  priceLevel: '',
  currencyCode: 'CNY',
  taxIncluded: true,
  effectiveFrom: todayStr(),
  effectiveTo: addDaysStr(365),
  remark: '',
  items: [] as EditLine[],
})

function addLine() {
  form.items.push({
    itemId: '',
    unitId: '',
    minQty: '1',
    price: '0',
    priceWithTax: '0',
    floorPrice: '0',
    floorPriceWithTax: '0',
    taxRate: '13',
    remark: '',
  })
}

function onItemChange(line: EditLine) {
  const it = itemMap.value.get(line.itemId)
  if (it) {
    line.unitId = it.baseUnitId
    if (!Number(line.priceWithTax) && it.refSalPrice) {
      line.priceWithTax = String(it.refSalPrice)
    }
  }
}

function openCreate() {
  editingId.value = ''
  Object.assign(form, {
    name: '',
    customerId: '',
    priceLevel: '',
    currencyCode: 'CNY',
    taxIncluded: true,
    effectiveFrom: todayStr(),
    effectiveTo: addDaysStr(365),
    remark: '',
    items: [],
  })
  addLine()
  dialogVisible.value = true
}

async function openEdit(row: SalPriceList) {
  const detail = await getPriceList(row.id)
  editingId.value = detail.id
  Object.assign(form, {
    name: detail.name || '',
    customerId: detail.customerId || '',
    priceLevel: detail.priceLevel || '',
    currencyCode: detail.currencyCode || 'CNY',
    taxIncluded: detail.taxIncluded,
    effectiveFrom: formatDate(detail.effectiveFrom),
    effectiveTo: detail.effectiveTo ? formatDate(detail.effectiveTo) : '',
    remark: detail.remark || '',
    items: (detail.items || []).map((it) => ({
      itemId: it.itemId,
      unitId: it.unitId,
      minQty: String(it.minQty || '1'),
      price: String(it.price || '0'),
      priceWithTax: String(it.priceWithTax || '0'),
      floorPrice: String(it.floorPrice || '0'),
      floorPriceWithTax: String(it.floorPriceWithTax || '0'),
      taxRate: String(it.taxRate || '13'),
      remark: it.remark || '',
    })),
  })
  dialogVisible.value = true
}

async function submitForm() {
  if (!form.customerId && !form.priceLevel) {
    ElMessage.warning('请指定专属客户或客户价格等级')
    return
  }
  saving.value = true
  try {
    const payload = {
      ...form,
      customerId: form.customerId || null,
      effectiveFrom: `${form.effectiveFrom}T00:00:00Z`,
      effectiveTo: form.effectiveTo ? `${form.effectiveTo}T00:00:00Z` : null,
    }
    if (editingId.value) {
      await updatePriceList(editingId.value, payload)
    } else {
      await createPriceList(payload)
    }
    ElMessage.success('保存成功')
    dialogVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: SalPriceList) {
  await auditPriceList(row.id)
  ElMessage.success('审核成功')
  refresh()
}

async function handleUnaudit(row: SalPriceList) {
  await unauditPriceList(row.id)
  ElMessage.success('已反审核')
  refresh()
}

async function handleDelete(row: SalPriceList) {
  await ElMessageBox.confirm(`确认删除销售价目表 ${row.billNo}？`, '删除确认', { type: 'warning' })
  await deletePriceList(row.id)
  ElMessage.success('已删除')
  refresh()
}

async function handleExport() {
  await exportProvider('sal.price_list', { docStatus: query.docStatus || '' })
  ElMessage.success('导出任务已提交，完成后可在「附件管理」下载')
}

const detailVisible = ref(false)
const detailLoading = ref(false)
const currentDetail = ref<SalPriceList | null>(null)
async function openDetail(row: SalPriceList) {
  detailVisible.value = true
  detailLoading.value = true
  try {
    currentDetail.value = await getPriceList(row.id)
  } finally {
    detailLoading.value = false
  }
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
        <el-form-item label="单号/名称">
          <el-input v-model="query.billNo" placeholder="单号或名称" clearable style="width: 170px" />
        </el-form-item>
        <el-form-item label="客户">
          <el-select v-model="query.customerId" clearable filterable placeholder="全部" style="width: 170px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="价格等级">
          <el-input v-model="query.priceLevel" placeholder="如 VIP/A" clearable style="width: 110px" />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.docStatus" clearable placeholder="全部" style="width: 110px">
            <el-option v-for="o in DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
          <el-button v-perm="'sal:price_list:add'" type="success" @click="openCreate">新增价目表</el-button>
          <el-button v-perm="'sal:price_list:import'" @click="impexpVisible = true">导入</el-button>
          <el-button v-perm="'sal:price_list:export'" @click="handleExport">导出</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <el-table v-loading="loading" :data="rows" border stripe>
        <el-table-column prop="billNo" label="价目表编号" width="160">
          <template #default="{ row }">
            <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
          </template>
        </el-table-column>
        <el-table-column prop="name" label="名称" min-width="150" />
        <el-table-column label="适用对象" min-width="160">
          <template #default="{ row }">
            <span v-if="row.customerName">客户：{{ row.customerName }}</span>
            <el-tag v-else size="small" type="primary">等级：{{ row.priceLevel }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="currencyCode" label="币种" width="80" />
        <el-table-column label="有效区间" width="195">
          <template #default="{ row }">{{ formatDate(row.effectiveFrom) }} ~ {{ row.effectiveTo ? formatDate(row.effectiveTo) : '长期' }}</template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).type" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="250" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row)">详情</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:price_list:edit'" link type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:price_list:audit'" link type="success" @click="handleAudit(row)">审核</el-button>
            <el-button v-if="row.docStatus === 'approved'" v-perm="'sal:price_list:unaudit'" link type="warning" @click="handleUnaudit(row)">反审核</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:price_list:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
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

    <el-dialog v-model="dialogVisible" :title="editingId ? '编辑销售价目表' : '新增销售价目表'" width="980px" destroy-on-close>
      <el-form :model="form" label-width="95px">
        <el-row :gutter="12">
          <el-col :span="8"><el-form-item label="价目表名称"><el-input v-model="form.name" /></el-form-item></el-col>
          <el-col :span="8">
            <el-form-item label="专属客户">
              <el-select v-model="form.customerId" clearable filterable placeholder="留空则按等级" style="width: 100%">
                <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="8"><el-form-item label="价格等级"><el-input v-model="form.priceLevel" placeholder="如 VIP/STANDARD" /></el-form-item></el-col>
          <el-col :span="8">
            <el-form-item label="生效日期" required>
              <el-date-picker v-model="form.effectiveFrom" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="失效日期">
              <el-date-picker v-model="form.effectiveTo" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="8"><el-form-item label="含税录入"><el-switch v-model="form.taxIncluded" /></el-form-item></el-col>
        </el-row>
      </el-form>
      <div class="mb-2 flex justify-between items-center">
        <span class="font-medium">价目明细（支持底价控制）</span>
        <el-button size="small" type="primary" plain @click="addLine">+ 添加行</el-button>
      </div>
      <el-table :data="form.items" border size="small">
        <el-table-column label="物料" min-width="190">
          <template #default="{ row }">
            <el-select v-model="row.itemId" filterable size="small" style="width: 100%" @change="onItemChange(row)">
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="起订量" width="90"><template #default="{ row }"><el-input v-model="row.minQty" size="small" /></template></el-table-column>
        <el-table-column :label="form.taxIncluded ? '含税售价' : '未税售价'" width="115">
          <template #default="{ row }">
            <el-input v-if="form.taxIncluded" v-model="row.priceWithTax" size="small" />
            <el-input v-else v-model="row.price" size="small" />
          </template>
        </el-table-column>
        <el-table-column :label="form.taxIncluded ? '含税底价' : '未税底价'" width="115">
          <template #default="{ row }">
            <el-input v-if="form.taxIncluded" v-model="row.floorPriceWithTax" size="small" />
            <el-input v-else v-model="row.floorPrice" size="small" />
          </template>
        </el-table-column>
        <el-table-column label="税率%" width="80"><template #default="{ row }"><el-input v-model="row.taxRate" size="small" /></template></el-table-column>
        <el-table-column label="" width="60">
          <template #default="{ $index }"><el-button link type="danger" size="small" @click="form.items.splice($index, 1)">删</el-button></template>
        </el-table-column>
      </el-table>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submitForm">保存</el-button>
      </template>
    </el-dialog>

    <el-drawer v-model="detailVisible" :title="`销售价目表详情 ${currentDetail?.billNo || ''}`" size="76%" destroy-on-close>
      <div v-loading="detailLoading" class="space-y-4">
        <el-descriptions v-if="currentDetail" :column="3" border size="small">
          <el-descriptions-item label="价目表编号">{{ currentDetail.billNo }}</el-descriptions-item>
          <el-descriptions-item label="名称">{{ currentDetail.name || '-' }}</el-descriptions-item>
          <el-descriptions-item label="适用对象">
            {{ currentDetail.customerName ? `客户：${currentDetail.customerName}` : `等级：${currentDetail.priceLevel || '-'}` }}
          </el-descriptions-item>
          <el-descriptions-item label="币种">{{ currentDetail.currencyCode || 'CNY' }}</el-descriptions-item>
          <el-descriptions-item label="有效区间">
            {{ formatDate(currentDetail.effectiveFrom) }} ~ {{ currentDetail.effectiveTo ? formatDate(currentDetail.effectiveTo) : '长期' }}
          </el-descriptions-item>
          <el-descriptions-item label="审批状态">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, currentDetail.docStatus).type" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, currentDetail.docStatus).label }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="含税录入">{{ currentDetail.taxIncluded ? '是' : '否' }}</el-descriptions-item>
          <el-descriptions-item label="备注" :span="2">{{ currentDetail.remark || '-' }}</el-descriptions-item>
        </el-descriptions>

        <el-table :data="currentDetail?.items || []" border size="small">
          <el-table-column prop="lineNo" label="#" width="45" />
          <el-table-column label="物料" min-width="180">
            <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
          </el-table-column>
          <el-table-column label="起订量" width="90" align="right"><template #default="{ row }">{{ formatQty(row.minQty) }}</template></el-table-column>
          <el-table-column label="未税售价" width="105" align="right"><template #default="{ row }">{{ formatPrice(row.price) }}</template></el-table-column>
          <el-table-column label="含税售价" width="105" align="right"><template #default="{ row }">{{ formatPrice(row.priceWithTax) }}</template></el-table-column>
          <el-table-column label="未税底价" width="105" align="right"><template #default="{ row }">{{ formatPrice(row.floorPrice) }}</template></el-table-column>
          <el-table-column label="含税底价" width="105" align="right"><template #default="{ row }">{{ formatPrice(row.floorPriceWithTax) }}</template></el-table-column>
          <el-table-column label="税率%" width="75" align="right"><template #default="{ row }">{{ row.taxRate || 0 }}%</template></el-table-column>
        </el-table>

        <DocAuditInfo :doc="currentDetail" />
      </div>
    </el-drawer>

    <ImpExpDialog v-model="impexpVisible" provider-key="sal.price_list" title="销售价目表导入" @imported="refresh" />
  </div>
</template>
