<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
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
  <el-card shadow="never">
    <div class="flex justify-end mb-4">
      <el-button v-perm="'system:dept:add'" type="primary" @click="openCreate(null)">{{ t('system.dept.addDept') }}</el-button>
    </div>

    <el-table :data="tree" v-loading="loading" row-key="id" default-expand-all border>
      <el-table-column prop="name" :label="t('system.dept.name')" min-width="200" />
      <el-table-column prop="leader" :label="t('system.dept.leader')" width="130" />
      <el-table-column prop="phone" :label="t('system.dept.phone')" width="140" />
      <el-table-column prop="sort" :label="t('common.sort')" width="80" />
      <el-table-column :label="t('common.status')" width="90">
        <template #default="{ row }"><DictTag code="sys_common_status" :value="row.status" /></template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="210" fixed="right">
        <template #default="{ row }">
          <el-button v-perm="'system:dept:add'" link type="primary" @click="openCreate(row.id)">{{ t('system.dept.addChild') }}</el-button>
          <el-button v-perm="'system:dept:edit'" link type="primary" @click="openEdit(row)">{{ t('common.edit') }}</el-button>
          <el-button v-perm="'system:dept:remove'" link type="danger" @click="onDelete(row)">{{ t('common.delete') }}</el-button>
        </template>
      </el-table-column>
    </el-table>
  </el-card>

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
