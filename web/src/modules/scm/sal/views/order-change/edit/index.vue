<script setup lang="ts">
/**
 * 销售订单变更专属新建/查看页（/sal/order-change/edit 新建，可选 ?orderId=xxx 预选源订单；?id=xxx&mode=view 查看）。
 * 权限：新建需 sal:order_change:add，查看需 sal:order_change:list；后端无更新接口，有 id 一律按查看模式。
 */
import { computed, inject, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, unifiedStatusMeta } from '@/erp-kit'
import OrderChangeForm from '../form.vue'
import type { SalOrderChange } from '../../../api'

const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const changeId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const orderId = computed(() => (typeof route.query.orderId === 'string' ? route.query.orderId : ''))
const mode = computed<'create' | 'view'>(() => (changeId.value ? 'view' : 'create'))

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const detail = ref<SalOrderChange | null>(null)
const formRef = ref<InstanceType<typeof OrderChangeForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'sal:order_change:add' : 'sal:order_change:list'
  if (hasPerm(perm)) return true
  ElMessage.warning(`当前角色无销售订单变更${mode.value === 'create' ? '新增' : '查看'}权限`)
  return false
}

function ensurePerm() {
  if (!checkPerm()) {
    allowed.value = false
    router.replace('/sal/order-change')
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

const STATUS_LABEL_OVERRIDES: Record<string, string> = {
  done: '已生效',
}

const statusMeta = computed(() => {
  const d = detail.value
  if (!d) return { label: '', tagType: 'info' as const }
  const key = d.status || d.docStatus
  const m = unifiedStatusMeta(key, d.statusLabel, d.statusTag)
  if (!d.statusLabel && STATUS_LABEL_OVERRIDES[key]) {
    return { label: STATUS_LABEL_OVERRIDES[key], tagType: m.tagType }
  }
  return { label: m.label, tagType: m.tagType }
})

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/order-change')
  } else {
    router.replace('/sal/order-change')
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

function handleBack() {
  router.push('/sal/order-change')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前销售订单变更有未保存的修改，确认离开？', '离开确认', {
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
    title="销售订单变更"
    :mode="mode"
    :loading="loading"
    :bill-no="detail?.billNo || ''"
    :exec-label="statusMeta.label"
    :exec-tag-type="statusMeta.tagType"
    @back="handleBack"
  >
    <template #actions>
      <el-button v-if="mode !== 'view'" size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
      <el-button size="small" @click="handleBack">返回</el-button>
    </template>
    <OrderChangeForm
      ref="formRef"
      :change-id="changeId"
      :order-id="orderId"
      :readonly="mode === 'view'"
      @loaded="(d) => (detail = d)"
      @loading="(v) => (loading = v)"
    />
  </DocFormPage>
</template>
