<script setup lang="ts">
/**
 * 销售发运专属新建/编辑/查看页（/logistics/sal-shipment/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏未保存指示、主/次/更多三段式操作。
 * 权限：新建需 sal:shipment:add，编辑需 sal:shipment:edit，查看需 sal:shipment:list。
 */
import { computed, inject, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocFormPage,
  unifiedStatusMeta,
  type DocFormPageStatusType,
} from '@/erp-kit'
import ShipmentForm from '../form.vue'
import {
  deleteShipment,
  deliverShipment,
  dispatchShipment,
  type SalShipment,
} from '../../../api'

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
const dirty = ref(false)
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

const statusMeta = computed(() => {
  if (!shipment.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  return unifiedStatusMeta(
    shipment.value.status,
    shipment.value.statusLabel,
    shipment.value.statusTag,
  )
})

const canEditInView = computed(
  () => mode.value === 'view' && !!shipment.value && shipment.value.shipStatus !== 'delivered' && hasPerm('sal:shipment:edit'),
)
const canDispatchInView = computed(
  () => mode.value === 'view' && shipment.value?.shipStatus === 'pending' && hasPerm('sal:shipment:deliver'),
)
const canDeliverInView = computed(
  () => mode.value === 'view' && shipment.value?.shipStatus === 'shipped' && hasPerm('sal:shipment:deliver'),
)
const canDeleteInView = computed(
  () => mode.value === 'view' && shipment.value?.shipStatus === 'pending' && hasPerm('sal:shipment:remove'),
)

function switchToEdit() {
  if (!shipmentId.value) return
  router.replace({ path: route.path, query: { id: shipmentId.value } })
}

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/logistics/sal-shipment')
  } else {
    router.replace('/logistics/sal-shipment')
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
  if (shipmentId.value) {
    await formRef.value?.reload()
    void router.replace({ path: route.path, query: { id: shipmentId.value, mode: 'view' } })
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

async function handleDispatch() {
  if (!shipment.value) return
  await ElMessageBox.confirm(`确认发货发运单「${shipment.value.shipmentNo}」？`, '发货确认')
  await dispatchShipment(shipment.value.id)
  ElMessage.success('已标记为在途')
  await formRef.value?.reload()
}

async function handleDeliver() {
  if (!shipment.value) return
  const { value: note } = await ElMessageBox.prompt('请输入签收回执备注（选填）：', '确认签收')
  await deliverShipment(shipment.value.id, note || '')
  ElMessage.success('已确认签收')
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!shipment.value) return
  await ElMessageBox.confirm(`确认删除待发运记录「${shipment.value.shipmentNo}」？`, '删除确认', { type: 'warning' })
  await deleteShipment(shipment.value.id)
  ElMessage.success('已删除')
  leaveToList()
}

function handleSaved(saved: SalShipment) {
  leavingAfterSave = true
  dirty.value = false
  shipment.value = saved
}

function handleBack() {
  leaveToList()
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
    :status="statusMeta"
    :dirty="dirty"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode === 'view'">
        <el-button v-if="canEditInView" size="small" @click="switchToEdit">编辑</el-button>
        <el-button v-if="canDispatchInView" size="small" type="primary" @click="handleDispatch">确认发货</el-button>
        <el-button v-else-if="canDeliverInView" size="small" type="primary" @click="handleDeliver">确认签收</el-button>
        <el-dropdown v-if="canDeleteInView" trigger="click" @command="(cmd: string) => cmd === 'delete' && handleDelete()">
          <el-button size="small">
            更多<el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item command="delete" class="!text-red-600">删除记录</el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </template>
      <template v-else>
        <el-button size="small" @click="handleCancelEdit">取消</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
      </template>
    </template>

    <ShipmentForm
      ref="formRef"
      :order-id="shipmentId"
      :readonly="mode === 'view'"
      @loaded="shipment = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
  </DocFormPage>
</template>
