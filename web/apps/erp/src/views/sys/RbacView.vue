<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import type { ElTree } from 'element-plus'
import { api } from '@/api'

const activeTab = ref<'users' | 'roles' | 'menus' | 'depts'>('users')

const users = ref<any[]>([])
const roles = ref<any[]>([])
const menus = ref<any[]>([])
const depts = ref<any[]>([])
const warehouses = ref<any[]>([])

const dataScopeLabels: Record<number, string> = {
  1: '全部数据',
  2: '本部门数据',
  3: '本部门及下级',
  4: '仅本人数据',
  5: '自定义部门'
}

// 将平铺列表转为树形结构（供菜单树、部门树使用）
function buildTree(list: any[]) {
  const map = new Map<string, any>()
  const roots: any[] = []
  list.forEach((item) => map.set(item.id, { ...item, children: [] }))
  map.forEach((node) => {
    if (node.parentId && map.has(node.parentId)) {
      map.get(node.parentId).children.push(node)
    } else {
      roots.push(node)
    }
  })
  return roots
}

const menuTree = computed(() => buildTree(menus.value))
const deptTree = computed(() => buildTree(depts.value))

async function loadAll() {
  const [uRes, rRes, mRes, dRes, wRes] = await Promise.all([
    api.listUsers({ page: 1, pageSize: 100 }),
    api.listRoles(),
    api.listMenus(),
    api.listDepts(),
    api.listWarehouses()
  ])
  users.value = uRes?.list || []
  roles.value = rRes || []
  menus.value = mRes || []
  depts.value = dRes || []
  warehouses.value = wRes || []
}

function deptName(id?: string) {
  return depts.value.find((d) => d.id === id)?.deptName || '-'
}

function roleName(id: string) {
  return roles.value.find((r) => r.id === id)?.roleName || id
}

// ==================== 1. 用户抽屉 ====================
const userDrawer = ref(false)
const editingUserId = ref('')
const userForm = reactive({
  username: '',
  password: '',
  nickname: '',
  phone: '',
  email: '',
  deptId: '' as string | null,
  isTenantAdmin: false,
  status: 1,
  roleIds: [] as string[]
})

function openUserDrawer(row?: any) {
  editingUserId.value = row?.id || ''
  Object.assign(userForm, {
    username: row?.username || '',
    password: '',
    nickname: row?.nickname || '',
    phone: row?.phone || '',
    email: row?.email || '',
    deptId: row?.deptId || depts.value[0]?.id || null,
    isTenantAdmin: !!row?.isTenantAdmin,
    status: row?.status ?? 1,
    roleIds: row?.roleIds ? [...row.roleIds] : []
  })
  userDrawer.value = true
}

async function saveUser() {
  if (editingUserId.value) {
    await api.updateUser(editingUserId.value, userForm)
    ElMessage.success('用户信息与角色已更新')
  } else {
    if (!userForm.username || !userForm.password) {
      ElMessage.warning('请填写账号和初始密码')
      return
    }
    await api.createUser(userForm)
    ElMessage.success('用户创建成功')
  }
  userDrawer.value = false
  loadAll()
}

async function handleResetPwd(row: any) {
  const { value } = await ElMessageBox.prompt(`为用户「${row.username}」设置新密码（至少 6 位）`, '重置密码', {
    inputValue: '123456'
  })
  await api.resetUserPassword(row.id, value)
  ElMessage.success('密码已重置')
}

async function handleDeleteUser(row: any) {
  await ElMessageBox.confirm(`确认删除用户「${row.username}」？`, '删除确认', { type: 'warning' })
  await api.deleteUser(row.id)
  ElMessage.success('已删除')
  loadAll()
}

// ==================== 2. 角色与权限分配抽屉 ====================
const roleDrawer = ref(false)
const editingRoleId = ref('')
const menuTreeRef = ref<InstanceType<typeof ElTree>>()
const roleForm = reactive({
  roleCode: '',
  roleName: '',
  dataScope: 1,
  warehouseScope: 'all',
  sort: 1,
  status: 1,
  remark: '',
  menuIds: [] as string[],
  deptIds: [] as string[],
  warehouseIds: [] as string[]
})

