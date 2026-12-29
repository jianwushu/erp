<script setup lang="ts">
/**
 * 采购询价单专属新建 / 编辑 / 查看页（/pur/rfq/edit）。
 * 风格 A+：顶栏未保存指示、源单胶囊、主/次/更多三段式动作。
 */
import { computed, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocActionBar,
  DocFormPage,
  unifiedStatusMeta,
  type DocActionItem,
  type DocActionMoreGroup,
  type DocFormPageBadge,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
} from '@/erp-kit'
import type { MdmItem } from '@/modules/erp/mdm/api'
import {
  closeRFQ,
  deleteRFQ,
  getRFQ,
  pushRFQToOrder,
  pushRFQToPriceList,
  reopenRFQ,
  submitRFQ,
  type PurCurrencyOption,
  type PurRFQ,
  type PurSupplierOption,
  type PurTaxRateOption,
} from '@/modules/erp/pur/api'
import QuickQuoteDrawer from '../../../components/QuickQuoteDrawer.vue'
import CompareDrawer from '../CompareDrawer.vue'
import RfqForm from '../form.vue'
import { useTabActions } from '@/kernel'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const closeRouteTab = useTabActions()?.closeRouteTab ?? null

const docId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!docId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const pushing = ref(false)
const doc = ref<PurRFQ | null>(null)
const formRef = ref<InstanceType<typeof RfqForm> | null>(null)
const compareRef = ref<InstanceType<typeof CompareDrawer> | null>(null)
let leavingAfterSave = false

const items = ref<MdmItem[]>([])
const suppliers = ref<PurSupplierOption[]>([])
const currencies = ref<PurCurrencyOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])

function onMasterLoaded(payload: {
  items: MdmItem[]
  suppliers: PurSupplierOption[]
  currencies: PurCurrencyOption[]
  taxRates: PurTaxRateOption[]
}) {
  items.value = payload.items
  suppliers.value = payload.suppliers
  currencies.value = payload.currencies
  taxRates.value = payload.taxRates
}

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'pur:rfq:add'
      : mode.value === 'edit'
        ? 'pur:rfq:edit'
        : 'pur:rfq:list'
  if (hasPerm(perm)) return true
  const action = t(
    mode.value === 'create'
      ? 'pur.common.actions.add'
      : mode.value === 'edit'
        ? 'pur.common.actions.edit'
        : 'pur.common.actions.view',
  )
  ElMessage.warning(t('pur.common.messages.noPerm', { doc: t('pur.rfq.docName'), action }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/rfq')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const execMeta = computed(() => {
  const d = doc.value
  if (!d) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const m = unifiedStatusMeta(d.status, d.statusLabel, d.statusTag)
  const tagType: DocFormPageStatusType = d.status === 'in_progress' ? 'teal' : m.tagType
  return { label: m.label, tagType }
})

const badges = computed<DocFormPageBadge[]>(() => {
  const d = doc.value
  if (!d) return []
  const list: DocFormPageBadge[] = []
  if (d.supplierCount !== undefined) {
    list.push({
      label: t('pur.rfq.badgeQuoted', { quoted: d.quotedCount || 0, total: d.supplierCount }),
      type: 'primary',
      effect: 'plain',
    })
  }
  if (d.pushedOrderNos?.length) {
    list.push({
      label: t('pur.rfq.badgePushedOrders', { count: d.pushedOrderNos.length }),
      type: 'success',
      effect: 'plain',
    })
  }
  return list
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  if (!doc.value?.sourcePrId || !doc.value?.sourcePrNo) return null
  return {
    label: t('pur.requisition.docName'),
    billNo: doc.value.sourcePrNo,
    onClick: () =>
      router.push({ path: '/pur/requisition/edit', query: { id: doc.value!.sourcePrId!, mode: 'view' } }),
  }
})

const isEditableStatus = computed(
  () => !!doc.value && (doc.value.docStatus === 'draft' || doc.value.docStatus === 'rejected') && !doc.value.closed,
)

const canSubmit = computed(
  () => (mode.value === 'create' || (mode.value === 'edit' && isEditableStatus.value)) && hasPerm('pur:rfq:submit'),
)

