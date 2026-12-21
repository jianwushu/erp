<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  ImpExpDialog,
  ListPageLayout,
  unifiedStatusMeta,
  useColumnConfig,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'
import { exportProvider } from '@/modules/platform/api'
import {
  closePriceList,
  deletePriceList,
  formatDate,
  listPriceLists,
  listSalOrgOptions,
  submitPriceList,
  type SalCustomerOption,
  type SalPriceList,
} from '../../api'

const STATUS_OPTIONS = buildUnifiedStatusOptions({ approved: '已生效', closed: '已截止' }, ['draft', 'pending', 'rejected', 'approved', 'closed'])
const router = useRouter()
const customers = ref<SalCustomerOption[]>([])

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalPriceList>(listPriceLists, { billNo: '', customerId: '', priceLevel: '', status: '' })

async function loadRefs() {
  const orgRes = await listSalOrgOptions().catch(() => ({
    users: [],
    depts: [],
    customers: [],
    taxRates: [],
    currencies: [],
    paymentTerms: [],
    items: [],
    warehouses: [],
    locations: [],
  }))
  customers.value = orgRes?.customers || []
}

const impexpVisible = ref(false)

function openDetail(row: SalPriceList) {
  router.push({ path: '/sal/price-list/edit', query: { id: row.id, mode: 'view' } })
}

async function handleSubmit(row: SalPriceList) {
  await ElMessageBox.confirm(`确认提交销售价目表「${row.billNo}」审批？`, '提交审批')
  const res = await submitPriceList(row.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批' : '无审批流，已直接审核通过')
  refresh()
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
}

function goPriceChange(row: SalPriceList) {
  router.push({ path: '/sal/price-change/edit', query: { priceListId: row.id } })
}

async function handleDelete(row: SalPriceList) {
  await ElMessageBox.confirm(`确认删除草稿销售价目表「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deletePriceList(row.id)
  ElMessage.success('已删除')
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

function openCreate() {
  router.push('/sal/price-list/edit')
}

function goEdit(row: SalPriceList) {
  router.push({ path: '/sal/price-list/edit', query: { id: row.id } })
}

function triggerRowAction(row: SalPriceList, key: RowActionKey) {
  switch (key) {
    case 'edit':
      goEdit(row)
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

let firstActivation = true
onMounted(() => {
  loadRefs()
  refresh()
})

// 从专属编辑页保存返回或切回列表页签时刷新列表（首次激活跳过，避免与 onMounted 重复请求）
onActivated(() => {
  if (firstActivation) {
    firstActivation = false
    return
  }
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
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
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
            <el-button link type="primary" @click="openDetail(row)">详情</el-button>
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
      <ImpExpDialog v-model="impexpVisible" provider-key="sal.price_list" title="导入销售价目表" @imported="refresh" />
    </template>
  </ListPageLayout>
</template>
