<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { clearDictCache } from '@/kernel/composables/useDict'
import {
  createDictData, createDictType, deleteDictData, deleteDictType,
  listDictData, listDictTypes, updateDictData, updateDictType,
  type SysDictData, type SysDictType,
} from '../../api/dict'

const { t } = useI18n()
const types = ref<SysDictType[]>([])
const selectedCode = ref('')
const items = ref<SysDictData[]>([])
const loadingTypes = ref(false)
const loadingData = ref(false)

const typeDlg = ref(false)
const editingTypeId = ref('')
const savingType = ref(false)
const typeForm = reactive({ name: '', code: '', status: 1, remark: '' })

const dataDlg = ref(false)
const editingDataId = ref('')
const savingData = ref(false)
const dataForm = reactive({
  dictCode: '',
  label: '',
  labelEn: '',
  value: '',
  tagType: '',
  sort: 0,
  status: 1,
  remark: '',
})

async function loadTypes() {
  loadingTypes.value = true
  try {
    types.value = (await listDictTypes()) || []
    if (!selectedCode.value && types.value.length > 0) {
      await selectType(types.value[0].code)
    }
  } finally {
    loadingTypes.value = false
  }
}

async function selectType(code: string) {
  selectedCode.value = code
  loadingData.value = true
  try {
    items.value = (await listDictData(code)) || []
  } finally {
    loadingData.value = false
  }
}

function openTypeDlg(row?: SysDictType) {
  editingTypeId.value = row?.id || ''
  Object.assign(typeForm, { name: row?.name || '', code: row?.code || '', status: row?.status ?? 1, remark: row?.remark || '' })
  typeDlg.value = true
}

async function submitType() {
  savingType.value = true
  try {
    if (editingTypeId.value) {
      await updateDictType(editingTypeId.value, typeForm)
    } else {
      await createDictType(typeForm)
    }
    clearDictCache()
    ElMessage.success(t('common.saved'))
    typeDlg.value = false
    await loadTypes()
  } finally {
    savingType.value = false
  }
}

