<script setup lang="ts">
/**
 * 采购订单变更专属页面（/pur/order-change/edit 新建，支持 ?orderId=xxx 预填；?id=xxx 一律按查看）。
 * 风格 A+：顶栏未保存指示、源单胶囊、主/更多操作分层。
 */
import { computed, inject, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, type DocFormPageSourceRef } from '@/erp-kit'
import OrderChangeForm from '../form.vue'
import { deleteOrderChange, type PurOrderChange } from '../../../api'

const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const docId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const prefillOrderId = computed(() => (typeof route.query.orderId === 'string' ? route.query.orderId : ''))
const mode = computed<'create' | 'view'>(() => (docId.value ? 'view' : 'create'))

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const doc = ref<PurOrderChange | null>(null)
const formRef = ref<InstanceType<typeof OrderChangeForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm = mode.value === 'create' ? 'pur:order_change:add' : 'pur:order_change:list'
  if (hasPerm(perm)) return true
  ElMessage.warning(`当前角色无采购订单变更${mode.value === 'create' ? '新增' : '查看'}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/order-change')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const no = doc.value?.orderBillNo
  if (!no) return null
  return {
    label: '原采购订单',
    billNo: no,
    onClick: () => router.push({ path: '/pur/order', query: { billNo: no } }),
  }
})

const canSubmit = computed(
  () =>
    mode.value === 'view' &&
    !!doc.value &&
    (doc.value.docStatus === 'draft' || doc.value.docStatus === 'rejected') &&
    hasPerm('pur:order_change:submit'),
)

const canDelete = computed(
  () => mode.value === 'view' && !!doc.value && doc.value.docStatus === 'draft' && hasPerm('pur:order_change:remove'),
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/order-change')
  } else {
    router.replace('/pur/order-change')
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
  } catch {
    // 用户取消提交确认，留在当前页
  } finally {
    saving.value = false
  }
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认删除采购订单变更单草稿「${doc.value.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteOrderChange(doc.value.id)
  ElMessage.success('已删除')
  leaveToList()
}

function handleBack() {
  router.push('/pur/order-change')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前采购订单变更有未保存的修改，确认离开？', '离开确认', {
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
    title="采购订单变更单"
    :mode="mode"
    :loading="loading"
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
    :change-label="doc ? `第 ${doc.changeSeq} 次变更` : ''"
    change-tag-type="warning"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button text size="small" @click="handleBack">取消</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存草稿</el-button>
      </template>
      <template v-else-if="doc">
        <el-dropdown v-if="canDelete" trigger="click" @command="(c: string) => c === 'delete' && handleDelete()">
          <el-button size="small">
            <span>更多</span>
            <el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item command="delete" class="!text-red-600">删除单据</el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
        <el-button v-if="canSubmit" size="small" type="primary" :loading="saving" @click="handleSubmit">
          提交审批
        </el-button>
      </template>
    </template>
    <OrderChangeForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      :prefill-order-id="prefillOrderId"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />
  </DocFormPage>
</template>
