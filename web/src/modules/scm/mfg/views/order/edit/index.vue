<script setup lang="ts">
/**
 * 生产订单专属新建/编辑/查看页：
 * - /mfg/order/edit           → 新建（mfg:order:add）
 * - /mfg/order/edit?id=xxx    → 编辑（mfg:order:edit）
 * - /mfg/order/edit?id=xxx&mode=view → 查看（mfg:order:list）
 * 风格 A+：未保存指示、主/次/更多三段式操作。
 */
import { computed, ref, watch } from 'vue'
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
  type DocFormPageStatusType,
  type WorkbenchSourceLine,
  type WorkbenchTargetPayload,
} from '@/erp-kit'
import OrderForm from '../form.vue'
import { useTabActions } from '@/kernel'
import {
  auditMfgOrder,
  batchPushOrderToPicks,
  closeMfgOrder,
  deleteMfgOrder,
  pushPickFromOrder,
  reReserveMfgOrder,
  unreleaseMfgOrder,
  releaseMfgOrder,
  unauditMfgOrder,
  type MfgOrderBomView,
  type MfgOrderChange,
  type MfgOrderDetailResp,
} from '@/modules/scm/mfg/api'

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
const currentOrder = ref<MfgOrderDetailResp | null>(null)
const orderChanges = ref<MfgOrderChange[]>([])
const formRef = ref<InstanceType<typeof OrderForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'mfg:order:add' : mode.value === 'edit' ? 'mfg:order:edit' : 'mfg:order:list'
  if (hasPerm(perm)) return true
  const action =
    mode.value === 'create'
      ? t('mfg.common.messages.permAction.create')
      : mode.value === 'edit'
        ? t('mfg.common.messages.permAction.edit')
        : t('mfg.common.messages.permAction.view')
  ElMessage.warning(t('mfg.common.messages.noPerm', { doc: t('mfg.order.title'), action }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/mfg/order')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const statusMeta = computed(() => {
  if (!currentOrder.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const m = unifiedStatusMeta(currentOrder.value.status, currentOrder.value.statusLabel, currentOrder.value.statusTag)
  const tagType: DocFormPageStatusType = currentOrder.value.status === 'in_progress' ? 'teal' : m.tagType
  return { label: m.label, tagType }
})

const changeStatusMeta = computed(() => {
  if (!orderChanges.value.length) return { label: '', tagType: 'warning' as const }
  const pending = orderChanges.value.find((c) => c.docStatus === 'draft' || c.docStatus === 'pending')
  const approvedCount = orderChanges.value.filter((c) => c.docStatus === 'approved').length
  if (pending) {
    return {
      label: pending.docStatus === 'pending' ? t('mfg.order.changes.pendingBadge') : t('mfg.order.changes.draftBadge'),
      tagType: 'warning' as const,
    }
  }
  if (approvedCount > 0) {
    return { label: t('mfg.order.changes.approvedBadge', { count: approvedCount }), tagType: 'warning' as const }
  }
  return { label: '', tagType: 'warning' as const }
})

function hasStockShortage(row?: MfgOrderDetailResp | null): boolean {
  if (!row) return false
  const lines = row.stockLines || []
  if (lines.length) {
    return lines.some((l) => {
      const need = Math.max(0, Number(l.needQty || 0))
      const cover = Math.max(0, Number(l.availableQty || 0)) + Math.max(0, Number(l.reservedQty || 0))
      return need - cover > 1e-9
    })
  }
  const boms: MfgOrderBomView[] = row.boms || []
  return boms.some((b) => {
    const need = Math.max(0, Number(b.requiredQty || 0) - Number(b.issuedQty || 0) + Number(b.returnedQty || 0))
    const cover = Math.max(0, Number(b.availableQty || 0)) + Math.max(0, Number(b.reservedQty || 0))
    return need - cover > 1e-9
  })
}

const canEditDoc = computed(
  () => !!currentOrder.value && (currentOrder.value.status === 'draft' || currentOrder.value.status === 'rejected'),
)
const canSubmit = computed(() => canEditDoc.value && hasPerm('mfg:order:submit'))
const canAudit = computed(() => canEditDoc.value && hasPerm('mfg:order:audit'))
const canRelease = computed(
  () =>
    !!currentOrder.value &&
    currentOrder.value.status === 'approved' &&
    currentOrder.value.mfgStatus === 'planned' &&
    hasPerm('mfg:order:release'),
)
const canUnaudit = computed(
  () =>
    !!currentOrder.value &&
    (currentOrder.value.status === 'approved' ||
      (currentOrder.value.status === 'in_progress' && currentOrder.value.mfgStatus === 'released')) &&
    hasPerm('mfg:order:unaudit'),
)
const canPushPick = computed(
  () =>
    !!currentOrder.value &&
    currentOrder.value.status === 'in_progress' &&
    Number(currentOrder.value.remainPickQty || 0) > 0 &&
    hasPerm('mfg:pick:add'),
)
const canContinue = computed(
  () =>
    !!currentOrder.value &&
    (currentOrder.value.status === 'approved' || currentOrder.value.status === 'in_progress') &&
    hasPerm('mfg:order_change:add'),
)
const canOpenShortage = computed(
  () => !!currentOrder.value && currentOrder.value.status === 'in_progress' && hasStockShortage(currentOrder.value),
)
const canReReserve = computed(
  () =>
    !!currentOrder.value &&
    !currentOrder.value.closed &&
    currentOrder.value.mfgStatus === 'released' &&
    hasStockShortage(currentOrder.value),
)
const canUnrelease = computed(
  () =>
    !!currentOrder.value &&
    !currentOrder.value.closed &&
    currentOrder.value.mfgStatus === 'released' &&
    !(currentOrder.value.boms || []).some((b) => Number(b.issuedQty || 0) > 0) &&
    hasPerm('mfg:order:release'),
)
const canClose = computed(
  () =>
    !!currentOrder.value &&
    (currentOrder.value.status === 'approved' ||
      currentOrder.value.status === 'in_progress' ||
      currentOrder.value.status === 'done') &&
    hasPerm('mfg:order:close'),
)
const canDelete = computed(() => canEditDoc.value && hasPerm('mfg:order:remove'))

const viewPrimaryAction = computed(() => {
  if (canSubmit.value) return 'submit'
  if (canRelease.value) return 'release'
  if (canPushPick.value) return 'pushPick'
  if (canOpenShortage.value) return 'shortage'
  if (canAudit.value) return 'audit'
  return ''
})

const hasMoreActions = computed(
  () =>
    (canAudit.value && viewPrimaryAction.value !== 'audit') ||
    (canOpenShortage.value && viewPrimaryAction.value !== 'shortage') ||
    (canReReserve.value && (hasPerm('mfg:order:reserve') || hasPerm('mfg:order:substitute'))) ||
    canUnrelease.value ||
    canContinue.value ||
    canUnaudit.value ||
    canClose.value ||
    canDelete.value,
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/mfg/order')
  } else {
    router.replace('/mfg/order')
  }
}