async function onDeleteType(row: SysDictType) {
  try {
    await ElMessageBox.confirm(t('system.dict.deleteTypeConfirm', { name: row.name }), t('common.confirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  await deleteDictType(row.id)
  clearDictCache(row.code)
  if (selectedCode.value === row.code) {
    selectedCode.value = ''
    items.value = []
  }
  await loadTypes()
}

let editingLabelI18n: Record<string, string> = {}

function openDataDlg(row?: SysDictData) {
  editingDataId.value = row?.id || ''
  editingLabelI18n = { ...(row?.labelI18n || {}) }
  Object.assign(dataForm, {
    dictCode: selectedCode.value,
    label: row?.label || '',
    labelEn: row?.labelI18n?.['en-US'] || '',
    value: row?.value || '',
    tagType: row?.tagType || '',
    sort: row?.sort || 0,
    status: row?.status ?? 1,
    remark: row?.remark || '',
  })
  dataDlg.value = true
}

async function submitData() {
  savingData.value = true
  try {
    const nextI18n = { ...editingLabelI18n }
    if (dataForm.labelEn) {
      nextI18n['en-US'] = dataForm.labelEn
    } else {
      delete nextI18n['en-US']
    }
    const payload = {
      dictCode: dataForm.dictCode,
      label: dataForm.label,
      labelI18n: nextI18n,
      value: dataForm.value,
      tagType: dataForm.tagType,
      sort: dataForm.sort,
      status: dataForm.status,
      remark: dataForm.remark,
    }
    if (editingDataId.value) {
      await updateDictData(editingDataId.value, payload)
    } else {
      await createDictData(payload)
    }
    clearDictCache(selectedCode.value)
    ElMessage.success(t('common.saved'))
    dataDlg.value = false
    await selectType(selectedCode.value)
  } finally {
    savingData.value = false
  }
}

async function onDeleteData(row: SysDictData) {
  try {
    await ElMessageBox.confirm(t('system.dict.deleteDataConfirm', { name: row.label }), t('common.confirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  await deleteDictData(row.id)
  clearDictCache(selectedCode.value)
  await selectType(selectedCode.value)
}

onMounted(loadTypes)
</script>

<template>
  <div class="grid grid-cols-1 lg:grid-cols-12 gap-4">
    <el-card shadow="never" class="lg:col-span-5">
      <template #header>
        <div class="flex items-center justify-between">
          <span class="font-medium">{{ t('system.dict.dictType') }}</span>
          <el-button v-perm="'system:dict:add'" type="primary" size="small" @click="openTypeDlg()">{{ t('system.dict.addType') }}</el-button>
        </div>
      </template>
      <el-table :data="types" v-loading="loadingTypes" highlight-current-row border @current-change="(r: SysDictType) => r && selectType(r.code)">
        <el-table-column prop="name" :label="t('system.dict.name')" />
        <el-table-column prop="code" :label="t('system.dict.code')" />
        <el-table-column :label="t('common.actions')" width="120">
          <template #default="{ row }">
            <el-button v-perm="'system:dict:edit'" link type="primary" @click.stop="openTypeDlg(row)">{{ t('common.edit') }}</el-button>
            <el-button v-perm="'system:dict:remove'" link type="danger" @click.stop="onDeleteType(row)">{{ t('common.delete') }}</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card shadow="never" class="lg:col-span-7">
      <template #header>
        <div class="flex items-center justify-between">
          <span class="font-medium">{{ t('system.dict.dictData') }} <el-tag v-if="selectedCode" size="small" class="ml-2">{{ selectedCode }}</el-tag></span>
          <el-button v-perm="'system:dict:add'" type="primary" size="small" :disabled="!selectedCode" @click="openDataDlg()">{{ t('system.dict.addData') }}</el-button>
        </div>
      </template>
      <el-table :data="items" v-loading="loadingData" border stripe>
        <el-table-column prop="label" :label="t('system.dict.label')" />
        <el-table-column prop="value" :label="t('system.dict.value')" />
        <el-table-column prop="tagType" :label="t('system.dict.tagType')" width="100">
          <template #default="{ row }">
            <el-tag v-if="row.tagType" :type="row.tagType" size="small">{{ row.tagType }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="sort" :label="t('common.sort')" width="70" />
        <el-table-column :label="t('common.status')" width="90">
          <template #default="{ row }"><DictTag code="sys_common_status" :value="row.status" /></template>
        </el-table-column>
        <el-table-column :label="t('common.actions')" width="120">
          <template #default="{ row }">
            <el-button v-perm="'system:dict:edit'" link type="primary" @click="openDataDlg(row)">{{ t('common.edit') }}</el-button>
            <el-button v-perm="'system:dict:remove'" link type="danger" @click="onDeleteData(row)">{{ t('common.delete') }}</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>

  <el-dialog v-model="typeDlg" :title="editingTypeId ? t('system.dict.editType') : t('system.dict.createType')" width="480px">
    <el-form :model="typeForm" label-width="100px">
      <el-form-item :label="t('system.dict.name')" required><el-input v-model="typeForm.name" /></el-form-item>
      <el-form-item :label="t('system.dict.code')" required><el-input v-model="typeForm.code" /></el-form-item>
      <el-form-item :label="t('common.remark')"><el-input v-model="typeForm.remark" type="textarea" /></el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="typeDlg = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="savingType" @click="submitType">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>

  <el-dialog v-model="dataDlg" :title="editingDataId ? t('system.dict.editData') : t('system.dict.createData')" width="480px">
    <el-form :model="dataForm" label-width="110px">
      <el-form-item :label="t('system.dict.label')" required><el-input v-model="dataForm.label" /></el-form-item>
      <el-form-item :label="t('system.dict.labelEn')"><el-input v-model="dataForm.labelEn" :placeholder="t('system.dict.labelEnPlaceholder')" /></el-form-item>
      <el-form-item :label="t('system.dict.value')" required><el-input v-model="dataForm.value" /></el-form-item>
      <el-form-item :label="t('system.dict.tagStyle')">
        <el-select v-model="dataForm.tagType" clearable class="w-full">
          <el-option label="primary" value="primary" />
          <el-option label="success" value="success" />
          <el-option label="info" value="info" />
          <el-option label="warning" value="warning" />
          <el-option label="danger" value="danger" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('common.sort')"><el-input-number v-model="dataForm.sort" :min="0" /></el-form-item>
      <el-form-item :label="t('common.status')">
        <el-radio-group v-model="dataForm.status">
          <el-radio :value="1">{{ t('common.enabled') }}</el-radio>
          <el-radio :value="0">{{ t('common.disabled') }}</el-radio>
        </el-radio-group>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="dataDlg = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="savingData" @click="submitData">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>
