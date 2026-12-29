<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox, type ElTree } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import type { MenuNode } from '@/kernel/stores/auth'
import { AuditColumns, ListPageLayout, useColumnConfig, type ColumnDef } from '@/kit'
import {
  createPackage,
  deletePackage,
  listPackages,
  listSystemMenus,
  updatePackage,
  type SysTenantPackage,
} from '../api'

const { t } = useI18n()
const statusDict = useDict('sys_common_status')
const menus = ref<MenuNode[]>([])
const menuTreeRef = ref<InstanceType<typeof ElTree>>()

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listPackages,
  { keyword: '', status: '' as number | '' },
)

const listColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'name', label: t('tenant.pkg.name'), locked: true },
  { key: 'menuCount', label: t('tenant.pkg.menuCount') },
  { key: 'status', label: t('common.status') },
  { key: 'remark', label: t('tenant.pkg.remark') },
  { key: 'createdBy', label: t('common.createdBy'), defaultVisible: false },
  { key: 'createdAt', label: t('common.createdAt'), defaultVisible: false },
  { key: 'updatedBy', label: t('common.updatedBy'), defaultVisible: false },
  { key: 'updatedAt', label: t('common.updatedAt'), defaultVisible: false },
]))

const {
  visibleKeys: listVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('tenant.package.list', listColumnDefs)

const dialogVisible = ref(false)
const editingId = ref('')
const saving = ref(false)
const form = reactive({
  name: '',
  status: 1,
  remark: '',
})

function filterNonTenantMenus(nodes: MenuNode[]): MenuNode[] {
  return nodes
    .filter((n) => n.module !== 'tenant')
    .map((n) => ({
      ...n,
      children: n.children ? filterNonTenantMenus(n.children) : undefined,
    }))
}

function collectLeafIds(nodes: MenuNode[], out: Set<string>) {
  for (const n of nodes) {
    if (n.children && n.children.length > 0) {
      collectLeafIds(n.children, out)
    } else {
      out.add(n.id)
    }
  }
}

async function openDialog(row?: SysTenantPackage) {
  editingId.value = row?.id || ''
  Object.assign(form, {
    name: row?.name || '',
    status: row?.status ?? 1,
    remark: row?.remark || '',
  })
  dialogVisible.value = true
  await nextTick()
  const leafSet = new Set<string>()
  collectLeafIds(menus.value, leafSet)
  const leafMenuIds = (row?.menuIds || []).filter((id) => leafSet.has(id))
  menuTreeRef.value?.setCheckedKeys(leafMenuIds)
}

async function submit() {
  saving.value = true
  try {
    const menuIds = [
      ...((menuTreeRef.value?.getCheckedKeys(false) as string[]) || []),
      ...((menuTreeRef.value?.getHalfCheckedKeys() as string[]) || []),
    ]
    const payload = { ...form, menuIds }
    if (editingId.value) {
      await updatePackage(editingId.value, payload)
      ElMessage.success(t('tenant.pkg.updated'))
    } else {
      await createPackage(payload)
      ElMessage.success(t('tenant.pkg.created'))
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function onDelete(row: SysTenantPackage) {
  try {
    await ElMessageBox.confirm(t('tenant.pkg.deleteConfirm', { name: row.name }), t('common.confirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  await deletePackage(row.id)
  ElMessage.success(t('common.deleted'))
  await load()
}

function sortMenuCount(a: SysTenantPackage, b: SysTenantPackage): number {
  return (a.menuIds?.length || 0) - (b.menuIds?.length || 0)
}

onMounted(async () => {
  const rawMenus = await listSystemMenus().catch(() => [])
  menus.value = filterNonTenantMenus(rawMenus || [])
  await load()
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
        <el-form-item :label="t('tenant.pkg.keyword')">
          <el-input v-model="query.keyword" :placeholder="t('tenant.pkg.keywordPlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('common.status')">
          <el-select v-model="query.status" :placeholder="t('common.all')" clearable style="width: 120px">
            <el-option v-for="d in statusDict" :key="d.value" :label="resolveDictLabel(d)" :value="Number(d.value)" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'tenant:package:add'" type="primary" :icon="Plus" @click="openDialog()">{{ t('tenant.pkg.add') }}</el-button>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isColVisible('name')" prop="name" :label="t('tenant.pkg.name')" min-width="180" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('menuCount')" prop="menuIds" :label="t('tenant.pkg.menuCount')" width="120" sortable :sort-method="sortMenuCount">
        <template #default="{ row }">{{ row.menuIds?.length || 0 }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('status')" prop="status" :label="t('common.status')" width="100" sortable>
        <template #default="{ row }">
          <DictTag code="sys_common_status" :value="String(row.status)" />
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('remark')" prop="remark" :label="t('tenant.pkg.remark')" min-width="220" show-overflow-tooltip />
      <AuditColumns :is-visible="isColVisible" />
      <el-table-column :label="t('common.actions')" width="140" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-perm="'tenant:package:edit'" link type="primary" @click="openDialog(row)">{{ t('common.edit') }}</el-button>
            <el-button v-perm="'tenant:package:remove'" link type="danger" @click="onDelete(row)">{{ t('common.delete') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="editingId ? t('tenant.pkg.edit') : t('tenant.pkg.add')" width="560px">
        <el-form :model="form" label-width="110px">
          <el-form-item :label="t('tenant.pkg.name')" required>
            <el-input v-model="form.name" />
          </el-form-item>
          <el-form-item :label="t('common.status')">
            <el-radio-group v-model="form.status">
              <el-radio v-for="d in statusDict" :key="d.value" :value="Number(d.value)">
                {{ resolveDictLabel(d) }}
              </el-radio>
            </el-radio-group>
          </el-form-item>
          <el-form-item :label="t('tenant.pkg.menus')">
            <div class="w-full max-h-64 overflow-auto border border-slate-200 rounded p-2">
              <el-tree
                ref="menuTreeRef"
                :data="menus"
                node-key="id"
                show-checkbox
                default-expand-all
                :props="{ label: 'name', children: 'children' }"
              />
            </div>
          </el-form-item>
          <el-form-item :label="t('tenant.pkg.remark')">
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
