<script setup lang="ts">
/**
 * 采购订单专属页面（/pur/order/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏面包屑、源单胶囊、未保存指示、主/次/更多三段式操作。
 * 权限：新建需 pur:order:add，编辑需 pur:order:edit，查看需 pur:order:list。
 */
import { computed, inject, onMounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocFormPage,
  unifiedStatusMeta,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
} from '@/erp-kit'
import { pickDefaultWarehouse } from '@/modules/mdm/api'
import { exportProvider } from '@/modules/platform/api'
import OrderForm from '../form.vue'
import {
  closeOrder,
  deleteOrder,
  listPurOrgOptions,
  metaOf,
  pushOrderToReceipt,
  pushOrderToReceive,
  reopenOrder,
  SOURCE_CHANNEL_OPTIONS,
  submitOrder,
  todayStr,
  toNumber,
  unauditOrder,
  type PurOrder,
  type PurWarehouseOption,
} from '@/modules/scm/pur/api'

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
const doc = ref<PurOrder | null>(null)
const formRef = ref<InstanceType<typeof OrderForm> | null>(null)
const warehouses = ref<PurWarehouseOption[]>([])
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'pur:order:add' : mode.value === 'edit' ? 'pur:order:edit' : 'pur:order:list'
  if (hasPerm(perm)) return true
  const action = t(
    mode.value === 'create'
      ? 'pur.common.actions.add'
      : mode.value === 'edit'
        ? 'pur.common.actions.edit'
        : 'pur.common.actions.view',
  )
  ElMessage.warning(t('pur.common.messages.noPerm', { doc: t('pur.order.docName'), action }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/order')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

onMounted(async () => {
  const orgRes = await listPurOrgOptions().catch(() => ({ warehouses: [] }))
  warehouses.value = orgRes?.warehouses || []
})

const statusMeta = computed(() => {
  if (!doc.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const m = unifiedStatusMeta(doc.value.status, doc.value.statusLabel, doc.value.statusTag)
  const tagType: DocFormPageStatusType = doc.value.status === 'in_progress' ? 'teal' : m.tagType
  return { label: m.label, tagType }
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const prNo = doc.value?.sourcePrBillNo
  if (!prNo) return null
  return {
    label: t('pur.requisition.docName'),
    billNo: prNo,
    sourceLabel: metaOf(SOURCE_CHANNEL_OPTIONS, doc.value?.sourceChannel || 'push').label,
    onClick: () => {
      router.push({ path: '/pur/requisition', query: { billNo: prNo } })
    },
  }
})

const isEditableStatus = computed(
  () => !!doc.value && (doc.value.status === 'draft' || doc.value.status === 'rejected') && !doc.value.closed,
)

const canSubmit = computed(
  () =>
    (mode.value === 'create' || (mode.value === 'edit' && isEditableStatus.value)) &&
    hasPerm('pur:order:submit'),
)

const canEdit = computed(
  () => mode.value === 'view' && isEditableStatus.value && hasPerm('pur:order:edit'),
)

const canContinue = computed(
  () => !!doc.value && (doc.value.status === 'approved' || doc.value.status === 'in_progress'),
)

const canPushReceive = computed(
  () => canContinue.value && toNumber(doc.value?.remainQty) > 0 && hasPerm('pur:order:push'),
)

const canPushReceipt = computed(() => {
  if (!canContinue.value || !doc.value || !hasPerm('pur:order:push')) return false
  const stockRem =
    doc.value.remainStockQty !== undefined ? Number(doc.value.remainStockQty) : Number(doc.value.remainQty || 0)
  return stockRem > 0
})

const canPushShipment = computed(
  () => canContinue.value && hasPerm('pur:shipment:add'),
)

const canNewChange = computed(
  () => canContinue.value && hasPerm('pur:order_change:add'),
)

const canUnaudit = computed(
  () => !!doc.value && doc.value.status === 'approved' && hasPerm('pur:order:unaudit'),
)

const canClose = computed(
  () => canContinue.value && hasPerm('pur:order:close'),
)

const canReopen = computed(
  () => !!doc.value && doc.value.status === 'closed' && hasPerm('pur:order:reopen'),
)

const canDelete = computed(
  () => isEditableStatus.value && hasPerm('pur:order:remove'),
)

const pendingRowCount = computed(() => {
  const items = doc.value?.items || []
  if (!items.length || doc.value?.closed) return 0
  return items.filter((it) => {
    const qty = toNumber(it.qty)
    return !it.closed && qty > 0 && toNumber(it.executedQty) < qty
  }).length
})

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/order')
  } else {
    router.replace('/pur/order')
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

async function handleSubmitFromView() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    t('pur.order.submitConfirm', { billNo: doc.value.billNo }),
    t('pur.common.messages.submitConfirmTitle'),
  )
  const res = await submitOrder(doc.value.id)
  ElMessage.success(t(res.docStatus === 'pending' ? 'pur.common.messages.submitPending' : 'pur.common.messages.submitAutoApproved'))
  await formRef.value?.reload()
}

function handleSwitchEdit() {
  router.replace({ path: route.path, query: { id: docId.value } })
}

async function handlePushReceive() {
  if (!doc.value) return
  const rec = await pushOrderToReceive(doc.value.id, {
    billDate: `${todayStr()}T00:00:00Z`,
    remark: t('pur.order.pushReceiveRemark', { billNo: doc.value.billNo }),
  })
  ElMessage.success(t('pur.order.pushedReceiveSuccess', { billNo: rec.billNo }))
  router.push({ path: '/pur/receive/edit', query: { id: rec.id } })
}

// 下推采购入库单弹窗
const pushDialogVisible = ref(false)
const pushing = ref(false)
const pushForm = reactive({
  warehouseId: '',
  billDate: todayStr(),
  remark: '',
})

function openPushReceipt() {
  if (!doc.value) return
  pushForm.warehouseId = doc.value.warehouseId || pickDefaultWarehouse(warehouses.value)?.id || ''
  pushForm.billDate = todayStr()
  pushForm.remark = t('pur.order.pushReceiptRemark', { billNo: doc.value.billNo })
  pushDialogVisible.value = true
}

async function confirmPushReceipt() {
  if (!doc.value) return
  pushing.value = true
  try {
    const grn = await pushOrderToReceipt(doc.value.id, {
      warehouseId: pushForm.warehouseId || undefined,
      billDate: `${pushForm.billDate}T00:00:00Z`,
      remark: pushForm.remark,
    })
    ElMessage.success(t('pur.order.pushedReceiptSuccess', { billNo: grn.billNo }))
    pushDialogVisible.value = false
    await formRef.value?.reload()
    router.push({ path: '/pur/receipt/edit', query: { id: grn.id } })
  } finally {
    pushing.value = false
  }
}

function handlePushShipment() {
  if (!doc.value) return
  router.push({
    path: '/logistics/pur-shipment/edit',
    query: { supplierId: doc.value.supplierId, orderId: doc.value.id },
  })
}

function handleNewChange() {
  if (!doc.value) return
  router.push({ path: '/pur/order-change/edit', query: { orderId: doc.value.id } })
}

async function handleUnaudit() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.order.unauditConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.unauditConfirmTitle'))
  await unauditOrder(doc.value.id)
  ElMessage.success(t('pur.common.messages.unauditSuccess'))
  await formRef.value?.reload()
}

