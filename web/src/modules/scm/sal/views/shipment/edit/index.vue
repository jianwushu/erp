<script setup lang="ts">
/**
 * 销售发运专属新建/编辑/查看页（/logistics/sal-shipment/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 权限：新建需 sal:shipment:add，编辑需 sal:shipment:edit，查看需 sal:shipment:list；无权限提示并返回列表。
 */
import { computed, inject, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, unifiedStatusMeta } from '@/erp-kit'
import ShipmentForm from '../form.vue'
import type { SalShipment } from '../../../api'

const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const shipmentId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!shipmentId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const shipment = ref<SalShipment | null>(null)
const formRef = ref<InstanceType<typeof ShipmentForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'sal:shipment:add'
      : mode.value === 'view'
        ? 'sal:shipment:list'
        : 'sal:shipment:edit'
  if (hasPerm(perm)) return true
  const actionLabel = mode.value === 'create' ? '新增' : mode.value === 'view' ? '查看' : '编辑'
  ElMessage.warning(`当前角色无销售发运${actionLabel}权限`)
  return false
}

function ensurePerm() {
  if (!checkPerm()) {
    allowed.value = false
    router.replace('/logistics/sal-shipment')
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

const canEdit = computed(
  () => mode.value === 'view' && !!shipment.value && shipment.value.shipStatus !== 'delivered' && hasPerm('sal:shipment:edit'),
)

function switchToEdit() {
  if (!shipmentId.value) return
  router.replace({ path: route.path, query: { id: shipmentId.value } })
}

const statusMeta = computed(() => {
  if (!shipment.value) return { label: '', tagType: 'info' as const }
  return unifiedStatusMeta(
    shipment.value.status,
    shipment.value.statusLabel,
    shipment.value.statusTag,
  )
})

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/logistics/sal-shipment')
  } else {
    router.replace('/logistics/sal-shipment')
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
  router.push('/logistics/sal-shipment')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前发运记录有未保存的修改，确认离开？', '离开确认', {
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
    title="销售发运"
    :mode="mode"
    :loading="loading"
    :bill-no="shipment?.shipmentNo || ''"
    :exec-label="statusMeta.label"
    :exec-tag-type="statusMeta.tagType"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
      </template>
      <template v-else>
        <el-button v-if="canEdit" size="small" type="primary" plain @click="switchToEdit">编辑</el-button>
      </template>
      <el-button size="small" @click="handleBack">返回</el-button>
    </template>
    <ShipmentForm
      ref="formRef"
      :order-id="shipmentId"
      :readonly="mode === 'view'"
      @loaded="(o) => (shipment = o)"
      @loading="(v) => (loading = v)"
    />
  </DocFormPage>
</template>