async function handleCancelEdit() {
  if (formRef.value?.isDirty()) {
    try {
      await ElMessageBox.confirm(t('mfg.common.confirm.discardEditMsg'), t('mfg.common.confirm.discardTitle'), {
        type: 'warning',
        confirmButtonText: t('mfg.common.confirm.discardConfirmBtn'),
        cancelButtonText: t('mfg.common.confirm.continueEditBtn'),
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
    if (ok) {
      if (mode.value === 'view') {
        await formRef.value.reload()
      } else {
        leaveToList()
      }
    }
  } catch {
    // 用户取消确认
  } finally {
    saving.value = false
  }
}

function handleSwitchToEdit() {
  if (!docId.value) return
  router.replace({ path: route.path, query: { id: docId.value } })
}

async function handleAudit() {
  if (!currentOrder.value) return
  await ElMessageBox.confirm(
    t('mfg.order.confirm.audit', { billNo: currentOrder.value.billNo }),
    t('mfg.common.confirm.auditTitle'),
  )
  await auditMfgOrder(currentOrder.value.id)
  ElMessage.success(t('mfg.order.messages.audited'))
  await formRef.value?.reload()
}

async function handleUnaudit() {
  if (!currentOrder.value) return
  await ElMessageBox.confirm(
    t('mfg.order.confirm.unaudit', { billNo: currentOrder.value.billNo }),
    t('mfg.common.confirm.unauditTitle'),
    { type: 'warning' },
  )
  await unauditMfgOrder(currentOrder.value.id)
  ElMessage.success(t('mfg.order.messages.unaudited'))
  await formRef.value?.reload()
}

async function handleRelease() {
  if (!currentOrder.value) return
  const res = await releaseMfgOrder(currentOrder.value.id)
  const shortageCount = res?.shortages?.length || 0
  ElMessage.success(
    shortageCount > 0
      ? t('mfg.order.messages.releasedWithShortageCurrent', { count: shortageCount })
      : t('mfg.order.messages.releasedSuccess'),
  )
  await formRef.value?.reload()
}

async function handleReReserve() {
  if (!currentOrder.value) return
  await reReserveMfgOrder(currentOrder.value.id)
  ElMessage.success(t('mfg.order.messages.reReserved'))
  await formRef.value?.reload()
}

async function handleUnrelease() {
  if (!currentOrder.value) return
  await ElMessageBox.confirm(
    `确认取消下达生产订单 ${currentOrder.value.billNo}？将释放已预扣库存并退回待下达状态。`,
    '取消下达',
    { type: 'warning' },
  )
  await unreleaseMfgOrder(currentOrder.value.id)
  ElMessage.success('已取消下达并释放预扣库存')
  await formRef.value?.reload()
}

async function handlePushPick() {
  if (!currentOrder.value) return
  const res = await pushPickFromOrder(currentOrder.value.id)
  ElMessage.success(t('mfg.order.messages.pushPickSuccess', { billNo: res.billNo }))
  await formRef.value?.reload()
  router.push({ path: '/mfg/pick/edit', query: { id: res.id } })
}

async function handleClose() {
  if (!currentOrder.value) return
  const { value } = await ElMessageBox.prompt(
    t('mfg.order.confirm.closePrompt'),
    t('mfg.order.confirm.closeTitle', { billNo: currentOrder.value.billNo }),
    {
      inputPlaceholder: t('mfg.order.confirm.closePlaceholder'),
      type: 'warning',
    },
  )
  await closeMfgOrder(currentOrder.value.id, { reason: value || '' })
  ElMessage.success(t('mfg.order.messages.closed'))
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!currentOrder.value) return
  await ElMessageBox.confirm(
    t('mfg.order.confirm.delete', { billNo: currentOrder.value.billNo }),
    t('mfg.common.confirm.deleteTitle'),
    { type: 'warning' },
  )
  await deleteMfgOrder(currentOrder.value.id)
  ElMessage.success(t('mfg.common.messages.deleted'))
  leaveToList()
}

function handleGoChange() {
  if (!currentOrder.value) return
  router.push({ path: '/mfg/order-change/edit', query: { orderId: currentOrder.value.id } })
}

async function handleMoreCommand(cmd: string) {
  switch (cmd) {
    case 'audit':
      await handleAudit()
      break
    case 'change':
      handleGoChange()
      break
    case 'shortage':
      formRef.value?.openShortage()
      break
    case 'reReserve':
      await handleReReserve()
      break
    case 'unrelease':
      await handleUnrelease()
      break
    case 'withdraw':
      if (currentOrder.value && await confirmWithdrawWorkflow(currentOrder.value.wfInstanceId, currentOrder.value.billNo)) {
        await formRef.value?.reload()
      }
      break
    case 'copy':
      if (currentOrder.value) void router.push({ path: route.path, query: { copyFrom: currentOrder.value.id } })
      break
    case 'substitute':
      formRef.value?.openSubstitutes()
      break
    case 'unaudit':
      await handleUnaudit()
      break
    case 'close':
      await handleClose()
      break
    case 'delete':
      await handleDelete()
      break
  }
}

function handleSaved(saved: MfgOrderDetailResp | null) {
  leavingAfterSave = true
  dirty.value = false
  if (saved) currentOrder.value = saved
}

function handleBack() {
  leaveToList()
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('mfg.order.confirm.leave'), t('mfg.common.confirm.leaveTitle'), {
      type: 'warning',
      confirmButtonText: t('mfg.common.confirm.leaveBtn'),
      cancelButtonText: t('mfg.common.confirm.stayBtn'),
    })
    return true
  } catch {
    return false
  }
})
const wbVisible = ref(false)
const wbSourceLines = ref<WorkbenchSourceLine[]>([])
const wbSubmitting = ref(false)
const batchResultVisible = ref(false)
const batchResultBills = ref<Array<{ id: string; billNo: string; lineCount: number; totalQty: string | number }>>([])

