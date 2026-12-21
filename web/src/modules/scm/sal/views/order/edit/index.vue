<script setup lang="ts">
/**
 * 销售订单专属新建/编辑/查看页（/sal/order/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 权限：新建需 sal:order:add，编辑需 sal:order:edit，查看需 sal:order:list；无权限提示并返回列表。
 */
import { computed, inject, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, unifiedStatusMeta, type DocFormPageBadge } from '@/erp-kit'
import OrderForm from '../form.vue'
import type { SalOrder } from '../../../api'

const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const orderId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!orderId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const order = ref<SalOrder | null>(null)
const formRef = ref<InstanceType<typeof OrderForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'sal:order:add'
      : mode.value === 'view'
        ? 'sal:order:list'
        : 'sal:order:edit'
  if (hasPerm(perm)) return true
  const actionLabel = mode.value === 'create' ? '新增' : mode.value === 'view' ? '查看' : '编辑'
  ElMessage.warning(`当前角色无销售订单${actionLabel}权限`)
  return false
}

function ensurePerm() {
  if (!checkPerm()) {
    allowed.value = false
    router.replace('/sal/order')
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

const statusMeta = computed(() => {
  if (!order.value) return { label: '', tagType: 'info' as const }
  return unifiedStatusMeta(order.value.status, order.value.statusLabel, order.value.statusTag)
})

const badges = computed<DocFormPageBadge[]>(() => {
  const o = order.value
  if (!o) return []
  const list: DocFormPageBadge[] = []
  if (o.creditExceeded) list.push({ label: '超信用', type: 'danger' })
  if (o.belowFloorPrice) list.push({ label: '破底价', type: 'danger' })
  if (o.lowMargin) list.push({ label: '低毛利', type: 'warning' })
  if (o.reserved) list.push({ label: '已锁库', type: 'success' })
  return list
})

const canSubmit = computed(
  () =>
    mode.value === 'edit' &&
    !!order.value &&
    (order.value.status === 'draft' || order.value.status === 'rejected') &&
    hasPerm('sal:order:submit'),
)

const canEdit = computed(
  () =>
    mode.value === 'view' &&
    !!order.value &&
    (order.value.status === 'draft' || order.value.status === 'rejected') &&
    hasPerm('sal:order:edit'),
)

function switchToEdit() {
  if (!orderId.value) return
  router.replace({ path: route.path, query: { id: orderId.value } })
}

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/order')
  } else {
    router.replace('/sal/order')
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

function handleBack() {
  router.push('/sal/order')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前销售订单有未保存的修改，确认离开？', '离开确认', {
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
    title="销售订单"
    :mode="mode"
    :loading="loading"
    :bill-no="order?.billNo || ''"
    :exec-label="statusMeta.label"
    :exec-tag-type="statusMeta.tagType"
    :closed="Boolean(order?.closed)"
    :badges="badges"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        <el-button v-if="canSubmit" size="small" type="primary" plain :loading="saving" @click="handleSubmit">
          提交审批
        </el-button>
      </template>
      <template v-else>
        <el-button v-if="canEdit" size="small" type="primary" plain @click="switchToEdit">编辑</el-button>
      </template>
      <el-button size="small" @click="handleBack">返回</el-button>
    </template>
    <OrderForm
      ref="formRef"
      :order-id="orderId"
      :readonly="mode === 'view'"
      @loaded="(o) => (order = o)"
      @loading="(v) => (loading = v)"
    />
  </DocFormPage>
</template>
