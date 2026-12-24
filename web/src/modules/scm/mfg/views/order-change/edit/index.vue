<script setup lang="ts">
/**
 * 生产订单变更单专属新建/查看页：
 * - /mfg/order-change/edit                     → 新建（mfg:order_change:add，支持 ?moId= / ?orderId= 预填）
 * - /mfg/order-change/edit?id=xxx(&mode=view)  → 查看（mfg:order_change:list，有 id 一律按 view）
 * 风格 A+：顶栏源单胶囊、未保存指示、主/次/更多三段式操作。
 */
import { computed, inject, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, type DocFormPageSourceRef } from '@/erp-kit'
import OrderChangeForm from '../form.vue'
import { auditMfgOrderChange, deleteMfgOrderChange, type MfgOrderChange } from '../../../api'

const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const docId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const prefillMoId = computed(() => {
  if (typeof route.query.moId === 'string' && route.query.moId) return route.query.moId
  if (typeof route.query.orderId === 'string' && route.query.orderId) return route.query.orderId
  return ''
})
const mode = computed<'create' | 'view'>(() => (docId.value ? 'view' : 'create'))

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const currentDetail = ref<MfgOrderChange | null>(null)
const formRef = ref<InstanceType<typeof OrderChangeForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'mfg:order_change:add' : 'mfg:order_change:list'
  if (hasPerm(perm)) return true
  ElMessage.warning(`当前角色无生产订单变更单${mode.value === 'create' ? '新增' : '查看'}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/mfg/order-change')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const d = currentDetail.value
  if (!d?.orderBillNo) return null
  return {
    label: '生产订单',
    billNo: d.orderBillNo,
    onClick: () => {
      if (d.orderId) {
        router.push({ path: '/mfg/order/edit', query: { id: d.orderId, mode: 'view' } })
      } else {
        router.push({ path: '/mfg/order', query: { billNo: d.orderBillNo } })
      }
    },
  }
})

const canAuditInView = computed(
  () => mode.value === 'view' && currentDetail.value?.docStatus === 'draft' && hasPerm('mfg:order_change:audit'),
)
const canDeleteInView = computed(
  () => mode.value === 'view' && currentDetail.value?.docStatus === 'draft' && hasPerm('mfg:order_change:remove'),
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/mfg/order-change')
  } else {
    router.replace('/mfg/order-change')
  }
}

async function handleCancelCreate() {
  if (formRef.value?.isDirty()) {
    try {
      await ElMessageBox.confirm('当前有未保存的修改，确定放弃并返回吗？', '放弃修改', {
        type: 'warning',
        confirmButtonText: '放弃修改',
        cancelButtonText: '继续编辑',
      })
    } catch {
      return
    }
  }
  dirty.value = false
  leaveToList()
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

async function handleAudit() {
  if (!currentDetail.value) return
  await ElMessageBox.confirm(
    `确认审核生产订单变更单「${currentDetail.value.billNo}」？审核后将原子更新原工单「${currentDetail.value.orderBillNo}」产量与 BOM，并重新对齐库存预扣。`,
    '审核确认',
    { type: 'warning' },
  )
  await auditMfgOrderChange(currentDetail.value.id)
  ElMessage.success('变更单已审核生效')
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!currentDetail.value) return
  await ElMessageBox.confirm(`确认删除草稿变更单「${currentDetail.value.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteMfgOrderChange(currentDetail.value.id)
  ElMessage.success('已删除')
  leaveToList()
}

function handleSaved(saved: MfgOrderChange | null) {
  leavingAfterSave = true
  dirty.value = false
  if (saved) currentDetail.value = saved
}

function handleBack() {
  leaveToList()
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前生产订单变更单有未保存的修改，确认离开？', '离开确认', {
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
    :title="mode === 'create' ? '发起生产订单变更' : '生产订单变更单'"
    :mode="mode"
    :loading="loading"
    :bill-no="currentDetail?.billNo || ''"
    :doc-status="currentDetail?.docStatus || ''"
    :change-label="currentDetail ? `第 ${currentDetail.changeSeq} 次变更` : ''"
    change-tag-type="warning"
    :dirty="dirty"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode === 'create'">
        <el-button size="small" @click="handleCancelCreate">取消</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
      </template>
      <template v-else>
        <el-button v-if="canAuditInView" size="small" type="primary" @click="handleAudit">直审</el-button>
        <el-dropdown v-if="canDeleteInView" trigger="click" @command="(cmd: string) => cmd === 'delete' && handleDelete()">
          <el-button size="small">
            更多<el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item command="delete" class="!text-red-600">删除草稿</el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </template>
    </template>

    <OrderChangeForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      :prefill-mo-id="prefillMoId"
      @loaded="currentDetail = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
  </DocFormPage>
</template>
