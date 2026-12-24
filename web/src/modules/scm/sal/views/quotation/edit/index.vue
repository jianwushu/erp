<script setup lang="ts">
/**
 * 销售报价专属新建/编辑/查看页（/sal/quotation/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏未保存指示、主/次/更多三段式操作。
 * 权限：新建需 sal:quotation:add，编辑需 sal:quotation:edit，查看需 sal:quotation:list。
 */
import { computed, inject, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocFormPage,
  unifiedStatusMeta,
  type DocFormPageBadge,
  type DocFormPageStatusType,
} from '@/erp-kit'
import QuotationForm from '../form.vue'
import {
  closeQuotation,
  deleteQuotation,
  pushQuotationToOrder,
  reopenQuotation,
  submitQuotation,
  unauditQuotation,
  type SalQuotation,
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const quotationId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!quotationId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const detail = ref<SalQuotation | null>(null)
const formRef = ref<InstanceType<typeof QuotationForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'sal:quotation:add'
      : mode.value === 'view'
        ? 'sal:quotation:list'
        : 'sal:quotation:edit'
  if (hasPerm(perm)) return true
  const actionLabel = mode.value === 'create' ? t('sal.common.permCreate') : mode.value === 'view' ? t('sal.common.permView') : t('sal.common.permEdit')
  ElMessage.warning(t('sal.quote.noPermMsg', { action: actionLabel }))
  return false
}

function ensurePerm() {
  if (!checkPerm()) {
    allowed.value = false
    router.replace('/sal/quotation')
    return
  }
  allowed.value = true
}

onMounted(ensurePerm)

watch(
  () => [route.query.id, route.query.mode],
  () => {
    ensurePerm()
  },
)

const STATUS_LABEL_OVERRIDES = computed<Record<string, string>>(() => ({
  approved: t('sal.quote.statusApproved'),
  in_progress: t('sal.quote.statusInProgress'),
  done: t('sal.quote.statusDone'),
}))

const statusMeta = computed(() => {
  const d = detail.value
  if (!d) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const key = d.status || d.docStatus
  const m = unifiedStatusMeta(key, d.statusLabel, d.statusTag)
  const tagType: DocFormPageStatusType = d.status === 'in_progress' ? 'teal' : m.tagType
  if (!d.statusLabel && STATUS_LABEL_OVERRIDES.value[key]) {
    return { label: STATUS_LABEL_OVERRIDES.value[key], tagType }
  }
  return { label: m.label, tagType }
})

const badges = computed<DocFormPageBadge[]>(() => {
  const d = detail.value
  if (!d) return []
  const list: DocFormPageBadge[] = []
  if (d.belowFloorPrice) list.push({ label: t('sal.quote.riskBelowFloor'), type: 'danger' })
  if (d.lowMargin) list.push({ label: t('sal.quote.riskLowMargin'), type: 'warning' })
  return list
})

const editable = computed(() => detail.value?.docStatus === 'draft' || detail.value?.docStatus === 'rejected')
const canSave = computed(() => {
  if (mode.value === 'create') return hasPerm('sal:quotation:add')
  if (mode.value === 'edit') return hasPerm('sal:quotation:edit') && (!detail.value || editable.value)
  return false
})
const canSubmitInEdit = computed(
  () => mode.value !== 'view' && hasPerm('sal:quotation:submit') && (mode.value === 'create' || !detail.value || editable.value),
)

const canEditInView = computed(() => mode.value === 'view' && detail.value?.docStatus === 'draft' && hasPerm('sal:quotation:edit'))
const canSubmitInView = computed(() => mode.value === 'view' && editable.value && hasPerm('sal:quotation:submit'))
const canPushOrderInView = computed(
  () =>
    mode.value === 'view' &&
    detail.value?.docStatus === 'approved' &&
    !detail.value?.closed &&
    Number(detail.value?.remainQty || 0) > 0 &&
    hasPerm('sal:quotation:push'),
)
const canUnauditInView = computed(
  () =>
    mode.value === 'view' &&
    detail.value?.docStatus === 'approved' &&
    !detail.value?.closed &&
    detail.value?.execStatus === 'none' &&
    hasPerm('sal:quotation:unaudit'),
)
const canCloseInView = computed(
  () =>
    mode.value === 'view' &&
    detail.value?.docStatus === 'approved' &&
    !detail.value?.closed &&
    Number(detail.value?.remainQty || 0) > 0 &&
    hasPerm('sal:quotation:close'),
)
const canReopenInView = computed(() => mode.value === 'view' && Boolean(detail.value?.closed) && hasPerm('sal:quotation:reopen'))
const canDeleteInView = computed(() => mode.value === 'view' && detail.value?.docStatus === 'draft' && hasPerm('sal:quotation:remove'))

const hasMoreActions = computed(() => canUnauditInView.value || canCloseInView.value || canDeleteInView.value)

function switchToEdit() {
  if (!quotationId.value) return
  router.replace({ path: route.path, query: { id: quotationId.value } })
}

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/quotation')
  } else {
    router.replace('/sal/quotation')
  }
}

