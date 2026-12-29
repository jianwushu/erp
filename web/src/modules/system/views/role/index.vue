<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox, type ElTree } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { resolveDictLabel } from '@/kernel/i18n'
import type { MenuNode } from '@/kernel/stores/auth'
import { AuditColumns, ListPageLayout, sortNumeric, useColumnConfig, type ColumnDef } from '@/kit'
import {
  createRole,
  deleteRole,
  getSystemOptions,
  listRoles,
  updateRole,
  type SysDept,
  type SysRole,
} from '@/modules/system/api'

const { t } = useI18n()
const dataScopeDict = useDict('sys_data_scope')
const loading = ref(false)
const list = ref<SysRole[]>([])
const menus = ref<MenuNode[]>([])
const depts = ref<SysDept[]>([])
const keyword = ref('')

const dialogVisible = ref(false)
const editingId = ref('')
const saving = ref(false)
const menuTreeRef = ref<InstanceType<typeof ElTree>>()
const deptTreeRef = ref<InstanceType<typeof ElTree>>()

const form = reactive({
  name: '',
  code: '',
  sort: 0,
  dataScope: 5,
  status: 1,
  remark: '',
})

const listColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'name', label: t('system.role.name'), locked: true },
  { key: 'code', label: t('system.role.code') },
  { key: 'dataScope', label: t('system.role.dataScope') },
  { key: 'sort', label: t('common.sort') },
  { key: 'status', label: t('common.status') },
  { key: 'remark', label: t('common.remark') },
  { key: 'createdBy', label: t('common.createdBy'), defaultVisible: false },
  { key: 'createdAt', label: t('common.createdAt'), defaultVisible: false },
  { key: 'updatedBy', label: t('common.updatedBy'), defaultVisible: false },
  { key: 'updatedAt', label: t('common.updatedAt'), defaultVisible: false },
]))

