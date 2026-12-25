<script setup lang="ts">
/**
 * 采购发运专属页面（/logistics/pur-shipment/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏未保存指示与按钮主次分组。
 */
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { DocActionBar, DocFormPage, unifiedStatusMeta, type DocActionItem, type DocActionMoreGroup, type DocFormPageStatusType } from '@/erp-kit'
import ShipmentForm from '../form.vue'
import {
  deleteShipment,
  deliverShipment,
  dispatchShipment,
  type PurShipment,
} from '@/modules/scm/pur/api'
import { useTabActions } from '@/kernel'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const closeRouteTab = useTabActions()?.closeRouteTab ?? null

const docId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const initialSupplierId = computed(() =>
  typeof route.query.supplierId === 'string' ? route.query.supplierId : '',
)
const initialOrderId = computed(() =>
  typeof route.query.orderId === 'string' ? route.query.orderId : '',
)
const initialReceiptId = computed(() =>
  typeof route.query.receiptId === 'string' ? route.query.receiptId : '',
)
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!docId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const doc = ref<PurShipment | null>(null)
const formRef = ref<InstanceType<typeof ShipmentForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'pur:shipment:add' : mode.value === 'edit' ? 'pur:shipment:edit' : 'pur:shipment:list'
  if (hasPerm(perm)) return true
  const action = mode.value === 'create' ? t('pur.common.actions.add') : mode.value === 'edit' ? t('pur.common.actions.edit') : t('pur.common.actions.view')
  ElMessage.warning(t('pur.common.messages.noPerm', { doc: t('pur.shipment.docName'), action }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/logistics/pur-shipment')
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

const canEdit = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.shipStatus !== 'delivered' && hasPerm('pur:shipment:edit'),
)
const canDispatch = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.shipStatus === 'pending' && hasPerm('pur:shipment:dispatch'),
)
const canDeliver = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.shipStatus === 'shipped' && hasPerm('pur:shipment:deliver'),
)
const canDelete = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.shipStatus === 'pending' && hasPerm('pur:shipment:remove'),
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/logistics/pur-shipment')
  } else {
    router.replace('/logistics/pur-shipment')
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

async function handleDispatch() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认发运单 ${doc.value.shipmentNo} 已发货？`, '确认发货', { type: 'info' })
  await dispatchShipment(doc.value.id, { carrier: doc.value.carrier, trackingNo: doc.value.trackingNo })
  ElMessage.success('已标记为在途')
  await formRef.value?.reload()
}

async function handleDeliver() {
  if (!doc.value) return
  const { value } = await ElMessageBox.prompt(`确认发运单 ${doc.value.shipmentNo} 已签收？可填写签收备注：`, '确认签收', {
    confirmButtonText: '确认签收',
    cancelButtonText: t('pur.common.actions.cancel'),
    inputPlaceholder: '签收备注（可选）',
  })
  await deliverShipment(doc.value.id, value || '')
  ElMessage.success('已确认签收')
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认删除发运单 ${doc.value.shipmentNo}？`, t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteShipment(doc.value.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  leaveToList()
}

function handleBack() {
  if (closeRouteTab) {
    closeRouteTab(route.path, '/logistics/pur-shipment')
  } else {
    router.push('/logistics/pur-shipment')
  }
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('pur.common.messages.leaveConfirmText', { doc: t('pur.shipment.docName') }), t('pur.common.messages.leaveConfirmTitle'), {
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
  canEdit.value ? { key: 'edit', label: t('pur.common.actions.edit') } : null,
)
const viewPrimaryAction = computed<DocActionItem | null>(() => {
  if (canDispatch.value) return { key: 'dispatch', label: '确认发货' }
  if (canDeliver.value) return { key: 'deliver', label: '确认签收' }
  return null
})
const viewMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const dangerItems: DocActionItem[] = []
  if (canDelete.value) dangerItems.push({ key: 'delete', label: t('pur.common.actions.deleteDoc'), danger: true })
  return [{ items: dangerItems }]
})
function handleViewBarAction(cmd: string) {
  if (cmd === 'edit') handleSwitchEdit()
  else if (cmd === 'dispatch') void handleDispatch()
  else if (cmd === 'deliver') void handleDeliver()
  else if (cmd === 'delete') void handleDelete()
}
</script>

<template>
  <DocFormPage
    v-if="allowed"
    :title="t('pur.shipment.docName')"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.shipmentNo || ''"
    :status="statusMeta"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button text size="small" @click="handleCancelEdit">{{ t('pur.common.actions.cancel') }}</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">{{ t('pur.common.actions.saveDraft') }}</el-button>
      </template>
      <template v-else>
        <DocActionBar
          :secondary="viewSecondaryAction"
          :primary="viewPrimaryAction"
          :more-groups="viewMoreGroups"
          :more-label="t('pur.common.actions.more')"
          @action="handleViewBarAction"
        />
      </template>
    </template>
    <ShipmentForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      :initial-supplier-id="initialSupplierId"
      :initial-order-id="initialOrderId"
      :initial-receipt-id="initialReceiptId"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />
  </DocFormPage>
</template>
