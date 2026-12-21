<script setup lang="ts">
/**
 * 供应商报价单专属新建 / 编辑 / 查看页（/pur/quote/edit）。
 */
import { computed, inject, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, unifiedStatusMeta, type DocFormPageBadge } from '@/erp-kit'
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

const badges = computed<DocFormPageBadge[]>(() => {
  if (!doc.value) return []
  const m = unifiedStatusMeta(doc.value.status, doc.value.statusLabel, doc.value.statusTag)
  return [{ label: m.label, type: m.tagType || 'info', effect: 'light' }]
})

const isEditableStatus = computed(
  () => !!doc.value && (doc.value.quoteStatus === 'draft' || doc.value.quoteStatus === 'rejected'),
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/quote')
  } else {
    router.replace('/pur/quote')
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
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
    :badges="badges"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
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
        <el-button
          v-if="isEditableStatus && hasPerm('pur:quote:edit')"
          size="small"
          type="primary"
          plain
          @click="handleSwitchToEdit"
        >
          编辑
        </el-button>
        <el-button
          v-if="isEditableStatus"
          v-perm="'pur:quote:confirm'"
          size="small"
          type="success"
          @click="handleConfirm"
        >
          确认报价
        </el-button>
        <el-button
          v-if="doc.quoteStatus === 'confirmed'"
          v-perm="'pur:quote:confirm'"
          size="small"
          type="warning"
          plain
          @click="handleReject"
        >
          退回
        </el-button>
        <el-button
          v-if="doc.quoteStatus === 'awarded' && doc.rfqId"
          v-perm="'pur:order:add'"
          size="small"
          type="primary"
          @click="handlePushOrder"
        >
          下推采购订单
        </el-button>
        <el-button
          v-if="isEditableStatus"
          v-perm="'pur:quote:remove'"
          size="small"
          type="danger"
          plain
          @click="handleDelete"
        >
          删除
        </el-button>
      </template>
      <el-button size="small" @click="handleBack">返回</el-button>
    </template>

    <QuoteForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      :prefill-rfq-id="prefillRfqId"
      :prefill-supplier-id="prefillSupplierId"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
    />
  </DocFormPage>
</template>
