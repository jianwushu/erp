<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Search, Refresh, Plus } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { ListPageLayout, useColumnConfig } from '@/erp-kit'
import { useTable } from '@/kernel/composables/useTable'
import { formatDateTime } from '@/utils/time'
import {
  createDelegate,
  deleteDelegate,
  listBizObjectOptions,
  listDelegates,
  listUserOptions,
  updateDelegate,
  type BizObjectOption,
  type UserOption,
  type WfDelegate,
} from '@/modules/workflow/api'

const { t } = useI18n()
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listDelegates, {
  status: '',
})

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('workflow.delegate.list', [
  { key: 'delegateeName', label: t('workflow.delegate.delegatee'), locked: true },
  { key: 'bizType', label: t('workflow.delegate.bizType') },
  { key: 'startAt', label: t('workflow.delegate.startAt') },
  { key: 'endAt', label: t('workflow.delegate.endAt') },
  { key: 'status', label: t('common.status') },
  { key: 'remark', label: t('workflow.delegate.remark') },
  { key: 'createdAt', label: t('common.createdAt') },
])

const dialogVisible = ref(false)
const editingId = ref('')
const saving = ref(false)

const userOptions = ref<UserOption[]>([])
const bizObjectOptions = ref<BizObjectOption[]>([])

const form = reactive({
  delegateeId: '',
  bizType: '',
  timeRange: [] as string[],
  status: 1,
  remark: '',
})

async function ensureOptionsLoaded() {
  if (userOptions.value.length === 0 || bizObjectOptions.value.length === 0) {
    const [users, bizObjs] = await Promise.all([
      listUserOptions().catch(() => []),
      listBizObjectOptions().catch(() => []),
    ])
    userOptions.value = users || []
    bizObjectOptions.value = bizObjs || []
  }
}

function bizTypeLabel(code?: string): string {
  if (!code) return t('workflow.delegate.allBizTypes')
  const hit = bizObjectOptions.value.find((b) => b.code === code)
  return hit ? hit.name : code
}

async function openDialog(row?: WfDelegate) {
  await ensureOptionsLoaded()
  editingId.value = row?.id || ''
  form.delegateeId = row?.delegateeId || ''
  form.bizType = row?.bizType || ''
  form.timeRange = row && row.startAt && row.endAt ? [row.startAt, row.endAt] : []
  form.status = row?.status ?? 1
  form.remark = row?.remark || ''
  dialogVisible.value = true
}

