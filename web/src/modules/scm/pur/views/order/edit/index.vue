<script setup lang="ts">
/**
 * 采购订单专属页面（/pur/order/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏面包屑、源单胶囊、未保存指示、主/次/更多三段式操作。
 * 权限：新建需 pur:order:add，编辑需 pur:order:edit，查看需 pur:order:list。
 */
import { computed, inject, onMounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocFormPage,
  unifiedStatusMeta,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
} from '@/erp-kit'
import { pickDefaultWarehouse } from '@/modules/mdm/api'
import { exportProvider } from '@/modules/platform/api'
import OrderForm from '../form.vue'
import {
  closeOrder,
  deleteOrder,
  listPurOrgOptions,
  metaOf,
  pushOrderToReceipt,
  pushOrderToReceive,
  reopenOrder,
  SOURCE_CHANNEL_OPTIONS,
  submitOrder,
  todayStr,
  toNumber,
  unauditOrder,
  type PurOrder,
  type PurWarehouseOption,
} from '../../../api'

const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const docId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!docId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const doc = ref<PurOrder | null>(null)
const formRef = ref<InstanceType<typeof OrderForm> | null>(null)
const warehouses = ref<PurWarehouseOption[]>([])
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'pur:order:add' : mode.value === 'edit' ? 'pur:order:edit' : 'pur:order:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? '新增' : mode.value === 'edit' ? '编辑' : '查看'
  ElMessage.warning(`当前角色无采购订单${label}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/order')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

onMounted(async () => {
  const orgRes = await listPurOrgOptions().catch(() => ({ warehouses: [] }))
  warehouses.value = orgRes?.warehouses || []
})

const statusMeta = computed(() => {
  if (!doc.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const m = unifiedStatusMeta(doc.value.status, doc.value.statusLabel, doc.value.statusTag)
  const tagType: DocFormPageStatusType = doc.value.status === 'in_progress' ? 'teal' : m.tagType
  return { label: m.label, tagType }
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const prNo = doc.value?.sourcePrBillNo
  if (!prNo) return null
  return {
    label: '采购申请单',
    billNo: prNo,
    sourceLabel: metaOf(SOURCE_CHANNEL_OPTIONS, doc.value?.sourceChannel || 'push').label,
    onClick: () => {
      router.push({ path: '/pur/requisition', query: { billNo: prNo } })
    },
  }
})

const isEditableStatus = computed(
  () => !!doc.value && (doc.value.status === 'draft' || doc.value.status === 'rejected') && !doc.value.closed,
)

const canSubmit = computed(
  () =>
    (mode.value === 'create' || (mode.value === 'edit' && isEditableStatus.value)) &&
    hasPerm('pur:order:submit'),
)

const canEdit = computed(
  () => mode.value === 'view' && isEditableStatus.value && hasPerm('pur:order:edit'),
)

const canContinue = computed(
  () => !!doc.value && (doc.value.status === 'approved' || doc.value.status === 'in_progress'),
)

const canPushReceive = computed(
  () => canContinue.value && toNumber(doc.value?.remainQty) > 0 && hasPerm('pur:order:push'),
)

const canPushReceipt = computed(() => {
  if (!canContinue.value || !doc.value || !hasPerm('pur:order:push')) return false
  const stockRem =
    doc.value.remainStockQty !== undefined ? Number(doc.value.remainStockQty) : Number(doc.value.remainQty || 0)
  return stockRem > 0
})

const canPushShipment = computed(
  () => canContinue.value && hasPerm('pur:shipment:add'),
)

const canNewChange = computed(
  () => canContinue.value && hasPerm('pur:order_change:add'),
)

const canUnaudit = computed(
  () => !!doc.value && doc.value.status === 'approved' && hasPerm('pur:order:unaudit'),
)

const canClose = computed(
  () => canContinue.value && hasPerm('pur:order:close'),
)

const canReopen = computed(
  () => !!doc.value && doc.value.status === 'closed' && hasPerm('pur:order:reopen'),
)

const canDelete = computed(
  () => isEditableStatus.value && hasPerm('pur:order:remove'),
)

const pendingRowCount = computed(() => {
  const items = doc.value?.items || []
  if (!items.length || doc.value?.closed) return 0
  return items.filter((it) => {
    const qty = toNumber(it.qty)
    return !it.closed && qty > 0 && toNumber(it.executedQty) < qty
  }).length
})

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/order')
  } else {
    router.replace('/pur/order')
  }
}

async function handleCancelEdit() {
  if (formRef.value?.isDirty()) {
    try {
      await ElMessageBox.confirm('当前有未保存的修改，确定放弃并退出编辑吗？', '放弃修改', {
        type: 'warning',
        confirmButtonText: '放弃修改',
        cancelButtonText: '继续编辑',
      })
    } catch {
      return
    }
  }
  dirty.value = false
  if (docId.value) {
    await formRef.value?.reload()
    void router.replace({ path: route.path, query: { id: docId.value, mode: 'view' } })
  } else {
    leaveToList()
  }
}

async function handleSave() {
  if (!formRef.value || saving.value) return
  saving.value = true
  try {
    const ok = await formRef.value.handleSave()
    if (ok) leaveToList()
  } finally {
    saving.value = false
  }
}

async function handleSubmit() {
  if (!formRef.value || saving.value) return
  saving.value = true
  try {
    const ok = await formRef.value.handleSubmit()
    if (ok) leaveToList()
  } catch {
    // 用户取消提交确认，留在当前页
  } finally {
    saving.value = false
  }
}

async function handleSubmitFromView() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    `确认提交采购订单「${doc.value.billNo}」审批？提交后将按审批流规则流转给对应审批人。`,
    '提交审批',
  )
  const res = await submitOrder(doc.value.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  await formRef.value?.reload()
}

function handleSwitchEdit() {
  router.replace({ path: route.path, query: { id: docId.value } })
}

async function handlePushReceive() {
  if (!doc.value) return
  const rec = await pushOrderToReceive(doc.value.id, {
    billDate: `${todayStr()}T00:00:00Z`,
    remark: `由采购订单 ${doc.value.billNo} 下推收料`,
  })
  ElMessage.success(`已生成采购收料单草稿：${rec.billNo}`)
  router.push({ path: '/pur/receive/edit', query: { id: rec.id } })
}

// 下推采购入库单弹窗
const pushDialogVisible = ref(false)
const pushing = ref(false)
const pushForm = reactive({
  warehouseId: '',
  billDate: todayStr(),
  remark: '',
})

function openPushReceipt() {
  if (!doc.value) return
  pushForm.warehouseId = doc.value.warehouseId || pickDefaultWarehouse(warehouses.value)?.id || ''
  pushForm.billDate = todayStr()
  pushForm.remark = `由采购订单 ${doc.value.billNo} 下推入库`
  pushDialogVisible.value = true
}

async function confirmPushReceipt() {
  if (!doc.value) return
  pushing.value = true
  try {
    const grn = await pushOrderToReceipt(doc.value.id, {
      warehouseId: pushForm.warehouseId || undefined,
      billDate: `${pushForm.billDate}T00:00:00Z`,
      remark: pushForm.remark,
    })
    ElMessage.success(`已生成采购入库单草稿：${grn.billNo}`)
    pushDialogVisible.value = false
    await formRef.value?.reload()
    router.push({ path: '/pur/receipt/edit', query: { id: grn.id } })
  } finally {
    pushing.value = false
  }
}

function handlePushShipment() {
  if (!doc.value) return
  router.push({
    path: '/logistics/pur-shipment/edit',
    query: { supplierId: doc.value.supplierId, orderId: doc.value.id },
  })
}

function handleNewChange() {
  if (!doc.value) return
  router.push({ path: '/pur/order-change/edit', query: { orderId: doc.value.id } })
}

async function handleUnaudit() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认反审核采购订单「${doc.value.billNo}」？`, '反审核确认')
  await unauditOrder(doc.value.id)
  ElMessage.success('已反审核')
  await formRef.value?.reload()
}

