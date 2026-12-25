<script setup lang="ts">
/**
 * 销售发运专属新建/编辑/查看页（/logistics/sal-shipment/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏未保存指示、主/次/更多三段式操作。
 * 权限：新建需 sal:shipment:add，编辑需 sal:shipment:edit，查看需 sal:shipment:list。
 */
import { computed, onMounted, ref, watch } from 'vue'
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
  type DocFormPageStatusType,
} from '@/erp-kit'
import ShipmentForm from '../form.vue'
import { useTabActions } from '@/kernel'
import {
  deleteShipment,
  deliverShipment,
  dispatchShipment,
  type SalShipment,
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const closeRouteTab = useTabActions()?.closeRouteTab ?? null

const shipmentId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!shipmentId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const shipment = ref<SalShipment | null>(null)
const formRef = ref<InstanceType<typeof ShipmentForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'sal:shipment:add'
      : mode.value === 'view'
        ? 'sal:shipment:list'
        : 'sal:shipment:edit'
  if (hasPerm(perm)) return true
  const actionLabel = mode.value === 'create' ? t('sal.common.permCreate') : mode.value === 'view' ? t('sal.common.permView') : t('sal.common.permEdit')
  ElMessage.warning(t('sal.shipment.noPermMsg', { action: actionLabel }))
  return false
}

function ensurePerm() {
  if (!checkPerm()) {
    allowed.value = false
    router.replace('/logistics/sal-shipment')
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

const statusMeta = computed(() => {
  if (!shipment.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  return unifiedStatusMeta(
    shipment.value.status,
    shipment.value.statusLabel,
    shipment.value.statusTag,
  )
})

const canEditInView = computed(
  () => mode.value === 'view' && !!shipment.value && shipment.value.shipStatus !== 'delivered' && hasPerm('sal:shipment:edit'),
)
const canDispatchInView = computed(
  () => mode.value === 'view' && shipment.value?.shipStatus === 'pending' && hasPerm('sal:shipment:deliver'),
)
const canDeliverInView = computed(
  () => mode.value === 'view' && shipment.value?.shipStatus === 'shipped' && hasPerm('sal:shipment:deliver'),
)
const canDeleteInView = computed(
  () => mode.value === 'view' && shipment.value?.shipStatus === 'pending' && hasPerm('sal:shipment:remove'),
)

function switchToEdit() {
  if (!shipmentId.value) return
  router.replace({ path: route.path, query: { id: shipmentId.value } })
}

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/logistics/sal-shipment')
  } else {
    router.replace('/logistics/sal-shipment')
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
  if (shipmentId.value) {
    await formRef.value?.reload()
    void router.replace({ path: route.path, query: { id: shipmentId.value, mode: 'view' } })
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

async function handleDispatch() {
  if (!shipment.value) return
  await ElMessageBox.confirm(t('sal.shipment.dispatchEditConfirm', { shipmentNo: shipment.value.shipmentNo }), t('sal.shipment.dispatchEditConfirmTitle'))
  await dispatchShipment(shipment.value.id)
  ElMessage.success(t('sal.shipment.dispatchedEditMsg'))
  await formRef.value?.reload()
}

async function handleDeliver() {
  if (!shipment.value) return
  const { value: note } = await ElMessageBox.prompt(t('sal.shipment.deliverEditPromptMsg'), t('sal.shipment.actionConfirmDeliver'))
  await deliverShipment(shipment.value.id, note || '')
  ElMessage.success(t('sal.shipment.deliveredEditMsg'))
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!shipment.value) return
  await ElMessageBox.confirm(t('sal.shipment.deleteEditConfirm', { shipmentNo: shipment.value.shipmentNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
  await deleteShipment(shipment.value.id)
  ElMessage.success(t('sal.common.deletedMsg'))
  leaveToList()
}

function handleSaved(saved: SalShipment) {
  leavingAfterSave = true
  dirty.value = false
  shipment.value = saved
}

function handleBack() {
  leaveToList()
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('sal.shipment.leaveConfirm'), t('sal.common.leaveTitle'), {
      type: 'warning',
      confirmButtonText: t('sal.common.leaveConfirm'),
      cancelButtonText: t('sal.common.stayOnPage'),
    })
    return true
  } catch {
    return false
  }
})
const viewSecondaryAction = computed<DocActionItem | null>(() =>
  canEditInView.value ? { key: 'edit', label: t('sal.common.edit') } : null,
)
const viewPrimaryAction = computed<DocActionItem | null>(() => {
  if (canDispatchInView.value) return { key: 'dispatch', label: t('sal.shipment.actionConfirmDispatch') }
  if (canDeliverInView.value) return { key: 'deliver', label: t('sal.shipment.actionConfirmDeliver') }
  return null
})
const viewMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const dangerItems: DocActionItem[] = []
  if (canDeleteInView.value) dangerItems.push({ key: 'delete', label: t('sal.shipment.actionDeleteRecord'), danger: true })
  return [{ items: dangerItems }]
})
function handleViewBarAction(cmd: string) {
  if (cmd === 'edit') switchToEdit()
  else if (cmd === 'dispatch') void handleDispatch()
  else if (cmd === 'deliver') void handleDeliver()
  else if (cmd === 'delete') void handleDelete()
}
</script>

<template>
  <DocFormPage
    v-if="allowed"
    :title="t('sal.shipment.title')"
    :mode="mode"
    :loading="loading"
    :bill-no="shipment?.shipmentNo || ''"
    :status="statusMeta"
    :dirty="dirty"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode === 'view'">
        <DocActionBar
          :secondary="viewSecondaryAction"
          :primary="viewPrimaryAction"
          :more-groups="viewMoreGroups"
          :more-label="t('sal.common.more')"
          @action="handleViewBarAction"
        />
      </template>
      <template v-else>
        <el-button size="small" @click="handleCancelEdit">{{ t('sal.common.cancel') }}</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">{{ t('sal.common.save') }}</el-button>
      </template>
    </template>

    <ShipmentForm
      ref="formRef"
      :order-id="shipmentId"
      :readonly="mode === 'view'"
      @loaded="shipment = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
  </DocFormPage>
</template>