const {
  visibleKeys: listVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('system.role.list', listColumnDefs)

async function load() {
  loading.value = true
  try {
    list.value = (await listRoles({ keyword: keyword.value })) || []
  } finally {
    loading.value = false
  }
}

function reset() {
  keyword.value = ''
  load()
}

const VIRTUAL_VIEW_SUFFIX = '::view'
const HIDDEN_EDIT_COMPONENT_SUFFIX = '/edit/index'

interface PermTreeNode extends MenuNode {
  isVirtualView?: boolean
  children?: PermTreeNode[]
}

// 列表页 ID -> 同级隐藏编辑页 IDs（如 pur/order/index -> pur/order/edit/index），
// 角色授权树隐藏这些无独立权限码的编辑路由节点，提交时随列表页自动补齐，避免手工配角色遗漏导致编辑页 404。
const hiddenEditByListId = ref<Map<string, string[]>>(new Map())

function collectHiddenEditLinks(nodes: MenuNode[]): { linkMap: Map<string, string[]>; hiddenIds: Set<string> } {
  const listByComponent = new Map<string, string>()
  const hiddenEditNodes: MenuNode[] = []

  const walk = (items: MenuNode[]) => {
    for (const n of items) {
      if (n.menuType === 'M' && n.component) {
        if (n.visible === false && !n.perms && n.component.endsWith(HIDDEN_EDIT_COMPONENT_SUFFIX)) {
          hiddenEditNodes.push(n)
        } else {
          listByComponent.set(n.component, n.id)
        }
      }
      if (n.children && n.children.length > 0) walk(n.children)
    }
  }
  walk(nodes)

  const linkMap = new Map<string, string[]>()
  const hiddenIds = new Set<string>()
  for (const editNode of hiddenEditNodes) {
    const listComponent = editNode.component.slice(0, -HIDDEN_EDIT_COMPONENT_SUFFIX.length) + '/index'
    const listId = listByComponent.get(listComponent)
    if (listId) {
      const arr = linkMap.get(listId) || []
      arr.push(editNode.id)
      linkMap.set(listId, arr)
      hiddenIds.add(editNode.id)
    }
  }
  return { linkMap, hiddenIds }
}

function buildPermTree(nodes: MenuNode[], hiddenIds: Set<string>): PermTreeNode[] {
  const out: PermTreeNode[] = []
  for (const n of nodes) {
    if (hiddenIds.has(n.id)) continue
    const children = n.children && n.children.length > 0 ? buildPermTree(n.children, hiddenIds) : []
    // 页面(M)若带有子按钮且自身有查询权限，自动在子节点首位合成「查看页面（仅只读）」叶子，
    // 解决 el-tree 级联模式下只给页面查询权无法勾选及回显丢失的问题。
    if (n.menuType === 'M' && children.length > 0 && n.perms) {
      children.unshift({
        id: `${n.id}${VIRTUAL_VIEW_SUFFIX}`,
        name: t('system.role.virtualViewPage'),
        menuType: 'B',
        perms: n.perms,
        isVirtualView: true,
      } as PermTreeNode)
    }
    out.push({ ...n, children })
  }
  return out
}

function collectLeafIds(nodes: PermTreeNode[], out: Set<string>) {
  for (const n of nodes) {
    if (n.children && n.children.length > 0) {
      collectLeafIds(n.children, out)
    } else {
      out.add(n.id)
    }
  }
}

async function openDialog(row?: SysRole) {
  editingId.value = row?.id || ''
  Object.assign(form, {
    name: row?.name || '',
    code: row?.code || '',
    sort: row?.sort || 0,
    dataScope: row?.dataScope || 5,
    status: row?.status ?? 1,
    remark: row?.remark || '',
  })
  dialogVisible.value = true
  await nextTick()
  const leafSet = new Set<string>()
  collectLeafIds(menus.value as PermTreeNode[], leafSet)
  const rawSet = new Set(row?.menuIds || [])
  const checkedKeys: string[] = []
  for (const leafId of leafSet) {
    if (leafId.endsWith(VIRTUAL_VIEW_SUFFIX)) {
      const parentId = leafId.slice(0, -VIRTUAL_VIEW_SUFFIX.length)
      if (rawSet.has(parentId)) checkedKeys.push(leafId)
    } else if (rawSet.has(leafId)) {
      checkedKeys.push(leafId)
    }
  }
  menuTreeRef.value?.setCheckedKeys(checkedKeys)
  deptTreeRef.value?.setCheckedKeys(row?.deptIds || [])
}

async function submit() {
  saving.value = true
  try {
    const rawKeys = [
      ...((menuTreeRef.value?.getCheckedKeys(false) as string[]) || []),
      ...((menuTreeRef.value?.getHalfCheckedKeys() as string[]) || []),
    ]
    const menuIdSet = new Set<string>()
    for (const k of rawKeys) {
      if (k.endsWith(VIRTUAL_VIEW_SUFFIX)) {
        menuIdSet.add(k.slice(0, -VIRTUAL_VIEW_SUFFIX.length))
      } else {
        menuIdSet.add(k)
      }
    }
    for (const listId of Array.from(menuIdSet)) {
      const editIds = hiddenEditByListId.value.get(listId)
      if (editIds) {
        for (const eid of editIds) menuIdSet.add(eid)
      }
    }
    const menuIds = Array.from(menuIdSet)
    const deptIds = form.dataScope === 2 ? ((deptTreeRef.value?.getCheckedKeys(false) as string[]) || []) : []
    const payload = { ...form, menuIds, deptIds }
    if (editingId.value) {
      await updateRole(editingId.value, payload)
      ElMessage.success(t('system.role.updated'))
    } else {
      await createRole(payload)
      ElMessage.success(t('system.role.created'))
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function onDelete(row: SysRole) {
  try {
    await ElMessageBox.confirm(t('system.role.deleteConfirm', { name: row.name }), t('common.confirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  await deleteRole(row.id)
  ElMessage.success(t('common.deleted'))
  await load()
}

onMounted(async () => {
  const opts = await getSystemOptions().catch(() => ({ depts: [], roles: [], menus: [] }))
  const rawMenus = opts.menus || []
  const { linkMap, hiddenIds } = collectHiddenEditLinks(rawMenus)
  hiddenEditByListId.value = linkMap
  menus.value = buildPermTree(rawMenus, hiddenIds)
  depts.value = opts.depts || []
  await load()
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    :loading="loading"
    :columns="listColumnDefs"
    @refresh="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="load">
        <el-form-item :label="t('system.role.name')">
          <el-input v-model="keyword" :placeholder="t('system.role.keywordPlaceholder')" clearable style="width: 220px" @keyup.enter="load" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'system:role:add'" type="primary" :icon="Plus" @click="openDialog()">{{ t('system.role.addRole') }}</el-button>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isColVisible('name')" prop="name" :label="t('system.role.name')" min-width="160" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('code')" prop="code" :label="t('system.role.code')" min-width="140" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('dataScope')" prop="dataScope" :label="t('system.role.dataScope')" width="160" sortable :sort-method="sortNumeric('dataScope')">
        <template #default="{ row }"><DictTag code="sys_data_scope" :value="row.dataScope" /></template>
      </el-table-column>
      <el-table-column v-if="isColVisible('sort')" prop="sort" :label="t('common.sort')" width="80" sortable :sort-method="sortNumeric('sort')" />
      <el-table-column v-if="isColVisible('status')" prop="status" :label="t('common.status')" width="95" sortable>
        <template #default="{ row }"><DictTag code="sys_common_status" :value="row.status" /></template>
      </el-table-column>
      <el-table-column v-if="isColVisible('remark')" prop="remark" :label="t('common.remark')" min-width="200" show-overflow-tooltip />
      <AuditColumns :is-visible="isColVisible" />
      <el-table-column :label="t('common.actions')" width="140" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-if="!row.isBuiltin" v-perm="'system:role:edit'" link type="primary" @click="openDialog(row)">{{ t('common.edit') }}</el-button>
            <el-button v-if="!row.isBuiltin" v-perm="'system:role:remove'" link type="danger" @click="onDelete(row)">{{ t('common.delete') }}</el-button>
            <el-tag v-if="row.isBuiltin" size="small" type="info">{{ t('system.role.builtin') }}</el-tag>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="editingId ? t('system.role.editRole') : t('system.role.addRole')" width="600px">
        <el-form :model="form" label-width="130px">
          <el-form-item :label="t('system.role.name')" required><el-input v-model="form.name" /></el-form-item>
          <el-form-item :label="t('system.role.code')" required><el-input v-model="form.code" /></el-form-item>
          <el-form-item :label="t('system.role.dataPerm')">
            <el-select v-model="form.dataScope" class="w-full">
              <el-option v-for="d in dataScopeDict" :key="d.value" :label="resolveDictLabel(d)" :value="Number(d.value)" />
            </el-select>
          </el-form-item>
          <el-form-item v-if="form.dataScope === 2" :label="t('system.role.customDepts')">
            <div class="w-full max-h-40 overflow-auto border rounded p-2">
              <el-tree
                ref="deptTreeRef"
                :data="depts"
                node-key="id"
                show-checkbox
                check-strictly
                default-expand-all
                :props="{ label: 'name', children: 'children' }"
              />
            </div>
          </el-form-item>
          <el-form-item :label="t('system.role.menuPerms')">
            <div class="w-full max-h-72 overflow-auto border rounded p-2">
              <el-tree ref="menuTreeRef" :data="menus" node-key="id" show-checkbox :props="{ label: 'name', children: 'children' }">
                <template #default="{ data }">
                  <span class="inline-flex items-center gap-1.5 text-xs">
                    <el-tag v-if="data.menuType === 'D'" size="small" type="info" effect="plain">{{ t('system.role.tagDir') }}</el-tag>
                    <el-tag v-else-if="data.menuType === 'M'" size="small" type="primary" effect="plain">{{ t('system.role.tagPage') }}</el-tag>
                    <el-tag v-else-if="data.isVirtualView" size="small" type="success" effect="plain">{{ t('system.role.tagQuery') }}</el-tag>
                    <el-tag v-else size="small" type="warning" effect="plain">{{ t('system.role.tagButton') }}</el-tag>
                    <span>{{ data.name }}</span>
                  </span>
                </template>
              </el-tree>
            </div>
          </el-form-item>
          <el-form-item :label="t('common.remark')"><el-input v-model="form.remark" type="textarea" /></el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="dialogVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
