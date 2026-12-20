<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  calcDocPricing,
  calcUnitPricePair,
  DocColumnSelector,
  DocFormDrawer,
  ImpExpDialog,
  ListPageLayout,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
  type DocTotalItem,
} from '@/erp-kit'
import {
  listItems,
  unwrapList,
  type MdmItem,
} from '@/modules/mdm/api'
import { exportProvider } from '@/modules/platform/api'
import {
  addDaysStr,
  closePriceList,
  createPriceList,
  deletePriceList,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getPriceList,
  listPriceLists,
  listSalOrgOptions,
  submitPriceList,
  todayStr,
  updatePriceList,
  type SalCustomerOption,
  type SalPriceList,
} from '../../api'

const STATUS_OPTIONS = buildUnifiedStatusOptions({ approved: '已生效', closed: '已截止' }, ['draft', 'pending', 'rejected', 'approved', 'closed'])
const router = useRouter()
const { canViewSalPrice } = useFieldPerm()
const customers = ref<SalCustomerOption[]>([])
const items = ref<MdmItem[]>([])
const itemMap = computed(() => new Map(items.value.map((it) => [it.id, it])))

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalPriceList>(listPriceLists, { billNo: '', customerId: '', priceLevel: '', status: '' })

async function loadRefs() {
  const [iRes, orgRes] = await Promise.all([
    listItems({ page: 1, pageSize: 500 }),
    listSalOrgOptions().catch(() => ({ users: [], depts: [], customers: [], taxRates: [], currencies: [], paymentTerms: [], items: [], warehouses: [], locations: [] })),
  ])
  customers.value = orgRes?.customers || []
  items.value = unwrapList<MdmItem>(iRes)
}

const {
  columns: lineColumns,
  presets: linePresets,
  visibleKeys: lineVisibleKeys,
  activePresetKey: lineActivePreset,
  isVisible: isColVisible,
  applyPreset: applyLinePreset,
  resetColumns: resetLineColumns,
} = useColumnConfig(
  'sal_price_list_lines',
  [
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'minQty', label: '起订量', group: '核心字段', defaultVisible: true },
    { key: 'price', label: '未税售价', group: '价税财务', defaultVisible: true },
    { key: 'priceWithTax', label: '含税售价', group: '价税财务', defaultVisible: true },
    { key: 'taxRate', label: '税率(%)', group: '价税财务', defaultVisible: true },
    { key: 'floorPrice', label: '未税底价', group: '底价控制', defaultVisible: true },
    { key: 'floorPriceWithTax', label: '含税底价', group: '底价控制', defaultVisible: false },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'minQty', 'priceWithTax', 'floorPrice'] },
    { key: 'floor', label: '底价控制', keys: ['item', 'minQty', 'price', 'floorPrice', 'floorPriceWithTax'] },
  ],
)