const isAwardPending = computed(() => Boolean(doc.value && doc.value.rfqStatus !== 'awarded' && doc.value.awardStatus === 'pending'))
const isAwardRejected = computed(() => Boolean(doc.value && doc.value.rfqStatus !== 'awarded' && doc.value.awardStatus === 'rejected'))

const canQuoteCurrent = computed(() => {
  const d = doc.value
  return Boolean(d && d.docStatus === 'approved' && !d.closed && d.rfqStatus !== 'awarded' && d.awardStatus !== 'pending')
})

const canPushPriceList = computed(
  () => Boolean(doc.value && doc.value.rfqStatus === 'awarded' && hasPerm('pur:price_list:add')),
)
const canPushOrder = computed(
  () => Boolean(doc.value && doc.value.rfqStatus === 'awarded' && !doc.value.closed && !doc.value.pushedOrderNos?.length && hasPerm('pur:order:add')),
)
const canClose = computed(
  () => Boolean(doc.value && doc.value.docStatus === 'approved' && !doc.value.closed && !isAwardPending.value && hasPerm('pur:rfq:close')),
)
const canReopen = computed(
  () => Boolean(doc.value && doc.value.closed && !doc.value.pushedOrderNos?.length && hasPerm('pur:rfq:reopen')),
)
const canDelete = computed(
  () => Boolean(doc.value && isEditableStatus.value && hasPerm('pur:rfq:remove')),
)
const hasMoreActions = computed(
  () => canPushPriceList.value || canClose.value || canReopen.value || canDelete.value || (canQuoteCurrent.value && hasPerm('pur:rfq:award')),
)

// 页内快速报价抽屉 & 比价定标抽屉
const quickQuoteVisible = ref(false)
const quickQuoteRFQ = ref<PurRFQ | null>(null)
const quickQuoteSupplierId = ref<string | undefined>(undefined)
const quickQuoteId = ref<string | undefined>(undefined)
const compareVisible = ref(false)
const compareRfqId = ref('')

async function openQuickQuote(rfqId: string, supplierId?: string, quoteId?: string) {
  const detail = doc.value?.id === rfqId && doc.value.items?.length ? doc.value : await getRFQ(rfqId)
  quickQuoteRFQ.value = detail
  quickQuoteSupplierId.value = supplierId
  quickQuoteId.value = quoteId
  quickQuoteVisible.value = true
}

function openCompare(rfqId: string) {
  compareRfqId.value = rfqId
  compareVisible.value = true
}

async function onQuickQuoteSaved(rfqId: string) {
  await formRef.value?.reload()
  if (doc.value?.id === rfqId) quickQuoteRFQ.value = doc.value
  if (compareVisible.value && compareRfqId.value === rfqId) {
    await compareRef.value?.refresh(rfqId)
  }
}

async function onCompareChanged() {
  await formRef.value?.reload()
}

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/rfq')
  } else {
    router.replace('/pur/rfq')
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

async function handleSubmitFromEdit() {
  if (!formRef.value || saving.value) return
  saving.value = true
  try {
    const ok = await formRef.value.handleSubmit()
    if (ok) leaveToList()
  } catch {
    // 取消确认
  } finally {
    saving.value = false
  }
}

async function handleSubmitFromView() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    t('pur.rfq.publishConfirm', { billNo: doc.value.billNo }),
    t('pur.rfq.publishTitle'),
  )
  await submitRFQ(doc.value.id)
  ElMessage.success(t('pur.rfq.publishedSuccess'))
  await formRef.value?.reload()
}

function handleSwitchToEdit() {
  if (!docId.value) return
  void router.replace({ path: route.path, query: { id: docId.value } })
}

