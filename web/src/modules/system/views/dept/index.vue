<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { AuditColumns, ListPageLayout, sortNumeric, useColumnConfig, type ColumnDef } from '@/kit'
import { createDept, deleteDept, listDepts, updateDept, type SysDept } from '../../api/dept'

const { t } = useI18n()
const loading = ref(false)
const tree = ref<SysDept[]>([])
const dialogVisible = ref(false)
const editingId = ref('')
const saving = ref(false)

const form = reactive({
  parentId: null as string | null,
  name: '',
  sort: 0,
  leader: '',
  phone: '',
  email: '',
  status: 1,
})

const listColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'name', label: t('system.dept.name'), locked: true },
  { key: 'leader', label: t('system.dept.leader') },
  { key: 'phone', label: t('system.dept.phone') },
  { key: 'sort', label: t('common.sort') },
  { key: 'status', label: t('common.status') },
  { key: 'createdBy', label: t('common.createdBy'), defaultVisible: false },
  { key: 'createdAt', label: t('common.createdAt'), defaultVisible: false },
  { key: 'updatedBy', label: t('common.updatedBy'), defaultVisible: false },
  { key: 'updatedAt', label: t('common.updatedAt'), defaultVisible: false },
]))

const {
  visibleKeys: listVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('system.dept.list', listColumnDefs)

async function load() {
  loading.value = true
  try {
    tree.value = (await listDepts()) || []
  } finally {
    loading.value = false
  }
}

function openCreate(parentId: string | null = null) {
  editingId.value = ''
  Object.assign(form, { parentId, name: '', sort: 0, leader: '', phone: '', email: '', status: 1 })
  dialogVisible.value = true
}

function openEdit(row: SysDept) {
  editingId.value = row.id
  Object.assign(form, {
    parentId: row.parentId || null,
    name: row.name,
    sort: row.sort,
    leader: row.leader,
    phone: row.phone,
    email: row.email,
    status: row.status,
  })
  dialogVisible.value = true
}

async function submit() {
  saving.value = true
  try {
    if (editingId.value) {
      await updateDept(editingId.value, form)
      ElMessage.success(t('system.dept.updated'))
    } else {
      await createDept(form)
      ElMessage.success(t('system.dept.created'))
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function onDelete(row: SysDept) {
  try {
    await ElMessageBox.confirm(t('system.dept.deleteConfirm', { name: row.name }), t('common.confirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  await deleteDept(row.id)
  ElMessage.success(t('common.deleted'))
  await load()
}

onMounted(load)
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    :loading="loading"
    :columns="listColumnDefs"
    @refresh="load"
    @reset-columns="resetListColumns"
  >
    <template #toolbar>
      <el-button v-perm="'system:dept:add'" type="primary" :icon="Plus" @click="openCreate(null)">{{ t('system.dept.addDept') }}</el-button>
    </template>

    <el-table :data="tree" v-loading="loading" height="100%" row-key="id" default-expand-all border>
      <el-table-column v-if="isColVisible('name')" prop="name" :label="t('system.dept.name')" min-width="220" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('leader')" prop="leader" :label="t('system.dept.leader')" min-width="140" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('phone')" prop="phone" :label="t('system.dept.phone')" min-width="150" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('sort')" prop="sort" :label="t('common.sort')" width="80" sortable :sort-method="sortNumeric('sort')" />
      <el-table-column v-if="isColVisible('status')" prop="status" :label="t('common.status')" width="95" sortable>
        <template #default="{ row }"><DictTag code="sys_common_status" :value="row.status" /></template>
      </el-table-column>
      <AuditColumns :is-visible="isColVisible" />
      <el-table-column :label="t('common.actions')" width="200" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-perm="'system:dept:add'" link type="primary" @click="openCreate(row.id)">{{ t('system.dept.addChild') }}</el-button>
            <el-button v-perm="'system:dept:edit'" link type="primary" @click="openEdit(row)">{{ t('common.edit') }}</el-button>
            <el-button v-perm="'system:dept:remove'" link type="danger" @click="onDelete(row)">{{ t('common.delete') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="editingId ? t('system.dept.editDept') : t('system.dept.addDept')" width="520px">
        <el-form :model="form" label-width="120px">
          <el-form-item :label="t('system.dept.parentDept')">
            <el-tree-select
              v-model="form.parentId"
              :data="tree"
              :props="{ label: 'name', value: 'id', children: 'children' }"
              check-strictly
              clearable
              class="w-full"
            />
          </el-form-item>
          <el-form-item :label="t('system.dept.name')" required><el-input v-model="form.name" /></el-form-item>
          <el-form-item :label="t('system.dept.leader')"><el-input v-model="form.leader" /></el-form-item>
          <el-form-item :label="t('system.dept.phone')"><el-input v-model="form.phone" /></el-form-item>
          <el-form-item :label="t('system.dept.email')"><el-input v-model="form.email" /></el-form-item>
          <el-form-item :label="t('common.sort')"><el-input-number v-model="form.sort" :min="0" /></el-form-item>
          <el-form-item :label="t('common.status')">
            <el-radio-group v-model="form.status">
              <el-radio :value="1">{{ t('common.enabled') }}</el-radio>
              <el-radio :value="0">{{ t('common.disabled') }}</el-radio>
            </el-radio-group>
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
