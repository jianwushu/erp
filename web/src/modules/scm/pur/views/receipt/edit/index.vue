<script setup lang="ts">
/**
 * 采购入库单专属页面（/pur/receipt/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 权限：新建需 pur:receipt:add，编辑需 pur:receipt:edit，查看需 pur:receipt:list。
 */
import { computed, inject, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, type DocFormPageBadge } from '@/erp-kit'
import ReceiptForm from '../form.vue'
import type { PurReceipt } from '../../../api'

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
const doc = ref<PurReceipt | null>(null)
const formRef = ref<InstanceType<typeof ReceiptForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'pur:receipt:add' : mode.value === 'edit' ? 'pur:receipt:edit' : 'pur:receipt:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? '新增' : mode.value === 'edit' ? '编辑' : '查看'
  ElMessage.warning(`当前角色无采购入库单${label}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/receipt')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const RECEIPT_RETURN_STATUS_META: Record<string, { label: string; tagType: 'warning' | 'success' }> = {
  partial: { label: '部分退料', tagType: 'warning' },
  done: { label: '已退料', tagType: 'success' },
}

const execStatusMeta = computed(() => {
  if (!doc.value) return { label: '', tagType: 'info' as const }
  const m = RECEIPT_RETURN_STATUS_META[doc.value.execStatus || '']
  return m
    ? { label: `退料：${m.label}`, tagType: m.tagType as 'warning' | 'success' | 'info' }
    : { label: '', tagType: 'info' as const }
})

const badges = computed<DocFormPageBadge[]>(() => {
  const arr: DocFormPageBadge[] = []
  if (doc.value?.purchaseMode === 'sporadic') {
    arr.push({ label: '零散采购', type: 'warning' })
  }
  if (doc.value?.onTimeDelivery === true) {
    arr.push({ label: '准时交货', type: 'success' })
  } else if (doc.value?.onTimeDelivery === false) {
    arr.push({ label: '逾期交货', type: 'danger' })
  }
  return arr
})

const canEdit = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.docStatus === 'draft' && hasPerm('pur:receipt:edit'),
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/receipt')
  } else {
    router.replace('/pur/receipt')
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

function handleSwitchEdit() {
  router.replace({ path: route.path, query: { id: docId.value } })
}

function handleBack() {
  router.push('/pur/receipt')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前采购入库单有未保存的修改，确认离开？', '离开确认', {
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
    title="采购入库单"
    :mode="mode"
    :loading="loading"
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
    :exec-label="execStatusMeta.label"
    :exec-tag-type="execStatusMeta.tagType"
    :badges="badges"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        <el-button size="small" @click="handleBack">返回</el-button>
      </template>
      <template v-else>
        <el-button v-if="canEdit" size="small" type="primary" plain @click="handleSwitchEdit">编辑</el-button>
        <el-button size="small" @click="handleBack">返回</el-button>
      </template>
    </template>
    <ReceiptForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
    />
  </DocFormPage>
</template>
