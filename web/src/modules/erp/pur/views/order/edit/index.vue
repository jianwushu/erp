<script setup lang="ts">
/**
 * 采购订单专属页面（/pur/order/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏面包屑、源单胶囊、未保存指示、主/次/更多三段式操作。
 * 权限：新建需 pur:order:add，编辑需 pur:order:edit，查看需 pur:order:list。
 */
import { computed, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  confirmWithdrawWorkflow,
  DocActionBar,
  DocFormPage,
  SplitMergeWorkbench,
  unifiedStatusMeta,
  type DocActionItem,
  type DocActionMoreGroup,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
  type WorkbenchSourceLine,
  type WorkbenchTargetPayload,
} from '@/erp-kit'
import { pickDefaultWarehouse } from '@/modules/erp/mdm/api'
import { exportProvider } from '@/modules/platform/api'
import OrderForm from '../form.vue'
import { useTabActions } from '@/kernel'
import {
  batchPushOrdersToReceipts,
  batchPushOrdersToReceives,
  closeOrder,
  deleteOrder,
  downloadOrderContract,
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
} from '@/modules/erp/pur/api'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const closeRouteTab = useTabActions()?.closeRouteTab ?? null

const docId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const copyFromId = computed(() => (!docId.value && typeof route.query.copyFrom === 'string' ? route.query.copyFrom : ''))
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
  const action = t(
    mode.value === 'create'
      ? 'pur.common.actions.add'
      : mode.value === 'edit'
        ? 'pur.common.actions.edit'
        : 'pur.common.actions.view',
  )
  ElMessage.warning(t('pur.common.messages.noPerm', { doc: t('pur.order.docName'), action }))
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

async function ensureWarehouses(): Promise<PurWarehouseOption[]> {
  if (warehouses.value.length > 0) return warehouses.value
  const orgRes = await listPurOrgOptions(['warehouses']).catch(() => ({ warehouses: [] as PurWarehouseOption[] }))
  warehouses.value = orgRes?.warehouses || []
  return warehouses.value
}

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
    label: t('pur.requisition.docName'),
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
      await ElMessageBox.confirm(t('pur.common.messages.discardConfirmText'), t('pur.common.messages.discardConfirmTitle'), {
        type: 'warning',
        confirmButtonText: t('pur.common.actions.discardChanges'),
        cancelButtonText: t('pur.common.actions.continueEditing'),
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
    t('pur.order.submitConfirm', { billNo: doc.value.billNo }),
    t('pur.common.messages.submitConfirmTitle'),
  )
  const res = await submitOrder(doc.value.id)
  ElMessage.success(t(res.docStatus === 'pending' ? 'pur.common.messages.submitPending' : 'pur.common.messages.submitAutoApproved'))
  await formRef.value?.reload()
}

function handleSwitchEdit() {
  router.replace({ path: route.path, query: { id: docId.value } })
}

async function handlePushReceive() {
  if (!doc.value) return
  const rec = await pushOrderToReceive(doc.value.id, {
    billDate: `${todayStr()}T00:00:00Z`,
    remark: t('pur.order.pushReceiveRemark', { billNo: doc.value.billNo }),
  })
  ElMessage.success(t('pur.order.pushedReceiveSuccess', { billNo: rec.billNo }))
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

async function openPushReceipt() {
  if (!doc.value) return
  const whs = await ensureWarehouses()
  pushForm.warehouseId = doc.value.warehouseId || pickDefaultWarehouse(whs)?.id || ''
  pushForm.billDate = todayStr()
  pushForm.remark = t('pur.order.pushReceiptRemark', { billNo: doc.value.billNo })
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
    ElMessage.success(t('pur.order.pushedReceiptSuccess', { billNo: grn.billNo }))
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
  await ElMessageBox.confirm(t('pur.order.unauditConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.unauditConfirmTitle'))
  await unauditOrder(doc.value.id)
  ElMessage.success(t('pur.common.messages.unauditSuccess'))
  await formRef.value?.reload()
}

async function handleClose() {
  if (!doc.value) return
  const { value } = await ElMessageBox.prompt(
    t('pur.order.closePromptText'),
    t('pur.order.closePromptTitle', { billNo: doc.value.billNo }),
    { inputPlaceholder: t('pur.order.closePromptPlaceholder') },
  )
  await closeOrder(doc.value.id, { reason: value || '' })
  ElMessage.success(t('pur.order.closedSuccess'))
  await formRef.value?.reload()
}

async function handleReopen() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    t('pur.order.reopenConfirm', { billNo: doc.value.billNo }),
    t('pur.common.messages.reopenConfirmTitle'),
    { type: 'warning' },
  )
  await reopenOrder(doc.value.id)
  ElMessage.success(t('pur.order.reopenedSuccess'))
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.order.deleteConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteOrder(doc.value.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  leaveToList()
}

