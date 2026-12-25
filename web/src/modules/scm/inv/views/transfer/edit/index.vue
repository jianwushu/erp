<script setup lang="ts">
/**
 * 库存调拨单专属页面（/inv/transfer/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 权限：新建需 inv:transfer:add，编辑需 inv:transfer:edit，查看需 inv:transfer:list。
 */
import { computed, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { DocActionBar, DocFormPage, type DocActionItem, type DocActionMoreGroup } from '@/erp-kit'
import TransferForm from '../form.vue'
import { useTabActions } from '@/kernel'
import {
  auditTransfer,
  deleteTransfer,
  metaOf,
  receiveTransfer,
  TRANSFER_EXEC_OPTIONS,
  unauditTransfer,
  type InvTransferDoc,
} from '@/modules/scm/inv/api'

const LIST_PATH = '/inv/transfer'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const closeRouteTab = useTabActions()?.closeRouteTab ?? null

const docId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!docId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const actionBusy = ref(false)
const dirty = ref(false)
const doc = ref<InvTransferDoc | null>(null)
const formRef = ref<InstanceType<typeof TransferForm> | null>(null)
let leavingAfterSave = false

const execStatusMeta = computed(() => {
  const status = doc.value?.inStatus || doc.value?.execStatus
  if (!status) return null
  return metaOf(TRANSFER_EXEC_OPTIONS, status)
})

const canSwitchToEdit = computed(() => {
  const status = doc.value?.docStatus
  return (status === 'draft' || status === 'rejected') && hasPerm('inv:transfer:edit')
})

const canAudit = computed(() => {
  const status = doc.value?.docStatus
  return mode.value === 'view' && (status === 'draft' || status === 'pending') && hasPerm('inv:transfer:audit')
})

const canReceive = computed(() => {
  const d = doc.value
  const exec = d?.inStatus || d?.execStatus
  return (
    mode.value === 'view' &&
    d?.transferMode === 'two_step' &&
    d?.docStatus === 'approved' &&
    exec !== 'received' &&
    exec !== 'done' &&
    hasPerm('inv:transfer:receive')
  )
})

const canUnaudit = computed(() => mode.value === 'view' && doc.value?.docStatus === 'approved' && hasPerm('inv:transfer:unaudit'))
const canDelete = computed(() => mode.value === 'view' && doc.value?.docStatus === 'draft' && hasPerm('inv:transfer:remove'))
const hasMoreActions = computed(() => canUnaudit.value || canDelete.value)

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'inv:transfer:add' : mode.value === 'view' ? 'inv:transfer:list' : 'inv:transfer:edit'
  if (hasPerm(perm)) return true
  const actionLabel = mode.value === 'create' ? t('inv.common.create') : mode.value === 'view' ? t('inv.common.view') : t('inv.common.edit')
  ElMessage.warning(t('inv.transfer.noPerm', { action: actionLabel }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace(LIST_PATH)
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, LIST_PATH)
  } else {
    router.replace(LIST_PATH)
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

function handleSwitchToEdit() {
  if (!docId.value) return
  router.replace({ path: route.path, query: { id: docId.value } })
}

async function handleAudit() {
  if (!doc.value || actionBusy.value) return
  try {
    await ElMessageBox.confirm(t('inv.transfer.auditPostConfirmMsg', { billNo: doc.value.billNo }), t('inv.common.auditConfirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  actionBusy.value = true
  try {
    await auditTransfer(doc.value.id)
    ElMessage.success(t('inv.common.auditPostSuccess'))
    await formRef.value?.reload()
  } finally {
    actionBusy.value = false
  }
}

async function handleReceive() {
  if (!doc.value || actionBusy.value) return
  try {
    await ElMessageBox.confirm(t('inv.transfer.receiveEditConfirmMsg', { billNo: doc.value.billNo }), t('inv.transfer.receiveConfirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  actionBusy.value = true
  try {
    await receiveTransfer(doc.value.id)
    ElMessage.success(t('inv.transfer.receiveSuccess'))
    await formRef.value?.reload()
  } finally {
    actionBusy.value = false
  }
}

async function handleMoreCommand(cmd: string) {
  if (!doc.value || actionBusy.value) return
  if (cmd === 'unaudit') {
    try {
      await ElMessageBox.confirm(t('inv.transfer.unauditEditConfirmMsg', { billNo: doc.value.billNo }), t('inv.common.unauditConfirmTitle'), { type: 'warning' })
    } catch {
      return
    }
    actionBusy.value = true
    try {
      await unauditTransfer(doc.value.id)
      ElMessage.success(t('inv.common.unauditSuccess'))
      await formRef.value?.reload()
    } finally {
      actionBusy.value = false
    }
    return
  }
  if (cmd === 'delete') {
    try {
      await ElMessageBox.confirm(t('inv.transfer.deleteDraftConfirmMsg', { billNo: doc.value.billNo }), t('inv.common.deleteConfirmTitle'), { type: 'warning' })
    } catch {
      return
    }
    actionBusy.value = true
    try {
      await deleteTransfer(doc.value.id)
      ElMessage.success(t('inv.common.deleteSuccess'))
      leaveToList()
    } finally {
      actionBusy.value = false
    }
  }
}

function handleBack() {
  router.push(LIST_PATH)
}

async function handleCancelEdit() {
  if (formRef.value?.isDirty()) {
    try {
      await ElMessageBox.confirm(t('inv.transfer.leaveConfirmMsg'), t('inv.common.leaveConfirmTitle'), {
        type: 'warning',
        confirmButtonText: t('inv.common.leaveConfirmBtn'),
        cancelButtonText: t('inv.common.stayHereBtn'),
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

onBeforeRouteLeave(async () => {
  if (leavingAfterSave || mode.value === 'view') return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('inv.transfer.leaveConfirmMsg'), t('inv.common.leaveConfirmTitle'), {
      type: 'warning',
      confirmButtonText: t('inv.common.leaveConfirmBtn'),
      cancelButtonText: t('inv.common.stayHereBtn'),
    })
    return true
  } catch {
    return false
  }
})
const viewSecondaryAction = computed<DocActionItem | null>(() =>
  canSwitchToEdit.value ? { key: 'edit', label: t('inv.common.edit') } : null,
)
const viewPrimaryAction = computed<DocActionItem | null>(() => {
  if (canAudit.value) return { key: 'audit', label: t('inv.common.auditPost'), loading: actionBusy.value }
  if (canReceive.value) return { key: 'receive', label: t('inv.transfer.receiveAction'), loading: actionBusy.value }
  return null
})
const viewMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const stateItems: DocActionItem[] = []
  if (canUnaudit.value) stateItems.push({ key: 'unaudit', label: t('inv.common.unaudit') })
  const dangerItems: DocActionItem[] = []
  if (canDelete.value) dangerItems.push({ key: 'delete', label: t('inv.common.deleteDraft'), danger: true })
  return [{ items: stateItems }, { items: dangerItems }]
})
function handleViewBarAction(cmd: string) {
  if (cmd === 'edit') handleSwitchToEdit()
  else if (cmd === 'audit') void handleAudit()
  else if (cmd === 'receive') void handleReceive()
  else void handleMoreCommand(cmd)
}
</script>

<template>
  <DocFormPage
    v-if="allowed"
    :title="t('inv.transfer.title')"
    :mode="mode"
    :loading="loading"
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
    :sub-status="execStatusMeta"
    :dirty="dirty"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button size="small" @click="handleCancelEdit">{{ t('inv.common.cancel') }}</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">{{ t('inv.common.save') }}</el-button>
      </template>
      <template v-else>
        <DocActionBar
          :secondary="viewSecondaryAction"
          :primary="viewPrimaryAction"
          :more-groups="viewMoreGroups"
          :more-label="t('inv.common.more')"
          @action="handleViewBarAction"
        />
      </template>
    </template>
    <TransferForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />
  </DocFormPage>
</template>
