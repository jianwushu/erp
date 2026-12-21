<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  DocTraceDrawer,
  ListPageLayout,
  toRfc3339Date,
  buildUnifiedStatusOptions,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'
import { useBillNoQuery } from '../../../components/useBillNoQuery'
import {
  addDaysStr,
  closeRequisition,
  deleteRequisition,
  formatDate,
  formatDateTime,
  formatMoney,
  formatQty,
  listPurOrgOptions,
  listRequisitions,
  metaOf,
  pushRequisitionToOrder,
  pushRequisitionToRFQ,
  reopenRequisition,
  SOURCE_CHANNEL_OPTIONS,
  submitRequisition,
  toNumber,
  unauditRequisition,
  type PurOrgDept,
  type PurRequisition,
  type PurSupplierOption,
} from '../../api'

const route = useRoute()
const router = useRouter()
const { canViewPurEstPrice } = useFieldPerm()

const suppliers = ref<PurSupplierOption[]>([])
const orgDepts = ref<PurOrgDept[]>([])

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  PurRequisition,
  {
    billNo: string
    deptId: string
    applicantKeyword: string
    status: string
  }
>(listRequisitions, {
  billNo: '',
  deptId: '',
  applicantKeyword: '',
  status: '',
})

const REQUISITION_STATUS_OPTIONS = buildUnifiedStatusOptions({
  approved: '待下单',
  in_progress: '部分转单',
  done: '已转订单',
})

/** 仍有剩余可下推量且处于待下单/部分转单的申请单允许下推采购订单。 */
function canPushRequisition(req?: PurRequisition | null): boolean {
  return Boolean(
    req &&
      (req.status === 'approved' || req.status === 'in_progress') &&
      toNumber(req.remainQty) > 0,
  )
}

/** 尚未全部转单且未关闭的申请单允许手工关闭（待下单、部分转单）。 */
function canCloseRequisition(req?: PurRequisition | null): boolean {
  return Boolean(req && (req.status === 'approved' || req.status === 'in_progress'))
}

function openCreate() {
  void router.push('/pur/requisition/edit')
}

function openDetail(row: PurRequisition, readonly: boolean) {
  void router.push({
    path: '/pur/requisition/edit',
    query: readonly ? { id: row.id, mode: 'view' } : { id: row.id },
  })
}

async function handleSubmit(row: PurRequisition) {
  await ElMessageBox.confirm(
    `确认提交采购申请单「${row.billNo}」审批？提交后将按审批流规则流转给对应审批人。`,
    '提交审批',
    { type: 'warning' },
  )
  const res = await submitRequisition(row.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  await load()
}

async function handleUnaudit(row: PurRequisition) {
  await ElMessageBox.confirm(`确认反审核采购申请单「${row.billNo}」？`, '反审核确认', {
    type: 'warning',
  })
  await unauditRequisition(row.id)
  ElMessage.success('反审核成功')
  await load()
}

async function handleClose(row: PurRequisition) {
  const { value } = await ElMessageBox.prompt(
    `确认关闭采购申请单「${row.billNo}」？关闭后剩余数量将不可再下推询价或订单，之后可在详情中重新打开。`,
    '关闭确认',
    {
      inputPlaceholder: '请输入关闭原因（可选）',
      confirmButtonText: '确认关闭',
      cancelButtonText: '取消',
      type: 'warning',
    },
  )
  await closeRequisition(row.id, { reason: value || '' })
  ElMessage.success('采购申请单已关闭')
  await load()
}

async function handleReopen(row: PurRequisition) {
  await ElMessageBox.confirm(
    `确认重新打开采购申请单「${row.billNo}」？重新打开后剩余数量可继续下推询价或订单。`,
    '重新打开确认',
    { confirmButtonText: '重新打开', cancelButtonText: '取消', type: 'warning' },
  )
  await reopenRequisition(row.id)
  ElMessage.success('采购申请单已重新打开')
  await load()
}

async function handleDelete(row: PurRequisition) {
  await ElMessageBox.confirm(`确认删除草稿采购申请单「${row.billNo}」？`, '删除确认', {
    type: 'warning',
  })
  await deleteRequisition(row.id)
  ElMessage.success('已删除')
  await load()
}

// ==================== 一键下推采购订单 ====================
const pushVisible = ref(false)
const pushing = ref(false)
const pushTargetRow = ref<PurRequisition | null>(null)
const pushForm = reactive({
  supplierId: '',
  expectedDate: addDaysStr(7),
  remark: '',
})

function openPushOrder(row: PurRequisition) {
  pushTargetRow.value = row
  pushForm.supplierId = suppliers.value[0]?.id || ''
  pushForm.expectedDate = addDaysStr(7)
  pushForm.remark = `由采购申请 ${row.billNo} 下推生成`
  pushVisible.value = true
}

async function handlePushOrder() {
  if (!pushTargetRow.value) return
  if (!pushForm.supplierId) {
    ElMessage.warning('请选择供应商')
    return
  }
  pushing.value = true
  try {
    const po = await pushRequisitionToOrder(pushTargetRow.value.id, {
      supplierId: pushForm.supplierId,
      expectedDate: toRfc3339Date(pushForm.expectedDate),
      remark: pushForm.remark,
    })
    pushVisible.value = false
    await load()
    try {
      await ElMessageBox.confirm(
        `已生成采购订单「${po?.billNo || ''}」，是否立即前往采购订单页面？`,
        '下推成功',
        { confirmButtonText: '前往采购订单', cancelButtonText: '留在当前页', type: 'success' },
      )
      router.push({ path: '/pur/order', query: po?.billNo ? { billNo: po.billNo } : undefined })
    } catch {
      // 用户选择留在当前页
    }
  } finally {
    pushing.value = false
  }
}

// ==================== 追溯 ====================
const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurRequisition) {
  traceBillId.value = row.id
  traceVisible.value = true
}

