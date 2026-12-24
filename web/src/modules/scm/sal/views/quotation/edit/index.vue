<script setup lang="ts">
/**
 * 销售报价专属新建/编辑/查看页（/sal/quotation/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏未保存指示、主/次/更多三段式操作。
 * 权限：新建需 sal:quotation:add，编辑需 sal:quotation:edit，查看需 sal:quotation:list。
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
  type DocFormPageStatusType,
} from '@/erp-kit'
import QuotationForm from '../form.vue'
import {
  closeQuotation,
  deleteQuotation,
  pushQuotationToOrder,
  reopenQuotation,
  submitQuotation,
  unauditQuotation,
  type SalQuotation,
} from '../../../api'

const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const quotationId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!quotationId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const detail = ref<SalQuotation | null>(null)
const formRef = ref<InstanceType<typeof QuotationForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'sal:quotation:add'
      : mode.value === 'view'
        ? 'sal:quotation:list'
        : 'sal:quotation:edit'
  if (hasPerm(perm)) return true
  const actionLabel = mode.value === 'create' ? '新增' : mode.value === 'view' ? '查看' : '编辑'
  ElMessage.warning(`当前角色无销售报价${actionLabel}权限`)
  return false
}

function ensurePerm() {
  if (!checkPerm()) {
    allowed.value = false
    router.replace('/sal/quotation')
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
  approved: '待转订单',
  in_progress: '部分转单',
  done: '已转订单',
}

const statusMeta = computed(() => {
  const d = detail.value
  if (!d) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const key = d.status || d.docStatus
  const m = unifiedStatusMeta(key, d.statusLabel, d.statusTag)
  const tagType: DocFormPageStatusType = d.status === 'in_progress' ? 'teal' : m.tagType
  if (!d.statusLabel && STATUS_LABEL_OVERRIDES[key]) {
    return { label: STATUS_LABEL_OVERRIDES[key], tagType }
  }
  return { label: m.label, tagType }
})

const badges = computed<DocFormPageBadge[]>(() => {
  const d = detail.value
  if (!d) return []
  const list: DocFormPageBadge[] = []
  if (d.belowFloorPrice) list.push({ label: '破底价', type: 'danger' })
  if (d.lowMargin) list.push({ label: '低毛利', type: 'warning' })
  return list
})

const editable = computed(() => detail.value?.docStatus === 'draft' || detail.value?.docStatus === 'rejected')
const canSave = computed(() => {
  if (mode.value === 'create') return hasPerm('sal:quotation:add')
  if (mode.value === 'edit') return hasPerm('sal:quotation:edit') && (!detail.value || editable.value)
  return false
})
const canSubmitInEdit = computed(
  () => mode.value !== 'view' && hasPerm('sal:quotation:submit') && (mode.value === 'create' || !detail.value || editable.value),
)

const canEditInView = computed(() => mode.value === 'view' && detail.value?.docStatus === 'draft' && hasPerm('sal:quotation:edit'))
const canSubmitInView = computed(() => mode.value === 'view' && editable.value && hasPerm('sal:quotation:submit'))
const canPushOrderInView = computed(
  () =>
    mode.value === 'view' &&
    detail.value?.docStatus === 'approved' &&
    !detail.value?.closed &&
    Number(detail.value?.remainQty || 0) > 0 &&
    hasPerm('sal:quotation:push'),
)
const canUnauditInView = computed(
  () =>
    mode.value === 'view' &&
    detail.value?.docStatus === 'approved' &&
    !detail.value?.closed &&
    detail.value?.execStatus === 'none' &&
    hasPerm('sal:quotation:unaudit'),
)
const canCloseInView = computed(
  () =>
    mode.value === 'view' &&
    detail.value?.docStatus === 'approved' &&
    !detail.value?.closed &&
    Number(detail.value?.remainQty || 0) > 0 &&
    hasPerm('sal:quotation:close'),
)
const canReopenInView = computed(() => mode.value === 'view' && Boolean(detail.value?.closed) && hasPerm('sal:quotation:reopen'))
const canDeleteInView = computed(() => mode.value === 'view' && detail.value?.docStatus === 'draft' && hasPerm('sal:quotation:remove'))

const hasMoreActions = computed(() => canUnauditInView.value || canCloseInView.value || canDeleteInView.value)

function switchToEdit() {
  if (!quotationId.value) return
  router.replace({ path: route.path, query: { id: quotationId.value } })
}

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/quotation')
  } else {
    router.replace('/sal/quotation')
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
  if (quotationId.value) {
    await formRef.value?.reload()
    void router.replace({ path: route.path, query: { id: quotationId.value, mode: 'view' } })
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

async function handleViewSubmit() {
  if (!detail.value) return
  await ElMessageBox.confirm(`确认提交销售报价单「${detail.value.billNo}」审批？`, '提交审批')
  const res = await submitQuotation(detail.value.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  await formRef.value?.reload()
}

async function handlePushOrder() {
  if (!detail.value) return
  const order = await pushQuotationToOrder(detail.value.id)
  ElMessage.success(`已生成销售订单 ${order.billNo}`)
  router.push({ path: '/sal/order/edit', query: { id: order.id } })
}

async function handleReopen() {
  if (!detail.value) return
  await ElMessageBox.confirm(`确认反关闭销售报价单「${detail.value.billNo}」？`, '反关闭确认')
  await reopenQuotation(detail.value.id)
  ElMessage.success('已反关闭')
  await formRef.value?.reload()
}

async function handleMoreCommand(cmd: string) {
  if (!detail.value) return
  switch (cmd) {
    case 'unaudit':
      await ElMessageBox.confirm(`确认反审核销售报价单「${detail.value.billNo}」？`, '反审核确认')
      await unauditQuotation(detail.value.id)
      ElMessage.success('已反审核')
      await formRef.value?.reload()
      break
    case 'close': {
      const { value: reason } = await ElMessageBox.prompt(`请输入关闭报价单「${detail.value.billNo}」的原因（选填）：`, '关闭报价')
      await closeQuotation(detail.value.id, reason || '')
      ElMessage.success('报价单已关闭')
      await formRef.value?.reload()
      break
    }
    case 'delete':
      await ElMessageBox.confirm(`确认删除草稿报价单「${detail.value.billNo}」？`, '删除确认', { type: 'warning' })
      await deleteQuotation(detail.value.id)
      ElMessage.success('已删除')
      leaveToList()
      break
  }
}

function handleSaved(saved: SalQuotation) {
  leavingAfterSave = true
  dirty.value = false
  detail.value = saved
}

function handleBack() {
  leaveToList()
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前销售报价有未保存的修改，确认离开？', '离开确认', {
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
    title="销售报价"
    :mode="mode"
    :loading="loading"
    :bill-no="detail?.billNo || ''"
    :status="statusMeta"
    :closed="Boolean(detail?.closed)"
    :badges="badges"
    :dirty="dirty"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode === 'view'">
        <el-button v-if="canEditInView" size="small" @click="switchToEdit">编辑</el-button>
        <el-button v-if="canSubmitInView" size="small" type="primary" @click="handleViewSubmit">提交审批</el-button>
        <el-button v-else-if="canPushOrderInView" size="small" type="primary" @click="handlePushOrder">下推订单</el-button>
        <el-button v-else-if="canReopenInView" size="small" type="primary" @click="handleReopen">反关闭</el-button>
        <el-dropdown v-if="hasMoreActions" trigger="click" @command="handleMoreCommand">
          <el-button size="small">
            更多<el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-if="canUnauditInView" command="unaudit">反审核</el-dropdown-item>
              <el-dropdown-item v-if="canCloseInView" command="close">关闭报价</el-dropdown-item>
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

    <QuotationForm
      ref="formRef"
      :order-id="quotationId"
      :readonly="mode === 'view'"
      @loaded="detail = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
  </DocFormPage>
</template>