const downloadingContract = ref(false)

async function handleDownloadContract() {
  if (!doc.value || downloadingContract.value) return
  downloadingContract.value = true
  try {
    const ok = await downloadOrderContract(doc.value.id, doc.value.billNo)
    if (ok) ElMessage.success(t('pur.order.contractDownloaded'))
  } finally {
    downloadingContract.value = false
  }
}

async function handleExport() {
  if (!doc.value) return
  await exportProvider('pur.order', { billNo: doc.value.billNo })
  ElMessage.success(t('pur.common.messages.exportDone'))
}

const viewSecondaryAction = computed<DocActionItem | null>(() => {
  if (!doc.value) return null
  if (canEdit.value) {
    return { key: 'edit', label: t('pur.common.actions.edit') }
  }
  return null
})

const viewPrimaryAction = computed<DocActionItem | null>(() => {
  if (!doc.value) return null
  if (isEditableStatus.value && hasPerm('pur:order:submit')) {
    return { key: 'submit', label: t('pur.common.actions.submit') }
  }
  if (canPushReceive.value) {
    return {
      key: 'pushReceive',
      label: t('pur.order.actPushReceive'),
      badge: pendingRowCount.value > 0 ? t('pur.order.pendingRowsBadge', { count: pendingRowCount.value }) : undefined,
    }
  }
  if (canPushReceipt.value) {
    return { key: 'pushReceipt', label: t('pur.order.actPushReceipt') }
  }
  if (canPushShipment.value) {
    return { key: 'pushShipment', label: t('pur.order.actPushShipment') }
  }
  if (canReopen.value) {
    return { key: 'reopen', label: t('pur.common.actions.reopen') }
  }
  return null
})

const wbVisible = ref(false)
const wbMode = ref<'receive' | 'receipt'>('receive')
const wbSourceLines = ref<WorkbenchSourceLine[]>([])
const wbSubmitting = ref(false)
const batchResultVisible = ref(false)
const batchResultBills = ref<Array<{ id: string; billNo: string; lineCount: number; totalQty: string | number }>>([])

const wbWarehouseOptions = computed(() =>
  warehouses.value.map((w) => ({ id: w.id, label: w.whName })),
)

async function openOrderDetailWorkbench(targetMode: 'receive' | 'receipt') {
  if (!doc.value) return
  wbMode.value = targetMode
  const whs = await ensureWarehouses()
  const whMap = new Map(whs.map((w) => [w.id, w.whName]))
  const lines: WorkbenchSourceLine[] = []
  for (const it of doc.value.items || []) {
    const rem = Number(it.qty || 0) - Number(it.linkedQty || 0)
    if (!it.id || it.closed || rem <= 1e-9) continue
    const whId = it.warehouseId || doc.value.warehouseId || undefined
    lines.push({
      srcId: doc.value.id,
      srcBillNo: doc.value.billNo,
      srcLineId: it.id,
      lineNo: it.lineNo ?? 0,
      itemId: it.itemId,
      itemCode: it.itemCode,
      itemName: it.itemName || it.itemCode || it.itemId,
      unitId: it.unitId || '',
      unitName: it.unitName,
      partnerId: doc.value.supplierId,
      partnerName: doc.value.supplierName,
      warehouseId: whId,
      warehouseName: whId ? whMap.get(whId) : undefined,
      remainQty: Number(rem.toFixed(6)),
      price: Number(it.price || 0),
      priceWithTax: Number(it.priceWithTax || 0),
      taxRate: Number(it.taxRate || 0),
      remark: it.remark || '',
    })
  }
  if (lines.length === 0) {
    ElMessage.warning(t('erpKit.workbench.noPushableLines'))
    return
  }
  wbSourceLines.value = lines
  wbVisible.value = true
}