async function loadOptions() {
  const orgRes = await listPurOrgOptions().catch(() => ({ depts: [], suppliers: [] }))
  suppliers.value = orgRes?.suppliers || []
  orgDepts.value = orgRes?.depts || []
}

useBillNoQuery(query, search)

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '申请单号', locked: true },
  { key: 'billDate', label: '申请日期' },
  { key: 'deptName', label: '需求部门' },
  { key: 'applicantName', label: '需求人' },
  { key: 'totalQty', label: '需求总量' },
  { key: 'estAmountWithTax', label: '预估含税金额' },
  { key: 'requiredDate', label: '需求日期' },
  { key: 'sourceChannel', label: '来源' },
  { key: 'status', label: '状态' },
  { key: 'changed', label: '变更' },
  { key: 'approvedAt', label: '审核时间' },
  { key: 'remark', label: '用途/备注' },
]

const listColumnDefs = allListColumns

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.requisition.list', allListColumns)

async function handlePushRFQ(row: PurRequisition) {
  const rfq = await pushRequisitionToRFQ(row.id, { title: `采购申请 ${row.billNo} 询价` })
  try {
    await ElMessageBox.confirm(
      `已生成采购询价单「${rfq?.billNo || ''}」，是否立即前往采购询价页面？`,
      '下推询价成功',
      { confirmButtonText: '前往询价单', cancelButtonText: '留在当前页', type: 'success' },
    )
    router.push(
      rfq?.id
        ? { path: '/pur/rfq/edit', query: { id: rfq.id, mode: 'view' } }
        : { path: '/pur/rfq' },
    )
  } catch {
    // 留在当前页
  }
}