async function handleClose() {
  if (!doc.value) return
  const { value } = await ElMessageBox.prompt(
    t('pur.order.closePromptText'),
    t('pur.order.closePromptTitle', { billNo: doc.value.billNo }),
    { inputPlaceholder: t('pur.order.closePromptPlaceholder') },
  )
  await closeOrder(doc.value.id, { reason: value || '' })
  ElMessage.success(t('pur.order.closedSuccess'))
  await formRef.value?.reload()
}

async function handleReopen() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    t('pur.order.reopenConfirm', { billNo: doc.value.billNo }),
    t('pur.common.messages.reopenConfirmTitle'),
    { type: 'warning' },
  )
  await reopenOrder(doc.value.id)
  ElMessage.success(t('pur.order.reopenedSuccess'))
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.order.deleteConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteOrder(doc.value.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  leaveToList()
}

async function handleExport() {
  if (!doc.value) return
  await exportProvider('pur.order', { billNo: doc.value.billNo })
  ElMessage.success(t('pur.common.messages.exportDone'))
}

function handleMoreCommand(cmd: string) {
  switch (cmd) {
    case 'pushReceipt':
      openPushReceipt()
      break
    case 'pushShipment':
      handlePushShipment()
      break
    case 'newChange':
      handleNewChange()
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
    case 'export':
      void handleExport()
      break
    case 'delete':
      void handleDelete()
      break
  }
}

