<script setup lang="ts">
/**
 * 销售价目表专属新建/编辑/查看页（/sal/price-list/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏未保存指示、主/次/更多三段式操作。
 * 权限：新建需 sal:price_list:add，编辑需 sal:price_list:edit，查看需 sal:price_list:list。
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
  type DocFormPageStatusType,
} from '@/erp-kit'
import PriceListForm from '../form.vue'
import {
  closePriceList,
  deletePriceList,
  submitPriceList,
  type SalPriceList,
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const priceListId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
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

const canEditInView = computed(() => mode.value === 'view' && detail.value?.docStatus === 'draft' && hasPerm('sal:price_list:edit'))
const canSubmitInView = computed(() => mode.value === 'view' && editable.value && hasPerm('sal:price_list:submit'))
const canChangeInView = computed(
  () =>
    mode.value === 'view' &&
    detail.value?.docStatus === 'approved' &&
    !detail.value?.closed &&
    hasPerm('sal:price_change:add'),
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
        <el-button v-if="canEditInView" size="small" @click="switchToEdit">{{ t('sal.common.edit') }}</el-button>
        <el-button v-if="canSubmitInView" size="small" type="primary" @click="handleViewSubmit">{{ t('sal.common.submitApproval') }}</el-button>
        <el-button v-else-if="canChangeInView" size="small" type="primary" @click="goPriceChange">{{ t('sal.priceList.actionChange') }}</el-button>
        <el-dropdown v-if="hasMoreActions" trigger="click" @command="handleMoreCommand">
          <el-button size="small">
            {{ t('sal.common.more') }}<el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-if="canCloseInView" command="close">{{ t('sal.priceList.actionCloseEffective') }}</el-dropdown-item>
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

    <PriceListForm
      ref="formRef"
      :order-id="priceListId"
      :readonly="mode === 'view'"
      @loaded="detail = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
  </DocFormPage>
</template>
