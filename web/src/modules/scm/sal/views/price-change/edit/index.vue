<script setup lang="ts">
/**
 * 销售价目变更专属新建/编辑/查看页（/sal/price-change/edit 新建，可选 ?priceListId=xxx 预填；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 权限：新建需 sal:price_change:add，编辑需 sal:price_change:edit，查看需 sal:price_change:list；无权限提示并返回列表。
 */
import { computed, inject, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, unifiedStatusMeta } from '@/erp-kit'
import PriceChangeForm from '../form.vue'
import type { SalPriceChange } from '../../../api'

const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const changeId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const priceListId = computed(() => (typeof route.query.priceListId === 'string' ? route.query.priceListId : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!changeId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const detail = ref<SalPriceChange | null>(null)
const formRef = ref<InstanceType<typeof PriceChangeForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'sal:price_change:add'
      : mode.value === 'view'
        ? 'sal:price_change:list'
        : 'sal:price_change:edit'
  if (hasPerm(perm)) return true
  const actionLabel = mode.value === 'create' ? '新增' : mode.value === 'view' ? '查看' : '编辑'
  ElMessage.warning(`当前角色无销售价目变更${actionLabel}权限`)
  return false
}

function ensurePerm() {
  if (!checkPerm()) {
    allowed.value = false
    router.replace('/sal/price-change')
    return
  }
  allowed.value = true
}

onMounted(ensurePerm)

watch(
  () => [route.query.id, route.query.mode],
  () => {
    ensurePerm()
  },
)

const STATUS_LABEL_OVERRIDES: Record<string, string> = {
  done: '已生效',
}

const statusMeta = computed(() => {
  const d = detail.value
  if (!d) return { label: '', tagType: 'info' as const }
  const key = d.status || d.docStatus
  const m = unifiedStatusMeta(key, d.statusLabel, d.statusTag)
  if (!d.statusLabel && STATUS_LABEL_OVERRIDES[key]) {
    return { label: STATUS_LABEL_OVERRIDES[key], tagType: m.tagType }
  }
  return { label: m.label, tagType: m.tagType }
})

const canSubmit = computed(
  () =>
    mode.value === 'edit' &&
    !!detail.value &&
    (detail.value.docStatus === 'draft' || detail.value.docStatus === 'rejected') &&
    hasPerm('sal:price_change:submit'),
)

const canEdit = computed(
  () => mode.value === 'view' && detail.value?.docStatus === 'draft' && hasPerm('sal:price_change:edit'),
)

function switchToEdit() {
  if (!changeId.value) return
  router.replace({ path: route.path, query: { id: changeId.value } })
}

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/price-change')
  } else {
    router.replace('/sal/price-change')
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
    // 用户取消提交确认
  } finally {
    saving.value = false
  }
}

function handleBack() {
  router.push('/sal/price-change')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前销售价目变更单有未保存的修改，确认离开？', '离开确认', {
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
    title="销售价目变更"
    :mode="mode"
    :loading="loading"
    :bill-no="detail?.billNo || ''"
    :exec-label="statusMeta.label"
    :exec-tag-type="statusMeta.tagType"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        <el-button v-if="canSubmit" size="small" type="primary" plain :loading="saving" @click="handleSubmit">
          提交审批
        </el-button>
      </template>
      <template v-else>
        <el-button v-if="canEdit" size="small" type="primary" plain @click="switchToEdit">编辑</el-button>
      </template>
      <el-button size="small" @click="handleBack">返回</el-button>
    </template>
    <PriceChangeForm
      ref="formRef"
      :order-id="changeId"
      :price-list-id="priceListId"
      :readonly="mode === 'view'"
      @loaded="(d) => (detail = d)"
      @loading="(v) => (loading = v)"
    />
  </DocFormPage>
</template>
