<script setup lang="ts">
/**
 * 销售价目变更专属新建/编辑/查看页（/sal/price-change/edit 新建，可选 ?priceListId=xxx 预填；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏源单胶囊、未保存指示、主/次/更多三段式操作。
 * 权限：新建需 sal:price_change:add，编辑需 sal:price_change:edit，查看需 sal:price_change:list。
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
import PriceChangeForm from '../form.vue'
import { useTabActions } from '@/kernel'
import {
  deletePriceChange,
  submitPriceChange,
  type SalPriceChange,
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const closeRouteTab = useTabActions()?.closeRouteTab ?? null

const changeId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const priceListId = computed(() => (typeof route.query.priceListId === 'string' ? route.query.priceListId : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!changeId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const detail = ref<SalPriceChange | null>(null)
const formRef = ref<InstanceType<typeof PriceChangeForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'sal:price_change:add'
      : mode.value === 'view'
        ? 'sal:price_change:list'
        : 'sal:price_change:edit'
  if (hasPerm(perm)) return true
  const actionLabel = mode.value === 'create' ? t('sal.common.permCreate') : mode.value === 'view' ? t('sal.common.permView') : t('sal.common.permEdit')
  ElMessage.warning(t('sal.priceChange.noPermMsg', { action: actionLabel }))
  return false
}

function ensurePerm() {
  if (!checkPerm()) {
    allowed.value = false
    router.replace('/sal/price-change')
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
  done: t('sal.priceChange.statusEffective'),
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
  if (!d?.priceListBillNo) return null
  return {
    label: t('sal.priceList.title'),
    billNo: d.priceListBillNo,
    onClick: () => {
      if (d.priceListId) {
        router.push({ path: '/sal/price-list/edit', query: { id: d.priceListId, mode: 'view' } })
      } else {
        router.push({ path: '/sal/price-list', query: { billNo: d.priceListBillNo } })
      }
    },
  }
})

const editable = computed(() => detail.value?.docStatus === 'draft' || detail.value?.docStatus === 'rejected')
const canSave = computed(() => {
  if (mode.value === 'create') return hasPerm('sal:price_change:add')
  if (mode.value === 'edit') return hasPerm('sal:price_change:edit') && (!detail.value || editable.value)
  return false
})

const canSubmit = computed(
  () =>
    mode.value !== 'view' &&
    hasPerm('sal:price_change:submit') &&
    (mode.value === 'create' || !detail.value || editable.value),
)

const canEditInView = computed(() => mode.value === 'view' && editable.value && hasPerm('sal:price_change:edit'))
const canSubmitInView = computed(() => mode.value === 'view' && editable.value && hasPerm('sal:price_change:submit'))
const canDeleteInView = computed(() => mode.value === 'view' && detail.value?.docStatus === 'draft' && hasPerm('sal:price_change:remove'))

function switchToEdit() {
  if (!changeId.value) return
  router.replace({ path: route.path, query: { id: changeId.value } })
}

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/price-change')
  } else {
    router.replace('/sal/price-change')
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
  if (changeId.value) {
    await formRef.value?.reload()
    void router.replace({ path: route.path, query: { id: changeId.value, mode: 'view' } })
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
    // 用户取消确认
  } finally {
    saving.value = false
  }
}

async function handleViewSubmit() {
  if (!detail.value) return
  await ElMessageBox.confirm(
    t('sal.priceChange.submitConfirm', { billNo: detail.value.billNo }),
    t('sal.common.confirmSubmitApprovalTitle'),
  )
  await submitPriceChange(detail.value.id)
  ElMessage.success(t('sal.common.submittedMsg'))
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!detail.value) return
  await ElMessageBox.confirm(t('sal.priceChange.deleteConfirm', { billNo: detail.value.billNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
  await deletePriceChange(detail.value.id)
  ElMessage.success(t('sal.common.deletedMsg'))
  leaveToList()
}

function handleSaved(saved: SalPriceChange) {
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
    await ElMessageBox.confirm(t('sal.priceChange.leaveConfirm'), t('sal.common.leaveTitle'), {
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
  if (cmd === 'edit') switchToEdit()
  else if (cmd === 'submit') void handleViewSubmit()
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
    :title="t('sal.priceChange.title')"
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
          :secondary="viewSecondaryAction"
          :primary="viewPrimaryAction"
          :more-groups="viewMoreGroups"
          :more-label="t('sal.common.more')"
          @action="handleViewBarAction"
        />
      </template>
      <template v-else>
        <el-button size="small" @click="handleCancelEdit">{{ t('sal.common.cancel') }}</el-button>
        <el-button v-if="canSave" size="small" :loading="saving" :type="canSubmit ? undefined : 'primary'" @click="handleSave">
          {{ t('sal.common.saveDraft') }}
        </el-button>
        <el-button v-if="canSubmit" size="small" type="primary" :loading="saving" @click="handleSubmit">
          {{ t('sal.common.submitApproval') }}
        </el-button>
      </template>
    </template>

    <PriceChangeForm
      ref="formRef"
      :order-id="changeId"
      :price-list-id="priceListId"
      :readonly="mode === 'view'"
      @loaded="detail = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
  </DocFormPage>
</template>
