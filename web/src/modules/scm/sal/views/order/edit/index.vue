<script setup lang="ts">
/**
 * 销售订单专属页面（/sal/order/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏源单胶囊、未保存指示、主/次/更多三段式操作。
 * 权限：新建需 sal:order:add，编辑需 sal:order:edit，查看需 sal:order:list。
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
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
} from '@/erp-kit'
import OrderForm from '../form.vue'
import {
  closeOrder,
  deleteOrder,
  listSalOrgOptions,
  metaOf,
  pushOrderToOutbound,
  reopenOrder,
  SOURCE_CHANNEL_OPTIONS,
  submitOrder,
  unauditOrder,
  type SalOrder,
  type SalWarehouseOption,
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const orderId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!orderId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const doc = ref<SalOrder | null>(null)
const sourceQuoteNo = ref('')
const formRef = ref<InstanceType<typeof OrderForm> | null>(null)
const warehouses = ref<SalWarehouseOption[]>([])
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'sal:order:add' : mode.value === 'edit' ? 'sal:order:edit' : 'sal:order:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? t('sal.common.permCreate') : mode.value === 'edit' ? t('sal.common.permEdit') : t('sal.common.permView')
  ElMessage.warning(t('sal.order.noPermMsg', { action: label }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/sal/order')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

onMounted(async () => {
  const orgRes = await listSalOrgOptions().catch(() => ({ warehouses: [] as SalWarehouseOption[] }))
  warehouses.value = orgRes?.warehouses || []
})

const statusMeta = computed(() => {
  if (!doc.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const m = unifiedStatusMeta(doc.value.status, doc.value.statusLabel, doc.value.statusTag)
  const tagType: DocFormPageStatusType = doc.value.status === 'in_progress' ? 'teal' : m.tagType
  return { label: m.label, tagType }
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const d = doc.value
  if (!d?.sourceQuoteId) return null
  return {
    label: t('sal.quote.title'),
    billNo: sourceQuoteNo.value || d.sourceQuoteId,
    sourceLabel: metaOf(SOURCE_CHANNEL_OPTIONS, d.sourceChannel || 'push').label,
    onClick: () => {
      router.push({ path: '/sal/quotation/edit', query: { id: d.sourceQuoteId, mode: 'view' } })
    },
  }
})

const badges = computed<DocFormPageBadge[]>(() => {
  const d = doc.value
  if (!d) return []
  const list: DocFormPageBadge[] = []
  if (d.creditExceeded) list.push({ label: t('sal.order.riskCreditFull'), type: 'danger' })
  if (d.belowFloorPrice) list.push({ label: t('sal.order.riskBelowFloorFull'), type: 'danger' })
  if (d.lowMargin) list.push({ label: t('sal.order.riskLowMargin'), type: 'warning' })
  return list
})

const editable = computed(() => doc.value?.status === 'draft' || doc.value?.status === 'rejected')
const canContinue = computed(() => doc.value?.status === 'approved' || doc.value?.status === 'in_progress')
const canPushOutbound = computed(() => canContinue.value && Number(doc.value?.remainQty || 0) > 0)

const canSave = computed(() => {
  if (mode.value === 'create') return hasPerm('sal:order:add')
  if (mode.value === 'edit') return hasPerm('sal:order:edit') && (!doc.value || editable.value)
  return false
})

const canSubmitInEdit = computed(
  () => mode.value !== 'view' && hasPerm('sal:order:submit') && (mode.value === 'create' || !doc.value || editable.value),
)

const canEditInView = computed(() => mode.value === 'view' && !!doc.value && editable.value && hasPerm('sal:order:edit'))
const canSubmitInView = computed(() => mode.value === 'view' && !!doc.value && editable.value && hasPerm('sal:order:submit'))
const canPushInView = computed(() => mode.value === 'view' && canPushOutbound.value && hasPerm('sal:order:push'))
const canChangeInView = computed(() => mode.value === 'view' && canContinue.value && hasPerm('sal:order_change:add'))
const canUnauditInView = computed(
  () => mode.value === 'view' && doc.value?.status === 'approved' && hasPerm('sal:order:unaudit'),
)
const canCloseInView = computed(() => mode.value === 'view' && canContinue.value && hasPerm('sal:order:close'))
const canReopenInView = computed(() => mode.value === 'view' && doc.value?.status === 'closed' && hasPerm('sal:order:reopen'))
const canDeleteInView = computed(() => mode.value === 'view' && doc.value?.status === 'draft' && hasPerm('sal:order:remove'))

const hasMoreActions = computed(
  () => canChangeInView.value || canUnauditInView.value || canCloseInView.value || canDeleteInView.value,
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/order')
  } else {
    router.replace('/sal/order')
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
  if (orderId.value) {
    await formRef.value?.reload()
    void router.replace({ path: route.path, query: { id: orderId.value, mode: 'view' } })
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

function goEditMode() {
  if (!orderId.value) return
  router.replace({ path: route.path, query: { id: orderId.value } })
}

async function handleViewSubmit() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    t('sal.order.submitConfirm', { billNo: doc.value.billNo }),
    t('sal.common.confirmSubmitTitle'),
  )
  const res = await submitOrder(doc.value.id)
  ElMessage.success(res.docStatus === 'pending' ? t('sal.common.submittedWaitMsg') : t('sal.common.approvedDirectMsg'))
  await formRef.value?.reload()
}

async function handlePushOutbound() {
  if (!doc.value) return
  const whId = doc.value.warehouseId || warehouses.value[0]?.id || undefined
  const out = await pushOrderToOutbound(doc.value.id, whId)
  ElMessage.success(t('sal.order.pushSuccessEdit', { billNo: out.billNo }))
  router.push({ path: '/sal/outbound/edit', query: { id: out.id } })
}

async function handleReopen() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('sal.order.reopenConfirm', { billNo: doc.value.billNo }), t('sal.common.confirmReopenTitle'))
  await reopenOrder(doc.value.id)
  ElMessage.success(t('sal.common.reopenedMsg'))
  await formRef.value?.reload()
}

async function handleMoreCommand(cmd: string) {
  if (!doc.value) return
  switch (cmd) {
    case 'change':
      router.push({ path: '/sal/order-change/edit', query: { orderId: doc.value.id } })
      break
    case 'unaudit':
      await ElMessageBox.confirm(t('sal.order.unauditConfirm', { billNo: doc.value.billNo }), t('sal.common.confirmUnauditTitle'))
      await unauditOrder(doc.value.id)
      ElMessage.success(t('sal.order.unauditReleasedMsg'))
      await formRef.value?.reload()
      break
    case 'close': {
      const { value: reason } = await ElMessageBox.prompt(
        t('sal.order.closeEditPromptMsg', { billNo: doc.value.billNo }),
        t('sal.order.actionCloseOrder'),
        { inputPlaceholder: t('sal.order.closeReasonPlaceholder'), confirmButtonText: t('sal.order.closeConfirmBtn') },
      )
      await closeOrder(doc.value.id, reason || '')
      ElMessage.success(t('sal.order.closedEditMsg'))
      await formRef.value?.reload()
      break
    }
    case 'delete':
      await ElMessageBox.confirm(t('sal.order.deleteConfirm', { billNo: doc.value.billNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
      await deleteOrder(doc.value.id)
      ElMessage.success(t('sal.common.deletedMsg'))
      leaveToList()
      break
  }
}

function handleSaved(saved: SalOrder) {
  leavingAfterSave = true
  dirty.value = false
  doc.value = saved
}

function handleBack() {
  leaveToList()
}

onBeforeRouteLeave(async () => {
  if (leavingAfterSave || mode.value === 'view') return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('sal.common.leaveMsg'), t('sal.common.leaveTitle'), {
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
    :title="t('sal.order.title')"
    :mode="mode"
    :bill-no="doc?.billNo"
    :loading="loading"
    :status="statusMeta"
    :change-label="doc?.changed ? (doc?.lastChangeBillNo ? t('sal.order.changedWithNo', { billNo: doc.lastChangeBillNo }) : t('sal.order.changedTag')) : ''"
    :closed="doc?.closed"
    :badges="badges"
    :dirty="dirty"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode === 'view'">
        <el-button v-if="canEditInView" size="small" @click="goEditMode">{{ t('sal.common.edit') }}</el-button>
        <el-button v-if="canSubmitInView" size="small" type="primary" @click="handleViewSubmit">{{ t('sal.common.submitApproval') }}</el-button>
        <el-button v-else-if="canPushInView" size="small" type="primary" @click="handlePushOutbound">{{ t('sal.order.actionPushOutbound') }}</el-button>
        <el-button v-else-if="canReopenInView" size="small" type="primary" @click="handleReopen">{{ t('sal.common.reopen') }}</el-button>
        <el-dropdown v-if="hasMoreActions" trigger="click" @command="handleMoreCommand">
          <el-button size="small">
            {{ t('sal.common.more') }}<el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-if="canChangeInView" command="change">{{ t('sal.order.actionStartChange') }}</el-dropdown-item>
              <el-dropdown-item v-if="canUnauditInView" command="unaudit">{{ t('sal.common.unaudit') }}</el-dropdown-item>
              <el-dropdown-item v-if="canCloseInView" command="close">{{ t('sal.order.actionCloseOrder') }}</el-dropdown-item>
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

    <OrderForm
      ref="formRef"
      :order-id="orderId"
      :readonly="mode === 'view'"
      @loaded="doc = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
      @source-quote-no="sourceQuoteNo = $event"
    />
  </DocFormPage>
</template>
