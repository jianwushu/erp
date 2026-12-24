<script setup lang="ts">
/**
 * 采购入库单专属页面（/pur/receipt/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏未保存指示、源单胶囊、主/次/更多三段式动作。
 */
import { computed, inject, onMounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocFormPage,
  type DocFormPageBadge,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
} from '@/erp-kit'
import ReceiptForm from '../form.vue'
import {
  auditReceipt,
  deleteReceipt,
  listPurOrgOptions,
  metaOf,
  pushReceiptToReturn,
  SOURCE_CHANNEL_OPTIONS,
  todayStr,
  unauditReceipt,
  type PurReceipt,
} from '../../../api'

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
const doc = ref<PurReceipt | null>(null)
const formRef = ref<InstanceType<typeof ReceiptForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'pur:receipt:add' : mode.value === 'edit' ? 'pur:receipt:edit' : 'pur:receipt:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? '新增' : mode.value === 'edit' ? '编辑' : '查看'
  ElMessage.warning(`当前角色无采购入库单${label}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/receipt')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

onMounted(() => {
  void listPurOrgOptions().catch(() => null)
})

const RECEIPT_RETURN_STATUS_META: Record<string, { label: string; tagType: DocFormPageStatusType }> = {
  partial: { label: '退料：部分退料', tagType: 'teal' },
  done: { label: '退料：已退料', tagType: 'success' },
}

const execStatusMeta = computed(() => {
  if (!doc.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  return RECEIPT_RETURN_STATUS_META[doc.value.execStatus || ''] || { label: '', tagType: 'info' as DocFormPageStatusType }
})

const badges = computed<DocFormPageBadge[]>(() => {
  const arr: DocFormPageBadge[] = []
  if (doc.value?.purchaseMode === 'sporadic') {
    arr.push({ label: '零散采购', type: 'warning' })
  }
  if (doc.value?.onTimeDelivery === true) {
    arr.push({ label: '准时交货', type: 'success' })
  } else if (doc.value?.onTimeDelivery === false) {
    arr.push({ label: '逾期交货', type: 'danger' })
  }
  return arr
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const d = doc.value
  if (!d) return null
  if (d.receiveBillNo) {
    return {
      label: '采购收料单',
      billNo: d.receiveBillNo,
      sourceLabel: metaOf(SOURCE_CHANNEL_OPTIONS, d.sourceChannel || 'push').label,
      onClick: () => router.push({ path: '/pur/receive', query: { billNo: d.receiveBillNo } }),
    }
  }
  if (d.orderBillNo) {
    return {
      label: '采购订单',
      billNo: d.orderBillNo,
      sourceLabel: metaOf(SOURCE_CHANNEL_OPTIONS, d.sourceChannel || 'push').label,
      onClick: () => router.push({ path: '/pur/order', query: { billNo: d.orderBillNo } }),
    }
  }
  return null
})

const canEdit = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.docStatus === 'draft' && hasPerm('pur:receipt:edit'),
)

const canAudit = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.docStatus === 'draft' && hasPerm('pur:receipt:audit'),
)

const canPushReturn = computed(
  () =>
    mode.value === 'view' &&
    !!doc.value &&
    doc.value.docStatus === 'approved' &&
    Number(doc.value.remainQty || 0) > 0 &&
    hasPerm('pur:receipt:push'),
)

const canUnaudit = computed(
  () =>
    mode.value === 'view' &&
    !!doc.value &&
    doc.value.docStatus === 'approved' &&
    doc.value.execStatus === 'none' &&
    hasPerm('pur:receipt:unaudit'),
)

const canDelete = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.docStatus === 'draft' && hasPerm('pur:receipt:remove'),
)

const hasMoreActions = computed(() => canUnaudit.value || canDelete.value)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/receipt')
  } else {
    router.replace('/pur/receipt')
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

function handleSwitchEdit() {
  router.replace({ path: route.path, query: { id: docId.value } })
}

async function handleAudit() {
  if (!doc.value) return
  await ElMessageBox.confirm(
    `确认审核采购入库单「${doc.value.billNo}」？审核将立即过账增加库存并反写采购订单。`,
    '审核过账确认',
  )
  await auditReceipt(doc.value.id)
  ElMessage.success('审核过账成功')
  await formRef.value?.reload()
}

async function handleUnaudit() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认反审核采购入库单「${doc.value.billNo}」？将自动红字冲销库存流水。`, '反审核确认', {
    type: 'warning',
  })
  await unauditReceipt(doc.value.id)
  ElMessage.success('已反审核冲销')
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认删除采购入库单草稿「${doc.value.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteReceipt(doc.value.id)
  ElMessage.success('已删除')
  leaveToList()
}

