<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import SlotMount from '@/kernel/components/SlotMount.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
import { formatDateTime } from '@/utils/time'
import { createUser, deleteUser, listUsers, resetUserPwd, updateUser, type SysUser } from '@/modules/system/api'
import type { SysDept } from '@/modules/system/api'
import { getSystemOptions, type RoleOption } from '@/modules/system/api'

const { t } = useI18n()
const statusDict = useDict('sys_common_status')
const genderDict = useDict('sys_user_gender')

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listUsers,
  { keyword: '', deptId: '', status: '' },
)

const listColumnDefs: ColumnDef[] = [
  { key: 'username', label: t('system.user.username'), locked: true },
  { key: 'nickname', label: t('system.user.nickname') },
  { key: 'deptName', label: t('system.user.dept') },
  { key: 'phone', label: t('system.user.phone') },
  { key: 'gender', label: t('system.user.gender') },
  { key: 'status', label: t('common.status') },
  { key: 'createdAt', label: t('common.createdAt') },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('system.user.list', listColumnDefs)

const depts = ref<SysDept[]>([])
const roles = ref<RoleOption[]>([])

const dialogVisible = ref(false)
const editingId = ref('')
const saving = ref(false)
const form = reactive({
  deptId: '' as string | null,
  username: '',
  password: '',
  nickname: '',
  phone: '',
  email: '',
  gender: 'unknown',
  status: 1,
  roleIds: [] as string[],
  remark: '',
})

async function loadMeta() {
  const opts = await getSystemOptions().catch(() => ({ depts: [], roles: [], menus: [] }))
  depts.value = opts.depts || []
  roles.value = opts.roles || []
}

function openCreate() {
  editingId.value = ''
  const defaultRole = roles.value.find((r) => r.code === 'user')
  Object.assign(form, {
    deptId: null, username: '', password: '', nickname: '', phone: '', email: '',
    gender: 'unknown', status: 1, roleIds: defaultRole ? [defaultRole.id] : [], remark: '',
  })
  dialogVisible.value = true
}

function openEdit(row: SysUser) {
  editingId.value = row.id
  Object.assign(form, {
    deptId: row.deptId || null,
    username: row.username,
    password: '',
    nickname: row.nickname,
    phone: row.phone,
    email: row.email,
    gender: row.gender || 'unknown',
    status: row.status,
    roleIds: row.roleIds || [],
    remark: row.remark || '',
  })
  dialogVisible.value = true
}

async function submit() {
  saving.value = true
  try {
    const payload = { ...form, deptId: form.deptId || null }
    if (editingId.value) {
      await updateUser(editingId.value, payload)
      ElMessage.success(t('system.user.updated'))
    } else {
      await createUser(payload)
      ElMessage.success(t('system.user.created'))
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function onDelete(row: SysUser) {
  try {
    await ElMessageBox.confirm(t('system.user.deleteConfirm', { name: row.username }), t('common.confirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  await deleteUser(row.id)
  ElMessage.success(t('common.deleted'))
  await load()
}

async function onResetPwd(row: SysUser) {
  let value = ''
  try {
    const res = await ElMessageBox.prompt(t('system.user.resetPwdPrompt'), t('system.user.resetPwdTitle', { name: row.username }), {
      inputType: 'password',
      confirmButtonText: t('common.confirm'),
      cancelButtonText: t('common.cancel'),
    })
    value = res.value || ''
  } catch {
    return
  }
  await resetUserPwd(row.id, value)
  ElMessage.success(t('system.user.resetPwdSuccess'))
}

onMounted(() => {
  loadMeta()
  load()
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="listColumnDefs"
    :total="total"
    @refresh="load"
    @page-change="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="search">
        <el-form-item :label="t('system.user.keyword')">
          <el-input v-model="query.keyword" :placeholder="t('system.user.keywordPlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('common.status')">
          <el-select v-model="query.status" :placeholder="t('common.all')" clearable style="width: 120px">
            <el-option v-for="d in statusDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'system:user:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('system.user.addUser') }}</el-button>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isColVisible('username')" prop="username" :label="t('system.user.username')" min-width="140" show-overflow-tooltip />
      <el-table-column v-if="isColVisible('nickname')" prop="nickname" :label="t('system.user.nickname')" min-width="140" show-overflow-tooltip />
      <el-table-column v-if="isColVisible('deptName')" prop="deptName" :label="t('system.user.dept')" min-width="140" show-overflow-tooltip />
      <el-table-column v-if="isColVisible('phone')" prop="phone" :label="t('system.user.phone')" width="140" />
      <el-table-column v-if="isColVisible('gender')" :label="t('system.user.gender')" width="90">
        <template #default="{ row }"><DictTag code="sys_user_gender" :value="row.gender" /></template>
      </el-table-column>
      <el-table-column v-if="isColVisible('status')" :label="t('common.status')" width="95">
        <template #default="{ row }"><DictTag code="sys_common_status" :value="row.status" /></template>
      </el-table-column>
      <el-table-column v-if="isColVisible('createdAt')" :label="t('common.createdAt')" width="175">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="220" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button v-perm="'system:user:edit'" link type="primary" @click="openEdit(row)">{{ t('common.edit') }}</el-button>
            <el-button v-perm="'system:user:resetPwd'" link type="warning" @click="onResetPwd(row)">{{ t('system.user.resetPwd') }}</el-button>
            <el-button v-perm="'system:user:remove'" link type="danger" @click="onDelete(row)">{{ t('common.delete') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="editingId ? t('system.user.editUser') : t('system.user.addUser')" width="560px">
        <el-form :model="form" label-width="115px">
          <el-form-item :label="t('system.user.username')" required>
            <el-input v-model="form.username" :disabled="!!editingId" />
          </el-form-item>
          <el-form-item v-if="!editingId" :label="t('system.user.initPassword')">
            <el-input v-model="form.password" type="password" show-password :placeholder="t('system.user.initPasswordPlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('system.user.nickname')" required>
            <el-input v-model="form.nickname" />
          </el-form-item>
          <el-form-item :label="t('system.user.belongDept')">
            <el-tree-select
              v-model="form.deptId"
              :data="depts"
              :props="{ label: 'name', value: 'id', children: 'children' }"
              check-strictly
              clearable
              class="w-full"
            />
          </el-form-item>
          <el-form-item :label="t('system.user.roles')">
            <el-select v-model="form.roleIds" multiple class="w-full">
              <el-option v-for="r in roles" :key="r.id" :label="r.name" :value="r.id" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('system.user.phone')"><el-input v-model="form.phone" /></el-form-item>
          <el-form-item :label="t('system.user.email')"><el-input v-model="form.email" /></el-form-item>
          <el-form-item :label="t('system.user.gender')">
            <el-select v-model="form.gender" class="w-full">
              <el-option v-for="d in genderDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('common.status')">
            <el-radio-group v-model="form.status">
              <el-radio :value="1">{{ t('common.enabled') }}</el-radio>
              <el-radio :value="0">{{ t('common.disabled') }}</el-radio>
            </el-radio-group>
          </el-form-item>
          <SlotMount name="user:form-extra" :payload="{ form }" />
        </el-form>
        <template #footer>
          <el-button @click="dialogVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
