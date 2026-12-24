<script setup lang="ts">
/**
 * 销售订单专属页面（/sal/order/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏源单胶囊、未保存指示、主/次/更多三段式操作。
 * 权限：新建需 sal:order:add，编辑需 sal:order:edit，查看需 sal:order:list。
 */
import { computed, inject, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocFormPage,
  unifiedStatusMeta,
  type DocFormPageBadge,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
} from '@/erp-kit'
import OrderForm from '../form.vue'
import {
  closeOrder,
  deleteOrder,
  listSalOrgOptions,
  metaOf,
  pushOrderToOutbound,
  reopenOrder,
  SOURCE_CHANNEL_OPTIONS,
  submitOrder,
  unauditOrder,
  type SalOrder,
  type SalWarehouseOption,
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
const doc = ref<SalOrder | null>(null)
const sourceQuoteNo = ref('')
const formRef = ref<InstanceType<typeof OrderForm> | null>(null)
const warehouses = ref<SalWarehouseOption[]>([])
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'sal:order:add' : mode.value === 'edit' ? 'sal:order:edit' : 'sal:order:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? '新增' : mode.value === 'edit' ? '编辑' : '查看'
  ElMessage.warning(`当前角色无销售订单${label}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/sal/order')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

onMounted(async () => {
  const orgRes = await listSalOrgOptions().catch(() => ({ warehouses: [] as SalWarehouseOption[] }))
  warehouses.value = orgRes?.warehouses || []
})

const statusMeta = computed(() => {
  if (!doc.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const m = unifiedStatusMeta(doc.value.status, doc.value.statusLabel, doc.value.statusTag)
  const tagType: DocFormPageStatusType = doc.value.status === 'in_progress' ? 'teal' : m.tagType
  return { label: m.label, tagType }
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const d = doc.value
  if (!d?.sourceQuoteId) return null
  return {
    label: '销售报价',
    billNo: sourceQuoteNo.value || d.sourceQuoteId,
    sourceLabel: metaOf(SOURCE_CHANNEL_OPTIONS, d.sourceChannel || 'push').label,
    onClick: () => {
      router.push({ path: '/sal/quotation/edit', query: { id: d.sourceQuoteId, mode: 'view' } })
    },
  }
})

const badges = computed<DocFormPageBadge[]>(() => {
  const d = doc.value
  if (!d) return []
  const list: DocFormPageBadge[] = []
  if (d.creditExceeded) list.push({ label: '超信誉额度', type: 'danger' })
  if (d.belowFloorPrice) list.push({ label: '低于底价', type: 'danger' })
  if (d.lowMargin) list.push({ label: '低毛利', type: 'warning' })
  return list
})

const editable = computed(() => doc.value?.status === 'draft' || doc.value?.status === 'rejected')
const canContinue = computed(() => doc.value?.status === 'approved' || doc.value?.status === 'in_progress')
const canPushOutbound = computed(() => canContinue.value && Number(doc.value?.remainQty || 0) > 0)

const canSave = computed(() => {
  if (mode.value === 'create') return hasPerm('sal:order:add')
  if (mode.value === 'edit') return hasPerm('sal:order:edit') && (!doc.value || editable.value)
  return false
})

const canSubmitInEdit = computed(
  () => mode.value !== 'view' && hasPerm('sal:order:submit') && (mode.value === 'create' || !doc.value || editable.value),
)

const canEditInView = computed(() => mode.value === 'view' && !!doc.value && editable.value && hasPerm('sal:order:edit'))
const canSubmitInView = computed(() => mode.value === 'view' && !!doc.value && editable.value && hasPerm('sal:order:submit'))
const canPushInView = computed(() => mode.value === 'view' && canPushOutbound.value && hasPerm('sal:order:push'))
const canChangeInView = computed(() => mode.value === 'view' && canContinue.value && hasPerm('sal:order_change:add'))
const canUnauditInView = computed(
  () => mode.value === 'view' && doc.value?.status === 'approved' && hasPerm('sal:order:unaudit'),
)
const canCloseInView = computed(() => mode.value === 'view' && canContinue.value && hasPerm('sal:order:close'))
const canReopenInView = computed(() => mode.value === 'view' && doc.value?.status === 'closed' && hasPerm('sal:order:reopen'))
const canDeleteInView = computed(() => mode.value === 'view' && doc.value?.status === 'draft' && hasPerm('sal:order:remove'))

const hasMoreActions = computed(
  () => canChangeInView.value || canUnauditInView.value || canCloseInView.value || canDeleteInView.value,
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/order')
  } else {
    router.replace('/sal/order')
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

async function handleSubmit() {
  if (!formRef.value || saving.value) return
  saving.value = true
  try {
    const ok = await formRef.value.handleSubmit()
    if (ok) leaveToList()
  } finally {
    saving.value = false
  }
}

function goEditMode() {
  if (!orderId.value) return
  router.replace({ path: route.path, query: { id: orderId.value } })
}

async function handleViewSubmit() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    `确认提交销售订单「${doc.value.billNo}」审批？提交后将按审批流规则流转给对应审批人。`,
    '提交审批',
  )
  const res = await submitOrder(doc.value.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  await formRef.value?.reload()
}

async function handlePushOutbound() {
  if (!doc.value) return
  const whId = doc.value.warehouseId || warehouses.value[0]?.id || undefined
  const out = await pushOrderToOutbound(doc.value.id, whId)
  ElMessage.success(`已生成销售出库单 ${out.billNo}`)
  router.push({ path: '/sal/outbound/edit', query: { id: out.id } })
}

async function handleReopen() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认反关闭销售订单「${doc.value.billNo}」？`, '反关闭确认')
  await reopenOrder(doc.value.id)
  ElMessage.success('已反关闭')
  await formRef.value?.reload()
}