// 下推采购退料单
const retDialogVisible = ref(false)
const pushingRet = ref(false)
const retForm = reactive({
  billDate: todayStr(),
  returnReason: '',
  isQualityIssue: false,
})

function openPushReturn() {
  if (!doc.value) return
  retForm.billDate = todayStr()
  retForm.returnReason = ''
  retForm.isQualityIssue = false
  retDialogVisible.value = true
}

async function confirmPushReturn() {
  if (!doc.value) return
  pushingRet.value = true
  try {
    const prt = await pushReceiptToReturn(doc.value.id, {
      billDate: `${retForm.billDate}T00:00:00Z`,
      returnReason: retForm.returnReason,
      isQualityIssue: retForm.isQualityIssue,
    })
    ElMessage.success(`已生成采购退料单草稿：${prt.billNo}`)
    retDialogVisible.value = false
    await formRef.value?.reload()
    router.push({ path: '/pur/return/edit', query: { id: prt.id } })
  } finally {
    pushingRet.value = false
  }
}

function handleMoreCommand(cmd: string) {
  if (cmd === 'unaudit') void handleUnaudit()
  else if (cmd === 'delete') void handleDelete()
}

function handleBack() {
  router.push('/pur/receipt')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前采购入库单有未保存的修改，确认离开？', '离开确认', {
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
    title="采购入库单"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
    :sub-status="execStatusMeta"
    :badges="badges"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button text size="small" @click="handleCancelEdit">取消</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存草稿</el-button>
      </template>

      <template v-else-if="doc">
        <el-dropdown v-if="hasMoreActions" trigger="click" @command="handleMoreCommand">
          <el-button size="small">
            <span>更多</span>
            <el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-if="canUnaudit" command="unaudit">反审核</el-dropdown-item>
              <el-dropdown-item v-if="canDelete" command="delete" :divided="canUnaudit" class="!text-red-600">
                删除单据
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>

        <el-button v-if="canEdit" size="small" @click="handleSwitchEdit">编辑</el-button>
        <el-button v-if="canAudit" size="small" type="primary" @click="handleAudit">审核过账</el-button>
        <el-button v-else-if="canPushReturn" size="small" type="primary" @click="openPushReturn">下推退料</el-button>
      </template>
    </template>

    <ReceiptForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />

    <el-dialog v-model="retDialogVisible" title="下推采购退料单" width="460px" destroy-on-close>
      <el-form :model="retForm" label-width="95px">
        <el-form-item label="原入库单">
          <el-input :model-value="doc?.billNo" disabled />
        </el-form-item>
        <el-form-item label="退料日期">
          <el-date-picker v-model="retForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </el-form-item>
        <el-form-item label="质量问题退货">
          <el-switch v-model="retForm.isQualityIssue" active-text="是" inactive-text="否" />
        </el-form-item>
        <el-form-item label="退料原因">
          <el-input v-model="retForm.returnReason" type="textarea" :rows="2" placeholder="可选，如：来料不良 / 多发退回" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="retDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="pushingRet" @click="confirmPushReturn">生成退料单</el-button>
      </template>
    </el-dialog>
  </DocFormPage>
</template>
