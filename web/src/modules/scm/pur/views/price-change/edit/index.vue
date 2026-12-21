<script setup lang="ts">
/**
 * 采购价目变更单专属新建 / 编辑 / 查看页（/pur/price-change/edit）。
 */
import { computed, inject, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, type DocFormPageBadge } from '@/erp-kit'
import {
  PRICE_SCOPE_OPTIONS,
  PRICE_TYPE_OPTIONS,
  deletePriceChange,
  metaOf,
  submitPriceChange,
  type PurPriceChange,
} from '../../../api'
import PriceChangeForm from '../form.vue'

const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const docId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!docId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})
const prefillPriceListId = computed(() =>
  typeof route.query.priceListId === 'string' ? route.query.priceListId : '',
)

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const doc = ref<PurPriceChange | null>(null)
const formRef = ref<InstanceType<typeof PriceChangeForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'pur:price_change:add'
      : mode.value === 'edit'
        ? 'pur:price_change:edit'
        : 'pur:price_change:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? '新增' : mode.value === 'edit' ? '编辑' : '查看'
  ElMessage.warning(`当前角色无采购价目变更单${label}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/price-change')
      return
    }
    allowed.value = true
  },
  { immediate: true },
)

const badges = computed<DocFormPageBadge[]>(() => {
  const d = doc.value
  if (!d) return []
  const list: DocFormPageBadge[] = []
  if (d.scope) {
    list.push({
      label: metaOf(PRICE_SCOPE_OPTIONS, d.scope).label,
      type: d.scope === 'general' ? 'success' : 'primary',
      effect: 'plain',
    })
  }
  if (d.priceType) {
    const pt = metaOf(PRICE_TYPE_OPTIONS, d.priceType)
    list.push({ label: pt.label, type: pt.tagType || 'info', effect: 'light' })
  }
  if (d.changeSeq) {
    list.push({ label: `第 ${d.changeSeq} 次变更`, type: 'warning', effect: 'light' })
  }
  return list
})

const isEditableStatus = computed(
  () => !!doc.value && (doc.value.docStatus === 'draft' || doc.value.docStatus === 'rejected'),
)

const canSubmit = computed(
  () => mode.value === 'edit' && isEditableStatus.value && hasPerm('pur:price_change:submit'),
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/price-change')
  } else {
    router.replace('/pur/price-change')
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
  await ElMessageBox.confirm(`确认提交价目变更单「${doc.value.billNo}」进入审批？`, '提交审批', {
    type: 'info',
  })
  await submitPriceChange(doc.value.id)
  ElMessage.success('已提交审批')
  await formRef.value?.reload()
}

function handleSwitchToEdit() {
  if (!docId.value) return
  void router.replace({ path: route.path, query: { id: docId.value } })
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认删除价目变更单「${doc.value.billNo}」？`, '删除确认', { type: 'warning' })
  await deletePriceChange(doc.value.id)
  ElMessage.success('已删除')
  leaveToList()
}

function handleBack() {
  router.push('/pur/price-change')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前采购价目变更单有未保存的修改，确认离开？', '离开确认', {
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
    title="采购价目变更单"
    :mode="mode"
    :loading="loading"
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
    :badges="badges"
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
          v-if="isEditableStatus && hasPerm('pur:price_change:edit')"
          size="small"
          type="primary"
          plain
          @click="handleSwitchToEdit"
        >
          编辑
        </el-button>
        <el-button
          v-if="isEditableStatus"
          v-perm="'pur:price_change:submit'"
          size="small"
          type="primary"
          @click="handleSubmitFromView"
        >
          提交审批
        </el-button>
        <el-button
          v-if="isEditableStatus"
          v-perm="'pur:price_change:remove'"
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

    <PriceChangeForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      :prefill-price-list-id="prefillPriceListId"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
    />
  </DocFormPage>
</template>