function openMfgDetailWorkbench() {
  if (!currentOrder.value) return
  const lines: WorkbenchSourceLine[] = []
  for (const b of currentOrder.value.boms || []) {
    const rem = Number(b.requiredQty || 0) - Number(b.issuedQty || 0) + Number(b.returnedQty || 0)
    if (!b.id || rem <= 1e-9) continue
    lines.push({
      srcId: currentOrder.value.id,
      srcBillNo: currentOrder.value.billNo,
      srcLineId: b.id,
      lineNo: b.lineNo ?? 0,
      itemId: b.childItemId,
      itemCode: b.itemCode,
      itemName: b.itemName || b.itemCode || b.childItemId,
      unitId: b.unitId || '',
      unitName: b.unitName,
      warehouseId: b.issueWhId || undefined,
      warehouseName: b.issueWhName || undefined,
      remainQty: Number(rem.toFixed(6)),
    })
  }
  if (lines.length === 0) {
    ElMessage.warning(t('mfg.workbench.noPushableBomLines'))
    return
  }
  wbSourceLines.value = lines
  wbVisible.value = true
}

async function handleMfgDetailWorkbenchSubmit(targets: WorkbenchTargetPayload[]) {
  if (!currentOrder.value) return
  wbSubmitting.value = true
  try {
    const res = await batchPushOrderToPicks(currentOrder.value.id, {
      targets: targets.map((t) => ({
        warehouseId: t.warehouseId || undefined,
        remark: t.remark || undefined,
        items: t.items.map((it) => ({
          warehouseId: it.warehouseId || undefined,
          remark: it.remark || undefined,
          sources: it.sources.map((s) => ({
            srcId: s.srcId,
            srcLineId: s.srcLineId,
            qty: String(s.qty),
          })),
        })),
      })),
    })
    wbVisible.value = false
    await formRef.value?.reload()
    if (res.bills.length === 1) {
      ElMessage.success(t('erpKit.workbench.draftCreated', { billNo: res.bills[0].billNo }))
      router.push({ path: '/mfg/pick/edit', query: { id: res.bills[0].id } })
    } else if (res.bills.length > 1) {
      batchResultBills.value = res.bills
      batchResultVisible.value = true
    }
  } finally {
    wbSubmitting.value = false
  }
}

