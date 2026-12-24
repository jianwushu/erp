<script setup lang="ts">
/**
 * 其他出库单专属页面（/inv/other-out/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏未保存指示、主/次/更多三段式操作。
 * 权限：新建需 inv:other_out:add，编辑需 inv:other_out:edit，查看需 inv:other_out:list。
 */
import { computed, inject, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage } from '@/erp-kit'
import OtherOutForm from '../form.vue'
import {
  auditOtherOutDoc,
  deleteOtherOutDoc,
  unauditOtherOutDoc,
  type InvOtherOutDoc,
} from '../../../api'

const LIST_PATH = '/inv/other-out'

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
  const actionLabel = mode.value === 'create' ? '新增' : mode.value === 'view' ? '查看' : '编辑'
  ElMessage.warning(`当前角色无其他出库单${actionLabel}权限`)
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
      await ElMessageBox.confirm('当前有未保存的修改，确定放弃并退出编辑吗？', '放弃修改', {
        type: 'warning',
        confirmButtonText: '放弃修改',
        cancelButtonText: '继续编辑',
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
  await ElMessageBox.confirm(`确认审核过账其他出库单「${doc.value.billNo}」？审核后将立即扣减库存并计算成本。`, '审核过账确认')
  await auditOtherOutDoc(doc.value.id)
  ElMessage.success('已审核过账')
  await formRef.value?.reload()
}

async function handleMoreCommand(cmd: string) {
  if (!doc.value) return
  switch (cmd) {
    case 'unaudit':
      await ElMessageBox.confirm(`确认反审核其他出库单「${doc.value.billNo}」？`, '反审核确认', { type: 'warning' })
      await unauditOtherOutDoc(doc.value.id)
      ElMessage.success('已反审核')
      await formRef.value?.reload()
      break
    case 'delete':
      await ElMessageBox.confirm(`确认删除草稿其他出库单「${doc.value.billNo}」？`, '删除确认', { type: 'warning' })
      await deleteOtherOutDoc(doc.value.id)
      ElMessage.success('已删除')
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
    await ElMessageBox.confirm('当前其他出库单有未保存的修改，确认离开？', '离开确认', {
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
    title="其他出库单"
    :mode="mode"
    :loading="loading"
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
    :dirty="dirty"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button size="small" @click="handleCancelEdit">取消</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
      </template>
      <template v-else>
        <el-button v-if="canSwitchToEdit" size="small" @click="handleSwitchToEdit">编辑</el-button>
        <el-button v-if="canAuditInView" size="small" type="primary" @click="handleAudit">审核过账</el-button>
        <el-dropdown v-if="hasMoreActions" trigger="click" @command="handleMoreCommand">
          <el-button size="small">
            更多<el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-if="canUnauditInView" command="unaudit">反审核</el-dropdown-item>
              <el-dropdown-item v-if="canDeleteInView" command="delete" divided class="!text-red-600">
                删除草稿
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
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
