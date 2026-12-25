<script setup lang="ts">
/**
 * 销售订单变更专属新建/查看页（/sal/order-change/edit 新建，可选 ?orderId=xxx 预选源订单；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏源单胶囊、未保存指示、主/次/更多三段式操作。
 * 权限：新建需 sal:order_change:add，查看需 sal:order_change:list；后端无更新接口，有 id 一律按查看模式。
 */
import { computed, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  confirmWithdrawWorkflow,
  DocActionBar,
  DocFormPage,
  unifiedStatusMeta,
  type DocActionItem,
  type DocActionMoreGroup,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
} from '@/erp-kit'
import OrderChangeForm from '../form.vue'
import { useTabActions } from '@/kernel'
import {
  deleteOrderChange,
  submitOrderChange,
  type SalOrderChange,
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const closeRouteTab = useTabActions()?.closeRouteTab ?? null

const changeId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const orderId = computed(() => (typeof route.query.orderId === 'string' ? route.query.orderId : ''))
const mode = computed<'create' | 'view'>(() => (changeId.value ? 'view' : 'create'))

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const detail = ref<SalOrderChange | null>(null)
const formRef = ref<InstanceType<typeof OrderChangeForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'sal:order_change:add' : 'sal:order_change:list'
  if (hasPerm(perm)) return true
  ElMessage.warning(t('sal.orderChange.noPermMsg', { action: mode.value === 'create' ? t('sal.common.permCreate') : t('sal.common.permView') }))
  return false
}

function ensurePerm() {
  if (!checkPerm()) {
    allowed.value = false
    router.replace('/sal/order-change')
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
  done: t('sal.orderChange.statusEffective'),
}))

const statusMeta = computed(() => {
  const d = detail.value
  if (!d) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const key = d.status || d.docStatus
  const m = unifiedStatusMeta(key, d.statusLabel, d.statusTag)
  if (!d.statusLabel && STATUS_LABEL_OVERRIDES.value[key]) {
    return { label: STATUS_LABEL_OVERRIDES.value[key], tagType: m.tagType }
  }
  return { label: m.label, tagType: m.tagType }
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const d = detail.value
  if (!d?.orderBillNo) return null
  return {
    label: t('sal.order.title'),
    billNo: d.orderBillNo,
    onClick: () => {
      if (d.orderId) {
        router.push({ path: '/sal/order/edit', query: { id: d.orderId, mode: 'view' } })
      } else {
        router.push({ path: '/sal/order', query: { billNo: d.orderBillNo } })
      }
    },
  }
})

const canSubmitInView = computed(
  () =>
    mode.value === 'view' &&
    !!detail.value &&
    (detail.value.docStatus === 'draft' || detail.value.docStatus === 'rejected') &&
    hasPerm('sal:order_change:submit'),
)
const canDeleteInView = computed(
  () => mode.value === 'view' && detail.value?.docStatus === 'draft' && hasPerm('sal:order_change:remove'),
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/order-change')
  } else {
    router.replace('/sal/order-change')
  }
}

async function handleCancelCreate() {
  if (formRef.value?.isDirty()) {
    try {
      await ElMessageBox.confirm(t('sal.common.discardBackMsg'), t('sal.common.discardTitle'), {
        type: 'warning',
        confirmButtonText: t('sal.common.discardConfirm'),
        cancelButtonText: t('sal.common.continueEdit'),
      })
    } catch {
      return
    }
  }
  dirty.value = false
  leaveToList()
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

async function handleViewSubmit() {
  if (!detail.value) return
  await ElMessageBox.confirm(
    t('sal.orderChange.submitEditConfirm', { billNo: detail.value.billNo }),
    t('sal.common.confirmSubmitTitle'),
  )
  const res = await submitOrderChange(detail.value.id)
  ElMessage.success(res.docStatus === 'pending' ? t('sal.common.submittedWaitMsg') : t('sal.orderChange.effectiveDirectEditMsg'))
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!detail.value) return
  await ElMessageBox.confirm(t('sal.orderChange.deleteConfirm', { billNo: detail.value.billNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
  await deleteOrderChange(detail.value.id)
  ElMessage.success(t('sal.common.deletedMsg'))
  leaveToList()
}

function handleSaved(saved: SalOrderChange) {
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
    await ElMessageBox.confirm(t('sal.orderChange.leaveConfirm'), t('sal.common.leaveTitle'), {
      type: 'warning',
      confirmButtonText: t('sal.common.leaveConfirm'),
      cancelButtonText: t('sal.common.stayOnPage'),
    })
    return true
  } catch {
    return false
  }
})
const viewPrimaryAction = computed<DocActionItem | null>(() =>
  canSubmitInView.value ? { key: 'submit', label: t('sal.common.submitApproval') } : null,
)
const viewMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const stateItems: DocActionItem[] = []
  if (detail.value?.docStatus === 'pending' && detail.value?.wfInstanceId && hasPerm('workflow:instance:withdraw')) {
    stateItems.push({ key: 'withdraw', label: '撤回审批' })
  }
  const dangerItems: DocActionItem[] = []
  if (canDeleteInView.value) dangerItems.push({ key: 'delete', label: t('sal.common.deleteDraft'), danger: true })
  return [{ items: stateItems }, { items: dangerItems }]
})
function handleViewBarAction(cmd: string) {
  if (cmd === 'submit') void handleViewSubmit()
  else if (cmd === 'withdraw' && detail.value) {
    void confirmWithdrawWorkflow(detail.value.wfInstanceId, detail.value.billNo).then((ok) => {
      if (ok) void formRef.value?.reload()
    })
  } else if (cmd === 'delete') void handleDelete()
}
</script>

<template>
  <DocFormPage
    v-if="allowed"
    :title="t('sal.orderChange.title')"
    :mode="mode"
    :loading="loading"
    :bill-no="detail?.billNo || ''"
    :status="statusMeta"
    :dirty="dirty"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode === 'view'">
        <DocActionBar
          :primary="viewPrimaryAction"
          :more-groups="viewMoreGroups"
          :more-label="t('sal.common.more')"
          @action="handleViewBarAction"
        />
      </template>
      <template v-else>
        <el-button size="small" @click="handleCancelCreate">{{ t('sal.common.cancel') }}</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">{{ t('sal.common.save') }}</el-button>
      </template>
    </template>

    <OrderChangeForm
      ref="formRef"
      :change-id="changeId"
      :order-id="orderId"
      :readonly="mode === 'view'"
      @loaded="detail = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
  </DocFormPage>
</template>