const mfgSecondaryAction = computed<DocActionItem | null>(() => {
  if (canEditDoc.value && hasPerm('mfg:order:edit')) {
    return { key: 'edit', label: t('mfg.common.actions.edit') }
  }
  return null
})

const mfgPrimaryAction = computed<DocActionItem | null>(() => {
  switch (viewPrimaryAction.value) {
    case 'submit':
      return { key: 'submit', label: t('mfg.common.actions.submitApproval'), loading: saving.value }
    case 'release':
      return { key: 'release', label: t('mfg.order.actions.release') }
    case 'pushPick':
      return { key: 'pushPick', label: t('mfg.order.actions.pushPick') }
    case 'shortage':
      return { key: 'shortage', label: t('mfg.order.actions.shortageFull') }
    case 'audit':
      return { key: 'audit', label: t('mfg.common.actions.directAudit') }
    default:
      return null
  }
})

const mfgPushOptions = computed<DocActionItem[]>(() => {
  if (viewPrimaryAction.value === 'pushPick') {
    return [{ key: 'workbenchPick', label: t('mfg.workbench.actWorkbenchPick') }]
  }
  return []
})

const mfgMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const extItems: DocActionItem[] = []
  if (canAudit.value && viewPrimaryAction.value !== 'audit') extItems.push({ key: 'audit', label: t('mfg.common.actions.directAuditFull') })
  if (canOpenShortage.value && viewPrimaryAction.value !== 'shortage') extItems.push({ key: 'shortage', label: t('mfg.order.actions.shortageFull') })
  if (canReReserve.value && hasPerm('mfg:order:reserve')) extItems.push({ key: 'reReserve', label: t('mfg.order.actions.reReserveFull') })
  if (canReReserve.value && hasPerm('mfg:order:substitute')) extItems.push({ key: 'substitute', label: t('mfg.order.actions.substituteFull') })
  if (canContinue.value && hasPerm('mfg:order_change:add')) extItems.push({ key: 'change', label: t('mfg.order.actions.change') })

  const stateItems: DocActionItem[] = []
  if (currentOrder.value?.docStatus === 'pending' && currentOrder.value?.wfInstanceId && hasPerm('workflow:instance:withdraw')) {
    stateItems.push({ key: 'withdraw', label: '撤回审批' })
  }
  if (canUnrelease.value) stateItems.push({ key: 'unrelease', label: '取消下达' })
  if (canUnaudit.value) stateItems.push({ key: 'unaudit', label: t('mfg.common.actions.unaudit') })
  if (canClose.value) stateItems.push({ key: 'close', label: t('mfg.order.actions.closeFull') })

  const dangerItems: DocActionItem[] = []
  if (hasPerm('mfg:order:add')) dangerItems.push({ key: 'copy', label: '复制单据' })
  if (canDelete.value) dangerItems.push({ key: 'delete', label: t('mfg.common.actions.deleteDraft'), danger: true })
  return [{ items: extItems }, { items: stateItems }, { items: dangerItems }]
})

