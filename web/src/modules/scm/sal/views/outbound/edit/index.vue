<script setup lang="ts">
/**
 * 销售出库单专属页面（/sal/outbound/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏源单胶囊、未保存指示、主/次/更多三段式操作。
 * 权限：新建需 sal:outbound:add，编辑需 sal:outbound:edit，查看需 sal:outbound:list。
 */
import { computed, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocActionBar,
  DocFormPage,
  unifiedStatusMeta,
  type DocActionItem,
  type DocActionMoreGroup,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
} from '@/erp-kit'
import OutboundForm from '../form.vue'
import { useTabActions } from '@/kernel'
import {
  auditOutbound,
  createShipment,
  deleteOutbound,
  metaOf,
  pushOutboundToReturn,
  SOURCE_CHANNEL_OPTIONS,
  unauditOutbound,
  type SalOutbound,
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const closeRouteTab = useTabActions()?.closeRouteTab ?? null

const orderId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!orderId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const doc = ref<SalOutbound | null>(null)
const formRef = ref<InstanceType<typeof OutboundForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'sal:outbound:add' : mode.value === 'edit' ? 'sal:outbound:edit' : 'sal:outbound:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? t('sal.common.permCreate') : mode.value === 'edit' ? t('sal.common.permEdit') : t('sal.common.permView')
  ElMessage.warning(t('sal.outbound.noPermMsg', { action: label }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/sal/outbound')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const statusMeta = computed(() => {
  if (!doc.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const m = unifiedStatusMeta(doc.value.status, doc.value.statusLabel, doc.value.statusTag)
  const tagType: DocFormPageStatusType = doc.value.status === 'in_progress' ? 'teal' : m.tagType
  return { label: m.label, tagType }
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const d = doc.value
  if (!d?.orderBillNo) return null
  return {
    label: t('sal.order.title'),
    billNo: d.orderBillNo,
    sourceLabel: metaOf(SOURCE_CHANNEL_OPTIONS, d.sourceChannel || 'push').label,
    onClick: () => {
      if (d.orderId) {
        router.push({ path: '/sal/order/edit', query: { id: d.orderId, mode: 'view' } })
      } else {
        router.push({ path: '/sal/order', query: { billNo: d.orderBillNo } })
      }
    },
  }
})

const canSave = computed(() => {
  if (mode.value === 'create') return hasPerm('sal:outbound:add')
  if (mode.value === 'edit') return hasPerm('sal:outbound:edit') && (!doc.value || doc.value.docStatus === 'draft')
  return false
})

const canEditInView = computed(() => mode.value === 'view' && doc.value?.docStatus === 'draft' && hasPerm('sal:outbound:edit'))
const canAuditInView = computed(() => mode.value === 'view' && doc.value?.docStatus === 'draft' && hasPerm('sal:outbound:audit'))
const canShipmentInView = computed(
  () => mode.value === 'view' && doc.value?.docStatus === 'approved' && hasPerm('sal:shipment:add'),
)
const canPushReturnInView = computed(
  () =>
    mode.value === 'view' &&
    doc.value?.docStatus === 'approved' &&
    Number(doc.value?.remainQty || 0) > 0 &&
    hasPerm('sal:outbound:push'),
)
const canUnauditInView = computed(
  () =>
    mode.value === 'view' &&
    doc.value?.docStatus === 'approved' &&
    doc.value?.execStatus === 'none' &&
    hasPerm('sal:outbound:unaudit'),
)
const canDeleteInView = computed(
  () => mode.value === 'view' && doc.value?.docStatus === 'draft' && hasPerm('sal:outbound:remove'),
)

const hasSecondaryPushReturn = computed(() => canPushReturnInView.value && canShipmentInView.value)
const hasMoreActions = computed(
  () => hasSecondaryPushReturn.value || canUnauditInView.value || canDeleteInView.value,
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/outbound')
  } else {
    router.replace('/sal/outbound')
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

function goEditMode() {
  if (!orderId.value) return
  router.replace({ path: route.path, query: { id: orderId.value } })
}

async function handleAudit() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('sal.outbound.auditEditConfirm', { billNo: doc.value.billNo }), t('sal.common.confirmAuditPostTitle'))
  await auditOutbound(doc.value.id)
  ElMessage.success(t('sal.common.auditPostedMsg'))
  await formRef.value?.reload()
}

const shipDialogVisible = ref(false)
const shipSaving = ref(false)
const shipForm = reactive({
  carrier: '',
  trackingNo: '',
  receiverName: '',
  receiverPhone: '',
  shippingAddress: '',
  freightAmount: '0',
  remark: '',
})

function openQuickShipment() {
  if (!doc.value) return
  shipForm.carrier = ''
  shipForm.trackingNo = ''
  shipForm.receiverName = ''
  shipForm.receiverPhone = ''
  shipForm.shippingAddress = ''
  shipForm.freightAmount = '0'
  shipForm.remark = t('sal.outbound.shipRemarkTemplate', { billNo: doc.value.billNo })
  shipDialogVisible.value = true
}

async function submitQuickShipment() {
  if (!doc.value) return
  shipSaving.value = true
  try {
    await createShipment({
      customerId: doc.value.customerId,
      outboundIds: [doc.value.id],
      carrier: shipForm.carrier,
      trackingNo: shipForm.trackingNo,
      receiverName: shipForm.receiverName,
      receiverPhone: shipForm.receiverPhone,
      shippingAddress: shipForm.shippingAddress,
      freightAmount: shipForm.freightAmount || '0',
      remark: shipForm.remark,
    })
    ElMessage.success(t('sal.outbound.shipCreatedMsg'))
    shipDialogVisible.value = false
    await formRef.value?.reload()
  } finally {
    shipSaving.value = false
  }
}

async function handlePushReturn() {
  if (!doc.value) return
  const ret = await pushOutboundToReturn(doc.value.id, {
    returnType: 'good',
    warehouseId: doc.value.warehouseId,
  })
  ElMessage.success(t('sal.outbound.pushReturnSuccessEdit', { billNo: ret.billNo }))
  router.push({ path: '/sal/return/edit', query: { id: ret.id } })
}

const outboundSecondaryAction = computed<DocActionItem | null>(() => {
  if (canEditInView.value) return { key: 'edit', label: t('sal.common.edit') }
  return null
})

const outboundPrimaryAction = computed<DocActionItem | null>(() => {
  if (canAuditInView.value) return { key: 'audit', label: t('sal.common.auditPost') }
  if (canShipmentInView.value) return { key: 'shipment', label: t('sal.outbound.actionCreateShipment') }
  if (canPushReturnInView.value) return { key: 'pushReturn', label: t('sal.outbound.actionPushReturn') }
  return null
})

const outboundPushOptions = computed<DocActionItem[]>(() => {
  if (outboundPrimaryAction.value?.key === 'shipment' && hasSecondaryPushReturn.value) {
    return [{ key: 'pushReturn', label: t('sal.outbound.actionPushReturn') }]
  }
  return []
})

const outboundMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const stateItems: DocActionItem[] = []
  if (canUnauditInView.value) stateItems.push({ key: 'unaudit', label: t('sal.common.unaudit') })
  const dangerItems: DocActionItem[] = []
  if (canDeleteInView.value) dangerItems.push({ key: 'delete', label: t('sal.common.deleteDraft'), danger: true })
  return [{ items: stateItems }, { items: dangerItems }]
})