async function handleOrderDetailWorkbenchSubmit(targets: WorkbenchTargetPayload[]) {
  wbSubmitting.value = true
  try {
    const payload = {
      targets: targets.map((t) => ({
        warehouseId: t.warehouseId || undefined,
        remark: t.remark || undefined,
        items: t.items.map((it) => ({
          itemId: it.itemId,
          unitId: it.unitId,
          qty: String(it.qty),
          price: String(it.price),
          priceWithTax: String(it.priceWithTax),
          taxRate: String(it.taxRate),
          warehouseId: it.warehouseId || undefined,
          batchNo: it.batchNo || undefined,
          remark: it.remark || undefined,
          sources: it.sources.map((s) => ({
            srcId: s.srcId,
            srcLineId: s.srcLineId,
            qty: String(s.qty),
          })),
        })),
      })),
    }
    const res =
      wbMode.value === 'receive'
        ? await batchPushOrdersToReceives(payload)
        : await batchPushOrdersToReceipts(payload)
    wbVisible.value = false
    await formRef.value?.reload()
    const targetPath = wbMode.value === 'receive' ? '/pur/receive/edit' : '/pur/receipt/edit'
    if (res.bills.length === 1) {
      ElMessage.success(t('erpKit.workbench.draftCreated', { billNo: res.bills[0].billNo }))
      router.push({ path: targetPath, query: { id: res.bills[0].id } })
    } else if (res.bills.length > 1) {
      batchResultBills.value = res.bills
      batchResultVisible.value = true
    }
  } finally {
    wbSubmitting.value = false
  }
}

const viewPushOptions = computed<DocActionItem[]>(() => {
  const opts: DocActionItem[] = []
  if (viewPrimaryAction.value?.key === 'pushReceive') {
    if (canPushReceipt.value) opts.push({ key: 'pushReceipt', label: t('pur.order.actPushReceipt') })
    if (canPushShipment.value) opts.push({ key: 'pushShipment', label: t('pur.order.actPushShipment') })
    opts.push({ key: 'workbenchReceive', label: t('pur.workbench.actWorkbenchReceive'), divided: opts.length > 0 })
    if (canPushReceipt.value) opts.push({ key: 'workbenchReceipt', label: t('pur.workbench.actWorkbenchReceipt') })
  } else if (viewPrimaryAction.value?.key === 'pushReceipt') {
    if (canPushShipment.value) opts.push({ key: 'pushShipment', label: t('pur.order.actPushShipment') })
    opts.push({ key: 'workbenchReceipt', label: t('pur.workbench.actWorkbenchReceipt'), divided: opts.length > 0 })
  }
  return opts
})

const viewMoreGroups = computed<DocActionMoreGroup[]>(() => {
  if (!doc.value) return []
  const extItems: DocActionItem[] = []
  if (canNewChange.value) extItems.push({ key: 'newChange', label: t('pur.order.actLaunchChange') })

  const stateItems: DocActionItem[] = []
  if (doc.value.docStatus === 'pending' && doc.value.wfInstanceId && hasPerm('workflow:instance:withdraw')) {
    stateItems.push({ key: 'withdraw', label: '撤回审批' })
  }
  if (canUnaudit.value) stateItems.push({ key: 'unaudit', label: t('pur.common.actions.unaudit') })
  if (canClose.value) stateItems.push({ key: 'close', label: t('pur.common.actions.closeDoc') })
  if (canReopen.value && viewPrimaryAction.value?.key !== 'reopen') {
    stateItems.push({ key: 'reopen', label: t('pur.common.actions.reopen') })
  }

  const toolItems: DocActionItem[] = []
  if (hasPerm('pur:order:add')) {
    toolItems.push({ key: 'copy', label: '复制单据' })
  }
  if (hasPerm('pur:order:export')) {
    toolItems.push({ key: 'export', label: t('pur.common.actions.exportExcel') })
  }
  if (canDelete.value) {
    toolItems.push({ key: 'delete', label: t('pur.common.actions.deleteDoc'), danger: true })
  }
  return [{ items: extItems }, { items: stateItems }, { items: toolItems }]
})

