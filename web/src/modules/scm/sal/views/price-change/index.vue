<script setup lang="ts">
import { onActivated, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  DocTraceDrawer,
  ListPageLayout,
  unifiedStatusMeta,
  useColumnConfig,
  type ColumnDef,
} from '@/erp-kit'
import {
  deletePriceChange,
  listPriceChanges,
  submitPriceChange,
  type SalPriceChange,
} from '../../api'

const STATUS_OPTIONS = buildUnifiedStatusOptions({ done: '已生效' }, ['draft', 'pending', 'rejected', 'done'])
const route = useRoute()
const router = useRouter()

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalPriceChange>(listPriceChanges, { priceListBillNo: '', status: '' })

function openCreate(prefillPriceListId = '') {
  router.push({
    path: '/sal/price-change/edit',
    query: prefillPriceListId ? { priceListId: prefillPriceListId } : undefined,
  })
}

function openDetail(row: SalPriceChange, mode: 'view' | 'edit' = 'view') {
  router.push({
    path: '/sal/price-change/edit',
    query: mode === 'view' ? { id: row.id, mode: 'view' } : { id: row.id },
  })
}

async function handleSubmit(row: SalPriceChange) {
  await ElMessageBox.confirm(`确认提交销售价目变更单「${row.billNo}」审批？审批通过后将自动反写目标价目表，且不可反审核。`, '提交审批确认')
  await submitPriceChange(row.id)
  ElMessage.success('已提交审批')
  refresh()
}

async function handleDelete(row: SalPriceChange) {
  await ElMessageBox.confirm(`确认删除草稿价目变更单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deletePriceChange(row.id)
  ElMessage.success('已删除')
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalPriceChange) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', label: '变更单号', locked: true },
  { key: 'priceListBillNo', label: '目标价目表' },
  { key: 'changeSeq', label: '变更次序' },
  { key: 'target', label: '适用对象' },
  { key: 'changeReason', label: '变更原因' },
  { key: 'status', label: '状态' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('sal.price_change.list', listColumnDefs)

let firstActivation = true
onMounted(() => {
  const plId = typeof route.query.priceListId === 'string' ? route.query.priceListId : ''
  if (plId) {
    router.replace({ path: '/sal/price-change/edit', query: { priceListId: plId } })
    return
  }
  refresh()
})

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
        <el-form-item label="单号">
          <el-input v-model="query.priceListBillNo" placeholder="变更单号 / 价目表号" clearable style="width: 200px" @keyup.enter="search" />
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
      <el-button v-perm="'sal:price_change:add'" type="primary" :icon="Plus" @click="openCreate()">新建销售价目变更</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="变更单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('priceListBillNo')" prop="priceListBillNo" label="目标价目表" width="160">
        <template #default="{ row }">
          <el-link type="primary" @click="router.push({ path: '/sal/price-list', query: { billNo: row.priceListBillNo } })">{{ row.priceListBillNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeSeq')" prop="changeSeq" label="次序" width="80" align="center">
        <template #default="{ row }">第 {{ row.changeSeq }} 次</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('target')" label="适用对象" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.customerName">客户：{{ row.customerName }}</span>
          <el-tag v-else size="small" type="primary">等级：{{ row.priceLevel }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeReason')" prop="changeReason" label="变更原因" min-width="180" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('status')" label="状态" width="100" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="220" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="openDetail(row, 'view')">详情</el-button>
          <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:price_change:edit'" link type="primary" @click="openDetail(row, 'edit')">编辑</el-button>
          <el-button v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'" v-perm="'sal:price_change:submit'" link type="primary" @click="handleSubmit(row)">提交审批</el-button>
          <el-button link type="primary" @click="openTrace(row)">追溯</el-button>
          <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:price_change:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <DocTraceDrawer v-model="traceVisible" bill-type="sal_price_change" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
