<script setup lang="ts">
/**
 * 销售出库单专属页面（/sal/outbound/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏源单胶囊、未保存指示、主/次/更多三段式操作。
 * 权限：新建需 sal:outbound:add，编辑需 sal:outbound:edit，查看需 sal:outbound:list。
 */
import { computed, inject, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocFormPage,
  unifiedStatusMeta,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
} from '@/erp-kit'
import OutboundForm from '../form.vue'
import {
  auditOutbound,
  createShipment,
  deleteOutbound,
  metaOf,
  pushOutboundToReturn,
  SOURCE_CHANNEL_OPTIONS,
  unauditOutbound,
  type SalOutbound,
} from '../../../api'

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
const dirty = ref(false)
const doc = ref<SalOutbound | null>(null)
const formRef = ref<InstanceType<typeof OutboundForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'sal:outbound:add' : mode.value === 'edit' ? 'sal:outbound:edit' : 'sal:outbound:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? '新增' : mode.value === 'edit' ? '编辑' : '查看'
  ElMessage.warning(`当前角色无销售出库${label}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/sal/outbound')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const statusMeta = computed(() => {
  if (!doc.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const m = unifiedStatusMeta(doc.value.status, doc.value.statusLabel, doc.value.statusTag)
  const tagType: DocFormPageStatusType = doc.value.status === 'in_progress' ? 'teal' : m.tagType
  return { label: m.label, tagType }
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const d = doc.value
  if (!d?.orderBillNo) return null
  return {
    label: '销售订单',
    billNo: d.orderBillNo,
    sourceLabel: metaOf(SOURCE_CHANNEL_OPTIONS, d.sourceChannel || 'push').label,
    onClick: () => {
      if (d.orderId) {
        router.push({ path: '/sal/order/edit', query: { id: d.orderId, mode: 'view' } })
      } else {
        router.push({ path: '/sal/order', query: { billNo: d.orderBillNo } })
      }
    },
  }
})

const canSave = computed(() => {
  if (mode.value === 'create') return hasPerm('sal:outbound:add')
  if (mode.value === 'edit') return hasPerm('sal:outbound:edit') && (!doc.value || doc.value.docStatus === 'draft')
  return false
})

const canEditInView = computed(() => mode.value === 'view' && doc.value?.docStatus === 'draft' && hasPerm('sal:outbound:edit'))
const canAuditInView = computed(() => mode.value === 'view' && doc.value?.docStatus === 'draft' && hasPerm('sal:outbound:audit'))
const canShipmentInView = computed(
  () => mode.value === 'view' && doc.value?.docStatus === 'approved' && hasPerm('sal:shipment:add'),
)
const canPushReturnInView = computed(
  () =>
    mode.value === 'view' &&
    doc.value?.docStatus === 'approved' &&
    Number(doc.value?.remainQty || 0) > 0 &&
    hasPerm('sal:outbound:push'),
)
const canUnauditInView = computed(
  () =>
    mode.value === 'view' &&
    doc.value?.docStatus === 'approved' &&
    doc.value?.execStatus === 'none' &&
    hasPerm('sal:outbound:unaudit'),
)
const canDeleteInView = computed(
  () => mode.value === 'view' && doc.value?.docStatus === 'draft' && hasPerm('sal:outbound:remove'),
)

const hasSecondaryPushReturn = computed(() => canPushReturnInView.value && canShipmentInView.value)
const hasMoreActions = computed(
  () => hasSecondaryPushReturn.value || canUnauditInView.value || canDeleteInView.value,
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/outbound')
  } else {
    router.replace('/sal/outbound')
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
  if (orderId.value) {
    await formRef.value?.reload()
    void router.replace({ path: route.path, query: { id: orderId.value, mode: 'view' } })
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

function goEditMode() {
  if (!orderId.value) return
  router.replace({ path: route.path, query: { id: orderId.value } })
}

async function handleAudit() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认审核过账销售出库单「${doc.value.billNo}」？将扣减库存并结转成本。`, '审核过账确认')
  await auditOutbound(doc.value.id)
  ElMessage.success('已审核过账')
  await formRef.value?.reload()
}

const shipDialogVisible = ref(false)
const shipSaving = ref(false)
const shipForm = reactive({
  carrier: '',
  trackingNo: '',
  receiverName: '',
  receiverPhone: '',
  shippingAddress: '',
  freightAmount: '0',
  remark: '',
})

function openQuickShipment() {
  if (!doc.value) return
  shipForm.carrier = ''
  shipForm.trackingNo = ''
  shipForm.receiverName = ''
  shipForm.receiverPhone = ''
  shipForm.shippingAddress = ''
  shipForm.freightAmount = '0'
  shipForm.remark = `关联出库单 ${doc.value.billNo}`
  shipDialogVisible.value = true
}

