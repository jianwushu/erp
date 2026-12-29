<script setup lang="ts">
/**
 * 领用申请单专属新建 / 编辑 / 查看页（/inv/requisition/edit）。
 * 风格 A+：顶栏面包屑 + 主次/更多动作分层 + 审批撤回 + 下推发料。
 */
import { computed, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { useTabActions } from '@/kernel'
import {
  confirmWithdrawWorkflow,
  DocActionBar,
  DocFormPage,
  DocTraceDrawer,
  toRfc3339Date,
  unifiedStatusMeta,
  type DocActionItem,
  type DocActionMoreGroup,
  type DocFormPageStatusType,
} from '@/erp-kit'
import {
  closeInvRequisition,
  deleteInvRequisition,
  formatQty,
  getInvOptions,
  pushInvRequisitionToOtherOut,
  reopenInvRequisition,
  submitInvRequisition,
  todayStr,
  toNumber,
  unauditInvRequisition,
  type InvRequisition,
  type InvWarehouseOption,
} from '@/modules/erp/inv/api'
import RequisitionForm from '../form.vue'
import { buildRequisitionFormTourSteps, INV_REQUISITION_FORM_TOUR_KEY } from '../tour'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const closeRouteTab = useTabActions()?.closeRouteTab ?? null

const docId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!docId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const doc = ref<InvRequisition | null>(null)
const formRef = ref<InstanceType<typeof RequisitionForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'inv:requisition:add'
      : mode.value === 'edit'
        ? 'inv:requisition:edit'
        : 'inv:requisition:list'
  if (hasPerm(perm)) return true
  ElMessage.warning(t('inv.requisition.errNoPerm', { action: mode.value }))
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      void router.replace('/inv/requisition')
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

const isEditableStatus = computed(
  () => !!doc.value && (doc.value.status === 'draft' || doc.value.status === 'rejected') && !doc.value.closed,
)

const canSubmit = computed(
  () =>
    (mode.value === 'create' || (mode.value === 'edit' && isEditableStatus.value)) &&
    hasPerm('inv:requisition:submit'),
)

const canPush = computed(
  () =>
    !!doc.value &&
    (doc.value.status === 'approved' || doc.value.status === 'in_progress') &&
    !doc.value.closed &&
    toNumber(doc.value.remainQty) > 0 &&
    hasPerm('inv:requisition:push'),
)

const canClose = computed(
  () =>
    !!doc.value &&
    (doc.value.status === 'approved' || doc.value.status === 'in_progress') &&
    !doc.value.closed &&
    hasPerm('inv:requisition:close'),
)

const canUnaudit = computed(
  () =>
    !!doc.value &&
    doc.value.status === 'approved' &&
    (doc.value.execStatus || 'none') === 'none' &&
    Number(doc.value.linkedQty || 0) <= 0 &&
    hasPerm('inv:requisition:unaudit'),
)

const canDelete = computed(
  () =>
    !!doc.value &&
    (doc.value.status === 'draft' || doc.value.status === 'rejected') &&
    hasPerm('inv:requisition:remove'),
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/inv/requisition')
  } else {
    void router.replace('/inv/requisition')
  }
}

async function handleSave(andSubmit = false) {
  if (!formRef.value) return
  saving.value = true
  try {
    const saved = await formRef.value.save(andSubmit)
    if (saved?.id) {
      leavingAfterSave = true
      try {
        await router.replace({ path: '/inv/requisition/edit', query: { id: saved.id, mode: 'view' } })
      } finally {
        leavingAfterSave = false
      }
    }
  } finally {
    saving.value = false
  }
}

async function handleSubmitExisting() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    t('inv.requisition.submitConfirm', { billNo: doc.value.billNo }),
    t('inv.requisition.submitConfirmTitle'),
    { type: 'warning' },
  )
  const res = await submitInvRequisition(doc.value.id)
  ElMessage.success(t(res.docStatus === 'pending' ? 'inv.requisition.submitPending' : 'inv.requisition.submitAutoApproved'))
  await formRef.value?.reload()
}

async function handleWithdraw() {
  if (!doc.value) return
  const ok = await confirmWithdrawWorkflow(doc.value.wfInstanceId || '', doc.value.billNo)
  if (ok) await formRef.value?.reload()
}

async function handleUnaudit() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    t('inv.requisition.unauditConfirm', { billNo: doc.value.billNo }),
    t('inv.requisition.unauditConfirmTitle'),
    { type: 'warning' },
  )
  await unauditInvRequisition(doc.value.id)
  ElMessage.success(t('inv.requisition.unauditSuccess'))
  await formRef.value?.reload()
}

async function handleClose() {
  if (!doc.value) return
  const { value } = await ElMessageBox.prompt(
    t('inv.requisition.closeConfirm'),
    t('inv.requisition.closeConfirmTitle'),
    {
      inputPlaceholder: t('inv.requisition.closeReasonPlaceholder'),
      type: 'warning',
    },
  )
  await closeInvRequisition(doc.value.id, { reason: value || '' })
  ElMessage.success(t('inv.requisition.closedSuccess'))
  await formRef.value?.reload()
}

