<script setup lang="ts">
/**
 * 采购价目变更单专属新建 / 编辑 / 查看页（/pur/price-change/edit）。
 * 风格 A+：顶栏未保存指示、源单胶囊、主/次/更多三段式动作。
 */
import { computed, inject, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, type DocFormPageBadge, type DocFormPageSourceRef } from '@/erp-kit'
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
const dirty = ref(false)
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
  return list
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  if (!doc.value?.priceListId || !doc.value?.priceListBillNo) return null
  return {
    label: '源价目表',
    billNo: doc.value.priceListBillNo,
    onClick: () =>
      router.push({ path: '/pur/price-list/edit', query: { id: doc.value!.priceListId, mode: 'view' } }),
  }
})

const isEditableStatus = computed(
  () => !!doc.value && (doc.value.docStatus === 'draft' || doc.value.docStatus === 'rejected'),
)

const canSubmit = computed(
  () => (mode.value === 'create' || (mode.value === 'edit' && isEditableStatus.value)) && hasPerm('pur:price_change:submit'),
)

const canDelete = computed(
  () => mode.value === 'view' && isEditableStatus.value && hasPerm('pur:price_change:remove'),
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/price-change')
  } else {
    router.replace('/pur/price-change')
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
    :dirty="dirty"
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
    :change-label="doc?.changeSeq ? `第 ${doc.changeSeq} 次变更` : ''"
    change-tag-type="warning"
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
          提交审批
        </el-button>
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

        <el-button
          v-if="isEditableStatus && hasPerm('pur:price_change:edit')"
          size="small"
          @click="handleSwitchToEdit"
        >
          编辑
        </el-button>
        <el-button
          v-if="isEditableStatus && hasPerm('pur:price_change:submit')"
          size="small"
          type="primary"
          @click="handleSubmitFromView"
        >
          提交审批
        </el-button>
      </template>
    </template>

    <PriceChangeForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      :prefill-price-list-id="prefillPriceListId"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
      @dirty-change="(v) => (dirty = v)"
    />
  </DocFormPage>
</template>