async function openRoleDrawer(row?: any) {
  editingRoleId.value = row?.id || ''
  Object.assign(roleForm, {
    roleCode: row?.roleCode || '',
    roleName: row?.roleName || '',
    dataScope: row?.dataScope || 1,
    warehouseScope: row?.warehouseScope || 'all',
    sort: row?.sort || 1,
    status: row?.status ?? 1,
    remark: row?.remark || '',
    menuIds: row?.menuIds ? [...row.menuIds] : [],
    deptIds: row?.deptIds ? [...row.deptIds] : [],
    warehouseIds: row?.warehouseIds ? [...row.warehouseIds] : []
  })
  roleDrawer.value = true
  await nextTick()
  menuTreeRef.value?.setCheckedKeys(roleForm.menuIds, false)
}

async function saveRole() {
  const checked = (menuTreeRef.value?.getCheckedKeys(false) as string[]) || []
  const halfChecked = (menuTreeRef.value?.getHalfCheckedKeys() as string[]) || []
  roleForm.menuIds = [...new Set([...checked, ...halfChecked])]

  if (editingRoleId.value) {
    await api.updateRole(editingRoleId.value, roleForm)
    ElMessage.success('角色及菜单/数据/仓库权限已保存')
  } else {
    if (!roleForm.roleCode || !roleForm.roleName) {
      ElMessage.warning('请填写角色编码与名称')
      return
    }
    await api.createRole(roleForm)
    ElMessage.success('角色创建成功')
  }
  roleDrawer.value = false
  loadAll()
}

async function handleDeleteRole(row: any) {
  await ElMessageBox.confirm(`确认删除角色「${row.roleName}」？`, '删除确认', { type: 'warning' })
  await api.deleteRole(row.id)
  ElMessage.success('已删除')
  loadAll()
}

// ==================== 3. 菜单管理抽屉 ====================
const menuDrawer = ref(false)
const editingMenuId = ref('')
const menuForm = reactive({
  parentId: null as string | null,
  menuCode: '',
  menuType: 1,
  title: '',
  path: '',
  perms: '',
  icon: '',
  sort: 10,
  visible: true
})

function openMenuDrawer(row?: any, parentId: string | null = null) {
  editingMenuId.value = row?.id || ''
  Object.assign(menuForm, {
    parentId: row ? row.parentId || null : parentId,
    menuCode: row?.menuCode || '',
    menuType: row?.menuType ?? 1,
    title: row?.title || '',
    path: row?.path || '',
    perms: row?.perms || '',
    icon: row?.icon || '',
    sort: row?.sort ?? 10,
    visible: row?.visible ?? true
  })
  menuDrawer.value = true
}

async function saveMenu() {
  if (editingMenuId.value) {
    await api.updateMenu(editingMenuId.value, menuForm)
    ElMessage.success('菜单已更新')
  } else {
    if (!menuForm.menuCode || !menuForm.title) {
      ElMessage.warning('请填写菜单编码和名称')
      return
    }
    await api.createMenu(menuForm)
    ElMessage.success('菜单已创建')
  }
  menuDrawer.value = false
  loadAll()
}

async function handleInitMenus() {
  const res = await api.initDefaultMenus()
  ElMessage.success(`已初始化标准 ERP 菜单与权限点（新增 ${res?.inserted ?? 0} 项）`)
  loadAll()
}

async function handleDeleteMenu(row: any) {
  await ElMessageBox.confirm(`确认删除菜单「${row.title}」？`, '删除确认', { type: 'warning' })
  await api.deleteMenu(row.id)
  ElMessage.success('已删除')
  loadAll()
}

// ==================== 4. 部门管理抽屉 ====================
const deptDrawer = ref(false)
const editingDeptId = ref('')
const deptForm = reactive({
  parentId: null as string | null,
  deptCode: '',
  deptName: '',
  phone: '',
  sort: 1
})

function openDeptDrawer(row?: any, parentId: string | null = null) {
  editingDeptId.value = row?.id || ''
  Object.assign(deptForm, {
    parentId: row ? row.parentId || null : parentId,
    deptCode: row?.deptCode || '',
    deptName: row?.deptName || '',
    phone: row?.phone || '',
    sort: row?.sort ?? 1
  })
  deptDrawer.value = true
}

