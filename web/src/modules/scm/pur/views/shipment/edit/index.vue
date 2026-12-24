<script setup lang="ts">
/**
 * 采购发运专属页面（/logistics/pur-shipment/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏未保存指示与按钮主次分组。
 */
import { computed, inject, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, unifiedStatusMeta, type DocFormPageStatusType } from '@/erp-kit'
import ShipmentForm from '../form.vue'
import type { PurShipment } from '@/modules/scm/pur/api'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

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

function handleBack() {
  router.push('/logistics/pur-shipment')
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
        <el-button v-if="canEdit" size="small" @click="handleSwitchEdit">{{ t('pur.common.actions.edit') }}</el-button>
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