async function handleClose() {
  if (!doc.value) return
  const { value } = await ElMessageBox.prompt(
    '请输入关闭原因（选填）。关闭后剩余未收货数量将不再接收，之后可重新打开。',
    `关闭采购订单 ${doc.value.billNo}`,
    { inputPlaceholder: '例如：供应商尾料不再交货' },
  )
  await closeOrder(doc.value.id, { reason: value || '' })
  ElMessage.success('订单已关闭')
  await formRef.value?.reload()
}

async function handleReopen() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    `确认重新打开采购订单「${doc.value.billNo}」？重新打开后剩余未收货数量可继续入库。`,
    '重新打开确认',
    { type: 'warning' },
  )
  await reopenOrder(doc.value.id)
  ElMessage.success('订单已重新打开')
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认删除草稿采购订单「${doc.value.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteOrder(doc.value.id)
  ElMessage.success('已删除')
  leaveToList()
}

async function handleExport() {
  if (!doc.value) return
  await exportProvider('pur.order', { billNo: doc.value.billNo })
  ElMessage.success('导出任务已完成')
}

function handleMoreCommand(cmd: string) {
  switch (cmd) {
    case 'pushReceipt':
      openPushReceipt()
      break
    case 'pushShipment':
      handlePushShipment()
      break
    case 'newChange':
      handleNewChange()
      break
    case 'unaudit':
      void handleUnaudit()
      break
    case 'close':
      void handleClose()
      break
    case 'reopen':
      void handleReopen()
      break
    case 'export':
      void handleExport()
      break
    case 'delete':
      void handleDelete()
      break
  }
}

