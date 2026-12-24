<script setup lang="ts">
/**
 * 采购申请单专属新建 / 编辑 / 查看页（/pur/requisition/edit）。
 * 风格 A+：顶栏面包屑 + 主次/更多动作分层 + 未保存状态指示。
 */
import { computed, inject, onMounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, toRfc3339Date, unifiedStatusMeta, type DocFormPageStatusType } from '@/erp-kit'
import {
  addDaysStr,
  closeRequisition,
  deleteRequisition,
  listPurOrgOptions,
  pushRequisitionToOrder,
  pushRequisitionToRFQ,
  reopenRequisition,
  submitRequisition,
  toNumber,
  unauditRequisition,
  type PurRequisition,
  type PurSupplierOption,
} from '@/modules/scm/pur/api'
import RequisitionForm from '../form.vue'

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
const doc = ref<(PurRequisition & { changed?: boolean; lastChangeBillNo?: string }) | null>(null)
const formRef = ref<InstanceType<typeof RequisitionForm> | null>(null)
const suppliers = ref<PurSupplierOption[]>([])
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'pur:requisition:add'
      : mode.value === 'edit'
        ? 'pur:requisition:edit'
        : 'pur:requisition:list'
  if (hasPerm(perm)) return true
  const action = t(
    mode.value === 'create'
      ? 'pur.common.actions.add'
      : mode.value === 'edit'
        ? 'pur.common.actions.edit'
        : 'pur.common.actions.view',
  )
  ElMessage.warning(t('pur.common.messages.noPerm', { doc: t('pur.requisition.docName'), action }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/requisition')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

onMounted(async () => {
  const orgRes = await listPurOrgOptions().catch(() => ({ suppliers: [] }))
  suppliers.value = orgRes?.suppliers || []
})

const statusMeta = computed(() => {
  if (!doc.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const m = unifiedStatusMeta(doc.value.status, doc.value.statusLabel, doc.value.statusTag)
  const tagType: DocFormPageStatusType = doc.value.status === 'in_progress' ? 'teal' : m.tagType
  return { label: m.label, tagType }
})

const isEditableStatus = computed(
  () => !!doc.value && (doc.value.status === 'draft' || doc.value.status === 'rejected') && !doc.value.closed,
)

const canSubmit = computed(
  () =>
    (mode.value === 'create' || (mode.value === 'edit' && isEditableStatus.value)) &&
    hasPerm('pur:requisition:submit'),
)

const canPush = computed(
  () =>
    !!doc.value &&
    (doc.value.status === 'approved' || doc.value.status === 'in_progress') &&
    toNumber(doc.value.remainQty) > 0,
)

const canClose = computed(
  () => !!doc.value && (doc.value.status === 'approved' || doc.value.status === 'in_progress'),
)

const canUnaudit = computed(
  () =>
    !!doc.value &&
    doc.value.status === 'approved' &&
    (doc.value.execStatus || 'none') === 'none' &&
    hasPerm('pur:requisition:unaudit'),
)

const canDelete = computed(
  () =>
    !!doc.value &&
    (doc.value.status === 'draft' || doc.value.status === 'rejected') &&
    hasPerm('pur:requisition:remove'),
)

const pendingRowCount = computed(() => {
  const items = doc.value?.items || []
  if (!items.length || doc.value?.closed) return 0
  return items.filter((it) => {
    const qty = toNumber(it.qty)
    return !it.closed && qty > 0 && toNumber(it.linkedQty) < qty
  }).length
})

const hasMoreActions = computed(() =>
  Boolean(
    doc.value &&
      ((canPush.value && hasPerm('pur:rfq:add')) ||
        canUnaudit.value ||
        (canClose.value && hasPerm('pur:requisition:close')) ||
        (doc.value.status === 'closed' && hasPerm('pur:requisition:reopen')) ||
        canDelete.value),
  ),
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/requisition')
  } else {
    router.replace('/pur/requisition')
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
    // 用户取消确认
  } finally {
    saving.value = false
  }
}

async function handleSubmitFromView() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    t('pur.requisition.submitConfirm', { billNo: doc.value.billNo }),
    t('pur.common.messages.submitConfirmTitle'),
    { type: 'warning' },
  )
  const res = await submitRequisition(doc.value.id)
  ElMessage.success(t(res.docStatus === 'pending' ? 'pur.common.messages.submitPending' : 'pur.common.messages.submitAutoApproved'))
  await formRef.value?.reload()
}

