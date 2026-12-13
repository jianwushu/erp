<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { formatDateTime } from '@/utils/time'
import {
  createTenant,
  deleteTenant,
  listActivePackages,
  listTenants,
  updateTenant,
  type SysTenant,
  type SysTenantPackage,
} from '../api'

const PLATFORM_TENANT_ID = '00000000-0000-7000-8000-000000000001'

const { t } = useI18n()
const statusDict = useDict('sys_common_status')
const packages = ref<SysTenantPackage[]>([])

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listTenants,
  { keyword: '', status: '' as number | '' },
)

const dialogVisible = ref(false)
const editingId = ref('')
const saving = ref(false)
const form = reactive({
  code: '',
  name: '',
  domain: '',
  packageId: null as string | null,
  contactName: '',
  contactPhone: '',
  expireAt: null as string | null,
  status: 1,
  remark: '',
  adminPassword: '',
})

async function loadPackageOptions() {
  packages.value = (await listActivePackages().catch(() => [])) || []
}

function openDialog(row?: SysTenant) {
  editingId.value = row?.id || ''
  Object.assign(form, {
    code: row?.code || '',
    name: row?.name || '',
    domain: row?.domain || '',
    packageId: row?.packageId || null,
    contactName: row?.contactName || '',
    contactPhone: row?.contactPhone || '',
    expireAt: row?.expireAt || null,
    status: row?.status ?? 1,
    remark: row?.remark || '',
    adminPassword: '',
  })
  dialogVisible.value = true
}

async function submit() {
  saving.value = true
  try {
    const payload = {
      code: form.code,
      name: form.name,
      domain: form.domain,
      packageId: form.packageId || null,
      contactName: form.contactName,
      contactPhone: form.contactPhone,
      expireAt: form.expireAt || null,
      status: form.status,
      remark: form.remark,
      adminPassword: editingId.value ? undefined : form.adminPassword || undefined,
    }
    if (editingId.value) {
      await updateTenant(editingId.value, payload)
      ElMessage.success(t('tenant.list.updated'))
    } else {
      await createTenant(payload)
      ElMessage.success(t('tenant.list.created'))
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function onDelete(row: SysTenant) {
  try {
    await ElMessageBox.confirm(t('tenant.list.deleteConfirm', { name: row.name }), t('common.confirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  await deleteTenant(row.id)
  ElMessage.success(t('common.deleted'))
  await load()
}

onMounted(async () => {
  await Promise.all([loadPackageOptions(), load()])
})
</script>

<template>
  <el-card shadow="never">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
      <el-form inline @submit.prevent="search">
        <el-form-item :label="t('tenant.list.keyword')">
          <el-input v-model="query.keyword" :placeholder="t('tenant.list.keywordPlaceholder')" clearable />
        </el-form-item>
        <el-form-item :label="t('common.status')">
          <el-select v-model="query.status" :placeholder="t('common.all')" clearable style="width: 120px">
            <el-option v-for="d in statusDict" :key="d.value" :label="resolveDictLabel(d)" :value="Number(d.value)" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
      <el-button v-perm="'tenant:add'" type="primary" @click="openDialog()">{{ t('tenant.list.add') }}</el-button>
    </div>

    <el-table :data="list" v-loading="loading" border stripe>
      <el-table-column :label="t('tenant.list.code')" min-width="140">
        <template #default="{ row }">
          <span>{{ row.code }}</span>
          <el-tag v-if="row.id === PLATFORM_TENANT_ID" size="small" type="warning" class="ml-2">
            {{ t('tenant.list.platformTag') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="name" :label="t('tenant.list.name')" min-width="160" />
      <el-table-column prop="domain" :label="t('tenant.list.domain')" min-width="160">
        <template #default="{ row }">{{ row.domain || '-' }}</template>
      </el-table-column>
      <el-table-column :label="t('tenant.list.package')" min-width="140">
        <template #default="{ row }">{{ row.packageName || '-' }}</template>
      </el-table-column>
      <el-table-column prop="contactName" :label="t('tenant.list.contactName')" width="110" />
      <el-table-column :label="t('tenant.list.expireAt')" width="170">
        <template #default="{ row }">{{ row.expireAt ? formatDateTime(row.expireAt) : t('tenant.list.neverExpire') }}</template>
      </el-table-column>
      <el-table-column :label="t('common.status')" width="90">
        <template #default="{ row }">
          <DictTag code="sys_common_status" :value="String(row.status)" />
        </template>
      </el-table-column>
      <el-table-column :label="t('common.createdAt')" width="170">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="150" fixed="right">
        <template #default="{ row }">
          <el-button v-perm="'tenant:edit'" link type="primary" @click="openDialog(row)">{{ t('common.edit') }}</el-button>
          <el-button
            v-if="row.id !== PLATFORM_TENANT_ID"
            v-perm="'tenant:remove'"
            link
            type="danger"
            @click="onDelete(row)"
          >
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
        @change="load"
      />
    </div>
  </el-card>

  <el-dialog v-model="dialogVisible" :title="editingId ? t('tenant.list.edit') : t('tenant.list.add')" width="560px">
    <el-form :model="form" label-width="116px">
      <el-form-item :label="t('tenant.list.code')" required>
        <el-input v-model="form.code" :disabled="editingId === PLATFORM_TENANT_ID" />
      </el-form-item>
      <el-form-item :label="t('tenant.list.name')" required>
        <el-input v-model="form.name" />
      </el-form-item>
      <el-form-item :label="t('tenant.list.domain')">
        <el-input v-model="form.domain" placeholder="acme.example.com" />
      </el-form-item>
      <el-form-item v-if="editingId !== PLATFORM_TENANT_ID" :label="t('tenant.list.package')">
        <el-select v-model="form.packageId" :placeholder="t('tenant.list.noPackage')" clearable class="w-full">
          <el-option v-for="p in packages" :key="p.id" :label="p.name" :value="p.id" />
        </el-select>
      </el-form-item>
      <el-form-item v-if="!editingId" :label="t('tenant.list.adminPassword')">
        <el-input
          v-model="form.adminPassword"
          type="password"
          show-password
          :placeholder="t('tenant.list.adminPasswordPlaceholder')"
        />
      </el-form-item>
      <el-form-item :label="t('tenant.list.contactName')">
        <el-input v-model="form.contactName" />
      </el-form-item>
      <el-form-item :label="t('tenant.list.contactPhone')">
        <el-input v-model="form.contactPhone" />
      </el-form-item>
      <el-form-item :label="t('tenant.list.expireAt')">
        <el-date-picker
          v-model="form.expireAt"
          type="datetime"
          value-format="YYYY-MM-DDTHH:mm:ssZ"
          :placeholder="t('tenant.list.neverExpire')"
          clearable
          class="w-full"
        />
      </el-form-item>
      <el-form-item :label="t('common.status')">
        <el-radio-group v-model="form.status" :disabled="editingId === PLATFORM_TENANT_ID">
          <el-radio v-for="d in statusDict" :key="d.value" :value="Number(d.value)">
            {{ resolveDictLabel(d) }}
          </el-radio>
        </el-radio-group>
      </el-form-item>
      <el-form-item :label="t('tenant.list.remark')">
        <el-input v-model="form.remark" type="textarea" :rows="2" />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="dialogVisible = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>