async function handleCancelEdit() {
  if (formRef.value?.isDirty()) {
    try {
      await ElMessageBox.confirm(t('sal.common.discardEditMsg'), t('sal.common.discardTitle'), {
        type: 'warning',
        confirmButtonText: t('sal.common.discardConfirm'),
        cancelButtonText: t('sal.common.continueEdit'),
      })
    } catch {
      return
    }
  }
  dirty.value = false
  if (quotationId.value) {
    await formRef.value?.reload()
    void router.replace({ path: route.path, query: { id: quotationId.value, mode: 'view' } })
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
    if (ok) leaveToList()
  } finally {
    saving.value = false
  }
}

async function handleViewSubmit() {
  if (!detail.value) return
  await ElMessageBox.confirm(t('sal.quote.submitConfirm', { billNo: detail.value.billNo }), t('sal.common.confirmSubmitTitle'))
  const res = await submitQuotation(detail.value.id)
  ElMessage.success(res.docStatus === 'pending' ? t('sal.common.submittedWaitMsg') : t('sal.common.approvedDirectMsg'))
  await formRef.value?.reload()
}

async function handlePushOrder() {
  if (!detail.value) return
  const order = await pushQuotationToOrder(detail.value.id)
  ElMessage.success(t('sal.quote.pushOrderEditSuccess', { billNo: order.billNo }))
  router.push({ path: '/sal/order/edit', query: { id: order.id } })
}

async function handleReopen() {
  if (!detail.value) return
  await ElMessageBox.confirm(t('sal.quote.reopenConfirm', { billNo: detail.value.billNo }), t('sal.common.confirmReopenTitle'))
  await reopenQuotation(detail.value.id)
  ElMessage.success(t('sal.common.reopenedMsg'))
  await formRef.value?.reload()
}

async function handleMoreCommand(cmd: string) {
  if (!detail.value) return
  switch (cmd) {
    case 'unaudit':
      await ElMessageBox.confirm(t('sal.quote.unauditConfirm', { billNo: detail.value.billNo }), t('sal.common.confirmUnauditTitle'))
      await unauditQuotation(detail.value.id)
      ElMessage.success(t('sal.common.unauditedMsg'))
      await formRef.value?.reload()
      break
    case 'close': {
      const { value: reason } = await ElMessageBox.prompt(t('sal.quote.closeEditPromptMsg', { billNo: detail.value.billNo }), t('sal.quote.actionCloseQuote'))
      await closeQuotation(detail.value.id, reason || '')
      ElMessage.success(t('sal.quote.closedMsg'))
      await formRef.value?.reload()
      break
    }
    case 'delete':
      await ElMessageBox.confirm(t('sal.quote.deleteConfirm', { billNo: detail.value.billNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
      await deleteQuotation(detail.value.id)
      ElMessage.success(t('sal.common.deletedMsg'))
      leaveToList()
      break
  }
}

function handleSaved(saved: SalQuotation) {
  leavingAfterSave = true
  dirty.value = false
  detail.value = saved
}

function handleBack() {
  leaveToList()
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('sal.quote.leaveConfirm'), t('sal.common.leaveTitle'), {
      type: 'warning',
      confirmButtonText: t('sal.common.leaveConfirm'),
      cancelButtonText: t('sal.common.stayOnPage'),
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
    :title="t('sal.quote.title')"
    :mode="mode"
    :loading="loading"
    :bill-no="detail?.billNo || ''"
    :status="statusMeta"
    :closed="Boolean(detail?.closed)"
    :badges="badges"
    :dirty="dirty"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode === 'view'">
        <el-button v-if="canEditInView" size="small" @click="switchToEdit">{{ t('sal.common.edit') }}</el-button>
        <el-button v-if="canSubmitInView" size="small" type="primary" @click="handleViewSubmit">{{ t('sal.common.submitApproval') }}</el-button>
        <el-button v-else-if="canPushOrderInView" size="small" type="primary" @click="handlePushOrder">{{ t('sal.quote.actionPushOrder') }}</el-button>
        <el-button v-else-if="canReopenInView" size="small" type="primary" @click="handleReopen">{{ t('sal.common.reopen') }}</el-button>
        <el-dropdown v-if="hasMoreActions" trigger="click" @command="handleMoreCommand">
          <el-button size="small">
            {{ t('sal.common.more') }}<el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-if="canUnauditInView" command="unaudit">{{ t('sal.common.unaudit') }}</el-dropdown-item>
              <el-dropdown-item v-if="canCloseInView" command="close">{{ t('sal.quote.actionCloseQuote') }}</el-dropdown-item>
              <el-dropdown-item v-if="canDeleteInView" command="delete" divided class="!text-red-600">
                {{ t('sal.common.deleteDraft') }}
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </template>
      <template v-else>
        <el-button size="small" @click="handleCancelEdit">{{ t('sal.common.cancel') }}</el-button>
        <el-button v-if="canSave" size="small" :loading="saving" @click="handleSave">{{ t('sal.common.saveDraft') }}</el-button>
        <el-button v-if="canSubmitInEdit" size="small" type="primary" :loading="saving" @click="handleSubmit">
          {{ t('sal.common.submitApproval') }}
        </el-button>
      </template>
    </template>

    <QuotationForm
      ref="formRef"
      :order-id="quotationId"
      :readonly="mode === 'view'"
      @loaded="detail = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
  </DocFormPage>
</template>
