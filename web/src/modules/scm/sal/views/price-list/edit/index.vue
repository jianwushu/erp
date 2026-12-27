<script setup lang="ts">
/**
 * 销售价目表专属新建/编辑/查看页（/sal/price-list/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏未保存指示、主/次/更多三段式操作。
 * 权限：新建需 sal:price_list:add，编辑需 sal:price_list:edit，查看需 sal:price_list:list。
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
  type DocFormPageStatusType,
} from '@/erp-kit'
import PriceListForm from '../form.vue'
import { useTabActions } from '@/kernel'
import {
  closePriceList,
  deletePriceList,
  submitPriceList,
  type SalPriceList,
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const closeRouteTab = useTabActions()?.closeRouteTab ?? null

const priceListId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const replaceFromId = computed(() => (typeof route.query.replaceFromId === 'string' ? route.query.replaceFromId : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!priceListId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const detail = ref<SalPriceList | null>(null)
const formRef = ref<InstanceType<typeof PriceListForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'sal:price_list:add'
      : mode.value === 'view'
        ? 'sal:price_list:list'
        : 'sal:price_list:edit'
  if (hasPerm(perm)) return true
  const actionLabel = mode.value === 'create' ? t('sal.common.permCreate') : mode.value === 'view' ? t('sal.common.permView') : t('sal.common.permEdit')
  ElMessage.warning(t('sal.priceList.noPermMsg', { action: actionLabel }))
  return false
}

function ensurePerm() {
  if (!checkPerm()) {
    allowed.value = false
    router.replace('/sal/price-list')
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
  approved: t('sal.priceList.statusEffective'),
  closed: t('sal.priceList.statusClosed'),
}))

const statusMeta = computed(() => {
  const d = detail.value
  if (!d) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const key = d.status || (d.closed ? 'closed' : d.docStatus)
  const m = unifiedStatusMeta(key, d.statusLabel, d.statusTag)
  if (!d.statusLabel && STATUS_LABEL_OVERRIDES.value[key]) {
    return { label: STATUS_LABEL_OVERRIDES.value[key], tagType: m.tagType }
  }
  return { label: m.label, tagType: m.tagType }
})

const editable = computed(() => detail.value?.docStatus === 'draft' || detail.value?.docStatus === 'rejected')
const canSave = computed(() => {
  if (mode.value === 'create') return hasPerm('sal:price_list:add')
  if (mode.value === 'edit') return hasPerm('sal:price_list:edit') && (!detail.value || editable.value)
  return false
})
const canSubmitInEdit = computed(
  () => mode.value !== 'view' && hasPerm('sal:price_list:submit') && (mode.value === 'create' || !detail.value || editable.value),
)

const canEditInView = computed(() => mode.value === 'view' && editable.value && hasPerm('sal:price_list:edit'))
const canSubmitInView = computed(() => mode.value === 'view' && editable.value && hasPerm('sal:price_list:submit'))
const canChangeInView = computed(
  () =>
    mode.value === 'view' &&
    detail.value?.docStatus === 'approved' &&
    !detail.value?.closed &&
    hasPerm('sal:price_change:add'),
)
const canReplaceInView = computed(
  () => mode.value === 'view' && detail.value?.docStatus === 'approved' && hasPerm('sal:price_list:add'),
)
const canCloseInView = computed(
  () =>
    mode.value === 'view' &&
    detail.value?.docStatus === 'approved' &&
    !detail.value?.closed &&
    hasPerm('sal:price_list:close'),
)
const canDeleteInView = computed(() => mode.value === 'view' && detail.value?.docStatus === 'draft' && hasPerm('sal:price_list:remove'))
const hasMoreActions = computed(() => canCloseInView.value || canDeleteInView.value)

function switchToEdit() {
  if (!priceListId.value) return
  router.replace({ path: route.path, query: { id: priceListId.value } })
}

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/price-list')
  } else {
    router.replace('/sal/price-list')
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
  if (priceListId.value) {
    await formRef.value?.reload()
    void router.replace({ path: route.path, query: { id: priceListId.value, mode: 'view' } })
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
  await ElMessageBox.confirm(t('sal.priceList.submitConfirm', { billNo: detail.value.billNo }), t('sal.common.confirmSubmitTitle'))
  const res = await submitPriceList(detail.value.id)
  ElMessage.success(res.docStatus === 'pending' ? t('sal.common.submittedWaitMsg') : t('sal.common.effectiveDirectMsg'))
  await formRef.value?.reload()
}

function goPriceChange() {
  if (!detail.value) return
  router.push({ path: '/sal/price-change/edit', query: { priceListId: detail.value.id } })
}

function goReplace() {
  if (!detail.value) return
  router.push({ path: '/sal/price-list/edit', query: { replaceFromId: detail.value.id } })
}

async function handleMoreCommand(cmd: string) {
  if (!detail.value) return
  switch (cmd) {
    case 'close': {
      const { value: reason } = await ElMessageBox.prompt(t('sal.priceList.closeEditPromptMsg', { billNo: detail.value.billNo }), t('sal.priceList.closeEditPromptTitle'))
      await closePriceList(detail.value.id, reason || '')
      ElMessage.success(t('sal.priceList.closedMsg'))
      await formRef.value?.reload()
      break
    }
    case 'delete':
      await ElMessageBox.confirm(t('sal.priceList.deleteEditConfirm', { billNo: detail.value.billNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
      await deletePriceList(detail.value.id)
      ElMessage.success(t('sal.common.deletedMsg'))
      leaveToList()
      break
  }
}

function handleSaved(saved: SalPriceList) {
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
    await ElMessageBox.confirm(t('sal.priceList.leaveConfirm'), t('sal.common.leaveTitle'), {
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
  if (canSubmitInView.value) return { key: 'submit', label: t('sal.common.submitApproval') }
  if (canChangeInView.value) return { key: 'change', label: t('sal.priceList.actionChange') }
  return null
})
const viewMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const stateItems: DocActionItem[] = []
  if (detail.value?.docStatus === 'pending' && detail.value?.wfInstanceId && hasPerm('workflow:instance:withdraw')) {
    stateItems.push({ key: 'withdraw', label: '撤回审批' })
  }
  if (canReplaceInView.value) stateItems.push({ key: 'replace', label: t('sal.priceList.actionReplace') })
  if (canCloseInView.value) stateItems.push({ key: 'close', label: t('sal.priceList.actionCloseEffective') })
  const dangerItems: DocActionItem[] = []
  if (canDeleteInView.value) dangerItems.push({ key: 'delete', label: t('sal.common.deleteDraft'), danger: true })
  return [{ items: stateItems }, { items: dangerItems }]
})
function handleViewBarAction(cmd: string) {
  if (cmd === 'edit') switchToEdit()
  else if (cmd === 'submit') void handleViewSubmit()
  else if (cmd === 'change') goPriceChange()
  else if (cmd === 'replace') goReplace()
  else if (cmd === 'withdraw' && detail.value) {
    void confirmWithdrawWorkflow(detail.value.wfInstanceId, detail.value.billNo).then((ok) => {
      if (ok) void formRef.value?.reload()
    })
  } else void handleMoreCommand(cmd)
}
</script>

<template>
  <DocFormPage
    v-if="allowed"
    :title="t('sal.priceList.title')"
    :mode="mode"
    :loading="loading"
    :bill-no="detail?.billNo || ''"
    :status="statusMeta"
    :closed="Boolean(detail?.closed)"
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
        <el-button v-if="canSave" size="small" :loading="saving" @click="handleSave">{{ t('sal.common.saveDraft') }}</el-button>
        <el-button v-if="canSubmitInEdit" size="small" type="primary" :loading="saving" @click="handleSubmit">
          {{ t('sal.common.submitApproval') }}
        </el-button>
      </template>
    </template>

    <PriceListForm
      ref="formRef"
      :order-id="priceListId"
      :replace-from-id="replaceFromId"
      :readonly="mode === 'view'"
      @loaded="detail = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
  </DocFormPage>
</template>
