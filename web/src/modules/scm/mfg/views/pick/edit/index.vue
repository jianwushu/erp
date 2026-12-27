<script setup lang="ts">
/**
 * 生产领料单专属新建/编辑/查看页：
 * - /mfg/pick/edit           → 新建（mfg:pick:add）
 * - /mfg/pick/edit?id=xxx    → 编辑（mfg:pick:edit）
 * - /mfg/pick/edit?id=xxx&mode=view → 查看（mfg:pick:list）
 * 风格 A+：顶栏源单胶囊、未保存指示、主/次/更多三段式操作。
 */
import { computed, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { DocActionBar, DocFormPage, type DocActionItem, type DocActionMoreGroup, type DocFormPageSourceRef } from '@/erp-kit'
import PickForm from '../form.vue'
import { useTabActions } from '@/kernel'
import {
  auditMfgPick,
  deleteMfgPick,
  metaOf,
  PICK_TYPE_OPTIONS,
  pushReceiptFromPick,
  pushReturnFromPick,
  unauditMfgPick,
  type MfgPickView,
} from '@/modules/scm/mfg/api'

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
const currentDoc = ref<MfgPickView | null>(null)
const formRef = ref<InstanceType<typeof PickForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'mfg:pick:add' : mode.value === 'edit' ? 'mfg:pick:edit' : 'mfg:pick:list'
  if (hasPerm(perm)) return true
  const action =
    mode.value === 'create'
      ? t('mfg.common.messages.permAction.create')
      : mode.value === 'edit'
        ? t('mfg.common.messages.permAction.edit')
        : t('mfg.common.messages.permAction.view')
  ElMessage.warning(t('mfg.common.messages.noPerm', { doc: t('mfg.pick.title'), action }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/mfg/pick')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const execMeta = computed(() => {
  if (!currentDoc.value) return { label: '', tagType: 'info' as const }
  if (currentDoc.value.isOverPick) return { label: t('mfg.common.pickType.over'), tagType: 'danger' as const }
  const m = metaOf(PICK_TYPE_OPTIONS, currentDoc.value.pickType)
  return { label: m.label, tagType: m.tagType || ('info' as const) }
})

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
const canAudit = computed(() => currentDoc.value?.docStatus === 'draft' && hasPerm('mfg:pick:audit'))
const canPushReturn = computed(
  () =>
    !!currentDoc.value &&
    currentDoc.value.docStatus === 'approved' &&
    Number(currentDoc.value.remainReturnQty || 0) > 0 &&
    hasPerm('mfg:return:add'),
)
const canPushReceipt = computed(
  () =>
    !!currentDoc.value &&
    currentDoc.value.docStatus === 'approved' &&
    Number(currentDoc.value.remainReceiptQty || 0) > 0 &&
    hasPerm('mfg:receipt:add'),
)
const showUnaudit = computed(
  () =>
    !!currentDoc.value &&
    currentDoc.value.docStatus === 'approved' &&
    hasPerm('mfg:pick:unaudit'),
)
const unauditDisabled = computed(() => currentDoc.value?.canUnaudit === false)
const unauditTooltip = computed(() => (unauditDisabled.value ? currentDoc.value?.unauditBlockedReason || '存在下游单据，当前不可反审核' : undefined))
const canDelete = computed(() => currentDoc.value?.docStatus === 'draft' && hasPerm('mfg:pick:remove'))

const viewPrimaryAction = computed(() => {
  if (canAudit.value) return 'audit'
  if (canPushReceipt.value) return 'pushReceipt'
  if (canPushReturn.value) return 'pushReturn'
  return ''
})

const hasMoreActions = computed(
  () =>
    (canPushReturn.value && viewPrimaryAction.value !== 'pushReturn') ||
    showUnaudit.value ||
    canDelete.value,
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/mfg/pick')
  } else {
    router.replace('/mfg/pick')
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
    t('mfg.pick.confirm.audit', { billNo: currentDoc.value.billNo }),
    t('mfg.common.confirm.auditPostTitle'),
  )
  await auditMfgPick(currentDoc.value.id)
  ElMessage.success(t('mfg.pick.messages.audited'))
  await formRef.value?.reload()
}

