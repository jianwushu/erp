<script setup lang="ts">
/**
 * 采购申请单专属新建 / 编辑 / 查看页（/pur/requisition/edit）。
 */
import { computed, inject, onMounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, toRfc3339Date, unifiedStatusMeta } from '@/erp-kit'
import {
  addDaysStr,
  closeRequisition,
  deleteRequisition,
  listPurOrgOptions,
  pushRequisitionToOrder,
  reopenRequisition,
  submitRequisition,
  toNumber,
  unauditRequisition,
  type PurRequisition,
  type PurSupplierOption,
} from '../../../api'
import RequisitionForm from '../form.vue'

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
const doc = ref<(PurRequisition & { changed?: boolean; lastChangeBillNo?: string }) | null>(null)
const formRef = ref<InstanceType<typeof RequisitionForm> | null>(null)
const suppliers = ref<PurSupplierOption[]>([])
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'pur:requisition:add'
      : mode.value === 'edit'
        ? 'pur:requisition:edit'
        : 'pur:requisition:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? '新增' : mode.value === 'edit' ? '编辑' : '查看'
  ElMessage.warning(`当前角色无采购申请单${label}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/requisition')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

onMounted(async () => {
  const orgRes = await listPurOrgOptions().catch(() => ({ suppliers: [] }))
  suppliers.value = orgRes?.suppliers || []
})

const statusMeta = computed(() => {
  if (!doc.value) return { label: '', tagType: 'info' as const }
  return unifiedStatusMeta(doc.value.status, doc.value.statusLabel, doc.value.statusTag)
})

const isEditableStatus = computed(
  () => !!doc.value && (doc.value.status === 'draft' || doc.value.status === 'rejected') && !doc.value.closed,
)

const canSubmit = computed(
  () => mode.value === 'edit' && isEditableStatus.value && hasPerm('pur:requisition:submit'),
)

const canPush = computed(
  () =>
    !!doc.value &&
    (doc.value.status === 'approved' || doc.value.status === 'in_progress') &&
    toNumber(doc.value.remainQty) > 0,
)

const canClose = computed(
  () => !!doc.value && (doc.value.status === 'approved' || doc.value.status === 'in_progress'),
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/requisition')
  } else {
    router.replace('/pur/requisition')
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
    `确认提交采购申请单「${doc.value.billNo}」审批？提交后将按审批流规则流转给对应审批人。`,
    '提交审批',
    { type: 'warning' },
  )
  const res = await submitRequisition(doc.value.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  await formRef.value?.reload()
}

function handleSwitchToEdit() {
  if (!docId.value) return
  void router.replace({ path: route.path, query: { id: docId.value } })
}

async function handleUnaudit() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认反审核采购申请单「${doc.value.billNo}」？`, '反审核确认', {
    type: 'warning',
  })
  await unauditRequisition(doc.value.id)
  ElMessage.success('反审核成功')
  await formRef.value?.reload()
}

async function handleClose() {
  if (!doc.value) return
  const { value } = await ElMessageBox.prompt(
    `确认关闭采购申请单「${doc.value.billNo}」？关闭后剩余数量将不可再下推询价或订单，之后可在详情中重新打开。`,
    '关闭确认',
    {
      inputPlaceholder: '请输入关闭原因（可选）',
      confirmButtonText: '确认关闭',
      cancelButtonText: '取消',
      type: 'warning',
    },
  )
  await closeRequisition(doc.value.id, { reason: value || '' })
  ElMessage.success('采购申请单已关闭')
  await formRef.value?.reload()
}

