<script setup lang="ts">
/**
 * 采购退料单专属页面（/pur/return/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏未保存指示、源单胶囊、主/次/更多三段式动作。
 */
import { computed, inject, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocFormPage,
  type DocFormPageBadge,
  type DocFormPageSourceRef,
} from '@/erp-kit'
import ReturnForm from '../form.vue'
import { auditReturn, deleteReturn, unauditReturn, type PurReturn } from '../../../api'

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
const doc = ref<PurReturn | null>(null)
const formRef = ref<InstanceType<typeof ReturnForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'pur:return:add' : mode.value === 'edit' ? 'pur:return:edit' : 'pur:return:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? '新增' : mode.value === 'edit' ? '编辑' : '查看'
  ElMessage.warning(`当前角色无采购退料单${label}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/return')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const badges = computed<DocFormPageBadge[]>(() => {
  if (!doc.value) return []
  return [
    doc.value.isQualityIssue
      ? { label: '质量问题退货', type: 'danger' }
      : { label: '普通退料', type: 'info' },
  ]
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const d = doc.value
  if (!d) return null
  if (d.receiptBillNo) {
    return {
      label: '采购入库单',
      billNo: d.receiptBillNo,
      onClick: () => router.push({ path: '/pur/receipt', query: { billNo: d.receiptBillNo } }),
    }
  }
  if (d.orderBillNo) {
    return {
      label: '采购订单',
      billNo: d.orderBillNo,
      onClick: () => router.push({ path: '/pur/order', query: { billNo: d.orderBillNo } }),
    }
  }
  return null
})

const isDraft = computed(() => mode.value === 'view' && !!doc.value && doc.value.docStatus === 'draft')
const canEdit = computed(() => isDraft.value && hasPerm('pur:return:edit'))
const canAudit = computed(() => isDraft.value && hasPerm('pur:return:audit'))
const canUnaudit = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.docStatus === 'approved' && hasPerm('pur:return:unaudit'),
)
const canDelete = computed(() => isDraft.value && hasPerm('pur:return:remove'))
const hasMoreActions = computed(() => canUnaudit.value || canDelete.value)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/return')
  } else {
    router.replace('/pur/return')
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
  await ElMessageBox.confirm(`确认审核采购退料单「${doc.value.billNo}」？审核后将扣减库存并反写上游单据。`, '审核过账确认')
  await auditReturn(doc.value.id)
  ElMessage.success('审核过账成功')
  await formRef.value?.reload()
}

async function handleUnaudit() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认反审核采购退料单「${doc.value.billNo}」？将自动红字冲销出库流水。`, '反审核确认', {
    type: 'warning',
  })
  await unauditReturn(doc.value.id)
  ElMessage.success('已反审核冲销')
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认删除采购退料单草稿「${doc.value.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteReturn(doc.value.id)
  ElMessage.success('已删除')
  leaveToList()
}

function handleMoreCommand(cmd: string) {
  if (cmd === 'unaudit') void handleUnaudit()
  else if (cmd === 'delete') void handleDelete()
}

function handleBack() {
  router.push('/pur/return')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前采购退料单有未保存的修改，确认离开？', '离开确认', {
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
    title="采购退料单"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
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
      </template>
    </template>

    <ReturnForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />
  </DocFormPage>
</template>