async function handleUnaudit() {
  if (!currentDoc.value) return
  await ElMessageBox.confirm(
    t('mfg.pick.confirm.unaudit', { billNo: currentDoc.value.billNo }),
    t('mfg.common.confirm.unauditTitle'),
    { type: 'warning' },
  )
  await unauditMfgPick(currentDoc.value.id)
  ElMessage.success(t('mfg.common.messages.unauditedReversal'))
  await formRef.value?.reload()
}

async function handlePushReturn() {
  if (!currentDoc.value) return
  const res = await pushReturnFromPick(currentDoc.value.id)
  ElMessage.success(t('mfg.pick.messages.pushReturnSuccess', { billNo: res.billNo }))
  await formRef.value?.reload()
  router.push({ path: '/mfg/return/edit', query: { id: res.id } })
}

async function handlePushReceipt() {
  if (!currentDoc.value) return
  const res = await pushReceiptFromPick(currentDoc.value.id)
  ElMessage.success(t('mfg.pick.messages.pushReceiptSuccess', { billNo: res.billNo }))
  await formRef.value?.reload()
  router.push({ path: '/mfg/receipt/edit', query: { id: res.id } })
}

async function handleDelete() {
  if (!currentDoc.value) return
  await ElMessageBox.confirm(
    t('mfg.pick.confirm.delete', { billNo: currentDoc.value.billNo }),
    t('mfg.common.confirm.deleteTitle'),
    { type: 'warning' },
  )
  await deleteMfgPick(currentDoc.value.id)
  ElMessage.success(t('mfg.common.messages.deleted'))
  leaveToList()
}

async function handleMoreCommand(cmd: string) {
  switch (cmd) {
    case 'pushReturn':
      await handlePushReturn()
      break
    case 'unaudit':
      await handleUnaudit()
      break
    case 'delete':
      await handleDelete()
      break
  }
}

function handleSaved(saved: MfgPickView | null) {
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
    await ElMessageBox.confirm(t('mfg.pick.confirm.leave'), t('mfg.common.confirm.leaveTitle'), {
      type: 'warning',
      confirmButtonText: t('mfg.common.confirm.leaveBtn'),
      cancelButtonText: t('mfg.common.confirm.stayBtn'),
    })
    return true
  } catch {
    return false
  }
})
const barSecondaryAction = computed<DocActionItem | null>(() =>
  canEdit.value && hasPerm('mfg:pick:edit') ? { key: 'edit', label: t('mfg.common.actions.edit') } : null,
)
const barPrimaryAction = computed<DocActionItem | null>(() => {
  if (viewPrimaryAction.value === 'audit') return { key: 'audit', label: t('mfg.common.actions.auditPost') }
  if (viewPrimaryAction.value === 'pushReceipt') return { key: 'pushReceipt', label: t('mfg.pick.actions.pushReceipt') }
  if (viewPrimaryAction.value === 'pushReturn') return { key: 'pushReturn', label: t('mfg.pick.actions.pushReturn') }
  return null
})
const barMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const extItems: DocActionItem[] = []
  if (canPushReturn.value && viewPrimaryAction.value !== 'pushReturn') {
    extItems.push({ key: 'pushReturn', label: t('mfg.pick.actions.pushReturn') })
  }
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
  return [{ items: extItems }, { items: stateItems }, { items: dangerItems }]
})
function handleViewBarAction(cmd: string) {
  if (cmd === 'edit') handleSwitchToEdit()
  else if (cmd === 'audit') void handleAudit()
  else if (cmd === 'pushReceipt') void handlePushReceipt()
  else void handleMoreCommand(cmd)
}
</script>

<template>
  <DocFormPage
    v-if="allowed"
    :title="t('mfg.pick.title')"
    :mode="mode"
    :loading="loading"
    :bill-no="currentDoc?.billNo || ''"
    :doc-status="currentDoc?.docStatus || ''"
    :sub-status="execMeta"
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
          :secondary="barSecondaryAction"
          :primary="barPrimaryAction"
          :more-groups="barMoreGroups"
          :more-label="t('mfg.common.actions.more')"
          @action="handleViewBarAction"
        />
      </template>
    </template>

    <PickForm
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
