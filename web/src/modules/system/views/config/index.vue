<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { createConfig, deleteConfig, listConfigs, updateConfig, type SysConfig } from '../../api/config'

const { t } = useI18n()
const loading = ref(false)
const list = ref<SysConfig[]>([])
const keyword = ref('')
const dialogVisible = ref(false)
const editingId = ref('')
const saving = ref(false)

const form = reactive({ name: '', key: '', value: '', remark: '' })

async function load() {
  loading.value = true
  try {
    list.value = (await listConfigs({ keyword: keyword.value })) || []
  } finally {
    loading.value = false
  }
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
  <el-card shadow="never">
    <div class="flex items-center justify-between mb-4">
      <div class="flex gap-2">
        <el-input v-model="keyword" :placeholder="t('system.config.keywordPlaceholder')" clearable style="width: 240px" @keyup.enter="load" />
        <el-button type="primary" @click="load">{{ t('common.search') }}</el-button>
      </div>
      <el-button v-perm="'system:config:add'" type="primary" @click="openDialog()">{{ t('system.config.addConfig') }}</el-button>
    </div>

    <el-table :data="list" v-loading="loading" border stripe>
      <el-table-column prop="name" :label="t('system.config.name')" width="180" />
      <el-table-column prop="key" :label="t('system.config.key')" width="220" />
      <el-table-column prop="value" :label="t('system.config.value')" width="180" />
      <el-table-column :label="t('system.config.builtin')" width="90">
        <template #default="{ row }">
          <el-tag size="small" :type="row.isBuiltin ? 'warning' : 'info'">{{ row.isBuiltin ? t('common.yes') : t('common.no') }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="remark" :label="t('common.remark')" />
      <el-table-column :label="t('common.actions')" width="140" fixed="right">
        <template #default="{ row }">
          <el-button v-perm="'system:config:edit'" link type="primary" @click="openDialog(row)">{{ t('common.edit') }}</el-button>
          <el-button v-if="!row.isBuiltin" v-perm="'system:config:remove'" link type="danger" @click="onDelete(row)">{{ t('common.delete') }}</el-button>
        </template>
      </el-table-column>
    </el-table>
  </el-card>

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
