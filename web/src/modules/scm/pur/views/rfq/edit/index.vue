<script setup lang="ts">
/**
 * 采购询价单专属新建 / 编辑 / 查看页（/pur/rfq/edit）。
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
  type DocFormPageBadge,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
} from '@/erp-kit'
import type { MdmItem } from '@/modules/mdm/api'
import {
  closeRFQ,
  deleteRFQ,
  getRFQ,
  pushRFQToOrder,
  pushRFQToPriceList,
  reopenRFQ,
  submitRFQ,
  type PurCurrencyOption,
  type PurRFQ,
  type PurSupplierOption,
  type PurTaxRateOption,
} from '../../../api'
import QuickQuoteDrawer from '../../../components/QuickQuoteDrawer.vue'
import CompareDrawer from '../CompareDrawer.vue'
import RfqForm from '../form.vue'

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
const dirty = ref(false)
const pushing = ref(false)
const doc = ref<PurRFQ | null>(null)
const formRef = ref<InstanceType<typeof RfqForm> | null>(null)
const compareRef = ref<InstanceType<typeof CompareDrawer> | null>(null)
let leavingAfterSave = false

const items = ref<MdmItem[]>([])
const suppliers = ref<PurSupplierOption[]>([])
const currencies = ref<PurCurrencyOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])

function onMasterLoaded(payload: {
  items: MdmItem[]
  suppliers: PurSupplierOption[]
  currencies: PurCurrencyOption[]
  taxRates: PurTaxRateOption[]
}) {
  items.value = payload.items
  suppliers.value = payload.suppliers
  currencies.value = payload.currencies
  taxRates.value = payload.taxRates
}

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'pur:rfq:add'
      : mode.value === 'edit'
        ? 'pur:rfq:edit'
        : 'pur:rfq:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? '新增' : mode.value === 'edit' ? '编辑' : '查看'
  ElMessage.warning(`当前角色无采购询价单${label}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/rfq')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const execMeta = computed(() => {
  const d = doc.value
  if (!d) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const m = unifiedStatusMeta(d.status, d.statusLabel, d.statusTag)
  const tagType: DocFormPageStatusType = d.status === 'in_progress' ? 'teal' : m.tagType
  return { label: m.label, tagType }
})

const badges = computed<DocFormPageBadge[]>(() => {
  const d = doc.value
  if (!d) return []
  const list: DocFormPageBadge[] = []
  if (d.supplierCount !== undefined) {
    list.push({
      label: `已报价 ${d.quotedCount || 0}/${d.supplierCount}`,
      type: 'primary',
      effect: 'plain',
    })
  }
  if (d.pushedOrderNos?.length) {
    list.push({
      label: `已转订单 ${d.pushedOrderNos.length} 笔`,
      type: 'success',
      effect: 'plain',
    })
  }
  return list
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  if (!doc.value?.sourcePrId || !doc.value?.sourcePrNo) return null
  return {
    label: '采购申请单',
    billNo: doc.value.sourcePrNo,
    onClick: () =>
      router.push({ path: '/pur/requisition/edit', query: { id: doc.value!.sourcePrId!, mode: 'view' } }),
  }
})

const isEditableStatus = computed(
  () => !!doc.value && (doc.value.docStatus === 'draft' || doc.value.docStatus === 'rejected') && !doc.value.closed,
)

const canSubmit = computed(
  () => (mode.value === 'create' || (mode.value === 'edit' && isEditableStatus.value)) && hasPerm('pur:rfq:submit'),
)

const isAwardPending = computed(() => Boolean(doc.value && doc.value.rfqStatus !== 'awarded' && doc.value.awardStatus === 'pending'))
const isAwardRejected = computed(() => Boolean(doc.value && doc.value.rfqStatus !== 'awarded' && doc.value.awardStatus === 'rejected'))

const canQuoteCurrent = computed(() => {
  const d = doc.value
  return Boolean(d && d.docStatus === 'approved' && !d.closed && d.rfqStatus !== 'awarded' && d.awardStatus !== 'pending')
})

const canPushPriceList = computed(
  () => Boolean(doc.value && doc.value.rfqStatus === 'awarded' && hasPerm('pur:price_list:add')),
)
const canPushOrder = computed(
  () => Boolean(doc.value && doc.value.rfqStatus === 'awarded' && !doc.value.closed && !doc.value.pushedOrderNos?.length && hasPerm('pur:order:add')),
)
const canClose = computed(
  () => Boolean(doc.value && doc.value.docStatus === 'approved' && !doc.value.closed && !isAwardPending.value && hasPerm('pur:rfq:close')),
)
const canReopen = computed(
  () => Boolean(doc.value && doc.value.closed && !doc.value.pushedOrderNos?.length && hasPerm('pur:rfq:reopen')),
)
const canDelete = computed(
  () => Boolean(doc.value && isEditableStatus.value && hasPerm('pur:rfq:remove')),
)
const hasMoreActions = computed(
  () => canPushPriceList.value || canClose.value || canReopen.value || canDelete.value || (canQuoteCurrent.value && hasPerm('pur:rfq:award')),
)

// 页内快速报价抽屉 & 比价定标抽屉
const quickQuoteVisible = ref(false)
const quickQuoteRFQ = ref<PurRFQ | null>(null)
const quickQuoteSupplierId = ref<string | undefined>(undefined)
const quickQuoteId = ref<string | undefined>(undefined)
const compareVisible = ref(false)
const compareRfqId = ref('')

async function openQuickQuote(rfqId: string, supplierId?: string, quoteId?: string) {
  const detail = doc.value?.id === rfqId && doc.value.items?.length ? doc.value : await getRFQ(rfqId)
  quickQuoteRFQ.value = detail
  quickQuoteSupplierId.value = supplierId
  quickQuoteId.value = quoteId
  quickQuoteVisible.value = true
}

function openCompare(rfqId: string) {
  compareRfqId.value = rfqId
  compareVisible.value = true
}

async function onQuickQuoteSaved(rfqId: string) {
  await formRef.value?.reload()
  if (doc.value?.id === rfqId) quickQuoteRFQ.value = doc.value
  if (compareVisible.value && compareRfqId.value === rfqId) {
    await compareRef.value?.refresh(rfqId)
  }
}

async function onCompareChanged() {
  await formRef.value?.reload()
}

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/rfq')
  } else {
    router.replace('/pur/rfq')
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

async function handleSubmitFromEdit() {
  if (!formRef.value || saving.value) return
  saving.value = true
  try {
    const ok = await formRef.value.handleSubmit()
    if (ok) leaveToList()
  } catch {
    // 取消确认
  } finally {
    saving.value = false
  }
}

async function handleSubmitFromView() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    `确认发布采购询价单「${doc.value.billNo}」？发布后将直接进入询价中，可录入供应商报价。`,
    '发布询价',
  )
  await submitRFQ(doc.value.id)
  ElMessage.success('询价单已发布，进入询价中')
  await formRef.value?.reload()
}

function handleSwitchToEdit() {
  if (!docId.value) return
  void router.replace({ path: route.path, query: { id: docId.value } })
}

async function handlePushPriceList(pushMode: 'new' | 'change') {
  if (!doc.value) return
  const modeLabel = pushMode === 'change' ? '生成价目变更单（已有生效价目表时）' : '沉淀为新采购价目表'
  await ElMessageBox.confirm(`确认将中标结果${modeLabel}？`, '沉淀价目')
  pushing.value = true
  try {
    const res = await pushRFQToPriceList(doc.value.id, { mode: pushMode })
    ElMessage.success(`已生成：${res.createdBillNos.join('、')}`)
    await formRef.value?.reload()
  } finally {
    pushing.value = false
  }
}

async function handlePushOrder() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    `确认将询价单 ${doc.value.billNo || ''} 的中标结果按中标供应商自动拆单生成采购订单草稿？`,
    '下推采购订单',
    { confirmButtonText: '确认下推', cancelButtonText: '取消' },
  )
  pushing.value = true
  try {
    const res = await pushRFQToOrder(doc.value.id)
    ElMessage.success(`已拆单生成采购订单：${res.createdBillNos.join('、')}`)
    await formRef.value?.reload()
  } finally {
    pushing.value = false
  }
}

async function handleClose() {
  if (!doc.value) return
  const awarded = doc.value.rfqStatus === 'awarded'
  const actionLabel = awarded ? '完结' : '终止询价'
  const message = awarded
    ? `确认完结询价单「${doc.value.billNo}」？定标结果将保留，已生成的订单/价目不受影响；未产生下游时可在关闭后重新打开。`
    : `确认终止询价单「${doc.value.billNo}」？终止后将停止询价与定标，可在未产生下游订单或价目前重新打开。`
  const { value } = await ElMessageBox.prompt(message, `${actionLabel} ${doc.value.billNo}`, {
    inputPlaceholder: '请输入原因（可选）',
    confirmButtonText: `确认${actionLabel}`,
    cancelButtonText: '取消',
  })
  await closeRFQ(doc.value.id, value || '')
  ElMessage.success(awarded ? '询价单已完结' : '询价单已终止')
  await formRef.value?.reload()
}

async function handleReopen() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认重新打开询价单「${doc.value.billNo}」？`, '重新打开确认', {
    confirmButtonText: '重新打开',
    cancelButtonText: '取消',
    type: 'warning',
  })
  await reopenRFQ(doc.value.id)
  ElMessage.success('询价单已重新打开')
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认删除草稿询价单 ${doc.value.billNo}？`, '删除确认', { type: 'warning' })
  await deleteRFQ(doc.value.id)
  ElMessage.success('已删除')
  leaveToList()
}

function handleMoreCommand(cmd: string) {
  if (cmd === 'compare' && doc.value) openCompare(doc.value.id)
  else if (cmd === 'pushPriceNew') void handlePushPriceList('new')
  else if (cmd === 'pushPriceChange') void handlePushPriceList('change')
  else if (cmd === 'close') void handleClose()
  else if (cmd === 'reopen') void handleReopen()
  else if (cmd === 'delete') void handleDelete()
}

function handleBack() {
  router.push('/pur/rfq')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前采购询价单有未保存的修改，确认离开？', '离开确认', {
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
    title="采购询价单"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :status="doc ? execMeta : null"
    :closed="Boolean(doc?.closed)"
    :badges="badges"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button text size="small" @click="handleCancelEdit">取消</el-button>
        <el-button size="small" :type="canSubmit ? 'default' : 'primary'" :loading="saving" @click="handleSave">
          保存草稿
        </el-button>
        <el-button v-if="canSubmit" size="small" type="primary" :loading="saving" @click="handleSubmitFromEdit">
          发布询价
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
              <el-dropdown-item v-if="canQuoteCurrent && hasPerm('pur:rfq:award')" command="compare">
                {{ isAwardRejected ? '重新定标' : '比价定标' }}
              </el-dropdown-item>
              <el-dropdown-item v-if="canPushPriceList" command="pushPriceNew">沉淀为新价目表</el-dropdown-item>
              <el-dropdown-item v-if="canPushPriceList" command="pushPriceChange">生成价目变更单</el-dropdown-item>
              <el-dropdown-item v-if="canClose" command="close" divided>
                {{ doc.rfqStatus === 'awarded' ? '完结询价单' : '终止询价' }}
              </el-dropdown-item>
              <el-dropdown-item v-if="canReopen" command="reopen">重新打开</el-dropdown-item>
              <el-dropdown-item v-if="canDelete" command="delete" divided class="!text-red-600">
                删除单据
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>

        <el-button
          v-if="isEditableStatus && hasPerm('pur:rfq:edit')"
          size="small"
          @click="handleSwitchToEdit"
        >
          编辑
        </el-button>
        <el-button
          v-if="doc.docStatus === 'approved' && !canQuoteCurrent && hasPerm('pur:rfq:award')"
          size="small"
          @click="openCompare(doc.id)"
        >
          {{ doc.rfqStatus === 'awarded' ? '查看比价结果' : '查看定标审批' }}
        </el-button>

        <el-button
          v-if="isEditableStatus && hasPerm('pur:rfq:submit')"
          size="small"
          type="primary"
          @click="handleSubmitFromView"
        >
          发布询价
        </el-button>
        <el-button
          v-else-if="canQuoteCurrent && hasPerm('pur:quote:add')"
          size="small"
          type="primary"
          @click="openQuickQuote(doc.id)"
        >
          录入报价
        </el-button>
        <el-button
          v-else-if="canPushOrder"
          size="small"
          type="primary"
          :loading="pushing"
          @click="handlePushOrder"
        >
          下推采购订单
        </el-button>
      </template>
    </template>

    <RfqForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
      @master-loaded="onMasterLoaded"
      @open-quote="(p) => openQuickQuote(p.rfqId, p.supplierId, p.quoteId)"
    />

    <QuickQuoteDrawer
      v-model="quickQuoteVisible"
      :rfq="quickQuoteRFQ"
      :initial-supplier-id="quickQuoteSupplierId"
      :quote-id="quickQuoteId"
      :items="items"
      :suppliers="suppliers"
      :currencies="currencies"
      :tax-rates="taxRates"
      @saved="onQuickQuoteSaved"
      @go-compare="openCompare"
    />

    <CompareDrawer
      ref="compareRef"
      v-model="compareVisible"
      :rfq-id="compareRfqId"
      @open-quote="(id) => openQuickQuote(id)"
      @changed="onCompareChanged"
    />
  </DocFormPage>
</template>