async function handleReopen() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    t('inv.requisition.reopenConfirm', { billNo: doc.value.billNo }),
    t('inv.requisition.reopenConfirmTitle'),
    { type: 'warning' },
  )
  await reopenInvRequisition(doc.value.id)
  ElMessage.success(t('inv.requisition.reopenedSuccess'))
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    t('inv.requisition.deleteConfirm', { billNo: doc.value.billNo }),
    t('inv.requisition.deleteConfirmTitle'),
    { type: 'warning' },
  )
  await deleteInvRequisition(doc.value.id)
  ElMessage.success(t('inv.requisition.deleteSuccess'))
  leaveToList()
}

// ==================== 下推发料弹窗 ====================
interface PushLineRow {
  srcLineId: string
  lineNo: number
  itemCode: string
  itemName: string
  unitName: string
  remainQty: number
  qty: string
}

const pushVisible = ref(false)
const pushing = ref(false)
const pushWarehouses = ref<InvWarehouseOption[]>([])
const pushForm = reactive({
  warehouseId: '',
  billDate: todayStr(),
  remark: '',
  lines: [] as PushLineRow[],
})

async function openPushDialog() {
  if (!doc.value) return
  const invOpt = await getInvOptions({ include: ['warehouses'] }).catch(() => ({ warehouses: [] }))
  pushWarehouses.value = invOpt.warehouses || []
  const preferredWh = doc.value.warehouseId && pushWarehouses.value.some((w) => w.id === doc.value?.warehouseId)
    ? doc.value.warehouseId
    : pushWarehouses.value[0]?.id || ''
  pushForm.warehouseId = preferredWh
  pushForm.billDate = todayStr()
  pushForm.remark = t('inv.requisition.pushRemarkDefault', { billNo: doc.value.billNo })
  pushForm.lines = (doc.value.items || [])
    .filter((it) => !it.closed && toNumber(it.remainQty) > 0)
    .map((it) => ({
      srcLineId: it.id || '',
      lineNo: it.lineNo || 0,
      itemCode: it.itemCode || '',
      itemName: it.itemName || '',
      unitName: it.unitName || '',
      remainQty: toNumber(it.remainQty),
      qty: String(toNumber(it.remainQty)),
    }))
  pushVisible.value = true
}

async function handlePushConfirm() {
  if (!doc.value) return
  if (!pushForm.warehouseId) {
    ElMessage.warning(t('inv.requisition.pushWarehouseRequired'))
    return
  }
  const chosen = pushForm.lines
    .filter((l) => toNumber(l.qty) > 0)
    .map((l) => ({ srcLineId: l.srcLineId, qty: String(l.qty) }))
  if (!chosen.length) {
    ElMessage.warning(t('inv.requisition.pushNoLineSelected'))
    return
  }
  pushing.value = true
  try {
    const outDoc = await pushInvRequisitionToOtherOut(doc.value.id, {
      warehouseId: pushForm.warehouseId,
      billDate: toRfc3339Date(pushForm.billDate) || undefined,
      remark: pushForm.remark,
      lines: chosen,
    })
    pushVisible.value = false
    ElMessage.success(t('inv.requisition.pushSuccess', { billNo: outDoc?.billNo || '' }))
    void router.push(outDoc?.id ? { path: '/inv/other-out/edit', query: { id: outDoc.id } } : { path: '/inv/other-out' })
  } finally {
    pushing.value = false
  }
}

// ==================== 追溯 ====================
const traceVisible = ref(false)

// ==================== 操作栏动作 ====================
const secondaryAction = computed<DocActionItem | null>(() => {
  if (mode.value !== 'view') {
    return {
      key: 'save',
      label: t('inv.requisition.btnSaveDraft'),
      loading: saving.value,
    }
  }
  if (isEditableStatus.value && hasPerm('inv:requisition:edit')) {
    return { key: 'edit', label: t('inv.requisition.btnEdit') }
  }
  if (hasPerm('bill:trace:view')) {
    return { key: 'trace', label: t('inv.requisition.btnTrace') }
  }
  return null
})

const primaryAction = computed<DocActionItem | null>(() => {
  if (mode.value !== 'view') {
    if (canSubmit.value) {
      return {
        key: 'saveSubmit',
        label: t('inv.requisition.btnSaveAndSubmit'),
        loading: saving.value,
      }
    }
    return null
  }
  if (isEditableStatus.value && hasPerm('inv:requisition:submit')) {
    return { key: 'submit', label: t('inv.requisition.btnSubmit') }
  }
  if (doc.value?.status === 'pending' && doc.value?.wfInstanceId && hasPerm('workflow:instance:withdraw')) {
    return { key: 'withdraw', label: t('inv.requisition.btnWithdraw') }
  }
  if (canPush.value) {
    return { key: 'push', label: t('inv.requisition.btnPushOut') }
  }
  return null
})