function handleMfgViewBarAction(cmd: string) {
  switch (cmd) {
    case 'edit':
      handleSwitchToEdit()
      break
    case 'submit':
      void handleSubmit()
      break
    case 'release':
      void handleRelease()
      break
    case 'pushPick':
      void handlePushPick()
      break
    case 'workbenchPick':
      openMfgDetailWorkbench()
      break
    default:
      handleMoreCommand(cmd)
  }
}

</script>

<template>
  <DocFormPage
    v-if="allowed"
    :title="t('mfg.order.title')"
    :mode="mode"
    :loading="loading"
    :bill-no="currentOrder?.billNo || ''"
    :status="statusMeta"
    :change-label="changeStatusMeta.label"
    :change-tag-type="changeStatusMeta.tagType"
    :closed="Boolean(currentOrder?.closed)"
    :dirty="dirty"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button size="small" @click="handleCancelEdit">{{ t('mfg.common.actions.cancel') }}</el-button>
        <el-button size="small" :loading="saving" :type="mode === 'edit' && canSubmit ? undefined : 'primary'" @click="handleSave">
          {{ t('mfg.common.actions.saveDraft') }}
        </el-button>
        <el-button v-if="mode === 'edit' && canSubmit" size="small" type="primary" :loading="saving" @click="handleSubmit">
          {{ t('mfg.common.actions.submitApproval') }}
        </el-button>
      </template>
      <template v-else>
        <DocActionBar
          :secondary="mfgSecondaryAction"
          :primary="mfgPrimaryAction"
          :push-options="mfgPushOptions"
          :more-groups="mfgMoreGroups"
          :more-label="t('mfg.common.actions.more')"
          @action="handleMfgViewBarAction"
        />
      </template>
    </template>

    <OrderForm
      ref="formRef"
      :doc-id="docId"
      :copy-from-id="copyFromId"
      :readonly="mode === 'view'"
      @loaded="(doc, chgs) => { currentOrder = doc; orderChanges = chgs }"
      @loading="(v) => (loading = v)"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
    <SplitMergeWorkbench
      v-model="wbVisible"
      :title="t('mfg.workbench.titleOrderToPick')"
      :target-label="t('mfg.workbench.targetPick')"
      :require-partner="false"
      :editable-partner="false"
      :require-warehouse="false"
      :allow-merge-same-item="false"
      :source-lines="wbSourceLines"
      :submitting="wbSubmitting"
      @submit="handleMfgDetailWorkbenchSubmit"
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
                router.push({ path: '/mfg/pick/edit', query: { id: row.id } })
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
