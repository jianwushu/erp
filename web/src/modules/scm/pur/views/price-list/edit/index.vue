<script setup lang="ts">
/**
 * 采购价目表专属新建 / 编辑 / 查看页（/pur/price-list/edit）。
 */
import { computed, inject, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { DocFormPage, type DocFormPageBadge } from '@/erp-kit'
import { exportProvider } from '@/modules/platform/api'
import {
  PRICE_LIST_EFF_STATUS_OPTIONS,
  PRICE_SCOPE_OPTIONS,
  PRICE_TYPE_OPTIONS,
  closePriceList,
  deletePriceList,
  formatDate,
  metaOf,
  submitPriceList,
  todayStr,
  type PurPriceList,
} from '../../../api'
import PriceListForm from '../form.vue'

const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const docId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!docId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})
const prefillScope = computed<'supplier' | 'general'>(() =>
  route.query.scope === 'general' ? 'general' : 'supplier',
)
const replaceFromId = computed(() =>
  typeof route.query.replaceFromId === 'string' ? route.query.replaceFromId : '',
)

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const exporting = ref(false)
const closing = ref(false)
const doc = ref<PurPriceList | null>(null)
const formRef = ref<InstanceType<typeof PriceListForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'pur:price_list:add'
      : mode.value === 'edit'
        ? 'pur:price_list:edit'
        : 'pur:price_list:list'
  if (hasPerm(perm)) return true
  const label = mode.value === 'create' ? '新增' : mode.value === 'edit' ? '编辑' : '查看'
  ElMessage.warning(`当前角色无采购价目表${label}权限`)
  return false
}

watch(
  () => [route.query.id, route.query.mode],
  () => {
    if (!checkPerm()) {
      allowed.value = false
      router.replace('/pur/price-list')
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
  const sc = d.scope || (d.supplierId ? 'supplier' : 'general')
  list.push({
    label: metaOf(PRICE_SCOPE_OPTIONS, sc).label,
    type: sc === 'general' ? 'success' : 'primary',
    effect: 'plain',
  })
  if (d.priceType) {
    const pt = metaOf(PRICE_TYPE_OPTIONS, d.priceType)
    list.push({ label: pt.label, type: pt.tagType || 'info', effect: 'light' })
  }
  if (d.isDefault) {
    list.push({ label: '默认价目表', type: 'warning', effect: 'light' })
  }
  if (d.effectiveStatus) {
    const eff = metaOf(PRICE_LIST_EFF_STATUS_OPTIONS, d.effectiveStatus)
    list.push({ label: eff.label, type: eff.tagType || 'info', effect: 'light' })
  }
  return list
})

const isEditableStatus = computed(
  () => !!doc.value && (doc.value.docStatus === 'draft' || doc.value.docStatus === 'rejected'),
)

const canSubmit = computed(
  () => mode.value === 'edit' && isEditableStatus.value && hasPerm('pur:price_list:submit'),
)

const canLaunchChangeOrReplace = computed(
  () => !!doc.value && doc.value.docStatus === 'approved' && !doc.value.closed,
)

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/pur/price-list')
  } else {
    router.replace('/pur/price-list')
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
  await ElMessageBox.confirm(`确认提交价目表「${doc.value.billNo}」进入审批流程吗？`, '提交审批', {
    type: 'info',
  })
  await submitPriceList(doc.value.id)
  ElMessage.success('已提交审批')
  await formRef.value?.reload()
}

function handleSwitchToEdit() {
  if (!docId.value) return
  void router.replace({ path: route.path, query: { id: docId.value } })
}

