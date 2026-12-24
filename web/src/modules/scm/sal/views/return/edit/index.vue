<script setup lang="ts">
/**
 * 销售退货专属新建/编辑/查看页（/sal/return/edit 新建；?id=xxx 编辑；?id=xxx&mode=view 查看）。
 * 风格 A+：顶栏源单胶囊、未保存指示、主/次/更多三段式操作。
 * 权限：新建需 sal:return:add，编辑需 sal:return:edit，查看需 sal:return:list。
 */
import { computed, inject, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocFormPage,
  unifiedStatusMeta,
  type DocFormPageSourceRef,
  type DocFormPageStatusType,
} from '@/erp-kit'
import ReturnForm from '../form.vue'
import {
  auditReturn,
  deleteReturn,
  metaOf,
  SOURCE_CHANNEL_OPTIONS,
  unauditReturn,
  type SalReturn,
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const returnId = computed(() => (typeof route.query.id === 'string' ? route.query.id : ''))
const mode = computed<'create' | 'edit' | 'view'>(() => {
  if (!returnId.value) return 'create'
  return route.query.mode === 'view' ? 'view' : 'edit'
})

const allowed = ref(false)
const loading = ref(false)
const saving = ref(false)
const dirty = ref(false)
const ret = ref<SalReturn | null>(null)
const formRef = ref<InstanceType<typeof ReturnForm> | null>(null)
let leavingAfterSave = false

function checkPerm(): boolean {
  const perm =
    mode.value === 'create'
      ? 'sal:return:add'
      : mode.value === 'view'
        ? 'sal:return:list'
        : 'sal:return:edit'
  if (hasPerm(perm)) return true
  const actionLabel = mode.value === 'create' ? t('sal.common.permCreate') : mode.value === 'view' ? t('sal.common.permView') : t('sal.common.permEdit')
  ElMessage.warning(t('sal.return.noPermMsg', { action: actionLabel }))
  return false
}

function ensurePerm() {
  if (!checkPerm()) {
    allowed.value = false
    router.replace('/sal/return')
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

const statusMeta = computed(() => {
  if (!ret.value) return { label: '', tagType: 'info' as DocFormPageStatusType }
  const m = unifiedStatusMeta(ret.value.status || ret.value.docStatus, ret.value.statusLabel, ret.value.statusTag)
  return { label: m.label, tagType: m.tagType }
})

const sourceRef = computed<DocFormPageSourceRef | null>(() => {
  const d = ret.value
  if (!d) return null
  if (d.outboundBillNo) {
    return {
      label: t('sal.outbound.title'),
      billNo: d.outboundBillNo,
      sourceLabel: metaOf(SOURCE_CHANNEL_OPTIONS, d.sourceChannel || 'push').label,
      onClick: () => {
        if (d.outboundId) {
          router.push({ path: '/sal/outbound/edit', query: { id: d.outboundId, mode: 'view' } })
        } else {
          router.push({ path: '/sal/outbound', query: { billNo: d.outboundBillNo } })
        }
      },
    }
  }
  if (d.orderBillNo) {
    return {
      label: t('sal.order.title'),
      billNo: d.orderBillNo,
      sourceLabel: metaOf(SOURCE_CHANNEL_OPTIONS, d.sourceChannel || 'push').label,
      onClick: () => {
        if (d.orderId) {
          router.push({ path: '/sal/order/edit', query: { id: d.orderId, mode: 'view' } })
        } else {
          router.push({ path: '/sal/order', query: { billNo: d.orderBillNo } })
        }
      },
    }
  }
  return null
})

const canEditInView = computed(() => mode.value === 'view' && ret.value?.docStatus === 'draft' && hasPerm('sal:return:edit'))
const canAuditInView = computed(() => mode.value === 'view' && ret.value?.docStatus === 'draft' && hasPerm('sal:return:audit'))
const canUnauditInView = computed(
  () => mode.value === 'view' && ret.value?.docStatus === 'approved' && hasPerm('sal:return:unaudit'),
)
const canDeleteInView = computed(
  () => mode.value === 'view' && ret.value?.docStatus === 'draft' && hasPerm('sal:return:remove'),
)
const hasMoreActions = computed(() => canUnauditInView.value || canDeleteInView.value)

function switchToEdit() {
  if (!returnId.value) return
  router.replace({ path: route.path, query: { id: returnId.value } })
}

function leaveToList() {
  leavingAfterSave = true
  if (closeRouteTab) {
    closeRouteTab(route.path, '/sal/return')
  } else {
    router.replace('/sal/return')
  }
}

async function handleCancelEdit() {
  if (formRef.value?.isDirty()) {
    try {
      await ElMessageBox.confirm(t('sal.common.discardEditMsg'), t('sal.common.discardTitle'), {
        type: 'warning',
        confirmButtonText: t('sal.common.discardConfirm'),
        cancelButtonText: t('sal.common.continueEdit'),
      })
    } catch {
      return
    }
  }
  dirty.value = false
  if (returnId.value) {
    await formRef.value?.reload()
    void router.replace({ path: route.path, query: { id: returnId.value, mode: 'view' } })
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

async function handleAudit() {
  if (!ret.value) return
  await ElMessageBox.confirm(
    t('sal.return.auditEditConfirm', { billNo: ret.value.billNo }),
    t('sal.common.confirmAuditPostTitle'),
  )
  await auditReturn(ret.value.id)
  ElMessage.success(t('sal.common.auditPostedMsg'))
  await formRef.value?.reload()
}

async function handleMoreCommand(cmd: string) {
  if (!ret.value) return
  switch (cmd) {
    case 'unaudit':
      await ElMessageBox.confirm(t('sal.return.unauditEditConfirm', { billNo: ret.value.billNo }), t('sal.common.confirmUnauditTitle'))
      await unauditReturn(ret.value.id)
      ElMessage.success(t('sal.common.unauditedMsg'))
      await formRef.value?.reload()
      break
    case 'delete':
      await ElMessageBox.confirm(t('sal.return.deleteConfirm', { billNo: ret.value.billNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
      await deleteReturn(ret.value.id)
      ElMessage.success(t('sal.common.deletedMsg'))
      leaveToList()
      break
  }
}

function handleSaved(saved: SalReturn) {
  leavingAfterSave = true
  dirty.value = false
  ret.value = saved
}

function handleBack() {
  leaveToList()
}

onBeforeRouteLeave(async () => {
  if (mode.value === 'view' || leavingAfterSave) return true
  if (!formRef.value?.isDirty()) return true
  try {
    await ElMessageBox.confirm(t('sal.return.leaveConfirm'), t('sal.common.leaveTitle'), {
      type: 'warning',
      confirmButtonText: t('sal.common.leaveConfirm'),
      cancelButtonText: t('sal.common.stayOnPage'),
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
    :title="t('sal.return.title')"
    :mode="mode"
    :loading="loading"
    :bill-no="ret?.billNo || ''"
    :status="statusMeta"
    :dirty="dirty"
    :source-ref="sourceRef"
    @back="handleBack"
  >
    <template #actions>
      <template v-if="mode === 'view'">
        <el-button v-if="canEditInView" size="small" @click="switchToEdit">{{ t('sal.common.edit') }}</el-button>
        <el-button v-if="canAuditInView" size="small" type="primary" @click="handleAudit">{{ t('sal.common.auditPost') }}</el-button>
        <el-dropdown v-if="hasMoreActions" trigger="click" @command="handleMoreCommand">
          <el-button size="small">
            {{ t('sal.common.more') }}<el-icon class="ml-1"><MoreFilled /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-if="canUnauditInView" command="unaudit">{{ t('sal.common.unaudit') }}</el-dropdown-item>
              <el-dropdown-item v-if="canDeleteInView" command="delete" divided class="!text-red-600">
                {{ t('sal.common.deleteDraft') }}
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </template>
      <template v-else>
        <el-button size="small" @click="handleCancelEdit">{{ t('sal.common.cancel') }}</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">{{ t('sal.common.save') }}</el-button>
      </template>
    </template>

    <ReturnForm
      ref="formRef"
      :order-id="returnId"
      :readonly="mode === 'view'"
      @loaded="ret = $event"
      @loading="loading = $event"
      @saved="handleSaved"
      @dirty-change="dirty = $event"
    />
  </DocFormPage>
</template>