function handleViewBarAction(cmd: string) {
  switch (cmd) {
    case 'edit':
      handleSwitchEdit()
      break
    case 'submit':
      void handleSubmitFromView()
      break
    case 'pushReceive':
      void handlePushReceive()
      break
    case 'workbenchReceive':
      openOrderDetailWorkbench('receive')
      break
    case 'workbenchReceipt':
      openOrderDetailWorkbench('receipt')
      break
    default:
      handleMoreCommand(cmd)
  }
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
    case 'withdraw':
      if (doc.value) {
        void confirmWithdrawWorkflow(doc.value.wfInstanceId, doc.value.billNo).then((ok) => {
          if (ok) void formRef.value?.reload()
        })
      }
      break
    case 'copy':
      if (doc.value) void router.push({ path: route.path, query: { copyFrom: doc.value.id } })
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
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/order')
  } else {
    router.push('/pur/order')
  }
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('pur.common.messages.leaveConfirmText', { doc: t('pur.order.docName') }), t('pur.common.messages.leaveConfirmTitle'), {
      type: 'warning',
      confirmButtonText: t('pur.common.actions.leave'),
      cancelButtonText: t('pur.common.actions.stayOnPage'),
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
    :title="t('pur.order.docName')"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :status="doc ? statusMeta : null"
    :change-label="doc?.changed ? (doc.lastChangeBillNo ? t('pur.common.messages.changedTagWithNo', { billNo: doc.lastChangeBillNo }) : t('pur.common.messages.changedTag')) : ''"
    change-tag-type="warning"
    :closed="Boolean(doc?.closed)"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button text size="small" @click="handleCancelEdit">{{ t('pur.common.actions.cancel') }}</el-button>
        <el-button
          size="small"
          :type="canSubmit ? 'default' : 'primary'"
          :loading="saving"
          @click="handleSave"
        >
          {{ t('pur.common.actions.saveDraft') }}
        </el-button>
        <el-button
          v-if="canSubmit"
          size="small"
          type="primary"
          :loading="saving"
          @click="handleSubmit"
        >
          {{ t('pur.common.actions.submit') }}
        </el-button>
      </template>

      <template v-else-if="doc">
        <el-button size="small" :loading="downloadingContract" @click="handleDownloadContract">{{ t('pur.order.actDownloadContract') }}</el-button>
        <DocActionBar
          :secondary="viewSecondaryAction"
          :primary="viewPrimaryAction"
          :push-options="viewPushOptions"
          :more-groups="viewMoreGroups"
          :more-label="t('pur.common.actions.more')"
          @action="handleViewBarAction"
        />
      </template>
    </template>

    <OrderForm
      ref="formRef"
      :doc-id="docId"
      :copy-from-id="copyFromId"
      :readonly="mode === 'view'"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />

    <el-dialog v-model="pushDialogVisible" :title="t('pur.order.pushReceiptEditDialogTitle')" width="460px" destroy-on-close>
      <el-form :model="pushForm" label-width="90px">
        <el-form-item :label="t('pur.order.docName')">
          <el-input :model-value="doc?.billNo" disabled />
        </el-form-item>
        <el-form-item :label="t('pur.order.receiptWarehouseLabel')">
          <el-select v-model="pushForm.warehouseId" filterable :placeholder="t('pur.order.warehousePlaceholderLineOrSpec')" style="width: 100%">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.order.receiptDateLabel')">
          <el-date-picker v-model="pushForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.remark')">
          <el-input v-model="pushForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pushDialogVisible = false">{{ t('pur.common.actions.cancel') }}</el-button>
        <el-button type="primary" :loading="pushing" @click="confirmPushReceipt">{{ t('pur.order.generateReceiptBtn') }}</el-button>
      </template>
    </el-dialog>
    <SplitMergeWorkbench
      v-model="wbVisible"
      :title="wbMode === 'receive' ? t('pur.workbench.titleOrderToReceive') : t('pur.workbench.titleOrderToReceipt')"
      :target-label="wbMode === 'receive' ? t('pur.workbench.targetReceive') : t('pur.workbench.targetReceipt')"
      :partner-label="t('pur.workbench.supplierLabel')"
      :require-partner="true"
      :editable-partner="false"
      :require-warehouse="wbMode === 'receipt'"
      :warehouse-options="wbWarehouseOptions"
      :source-lines="wbSourceLines"
      :submitting="wbSubmitting"
      @submit="handleOrderDetailWorkbenchSubmit"
    />

    <el-dialog v-model="batchResultVisible" :title="t('erpKit.workbench.batchResultTitle')" width="520px">
      <el-table :data="batchResultBills" border size="small">
        <el-table-column prop="billNo" :label="t('erpKit.workbench.colBillNo')" min-width="150" />
        <el-table-column prop="lineCount" :label="t('erpKit.workbench.colLineCount')" width="70" align="center" />
        <el-table-column prop="totalQty" :label="t('erpKit.workbench.colTotalQty')" width="90" align="right" />
        <el-table-column :label="t('erpKit.workbench.colActions')" width="90" align="center">
          <template #default="{ row }">
            <el-button
              link
              type="primary"
              size="small"
              @click="
                batchResultVisible = false;
                router.push({ path: wbMode === 'receive' ? '/pur/receive/edit' : '/pur/receipt/edit', query: { id: row.id } })
              "
            >
              {{ t('erpKit.workbench.goEdit') }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>
      <template #footer>
        <el-button type="primary" @click="batchResultVisible = false">{{ t('erpKit.workbench.close') }}</el-button>
      </template>
    </el-dialog>
  </DocFormPage>
</template>
