<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import SlotMount from '@/kernel/components/SlotMount.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { AuditColumns, ListPageLayout, useColumnConfig, type ColumnDef } from '@/kit'
import {
  createUser,
  deleteUser,
  getSystemOptions,
  listUsers,
  resetUserPwd,
  updateUser,
  type RoleOption,
  type SysDept,
  type SysUser,
} from '@/modules/system/api'

const { t } = useI18n()
const statusDict = useDict('sys_common_status')
const genderDict = useDict('sys_user_gender')

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listUsers,
  { keyword: '', deptId: '', status: '' },
)

const listColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'username', label: t('system.user.username'), locked: true },
  { key: 'nickname', label: t('system.user.nickname') },
  { key: 'deptName', label: t('system.user.dept') },
  { key: 'phone', label: t('system.user.phone') },
  { key: 'gender', label: t('system.user.gender') },
  { key: 'status', label: t('common.status') },
  { key: 'createdBy', label: t('common.createdBy') },
  { key: 'createdAt', label: t('common.createdAt') },
  { key: 'updatedBy', label: t('common.updatedBy') },
  { key: 'updatedAt', label: t('common.updatedAt') },
]))

const {
  visibleKeys: listVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('system.user.list', listColumnDefs)

const depts = ref<SysDept[]>([])
const roles = ref<RoleOption[]>([])

// ---------- 左侧部门树 ----------
const deptTreeRef = ref<any>(null)
const deptFilter = ref('')

function filterDeptNode(value: string, data: { name?: string }) {
  if (!value) return true
  return (data.name || '').toLowerCase().includes(value.toLowerCase())
}

watch(deptFilter, (val) => {
  deptTreeRef.value?.filter(val)
})

function onDeptClick(node: { id: string }) {
  // 不选部门即全部用户；再次点击已选部门则取消筛选
  const next = query.deptId === node.id ? '' : node.id
  query.deptId = next
  if (!next) deptTreeRef.value?.setCurrentKey(null)
  search()
}

function onReset() {
  reset()
  deptFilter.value = ''
  deptTreeRef.value?.setCurrentKey(null)
}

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
  ext: {} as Record<string, any>,
  wecomUserId: '',
  feishuOpenId: '',
})

async function loadMeta() {
  const opts = await getSystemOptions().catch(() => ({ depts: [], roles: [], menus: [] }))
  depts.value = opts.depts || []
  roles.value = opts.roles || []
  await nextTick()
  deptTreeRef.value?.setCurrentKey(null)
}

function openCreate() {
  editingId.value = ''
  Object.assign(form, {
    deptId: query.deptId || null, username: '', password: '', nickname: '', phone: '', email: '',
    gender: 'unknown', status: 1, roleIds: [], remark: '',
    ext: {}, wecomUserId: '', feishuOpenId: '',
  })
  dialogVisible.value = true
}

function openEdit(row: SysUser) {
  editingId.value = row.id
  const ext = row.ext ? { ...row.ext } : {}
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
    ext,
    wecomUserId: typeof ext.wecomUserId === 'string' ? ext.wecomUserId : '',
    feishuOpenId: typeof ext.feishuOpenId === 'string' ? ext.feishuOpenId : '',
  })
  dialogVisible.value = true
}

async function submit() {
  saving.value = true
  try {
    const { wecomUserId, feishuOpenId, ...rest } = form
    // 保留 ext 中的其它自定义键，仅更新两个推送身份字段
    const ext: Record<string, any> = { ...form.ext }
    const wecom = wecomUserId.trim()
    const feishu = feishuOpenId.trim()
    if (wecom) ext.wecomUserId = wecom
    else delete ext.wecomUserId
    if (feishu) ext.feishuOpenId = feishu
    else delete ext.feishuOpenId
    const payload = { ...rest, deptId: rest.deptId || null, ext }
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
  <div class="ba-user-page">
    <el-card shadow="never" class="ba-dept-tree-card">
      <div class="ba-dept-tree-header">
        <span class="ba-dept-tree-title">{{ t('system.user.deptTree') }}</span>
      </div>
      <el-input
        v-model="deptFilter"
        :placeholder="t('system.user.deptFilterPlaceholder')"
        :prefix-icon="Search"
        clearable
        size="small"
        class="ba-dept-tree-filter"
      />
      <div class="ba-dept-tree-body">
        <el-tree
          ref="deptTreeRef"
          :data="depts"
          node-key="id"
          :props="{ label: 'name', children: 'children' }"
          :filter-node-method="filterDeptNode"
          :expand-on-click-node="false"
          highlight-current
          default-expand-all
          @node-click="onDeptClick"
        >
          <template #default="{ data }">
            <span class="ba-dept-tree-node" :title="data.name">{{ data.name }}</span>
          </template>
        </el-tree>
      </div>
    </el-card>

    <div class="ba-user-list">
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
          <el-button :icon="Refresh" @click="onReset">{{ t('common.reset') }}</el-button>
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
      <AuditColumns :is-visible="isColVisible" />
      <el-table-column :label="t('common.actions')" width="220" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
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
          <el-form-item :label="t('system.user.wecomUserId')">
            <el-input v-model="form.wecomUserId" :placeholder="t('system.user.wecomUserIdPlaceholder')" clearable />
          </el-form-item>
          <el-form-item :label="t('system.user.feishuOpenId')">
            <el-input v-model="form.feishuOpenId" :placeholder="t('system.user.feishuOpenIdPlaceholder')" clearable />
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
    </div>
  </div>
</template>

<style scoped>
.ba-user-page {
  display: flex;
  gap: 12px;
  height: 100%;
  min-height: 0;
}

.ba-dept-tree-card {
  width: 240px;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
}

.ba-dept-tree-card :deep(.el-card__body) {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding: 12px;
}

.ba-dept-tree-header {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  margin-bottom: 10px;
}

.ba-dept-tree-title {
  font-size: 14px;
  font-weight: 600;
  color: #334155;
}

.ba-dept-tree-filter {
  flex-shrink: 0;
  margin-bottom: 8px;
}

.ba-dept-tree-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.ba-dept-tree-body :deep(.el-tree-node__content) {
  height: 32px;
  border-radius: 6px;
}

.ba-dept-tree-body :deep(.el-tree-node.is-current > .el-tree-node__content) {
  background-color: #eff6ff;
  color: #2563eb;
  font-weight: 600;
}

.ba-dept-tree-node {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  padding-right: 6px;
  font-size: 13px;
}

.ba-user-list {
  flex: 1;
  min-width: 0;
  min-height: 0;
}
</style>
