<script setup lang="ts">
/**
 * 销售价目表专属新建/编辑/查看页（/sal/price-list/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 权限：新建需 sal:price_list:add，编辑需 sal:price_list:edit，查看需 sal:price_list:list；无权限提示并返回列表。
 */
import { computed, inject, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, unifiedStatusMeta } from '@/erp-kit'
import PriceListForm from '../form.vue'
import type { SalPriceList } from '../../../api'

const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const priceListId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!priceListId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const detail = ref<SalPriceList | null>(null)
const formRef = ref<InstanceType<typeof PriceListForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'sal:price_list:add'
      : mode.value === 'view'
        ? 'sal:price_list:list'
        : 'sal:price_list:edit'
  if (hasPerm(perm)) return true
  const actionLabel = mode.value === 'create' ? '新增' : mode.value === 'view' ? '查看' : '编辑'
  ElMessage.warning(`当前角色无销售价目表${actionLabel}权限`)
  return false
}

function ensurePerm() {
  if (!checkPerm()) {
    allowed.value = false
    router.replace('/sal/price-list')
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
  () => mode.value === 'view' && detail.value?.docStatus === 'draft' && hasPerm('sal:price_list:edit'),
)

function switchToEdit() {
  if (!priceListId.value) return
  router.replace({ path: route.path, query: { id: priceListId.value } })
}

// 价目表状态映射：approved→已生效、closed→已截止（优先使用后端 statusLabel/statusTag）
const STATUS_LABEL_OVERRIDES: Record<string, string> = {
  approved: '已生效',
  closed: '已截止',
}

const statusMeta = computed(() => {
  const d = detail.value
  if (!d) return { label: '', tagType: 'info' as const }
  const key = d.status || (d.closed ? 'closed' : d.docStatus)
  const m = unifiedStatusMeta(key, d.statusLabel, d.statusTag)
  if (!d.statusLabel && STATUS_LABEL_OVERRIDES[key]) {
    return { label: STATUS_LABEL_OVERRIDES[key], tagType: m.tagType }
  }
  return { label: m.label, tagType: m.tagType }
})

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/price-list')
  } else {
    router.replace('/sal/price-list')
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
  router.push('/sal/price-list')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前销售价目表有未保存的修改，确认离开？', '离开确认', {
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
    title="销售价目表"
    :mode="mode"
    :loading="loading"
    :bill-no="detail?.billNo || ''"
    :exec-label="statusMeta.label"
    :exec-tag-type="statusMeta.tagType"
    :closed="Boolean(detail?.closed)"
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
    <PriceListForm
      ref="formRef"
      :order-id="priceListId"
      :readonly="mode === 'view'"
      @loaded="(d) => (detail = d)"
      @loading="(v) => (loading = v)"
    />
  </DocFormPage>
</template>
