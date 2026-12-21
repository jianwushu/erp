<script setup lang="ts">
/**
 * 销售报价专属新建/编辑/查看页（/sal/quotation/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 权限：新建需 sal:quotation:add，编辑需 sal:quotation:edit，查看需 sal:quotation:list；无权限提示并返回列表。
 */
import { computed, inject, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, unifiedStatusMeta, type DocFormPageBadge } from '@/erp-kit'
import QuotationForm from '../form.vue'
import type { SalQuotation } from '../../../api'

const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const quotationId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!quotationId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const detail = ref<SalQuotation | null>(null)
const formRef = ref<InstanceType<typeof QuotationForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'sal:quotation:add'
      : mode.value === 'view'
        ? 'sal:quotation:list'
        : 'sal:quotation:edit'
  if (hasPerm(perm)) return true
  const actionLabel = mode.value === 'create' ? '新增' : mode.value === 'view' ? '查看' : '编辑'
  ElMessage.warning(`当前角色无销售报价${actionLabel}权限`)
  return false
}

function ensurePerm() {
  if (!checkPerm()) {
    allowed.value = false
    router.replace('/sal/quotation')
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

const canEdit = computed(
  () => mode.value === 'view' && detail.value?.docStatus === 'draft' && hasPerm('sal:quotation:edit'),
)

function switchToEdit() {
  if (!quotationId.value) return
  router.replace({ path: route.path, query: { id: quotationId.value } })
}

// 报价状态映射：approved→待转订单、in_progress→部分转单、done→已转订单（优先使用后端 statusLabel/statusTag）
const STATUS_LABEL_OVERRIDES: Record<string, string> = {
  approved: '待转订单',
  in_progress: '部分转单',
  done: '已转订单',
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

const badges = computed<DocFormPageBadge[]>(() => {
  const d = detail.value
  if (!d) return []
  const list: DocFormPageBadge[] = []
  if (d.belowFloorPrice) list.push({ label: '破底价', type: 'danger' })
  if (d.lowMargin) list.push({ label: '低毛利', type: 'warning' })
  return list
})

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/quotation')
  } else {
    router.replace('/sal/quotation')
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

function handleBack() {
  router.push('/sal/quotation')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前销售报价有未保存的修改，确认离开？', '离开确认', {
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
    title="销售报价"
    :mode="mode"
    :loading="loading"
    :bill-no="detail?.billNo || ''"
    :exec-label="statusMeta.label"
    :exec-tag-type="statusMeta.tagType"
    :closed="Boolean(detail?.closed)"
    :badges="badges"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode !== 'view'">
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
      </template>
      <template v-else>
        <el-button v-if="canEdit" size="small" type="primary" plain @click="switchToEdit">编辑</el-button>
      </template>
      <el-button size="small" @click="handleBack">返回</el-button>
    </template>
    <QuotationForm
      ref="formRef"
      :order-id="quotationId"
      :readonly="mode === 'view'"
      @loaded="(d) => (detail = d)"
      @loading="(v) => (loading = v)"
    />
  </DocFormPage>
</template>
