<script setup lang="ts">
/**
 * 生产订单专属新建/编辑/查看页：
 * - /mfg/order/edit           → 新建（mfg:order:add）
 * - /mfg/order/edit?id=xxx    → 编辑（mfg:order:edit）
 * - /mfg/order/edit?id=xxx&mode=view → 查看（mfg:order:list）
 * 风格 A+：未保存指示、主/次/更多三段式操作。
 */
import { computed, inject, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, unifiedStatusMeta, type DocFormPageStatusType } from '@/erp-kit'
import OrderForm from '../form.vue'
import {
  auditMfgOrder,
  closeMfgOrder,
  deleteMfgOrder,
  pushPickFromOrder,
  reReserveMfgOrder,
  releaseMfgOrder,
  unauditMfgOrder,
  type MfgOrderBomView,
  type MfgOrderChange,
  type MfgOrderDetailResp,
} from '@/modules/scm/mfg/api'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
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
        <el-button v-if="canEditDoc && hasPerm('mfg:order:edit')" size="small" @click="handleSwitchToEdit">{{ t('mfg.common.actions.edit') }}</el-button>
        <el-button v-if="viewPrimaryAction === 'submit'" size="small" type="primary" :loading="saving" @click="handleSubmit">
          {{ t('mfg.common.actions.submitApproval') }}
        </el-button>
        <el-button v-else-if="viewPrimaryAction === 'release'" size="small" type="primary" @click="handleRelease">
          {{ t('mfg.order.actions.release') }}
        </el-button>
        <el-button v-else-if="viewPrimaryAction === 'pushPick'" size="small" type="primary" @click="handlePushPick">
          {{ t('mfg.order.actions.pushPick') }}
        </el-button>
        <el-button v-else-if="viewPrimaryAction === 'shortage'" size="small" type="primary" @click="formRef?.openShortage()">
          {{ t('mfg.order.actions.shortageFull') }}
        </el-button>
        <el-button v-else-if="viewPrimaryAction === 'audit'" size="small" type="primary" @click="handleAudit">
          {{ t('mfg.common.actions.directAudit') }}
        </el-button>
        <el-dropdown v-if="hasMoreActions" trigger="click" @command="handleMoreCommand">
          <el-button size="small">
            {{ t('mfg.common.actions.more') }}<el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-if="canAudit && viewPrimaryAction !== 'audit'" command="audit">{{ t('mfg.common.actions.directAuditFull') }}</el-dropdown-item>
              <el-dropdown-item v-if="canOpenShortage && viewPrimaryAction !== 'shortage'" command="shortage">
                {{ t('mfg.order.actions.shortageFull') }}
              </el-dropdown-item>
              <el-dropdown-item v-if="canReReserve && hasPerm('mfg:order:reserve')" command="reReserve">
                {{ t('mfg.order.actions.reReserveFull') }}
              </el-dropdown-item>
              <el-dropdown-item v-if="canReReserve && hasPerm('mfg:order:substitute')" command="substitute">
                {{ t('mfg.order.actions.substituteFull') }}
              </el-dropdown-item>
              <el-dropdown-item v-if="canContinue" command="change">{{ t('mfg.order.actions.change') }}</el-dropdown-item>
              <el-dropdown-item v-if="canUnaudit" command="unaudit">{{ t('mfg.common.actions.unaudit') }}</el-dropdown-item>
              <el-dropdown-item v-if="canClose" command="close">{{ t('mfg.order.actions.closeFull') }}</el-dropdown-item>
              <el-dropdown-item v-if="canDelete" command="delete" divided class="!text-red-600">
                {{ t('mfg.common.actions.deleteDraft') }}
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </template>
    </template>

    <OrderForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(doc, chgs) => { currentOrder = doc; orderChanges = chgs }"
      @loading="(v) => (loading = v)"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
  </DocFormPage>
</template>
