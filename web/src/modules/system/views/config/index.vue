<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/kernel/stores/auth'
import { AuditColumns, ListPageLayout, useColumnConfig, type ColumnDef } from '@/kit'
import { createConfig, deleteConfig, listConfigs, updateConfig, type SysConfig } from '../../api/config'

const { t } = useI18n()
const loading = ref(false)
const list = ref<SysConfig[]>([])
const keyword = ref('')
const dialogVisible = ref(false)
const editingId = ref('')
const saving = ref(false)

const form = reactive({ name: '', key: '', value: '', remark: '' })

const listColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'name', label: t('system.config.name'), locked: true },
  { key: 'key', label: t('system.config.key') },
  { key: 'value', label: t('system.config.value') },
  { key: 'isBuiltin', label: t('system.config.builtin') },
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
} = useColumnConfig('system.config.list', listColumnDefs)

async function load() {
  loading.value = true
  try {
    list.value = (await listConfigs({ keyword: keyword.value })) || []
  } finally {
    loading.value = false
  }
}

function reset() {
  keyword.value = ''
  load()
}

function openDialog(row?: SysConfig) {
  editingId.value = row?.id || ''
  Object.assign(form, { name: row?.name || '', key: row?.key || '', value: row?.value || '', remark: row?.remark || '' })
  dialogVisible.value = true
}

async function submit() {
  saving.value = true
  try {
    if (editingId.value) {
      await updateConfig(editingId.value, form)
    } else {
      await createConfig(form)
    }
    ElMessage.success(t('system.config.saved'))
    dialogVisible.value = false
    if (form.key.startsWith('sys.site.')) {
      void useAuthStore().fetchMe()
    }
    await load()
  } finally {
    saving.value = false
  }
}

async function onDelete(row: SysConfig) {
  try {
    await ElMessageBox.confirm(t('system.config.deleteConfirm', { name: row.name }), t('common.confirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  await deleteConfig(row.id)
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
    <template #search>
      <el-form :inline="true" @submit.prevent="load">
        <el-form-item :label="t('system.config.name')">
          <el-input v-model="keyword" :placeholder="t('system.config.keywordPlaceholder')" clearable style="width: 240px" @keyup.enter="load" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'system:config:add'" type="primary" :icon="Plus" @click="openDialog()">{{ t('system.config.addConfig') }}</el-button>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isColVisible('name')" prop="name" :label="t('system.config.name')" min-width="180" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('key')" prop="key" :label="t('system.config.key')" min-width="200" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('value')" prop="value" :label="t('system.config.value')" min-width="180" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('isBuiltin')" prop="isBuiltin" :label="t('system.config.builtin')" width="100" sortable>
        <template #default="{ row }">
          <el-tag size="small" :type="row.isBuiltin ? 'warning' : 'info'">{{ row.isBuiltin ? t('common.yes') : t('common.no') }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('remark')" prop="remark" :label="t('common.remark')" min-width="200" show-overflow-tooltip />
      <AuditColumns :is-visible="isColVisible" />
      <el-table-column :label="t('common.actions')" width="130" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-perm="'system:config:edit'" link type="primary" @click="openDialog(row)">{{ t('common.edit') }}</el-button>
            <el-button v-if="!row.isBuiltin" v-perm="'system:config:remove'" link type="danger" @click="onDelete(row)">{{ t('common.delete') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="editingId ? t('system.config.editConfig') : t('system.config.addConfig')" width="500px">
        <el-form :model="form" label-width="100px">
          <el-form-item :label="t('system.config.name')" required><el-input v-model="form.name" /></el-form-item>
          <el-form-item :label="t('system.config.key')" required><el-input v-model="form.key" :disabled="!!editingId" /></el-form-item>
          <el-form-item :label="t('system.config.value')" required><el-input v-model="form.value" /></el-form-item>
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
