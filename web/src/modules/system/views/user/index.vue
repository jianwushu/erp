<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import SlotMount from '@/kernel/components/SlotMount.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { formatDateTime } from '@/utils/time'
import { createUser, deleteUser, listUsers, resetUserPwd, updateUser, type SysUser } from '../../api/user'
import { listDepts, type SysDept } from '../../api/dept'
import { listRoles, type SysRole } from '../../api/role'

const { t } = useI18n()
const statusDict = useDict('sys_common_status')
const genderDict = useDict('sys_user_gender')

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listUsers,
  { keyword: '', deptId: '', status: '' },
)

const depts = ref<SysDept[]>([])
const roles = ref<SysRole[]>([])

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
  const [d, r] = await Promise.all([listDepts().catch(() => []), listRoles().catch(() => [])])
  depts.value = d || []
  roles.value = r || []
}

function openCreate() {
  editingId.value = ''
  Object.assign(form, {
    deptId: null, username: '', password: '', nickname: '', phone: '', email: '',
    gender: 'unknown', status: 1, roleIds: [], remark: '',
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
  <el-card shadow="never">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
      <el-form inline @submit.prevent="search">
        <el-form-item :label="t('system.user.keyword')">
          <el-input v-model="query.keyword" :placeholder="t('system.user.keywordPlaceholder')" clearable />
        </el-form-item>
        <el-form-item :label="t('common.status')">
          <el-select v-model="query.status" :placeholder="t('common.all')" clearable style="width: 120px">
            <el-option v-for="d in statusDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
      <el-button v-perm="'system:user:add'" type="primary" @click="openCreate">{{ t('system.user.addUser') }}</el-button>
    </div>

    <el-table :data="list" v-loading="loading" border stripe>
      <el-table-column prop="username" :label="t('system.user.username')" width="140" />
      <el-table-column prop="nickname" :label="t('system.user.nickname')" width="140" />
      <el-table-column prop="deptName" :label="t('system.user.dept')" width="140" />
      <el-table-column prop="phone" :label="t('system.user.phone')" width="140" />
      <el-table-column :label="t('system.user.gender')" width="90">
        <template #default="{ row }"><DictTag code="sys_user_gender" :value="row.gender" /></template>
      </el-table-column>
      <el-table-column :label="t('common.status')" width="90">
        <template #default="{ row }"><DictTag code="sys_common_status" :value="row.status" /></template>
      </el-table-column>
      <el-table-column :label="t('common.createdAt')" min-width="170">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="230" fixed="right">
        <template #default="{ row }">
          <el-button v-perm="'system:user:edit'" link type="primary" @click="openEdit(row)">{{ t('common.edit') }}</el-button>
          <el-button v-perm="'system:user:resetPwd'" link type="warning" @click="onResetPwd(row)">{{ t('system.user.resetPwd') }}</el-button>
          <el-button v-perm="'system:user:remove'" link type="danger" @click="onDelete(row)">{{ t('common.delete') }}</el-button>
        </template>
      </el-table-column>
    </el-table>

    <div class="flex justify-end mt-4">
      <el-pagination
        v-model:current-page="page"
        v-model:page-size="pageSize"
        :total="total"
        layout="total, sizes, prev, pager, next"
        @change="load"
      />
    </div>
  </el-card>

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