const moreGroups = computed<DocActionMoreGroup[]>(() => {
  if (mode.value !== 'view' || !doc.value) return []
  const stateItems: DocActionItem[] = []
  if (canUnaudit.value) {
    stateItems.push({ key: 'unaudit', label: t('inv.requisition.btnUnaudit') })
  }
  if (canClose.value) {
    stateItems.push({ key: 'close', label: t('inv.requisition.btnClose') })
  }
  if (doc.value.status === 'closed' && hasPerm('inv:requisition:reopen')) {
    stateItems.push({ key: 'reopen', label: t('inv.requisition.btnReopen') })
  }
  const dangerItems: DocActionItem[] = []
  if (canDelete.value) {
    dangerItems.push({ key: 'delete', label: t('inv.requisition.btnDelete'), danger: true })
  }
  const groups: DocActionMoreGroup[] = []
  if (stateItems.length) groups.push({ items: stateItems })
  if (dangerItems.length) groups.push({ items: dangerItems })
  return groups
})

function handleAction(key: string) {
  switch (key) {
    case 'save':
      void handleSave(false)
      break
    case 'saveSubmit':
      void handleSave(true)
      break
    case 'edit':
      void router.replace({ path: '/inv/requisition/edit', query: { id: docId.value } })
      break
    case 'submit':
      void handleSubmitExisting()
      break
    case 'withdraw':
      void handleWithdraw()
      break
    case 'push':
      void openPushDialog()
      break
    case 'trace':
      traceVisible.value = true
      break
    case 'unaudit':
      void handleUnaudit()
      break
    case 'close':
      void handleClose()
      break
    case 'reopen':
      void handleReopen()
      break
    case 'delete':
      void handleDelete()
      break
  }
}

onBeforeRouteLeave(async () => {
  if (leavingAfterSave || !formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('inv.requisition.discardText'), t('inv.requisition.discardTitle'), {
      type: 'warning',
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
    :title="t('inv.requisition.docName')"
    :mode="mode"
    :bill-no="doc?.billNo"
    :status="doc ? statusMeta : undefined"
    :dirty="dirty"
    :loading="loading"
    :tour-key="INV_REQUISITION_FORM_TOUR_KEY"
    :tour-steps="(ctx) => buildRequisitionFormTourSteps(t, ctx)"
    @back="leaveToList"
  >
    <template #actions>
      <DocActionBar
        :secondary="secondaryAction"
        :primary="primaryAction"
        :more-groups="moreGroups"
        @action="handleAction"
      />
    </template>

    <RequisitionForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />

    <!-- 下推其他出库单弹窗 -->
    <el-dialog v-model="pushVisible" :title="t('inv.requisition.pushDialogTitle')" width="720px" destroy-on-close>
      <el-form label-width="96px">
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item :label="t('inv.requisition.pushWarehouse')" required>
              <el-select
                v-model="pushForm.warehouseId"
                :placeholder="t('inv.requisition.pushWarehousePlaceholder')"
                filterable
                style="width: 100%"
              >
                <el-option v-for="w in pushWarehouses" :key="w.id" :label="`${w.whCode} · ${w.whName}`" :value="w.id" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item :label="t('inv.requisition.pushBillDate')">
              <el-date-picker
                v-model="pushForm.billDate"
                type="date"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item :label="t('inv.requisition.pushRemark')">
          <el-input v-model="pushForm.remark" />
        </el-form-item>
      </el-form>

      <div style="margin: 4px 0 8px; color: var(--el-text-color-secondary); font-size: 12px">
        {{ t('inv.requisition.pushLinesTip') }}
      </div>

      <el-table :data="pushForm.lines" border size="small" max-height="280">
        <el-table-column prop="lineNo" label="#" width="48" align="center" />
        <el-table-column prop="itemCode" :label="t('inv.requisition.colItem')" min-width="180">
          <template #default="{ row }">{{ row.itemCode }} · {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column prop="unitName" :label="t('inv.requisition.colUnit')" width="70" align="center" />
        <el-table-column prop="remainQty" :label="t('inv.requisition.pushColRemain')" width="95" align="right">
          <template #default="{ row }">{{ formatQty(row.remainQty) }}</template>
        </el-table-column>
        <el-table-column :label="t('inv.requisition.pushColThisQty')" width="140">
          <template #default="{ row }">
            <el-input-number
              v-model="row.qty"
              :min="0"
              :max="row.remainQty"
              :precision="4"
              :controls="false"
              size="small"
              style="width: 100%"
            />
          </template>
        </el-table-column>
      </el-table>

      <template #footer>
        <el-button @click="pushVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="pushing" @click="handlePushConfirm">
          {{ t('inv.requisition.btnPushOut') }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 全链路追溯抽屉 -->
    <DocTraceDrawer
      v-if="docId"
      v-model="traceVisible"
      bill-type="inv_requisition"
      :bill-id="docId"
    />
  </DocFormPage>
</template>
