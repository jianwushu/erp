<script setup lang="ts">
/**
 * 生产领料单专属新建/编辑/查看页：
 * - /mfg/pick/edit           → 新建（mfg:pick:add）
 * - /mfg/pick/edit?id=xxx    → 编辑（mfg:pick:edit）
 * - /mfg/pick/edit?id=xxx&mode=view → 查看（mfg:pick:list）
 */
import { computed, inject, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage } from '@/erp-kit'
import PickForm from '../form.vue'
import {
  auditMfgPick,
  deleteMfgPick,
  metaOf,
  PICK_TYPE_OPTIONS,
  pushReceiptFromPick,
  pushReturnFromPick,
  unauditMfgPick,
  type MfgPickView,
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
const currentDoc = ref<MfgPickView | null>(null)
const formRef = ref<InstanceType<typeof PickForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'mfg:pick:add' : mode.value === 'edit' ? 'mfg:pick:edit' : 'mfg:pick:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? '新增' : mode.value === 'edit' ? '编辑' : '查看'
  ElMessage.warning(`当前角色无生产领料单${label}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/mfg/pick')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const execMeta = computed(() => {
  if (!currentDoc.value) return { label: '', tagType: 'info' as const }
  if (currentDoc.value.isOverPick) return { label: '超领', tagType: 'danger' as const }
  const m = metaOf(PICK_TYPE_OPTIONS, currentDoc.value.pickType)
  return { label: m.label, tagType: m.tagType || ('info' as const) }
})

const canEdit = computed(
  () => !!currentDoc.value && (currentDoc.value.docStatus === 'draft' || currentDoc.value.docStatus === 'rejected'),
)
const canPushReturn = computed(
  () => !!currentDoc.value && currentDoc.value.docStatus === 'approved' && Number(currentDoc.value.remainReturnQty || 0) > 0,
)
const canPushReceipt = computed(
  () => !!currentDoc.value && currentDoc.value.docStatus === 'approved' && Number(currentDoc.value.remainReceiptQty || 0) > 0,
)
const canUnaudit = computed(
  () => !!currentDoc.value && currentDoc.value.docStatus === 'approved' && currentDoc.value.canUnaudit !== false,
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/mfg/pick')
  } else {
    router.replace('/mfg/pick')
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
    `确认审核生产领料单「${currentDoc.value.billNo}」？审核将立即按发料仓扣减库存、核销工单预扣并累加材料成本。`,
    '审核过账确认',
  )
  await auditMfgPick(currentDoc.value.id)
  ElMessage.success('领料过账成功，已核销预扣并累加材料成本')
  await formRef.value?.reload()
}

async function handleUnaudit() {
  if (!currentDoc.value) return
  await ElMessageBox.confirm(
    `确认反审核生产领料单「${currentDoc.value.billNo}」？将自动红字冲销库存流水与材料成本。`,
    '反审核确认',
    { type: 'warning' },
  )
  await unauditMfgPick(currentDoc.value.id)
  ElMessage.success('已反审核冲销')
  await formRef.value?.reload()
}

async function handlePushReturn() {
  if (!currentDoc.value) return
  const res = await pushReturnFromPick(currentDoc.value.id)
  ElMessage.success(`已生成生产退料单草稿：${res.billNo}`)
  await formRef.value?.reload()
  router.push({ path: '/mfg/return/edit', query: { id: res.id } })
}

async function handlePushReceipt() {
  if (!currentDoc.value) return
  const res = await pushReceiptFromPick(currentDoc.value.id)
  ElMessage.success(`已生成完工入库单草稿：${res.billNo}`)
  await formRef.value?.reload()
  router.push({ path: '/mfg/receipt/edit', query: { id: res.id } })
}

async function handleDelete() {
  if (!currentDoc.value) return
  await ElMessageBox.confirm(`确认删除生产领料单草稿「${currentDoc.value.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteMfgPick(currentDoc.value.id)
  ElMessage.success('已删除')
  leaveToList()
}

function handleBack() {
  router.push('/mfg/pick')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前生产领料单有未保存的修改，确认离开？', '离开确认', {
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
    title="生产领料单"
    :mode="mode"
    :loading="loading"
    :bill-no="currentDoc?.billNo || ''"
    :doc-status="currentDoc?.docStatus || ''"
    :exec-label="execMeta.label"
    :exec-tag-type="execMeta.tagType"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        <el-button size="small" @click="handleBack">返回</el-button>
      </template>
      <template v-else>
        <el-button
          v-if="canEdit && hasPerm('mfg:pick:edit')"
          size="small"
          type="primary"
          plain
          @click="handleSwitchToEdit"
        >
          编辑
        </el-button>
        <el-button
          v-if="currentDoc?.docStatus === 'draft' && hasPerm('mfg:pick:audit')"
          size="small"
          type="success"
          @click="handleAudit"
        >
          审核过账
        </el-button>
        <el-button
          v-if="canPushReturn && hasPerm('mfg:return:add')"
          size="small"
          type="warning"
          plain
          @click="handlePushReturn"
        >
          下推退料
        </el-button>
        <el-button
          v-if="canPushReceipt && hasPerm('mfg:receipt:add')"
          size="small"
          type="primary"
          @click="handlePushReceipt"
        >
          下推入库
        </el-button>
        <el-button
          v-if="canUnaudit && hasPerm('mfg:pick:unaudit')"
          size="small"
          type="warning"
          plain
          @click="handleUnaudit"
        >
          反审核
        </el-button>
        <el-button
          v-if="currentDoc?.docStatus === 'draft' && hasPerm('mfg:pick:remove')"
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

    <PickForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(doc) => (currentDoc = doc)"
      @loading="(v) => (loading = v)"
    />
  </DocFormPage>
</template>
