<script setup lang="ts">
/**
 * 销售价目变更专属新建/编辑/查看页（/sal/price-change/edit 新建，可选 ?priceListId=xxx 预填；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏源单胶囊、未保存指示、主/次/更多三段式操作。
 * 权限：新建需 sal:price_change:add，编辑需 sal:price_change:edit，查看需 sal:price_change:list。
 */
import { computed, inject, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocFormPage,
  unifiedStatusMeta,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
} from '@/erp-kit'
import PriceChangeForm from '../form.vue'
import {
  deletePriceChange,
  submitPriceChange,
  type SalPriceChange,
} from '../../../api'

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
const dirty = ref(false)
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
  if (!d) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const key = d.status || d.docStatus
  const m = unifiedStatusMeta(key, d.statusLabel, d.statusTag)
  if (!d.statusLabel && STATUS_LABEL_OVERRIDES[key]) {
    return { label: STATUS_LABEL_OVERRIDES[key], tagType: m.tagType }
  }
  return { label: m.label, tagType: m.tagType }
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const d = detail.value
  if (!d?.priceListBillNo) return null
  return {
    label: '销售价目表',
    billNo: d.priceListBillNo,
    onClick: () => {
      if (d.priceListId) {
        router.push({ path: '/sal/price-list/edit', query: { id: d.priceListId, mode: 'view' } })
      } else {
        router.push({ path: '/sal/price-list', query: { billNo: d.priceListBillNo } })
      }
    },
  }
})

const editable = computed(() => detail.value?.docStatus === 'draft' || detail.value?.docStatus === 'rejected')
const canSave = computed(() => {
  if (mode.value === 'create') return hasPerm('sal:price_change:add')
  if (mode.value === 'edit') return hasPerm('sal:price_change:edit') && (!detail.value || editable.value)
  return false
})

const canSubmit = computed(
  () =>
    mode.value === 'edit' &&
    !!detail.value &&
    editable.value &&
    hasPerm('sal:price_change:submit'),
)

const canEditInView = computed(() => mode.value === 'view' && detail.value?.docStatus === 'draft' && hasPerm('sal:price_change:edit'))
const canSubmitInView = computed(() => mode.value === 'view' && editable.value && hasPerm('sal:price_change:submit'))
const canDeleteInView = computed(() => mode.value === 'view' && detail.value?.docStatus === 'draft' && hasPerm('sal:price_change:remove'))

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
  if (changeId.value) {
    await formRef.value?.reload()
    void router.replace({ path: route.path, query: { id: changeId.value, mode: 'view' } })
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

async function handleSubmit() {
  if (!formRef.value || saving.value) return
  saving.value = true
  try {
    const ok = await formRef.value.handleSubmit()
    if (ok) leaveToList()
  } catch {
    // 用户取消确认
  } finally {
    saving.value = false
  }
}

async function handleViewSubmit() {
  if (!detail.value) return
  await ElMessageBox.confirm(
    `确认提交销售价目变更单「${detail.value.billNo}」审批？审批通过后将自动反写目标价目表，且不可反审核。`,
    '提交审批确认',
  )
  await submitPriceChange(detail.value.id)
  ElMessage.success('已提交审批')
  await formRef.value?.reload()
}

async function handleDelete() {
  if (!detail.value) return
  await ElMessageBox.confirm(`确认删除草稿价目变更单「${detail.value.billNo}」？`, '删除确认', { type: 'warning' })
  await deletePriceChange(detail.value.id)
  ElMessage.success('已删除')
  leaveToList()
}

function handleSaved(saved: SalPriceChange) {
  leavingAfterSave = true
  dirty.value = false
  detail.value = saved
}

function handleBack() {
  leaveToList()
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
    :status="statusMeta"
    :dirty="dirty"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode === 'view'">
        <el-button v-if="canEditInView" size="small" @click="switchToEdit">编辑</el-button>
        <el-button v-if="canSubmitInView" size="small" type="primary" @click="handleViewSubmit">提交审批</el-button>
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
      <template v-else>
        <el-button size="small" @click="handleCancelEdit">取消</el-button>
        <el-button v-if="canSave" size="small" :loading="saving" :type="canSubmit ? undefined : 'primary'" @click="handleSave">
          保存草稿
        </el-button>
        <el-button v-if="canSubmit" size="small" type="primary" :loading="saving" @click="handleSubmit">
          提交审批
        </el-button>
      </template>
    </template>

    <PriceChangeForm
      ref="formRef"
      :order-id="changeId"
      :price-list-id="priceListId"
      :readonly="mode === 'view'"
      @loaded="detail = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
  </DocFormPage>
</template>
