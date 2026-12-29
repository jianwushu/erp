<script setup lang="ts">
/**
 * 生产完工入库单专属新建/编辑/查看页：
 * - /mfg/receipt/edit           → 新建（mfg:receipt:add）
 * - /mfg/receipt/edit?id=xxx    → 编辑（mfg:receipt:edit）
 * - /mfg/receipt/edit?id=xxx&mode=view → 查看（mfg:receipt:list）
 * 风格 A+：顶栏源单胶囊、未保存指示、主/次/更多三段式操作。
 */
import { computed, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { DocActionBar, DocFormPage, type DocActionItem, type DocActionMoreGroup, type DocFormPageSourceRef } from '@/erp-kit'
import ReceiptForm from '../form.vue'
import { auditMfgReceipt, deleteMfgReceipt, unauditMfgReceipt, type MfgReceiptView } from '@/modules/erp/mfg/api'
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
const currentDoc = ref<MfgReceiptView | null>(null)
const formRef = ref<InstanceType<typeof ReceiptForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'mfg:receipt:add' : mode.value === 'edit' ? 'mfg:receipt:edit' : 'mfg:receipt:list'
  if (hasPerm(perm)) return true
  const action =
    mode.value === 'create'
      ? t('mfg.common.messages.permAction.create')
      : mode.value === 'edit'
        ? t('mfg.common.messages.permAction.edit')
        : t('mfg.common.messages.permAction.view')
  ElMessage.warning(t('mfg.common.messages.noPerm', { doc: t('mfg.receipt.title'), action }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/mfg/receipt')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const d = currentDoc.value
  if (!d?.orderBillNo) return null
  return {
    label: t('mfg.common.fields.order'),
    billNo: d.orderBillNo,
    onClick: () => {
      if (d.orderId) {
        router.push({ path: '/mfg/order/edit', query: { id: d.orderId, mode: 'view' } })
      } else {
        router.push({ path: '/mfg/order', query: { billNo: d.orderBillNo } })
      }
    },
  }
})

const canEdit = computed(
  () => !!currentDoc.value && (currentDoc.value.docStatus === 'draft' || currentDoc.value.docStatus === 'rejected'),
)
const canAudit = computed(() => currentDoc.value?.docStatus === 'draft' && hasPerm('mfg:receipt:audit'))
const showUnaudit = computed(
  () =>
    !!currentDoc.value &&
    currentDoc.value.docStatus === 'approved' &&
    hasPerm('mfg:receipt:unaudit'),
)
const unauditDisabled = computed(() => currentDoc.value?.canUnaudit === false)
const unauditTooltip = computed(() => (unauditDisabled.value ? currentDoc.value?.unauditBlockedReason || '存在下游单据，当前不可反审核' : undefined))
const canDelete = computed(() => currentDoc.value?.docStatus === 'draft' && hasPerm('mfg:receipt:remove'))
const hasMoreActions = computed(() => showUnaudit.value || canDelete.value)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/mfg/receipt')
  } else {
    router.replace('/mfg/receipt')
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

function handleSwitchToEdit() {
  if (!docId.value) return
  router.replace({ path: route.path, query: { id: docId.value } })
}

async function handleAudit() {
  if (!currentDoc.value) return
  await ElMessageBox.confirm(
    t('mfg.receipt.confirm.audit', { billNo: currentDoc.value.billNo }),
    t('mfg.common.confirm.auditPostTitle'),
  )
  await auditMfgReceipt(currentDoc.value.id)
  ElMessage.success(t('mfg.receipt.messages.audited'))
  await formRef.value?.reload()
}

async function handleMoreCommand(cmd: string) {
  if (!currentDoc.value) return
  switch (cmd) {
    case 'unaudit':
      await ElMessageBox.confirm(
        t('mfg.receipt.confirm.unaudit', { billNo: currentDoc.value.billNo }),
        t('mfg.common.confirm.unauditTitle'),
        { type: 'warning' },
      )
      await unauditMfgReceipt(currentDoc.value.id)
      ElMessage.success(t('mfg.common.messages.unauditedReversal'))
      await formRef.value?.reload()
      break
    case 'delete':
      await ElMessageBox.confirm(
        t('mfg.receipt.confirm.delete', { billNo: currentDoc.value.billNo }),
        t('mfg.common.confirm.deleteTitle'),
        { type: 'warning' },
      )
      await deleteMfgReceipt(currentDoc.value.id)
      ElMessage.success(t('mfg.common.messages.deleted'))
      leaveToList()
      break
  }
}

function handleSaved(saved: MfgReceiptView | null) {
  leavingAfterSave = true
  dirty.value = false
  if (saved) currentDoc.value = saved
}

function handleBack() {
  leaveToList()
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('mfg.receipt.confirm.leave'), t('mfg.common.confirm.leaveTitle'), {
      type: 'warning',
      confirmButtonText: t('mfg.common.confirm.leaveBtn'),
      cancelButtonText: t('mfg.common.confirm.stayBtn'),
    })
    return true
  } catch {
    return false
  }
})
const viewSecondaryAction = computed<DocActionItem | null>(() =>
  canEdit.value && hasPerm('mfg:receipt:edit') ? { key: 'edit', label: t('mfg.common.actions.edit') } : null,
)
const viewPrimaryAction = computed<DocActionItem | null>(() =>
  canAudit.value ? { key: 'audit', label: t('mfg.common.actions.auditPost') } : null,
)
const viewMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const stateItems: DocActionItem[] = []
  if (showUnaudit.value) {
    stateItems.push({
      key: 'unaudit',
      label: t('mfg.common.actions.unaudit'),
      disabled: unauditDisabled.value,
      tooltip: unauditTooltip.value,
    })
  }
  const dangerItems: DocActionItem[] = []
  if (canDelete.value) dangerItems.push({ key: 'delete', label: t('mfg.common.actions.deleteDraft'), danger: true })
  return [{ items: stateItems }, { items: dangerItems }]
})
function handleViewBarAction(cmd: string) {
  if (cmd === 'edit') handleSwitchToEdit()
  else if (cmd === 'audit') void handleAudit()
  else void handleMoreCommand(cmd)
}
</script>

<template>
  <DocFormPage
    v-if="allowed"
    :title="t('mfg.receipt.title')"
    :mode="mode"
    :loading="loading"
    :bill-no="currentDoc?.billNo || ''"
    :doc-status="currentDoc?.docStatus || ''"
    :dirty="dirty"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button size="small" @click="handleCancelEdit">{{ t('mfg.common.actions.cancel') }}</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">{{ t('mfg.common.actions.save') }}</el-button>
      </template>
      <template v-else>
        <DocActionBar
          :secondary="viewSecondaryAction"
          :primary="viewPrimaryAction"
          :more-groups="viewMoreGroups"
          :more-label="t('mfg.common.actions.more')"
          @action="handleViewBarAction"
        />
      </template>
    </template>

    <ReceiptForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="currentDoc = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
  </DocFormPage>
</template>