function handleBack() {
  router.push('/pur/order')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前采购订单有未保存的修改，确认离开？', '离开确认', {
      type: 'warning',
      confirmButtonText: '离开',
      cancelButtonText: '留在本页',
    })
    return true
  } catch {
    return false
  }
})
</script>

<template>
  <DocFormPage
    v-if="allowed"
    title="采购订单"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :status="doc ? statusMeta : null"
    :change-label="doc?.changed ? (doc.lastChangeBillNo ? `已变更 (${doc.lastChangeBillNo})` : '已变更') : ''"
    change-tag-type="warning"
    :closed="Boolean(doc?.closed)"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button text size="small" @click="handleCancelEdit">取消</el-button>
        <el-button
          size="small"
          :type="canSubmit ? 'default' : 'primary'"
          :loading="saving"
          @click="handleSave"
        >
          保存草稿
        </el-button>
        <el-button
          v-if="canSubmit"
          size="small"
          type="primary"
          :loading="saving"
          @click="handleSubmit"
        >
          提交审批
        </el-button>
      </template>

      <template v-else-if="doc">
        <el-dropdown trigger="click" @command="handleMoreCommand">
          <el-button size="small">
            <span>更多</span>
            <el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-if="canPushReceipt" command="pushReceipt">下推入库</el-dropdown-item>
              <el-dropdown-item v-if="canPushShipment" command="pushShipment">下推发运</el-dropdown-item>
              <el-dropdown-item v-if="canNewChange" command="newChange">发起变更</el-dropdown-item>
              <el-dropdown-item v-if="canUnaudit" command="unaudit" divided>反审核</el-dropdown-item>
              <el-dropdown-item v-if="canClose" command="close">关闭单据</el-dropdown-item>
              <el-dropdown-item v-if="canReopen" command="reopen">重新打开</el-dropdown-item>
              <el-dropdown-item command="export" :divided="canPushReceipt || canPushShipment || canNewChange || canUnaudit || canClose || canReopen">
                导出 Excel
              </el-dropdown-item>
              <el-dropdown-item v-if="canDelete" command="delete" divided class="!text-red-600">
                删除单据
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>

        <el-button v-if="canEdit" size="small" @click="handleSwitchEdit">编辑</el-button>

        <el-button
          v-if="isEditableStatus && hasPerm('pur:order:submit')"
          size="small"
          type="primary"
          @click="handleSubmitFromView"
        >
          提交审批
        </el-button>

        <el-button
          v-else-if="canPushReceive"
          size="small"
          type="primary"
          @click="handlePushReceive"
        >
          <span>下推收料</span>
          <span
            v-if="pendingRowCount > 0"
            class="ml-1.5 rounded-full bg-white/20 px-1.5 py-0.5 text-[11px] font-medium leading-none"
          >
            {{ pendingRowCount }} 行待收
          </span>
        </el-button>
      </template>
    </template>

    <OrderForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />

    <el-dialog v-model="pushDialogVisible" title="下推采购入库单" width="460px" destroy-on-close>
      <el-form :model="pushForm" label-width="90px">
        <el-form-item label="采购订单">
          <el-input :model-value="doc?.billNo" disabled />
        </el-form-item>
        <el-form-item label="入库仓库">
          <el-select v-model="pushForm.warehouseId" filterable placeholder="按行仓库或指定仓库" style="width: 100%">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="入库日期">
          <el-date-picker v-model="pushForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="pushForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pushDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="pushing" @click="confirmPushReceipt">生成入库单</el-button>
      </template>
    </el-dialog>
  </DocFormPage>
</template>
