<script setup lang="ts">
/**
 * 库存调拨单专属页面（/inv/transfer/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 权限：新建需 inv:transfer:add，编辑需 inv:transfer:edit，查看需 inv:transfer:list。
 */
import { computed, inject, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage } from '@/erp-kit'
import TransferForm from '../form.vue'
import { metaOf, TRANSFER_EXEC_OPTIONS, type InvTransferDoc } from '../../../api'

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
    :exec-label="execStatusMeta?.label || ''"
    :exec-tag-type="execStatusMeta?.tagType || 'info'"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        <el-button size="small" @click="handleBack">返回</el-button>
      </template>
      <template v-else>
        <el-button v-if="canSwitchToEdit" size="small" type="primary" @click="handleSwitchToEdit">编辑</el-button>
        <el-button size="small" @click="handleBack">返回</el-button>
      </template>
    </template>
    <TransferForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
    />
  </DocFormPage>
</template>
