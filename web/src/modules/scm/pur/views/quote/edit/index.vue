<script setup lang="ts">
/**
 * 供应商报价单专属新建 / 编辑 / 查看页（/pur/quote/edit）。
 * 风格 A+：顶栏未保存指示、源单胶囊、主/次/更多三段式动作。
 */
import { computed, inject, ref, watch } from 'vue'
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
import {
  confirmQuote,
  deleteQuote,
  pushRFQToOrder,
  rejectQuote,
  type PurQuote,
} from '../../../api'
import QuoteForm from '../form.vue'

const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const docId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!docId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})
const prefillRfqId = computed(() => (typeof route.query.rfqId === 'string' ? route.query.rfqId : ''))
const prefillSupplierId = computed(() =>
  typeof route.query.supplierId === 'string' ? route.query.supplierId : '',
)

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const doc = ref<PurQuote | null>(null)
const formRef = ref<InstanceType<typeof QuoteForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'pur:quote:add'
      : mode.value === 'edit'
        ? 'pur:quote:edit'
        : 'pur:quote:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? '新增' : mode.value === 'edit' ? '编辑' : '查看'
  ElMessage.warning(`当前角色无供应商报价单${label}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/quote')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const execMeta = computed(() => {
  if (!doc.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const m = unifiedStatusMeta(doc.value.status, doc.value.statusLabel, doc.value.statusTag)
  const tagType: DocFormPageStatusType = doc.value.status === 'in_progress' ? 'teal' : m.tagType
  return { label: m.label, tagType }
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  if (!doc.value?.rfqId || !doc.value?.rfqBillNo) return null
  return {
    label: '采购询价单',
    billNo: doc.value.rfqBillNo,
    onClick: () => router.push({ path: '/pur/rfq/edit', query: { id: doc.value!.rfqId!, mode: 'view' } }),
  }
})

const isEditableStatus = computed(
  () => !!doc.value && (doc.value.quoteStatus === 'draft' || doc.value.quoteStatus === 'rejected'),
)
const canReject = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.quoteStatus === 'confirmed' && hasPerm('pur:quote:confirm'),
)
const canDelete = computed(
  () => mode.value === 'view' && isEditableStatus.value && hasPerm('pur:quote:remove'),
)
const hasMoreActions = computed(() => canReject.value || canDelete.value)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/quote')
  } else {
    router.replace('/pur/quote')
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
  if (docId.value) {
    await formRef.value?.reload()
    void router.replace({ path: route.path, query: { id: docId.value, mode: 'view' } })
  } else {
    leaveToList()
  }
}

async function handleSave(autoConfirm = false) {
  if (!formRef.value || saving.value) return
  saving.value = true
  try {
    const ok = await formRef.value.handleSave(autoConfirm)
    if (ok) leaveToList()
  } finally {
    saving.value = false
  }
}

function handleSwitchToEdit() {
  if (!docId.value) return
  void router.replace({ path: route.path, query: { id: docId.value } })
}

async function handleConfirm() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认供应商报价单 ${doc.value.billNo}？确认后将参与询价单比价定标。`, '确认报价')
  await confirmQuote(doc.value.id)
  ElMessage.success('报价单已确认')
  await formRef.value?.reload()
}

async function handleReject() {
  if (!doc.value) return
  const { value } = await ElMessageBox.prompt('请输入退回原因（可选）', `退回报价单 ${doc.value.billNo}`)
  await rejectQuote(doc.value.id, value || '')
  ElMessage.success('报价单已退回')
  await formRef.value?.reload()
}

async function handlePushOrder() {
  if (!doc.value?.rfqId) return
  await ElMessageBox.confirm(
    `确认将中标询价单 ${doc.value.rfqBillNo || ''} 下推生成采购订单草稿？`,
    '下推采购订单',
    { confirmButtonText: '确认下推', cancelButtonText: '取消' },
  )
  const res = await pushRFQToOrder(doc.value.rfqId)
  ElMessage.success(`已生成采购订单：${res.createdBillNos.join('、')}`)
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认删除报价单 ${doc.value.billNo}？`, '删除确认', { type: 'warning' })
  await deleteQuote(doc.value.id)
  ElMessage.success('已删除')
  leaveToList()
}

function handleMoreCommand(cmd: string) {
  if (cmd === 'reject') void handleReject()
  else if (cmd === 'delete') void handleDelete()
}

function handleBack() {
  router.push('/pur/quote')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前供应商报价单有未保存的修改，确认离开？', '离开确认', {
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
    title="供应商报价单"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :status="doc ? execMeta : null"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button text size="small" @click="handleCancelEdit">取消</el-button>
        <el-button size="small" :loading="saving" @click="handleSave(false)">暂存草稿</el-button>
        <el-button
          v-perm="'pur:quote:confirm'"
          size="small"
          type="primary"
          :loading="saving"
          @click="handleSave(true)"
        >
          保存并确认
        </el-button>
      </template>

      <template v-else-if="doc">
        <el-dropdown v-if="hasMoreActions" trigger="click" @command="handleMoreCommand">
          <el-button size="small">
            <span>更多</span>
            <el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-if="canReject" command="reject">退回报价</el-dropdown-item>
              <el-dropdown-item v-if="canDelete" command="delete" :divided="canReject" class="!text-red-600">
                删除单据
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>

        <el-button
          v-if="isEditableStatus && hasPerm('pur:quote:edit')"
          size="small"
          @click="handleSwitchToEdit"
        >
          编辑
        </el-button>
        <el-button
          v-if="isEditableStatus"
          v-perm="'pur:quote:confirm'"
          size="small"
          type="primary"
          @click="handleConfirm"
        >
          确认报价
        </el-button>
        <el-button
          v-else-if="doc.quoteStatus === 'awarded' && doc.rfqId"
          v-perm="'pur:order:add'"
          size="small"
          type="primary"
          @click="handlePushOrder"
        >
          下推采购订单
        </el-button>
      </template>
    </template>

    <QuoteForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      :prefill-rfq-id="prefillRfqId"
      :prefill-supplier-id="prefillSupplierId"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />
  </DocFormPage>
</template>
