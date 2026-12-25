<script setup lang="ts">
/**
 * 采购订单变更专属页面（/pur/order-change/edit 新建，支持 ?orderId=xxx 预填；?id=xxx 一律按查看）。
 * 风格 A+：顶栏未保存指示、源单胶囊、主/更多操作分层。
 */
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { confirmWithdrawWorkflow, DocActionBar, DocFormPage, type DocActionItem, type DocActionMoreGroup, type DocFormPageSourceRef } from '@/erp-kit'
import OrderChangeForm from '../form.vue'
import { deleteOrderChange, type PurOrderChange } from '@/modules/scm/pur/api'
import { useTabActions } from '@/kernel'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const closeRouteTab = useTabActions()?.closeRouteTab ?? null

const docId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const prefillOrderId = computed(() => (typeof route.query.orderId === 'string' ? route.query.orderId : ''))
const mode = computed<'create' | 'view'>(() => (docId.value ? 'view' : 'create'))

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const doc = ref<PurOrderChange | null>(null)
const formRef = ref<InstanceType<typeof OrderChangeForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'pur:order_change:add' : 'pur:order_change:list'
  if (hasPerm(perm)) return true
  const action = mode.value === 'create' ? t('pur.common.actions.add') : t('pur.common.actions.view')
  ElMessage.warning(t('pur.common.messages.noPerm', { doc: t('pur.orderChange.docName'), action }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/order-change')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const no = doc.value?.orderBillNo
  if (!no) return null
  return {
    label: t('pur.orderChange.sourcePoLabel'),
    billNo: no,
    onClick: () => router.push({ path: '/pur/order', query: { billNo: no } }),
  }
})

const canSubmit = computed(
  () =>
    mode.value === 'view' &&
    !!doc.value &&
    (doc.value.docStatus === 'draft' || doc.value.docStatus === 'rejected') &&
    hasPerm('pur:order_change:submit'),
)

const canDelete = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.docStatus === 'draft' && hasPerm('pur:order_change:remove'),
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/order-change')
  } else {
    router.replace('/pur/order-change')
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
  } catch {
    // 用户取消提交确认，留在当前页
  } finally {
    saving.value = false
  }
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.orderChange.deleteConfirmEdit', { billNo: doc.value.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteOrderChange(doc.value.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  leaveToList()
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
  leaveToList()
}

function handleBack() {
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/order-change')
  } else {
    router.push('/pur/order-change')
  }
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('pur.common.messages.leaveConfirmText', { doc: t('pur.orderChange.docName') }), t('pur.common.messages.leaveConfirmTitle'), {
      type: 'warning',
      confirmButtonText: t('pur.common.actions.leave'),
      cancelButtonText: t('pur.common.actions.stayOnPage'),
    })
    return true
  } catch {
    return false
  }
})
const viewPrimaryAction = computed<DocActionItem | null>(() =>
  canSubmit.value ? { key: 'submit', label: t('pur.common.actions.submit'), loading: saving.value } : null,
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
  if (cmd === 'submit') void handleSubmit()
  else if (cmd === 'withdraw' && doc.value) {
    void confirmWithdrawWorkflow(doc.value.wfInstanceId, doc.value.billNo).then((ok) => {
      if (ok) leaveToList()
    })
  } else if (cmd === 'delete') void handleDelete()
}
</script>

<template>
  <DocFormPage
    v-if="allowed"
    :title="t('pur.orderChange.docName')"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
    :change-label="doc ? t('pur.orderChange.changeLabelBadge', { seq: doc.changeSeq }) : ''"
    change-tag-type="warning"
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
          :primary="viewPrimaryAction"
          :more-groups="viewMoreGroups"
          :more-label="t('pur.common.actions.more')"
          @action="handleViewBarAction"
        />
      </template>
    </template>
    <OrderChangeForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      :prefill-order-id="prefillOrderId"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />
  </DocFormPage>
</template>