async function handleMoreCommand(cmd: string) {
  if (!doc.value) return
  switch (cmd) {
    case 'change':
      router.push({ path: '/sal/order-change/edit', query: { orderId: doc.value.id } })
      break
    case 'unaudit':
      await ElMessageBox.confirm(`确认反审核销售订单「${doc.value.billNo}」？反审核将释放全部锁库。`, '反审核确认')
      await unauditOrder(doc.value.id)
      ElMessage.success('已反审核，锁库已释放')
      await formRef.value?.reload()
      break
    case 'close': {
      const { value: reason } = await ElMessageBox.prompt(
        `关闭销售订单「${doc.value.billNo}」将释放未出库锁库，请输入关闭原因（选填）：`,
        '关闭订单',
        { inputPlaceholder: '关闭原因', confirmButtonText: '确认关闭' },
      )
      await closeOrder(doc.value.id, reason || '')
      ElMessage.success('销售订单已关闭')
      await formRef.value?.reload()
      break
    }
    case 'delete':
      await ElMessageBox.confirm(`确认删除草稿销售订单「${doc.value.billNo}」？`, '删除确认', { type: 'warning' })
      await deleteOrder(doc.value.id)
      ElMessage.success('已删除')
      leaveToList()
      break
  }
}

function handleSaved(saved: SalOrder) {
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
    title="销售订单"
    :mode="mode"
    :bill-no="doc?.billNo"
    :loading="loading"
    :status="statusMeta"
    :change-label="doc?.changed ? (doc?.lastChangeBillNo ? `已变更 ${doc.lastChangeBillNo}` : '已变更') : ''"
    :closed="doc?.closed"
    :badges="badges"
    :dirty="dirty"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode === 'view'">
        <el-button v-if="canEditInView" size="small" @click="goEditMode">编辑</el-button>
        <el-button v-if="canSubmitInView" size="small" type="primary" @click="handleViewSubmit">提交审批</el-button>
        <el-button v-else-if="canPushInView" size="small" type="primary" @click="handlePushOutbound">下推出库</el-button>
        <el-button v-else-if="canReopenInView" size="small" type="primary" @click="handleReopen">反关闭</el-button>
        <el-dropdown v-if="hasMoreActions" trigger="click" @command="handleMoreCommand">
          <el-button size="small">
            更多<el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-if="canChangeInView" command="change">发起变更</el-dropdown-item>
              <el-dropdown-item v-if="canUnauditInView" command="unaudit">反审核</el-dropdown-item>
              <el-dropdown-item v-if="canCloseInView" command="close">关闭订单</el-dropdown-item>
              <el-dropdown-item v-if="canDeleteInView" command="delete" divided class="!text-red-600">
                删除草稿
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </template>
      <template v-else>
        <el-button size="small" @click="handleCancelEdit">取消</el-button>
        <el-button v-if="canSave" size="small" :loading="saving" @click="handleSave">保存草稿</el-button>
        <el-button v-if="canSubmitInEdit" size="small" type="primary" :loading="saving" @click="handleSubmit">
          提交审批
        </el-button>
      </template>
    </template>

    <OrderForm
      ref="formRef"
      :order-id="orderId"
      :readonly="mode === 'view'"
      @loaded="doc = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
      @source-quote-no="sourceQuoteNo = $event"
    />
  </DocFormPage>
</template>