async function handleReopen() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    `确认重新打开采购申请单「${doc.value.billNo}」？重新打开后剩余数量可继续下推询价或订单。`,
    '重新打开确认',
    { confirmButtonText: '重新打开', cancelButtonText: '取消', type: 'warning' },
  )
  await reopenRequisition(doc.value.id)
  ElMessage.success('采购申请单已重新打开')
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认删除草稿采购申请单「${doc.value.billNo}」？`, '删除确认', {
    type: 'warning',
  })
  await deleteRequisition(doc.value.id)
  ElMessage.success('已删除')
  leaveToList()
}

// 下推采购订单弹窗
const pushVisible = ref(false)
const pushing = ref(false)
const pushForm = reactive({
  supplierId: '',
  expectedDate: addDaysStr(7),
  remark: '',
})

function openPushOrder() {
  if (!doc.value) return
  pushForm.supplierId = suppliers.value[0]?.id || ''
  pushForm.expectedDate = addDaysStr(7)
  pushForm.remark = `由采购申请 ${doc.value.billNo} 下推生成`
  pushVisible.value = true
}

async function handlePushOrder() {
  if (!doc.value) return
  if (!pushForm.supplierId) {
    ElMessage.warning('请选择供应商')
    return
  }
  pushing.value = true
  try {
    const po = await pushRequisitionToOrder(doc.value.id, {
      supplierId: pushForm.supplierId,
      expectedDate: toRfc3339Date(pushForm.expectedDate),
      remark: pushForm.remark,
    })
    pushVisible.value = false
    await formRef.value?.reload()
    try {
      await ElMessageBox.confirm(
        `已生成采购订单「${po?.billNo || ''}」，是否立即前往采购订单页面？`,
        '下推成功',
        { confirmButtonText: '前往采购订单', cancelButtonText: '留在当前页', type: 'success' },
      )
      router.push({ path: '/pur/order', query: po?.billNo ? { billNo: po.billNo } : undefined })
    } catch {
      // 留在当前页
    }
  } finally {
    pushing.value = false
  }
}

function handleBack() {
  router.push('/pur/requisition')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前采购申请单有未保存的修改，确认离开？', '离开确认', {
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
    title="采购申请单"
    :mode="mode"
    :loading="loading"
    :bill-no="doc?.billNo || ''"
    :exec-label="doc ? statusMeta.label : ''"
    :exec-tag-type="statusMeta.tagType"
    :change-label="doc?.changed ? `已变更 (${doc.lastChangeBillNo || ''})` : ''"
    change-tag-type="warning"
    :closed="Boolean(doc?.closed)"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        <el-button v-if="canSubmit" size="small" type="primary" plain :loading="saving" @click="handleSubmitFromEdit">
          提交审批
        </el-button>
      </template>
      <template v-else-if="doc">
        <el-button
          v-if="isEditableStatus && hasPerm('pur:requisition:edit')"
          size="small"
          type="primary"
          plain
          @click="handleSwitchToEdit"
        >
          编辑
        </el-button>
        <el-button
          v-if="doc.status === 'draft' || doc.status === 'rejected'"
          v-perm="'pur:requisition:submit'"
          size="small"
          type="primary"
          @click="handleSubmitFromView"
        >
          提交审批
        </el-button>
        <el-button
          v-if="canPush"
          v-perm="'pur:requisition:push'"
          size="small"
          type="success"
          @click="openPushOrder"
        >
          下推订单
        </el-button>
        <el-button
          v-if="doc.status === 'approved' && (doc.execStatus || 'none') === 'none'"
          v-perm="'pur:requisition:unaudit'"
          size="small"
          type="warning"
          plain
          @click="handleUnaudit"
        >
          反审核
        </el-button>
        <el-button
          v-if="canClose"
          v-perm="'pur:requisition:close'"
          size="small"
          type="info"
          plain
          @click="handleClose"
        >
          关闭申请
        </el-button>
        <el-button
          v-if="doc.status === 'closed'"
          v-perm="'pur:requisition:reopen'"
          size="small"
          type="primary"
          plain
          @click="handleReopen"
        >
          重新打开
        </el-button>
        <el-button
          v-if="doc.status === 'draft' || doc.status === 'rejected'"
          v-perm="'pur:requisition:remove'"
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

    <RequisitionForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
    />

    <el-dialog v-model="pushVisible" title="下推生成采购订单" width="500px" destroy-on-close>
      <el-form :model="pushForm" label-width="95px">
        <el-form-item label="来源申请单">
          <el-input :model-value="doc?.billNo" disabled />
        </el-form-item>
        <el-form-item label="需求方信息">
          <el-input
            :model-value="`${doc?.deptName || '未指定部门'} / ${doc?.applicantName || '未指定需求人'}`"
            disabled
          />
          <div class="mt-0.5 text-xs text-gray-400">下推生成的采购订单将自动携带需求部门与需求人信息</div>
        </el-form-item>
        <el-form-item label="供应商" required>
          <el-select v-model="pushForm.supplierId" filterable placeholder="选择供应商" style="width: 100%">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="预计交期">
          <el-date-picker v-model="pushForm.expectedDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="pushForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pushVisible = false">取消</el-button>
        <el-button type="primary" :loading="pushing" @click="handlePushOrder">确认生成采购订单</el-button>
      </template>
    </el-dialog>
  </DocFormPage>
</template>
