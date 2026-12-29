<script setup lang="ts">
/**
 * 采购收料单专属页面（/pur/receive/edit 新建；?purchaseMode=sporadic 快捷新建零散采购；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏未保存指示、源单胶囊、主/次/更多三段式动作。
 */
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocActionBar,
  DocFormPage,
  SplitMergeWorkbench,
  unifiedStatusMeta,
  type DocActionItem,
  type DocActionMoreGroup,
  type DocFormPageBadge,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
  type WorkbenchSourceLine,
  type WorkbenchTargetPayload,
} from '@/erp-kit'
import { pickDefaultWarehouse } from '@/modules/erp/mdm/api'
import ReceiveForm from '../form.vue'
import { useTabActions } from '@/kernel'
import {
  auditReceive,
  batchPushReceivesToReceipts,
  deleteReceive,
  listPurOrgOptions,
  metaOf,
  pushReceiveToReceipt,
  SOURCE_CHANNEL_OPTIONS,
  todayStr,
  unauditReceive,
  type PurReceive,
  type PurWarehouseOption,
} from '@/modules/erp/pur/api'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const closeRouteTab = useTabActions()?.closeRouteTab ?? null

const docId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const initialPurchaseMode = computed<'formal' | 'sporadic'>(() =>
  route.query.purchaseMode === 'sporadic' || route.query.mode === 'sporadic' ? 'sporadic' : 'formal',
)
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!docId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const doc = ref<PurReceive | null>(null)
const formRef = ref<InstanceType<typeof ReceiveForm> | null>(null)
const warehouses = ref<PurWarehouseOption[]>([])
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'pur:receive:add' : mode.value === 'edit' ? 'pur:receive:edit' : 'pur:receive:list'
  if (hasPerm(perm)) return true
  const action = mode.value === 'create' ? t('pur.common.actions.add') : mode.value === 'edit' ? t('pur.common.actions.edit') : t('pur.common.actions.view')
  ElMessage.warning(t('pur.common.messages.noPerm', { doc: t('pur.receive.docName'), action }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/receive')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

async function ensureWarehouses(): Promise<PurWarehouseOption[]> {
  if (warehouses.value.length > 0) return warehouses.value
  const orgRes = await listPurOrgOptions(['warehouses']).catch(() => ({ warehouses: [] as PurWarehouseOption[] }))
  warehouses.value = orgRes?.warehouses || []
  return warehouses.value
}

const statusMeta = computed(() => {
  if (!doc.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const m = unifiedStatusMeta(doc.value.status || doc.value.docStatus, doc.value.statusLabel, doc.value.statusTag)
  const tagType: DocFormPageStatusType = doc.value.status === 'in_progress' ? 'teal' : m.tagType
  return { label: m.label, tagType }
})

const badges = computed<DocFormPageBadge[]>(() => {
  const arr: DocFormPageBadge[] = []
  if (doc.value?.purchaseMode === 'sporadic') {
    arr.push({ label: t('pur.receive.badgeSporadic'), type: 'warning' })
  }
  if (doc.value?.onTimeDelivery === true) {
    arr.push({ label: t('pur.receive.badgeOnTime'), type: 'success' })
  } else if (doc.value?.onTimeDelivery === false) {
    arr.push({ label: t('pur.receive.badgeLate'), type: 'danger' })
  }
  return arr
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const poNo = doc.value?.orderBillNo
  if (!poNo) return null
  return {
    label: t('pur.receive.sourcePoLabel'),
    billNo: poNo,
    sourceLabel: metaOf(SOURCE_CHANNEL_OPTIONS, doc.value?.sourceChannel || 'push').label,
    onClick: () => router.push({ path: '/pur/order', query: { billNo: poNo } }),
  }
})

const isEditable = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.docStatus === 'draft',
)
const canEdit = computed(() => isEditable.value && hasPerm('pur:receive:edit'))
const canAudit = computed(() => isEditable.value && hasPerm('pur:receive:audit'))
const canPushToReceipt = computed(
  () =>
    mode.value === 'view' &&
    !!doc.value &&
    doc.value.docStatus === 'approved' &&
    Number(doc.value.remainStockQty || 0) > 0 &&
    hasPerm('pur:receive:push'),
)
const canUnaudit = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.docStatus === 'approved' && hasPerm('pur:receive:unaudit'),
)
const canDelete = computed(() => isEditable.value && hasPerm('pur:receive:remove'))
const hasMoreActions = computed(() => canUnaudit.value || canDelete.value)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/receive')
  } else {
    router.replace('/pur/receive')
  }
}

