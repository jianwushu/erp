<script setup lang="ts">
/**
 * 库存调拨单专属页面（/inv/transfer/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 权限：新建需 inv:transfer:add，编辑需 inv:transfer:edit，查看需 inv:transfer:list。
 */
import { computed, inject, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage } from '@/erp-kit'
import TransferForm from '../form.vue'
import {
  auditTransfer,
  deleteTransfer,
  metaOf,
  receiveTransfer,
  TRANSFER_EXEC_OPTIONS,
  unauditTransfer,
  type InvTransferDoc,
} from '../../../api'

const LIST_PATH = '/inv/transfer'

const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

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
  const actionLabel = mode.value === 'create' ? '新增' : mode.value === 'view' ? '查看' : '编辑'
  ElMessage.warning(`当前角色无库存调拨单${actionLabel}权限`)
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
    await ElMessageBox.confirm(`确认审核过账库存调拨单「${doc.value.billNo}」？`, '审核确认', { type: 'warning' })
  } catch {
    return
  }
  actionBusy.value = true
  try {
    await auditTransfer(doc.value.id)
    ElMessage.success('审核过账成功')
    await formRef.value?.reload()
  } finally {
    actionBusy.value = false
  }
}

async function handleReceive() {
  if (!doc.value || actionBusy.value) return
  try {
    await ElMessageBox.confirm(`确认接收调入库存调拨单「${doc.value.billNo}」？`, '调入确认', { type: 'warning' })
  } catch {
    return
  }
  actionBusy.value = true
  try {
    await receiveTransfer(doc.value.id)
    ElMessage.success('调入确认成功')
    await formRef.value?.reload()
  } finally {
    actionBusy.value = false
  }
}

async function handleMoreCommand(cmd: string) {
  if (!doc.value || actionBusy.value) return
  if (cmd === 'unaudit') {
    try {
      await ElMessageBox.confirm(`确认反审核库存调拨单「${doc.value.billNo}」？`, '反审核确认', { type: 'warning' })
    } catch {
      return
    }
    actionBusy.value = true
    try {
      await unauditTransfer(doc.value.id)
      ElMessage.success('反审核成功')
      await formRef.value?.reload()
    } finally {
      actionBusy.value = false
    }
    return
  }
  if (cmd === 'delete') {
    try {
      await ElMessageBox.confirm(`确认删除草稿库存调拨单「${doc.value.billNo}」？`, '删除确认', { type: 'warning' })
    } catch {
      return
    }
    actionBusy.value = true
    try {
      await deleteTransfer(doc.value.id)
      ElMessage.success('删除成功')
      leaveToList()
    } finally {
      actionBusy.value = false
    }
  }
}

function handleBack() {
  router.push(LIST_PATH)
}

onBeforeRouteLeave(async () => {
  if (leavingAfterSave || mode.value === 'view') return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前库存调拨单有未保存的修改，确认离开？', '离开确认', {
      type: 'warning',
      confirmButtonText: '离开',
      cancelButtonText: '留在本页',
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
    title="库存调拨单"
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
        <el-button size="small" @click="handleBack">取消</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
      </template>
      <template v-else>
        <el-button v-if="canSwitchToEdit" size="small" @click="handleSwitchToEdit">编辑</el-button>
        <el-button v-if="canAudit" size="small" type="primary" :loading="actionBusy" @click="handleAudit">审核过账</el-button>
        <el-button v-if="canReceive" size="small" type="primary" :loading="actionBusy" @click="handleReceive">调入确认</el-button>
        <el-dropdown v-if="hasMoreActions" trigger="click" @command="handleMoreCommand">
          <el-button size="small" :icon="MoreFilled">更多</el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-if="canUnaudit" command="unaudit">反审核</el-dropdown-item>
              <el-dropdown-item v-if="canDelete" command="delete" divided>删除草稿</el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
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
