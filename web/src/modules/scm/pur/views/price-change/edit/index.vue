<script setup lang="ts">
/**
 * 采购价目变更单专属新建 / 编辑 / 查看页（/pur/price-change/edit）。
 * 风格 A+：顶栏未保存指示、源单胶囊、主/次/更多三段式动作。
 */
import { computed, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { confirmWithdrawWorkflow, DocActionBar, DocFormPage, type DocActionItem, type DocActionMoreGroup, type DocFormPageBadge, type DocFormPageSourceRef } from '@/erp-kit'
import {
  PRICE_SCOPE_OPTIONS,
  PRICE_TYPE_OPTIONS,
  deletePriceChange,
  metaOf,
  submitPriceChange,
  type PurPriceChange,
} from '@/modules/scm/pur/api'
import PriceChangeForm from '../form.vue'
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
const prefillPriceListId = computed(() =>
  typeof route.query.priceListId === 'string' ? route.query.priceListId : '',
)

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const doc = ref<PurPriceChange | null>(null)
const formRef = ref<InstanceType<typeof PriceChangeForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'pur:price_change:add'
      : mode.value === 'edit'
        ? 'pur:price_change:edit'
        : 'pur:price_change:list'
  if (hasPerm(perm)) return true
  const action = t(
    mode.value === 'create'
      ? 'pur.common.actions.add'
      : mode.value === 'edit'
        ? 'pur.common.actions.edit'
        : 'pur.common.actions.view',
  )
  ElMessage.warning(t('pur.common.messages.noPerm', { doc: t('pur.priceChange.docName'), action }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/price-change')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const badges = computed<DocFormPageBadge[]>(() => {
  const d = doc.value
  if (!d) return []
  const list: DocFormPageBadge[] = []
  if (d.scope) {
    list.push({
      label: metaOf(PRICE_SCOPE_OPTIONS, d.scope).label,
      type: d.scope === 'general' ? 'success' : 'primary',
      effect: 'plain',
    })
  }
  if (d.priceType) {
    const pt = metaOf(PRICE_TYPE_OPTIONS, d.priceType)
    list.push({ label: pt.label, type: pt.tagType || 'info', effect: 'light' })
  }
  return list
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  if (!doc.value?.priceListId || !doc.value?.priceListBillNo) return null
  return {
    label: t('pur.priceChange.colPriceList'),
    billNo: doc.value.priceListBillNo,
    onClick: () =>
      router.push({ path: '/pur/price-list/edit', query: { id: doc.value!.priceListId, mode: 'view' } }),
  }
})

const isEditableStatus = computed(
  () => !!doc.value && (doc.value.docStatus === 'draft' || doc.value.docStatus === 'rejected'),
)

const canSubmit = computed(
  () => (mode.value === 'create' || (mode.value === 'edit' && isEditableStatus.value)) && hasPerm('pur:price_change:submit'),
)

const canDelete = computed(
  () => mode.value === 'view' && isEditableStatus.value && hasPerm('pur:price_change:remove'),
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/price-change')
  } else {
    router.replace('/pur/price-change')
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
  await ElMessageBox.confirm(t('pur.priceChange.submitConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.submitConfirmTitle'), {
    type: 'info',
  })
  await submitPriceChange(doc.value.id)
  ElMessage.success(t('pur.priceList.submittedSuccess'))
  await formRef.value?.reload()
}

function handleSwitchToEdit() {
  if (!docId.value) return
  void router.replace({ path: route.path, query: { id: docId.value } })
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.priceChange.deleteConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deletePriceChange(doc.value.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  leaveToList()
}

function handleBack() {
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/price-change')
  } else {
    router.push('/pur/price-change')
  }
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('pur.common.messages.leaveConfirmText', { doc: t('pur.priceChange.docName') }), t('pur.common.messages.leaveConfirmTitle'), {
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
  isEditableStatus.value && hasPerm('pur:price_change:edit') ? { key: 'edit', label: t('pur.common.actions.edit') } : null,
)
const viewPrimaryAction = computed<DocActionItem | null>(() =>
  isEditableStatus.value && hasPerm('pur:price_change:submit') ? { key: 'submit', label: t('pur.common.actions.submit') } : null,
)
const viewMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const stateItems: DocActionItem[] = []
  if (doc.value?.docStatus === 'pending' && doc.value?.wfInstanceId && hasPerm('workflow:instance:withdraw')) {
    stateItems.push({ key: 'withdraw', label: '撤回审批' })
  }
  const dangerItems: DocActionItem[] = []
  if (canDelete.value) dangerItems.push({ key: 'delete', label: t('pur.common.actions.deleteDoc'), danger: true })
  return [{ items: stateItems }, { items: dangerItems }]
})
function handleViewBarAction(cmd: string) {
  if (cmd === 'edit') handleSwitchToEdit()
  else if (cmd === 'submit') void handleSubmitFromView()
  else if (cmd === 'withdraw' && doc.value) {
    void confirmWithdrawWorkflow(doc.value.wfInstanceId, doc.value.billNo).then((ok) => {
      if (ok) void formRef.value?.reload()
    })
  } else if (cmd === 'delete') void handleDelete()
}
</script>

<template>
  <DocFormPage
    v-if="allowed"
    :title="t('pur.priceChange.docName')"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
    :change-label="doc?.changeSeq ? t('pur.priceChange.changeSeqTitle', { seq: doc.changeSeq }) : ''"
    change-tag-type="warning"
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

    <PriceChangeForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      :prefill-price-list-id="prefillPriceListId"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />
  </DocFormPage>
</template>