async function handlePushPriceList(pushMode: 'new' | 'change') {
  if (!doc.value) return
  const modeLabel = t(pushMode === 'change' ? 'pur.rfq.pushPriceModeChange' : 'pur.rfq.pushPriceModeNew')
  await ElMessageBox.confirm(t('pur.rfq.pushPriceConfirm', { mode: modeLabel }), t('pur.rfq.pushPriceTitle'))
  pushing.value = true
  try {
    const res = await pushRFQToPriceList(doc.value.id, { mode: pushMode })
    ElMessage.success(t('pur.rfq.generatedSuccess', { billNos: res.createdBillNos.join(', ') }))
    await formRef.value?.reload()
  } finally {
    pushing.value = false
  }
}

async function handlePushOrder() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    t('pur.rfq.pushOrderConfirm', { billNo: doc.value.billNo || '' }),
    t('pur.rfq.pushOrderTitle'),
    { confirmButtonText: t('pur.rfq.confirmPushBtn'), cancelButtonText: t('pur.common.actions.cancel') },
  )
  pushing.value = true
  try {
    const res = await pushRFQToOrder(doc.value.id)
    ElMessage.success(t('pur.rfq.pushedOrdersSuccess', { billNos: res.createdBillNos.join(', ') }))
    await formRef.value?.reload()
  } finally {
    pushing.value = false
  }
}

async function handleClose() {
  if (!doc.value) return
  const awarded = doc.value.rfqStatus === 'awarded'
  const actionLabel = t(awarded ? 'pur.rfq.closeActionFinish' : 'pur.rfq.closeActionTerminate')
  const message = t(awarded ? 'pur.rfq.closeFinishConfirm' : 'pur.rfq.closeTerminateConfirm', { billNo: doc.value.billNo })
  const { value } = await ElMessageBox.prompt(message, t('pur.rfq.closePromptTitle', { action: actionLabel, billNo: doc.value.billNo }), {
    inputPlaceholder: t('pur.rfq.closeReasonPlaceholder'),
    confirmButtonText: t('pur.rfq.confirmCloseAction', { action: actionLabel }),
    cancelButtonText: t('pur.common.actions.cancel'),
  })
  await closeRFQ(doc.value.id, value || '')
  ElMessage.success(t(awarded ? 'pur.rfq.finishedSuccess' : 'pur.rfq.terminatedSuccess'))
  await formRef.value?.reload()
}

async function handleReopen() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.rfq.reopenConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.reopenConfirmTitle'), {
    confirmButtonText: t('pur.common.actions.reopen'),
    cancelButtonText: t('pur.common.actions.cancel'),
    type: 'warning',
  })
  await reopenRFQ(doc.value.id)
  ElMessage.success(t('pur.rfq.reopenedSuccess'))
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.rfq.deleteConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteRFQ(doc.value.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  leaveToList()
}

function handleMoreCommand(cmd: string) {
  if (cmd === 'compare' && doc.value) openCompare(doc.value.id)
  else if (cmd === 'pushPriceNew') void handlePushPriceList('new')
  else if (cmd === 'pushPriceChange') void handlePushPriceList('change')
  else if (cmd === 'close') void handleClose()
  else if (cmd === 'reopen') void handleReopen()
  else if (cmd === 'delete') void handleDelete()
}