function handleOutboundViewBarAction(cmd: string) {
  switch (cmd) {
    case 'edit':
      goEditMode()
      break
    case 'audit':
      void handleAudit()
      break
    case 'shipment':
      openQuickShipment()
      break
    default:
      void handleMoreCommand(cmd)
  }
}

async function handleMoreCommand(cmd: string) {
  if (!doc.value) return
  switch (cmd) {
    case 'pushReturn':
      await handlePushReturn()
      break
    case 'unaudit':
      await ElMessageBox.confirm(t('sal.outbound.unauditEditConfirm', { billNo: doc.value.billNo }), t('sal.common.confirmUnauditTitle'))
      await unauditOutbound(doc.value.id)
      ElMessage.success(t('sal.common.unauditedMsg'))
      await formRef.value?.reload()
      break
    case 'delete':
      await ElMessageBox.confirm(t('sal.outbound.deleteConfirm', { billNo: doc.value.billNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
      await deleteOutbound(doc.value.id)
      ElMessage.success(t('sal.common.deletedMsg'))
      leaveToList()
      break
  }
}

function handleSaved(saved: SalOutbound) {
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
    :title="t('sal.outbound.title')"
    :mode="mode"
    :bill-no="doc?.billNo"
    :loading="loading"
    :status="statusMeta"
    :dirty="dirty"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode === 'view'">
        <DocActionBar
          :secondary="outboundSecondaryAction"
          :primary="outboundPrimaryAction"
          :push-options="outboundPushOptions"
          :more-groups="outboundMoreGroups"
          :more-label="t('sal.common.more')"
          @action="handleOutboundViewBarAction"
        />
      </template>
      <template v-else>
        <el-button size="small" @click="handleCancelEdit">{{ t('sal.common.cancel') }}</el-button>
        <el-button v-if="canSave" size="small" type="primary" :loading="saving" @click="handleSave">{{ t('sal.common.save') }}</el-button>
      </template>
    </template>

    <OutboundForm
      ref="formRef"
      :order-id="orderId"
      :readonly="mode === 'view'"
      @loaded="doc = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />

    <el-dialog v-model="shipDialogVisible" :title="t('sal.outbound.createShipTitle')" width="520px">
      <el-form :model="shipForm" label-width="84px" size="small">
        <el-form-item :label="t('sal.outbound.carrier')">
          <el-input v-model="shipForm.carrier" :placeholder="t('sal.outbound.carrierShortPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('sal.outbound.trackingNo')">
          <el-input v-model="shipForm.trackingNo" :placeholder="t('sal.outbound.trackingNoPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('sal.outbound.receiverName')">
          <el-input v-model="shipForm.receiverName" />
        </el-form-item>
        <el-form-item :label="t('sal.outbound.receiverPhone')">
          <el-input v-model="shipForm.receiverPhone" />
        </el-form-item>
        <el-form-item :label="t('sal.outbound.shippingAddress')">
          <el-input v-model="shipForm.shippingAddress" />
        </el-form-item>
        <el-form-item :label="t('sal.outbound.freightAmount')">
          <el-input v-model="shipForm.freightAmount" />
        </el-form-item>
        <el-form-item :label="t('sal.common.remark')">
          <el-input v-model="shipForm.remark" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button size="small" @click="shipDialogVisible = false">{{ t('sal.common.cancel') }}</el-button>
        <el-button size="small" type="primary" :loading="shipSaving" @click="submitQuickShipment">{{ t('sal.outbound.confirmCreateShipBtn') }}</el-button>
      </template>
    </el-dialog>
  </DocFormPage>
</template>
