<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { useTable } from '@/kernel/composables/useTable'
import { formatDateTime } from '@/utils/time'
import {
  createDelegate,
  deleteDelegate,
  listDelegates,
  listEnabledDefinitions,
  listUserOptions,
  updateDelegate,
  type UserOption,
  type WfDefinition,
  type WfDelegate,
} from '../api'

const { t } = useI18n()
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listDelegates, {
  status: '',
})

const dialogVisible = ref(false)
const editingId = ref('')
const saving = ref(false)

const userOptions = ref<UserOption[]>([])
const defOptions = ref<WfDefinition[]>([])

const form = reactive({
  delegateeId: '',
  bizType: '',
  timeRange: [] as string[],
  status: 1,
  remark: '',
})

async function ensureOptionsLoaded() {
  if (userOptions.value.length === 0) {
    const [users, defs] = await Promise.all([
      listUserOptions().catch(() => []),
      listEnabledDefinitions().catch(() => []),
    ])
    userOptions.value = users || []
    defOptions.value = defs || []
  }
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

onMounted(load)
</script>

<template>
  <el-card shadow="never">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
      <el-form inline @submit.prevent="search">
        <el-form-item :label="t('common.status')">
          <el-select v-model="query.status" :placeholder="t('common.all')" clearable style="width: 130px">
            <el-option :label="t('common.enabled')" :value="1" />
            <el-option :label="t('common.disabled')" :value="0" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
      <el-button v-perm="'workflow:delegate:manage'" type="primary" @click="openDialog()">
        {{ t('workflow.delegate.add') }}
      </el-button>
    </div>

    <el-table :data="list" v-loading="loading" border stripe>
      <el-table-column prop="delegateeName" :label="t('workflow.delegate.delegatee')" width="150" />
      <el-table-column :label="t('workflow.delegate.bizType')" width="180">
        <template #default="{ row }">
          {{ row.bizType || t('workflow.delegate.allBizTypes') }}
        </template>
      </el-table-column>
      <el-table-column :label="t('workflow.delegate.startAt')" width="180">
        <template #default="{ row }">{{ formatDateTime(row.startAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('workflow.delegate.endAt')" width="180">
        <template #default="{ row }">{{ formatDateTime(row.endAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.status')" width="95">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">
            {{ row.status === 1 ? t('common.enabled') : t('common.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="remark" :label="t('workflow.delegate.remark')" min-width="160" show-overflow-tooltip />
      <el-table-column :label="t('common.createdAt')" width="180">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="190" fixed="right">
        <template #default="{ row }">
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
        </template>
      </el-table-column>
    </el-table>

    <div class="flex justify-end mt-4">
      <el-pagination
        v-model:current-page="page"
        v-model:page-size="pageSize"
        :total="total"
        layout="total, prev, pager, next"
        @current-change="load"
      />
    </div>
  </el-card>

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
          allow-create
          default-first-option
          :placeholder="t('workflow.delegate.bizTypePlaceholder')"
          class="w-full"
        >
          <el-option
            v-for="d in defOptions"
            :key="d.code"
            :label="`${d.name} (${d.code})`"
            :value="d.code"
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