function handleSwitchToEdit() {
  if (!docId.value) return
  void router.replace({ path: route.path, query: { id: docId.value } })
}

async function handleUnaudit() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.requisition.unauditConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.unauditConfirmTitle'), {
    type: 'warning',
  })
  await unauditRequisition(doc.value.id)
  ElMessage.success(t('pur.requisition.unauditSuccess'))
  await formRef.value?.reload()
}

async function handleClose() {
  if (!doc.value) return
  const { value } = await ElMessageBox.prompt(
    t('pur.requisition.closeConfirm', { billNo: doc.value.billNo }),
    t('pur.requisition.closeConfirmTitle'),
    {
      inputPlaceholder: t('pur.requisition.closeReasonPlaceholder'),
      confirmButtonText: t('pur.requisition.confirmCloseBtn'),
      cancelButtonText: t('pur.common.actions.cancel'),
      type: 'warning',
    },
  )
  await closeRequisition(doc.value.id, { reason: value || '' })
  ElMessage.success(t('pur.requisition.closedSuccess'))
  await formRef.value?.reload()
}

async function handleReopen() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    t('pur.requisition.reopenConfirm', { billNo: doc.value.billNo }),
    t('pur.common.messages.reopenConfirmTitle'),
    { confirmButtonText: t('pur.common.actions.reopen'), cancelButtonText: t('pur.common.actions.cancel'), type: 'warning' },
  )
  await reopenRequisition(doc.value.id)
  ElMessage.success(t('pur.requisition.reopenedSuccess'))
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.requisition.deleteConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.deleteConfirmTitle'), {
    type: 'warning',
  })
  await deleteRequisition(doc.value.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  leaveToList()
}

async function handlePushRfq() {
  if (!doc.value) return
  const rfq = await pushRequisitionToRFQ(doc.value.id, { title: t('pur.requisition.pushRfqTitle', { billNo: doc.value.billNo }) })
  ElMessage.success(t('pur.requisition.pushedRfqSuccess', { billNo: rfq?.billNo || '' }))
  router.push(rfq?.id ? { path: '/pur/rfq/edit', query: { id: rfq.id } } : { path: '/pur/rfq' })
}

function handleMoreCommand(cmd: string) {
  switch (cmd) {
    case 'pushRfq':
      void handlePushRfq()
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
    case 'delete':
      void handleDelete()
      break
  }
}

// 下推采购订单弹窗
const pushVisible = ref(false)
const pushing = ref(false)
const pushForm = reactive({
  supplierId: '',
  expectedDate: addDaysStr(7),
  remark: '',
})

function openPushOrder() {
  if (!doc.value) return
  pushForm.supplierId = suppliers.value[0]?.id || ''
  pushForm.expectedDate = addDaysStr(7)
  pushForm.remark = t('pur.requisition.pushPoRemark', { billNo: doc.value.billNo })
  pushVisible.value = true
}

async function handlePushOrder() {
  if (!doc.value) return
  if (!pushForm.supplierId) {
    ElMessage.warning(t('pur.requisition.selectSupplierRequired'))
    return
  }
  pushing.value = true
  try {
    const po = await pushRequisitionToOrder(doc.value.id, {
      supplierId: pushForm.supplierId,
      expectedDate: toRfc3339Date(pushForm.expectedDate),
      remark: pushForm.remark,
    })
    pushVisible.value = false
    await formRef.value?.reload()
    ElMessage.success(t('pur.requisition.pushedPoSuccess', { billNo: po?.billNo || '' }))
    router.push(po?.id ? { path: '/pur/order/edit', query: { id: po.id } } : { path: '/pur/order' })
  } finally {
    pushing.value = false
  }
}

