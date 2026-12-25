<script setup lang="ts">
/**
 * 供应商报价单专属新建 / 编辑 / 查看页（/pur/quote/edit）。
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
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
} from '@/erp-kit'
import {
  confirmQuote,
  deleteQuote,
  pushRFQToOrder,
  rejectQuote,
  type PurQuote,
} from '@/modules/scm/pur/api'
import QuoteForm from '../form.vue'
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
const prefillRfqId = computed(() => (typeof route.query.rfqId === 'string' ? route.query.rfqId : ''))
const prefillSupplierId = computed(() =>
  typeof route.query.supplierId === 'string' ? route.query.supplierId : '',
)

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const doc = ref<PurQuote | null>(null)
const formRef = ref<InstanceType<typeof QuoteForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'pur:quote:add'
      : mode.value === 'edit'
        ? 'pur:quote:edit'
        : 'pur:quote:list'
  if (hasPerm(perm)) return true
  const action = t(
    mode.value === 'create'
      ? 'pur.common.actions.add'
      : mode.value === 'edit'
        ? 'pur.common.actions.edit'
        : 'pur.common.actions.view',
  )
  ElMessage.warning(t('pur.common.messages.noPerm', { doc: t('pur.quote.docName'), action }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/quote')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const execMeta = computed(() => {
  if (!doc.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const m = unifiedStatusMeta(doc.value.status, doc.value.statusLabel, doc.value.statusTag)
  const tagType: DocFormPageStatusType = doc.value.status === 'in_progress' ? 'teal' : m.tagType
  return { label: m.label, tagType }
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  if (!doc.value?.rfqId || !doc.value?.rfqBillNo) return null
  return {
    label: t('pur.rfq.docName'),
    billNo: doc.value.rfqBillNo,
    onClick: () => router.push({ path: '/pur/rfq/edit', query: { id: doc.value!.rfqId!, mode: 'view' } }),
  }
})

const isEditableStatus = computed(
  () => !!doc.value && (doc.value.quoteStatus === 'draft' || doc.value.quoteStatus === 'rejected'),
)
const canReject = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.quoteStatus === 'confirmed' && hasPerm('pur:quote:confirm'),
)
const canDelete = computed(
  () => mode.value === 'view' && isEditableStatus.value && hasPerm('pur:quote:remove'),
)
const hasMoreActions = computed(() => canReject.value || canDelete.value)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/quote')
  } else {
    router.replace('/pur/quote')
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

async function handleSave(autoConfirm = false) {
  if (!formRef.value || saving.value) return
  saving.value = true
  try {
    const ok = await formRef.value.handleSave(autoConfirm)
    if (ok) leaveToList()
  } finally {
    saving.value = false
  }
}

function handleSwitchToEdit() {
  if (!docId.value) return
  void router.replace({ path: route.path, query: { id: docId.value } })
}

async function handleConfirm() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.quote.confirmQuotePrompt', { billNo: doc.value.billNo }), t('pur.quickQuote.confirmQuote'))
  await confirmQuote(doc.value.id)
  ElMessage.success(t('pur.quote.confirmedSuccess'))
  await formRef.value?.reload()
}

async function handleReject() {
  if (!doc.value) return
  const { value } = await ElMessageBox.prompt(t('pur.quickQuote.rejectPrompt'), t('pur.quickQuote.rejectTitle', { billNo: doc.value.billNo }))
  await rejectQuote(doc.value.id, value || '')
  ElMessage.success(t('pur.quote.rejectedSuccess'))
  await formRef.value?.reload()
}

async function handlePushOrder() {
  if (!doc.value?.rfqId) return
  await ElMessageBox.confirm(
    t('pur.quote.pushOrderConfirm', { billNo: doc.value.rfqBillNo || '' }),
    t('pur.rfq.pushOrderTitle'),
    { confirmButtonText: t('pur.rfq.confirmPushBtn'), cancelButtonText: t('pur.common.actions.cancel') },
  )
  const res = await pushRFQToOrder(doc.value.rfqId)
  ElMessage.success(t('pur.quote.pushedOrdersSuccess', { billNos: res.createdBillNos.join(', ') }))
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.quote.deleteConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteQuote(doc.value.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  leaveToList()
}

function handleMoreCommand(cmd: string) {
  if (cmd === 'reject') void handleReject()
  else if (cmd === 'delete') void handleDelete()
}

function handleBack() {
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/quote')
  } else {
    router.push('/pur/quote')
  }
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('pur.common.messages.leaveConfirmText', { doc: t('pur.quote.docName') }), t('pur.common.messages.leaveConfirmTitle'), {
      type: 'warning',
      confirmButtonText: t('pur.common.actions.leave'),
      cancelButtonText: t('pur.common.actions.stayOnPage'),
    })
    return true
  } catch {
    return false
  }
})
const viewSecondaryAction = computed<DocActionItem | null>(() =>
  isEditableStatus.value && hasPerm('pur:quote:edit') ? { key: 'edit', label: t('pur.common.actions.edit') } : null,
)
const viewPrimaryAction = computed<DocActionItem | null>(() => {
  if (isEditableStatus.value && hasPerm('pur:quote:confirm')) {
    return { key: 'confirm', label: t('pur.quickQuote.confirmQuote') }
  }
  if (doc.value?.quoteStatus === 'awarded' && doc.value?.rfqId && hasPerm('pur:order:add')) {
    return { key: 'pushOrder', label: t('pur.rfq.pushOrderTitle') }
  }
  return null
})
const viewMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const stateItems: DocActionItem[] = []
  if (canReject.value) stateItems.push({ key: 'reject', label: t('pur.quote.actRejectQuote') })
  const dangerItems: DocActionItem[] = []
  if (canDelete.value) dangerItems.push({ key: 'delete', label: t('pur.common.actions.deleteDoc'), danger: true })
  return [{ items: stateItems }, { items: dangerItems }]
})
function handleViewBarAction(cmd: string) {
  if (cmd === 'edit') handleSwitchToEdit()
  else if (cmd === 'confirm') void handleConfirm()
  else if (cmd === 'pushOrder') void handlePushOrder()
  else handleMoreCommand(cmd)
}
</script>

<template>
  <DocFormPage
    v-if="allowed"
    :title="t('pur.quote.docName')"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :status="doc ? execMeta : null"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button text size="small" @click="handleCancelEdit">{{ t('pur.common.actions.cancel') }}</el-button>
        <el-button size="small" :loading="saving" @click="handleSave(false)">{{ t('pur.quickQuote.saveAsDraft') }}</el-button>
        <el-button
          v-perm="'pur:quote:confirm'"
          size="small"
          type="primary"
          :loading="saving"
          @click="handleSave(true)"
        >
          {{ t('pur.quote.actSaveAndConfirm') }}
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

    <QuoteForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      :prefill-rfq-id="prefillRfqId"
      :prefill-supplier-id="prefillSupplierId"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />
  </DocFormPage>
</template>
