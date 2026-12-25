<script setup lang="ts">
/**
 * 生产订单变更单专属新建/查看页：
 * - /mfg/order-change/edit                     → 新建（mfg:order_change:add，支持 ?moId= / ?orderId= 预填）
 * - /mfg/order-change/edit?id=xxx(&mode=view)  → 查看（mfg:order_change:list，有 id 一律按 view）
 * 风格 A+：顶栏源单胶囊、未保存指示、主/次/更多三段式操作。
 */
import { computed, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { DocActionBar, DocFormPage, type DocActionItem, type DocActionMoreGroup, type DocFormPageSourceRef } from '@/erp-kit'
import OrderChangeForm from '../form.vue'
import { auditMfgOrderChange, deleteMfgOrderChange, type MfgOrderChange } from '@/modules/scm/mfg/api'
import { useTabActions } from '@/kernel'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const closeRouteTab = useTabActions()?.closeRouteTab ?? null

const docId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const prefillMoId = computed(() => {
  if (typeof route.query.moId === 'string' && route.query.moId) return route.query.moId
  if (typeof route.query.orderId === 'string' && route.query.orderId) return route.query.orderId
  return ''
})
const mode = computed<'create' | 'view'>(() => (docId.value ? 'view' : 'create'))

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const currentDetail = ref<MfgOrderChange | null>(null)
const formRef = ref<InstanceType<typeof OrderChangeForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'mfg:order_change:add' : 'mfg:order_change:list'
  if (hasPerm(perm)) return true
  const action =
    mode.value === 'create'
      ? t('mfg.common.messages.permAction.create')
      : t('mfg.common.messages.permAction.view')
  ElMessage.warning(t('mfg.common.messages.noPerm', { doc: t('mfg.orderChange.title'), action }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/mfg/order-change')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const d = currentDetail.value
  if (!d?.orderBillNo) return null
  return {
    label: t('mfg.common.fields.order'),
    billNo: d.orderBillNo,
    onClick: () => {
      if (d.orderId) {
        router.push({ path: '/mfg/order/edit', query: { id: d.orderId, mode: 'view' } })
      } else {
        router.push({ path: '/mfg/order', query: { billNo: d.orderBillNo } })
      }
    },
  }
})

const canAuditInView = computed(
  () => mode.value === 'view' && currentDetail.value?.docStatus === 'draft' && hasPerm('mfg:order_change:audit'),
)
const canDeleteInView = computed(
  () => mode.value === 'view' && currentDetail.value?.docStatus === 'draft' && hasPerm('mfg:order_change:remove'),
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/mfg/order-change')
  } else {
    router.replace('/mfg/order-change')
  }
}

async function handleCancelCreate() {
  if (formRef.value?.isDirty()) {
    try {
      await ElMessageBox.confirm(t('mfg.common.confirm.discardReturnMsg'), t('mfg.common.confirm.discardTitle'), {
        type: 'warning',
        confirmButtonText: t('mfg.common.confirm.discardConfirmBtn'),
        cancelButtonText: t('mfg.common.confirm.continueEditBtn'),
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

async function handleAudit() {
  if (!currentDetail.value) return
  await ElMessageBox.confirm(
    t('mfg.orderChange.confirm.audit', {
      billNo: currentDetail.value.billNo,
      orderBillNo: currentDetail.value.orderBillNo,
    }),
    t('mfg.common.confirm.auditTitle'),
    { type: 'warning' },
  )
  await auditMfgOrderChange(currentDetail.value.id)
  ElMessage.success(t('mfg.orderChange.messages.audited'))
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!currentDetail.value) return
  await ElMessageBox.confirm(
    t('mfg.orderChange.confirm.delete', { billNo: currentDetail.value.billNo }),
    t('mfg.common.confirm.deleteTitle'),
    { type: 'warning' },
  )
  await deleteMfgOrderChange(currentDetail.value.id)
  ElMessage.success(t('mfg.common.messages.deleted'))
  leaveToList()
}

function handleSaved(saved: MfgOrderChange | null) {
  leavingAfterSave = true
  dirty.value = false
  if (saved) currentDetail.value = saved
}

function handleBack() {
  leaveToList()
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('mfg.orderChange.confirm.leave'), t('mfg.common.confirm.leaveTitle'), {
      type: 'warning',
      confirmButtonText: t('mfg.common.confirm.leaveBtn'),
      cancelButtonText: t('mfg.common.confirm.stayBtn'),
    })
    return true
  } catch {
    return false
  }
})
const viewPrimaryAction = computed<DocActionItem | null>(() =>
  canAuditInView.value ? { key: 'audit', label: t('mfg.common.actions.directAudit') } : null,
)
const viewMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const dangerItems: DocActionItem[] = []
  if (canDeleteInView.value) dangerItems.push({ key: 'delete', label: t('mfg.common.actions.deleteDraft'), danger: true })
  return [{ items: dangerItems }]
})
function handleViewBarAction(cmd: string) {
  if (cmd === 'audit') void handleAudit()
  else if (cmd === 'delete') void handleDelete()
}
</script>

<template>
  <DocFormPage
    v-if="allowed"
    :title="mode === 'create' ? t('mfg.orderChange.createTitle') : t('mfg.orderChange.title')"
    :mode="mode"
    :loading="loading"
    :bill-no="currentDetail?.billNo || ''"
    :doc-status="currentDetail?.docStatus || ''"
    :change-label="currentDetail ? t('mfg.orderChange.changeSeqBadge', { seq: currentDetail.changeSeq }) : ''"
    change-tag-type="warning"
    :dirty="dirty"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode === 'create'">
        <el-button size="small" @click="handleCancelCreate">{{ t('mfg.common.actions.cancel') }}</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">{{ t('mfg.common.actions.save') }}</el-button>
      </template>
      <template v-else>
        <DocActionBar
          :primary="viewPrimaryAction"
          :more-groups="viewMoreGroups"
          :more-label="t('mfg.common.actions.more')"
          @action="handleViewBarAction"
        />
      </template>
    </template>

    <OrderChangeForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      :prefill-mo-id="prefillMoId"
      @loaded="currentDetail = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
  </DocFormPage>
</template>
