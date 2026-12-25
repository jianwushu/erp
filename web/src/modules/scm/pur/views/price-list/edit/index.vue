<script setup lang="ts">
/**
 * 采购价目表专属新建 / 编辑 / 查看页（/pur/price-list/edit）。
 * 风格 A+：顶栏未保存指示、源单胶囊、主/次/更多三段式动作。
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
  type DocActionItem,
  type DocActionMoreGroup,
  type DocFormPageBadge,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
} from '@/erp-kit'
import { exportProvider } from '@/modules/platform/api'
import {
  PRICE_LIST_EFF_STATUS_OPTIONS,
  PRICE_SCOPE_OPTIONS,
  PRICE_TYPE_OPTIONS,
  closePriceList,
  deletePriceList,
  formatDate,
  metaOf,
  submitPriceList,
  todayStr,
  type PurPriceList,
} from '@/modules/scm/pur/api'
import PriceListForm from '../form.vue'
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
const prefillScope = computed<'supplier' | 'general'>(() =>
  route.query.scope === 'general' ? 'general' : 'supplier',
)
const replaceFromId = computed(() =>
  typeof route.query.replaceFromId === 'string' ? route.query.replaceFromId : '',
)

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const exporting = ref(false)
const closing = ref(false)
const doc = ref<PurPriceList | null>(null)
const formRef = ref<InstanceType<typeof PriceListForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'pur:price_list:add'
      : mode.value === 'edit'
        ? 'pur:price_list:edit'
        : 'pur:price_list:list'
  if (hasPerm(perm)) return true
  const action = t(
    mode.value === 'create'
      ? 'pur.common.actions.add'
      : mode.value === 'edit'
        ? 'pur.common.actions.edit'
        : 'pur.common.actions.view',
  )
  ElMessage.warning(t('pur.common.messages.noPerm', { doc: t('pur.priceList.docName'), action }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/price-list')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const effMeta = computed<{ label: string; tagType: DocFormPageStatusType }>(() => {
  const d = doc.value
  if (!d?.effectiveStatus) return { label: '', tagType: 'info' }
  const eff = metaOf(PRICE_LIST_EFF_STATUS_OPTIONS, d.effectiveStatus)
  return { label: eff.label, tagType: (eff.tagType as DocFormPageStatusType) || 'info' }
})

const badges = computed<DocFormPageBadge[]>(() => {
  const d = doc.value
  if (!d) return []
  const list: DocFormPageBadge[] = []
  const sc = d.scope || (d.supplierId ? 'supplier' : 'general')
  list.push({
    label: metaOf(PRICE_SCOPE_OPTIONS, sc).label,
    type: sc === 'general' ? 'success' : 'primary',
    effect: 'plain',
  })
  if (d.priceType) {
    const pt = metaOf(PRICE_TYPE_OPTIONS, d.priceType)
    list.push({ label: pt.label, type: pt.tagType || 'info', effect: 'light' })
  }
  if (d.isDefault) {
    list.push({ label: t('pur.priceList.defaultPriceListTag'), type: 'warning', effect: 'light' })
  }
  return list
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  if (!doc.value?.replacedFromId || !doc.value?.replacedFromBillNo) return null
  return {
    label: t('pur.priceList.oldPriceListLabel'),
    billNo: doc.value.replacedFromBillNo,
    onClick: () =>
      router.push({ path: '/pur/price-list/edit', query: { id: doc.value!.replacedFromId!, mode: 'view' } }),
  }
})

const isEditableStatus = computed(
  () => !!doc.value && (doc.value.docStatus === 'draft' || doc.value.docStatus === 'rejected'),
)

const canSubmit = computed(
  () => (mode.value === 'create' || (mode.value === 'edit' && isEditableStatus.value)) && hasPerm('pur:price_list:submit'),
)

const canLaunchChangeOrReplace = computed(
  () => !!doc.value && doc.value.docStatus === 'approved' && !doc.value.closed,
)

const canExport = computed(() => Boolean(doc.value && hasPerm('pur:price_list:export')))
const canReplace = computed(() => Boolean(doc.value && doc.value.docStatus === 'approved' && hasPerm('pur:price_list:add')))
const canClose = computed(() => Boolean(canLaunchChangeOrReplace.value && hasPerm('pur:price_list:close')))
const canDelete = computed(() => Boolean(isEditableStatus.value && hasPerm('pur:price_list:remove')))
const hasMoreActions = computed(
  () => canExport.value || canReplace.value || canClose.value || canDelete.value,
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/price-list')
  } else {
    router.replace('/pur/price-list')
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
  await ElMessageBox.confirm(t('pur.priceList.submitConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.submitConfirmTitle'), {
    type: 'info',
  })
  await submitPriceList(doc.value.id)
  ElMessage.success(t('pur.priceList.submittedSuccess'))
  await formRef.value?.reload()
}

function handleSwitchToEdit() {
  if (!docId.value) return
  void router.replace({ path: route.path, query: { id: docId.value } })
}

function sanitizeFilename(name: string): string {
  return name.replace(/[/\\:*?"<>|]/g, '_').replace(/^[\s.]+|[\s.]+$/g, '')
}

async function handleExport() {
  if (!doc.value?.id) return
  exporting.value = true
  try {
    const baseName = sanitizeFilename(doc.value.name?.trim() || doc.value.billNo || t('pur.priceList.docName'))
    const res = await exportProvider('pur.price_list_item', { priceListId: doc.value.id }, false, `${baseName}.xlsx`)
    if (res.async) {
      ElMessage.info(t('pur.priceList.exportAsyncTip'))
    } else {
      ElMessage.success(t('pur.priceList.exportSuccess'))
    }
  } finally {
    exporting.value = false
  }
}

function goPriceChange() {
  if (!doc.value) return
  void router.push({ path: '/pur/price-change/edit', query: { priceListId: doc.value.id } })
}

function goReplace() {
  if (!doc.value) return
  void router.push({ path: '/pur/price-list/edit', query: { replaceFromId: doc.value.id } })
}

const closeVisible = ref(false)
const closeForm = reactive({
  mode: 'immediate' as 'immediate' | 'date',
  effectiveTo: todayStr(),
  reason: '',
})

function openCloseDialog() {
  if (!doc.value) return
  closeForm.mode = 'immediate'
  closeForm.effectiveTo =
    doc.value.effectiveTo && formatDate(doc.value.effectiveTo) !== '-'
      ? formatDate(doc.value.effectiveTo)
      : todayStr()
  closeForm.reason = ''
  closeVisible.value = true
}

async function confirmClose() {
  if (!doc.value) return
  if (closeForm.mode === 'date' && !closeForm.effectiveTo) {
    ElMessage.warning(t('pur.priceList.selectCloseDateRequired'))
    return
  }
  closing.value = true
  try {
    await closePriceList(doc.value.id, {
      immediate: closeForm.mode === 'immediate',
      effectiveTo: closeForm.mode === 'date' ? `${closeForm.effectiveTo}T23:59:59Z` : null,
      reason: closeForm.reason.trim(),
    })
    ElMessage.success(t(closeForm.mode === 'immediate' ? 'pur.priceList.closedImmediately' : 'pur.priceList.closeDateUpdated'))
    closeVisible.value = false
    await formRef.value?.reload()
  } finally {
    closing.value = false
  }
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.priceList.deleteConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.deleteConfirmTitle'), {
    type: 'warning',
  })
  await deletePriceList(doc.value.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  leaveToList()
}

function handleMoreCommand(cmd: string) {
  if (cmd === 'export') void handleExport()
  else if (cmd === 'replace') goReplace()
  else if (cmd === 'close') openCloseDialog()
  else if (cmd === 'delete') void handleDelete()
}

function handleBack() {
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/price-list')
  } else {
    router.push('/pur/price-list')
  }
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('pur.common.messages.leaveConfirmText', { doc: t('pur.priceList.docName') }), t('pur.common.messages.leaveConfirmTitle'), {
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
  isEditableStatus.value && hasPerm('pur:price_list:edit') ? { key: 'edit', label: t('pur.common.actions.edit') } : null,
)
const viewPrimaryAction = computed<DocActionItem | null>(() => {
  if (isEditableStatus.value && hasPerm('pur:price_list:submit')) {
    return { key: 'submit', label: t('pur.common.actions.submit') }
  }
  if (canLaunchChangeOrReplace.value && hasPerm('pur:price_change:add')) {
    return { key: 'launchChange', label: t('pur.priceList.actLaunchChange') }
  }
  return null
})
const viewMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const extItems: DocActionItem[] = []
  if (canReplace.value) extItems.push({ key: 'replace', label: t('pur.priceList.actFullReplace') })
  const stateItems: DocActionItem[] = []
  if (doc.value?.docStatus === 'pending' && doc.value?.wfInstanceId && hasPerm('workflow:instance:withdraw')) {
    stateItems.push({ key: 'withdraw', label: '撤回审批' })
  }
  if (canClose.value) stateItems.push({ key: 'close', label: t('pur.priceList.actManualClose') })
  const toolItems: DocActionItem[] = []
  if (canExport.value) toolItems.push({ key: 'export', label: t('pur.priceList.actExportItems') })
  if (canDelete.value) toolItems.push({ key: 'delete', label: t('pur.common.actions.deleteDoc'), danger: true })
  return [{ items: extItems }, { items: stateItems }, { items: toolItems }]
})
function handleViewBarAction(cmd: string) {
  if (cmd === 'edit') handleSwitchToEdit()
  else if (cmd === 'submit') void handleSubmitFromView()
  else if (cmd === 'launchChange') goPriceChange()
  else if (cmd === 'withdraw' && doc.value) {
    void confirmWithdrawWorkflow(doc.value.wfInstanceId, doc.value.billNo).then((ok) => {
      if (ok) void formRef.value?.reload()
    })
  } else handleMoreCommand(cmd)
}
</script>

<template>
  <DocFormPage
    v-if="allowed"
    :title="t('pur.priceList.docName')"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
    :sub-status="effMeta"
    :change-label="doc?.changed ? t('pur.priceList.changedBadgeWithNo', { billNo: doc.lastChangeBillNo || '' }) : ''"
    change-tag-type="warning"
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
          {{ t('pur.common.actions.submit') }}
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

    <PriceListForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      :prefill-scope="prefillScope"
      :replace-from-id="replaceFromId"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />

    <el-dialog v-model="closeVisible" :title="t('pur.priceList.closeDialogTitle')" width="480px" destroy-on-close>
      <el-form :model="closeForm" label-width="95px">
        <el-form-item :label="t('pur.priceList.closeTargetLabel')">
          <el-input :model-value="`${doc?.billNo || ''} ${doc?.name || ''}`" disabled />
        </el-form-item>
        <el-form-item :label="t('pur.priceList.closeModeLabel')" required>
          <el-radio-group v-model="closeForm.mode">
            <el-radio value="immediate">{{ t('pur.priceList.closeModeImmediate') }}</el-radio>
            <el-radio value="date">{{ t('pur.priceList.closeModeDate') }}</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="closeForm.mode === 'date'" :label="t('pur.priceList.expireDateLabel')" required>
          <el-date-picker
            v-model="closeForm.effectiveTo"
            type="date"
            value-format="YYYY-MM-DD"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item :label="t('pur.priceList.closeReasonLabel')">
          <el-input
            v-model="closeForm.reason"
            type="textarea"
            :rows="2"
            :placeholder="t('pur.priceList.closeReasonPlaceholder')"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="closeVisible = false">{{ t('pur.common.actions.cancel') }}</el-button>
        <el-button type="danger" :loading="closing" @click="confirmClose">{{ t('pur.priceList.confirmCloseBtn') }}</el-button>
      </template>
    </el-dialog>
  </DocFormPage>
</template>