async function saveDept() {
  if (editingDeptId.value) {
    await api.updateDept(editingDeptId.value, deptForm)
    ElMessage.success('部门已更新')
  } else {
    if (!deptForm.deptCode || !deptForm.deptName) {
      ElMessage.warning('请填写部门编码与名称')
      return
    }
    await api.createDept(deptForm)
    ElMessage.success('部门已创建')
  }
  deptDrawer.value = false
  loadAll()
}

async function handleDeleteDept(row: any) {
  await ElMessageBox.confirm(`确认删除部门「${row.deptName}」？`, '删除确认', { type: 'warning' })
  await api.deleteDept(row.id)
  ElMessage.success('已删除')
  loadAll()
}

onMounted(loadAll)
</script>

<template>
  <div class="erp-card">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
      <el-radio-group v-model="activeTab">
        <el-radio-button value="users">用户管理 ({{ users.length }})</el-radio-button>
        <el-radio-button value="roles">角色与权限分配 ({{ roles.length }})</el-radio-button>
        <el-radio-button value="menus">菜单与权限点 ({{ menus.length }})</el-radio-button>
        <el-radio-button value="depts">组织部门 ({{ depts.length }})</el-radio-button>
      </el-radio-group>

      <div class="flex gap-2">
        <el-button v-if="activeTab === 'users'" type="primary" @click="openUserDrawer()">+ 新建用户</el-button>
        <el-button v-if="activeTab === 'roles'" type="primary" @click="openRoleDrawer()">+ 新建角色</el-button>
        <template v-if="activeTab === 'menus'">
          <el-button type="warning" plain @click="handleInitMenus">一键初始化默认菜单树</el-button>
          <el-button type="primary" @click="openMenuDrawer()">+ 新建菜单/权限点</el-button>
        </template>
        <el-button v-if="activeTab === 'depts'" type="primary" @click="openDeptDrawer()">+ 新建部门</el-button>
      </div>
    </div>

    <!-- 1. 用户列表 -->
    <el-table v-if="activeTab === 'users'" :data="users" border stripe>
      <el-table-column prop="username" label="登录账号" width="130" />
      <el-table-column prop="nickname" label="姓名" width="120" />
      <el-table-column label="所属部门" width="130">
        <template #default="{ row }">{{ deptName(row.deptId) }}</template>
      </el-table-column>
      <el-table-column label="已分配角色" min-width="200">
        <template #default="{ row }">
          <div class="flex flex-wrap gap-1">
            <el-tag v-if="row.isTenantAdmin" size="small" type="danger">租户超管</el-tag>
            <el-tag v-for="rid in row.roleIds" :key="rid" size="small" type="primary" effect="plain">{{ roleName(rid) }}</el-tag>
          </div>
        </template>
      </el-table-column>
      <el-table-column label="状态" width="80" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">{{ row.status === 1 ? '启用' : '停用' }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="210" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="openUserDrawer(row)">编辑 / 配角色</el-button>
          <el-button link type="warning" @click="handleResetPwd(row)">重置密码</el-button>
          <el-button v-if="!row.isTenantAdmin" link type="danger" @click="handleDeleteUser(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <!-- 2. 角色与权限列表 -->
    <el-table v-if="activeTab === 'roles'" :data="roles" border stripe>
      <el-table-column prop="roleCode" label="角色编码" width="140" />
      <el-table-column prop="roleName" label="角色名称" width="140" />
      <el-table-column label="组织数据权限" width="130">
        <template #default="{ row }">
          <el-tag size="small" type="info">{{ dataScopeLabels[row.dataScope] || '全部' }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="仓库数据权限" width="140">
        <template #default="{ row }">
          <el-tag size="small" :type="row.warehouseScope === 'custom' ? 'warning' : 'success'">
            {{ row.warehouseScope === 'custom' ? `指定仓库 (${row.warehouseIds?.length || 0})` : '全部仓库' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="菜单/按钮权限数" width="130" align="center">
        <template #default="{ row }">{{ row.menuIds?.length || 0 }} 项</template>
      </el-table-column>
      <el-table-column prop="remark" label="备注" min-width="160" />
      <el-table-column label="操作" width="200" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="openRoleDrawer(row)">编辑与分配权限</el-button>
          <el-button v-if="row.roleCode !== 'tenant_admin'" link type="danger" @click="handleDeleteRole(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <!-- 3. 菜单与权限点树表 -->
    <el-table v-if="activeTab === 'menus'" :data="menuTree" row-key="id" default-expand-all border stripe>
      <el-table-column prop="title" label="菜单 / 权限名称" min-width="220" />
      <el-table-column label="类型" width="90" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="row.menuType === 0 ? 'info' : row.menuType === 1 ? 'primary' : 'warning'">
            {{ row.menuType === 0 ? '目录' : row.menuType === 1 ? '菜单' : '按钮/字段' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="perms" label="权限标识 (perms)" min-width="180" />
      <el-table-column prop="path" label="路由路径" min-width="160" />
      <el-table-column prop="sort" label="排序" width="70" align="center" />
      <el-table-column label="操作" width="190" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="openMenuDrawer(undefined, row.id)">加子项</el-button>
          <el-button link type="primary" @click="openMenuDrawer(row)">编辑</el-button>
          <el-button link type="danger" @click="handleDeleteMenu(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <!-- 4. 组织部门树表 -->
    <el-table v-if="activeTab === 'depts'" :data="deptTree" row-key="id" default-expand-all border stripe>
      <el-table-column prop="deptName" label="部门名称" min-width="200" />
      <el-table-column prop="deptCode" label="部门编码" width="140" />
      <el-table-column prop="phone" label="联系电话" width="140" />
      <el-table-column prop="sort" label="排序" width="80" align="center" />
      <el-table-column label="操作" width="190" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="openDeptDrawer(undefined, row.id)">加子部门</el-button>
          <el-button link type="primary" @click="openDeptDrawer(row)">编辑</el-button>
          <el-button v-if="row.deptCode !== 'ROOT'" link type="danger" @click="handleDeleteDept(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <!-- 抽屉 1：用户编辑 -->
    <el-drawer v-model="userDrawer" :title="editingUserId ? '编辑用户与角色' : '新建用户'" size="460px">
      <el-form :model="userForm" label-width="95px">
        <el-form-item label="登录账号" required>
          <el-input v-model="userForm.username" :disabled="!!editingUserId" />
        </el-form-item>
        <el-form-item v-if="!editingUserId" label="初始密码" required>
          <el-input v-model="userForm.password" type="password" show-password />
        </el-form-item>
        <el-form-item label="姓名"><el-input v-model="userForm.nickname" /></el-form-item>
        <el-form-item label="所属部门">
          <el-select v-model="userForm.deptId" clearable class="w-full">
            <el-option v-for="d in depts" :key="d.id" :label="d.deptName" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="分配角色">
          <el-select v-model="userForm.roleIds" multiple class="w-full" placeholder="可多选，多角色数据权限自动取并集">
            <el-option v-for="r in roles" :key="r.id" :label="r.roleName" :value="r.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="手机号"><el-input v-model="userForm.phone" /></el-form-item>
        <el-form-item label="租户超管"><el-switch v-model="userForm.isTenantAdmin" /></el-form-item>
        <el-form-item label="启用状态">
          <el-switch v-model="userForm.status" :active-value="1" :inactive-value="0" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="userDrawer = false">取消</el-button>
        <el-button type="primary" @click="saveUser">保存</el-button>
      </template>
    </el-drawer>

    <!-- 抽屉 2：角色与菜单/部门/仓库权限分配 -->
    <el-drawer v-model="roleDrawer" :title="editingRoleId ? '编辑角色与权限分配' : '新建角色'" size="540px">
      <el-form :model="roleForm" label-width="105px">
        <div class="grid grid-cols-2 gap-3">
          <el-form-item label="角色编码" required>
            <el-input v-model="roleForm.roleCode" :disabled="!!editingRoleId" />
          </el-form-item>
          <el-form-item label="角色名称" required>
            <el-input v-model="roleForm.roleName" />
          </el-form-item>
        </div>

        <el-form-item label="组织数据权限">
          <el-select v-model="roleForm.dataScope" class="w-full">
            <el-option v-for="(label, val) in dataScopeLabels" :key="val" :label="label" :value="Number(val)" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="roleForm.dataScope === 5" label="自定义部门">
          <el-select v-model="roleForm.deptIds" multiple class="w-full">
            <el-option v-for="d in depts" :key="d.id" :label="d.deptName" :value="d.id" />
          </el-select>
        </el-form-item>

        <el-form-item label="仓库数据权限">
          <el-radio-group v-model="roleForm.warehouseScope">
            <el-radio value="all">全部仓库</el-radio>
            <el-radio value="custom">指定仓库</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="roleForm.warehouseScope === 'custom'" label="授权仓库">
          <el-select v-model="roleForm.warehouseIds" multiple class="w-full" placeholder="勾选该角色可操作的仓库">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>

        <el-form-item label="菜单与权限树">
          <div class="w-full border border-slate-200 rounded p-2 max-h-72 overflow-auto">
            <el-tree
              v-if="menuTree.length > 0"
              ref="menuTreeRef"
              :data="menuTree"
              node-key="id"
              show-checkbox
              default-expand-all
              :props="{ label: 'title', children: 'children' }"
            />
            <div v-else class="text-xs text-slate-400 p-2">
              暂无菜单，请先到「菜单与权限点」点击「一键初始化默认菜单树」。
            </div>
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="roleDrawer = false">取消</el-button>
        <el-button type="primary" @click="saveRole">保存权限</el-button>
      </template>
    </el-drawer>

    <!-- 抽屉 3：菜单编辑 -->
    <el-drawer v-model="menuDrawer" :title="editingMenuId ? '编辑菜单/权限' : '新建菜单/权限'" size="440px">
      <el-form :model="menuForm" label-width="95px">
        <el-form-item label="上级菜单">
          <el-select v-model="menuForm.parentId" clearable class="w-full" placeholder="留空为顶级">
            <el-option v-for="m in menus" :key="m.id" :label="m.title" :value="m.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="类型">
          <el-radio-group v-model="menuForm.menuType">
            <el-radio :value="0">目录</el-radio>
            <el-radio :value="1">菜单</el-radio>
            <el-radio :value="2">按钮 / 字段权限</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="编码" required><el-input v-model="menuForm.menuCode" :disabled="!!editingMenuId" /></el-form-item>
        <el-form-item label="名称" required><el-input v-model="menuForm.title" /></el-form-item>
        <el-form-item label="权限标识"><el-input v-model="menuForm.perms" placeholder="如 scm:po:approve / scm:inv_cost:view" /></el-form-item>
        <el-form-item v-if="menuForm.menuType !== 2" label="路由路径"><el-input v-model="menuForm.path" /></el-form-item>
        <el-form-item label="排序"><el-input-number v-model="menuForm.sort" :min="0" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="menuDrawer = false">取消</el-button>
        <el-button type="primary" @click="saveMenu">保存</el-button>
      </template>
    </el-drawer>

    <!-- 抽屉 4：部门编辑 -->
    <el-drawer v-model="deptDrawer" :title="editingDeptId ? '编辑部门' : '新建部门'" size="420px">
      <el-form :model="deptForm" label-width="90px">
        <el-form-item label="上级部门">
          <el-select v-model="deptForm.parentId" clearable class="w-full" placeholder="留空为根部门">
            <el-option v-for="d in depts" :key="d.id" :label="d.deptName" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="部门编码" required><el-input v-model="deptForm.deptCode" :disabled="!!editingDeptId" /></el-form-item>
        <el-form-item label="部门名称" required><el-input v-model="deptForm.deptName" /></el-form-item>
        <el-form-item label="联系电话"><el-input v-model="deptForm.phone" /></el-form-item>
        <el-form-item label="排序"><el-input-number v-model="deptForm.sort" :min="0" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="deptDrawer = false">取消</el-button>
        <el-button type="primary" @click="saveDept">保存</el-button>
      </template>
    </el-drawer>
  </div>
</template>