function handleBack() {
  router.push('/pur/requisition')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('pur.common.messages.leaveConfirmText', { doc: t('pur.requisition.docName') }), t('pur.common.messages.leaveConfirmTitle'), {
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
    :title="t('pur.requisition.docName')"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :status="doc ? statusMeta : null"
    :change-label="doc?.changed ? (doc.lastChangeBillNo ? t('pur.common.messages.changedTagWithNo', { billNo: doc.lastChangeBillNo }) : t('pur.common.messages.changedTag')) : ''"
    change-tag-type="warning"
    :closed="Boolean(doc?.closed)"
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
          @click="handleSubmitFromEdit"
        >
          {{ t('pur.common.actions.submit') }}
        </el-button>
      </template>

      <template v-else-if="doc">
        <el-dropdown v-if="hasMoreActions" trigger="click" @command="handleMoreCommand">
          <el-button size="small">
            <span>{{ t('pur.common.actions.more') }}</span>
            <el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-if="canPush && hasPerm('pur:rfq:add')" command="pushRfq">
                {{ t('pur.requisition.actPushRfqFull') }}
              </el-dropdown-item>
              <el-dropdown-item v-if="canUnaudit" command="unaudit">
                {{ t('pur.common.actions.unaudit') }}
              </el-dropdown-item>
              <el-dropdown-item
                v-if="canClose && hasPerm('pur:requisition:close')"
                command="close"
              >
                {{ t('pur.requisition.actCloseReq') }}
              </el-dropdown-item>
              <el-dropdown-item
                v-if="doc.status === 'closed' && hasPerm('pur:requisition:reopen')"
                command="reopen"
              >
                {{ t('pur.common.actions.reopen') }}
              </el-dropdown-item>
              <el-dropdown-item
                v-if="canDelete"
                command="delete"
                divided
                class="!text-red-600"
              >
                {{ t('pur.common.actions.deleteDoc') }}
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>

        <el-button
          v-if="isEditableStatus && hasPerm('pur:requisition:edit')"
          size="small"
          @click="handleSwitchToEdit"
        >
          {{ t('pur.common.actions.edit') }}
        </el-button>

        <el-button
          v-if="(doc.status === 'draft' || doc.status === 'rejected') && hasPerm('pur:requisition:submit')"
          size="small"
          type="primary"
          @click="handleSubmitFromView"
        >
          {{ t('pur.common.actions.submit') }}
        </el-button>

        <el-button
          v-else-if="canPush && hasPerm('pur:requisition:push')"
          size="small"
          type="primary"
          @click="openPushOrder"
        >
          <span>{{ t('pur.requisition.actPushPoFull') }}</span>
          <span
            v-if="pendingRowCount > 0"
            class="ml-1.5 rounded-full bg-white/20 px-1.5 py-0.5 text-[11px] font-medium leading-none"
          >
            {{ t('pur.requisition.pendingRowsBadge', { count: pendingRowCount }) }}
          </span>
        </el-button>
      </template>
    </template>

    <RequisitionForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />

    <el-dialog v-model="pushVisible" :title="t('pur.requisition.pushPoDialogTitle')" width="500px" destroy-on-close>
      <el-form :model="pushForm" label-width="95px">
        <el-form-item :label="t('pur.requisition.sourceReqLabel')">
          <el-input :model-value="doc?.billNo" disabled />
        </el-form-item>
        <el-form-item :label="t('pur.requisition.requesterInfoLabel')">
          <el-input
            :model-value="`${doc?.deptName || t('pur.requisition.unspecifiedDept')} / ${doc?.applicantName || t('pur.requisition.unspecifiedApplicant')}`"
            disabled
          />
          <div class="mt-0.5 text-xs text-gray-400">{{ t('pur.requisition.pushPoCarryHint') }}</div>
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.supplier')" required>
          <el-select v-model="pushForm.supplierId" filterable :placeholder="t('pur.priceList.selectSupplierPlaceholder')" style="width: 100%">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.requisition.expectedDateLabel')">
          <el-date-picker v-model="pushForm.expectedDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.remark')">
          <el-input v-model="pushForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pushVisible = false">{{ t('pur.common.actions.cancel') }}</el-button>
        <el-button type="primary" :loading="pushing" @click="handlePushOrder">{{ t('pur.requisition.confirmPushPoBtn') }}</el-button>
      </template>
    </el-dialog>
  </DocFormPage>
</template>
