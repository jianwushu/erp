<script setup lang="ts">
/**
 * 采购订单专属页面（/pur/order/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 权限：新建需 pur:order:add，编辑需 pur:order:edit，查看需 pur:order:list。
 */
import { computed, inject, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, unifiedStatusMeta } from '@/erp-kit'
import OrderForm from '../form.vue'
import type { PurOrder } from '../../../api'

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
const doc = ref<PurOrder | null>(null)
const formRef = ref<InstanceType<typeof OrderForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'pur:order:add' : mode.value === 'edit' ? 'pur:order:edit' : 'pur:order:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? '新增' : mode.value === 'edit' ? '编辑' : '查看'
  ElMessage.warning(`当前角色无采购订单${label}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/order')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const statusMeta = computed(() => {
  if (!doc.value) return { label: '', tagType: 'info' as const }
  return unifiedStatusMeta(doc.value.status, doc.value.statusLabel, doc.value.statusTag)
})

const canSubmit = computed(
  () =>
    mode.value === 'edit' &&
    !!doc.value &&
    (doc.value.status === 'draft' || doc.value.status === 'rejected') &&
    hasPerm('pur:order:submit'),
)

const canEdit = computed(
  () =>
    mode.value === 'view' &&
    !!doc.value &&
    (doc.value.status === 'draft' || doc.value.status === 'rejected') &&
    hasPerm('pur:order:edit'),
)

const canPushShipment = computed(
  () =>
    mode.value === 'view' &&
    !!doc.value &&
    doc.value.docStatus === 'approved' &&
    !doc.value.closed &&
    hasPerm('pur:shipment:add'),
)

function handlePushShipment() {
  if (!doc.value) return
  router.push({
    path: '/logistics/pur-shipment/edit',
    query: { supplierId: doc.value.supplierId, orderId: doc.value.id },
  })
}

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/order')
  } else {
    router.replace('/pur/order')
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
    // 用户取消提交确认，留在当前页
  } finally {
    saving.value = false
  }
}

function handleSwitchEdit() {
  router.replace({ path: route.path, query: { id: docId.value } })
}

function handleBack() {
  router.push('/pur/order')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前采购订单有未保存的修改，确认离开？', '离开确认', {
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
    title="采购订单"
    :mode="mode"
    :loading="loading"
    :bill-no="doc?.billNo || ''"
    :exec-label="statusMeta.label"
    :exec-tag-type="statusMeta.tagType"
    :change-label="doc?.changed ? '已变更' : ''"
    change-tag-type="warning"
    :closed="Boolean(doc?.closed)"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        <el-button v-if="canSubmit" size="small" type="primary" plain :loading="saving" @click="handleSubmit">
          提交审批
        </el-button>
        <el-button size="small" @click="handleBack">返回</el-button>
      </template>
      <template v-else>
        <el-button v-if="canPushShipment" size="small" type="primary" plain @click="handlePushShipment">
          下推发运
        </el-button>
        <el-button v-if="canEdit" size="small" type="primary" plain @click="handleSwitchEdit">编辑</el-button>
        <el-button size="small" @click="handleBack">返回</el-button>
      </template>
    </template>
    <OrderForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
    />
  </DocFormPage>
</template>