type RowActionKey = 'edit' | 'submit' | 'push' | 'pushRfq' | 'unaudit' | 'close' | 'reopen' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurRequisition): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  const editable = row.status === 'draft' || row.status === 'rejected'
  if (editable && hasPerm('pur:requisition:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (editable && hasPerm('pur:requisition:submit')) {
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  if (canPushRequisition(row) && hasPerm('pur:requisition:push')) {
    candidates.push({ key: 'push', label: '下推订单', type: 'success' })
  }
  if (canPushRequisition(row) && hasPerm('pur:rfq:add')) {
    candidates.push({ key: 'pushRfq', label: '下推询价', type: 'primary' })
  }
  if (row.status === 'approved' && (row.execStatus || 'none') === 'none' && hasPerm('pur:requisition:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  if (canCloseRequisition(row) && hasPerm('pur:requisition:close')) {
    candidates.push({ key: 'close', label: '关闭', type: 'warning' })
  }
  if (row.status === 'closed' && hasPerm('pur:requisition:reopen')) {
    candidates.push({ key: 'reopen', label: '重新打开', type: 'primary' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if ((row.status === 'draft' || row.status === 'rejected') && hasPerm('pur:requisition:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'push', 'reopen']
  const primaryIdx = candidates.findIndex((item) => primaryOrder.includes(item.key))
  const primary = primaryIdx >= 0 ? candidates.splice(primaryIdx, 1)[0] : null

  if (candidates.length === 1) {
    return { primary, inlineExtra: candidates[0], more: [] }
  }
  return { primary, inlineExtra: null, more: candidates }
}

const rowActionMap = computed(() => {
  const map = new Map<string, ReturnType<typeof getRowActionLayout>>()
  for (const r of list.value) {
    map.set(r.id, getRowActionLayout(r))
  }
  return map
})

function rowActionsOf(row: PurRequisition) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(list, rowActionsOf)

function triggerRowAction(row: PurRequisition, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetail(row, false)
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'push':
      openPushOrder(row)
      break
    case 'pushRfq':
      void handlePushRFQ(row)
      break
    case 'unaudit':
      void handleUnaudit(row)
      break
    case 'close':
      void handleClose(row)
      break
    case 'reopen':
      void handleReopen(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: PurRequisition, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

let mountedDone = false
onMounted(async () => {
  if (typeof route.query.id === 'string' && route.query.id) {
    void router.replace({ path: '/pur/requisition/edit', query: { id: route.query.id, mode: 'view' } })
    return
  }
  await loadOptions()
  await load()
  mountedDone = true
})

onActivated(() => {
  if (mountedDone) void load()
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
    @refresh="load"
    @page-change="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item label="申请单号">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="PR 单号"
            style="width: 150px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="需求部门">
          <el-select v-model="query.deptId" clearable filterable placeholder="全部部门" style="width: 140px">
            <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="需求人">
          <el-input
            v-model="query.applicantKeyword"
            clearable
            placeholder="姓名 / 账号"
            style="width: 130px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 130px">
            <el-option v-for="opt in REQUISITION_STATUS_OPTIONS" :key="opt.value" :label="opt.label" :value="opt.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:requisition:add'" type="primary" :icon="Plus" @click="openCreate">
        新建采购申请
      </el-button>
    </template>

    <el-table v-loading="loading" :data="list" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="申请单号" width="165" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, true)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="申请日期" width="110" align="center">
        <template #default="{ row }">{{ formatDate(row.billDate || row.bizDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('deptName')" prop="deptName" label="需求部门" min-width="120" show-overflow-tooltip>
        <template #default="{ row }">{{ row.deptName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('applicantName')" prop="applicantName" label="需求人" min-width="110" show-overflow-tooltip>
        <template #default="{ row }">{{ row.applicantName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" label="需求总量" width="105" align="right">
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ formatQty(row.totalQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column
        v-if="canViewPurEstPrice && isListColVisible('estAmountWithTax')"
        label="预估含税金额"
        width="130"
        align="right"
      >
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ row.estAmountWithTax !== null && row.estAmountWithTax !== undefined ? `¥${formatMoney(row.estAmountWithTax)}` : '-' }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('requiredDate')" label="需求日期" width="110" align="center">
        <template #default="{ row }">{{ formatDate(row.requiredDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('sourceChannel')" label="来源" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(SOURCE_CHANNEL_OPTIONS, row.sourceChannel || 'manual').tagType" size="small">
            {{ metaOf(SOURCE_CHANNEL_OPTIONS, row.sourceChannel || 'manual').label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" label="状态" width="110" align="center">
        <template #default="{ row }">
          <el-tooltip
            :content="`申请 ${formatQty(row.totalQty)} ／ 已转订单 ${formatQty(row.linkedQty)} ／ 剩余可下推 ${formatQty(row.remainQty)}`"
            placement="top"
          >
            <el-tag
              :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType"
              size="small"
            >
              {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
            </el-tag>
          </el-tooltip>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changed')" label="变更" width="90" align="center">
        <template #default="{ row }">
          <el-tooltip
            v-if="row.changed"
            :content="`最近变更单：${row.lastChangeBillNo || '-'}`"
            placement="top"
          >
            <el-tag type="warning" size="small">已变更</el-tag>
          </el-tooltip>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('approvedAt')" label="审核时间" width="155">
        <template #default="{ row }">{{ formatDateTime(row.approvedAt) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('remark')" prop="remark" label="用途/备注" min-width="150" show-overflow-tooltip />
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row, true)">详情</el-button>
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
      <!-- 一键下推采购订单弹窗 -->
      <el-dialog v-model="pushVisible" title="下推生成采购订单" width="500px" destroy-on-close>
        <el-form :model="pushForm" label-width="95px">
          <el-form-item label="来源申请单">
            <el-input :model-value="pushTargetRow?.billNo" disabled />
          </el-form-item>
          <el-form-item label="需求方信息">
            <el-input
              :model-value="`${pushTargetRow?.deptName || '未指定部门'} / ${pushTargetRow?.applicantName || '未指定需求人'}`"
              disabled
            />
            <div class="mt-0.5 text-xs text-gray-400">下推生成的采购订单将自动携带需求部门与需求人信息</div>
          </el-form-item>
          <el-form-item label="供应商" required>
            <el-select v-model="pushForm.supplierId" filterable placeholder="选择供应商" style="width: 100%">
              <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="预计交期">
            <el-date-picker v-model="pushForm.expectedDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="备注">
            <el-input v-model="pushForm.remark" type="textarea" :rows="2" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="pushVisible = false">取消</el-button>
          <el-button type="primary" :loading="pushing" @click="handlePushOrder">确认生成采购订单</el-button>
        </template>
      </el-dialog>

      <DocTraceDrawer v-model="traceVisible" bill-type="pur_requisition" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
