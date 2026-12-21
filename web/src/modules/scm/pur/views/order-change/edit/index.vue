<script setup lang="ts">
/**
 * 采购订单变更专属页面（/pur/order-change/edit 新建，支持 ?orderId=xxx 预填；?id=xxx 一律按查看）。
 * 权限：新建需 pur:order_change:add，查看需 pur:order_change:list。
 */
import { computed, inject, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage } from '@/erp-kit'
import OrderChangeForm from '../form.vue'
import type { PurOrderChange } from '../../../api'

const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const docId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const prefillOrderId = computed(() => (typeof route.query.orderId === 'string' ? route.query.orderId : ''))
const mode = computed<'create' | 'view'>(() => (docId.value ? 'view' : 'create'))

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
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

const canSubmit = computed(
  () =>
    mode.value === 'view' &&
    !!doc.value &&
    (doc.value.docStatus === 'draft' || doc.value.docStatus === 'rejected') &&
    hasPerm('pur:order_change:submit'),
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
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
    :change-label="doc ? `第 ${doc.changeSeq} 次变更` : ''"
    change-tag-type="warning"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        <el-button size="small" @click="handleBack">返回</el-button>
      </template>
      <template v-else>
        <el-button v-if="canSubmit" size="small" type="primary" :loading="saving" @click="handleSubmit">
          提交审批
        </el-button>
        <el-button size="small" @click="handleBack">返回</el-button>
      </template>
    </template>
    <OrderChangeForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      :prefill-order-id="prefillOrderId"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
    />
  </DocFormPage>
</template>