function sanitizeFilename(name: string): string {
  return name.replace(/[/\\:*?"<>|]/g, '_').replace(/^[\s.]+|[\s.]+$/g, '')
}

async function handleExport() {
  if (!doc.value?.id) return
  exporting.value = true
  try {
    const baseName = sanitizeFilename(doc.value.name?.trim() || doc.value.billNo || '采购价目表')
    const res = await exportProvider('pur.price_list_item', { priceListId: doc.value.id }, false, `${baseName}.xlsx`)
    if (res.async) {
      ElMessage.info('导出任务已提交，完成后可在「附件管理」下载')
    } else {
      ElMessage.success('导出成功')
    }
  } finally {
    exporting.value = false
  }
}

function goPriceChange() {
  if (!doc.value) return
  void router.push({ path: '/pur/price-change/edit', query: { priceListId: doc.value.id } })
}

function goReplace() {
  if (!doc.value) return
  void router.push({ path: '/pur/price-list/edit', query: { replaceFromId: doc.value.id } })
}

const closeVisible = ref(false)
const closeForm = reactive({
  mode: 'immediate' as 'immediate' | 'date',
  effectiveTo: todayStr(),
  reason: '',
})

function openCloseDialog() {
  if (!doc.value) return
  closeForm.mode = 'immediate'
  closeForm.effectiveTo =
    doc.value.effectiveTo && formatDate(doc.value.effectiveTo) !== '-'
      ? formatDate(doc.value.effectiveTo)
      : todayStr()
  closeForm.reason = ''
  closeVisible.value = true
}

async function confirmClose() {
  if (!doc.value) return
  if (closeForm.mode === 'date' && !closeForm.effectiveTo) {
    ElMessage.warning('请选择截止日期')
    return
  }
  closing.value = true
  try {
    await closePriceList(doc.value.id, {
      immediate: closeForm.mode === 'immediate',
      effectiveTo: closeForm.mode === 'date' ? `${closeForm.effectiveTo}T23:59:59Z` : null,
      reason: closeForm.reason.trim(),
    })
    ElMessage.success(closeForm.mode === 'immediate' ? '已立即截止停用' : '已更新截止日期')
    closeVisible.value = false
    await formRef.value?.reload()
  } finally {
    closing.value = false
  }
}

async function handleDelete() {
  if (!doc.value) return
  await ElMessageBox.confirm(`确认删除价目表「${doc.value.billNo}」？删除后不可恢复。`, '删除确认', {
    type: 'warning',
  })
  await deletePriceList(doc.value.id)
  ElMessage.success('已删除')
  leaveToList()
}

function handleBack() {
  router.push('/pur/price-list')
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm('当前采购价目表有未保存的修改，确认离开？', '离开确认', {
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
    title="采购价目表"
    :mode="mode"
    :loading="loading"
    :bill-no="doc?.billNo || ''"
    :doc-status="doc?.docStatus || ''"
    :change-label="doc?.changed ? `已调价 (${doc.lastChangeBillNo || ''})` : ''"
    change-tag-type="warning"
    :closed="Boolean(doc?.closed)"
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
          v-if="isEditableStatus && hasPerm('pur:price_list:edit')"
          size="small"
          type="primary"
          plain
          @click="handleSwitchToEdit"
        >
          编辑
        </el-button>
        <el-button
          v-perm="'pur:price_list:export'"
          size="small"
          :loading="exporting"
          @click="handleExport"
        >
          导出
        </el-button>
        <el-button
          v-if="isEditableStatus"
          v-perm="'pur:price_list:submit'"
          size="small"
          type="primary"
          @click="handleSubmitFromView"
        >
          提交审批
        </el-button>
        <el-button
          v-if="canLaunchChangeOrReplace"
          v-perm="'pur:price_change:add'"
          size="small"
          type="warning"
          @click="goPriceChange"
        >
          发起价目变更
        </el-button>
        <el-button
          v-if="doc.docStatus === 'approved'"
          v-perm="'pur:price_list:add'"
          size="small"
          type="success"
          plain
          @click="goReplace"
        >
          整表到期替换
        </el-button>
        <el-button
          v-if="canLaunchChangeOrReplace"
          v-perm="'pur:price_list:close'"
          size="small"
          type="danger"
          plain
          @click="openCloseDialog"
        >
          手动截止
        </el-button>
        <el-button
          v-if="isEditableStatus"
          v-perm="'pur:price_list:remove'"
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

    <PriceListForm
      ref="formRef"
      :doc-id="docId"
      :readonly="mode === 'view'"
      :prefill-scope="prefillScope"
      :replace-from-id="replaceFromId"
      @loaded="(d) => (doc = d)"
      @loading="(v) => (loading = v)"
    />

    <el-dialog v-model="closeVisible" title="手动截止采购价目表" width="480px" destroy-on-close>
      <el-form :model="closeForm" label-width="95px">
        <el-form-item label="目标价目表">
          <el-input :model-value="`${doc?.billNo || ''} ${doc?.name || ''}`" disabled />
        </el-form-item>
        <el-form-item label="截止方式" required>
          <el-radio-group v-model="closeForm.mode">
            <el-radio value="immediate">立即停用（closed=true）</el-radio>
            <el-radio value="date">设置失效日期（effectiveTo）</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="closeForm.mode === 'date'" label="失效日期" required>
          <el-date-picker
            v-model="closeForm.effectiveTo"
            type="date"
            value-format="YYYY-MM-DD"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="截止说明">
          <el-input
            v-model="closeForm.reason"
            type="textarea"
            :rows="2"
            placeholder="如：新期价目表 PPL-xxx 已启用 / 供应商调价替换"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="closeVisible = false">取消</el-button>
        <el-button type="danger" :loading="closing" @click="confirmClose">确认截止</el-button>
      </template>
    </el-dialog>
  </DocFormPage>
</template>