async function submit() {
  if (!form.delegateeId) {
    ElMessage.warning(t('workflow.delegate.selectDelegatee'))
    return
  }
  if (!form.timeRange || form.timeRange.length !== 2) {
    ElMessage.warning(t('workflow.delegate.selectTimeRange'))
    return
  }

  const payload = {
    delegateeId: form.delegateeId,
    bizType: form.bizType.trim(),
    startAt: new Date(form.timeRange[0]).toISOString(),
    endAt: new Date(form.timeRange[1]).toISOString(),
    status: form.status,
    remark: form.remark.trim(),
  }

  saving.value = true
  try {
    if (editingId.value) {
      await updateDelegate(editingId.value, payload)
      ElMessage.success(t('workflow.delegate.updated'))
    } else {
      await createDelegate(payload)
      ElMessage.success(t('workflow.delegate.created'))
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function toggleStatus(row: WfDelegate) {
  const nextStatus = row.status === 1 ? 0 : 1
  await updateDelegate(row.id, {
    delegateeId: row.delegateeId,
    bizType: row.bizType,
    startAt: row.startAt,
    endAt: row.endAt,
    status: nextStatus,
    remark: row.remark,
  })
  ElMessage.success(t('workflow.delegate.updated'))
  await load()
}

async function onDelete(row: WfDelegate) {
  try {
    await ElMessageBox.confirm(
      t('workflow.delegate.deleteConfirm', { name: row.delegateeName || row.delegateeId }),
      t('common.confirmTitle'),
      { type: 'warning' },
    )
  } catch {
    return
  }
  await deleteDelegate(row.id)
  ElMessage.success(t('common.deleted'))
  await load()
}

onMounted(async () => {
  await ensureOptionsLoaded()
  await load()
})
</script>

<template>
  <ListPageLayout
    :loading="loading"
    :columns="columns"
    v-model:visible-keys="visibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :total="total"
    @reset-columns="resetColumns"
    @refresh="load"
    @page-change="load"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="search">
        <el-form-item :label="t('common.status')">
          <el-select v-model="query.status" :placeholder="t('common.all')" clearable style="width: 130px">
            <el-option :label="t('common.enabled')" :value="1" />
            <el-option :label="t('common.disabled')" :value="0" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'workflow:delegate:manage'" type="primary" :icon="Plus" @click="openDialog()">
        {{ t('workflow.delegate.add') }}
      </el-button>
    </template>

    <el-table :data="list" v-loading="loading" border stripe height="100%">
      <el-table-column
        prop="delegateeName"
        :label="t('workflow.delegate.delegatee')"
        min-width="140"
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isVisible('bizType')"
        :label="t('workflow.delegate.bizType')"
        min-width="160"
        show-overflow-tooltip
      >
        <template #default="{ row }">
          {{ bizTypeLabel(row.bizType) }}
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('startAt')" :label="t('workflow.delegate.startAt')" width="175">
        <template #default="{ row }">{{ formatDateTime(row.startAt) }}</template>
      </el-table-column>
      <el-table-column v-if="isVisible('endAt')" :label="t('workflow.delegate.endAt')" width="175">
        <template #default="{ row }">{{ formatDateTime(row.endAt) }}</template>
      </el-table-column>
      <el-table-column v-if="isVisible('status')" :label="t('common.status')" width="95" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">
            {{ row.status === 1 ? t('common.enabled') : t('common.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('remark')"
        prop="remark"
        :label="t('workflow.delegate.remark')"
        min-width="180"
        show-overflow-tooltip
      />
      <el-table-column v-if="isVisible('createdAt')" :label="t('common.createdAt')" width="175">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="180" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button v-perm="'workflow:delegate:manage'" link type="primary" @click="openDialog(row)">
              {{ t('common.edit') }}
            </el-button>
            <el-button
              v-perm="'workflow:delegate:manage'"
              link
              :type="row.status === 1 ? 'warning' : 'success'"
              @click="toggleStatus(row)"
            >
              {{ row.status === 1 ? t('common.disabled') : t('common.enabled') }}
            </el-button>
            <el-button v-perm="'workflow:delegate:manage'" link type="danger" @click="onDelete(row)">
              {{ t('common.delete') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog
        v-model="dialogVisible"
        :title="editingId ? t('workflow.delegate.edit') : t('workflow.delegate.add')"
        width="520px"
        destroy-on-close
      >
        <el-form label-width="96px">
          <el-form-item :label="t('workflow.delegate.delegatee')" required>
            <el-select
              v-model="form.delegateeId"
              filterable
              :placeholder="t('workflow.delegate.selectDelegatee')"
              class="w-full"
            >
              <el-option
                v-for="u in userOptions"
                :key="u.id"
                :label="u.nickname ? `${u.nickname} (${u.username})` : u.username"
                :value="u.id"
              />
            </el-select>
          </el-form-item>

          <el-form-item :label="t('workflow.delegate.bizType')">
            <el-select
              v-model="form.bizType"
              clearable
              filterable
              :placeholder="t('workflow.delegate.allBizTypes')"
              class="w-full"
            >
              <el-option
                v-for="b in bizObjectOptions"
                :key="b.code"
                :label="`${b.name} (${b.code})`"
                :value="b.code"
              />
            </el-select>
          </el-form-item>

          <el-form-item :label="t('workflow.delegate.effectiveRange')" required>
            <el-date-picker
              v-model="form.timeRange"
              type="datetimerange"
              value-format="YYYY-MM-DD HH:mm:ss"
              :start-placeholder="t('workflow.delegate.startAt')"
              :end-placeholder="t('workflow.delegate.endAt')"
              class="w-full"
            />
          </el-form-item>

          <el-form-item :label="t('common.status')">
            <el-radio-group v-model="form.status">
              <el-radio :value="1">{{ t('common.enabled') }}</el-radio>
              <el-radio :value="0">{{ t('common.disabled') }}</el-radio>
            </el-radio-group>
          </el-form-item>

          <el-form-item :label="t('workflow.delegate.remark')">
            <el-input v-model="form.remark" type="textarea" :rows="2" />
          </el-form-item>
        </el-form>

        <template #footer>
          <el-button @click="dialogVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
