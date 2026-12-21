<script setup lang="ts">
/**
 * 生产退料单专属新建/编辑/查看页：
 * - /mfg/return/edit           → 新建（mfg:return:add）
 * - /mfg/return/edit?id=xxx    → 编辑（mfg:return:edit）
 * - /mfg/return/edit?id=xxx&mode=view → 查看（mfg:return:list）
 */
import { computed, inject, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, type DocFormPageBadge } from '@/erp-kit'
import ReturnForm from '../form.vue'
import {
  auditMfgReturn,
  deleteMfgReturn,
  metaOf,
  RETURN_TYPE_OPTIONS,
  unauditMfgReturn,
  type MfgReturnView,
} from '../../../api'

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
const currentDoc = ref<MfgReturnView | null>(null)
const formRef = ref<InstanceType<typeof ReturnForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'mfg:return:add' : mode.value === 'edit' ? 'mfg:return:edit' : 'mfg:return:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? '新增' : mode.value === 'edit' ? '编辑' : '查看'
  ElMessage.warning(`当前角色无生产退料单${label}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/mfg/return')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const docBadges = computed<DocFormPageBadge[]>(() => {
  if (!currentDoc.value) return []
  const m = metaOf(RETURN_TYPE_OPTIONS, currentDoc.value.returnType || 'surplus')
  return [{ label: m.label, type: m.tagType || 'info' }]
})

const canEdit = computed(
  () => !!currentDoc.value && (currentDoc.value.docStatus === 'draft' || currentDoc.value.docStatus === 'rejected'),
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/mfg/return')
  } else {
    router.replace('/mfg/return')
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
  if (!currentDoc.value) return
  await ElMessageBox.confirm(
    `确认审核生产退料单「${currentDoc.value.billNo}」？审核将立即增加退入仓库存并冲减工单材料成本。`,
    '审核过账确认',
  )
  await auditMfgReturn(currentDoc.value.id)
  ElMessage.success('退料过账成功，已冲减工单材料成本')
  await formRef.value?.reload()
}

async function handleUnaudit() {
  if (!currentDoc.value) return
  await ElMessageBox.confirm(
    `确认反审核生产退料单「${currentDoc.value.billNo}」？将自动红字冲销库存流水与成本冲减。`,
    '反审核确认',
    { type: 'warning' },
  )
  await unauditMfgReturn(currentDoc.value.id)
  ElMessage.success('已反审核冲销')
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!currentDoc.value) return
  await ElMessageBox.confirm(`确认删除生产退料单草稿「${currentDoc.value.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteMfgReturn(currentDoc.value.id)
  ElMessage.success('已删除')
  leaveToList()
}

function handleBack() {
  router.push('/mfg/return')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前生产退料单有未保存的修改，确认离开？', '离开确认', {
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
    title="生产退料单"
    :mode="mode"
    :loading="loading"
    :bill-no="currentDoc?.billNo || ''"
    :doc-status="currentDoc?.docStatus || ''"
    :badges="docBadges"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        <el-button size="small" @click="handleBack">返回</el-button>
      </template>
      <template v-else>
        <el-button
          v-if="canEdit && hasPerm('mfg:return:edit')"
          size="small"
          type="primary"
          plain
          @click="handleSwitchToEdit"
        >
          编辑
        </el-button>
        <el-button
          v-if="currentDoc?.docStatus === 'draft' && hasPerm('mfg:return:audit')"
          size="small"
          type="success"
          @click="handleAudit"
        >
          审核过账
        </el-button>
        <el-button
          v-if="currentDoc?.docStatus === 'approved' && currentDoc.canUnaudit !== false && hasPerm('mfg:return:unaudit')"
          size="small"
          type="warning"
          plain
          @click="handleUnaudit"
        >
          反审核
        </el-button>
        <el-button
          v-if="currentDoc?.docStatus === 'draft' && hasPerm('mfg:return:remove')"
          size="small"
          type="danger"
          plain
          @click="handleDelete"
        >
          删除
        </el-button>
        <el-button size="small" @click="handleBack">返回</el-button>
      </template>
    </template>

    <ReturnForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(doc) => (currentDoc = doc)"
      @loading="(v) => (loading = v)"
    />
  </DocFormPage>
</template>
