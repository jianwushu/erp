<script setup lang="ts">
/**
 * 采购入库单专属页面（/pur/receipt/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏未保存指示、源单胶囊、主/次/更多三段式动作。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocActionBar,
  DocFormPage,
  type DocActionItem,
  type DocActionMoreGroup,
  type DocFormPageBadge,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
} from '@/erp-kit'
import ReceiptForm from '../form.vue'
import { useTabActions } from '@/kernel'
import {
  auditReceipt,
  deleteReceipt,
  listPurOrgOptions,
  metaOf,
  pushReceiptToReturn,
  SOURCE_CHANNEL_OPTIONS,
  todayStr,
  unauditReceipt,
  type PurReceipt,
} from '@/modules/scm/pur/api'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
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
const doc = ref<PurReceipt | null>(null)
const formRef = ref<InstanceType<typeof ReceiptForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'pur:receipt:add' : mode.value === 'edit' ? 'pur:receipt:edit' : 'pur:receipt:list'
  if (hasPerm(perm)) return true
  const action = mode.value === 'create' ? t('pur.common.actions.add') : mode.value === 'edit' ? t('pur.common.actions.edit') : t('pur.common.actions.view')
  ElMessage.warning(t('pur.common.messages.noPerm', { doc: t('pur.receipt.docName'), action }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/receipt')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

onMounted(() => {
  void listPurOrgOptions().catch(() => null)
})

const execStatusMeta = computed(() => {
  if (!doc.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  if (doc.value.execStatus === 'partial') return { label: t('pur.receipt.subStatusPartial'), tagType: 'teal' as DocFormPageStatusType }
  if (doc.value.execStatus === 'done') return { label: t('pur.receipt.subStatusDone'), tagType: 'success' as DocFormPageStatusType }
  return { label: '', tagType: 'info' as DocFormPageStatusType }
})

const badges = computed<DocFormPageBadge[]>(() => {
  const arr: DocFormPageBadge[] = []
  if (doc.value?.purchaseMode === 'sporadic') {
    arr.push({ label: t('pur.receipt.badgeSporadic'), type: 'warning' })
  }
  if (doc.value?.onTimeDelivery === true) {
    arr.push({ label: t('pur.receipt.badgeOnTime'), type: 'success' })
  } else if (doc.value?.onTimeDelivery === false) {
    arr.push({ label: t('pur.receipt.badgeLate'), type: 'danger' })
  }
  return arr
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const d = doc.value
  if (!d) return null
  if (d.receiveBillNo) {
    return {
      label: t('pur.receipt.sourceReceiveLabel'),
      billNo: d.receiveBillNo,
      sourceLabel: metaOf(SOURCE_CHANNEL_OPTIONS, d.sourceChannel || 'push').label,
      onClick: () => router.push({ path: '/pur/receive', query: { billNo: d.receiveBillNo } }),
    }
  }
  if (d.orderBillNo) {
    return {
      label: t('pur.receipt.sourcePoLabel'),
      billNo: d.orderBillNo,
      sourceLabel: metaOf(SOURCE_CHANNEL_OPTIONS, d.sourceChannel || 'push').label,
      onClick: () => router.push({ path: '/pur/order', query: { billNo: d.orderBillNo } }),
    }
  }
  return null
})

const canEdit = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.docStatus === 'draft' && hasPerm('pur:receipt:edit'),
)

const canAudit = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.docStatus === 'draft' && hasPerm('pur:receipt:audit'),
)

const canPushReturn = computed(
  () =>
    mode.value === 'view' &&
    !!doc.value &&
    doc.value.docStatus === 'approved' &&
    Number(doc.value.remainQty || 0) > 0 &&
    hasPerm('pur:receipt:push'),
)

const canUnaudit = computed(
  () =>
    mode.value === 'view' &&
    !!doc.value &&
    doc.value.docStatus === 'approved' &&
    doc.value.execStatus === 'none' &&
    hasPerm('pur:receipt:unaudit'),
)

const canDelete = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.docStatus === 'draft' && hasPerm('pur:receipt:remove'),
)

const hasMoreActions = computed(() => canUnaudit.value || canDelete.value)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/receipt')
  } else {
    router.replace('/pur/receipt')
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

function handleSwitchEdit() {
  router.replace({ path: route.path, query: { id: docId.value } })
}

async function handleAudit() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    t('pur.receipt.auditConfirm', { billNo: doc.value.billNo }),
    t('pur.receipt.actPostAudit'),
  )
  await auditReceipt(doc.value.id)
  ElMessage.success(t('pur.receipt.auditSuccess'))
  await formRef.value?.reload()
}

async function handleUnaudit() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.receipt.unauditConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.unauditConfirmTitle'), {
    type: 'warning',
  })
  await unauditReceipt(doc.value.id)
  ElMessage.success(t('pur.receipt.unauditSuccess'))
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.receipt.deleteConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteReceipt(doc.value.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  leaveToList()
}

// 下推采购退料单
const retDialogVisible = ref(false)
const pushingRet = ref(false)
const retForm = reactive({
  billDate: todayStr(),
  returnReason: '',
  isQualityIssue: false,
})

function openPushReturn() {
  if (!doc.value) return
  retForm.billDate = todayStr()
  retForm.returnReason = ''
  retForm.isQualityIssue = false
  retDialogVisible.value = true
}

async function confirmPushReturn() {
  if (!doc.value) return
  pushingRet.value = true
  try {
    const prt = await pushReceiptToReturn(doc.value.id, {
      billDate: `${retForm.billDate}T00:00:00Z`,
      returnReason: retForm.returnReason,
      isQualityIssue: retForm.isQualityIssue,
    })
    ElMessage.success(t('pur.receipt.pushedReturnSuccess', { billNo: prt.billNo }))
    retDialogVisible.value = false
    await formRef.value?.reload()
    router.push({ path: '/pur/return/edit', query: { id: prt.id } })
  } finally {
    pushingRet.value = false
  }
}

const receiptSecondaryAction = computed<DocActionItem | null>(() => {
  if (canEdit.value) return { key: 'edit', label: t('pur.common.actions.edit') }
  return null
})

const receiptPrimaryAction = computed<DocActionItem | null>(() => {
  if (canAudit.value) return { key: 'audit', label: t('pur.receipt.actPostAudit') }
  if (canPushReturn.value) return { key: 'pushReturn', label: t('pur.receipt.actPushReturn') }
  return null
})

const receiptMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const stateItems: DocActionItem[] = []
  if (canUnaudit.value) stateItems.push({ key: 'unaudit', label: t('pur.common.actions.unaudit') })
  const dangerItems: DocActionItem[] = []
  if (canDelete.value) dangerItems.push({ key: 'delete', label: t('pur.common.actions.deleteDoc'), danger: true })
  return [{ items: stateItems }, { items: dangerItems }]
})

function handleReceiptViewBarAction(cmd: string) {
  switch (cmd) {
    case 'edit':
      handleSwitchEdit()
      break
    case 'audit':
      void handleAudit()
      break
    case 'pushReturn':
      openPushReturn()
      break
    default:
      handleMoreCommand(cmd)
  }
}

function handleMoreCommand(cmd: string) {
  if (cmd === 'unaudit') void handleUnaudit()
  else if (cmd === 'delete') void handleDelete()
}

function handleBack() {
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/receipt')
  } else {
    router.push('/pur/receipt')
  }
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('pur.common.messages.leaveConfirmText', { doc: t('pur.receipt.docName') }), t('pur.common.messages.leaveConfirmTitle'), {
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
    :title="t('pur.receipt.docName')"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
    :sub-status="execStatusMeta"
    :badges="badges"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button text size="small" @click="handleCancelEdit">{{ t('pur.common.actions.cancel') }}</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">{{ t('pur.common.actions.saveDraft') }}</el-button>
      </template>

      <template v-else-if="doc">
        <DocActionBar
          :secondary="receiptSecondaryAction"
          :primary="receiptPrimaryAction"
          :more-groups="receiptMoreGroups"
          :more-label="t('pur.common.actions.more')"
          @action="handleReceiptViewBarAction"
        />
      </template>
    </template>

    <ReceiptForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />

    <el-dialog v-model="retDialogVisible" :title="t('pur.receipt.pushReturnDialogTitle')" width="500px" destroy-on-close>
      <el-form :model="retForm" label-width="115px">
        <el-form-item :label="t('pur.receipt.sourceReceiptLabel')">
          <el-input :model-value="doc?.billNo" disabled />
        </el-form-item>
        <el-form-item :label="t('pur.receipt.returnDateLabel')">
          <el-date-picker v-model="retForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </el-form-item>
        <el-form-item :label="t('pur.receipt.isQualityIssueLabel')">
          <el-switch v-model="retForm.isQualityIssue" :active-text="t('pur.receipt.yesText')" :inactive-text="t('pur.receipt.noText')" />
        </el-form-item>
        <el-form-item :label="t('pur.receipt.returnReasonLabel')">
          <el-input v-model="retForm.returnReason" type="textarea" :rows="2" :placeholder="t('pur.receipt.returnReasonPlaceholder')" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="retDialogVisible = false">{{ t('pur.common.actions.cancel') }}</el-button>
        <el-button type="primary" :loading="pushingRet" @click="confirmPushReturn">{{ t('pur.receipt.generateReturnBtn') }}</el-button>
      </template>
    </el-dialog>
  </DocFormPage>
</template>