async function submitQuickShipment() {
  if (!doc.value) return
  shipSaving.value = true
  try {
    await createShipment({
      customerId: doc.value.customerId,
      outboundIds: [doc.value.id],
      carrier: shipForm.carrier,
      trackingNo: shipForm.trackingNo,
      receiverName: shipForm.receiverName,
      receiverPhone: shipForm.receiverPhone,
      shippingAddress: shipForm.shippingAddress,
      freightAmount: shipForm.freightAmount || '0',
      remark: shipForm.remark,
    })
    ElMessage.success('发运单已创建并关联')
    shipDialogVisible.value = false
    await formRef.value?.reload()
  } finally {
    shipSaving.value = false
  }
}

async function handlePushReturn() {
  if (!doc.value) return
  const ret = await pushOutboundToReturn(doc.value.id, {
    returnType: 'good',
    warehouseId: doc.value.warehouseId,
  })
  ElMessage.success(`已生成销售退货单 ${ret.billNo}`)
  router.push({ path: '/sal/return/edit', query: { id: ret.id } })
}

async function handleMoreCommand(cmd: string) {
  if (!doc.value) return
  switch (cmd) {
    case 'pushReturn':
      await handlePushReturn()
      break
    case 'unaudit':
      await ElMessageBox.confirm(`确认反审核销售出库单「${doc.value.billNo}」？将逆向冲回库存。`, '反审核确认')
      await unauditOutbound(doc.value.id)
      ElMessage.success('已反审核')
      await formRef.value?.reload()
      break
    case 'delete':
      await ElMessageBox.confirm(`确认删除草稿销售出库单「${doc.value.billNo}」？`, '删除确认', { type: 'warning' })
      await deleteOutbound(doc.value.id)
      ElMessage.success('已删除')
      leaveToList()
      break
  }
}

function handleSaved(saved: SalOutbound) {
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
    await ElMessageBox.confirm('当前有未保存的修改，确定离开吗？', '离开确认', {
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
    title="销售出库单"
    :mode="mode"
    :bill-no="doc?.billNo"
    :loading="loading"
    :status="statusMeta"
    :dirty="dirty"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode === 'view'">
        <el-button v-if="canEditInView" size="small" @click="goEditMode">编辑</el-button>
        <el-button v-if="canAuditInView" size="small" type="primary" @click="handleAudit">审核过账</el-button>
        <el-button v-else-if="canShipmentInView" size="small" type="primary" @click="openQuickShipment">创建发运</el-button>
        <el-button v-else-if="canPushReturnInView" size="small" type="primary" @click="handlePushReturn">下推退货</el-button>
        <el-dropdown v-if="hasMoreActions" trigger="click" @command="handleMoreCommand">
          <el-button size="small">
            更多<el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-if="hasSecondaryPushReturn" command="pushReturn">下推退货</el-dropdown-item>
              <el-dropdown-item v-if="canUnauditInView" command="unaudit">反审核</el-dropdown-item>
              <el-dropdown-item v-if="canDeleteInView" command="delete" divided class="!text-red-600">
                删除草稿
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </template>
      <template v-else>
        <el-button size="small" @click="handleCancelEdit">取消</el-button>
        <el-button v-if="canSave" size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
      </template>
    </template>

    <OutboundForm
      ref="formRef"
      :order-id="orderId"
      :readonly="mode === 'view'"
      @loaded="doc = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />

    <el-dialog v-model="shipDialogVisible" title="创建发运单" width="520px">
      <el-form :model="shipForm" label-width="84px" size="small">
        <el-form-item label="承运商">
          <el-input v-model="shipForm.carrier" placeholder="如：顺丰 / 德邦" />
        </el-form-item>
        <el-form-item label="运单号">
          <el-input v-model="shipForm.trackingNo" placeholder="物流单号" />
        </el-form-item>
        <el-form-item label="收货人">
          <el-input v-model="shipForm.receiverName" />
        </el-form-item>
        <el-form-item label="联系电话">
          <el-input v-model="shipForm.receiverPhone" />
        </el-form-item>
        <el-form-item label="收货地址">
          <el-input v-model="shipForm.shippingAddress" />
        </el-form-item>
        <el-form-item label="运费">
          <el-input v-model="shipForm.freightAmount" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="shipForm.remark" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button size="small" @click="shipDialogVisible = false">取消</el-button>
        <el-button size="small" type="primary" :loading="shipSaving" @click="submitQuickShipment">确认创建</el-button>
      </template>
    </el-dialog>
  </DocFormPage>
</template>