async function handleCancelEdit() {
  if (formRef.value?.isDirty()) {
    try {
      await ElMessageBox.confirm(t('pur.common.messages.discardConfirmText'), t('pur.common.messages.discardConfirmTitle'), {
        type: 'warning',
        confirmButtonText: t('pur.common.actions.discardChanges'),
        cancelButtonText: t('pur.common.actions.continueEditing'),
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

function handleSwitchEdit() {
  router.replace({ path: route.path, query: { id: docId.value } })
}

async function handleAudit() {
  if (!doc.value) return
  const nonStockOnly = Number(doc.value.stockQty || 0) <= 0
  const msg = nonStockOnly
    ? t('pur.receive.auditConfirmNonStock', { billNo: doc.value.billNo })
    : t('pur.receive.auditConfirmStock', { billNo: doc.value.billNo })
  await ElMessageBox.confirm(msg, t('pur.receive.actAudit'))
  await auditReceive(doc.value.id)
  ElMessage.success(t('pur.receive.auditSuccess'))
  await formRef.value?.reload()
}

async function handleUnaudit() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.receive.unauditConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.unauditConfirmTitle'), {
    type: 'warning',
  })
  await unauditReceive(doc.value.id)
  ElMessage.success(t('pur.common.messages.unauditSuccess'))
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(t('pur.receive.deleteConfirm', { billNo: doc.value.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteReceive(doc.value.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  leaveToList()
}

// 下推采购入库单弹窗
const pushDialogVisible = ref(false)
const pushingReceipt = ref(false)
const pushForm = reactive({
  billDate: todayStr(),
  warehouseId: '',
  remark: '',
})

async function openPushReceipt() {
  if (!doc.value) return
  const whs = await ensureWarehouses()
  pushForm.billDate = todayStr()
  pushForm.warehouseId = doc.value.warehouseId || pickDefaultWarehouse(whs)?.id || ''
  pushForm.remark = t('pur.receive.pushReceiptRemark', { billNo: doc.value.billNo })
  pushDialogVisible.value = true
}

async function confirmPushReceipt() {
  if (!doc.value) return
  pushingReceipt.value = true
  try {
    const grn = await pushReceiveToReceipt(doc.value.id, {
      billDate: `${pushForm.billDate}T00:00:00Z`,
      warehouseId: pushForm.warehouseId || undefined,
      remark: pushForm.remark,
    })
    ElMessage.success(t('pur.receive.pushedReceiptSuccess', { billNo: grn.billNo }))
    pushDialogVisible.value = false
    await formRef.value?.reload()
    router.push({ path: '/pur/receipt/edit', query: { id: grn.id } })
  } finally {
    pushingReceipt.value = false
  }
}

const wbVisible = ref(false)
const wbSourceLines = ref<WorkbenchSourceLine[]>([])
const wbSubmitting = ref(false)
const batchResultVisible = ref(false)
const batchResultBills = ref<Array<{ id: string; billNo: string; lineCount: number; totalQty: string | number }>>([])

const wbWarehouseOptions = computed(() =>
  warehouses.value.map((w) => ({ id: w.id, label: w.whName })),
)

async function openReceiveDetailWorkbench() {
  if (!doc.value) return
  const whs = await ensureWarehouses()
  const whMap = new Map(whs.map((w) => [w.id, w.whName]))
  const lines: WorkbenchSourceLine[] = []
  for (const it of doc.value.items || []) {
    const rem = Number(it.qty || 0) - Number(it.linkedQty || 0)
    if (!it.id || !it.needStock || rem <= 1e-9) continue
    const whId = it.warehouseId || doc.value.warehouseId || pickDefaultWarehouse(warehouses.value)?.id || undefined
    lines.push({
      srcId: doc.value.id,
      srcBillNo: doc.value.billNo,
      srcLineId: it.id,
      lineNo: it.lineNo ?? 0,
      itemId: it.itemId,
      itemCode: it.itemCode,
      itemName: it.itemName || it.itemCode || it.itemId,
      unitId: it.unitId || '',
      unitName: it.unitName,
      partnerId: doc.value.supplierId || undefined,
      partnerName: doc.value.supplierName || undefined,
      warehouseId: whId,
      warehouseName: whId ? whMap.get(whId) : undefined,
      remainQty: Number(rem.toFixed(6)),
      price: Number(it.price || 0),
      priceWithTax: Number(it.priceWithTax || 0),
      taxRate: Number(it.taxRate || 0),
      remark: it.remark || '',
    })
  }
  if (lines.length === 0) {
    ElMessage.warning(t('erpKit.workbench.noPushableLines'))
    return
  }
  wbSourceLines.value = lines
  wbVisible.value = true
}

async function handleReceiveDetailWorkbenchSubmit(targets: WorkbenchTargetPayload[]) {
  wbSubmitting.value = true
  try {
    const res = await batchPushReceivesToReceipts({
      targets: targets.map((t) => ({
        warehouseId: t.warehouseId || undefined,
        remark: t.remark || undefined,
        items: t.items.map((it) => ({
          itemId: it.itemId,
          unitId: it.unitId,
          qty: String(it.qty),
          price: String(it.price),
          priceWithTax: String(it.priceWithTax),
          taxRate: String(it.taxRate),
          warehouseId: it.warehouseId || undefined,
          batchNo: it.batchNo || undefined,
          remark: it.remark || undefined,
          sources: it.sources.map((s) => ({
            srcId: s.srcId,
            srcLineId: s.srcLineId,
            qty: String(s.qty),
          })),
        })),
      })),
    })
    wbVisible.value = false
    await formRef.value?.reload()
    if (res.bills.length === 1) {
      ElMessage.success(t('erpKit.workbench.draftCreated', { billNo: res.bills[0].billNo }))
      router.push({ path: '/pur/receipt/edit', query: { id: res.bills[0].id } })
    } else if (res.bills.length > 1) {
      batchResultBills.value = res.bills
      batchResultVisible.value = true
    }
  } finally {
    wbSubmitting.value = false
  }
}

const receiveSecondaryAction = computed<DocActionItem | null>(() => {
  if (canEdit.value) return { key: 'edit', label: t('pur.common.actions.edit') }
  return null
})

const receivePrimaryAction = computed<DocActionItem | null>(() => {
  if (canAudit.value) return { key: 'audit', label: t('pur.receive.actAudit') }
  if (canPushToReceipt.value) return { key: 'pushReceipt', label: t('pur.receive.actPushReceipt') }
  return null
})

const receivePushOptions = computed<DocActionItem[]>(() => {
  if (receivePrimaryAction.value?.key !== 'pushReceipt') return []
  return [{ key: 'workbenchReceipt', label: t('pur.workbench.actWorkbenchReceipt') }]
})

const receiveMoreGroups = computed<DocActionMoreGroup[]>(() => {
  const stateItems: DocActionItem[] = []
  if (canUnaudit.value) stateItems.push({ key: 'unaudit', label: t('pur.common.actions.unaudit') })
  const dangerItems: DocActionItem[] = []
  if (canDelete.value) dangerItems.push({ key: 'delete', label: t('pur.common.actions.deleteDoc'), danger: true })
  return [{ items: stateItems }, { items: dangerItems }]
})

function handleReceiveViewBarAction(cmd: string) {
  switch (cmd) {
    case 'edit':
      handleSwitchEdit()
      break
    case 'audit':
      void handleAudit()
      break
    case 'pushReceipt':
      openPushReceipt()
      break
    case 'workbenchReceipt':
      openReceiveDetailWorkbench()
      break
    default:
      handleMoreCommand(cmd)
  }
}

function handleMoreCommand(cmd: string) {
  if (cmd === 'unaudit') void handleUnaudit()
  else if (cmd === 'delete') void handleDelete()
}

function handleBack() {
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/receive')
  } else {
    router.push('/pur/receive')
  }
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('pur.common.messages.leaveConfirmText', { doc: t('pur.receive.docName') }), t('pur.common.messages.leaveConfirmTitle'), {
      type: 'warning',
      confirmButtonText: t('pur.common.actions.leave'),
      cancelButtonText: t('pur.common.actions.stayOnPage'),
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
    :title="initialPurchaseMode === 'sporadic' && !docId ? t('pur.receive.sporadicTitle') : t('pur.receive.docName')"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :status="statusMeta"
    :badges="badges"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button text size="small" @click="handleCancelEdit">{{ t('pur.common.actions.cancel') }}</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">{{ t('pur.common.actions.saveDraft') }}</el-button>
      </template>

      <template v-else-if="doc">
        <DocActionBar
          :secondary="receiveSecondaryAction"
          :primary="receivePrimaryAction"
          :push-options="receivePushOptions"
          :more-groups="receiveMoreGroups"
          :more-label="t('pur.common.actions.more')"
          @action="handleReceiveViewBarAction"
        />
      </template>
    </template>

    <ReceiveForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      :initial-purchase-mode="initialPurchaseMode"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />

    <el-dialog v-model="pushDialogVisible" :title="t('pur.receive.pushDialogTitle')" width="460px" destroy-on-close>
      <el-form :model="pushForm" label-width="90px">
        <el-form-item :label="t('pur.receive.sourceReceiveLabel')">
          <el-input :model-value="doc?.billNo" disabled />
        </el-form-item>
        <el-form-item :label="t('pur.receive.warehouseLabel')">
          <el-select v-model="pushForm.warehouseId" filterable :placeholder="t('pur.receive.warehouseLineOrSpecPlaceholder')" style="width: 100%">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.receive.receiptDateLabel')">
          <el-date-picker v-model="pushForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.remark')">
          <el-input v-model="pushForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pushDialogVisible = false">{{ t('pur.common.actions.cancel') }}</el-button>
        <el-button type="primary" :loading="pushingReceipt" @click="confirmPushReceipt">{{ t('pur.receive.generateBtn') }}</el-button>
      </template>
    </el-dialog>
    <SplitMergeWorkbench
      v-model="wbVisible"
      :title="t('pur.workbench.titleReceiveToReceipt')"
      :target-label="t('pur.workbench.targetReceipt')"
      :partner-label="t('pur.workbench.supplierLabel')"
      :require-partner="true"
      :editable-partner="false"
      :require-warehouse="true"
      :warehouse-options="wbWarehouseOptions"
      :source-lines="wbSourceLines"
      :submitting="wbSubmitting"
      @submit="handleReceiveDetailWorkbenchSubmit"
    />

    <el-dialog v-model="batchResultVisible" :title="t('erpKit.workbench.batchResultTitle')" width="520px">
      <el-table :data="batchResultBills" border size="small">
        <el-table-column prop="billNo" :label="t('erpKit.workbench.colBillNo')" min-width="150" />
        <el-table-column prop="lineCount" :label="t('erpKit.workbench.colLineCount')" width="70" align="center" />
        <el-table-column prop="totalQty" :label="t('erpKit.workbench.colTotalQty')" width="90" align="right" />
        <el-table-column :label="t('erpKit.workbench.colActions')" width="90" align="center">
          <template #default="{ row }">
            <el-button
              link
              type="primary"
              size="small"
              @click="
                batchResultVisible = false;
                router.push({ path: '/pur/receipt/edit', query: { id: row.id } })
              "
            >
              {{ t('erpKit.workbench.goEdit') }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>
      <template #footer>
        <el-button type="primary" @click="batchResultVisible = false">{{ t('erpKit.workbench.close') }}</el-button>
      </template>
    </el-dialog>
  </DocFormPage>
</template>
