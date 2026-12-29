<script setup lang="ts">
/**
 * 销售订单专属页面（/sal/order/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏源单胶囊、未保存指示、主/次/更多三段式操作。
 * 权限：新建需 sal:order:add，编辑需 sal:order:edit，查看需 sal:order:list。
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
  type DocFormPageBadge,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
  type WorkbenchSourceLine,
  type WorkbenchTargetPayload,
} from '@/erp-kit'
import OrderForm from '../form.vue'
import { useTabActions } from '@/kernel'
import {
  batchPushOrdersToOutbounds,
  closeOrder,
  deleteOrder,
  listSalOrgOptions,
  metaOf,
  pushOrderToOutbound,
  reopenOrder,
  SOURCE_CHANNEL_OPTIONS,
  submitOrder,
  unauditOrder,
  type SalOrder,
  type SalWarehouseOption,
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const closeRouteTab = useTabActions()?.closeRouteTab ?? null

const orderId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const copyFromId = computed(() => (!orderId.value && typeof route.query.copyFrom === 'string' ? route.query.copyFrom : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!orderId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const doc = ref<SalOrder | null>(null)
const sourceQuoteNo = ref('')
const formRef = ref<InstanceType<typeof OrderForm> | null>(null)
const warehouses = ref<SalWarehouseOption[]>([])
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'sal:order:add' : mode.value === 'edit' ? 'sal:order:edit' : 'sal:order:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? t('sal.common.permCreate') : mode.value === 'edit' ? t('sal.common.permEdit') : t('sal.common.permView')
  ElMessage.warning(t('sal.order.noPermMsg', { action: label }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/sal/order')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

async function ensureWarehouses(): Promise<SalWarehouseOption[]> {
  if (warehouses.value.length > 0) return warehouses.value
  const orgRes = await listSalOrgOptions(['warehouses']).catch(() => ({ warehouses: [] as SalWarehouseOption[] }))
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
  const d = doc.value
  if (!d?.sourceQuoteId) return null
  return {
    label: t('sal.quote.title'),
    billNo: d.sourceQuoteNo || sourceQuoteNo.value || d.sourceQuoteId,
    sourceLabel: metaOf(SOURCE_CHANNEL_OPTIONS, d.sourceChannel || 'push').label,
    onClick: () => {
      router.push({ path: '/sal/quotation/edit', query: { id: d.sourceQuoteId, mode: 'view' } })
    },
  }
})

const badges = computed<DocFormPageBadge[]>(() => {
  const d = doc.value
  if (!d) return []
  const list: DocFormPageBadge[] = []
  if (d.belowFloorPrice) list.push({ label: t('sal.order.riskBelowFloorFull'), type: 'danger' })
  if (d.lowMargin) list.push({ label: t('sal.order.riskLowMargin'), type: 'warning' })
  return list
})

const editable = computed(() => doc.value?.status === 'draft' || doc.value?.status === 'rejected')
const canContinue = computed(() => doc.value?.status === 'approved' || doc.value?.status === 'in_progress')
const canPushOutbound = computed(() => canContinue.value && Number(doc.value?.remainQty || 0) > 0)

const canSave = computed(() => {
  if (mode.value === 'create') return hasPerm('sal:order:add')
  if (mode.value === 'edit') return hasPerm('sal:order:edit') && (!doc.value || editable.value)
  return false
})

const canSubmitInEdit = computed(
  () => mode.value !== 'view' && hasPerm('sal:order:submit') && (mode.value === 'create' || !doc.value || editable.value),
)

const canEditInView = computed(() => mode.value === 'view' && !!doc.value && editable.value && hasPerm('sal:order:edit'))
const canSubmitInView = computed(() => mode.value === 'view' && !!doc.value && editable.value && hasPerm('sal:order:submit'))
const canPushInView = computed(() => mode.value === 'view' && canPushOutbound.value && hasPerm('sal:order:push'))
const canChangeInView = computed(() => mode.value === 'view' && canContinue.value && hasPerm('sal:order_change:add'))
const canUnauditInView = computed(
  () => mode.value === 'view' && doc.value?.status === 'approved' && hasPerm('sal:order:unaudit'),
)
const canCloseInView = computed(() => mode.value === 'view' && canContinue.value && hasPerm('sal:order:close'))
const canReopenInView = computed(() => mode.value === 'view' && doc.value?.status === 'closed' && hasPerm('sal:order:reopen'))
const canDeleteInView = computed(() => mode.value === 'view' && doc.value?.status === 'draft' && hasPerm('sal:order:remove'))

const hasMoreActions = computed(
  () => canChangeInView.value || canUnauditInView.value || canCloseInView.value || canDeleteInView.value,
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/order')
  } else {
    router.replace('/sal/order')
  }
}

async function handleCancelEdit() {
  if (formRef.value?.isDirty()) {
    try {
      await ElMessageBox.confirm(t('sal.common.discardEditMsg'), t('sal.common.discardTitle'), {
        type: 'warning',
        confirmButtonText: t('sal.common.discardConfirm'),
        cancelButtonText: t('sal.common.continueEdit'),
      })
    } catch {
      return
    }
  }
  dirty.value = false
  if (orderId.value) {
    await formRef.value?.reload()
    void router.replace({ path: route.path, query: { id: orderId.value, mode: 'view' } })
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
  } finally {
    saving.value = false
  }
}

function goEditMode() {
  if (!orderId.value) return
  router.replace({ path: route.path, query: { id: orderId.value } })
}

async function handleViewSubmit() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    t('sal.order.submitConfirm', { billNo: doc.value.billNo }),
    t('sal.common.confirmSubmitTitle'),
  )
  const res = await submitOrder(doc.value.id)
  ElMessage.success(res.docStatus === 'pending' ? t('sal.common.submittedWaitMsg') : t('sal.common.approvedDirectMsg'))
  await formRef.value?.reload()
}

async function handlePushOutbound() {
  if (!doc.value) return
  let whId = doc.value.warehouseId || undefined
  if (!whId) {
    const whs = await ensureWarehouses()
    whId = whs[0]?.id || undefined
  }
  const out = await pushOrderToOutbound(doc.value.id, whId)
  ElMessage.success(t('sal.order.pushSuccessEdit', { billNo: out.billNo }))
  router.push({ path: '/sal/outbound/edit', query: { id: out.id } })
}

async function handleReopen() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('sal.order.reopenConfirm', { billNo: doc.value.billNo }), t('sal.common.confirmReopenTitle'))
  await reopenOrder(doc.value.id)
  ElMessage.success(t('sal.common.reopenedMsg'))
  await formRef.value?.reload()
}

const wbVisible = ref(false)
const wbSourceLines = ref<WorkbenchSourceLine[]>([])
const wbSubmitting = ref(false)
const batchResultVisible = ref(false)
const batchResultBills = ref<Array<{ id: string; billNo: string; lineCount: number; totalQty: string | number }>>([])

const wbWarehouseOptions = computed(() =>
  warehouses.value.map((w) => ({ id: w.id, label: w.whName })),
)

async function openSalDetailWorkbench() {
  if (!doc.value) return
  const whs = await ensureWarehouses()
  const whMap = new Map(whs.map((w) => [w.id, w.whName]))
  const lines: WorkbenchSourceLine[] = []
  for (const it of doc.value.items || []) {
    const rem = Number(it.qty || 0) - Number(it.linkedQty || 0)
    if (!it.id || it.closed || rem <= 1e-9) continue
    const whId = it.warehouseId || doc.value.warehouseId || whs[0]?.id || undefined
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
      partnerId: doc.value.customerId,
      partnerName: doc.value.customerName,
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

async function handleSalDetailWorkbenchSubmit(targets: WorkbenchTargetPayload[]) {
  wbSubmitting.value = true
  try {
    const res = await batchPushOrdersToOutbounds({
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
    })
    wbVisible.value = false
    await formRef.value?.reload()
    if (res.bills.length === 1) {
      ElMessage.success(t('erpKit.workbench.draftCreated', { billNo: res.bills[0].billNo }))
      router.push({ path: '/sal/outbound/edit', query: { id: res.bills[0].id } })
    } else if (res.bills.length > 1) {
      batchResultBills.value = res.bills
      batchResultVisible.value = true
    }
  } finally {
    wbSubmitting.value = false
  }
}

const viewSecondaryAction = computed<DocActionItem | null>(() => {
  if (canEditInView.value) return { key: 'edit', label: t('sal.common.edit') }
  return null
})

const viewPrimaryAction = computed<DocActionItem | null>(() => {
  if (canSubmitInView.value) return { key: 'submit', label: t('sal.common.submitApproval') }
  if (canPushInView.value) return { key: 'pushOutbound', label: t('sal.order.actionPushOutbound') }
  if (canReopenInView.value) return { key: 'reopen', label: t('sal.common.reopen') }
  return null
})

const viewPushOptions = computed<DocActionItem[]>(() => {
  if (viewPrimaryAction.value?.key !== 'pushOutbound') return []
  return [{ key: 'workbenchOutbound', label: t('sal.workbench.actSplitOutbound') }]
})

const viewMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const extItems: DocActionItem[] = []
  if (canChangeInView.value) extItems.push({ key: 'change', label: t('sal.order.actionStartChange') })
  const stateItems: DocActionItem[] = []
  if (doc.value?.docStatus === 'pending' && doc.value?.wfInstanceId && hasPerm('workflow:instance:withdraw')) {
    stateItems.push({ key: 'withdraw', label: '撤回审批' })
  }
  if (canUnauditInView.value) stateItems.push({ key: 'unaudit', label: t('sal.common.unaudit') })
  if (canCloseInView.value) stateItems.push({ key: 'close', label: t('sal.order.actionCloseOrder') })
  const dangerItems: DocActionItem[] = []
  if (hasPerm('sal:order:add')) dangerItems.push({ key: 'copy', label: '复制单据' })
  if (canDeleteInView.value) dangerItems.push({ key: 'delete', label: t('sal.common.deleteDraft'), danger: true })
  return [{ items: extItems }, { items: stateItems }, { items: dangerItems }]
})

function handleSalViewBarAction(cmd: string) {
  switch (cmd) {
    case 'edit':
      goEditMode()
      break
    case 'submit':
      void handleViewSubmit()
      break
    case 'pushOutbound':
      void handlePushOutbound()
      break
    case 'workbenchOutbound':
      void openSalDetailWorkbench()
      break
    case 'reopen':
      void handleReopen()
      break
    default:
      void handleMoreCommand(cmd)
  }
}

async function handleMoreCommand(cmd: string) {
  if (!doc.value) return
  switch (cmd) {
    case 'change':
      router.push({ path: '/sal/order-change/edit', query: { orderId: doc.value.id } })
      break
    case 'withdraw':
      if (await confirmWithdrawWorkflow(doc.value.wfInstanceId, doc.value.billNo)) {
        await formRef.value?.reload()
      }
      break
    case 'copy':
      void router.push({ path: route.path, query: { copyFrom: doc.value.id } })
      break
    case 'unaudit':
      await ElMessageBox.confirm(t('sal.order.unauditConfirm', { billNo: doc.value.billNo }), t('sal.common.confirmUnauditTitle'))
      await unauditOrder(doc.value.id)
      ElMessage.success(t('sal.order.unauditReleasedMsg'))
      await formRef.value?.reload()
      break
    case 'close': {
      const { value: reason } = await ElMessageBox.prompt(
        t('sal.order.closeEditPromptMsg', { billNo: doc.value.billNo }),
        t('sal.order.actionCloseOrder'),
        { inputPlaceholder: t('sal.order.closeReasonPlaceholder'), confirmButtonText: t('sal.order.closeConfirmBtn') },
      )
      await closeOrder(doc.value.id, reason || '')
      ElMessage.success(t('sal.order.closedEditMsg'))
      await formRef.value?.reload()
      break
    }
    case 'delete':
      await ElMessageBox.confirm(t('sal.order.deleteConfirm', { billNo: doc.value.billNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
      await deleteOrder(doc.value.id)
      ElMessage.success(t('sal.common.deletedMsg'))
      leaveToList()
      break
  }
}

function handleSaved(saved: SalOrder) {
  leavingAfterSave = true
  dirty.value = false
  doc.value = saved
}

function handleBack() {
  leaveToList()
}

onBeforeRouteLeave(async () => {
  if (leavingAfterSave || mode.value === 'view') return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('sal.common.leaveMsg'), t('sal.common.leaveTitle'), {
      type: 'warning',
      confirmButtonText: t('sal.common.leaveConfirm'),
      cancelButtonText: t('sal.common.stayOnPage'),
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
    :title="t('sal.order.title')"
    :mode="mode"
    :bill-no="doc?.billNo"
    :loading="loading"
    :status="statusMeta"
    :change-label="doc?.changed ? (doc?.lastChangeBillNo ? t('sal.order.changedWithNo', { billNo: doc.lastChangeBillNo }) : t('sal.order.changedTag')) : ''"
    :closed="doc?.closed"
    :badges="badges"
    :dirty="dirty"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode === 'view'">
        <DocActionBar
          :secondary="viewSecondaryAction"
          :primary="viewPrimaryAction"
          :push-options="viewPushOptions"
          :more-groups="viewMoreGroups"
          :more-label="t('sal.common.more')"
          @action="handleSalViewBarAction"
        />
      </template>
      <template v-else>
        <el-button size="small" @click="handleCancelEdit">{{ t('sal.common.cancel') }}</el-button>
        <el-button v-if="canSave" size="small" :type="canSubmitInEdit ? undefined : 'primary'" :loading="saving" @click="handleSave">{{ t('sal.common.saveDraft') }}</el-button>
        <el-button v-if="canSubmitInEdit" size="small" type="primary" :loading="saving" @click="handleSubmit">
          {{ t('sal.common.submitApproval') }}
        </el-button>
      </template>
    </template>

    <OrderForm
      ref="formRef"
      :order-id="orderId"
      :copy-from-id="copyFromId"
      :readonly="mode === 'view'"
      @loaded="doc = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
      @source-quote-no="sourceQuoteNo = $event"
    />
    <SplitMergeWorkbench
      v-model="wbVisible"
      :title="t('sal.workbench.titleOrderToOutbound')"
      :target-label="t('sal.workbench.targetOutbound')"
      :partner-label="t('sal.workbench.customerLabel')"
      :require-partner="true"
      :editable-partner="false"
      :require-warehouse="true"
      :warehouse-options="wbWarehouseOptions"
      :source-lines="wbSourceLines"
      :submitting="wbSubmitting"
      @submit="handleSalDetailWorkbenchSubmit"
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
                router.push({ path: '/sal/outbound/edit', query: { id: row.id } })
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