function handleBack() {
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/rfq')
  } else {
    router.push('/pur/rfq')
  }
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('pur.common.messages.leaveConfirmText', { doc: t('pur.rfq.docName') }), t('pur.common.messages.leaveConfirmTitle'), {
      type: 'warning',
      confirmButtonText: t('pur.common.actions.leave'),
      cancelButtonText: t('pur.common.actions.stayOnPage'),
    })
    return true
  } catch {
    return false
  }
})
const viewSecondaryAction = computed<DocActionItem | null>(() => {
  if (isEditableStatus.value && hasPerm('pur:rfq:edit')) {
    return { key: 'edit', label: t('pur.common.actions.edit') }
  }
  if (doc.value?.docStatus === 'approved' && !canQuoteCurrent.value && hasPerm('pur:rfq:award')) {
    return {
      key: 'viewCompare',
      label: t(doc.value.rfqStatus === 'awarded' ? 'pur.rfq.actViewCompareResult' : 'pur.rfq.actViewAwardApproval'),
    }
  }
  return null
})
const viewPrimaryAction = computed<DocActionItem | null>(() => {
  if (isEditableStatus.value && hasPerm('pur:rfq:submit')) {
    return { key: 'submit', label: t('pur.rfq.publishTitle') }
  }
  if (canQuoteCurrent.value && hasPerm('pur:quote:add')) {
    return { key: 'enterQuote', label: t('pur.rfq.actEnterQuote') }
  }
  if (canPushOrder.value) {
    return { key: 'pushOrder', label: t('pur.rfq.pushOrderTitle'), loading: pushing.value }
  }
  return null
})
const viewMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const extItems: DocActionItem[] = []
  if (canQuoteCurrent.value && hasPerm('pur:rfq:award')) {
    extItems.push({ key: 'compare', label: t(isAwardRejected.value ? 'pur.rfq.actReaward' : 'pur.rfq.actCompare') })
  }
  if (canPushPriceList.value) {
    extItems.push({ key: 'pushPriceNew', label: t('pur.rfq.actPushPriceNew') })
    extItems.push({ key: 'pushPriceChange', label: t('pur.rfq.actPushPriceChange') })
  }
  const stateItems: DocActionItem[] = []
  if (canClose.value && doc.value) {
    stateItems.push({
      key: 'close',
      label: t(doc.value.rfqStatus === 'awarded' ? 'pur.rfq.actFinishDoc' : 'pur.rfq.closeActionTerminate'),
    })
  }
  if (canReopen.value) stateItems.push({ key: 'reopen', label: t('pur.common.actions.reopen') })
  const dangerItems: DocActionItem[] = []
  if (canDelete.value) dangerItems.push({ key: 'delete', label: t('pur.common.actions.deleteDoc'), danger: true })
  return [{ items: extItems }, { items: stateItems }, { items: dangerItems }]
})
function handleViewBarAction(cmd: string) {
  if (cmd === 'edit') handleSwitchToEdit()
  else if (cmd === 'viewCompare' && doc.value) openCompare(doc.value.id)
  else if (cmd === 'submit') void handleSubmitFromView()
  else if (cmd === 'enterQuote' && doc.value) openQuickQuote(doc.value.id)
  else if (cmd === 'pushOrder') void handlePushOrder()
  else handleMoreCommand(cmd)
}
</script>

<template>
  <DocFormPage
    v-if="allowed"
    :title="t('pur.rfq.docName')"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :status="doc ? execMeta : null"
    :closed="Boolean(doc?.closed)"
    :badges="badges"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button text size="small" @click="handleCancelEdit">{{ t('pur.common.actions.cancel') }}</el-button>
        <el-button size="small" :type="canSubmit ? 'default' : 'primary'" :loading="saving" @click="handleSave">
          {{ t('pur.common.actions.saveDraft') }}
        </el-button>
        <el-button v-if="canSubmit" size="small" type="primary" :loading="saving" @click="handleSubmitFromEdit">
          {{ t('pur.rfq.publishTitle') }}
        </el-button>
      </template>

      <template v-else-if="doc">
        <DocActionBar
          :secondary="viewSecondaryAction"
          :primary="viewPrimaryAction"
          :more-groups="viewMoreGroups"
          :more-label="t('pur.common.actions.more')"
          @action="handleViewBarAction"
        />
      </template>
    </template>

    <RfqForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
      @master-loaded="onMasterLoaded"
      @open-quote="(p) => openQuickQuote(p.rfqId, p.supplierId, p.quoteId)"
    />

    <QuickQuoteDrawer
      v-model="quickQuoteVisible"
      :rfq="quickQuoteRFQ"
      :initial-supplier-id="quickQuoteSupplierId"
      :quote-id="quickQuoteId"
      :items="items"
      :suppliers="suppliers"
      :currencies="currencies"
      :tax-rates="taxRates"
      @saved="onQuickQuoteSaved"
      @go-compare="openCompare"
    />

    <CompareDrawer
      ref="compareRef"
      v-model="compareVisible"
      :rfq-id="compareRfqId"
      @open-quote="(id) => openQuickQuote(id)"
      @changed="onCompareChanged"
    />
  </DocFormPage>
</template>