interface FormLine {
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

const drawerVisible = ref(false)
const drawerLoading = ref(false)
const drawerMode = ref<'create' | 'edit' | 'view'>('create')
const impexpVisible = ref(false)
const saving = ref(false)
const editingId = ref('')
const currentDetail = ref<SalPriceList | null>(null)

const form = reactive({
  name: '',
  customerId: '',
  priceLevel: '',
  currencyCode: 'CNY',
  taxIncluded: true,
  effectiveFrom: todayStr(),
  effectiveTo: addDaysStr(365),
  remark: '',
  items: [] as FormLine[],
})


function emptyLine(): FormLine {
  return {
    itemId: '',
    unitId: '',
    minQty: '1',
    price: '0',
    priceWithTax: '0',
    floorPrice: '0',
    floorPriceWithTax: '0',
    taxRate: '13',
    remark: '',
  }
}

function onItemChange(line: FormLine) {
  const it = itemMap.value.get(line.itemId)
  if (it) {
    line.unitId = it.baseUnitId
    // 物料主档参考销售价统一为未税口径，按税率同步反算含税售价
    if (!Number(line.price) && !Number(line.priceWithTax) && it.refSalPrice) {
      const pair = calcUnitPricePair(it.refSalPrice, 0, line.taxRate || '13', false)
      line.price = pair.price
      line.priceWithTax = pair.priceWithTax
    }
  }
}

function onTaxModeChange(_next: boolean, prev: boolean) {
  syncPricesOnTaxModeChange(form.items, prev, { qtyKey: 'minQty', priceKey: 'price', priceWithTaxKey: 'priceWithTax', taxRateKey: 'taxRate' })
  syncPricesOnTaxModeChange(form.items, prev, { qtyKey: 'minQty', priceKey: 'floorPrice', priceWithTaxKey: 'floorPriceWithTax', taxRateKey: 'taxRate' })
}

function floorPair(row: FormLine) {
  return calcUnitPricePair(row.floorPrice, row.floorPriceWithTax, row.taxRate || '0', form.taxIncluded)
}

function openCreate() {
  drawerMode.value = 'create'
  editingId.value = ''
  currentDetail.value = null
  Object.assign(form, {
    name: '',
    customerId: '',
    priceLevel: '',
    currencyCode: 'CNY',
    taxIncluded: true,
    effectiveFrom: todayStr(),
    effectiveTo: addDaysStr(365),
    remark: '',
    items: [emptyLine()],
  })
  drawerVisible.value = true
}

async function openDetail(row: SalPriceList, mode: 'edit' | 'view') {
  drawerMode.value = mode
  editingId.value = row.id
  drawerVisible.value = true
  drawerLoading.value = true
  try {
    const detail = await getPriceList(row.id)
    currentDetail.value = detail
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
    if (!form.items.length) form.items.push(emptyLine())
  } finally {
    drawerLoading.value = false
  }
}

const localPricing = computed(() => {
  try {
    return calcDocPricing({
      taxIncluded: form.taxIncluded,
      exchangeRate: '1',
      lines: form.items.map((l) => ({
        qty: l.minQty || '0',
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

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '计价口径', value: form.taxIncluded ? '含税' : '未税' },
  ]
  if (canViewSalPrice.value && localPricing.value) {
    arr.push(
      { label: '参考未税合计', value: `¥${formatMoney(localPricing.value.amount)}` },
      { label: '参考价税合计', value: `¥${formatMoney(localPricing.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
})

async function handleSave() {
  if (!form.customerId && !form.priceLevel) {
    ElMessage.warning('请指定专属客户或客户价格等级')
    return
  }
  const validLines = form.items.filter((l) => l.itemId)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效价目明细')
    return
  }
  saving.value = true
  try {
    const payload = {
      name: form.name,
      customerId: form.customerId || null,
      priceLevel: form.priceLevel,
      currencyCode: form.currencyCode,
      taxIncluded: form.taxIncluded,
      effectiveFrom: `${form.effectiveFrom}T00:00:00Z`,
      effectiveTo: form.effectiveTo ? `${form.effectiveTo}T00:00:00Z` : null,
      remark: form.remark,
      items: validLines.map((l) => ({
        itemId: l.itemId,
        unitId: l.unitId || undefined,
        minQty: l.minQty || '1',
        price: l.price || '0',
        taxRate: l.taxRate || '0',
        priceWithTax: l.priceWithTax || '0',
        floorPrice: l.floorPrice || '0',
        floorPriceWithTax: l.floorPriceWithTax || '0',
        remark: l.remark,
      })),
    }
    if (drawerMode.value === 'create') {
      await createPriceList(payload)
      ElMessage.success('销售价目表创建成功')
    } else {
      await updatePriceList(editingId.value, payload)
      ElMessage.success('销售价目表已更新')
    }
    drawerVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function reloadCurrentIfOpen(id: string) {
  if (drawerVisible.value && currentDetail.value?.id === id) {
    await openDetail(currentDetail.value, 'view')
  }
}

async function handleSubmit(row: SalPriceList) {
  await ElMessageBox.confirm(`确认提交销售价目表「${row.billNo}」审批？`, '提交审批')
  const res = await submitPriceList(row.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批' : '无审批流，已直接审核通过')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleClose(row: SalPriceList) {
  const { value } = await ElMessageBox.prompt(
    '销售价目表审核后不支持反审核；局部调价请发起「价目变更单」，整表到期请手动截止并新建下期价目表。',
    `截止销售价目表 ${row.billNo}`,
    { inputPlaceholder: '截止原因（选填）' },
  )
  await closePriceList(row.id, value || '')
  ElMessage.success('价目表已截止')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

function goPriceChange(row: SalPriceList) {
  router.push({ path: '/sal/price-change', query: { priceListId: row.id } })
}

async function handleDelete(row: SalPriceList) {
  await ElMessageBox.confirm(`确认删除草稿销售价目表「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deletePriceList(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentDetail.value?.id === row.id) drawerVisible.value = false
  refresh()
}

async function handleExport() {
  await exportProvider('sal.price_list', { status: query.status || '' })
  ElMessage.success('导出任务已完成')
}

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', label: '价目表编号', locked: true },
  { key: 'name', label: '名称' },
  { key: 'target', label: '适用对象' },
  { key: 'currencyCode', label: '币种' },
  { key: 'taxIncluded', label: '计价口径' },
  { key: 'effectiveRange', label: '有效区间' },
  { key: 'status', label: '状态' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('sal.price_list.list', listColumnDefs)

type RowActionKey = 'edit' | 'submit' | 'change' | 'close' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: SalPriceList): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (row.docStatus === 'draft' && hasPerm('sal:price_list:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('sal:price_list:submit')) {
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  if (row.docStatus === 'approved' && !row.closed && hasPerm('sal:price_change:add')) {
    candidates.push({ key: 'change', label: '调价变更', type: 'primary' })
  }
  if (row.docStatus === 'approved' && !row.closed && hasPerm('sal:price_list:close')) {
    candidates.push({ key: 'close', label: '截止', type: 'warning' })
  }
  if (row.docStatus === 'draft' && hasPerm('sal:price_list:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'change', 'close']
  const primaryIdx = candidates.findIndex((item) => primaryOrder.includes(item.key))
  const primary = primaryIdx >= 0 ? candidates.splice(primaryIdx, 1)[0] : null

  if (candidates.length === 1) {
    return { primary, inlineExtra: candidates[0], more: [] }
  }
  return { primary, inlineExtra: null, more: candidates }
}

const rowActionMap = computed(() => {
  const map = new Map<string, ReturnType<typeof getRowActionLayout>>()
  for (const r of rows.value) {
    map.set(r.id, getRowActionLayout(r))
  }
  return map
})

function rowActionsOf(row: SalPriceList) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: SalPriceList, key: RowActionKey) {
  switch (key) {
    case 'edit':
      void openDetail(row, 'edit')
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'change':
      goPriceChange(row)
      break
    case 'close':
      void handleClose(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: SalPriceList, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

onMounted(() => {
  loadRefs()
  refresh()
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="listColumnDefs"
    :total="total"
    @refresh="refresh"
    @page-change="refresh"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item label="单号/名称">
          <el-input v-model="query.billNo" placeholder="单号或名称" clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="客户">
          <el-select v-model="query.customerId" clearable filterable placeholder="全部" style="width: 170px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="价格等级">
          <el-input v-model="query.priceLevel" placeholder="如 VIP/A" clearable style="width: 110px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 120px">
            <el-option v-for="o in STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'sal:price_list:add'" type="primary" :icon="Plus" @click="openCreate">新建销售价目表</el-button>
      <el-button v-perm="'sal:price_list:import'" :icon="Upload" @click="impexpVisible = true">导入</el-button>
      <el-button v-perm="'sal:price_list:export'" :icon="Download" @click="handleExport">导出</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="价目表编号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('name')" prop="name" label="名称" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('target')" label="适用对象" min-width="170" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.customerName">客户：{{ row.customerName }}</span>
          <el-tag v-else size="small" type="primary">等级：{{ row.priceLevel }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('currencyCode')" prop="currencyCode" label="币种" width="80" align="center" />
      <el-table-column v-if="isListColVisible('taxIncluded')" label="计价口径" width="90" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="row.taxIncluded ? 'success' : 'info'">{{ row.taxIncluded ? '含税' : '未税' }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('effectiveRange')" label="有效区间" min-width="195">
        <template #default="{ row }">
          {{ formatDate(row.effectiveFrom) }} ~ {{ row.effectiveTo ? formatDate(row.effectiveTo) : '长期' }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" label="状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row, 'view')">详情</el-button>
            <el-button
              v-if="rowActionsOf(row).primary"
              link
              :type="rowActionsOf(row).primary!.type"
              @click="triggerRowAction(row, rowActionsOf(row).primary!.key)"
            >
              {{ rowActionsOf(row).primary!.label }}
            </el-button>
            <el-button
              v-if="rowActionsOf(row).inlineExtra"
              link
              :type="rowActionsOf(row).inlineExtra!.type"
              @click="triggerRowAction(row, rowActionsOf(row).inlineExtra!.key)"
            >
              {{ rowActionsOf(row).inlineExtra!.label }}
            </el-button>
            <el-dropdown
              v-if="rowActionsOf(row).more.length"
              trigger="click"
              @command="handleMoreCommand(row, $event)"
            >
              <el-button link type="primary">
                更多<el-icon class="el-icon--right"><ArrowDown /></el-icon>
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item
                    v-for="act in rowActionsOf(row).more"
                    :key="act.key"
                    :command="act.key"
                    :divided="act.divided"
                    :style="act.danger ? { color: 'var(--el-color-danger)' } : undefined"
                  >
                    {{ act.label }}
                  </el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <DocFormDrawer
      v-model="drawerVisible"
      title="销售价目表"
      :mode="drawerMode"
      :loading="drawerLoading"
      bill-type="sal_price_list"
      :bill-id="currentDetail?.id || ''"
      :bill-no="currentDetail?.billNo || ''"
      :doc-status="currentDetail?.docStatus || ''"
      :closed="Boolean(currentDetail?.closed)"
      :close-reason="currentDetail?.closeReason || ''"
      :totals="totalBarItems"
      :audit-doc="currentDetail"
      :show-trace-tab="true"
      size="90%"
    >
      <template #toolbar>
        <template v-if="drawerMode !== 'view'">
          <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        </template>
        <template v-else-if="currentDetail">
          <el-button v-if="currentDetail.docStatus === 'draft'" v-perm="'sal:price_list:edit'" size="small" type="primary" plain @click="drawerMode = 'edit'">编辑</el-button>
          <el-button
            v-if="currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected'"
            v-perm="'sal:price_list:submit'"
            size="small"
            type="primary"
            @click="handleSubmit(currentDetail)"
          >
            提交审批
          </el-button>
          <el-button
            v-if="currentDetail.docStatus === 'approved' && !currentDetail.closed"
            v-perm="'sal:price_change:add'"
            size="small"
            type="primary"
            plain
            @click="drawerVisible = false; goPriceChange(currentDetail)"
          >
            发起价目变更
          </el-button>
          <el-button
            v-if="currentDetail.docStatus === 'approved' && !currentDetail.closed"
            v-perm="'sal:price_list:close'"
            size="small"
            type="warning"
            plain
            @click="handleClose(currentDetail)"
          >
            截止价目表
          </el-button>
          <el-button v-if="currentDetail.docStatus === 'draft'" v-perm="'sal:price_list:remove'" size="small" type="danger" plain @click="handleDelete(currentDetail)">
            删除
          </el-button>
        </template>
      </template>

      <template #header>
        <el-form :model="form" label-width="84px" size="small" :disabled="drawerMode === 'view'">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
            <el-form-item label="价目表名称">
              <el-input v-model="form.name" placeholder="如 2026 年 VIP 客户价" />
            </el-form-item>
            <el-form-item label="专属客户">
              <el-select v-model="form.customerId" clearable filterable placeholder="留空则按等级" style="width: 100%">
                <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="客户价格等级">
              <el-input v-model="form.priceLevel" placeholder="如 VIP / A / B" :disabled="Boolean(form.customerId)" />
            </el-form-item>
            <el-form-item label="币种">
              <el-input v-model="form.currencyCode" />
            </el-form-item>
            <el-form-item label="生效日期">
              <el-date-picker v-model="form.effectiveFrom" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
            <el-form-item label="失效日期">
              <el-date-picker v-model="form.effectiveTo" type="date" value-format="YYYY-MM-DD" clearable style="width: 100%" />
            </el-form-item>
            <el-form-item label="计价口径">
              <TaxModeSwitch v-model="form.taxIncluded" :disabled="drawerMode === 'view'" label="" @change="onTaxModeChange" />
            </el-form-item>
            <el-form-item label="整单备注">
              <el-input v-model="form.remark" placeholder="备注说明" />
            </el-form-item>
          </div>
        </el-form>
      </template>

      <template #detail-toolbar>
        <div class="flex items-center gap-2">
          <el-button v-if="drawerMode !== 'view'" size="small" type="primary" plain @click="form.items.push(emptyLine())">
            + 添加明细行
          </el-button>
          <span class="text-xs text-gray-500">维护标准售价与最低限价（底价），录单低于底价将标红并触发特批</span>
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
        <el-table-column label="物料" min-width="200">
          <template #default="{ row }">
            <el-select v-model="row.itemId" filterable placeholder="选择物料" :disabled="drawerMode === 'view'" style="width: 100%" @change="onItemChange(row)">
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('minQty')" label="起订量" width="100" align="right">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.minQty" size="small" />
            <span v-else class="tabular-nums">{{ formatQty(row.minQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('price')" label="未税售价" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!form.taxIncluded && drawerMode !== 'view'" v-model="row.price" size="small" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('priceWithTax')" label="含税售价" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="form.taxIncluded && drawerMode !== 'view'" v-model="row.priceWithTax" size="small" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="80" align="right">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.taxRate" size="small" />
            <span v-else class="tabular-nums">{{ row.taxRate }}%</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('floorPrice')" label="未税底价" width="115" align="right">
          <template #default="{ row }">
            <el-input v-if="!form.taxIncluded && drawerMode !== 'view'" v-model="row.floorPrice" size="small" />
            <span v-else class="tabular-nums text-red-600">{{ formatPrice(floorPair(row).price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('floorPriceWithTax')" label="含税底价" width="115" align="right">
          <template #default="{ row }">
            <el-input v-if="form.taxIncluded && drawerMode !== 'view'" v-model="row.floorPriceWithTax" size="small" />
            <span v-else class="tabular-nums text-gray-600">{{ formatPrice(floorPair(row).priceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="130">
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
    </DocFormDrawer>

    <ImpExpDialog v-model="impexpVisible" provider-key="sal.price_list" title="导入销售价目表" @imported="refresh" />
    </template>
  </ListPageLayout>
</template>
