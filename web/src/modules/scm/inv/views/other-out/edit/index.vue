<script setup lang="ts">
/**
 * 其他出库单专属页面（/inv/other-out/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏未保存指示、主/次/更多三段式操作。
 * 权限：新建需 inv:other_out:add，编辑需 inv:other_out:edit，查看需 inv:other_out:list。
 */
import { computed, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { DocActionBar, DocFormPage, type DocActionItem, type DocActionMoreGroup } from '@/erp-kit'
import OtherOutForm from '../form.vue'
import { useTabActions } from '@/kernel'
import {
  auditOtherOutDoc,
  deleteOtherOutDoc,
  unauditOtherOutDoc,
  type InvOtherOutDoc,
} from '@/modules/scm/inv/api'

const LIST_PATH = '/inv/other-out'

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
const dirty = ref(false)
const doc = ref<InvOtherOutDoc | null>(null)
const formRef = ref<InstanceType<typeof OtherOutForm> | null>(null)
let leavingAfterSave = false

const canSwitchToEdit = computed(() => {
  const status = doc.value?.docStatus
  return mode.value === 'view' && (status === 'draft' || status === 'rejected') && hasPerm('inv:other_out:edit')
})
const canAuditInView = computed(() => {
  const status = doc.value?.docStatus
  return mode.value === 'view' && (status === 'draft' || status === 'pending') && hasPerm('inv:other_out:audit')
})
const canUnauditInView = computed(
  () => mode.value === 'view' && doc.value?.docStatus === 'approved' && hasPerm('inv:other_out:unaudit'),
)
const canDeleteInView = computed(
  () => mode.value === 'view' && doc.value?.docStatus === 'draft' && hasPerm('inv:other_out:remove'),
)
const hasMoreActions = computed(() => canUnauditInView.value || canDeleteInView.value)

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'inv:other_out:add' : mode.value === 'view' ? 'inv:other_out:list' : 'inv:other_out:edit'
  if (hasPerm(perm)) return true
  const actionLabel = mode.value === 'create' ? t('inv.common.create') : mode.value === 'view' ? t('inv.common.view') : t('inv.common.edit')
  ElMessage.warning(t('inv.otherOut.noPerm', { action: actionLabel }))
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

async function handleCancelEdit() {
  if (formRef.value?.isDirty()) {
    try {
      await ElMessageBox.confirm(t('inv.common.discardConfirmMsg'), t('inv.common.discardConfirmTitle'), {
        type: 'warning',
        confirmButtonText: t('inv.common.discardConfirmBtn'),
        cancelButtonText: t('inv.common.continueEditBtn'),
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

function handleSwitchToEdit() {
  if (!docId.value) return
  router.replace({ path: route.path, query: { id: docId.value } })
}

async function handleAudit() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('inv.otherOut.auditPostConfirmMsg', { billNo: doc.value.billNo }), t('inv.common.auditPostConfirmTitle'))
  await auditOtherOutDoc(doc.value.id)
  ElMessage.success(t('inv.common.auditedPosted'))
  await formRef.value?.reload()
}

async function handleMoreCommand(cmd: string) {
  if (!doc.value) return
  switch (cmd) {
    case 'unaudit':
      await ElMessageBox.confirm(t('inv.otherOut.unauditConfirmMsg', { billNo: doc.value.billNo }), t('inv.common.unauditConfirmTitle'), { type: 'warning' })
      await unauditOtherOutDoc(doc.value.id)
      ElMessage.success(t('inv.common.unaudited'))
      await formRef.value?.reload()
      break
    case 'delete':
      await ElMessageBox.confirm(t('inv.otherOut.deleteDraftConfirmMsg', { billNo: doc.value.billNo }), t('inv.common.deleteConfirmTitle'), { type: 'warning' })
      await deleteOtherOutDoc(doc.value.id)
      ElMessage.success(t('inv.common.deleted'))
      leaveToList()
      break
  }
}

function handleSaved(saved: InvOtherOutDoc) {
  leavingAfterSave = true
  dirty.value = false
  doc.value = saved
}

function handleBack() {
  leaveToList()
}

onBeforeRouteLeave(async () => {
  if (leavingAfterSave || mode.value === 'view') return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('inv.otherOut.leaveConfirmMsg'), t('inv.common.leaveConfirmTitle'), {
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
const viewPrimaryAction = computed<DocActionItem | null>(() =>
  canAuditInView.value ? { key: 'audit', label: t('inv.common.auditPost') } : null,
)
const viewMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const stateItems: DocActionItem[] = []
  if (canUnauditInView.value) stateItems.push({ key: 'unaudit', label: t('inv.common.unaudit') })
  const dangerItems: DocActionItem[] = []
  if (canDeleteInView.value) dangerItems.push({ key: 'delete', label: t('inv.common.deleteDraft'), danger: true })
  return [{ items: stateItems }, { items: dangerItems }]
})
function handleViewBarAction(cmd: string) {
  if (cmd === 'edit') handleSwitchToEdit()
  else if (cmd === 'audit') void handleAudit()
  else void handleMoreCommand(cmd)
}
</script>

<template>
  <DocFormPage
    v-if="allowed"
    :title="t('inv.otherOut.title')"
    :mode="mode"
    :loading="loading"
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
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

    <OtherOutForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="doc = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
  </DocFormPage>
</template>