function handleBack() {
  router.push('/pur/order')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('pur.common.messages.leaveConfirmText', { doc: t('pur.order.docName') }), t('pur.common.messages.leaveConfirmTitle'), {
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
    :title="t('pur.order.docName')"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :status="doc ? statusMeta : null"
    :change-label="doc?.changed ? (doc.lastChangeBillNo ? t('pur.common.messages.changedTagWithNo', { billNo: doc.lastChangeBillNo }) : t('pur.common.messages.changedTag')) : ''"
    change-tag-type="warning"
    :closed="Boolean(doc?.closed)"
    :source-ref="sourceRef"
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
          @click="handleSubmit"
        >
          {{ t('pur.common.actions.submit') }}
        </el-button>
      </template>

      <template v-else-if="doc">
        <el-dropdown trigger="click" @command="handleMoreCommand">
          <el-button size="small">
            <span>{{ t('pur.common.actions.more') }}</span>
            <el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-if="canPushReceipt" command="pushReceipt">{{ t('pur.order.actPushReceipt') }}</el-dropdown-item>
              <el-dropdown-item v-if="canPushShipment" command="pushShipment">{{ t('pur.order.actPushShipment') }}</el-dropdown-item>
              <el-dropdown-item v-if="canNewChange" command="newChange">{{ t('pur.order.actLaunchChange') }}</el-dropdown-item>
              <el-dropdown-item v-if="canUnaudit" command="unaudit" divided>{{ t('pur.common.actions.unaudit') }}</el-dropdown-item>
              <el-dropdown-item v-if="canClose" command="close">{{ t('pur.common.actions.closeDoc') }}</el-dropdown-item>
              <el-dropdown-item v-if="canReopen" command="reopen">{{ t('pur.common.actions.reopen') }}</el-dropdown-item>
              <el-dropdown-item command="export" :divided="canPushReceipt || canPushShipment || canNewChange || canUnaudit || canClose || canReopen">
                {{ t('pur.common.actions.exportExcel') }}
              </el-dropdown-item>
              <el-dropdown-item v-if="canDelete" command="delete" divided class="!text-red-600">
                {{ t('pur.common.actions.deleteDoc') }}
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>

        <el-button v-if="canEdit" size="small" @click="handleSwitchEdit">{{ t('pur.common.actions.edit') }}</el-button>

        <el-button
          v-if="isEditableStatus && hasPerm('pur:order:submit')"
          size="small"
          type="primary"
          @click="handleSubmitFromView"
        >
          {{ t('pur.common.actions.submit') }}
        </el-button>

        <el-button
          v-else-if="canPushReceive"
          size="small"
          type="primary"
          @click="handlePushReceive"
        >
          <span>{{ t('pur.order.actPushReceive') }}</span>
          <span
            v-if="pendingRowCount > 0"
            class="ml-1.5 rounded-full bg-white/20 px-1.5 py-0.5 text-[11px] font-medium leading-none"
          >
            {{ t('pur.order.pendingRowsBadge', { count: pendingRowCount }) }}
          </span>
        </el-button>
      </template>
    </template>

    <OrderForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />

    <el-dialog v-model="pushDialogVisible" :title="t('pur.order.pushReceiptEditDialogTitle')" width="460px" destroy-on-close>
      <el-form :model="pushForm" label-width="90px">
        <el-form-item :label="t('pur.order.docName')">
          <el-input :model-value="doc?.billNo" disabled />
        </el-form-item>
        <el-form-item :label="t('pur.order.receiptWarehouseLabel')">
          <el-select v-model="pushForm.warehouseId" filterable :placeholder="t('pur.order.warehousePlaceholderLineOrSpec')" style="width: 100%">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.order.receiptDateLabel')">
          <el-date-picker v-model="pushForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.remark')">
          <el-input v-model="pushForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pushDialogVisible = false">{{ t('pur.common.actions.cancel') }}</el-button>
        <el-button type="primary" :loading="pushing" @click="confirmPushReceipt">{{ t('pur.order.generateReceiptBtn') }}</el-button>
      </template>
    </el-dialog>
  </DocFormPage>
</template>
