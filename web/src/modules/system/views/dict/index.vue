<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox, type TableInstance } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { clearDictCache } from '@/kernel/composables/useDict'
import { AuditColumns, ListPageLayout, sortNumeric, useColumnConfig, type ColumnDef } from '@/kit'
import {
  createDictData, createDictType, deleteDictData, deleteDictType,
  listDictData, listDictTypes, updateDictData, updateDictType,
  type SysDictData, type SysDictType,
} from '../../api/dict'

const { t } = useI18n()
const typeTableRef = ref<TableInstance>()
const types = ref<SysDictType[]>([])
const selectedCode = ref('')
const items = ref<SysDictData[]>([])
const loadingTypes = ref(false)
const loadingData = ref(false)
const typePage = ref(1)
const typePageSize = ref(20)
const dataPage = ref(1)
const dataPageSize = ref(20)

const pagedTypes = computed(() => {
  const start = (typePage.value - 1) * typePageSize.value
  return types.value.slice(start, start + typePageSize.value)
})

const pagedItems = computed(() => {
  const start = (dataPage.value - 1) * dataPageSize.value
  return items.value.slice(start, start + dataPageSize.value)
})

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

const typeColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'name', label: t('system.dict.name'), locked: true },
  { key: 'code', label: t('system.dict.code') },
  { key: 'createdBy', label: t('common.createdBy'), defaultVisible: false },
  { key: 'createdAt', label: t('common.createdAt'), defaultVisible: false },
  { key: 'updatedBy', label: t('common.updatedBy'), defaultVisible: false },
  { key: 'updatedAt', label: t('common.updatedAt'), defaultVisible: false },
]))

const {
  visibleKeys: typeVisibleKeys,
  isVisible: isTypeColVisible,
  resetColumns: resetTypeColumns,
} = useColumnConfig('system.dict_type.list', typeColumnDefs)

const dataColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'label', label: t('system.dict.label'), locked: true },
  { key: 'value', label: t('system.dict.value') },
  { key: 'tagType', label: t('system.dict.tagType') },
  { key: 'sort', label: t('common.sort') },
  { key: 'status', label: t('common.status') },
  { key: 'createdBy', label: t('common.createdBy'), defaultVisible: false },
  { key: 'createdAt', label: t('common.createdAt'), defaultVisible: false },
  { key: 'updatedBy', label: t('common.updatedBy'), defaultVisible: false },
  { key: 'updatedAt', label: t('common.updatedAt'), defaultVisible: false },
]))

const {
  visibleKeys: dataVisibleKeys,
  isVisible: isDataColVisible,
  resetColumns: resetDataColumns,
} = useColumnConfig('system.dict_data.list', dataColumnDefs)

async function syncCurrentTypeRow() {
  await nextTick()
  const current = pagedTypes.value.find((item) => item.code === selectedCode.value)
  typeTableRef.value?.setCurrentRow(current)
}

function onTypeCurrentChange(row?: SysDictType) {
  if (row && row.code !== selectedCode.value) {
    selectType(row.code)
  }
}

watch(pagedTypes, () => {
  syncCurrentTypeRow()
})

async function loadTypes() {
  loadingTypes.value = true
  try {
    types.value = (await listDictTypes()) || []
    const maxPage = Math.max(1, Math.ceil(types.value.length / typePageSize.value))
    if (typePage.value > maxPage) typePage.value = maxPage
    if (!selectedCode.value && types.value.length > 0) {
      const target = pagedTypes.value[0] || types.value[0]
      await selectType(target.code)
    }
    await syncCurrentTypeRow()
  } finally {
    loadingTypes.value = false
  }
}

async function selectType(code: string, keepPage = false) {
  selectedCode.value = code
  if (!keepPage) dataPage.value = 1
  loadingData.value = true
  try {
    items.value = (await listDictData(code)) || []
    const maxPage = Math.max(1, Math.ceil(items.value.length / dataPageSize.value))
    if (dataPage.value > maxPage) dataPage.value = maxPage
  } finally {
    loadingData.value = false
  }
}

function reloadData() {
  if (selectedCode.value) {
    selectType(selectedCode.value, true)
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
    await selectType(selectedCode.value, true)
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
  await selectType(selectedCode.value, true)
}

onMounted(loadTypes)
</script>

<template>
  <div class="dict-split-page">
    <div class="dict-split-pane">
      <ListPageLayout
        v-model:visible-keys="typeVisibleKeys"
        v-model:page="typePage"
        v-model:page-size="typePageSize"
        :loading="loadingTypes"
        :columns="typeColumnDefs"
        :total="types.length"
        pagination-layout="total, sizes, prev, pager, next"
        @refresh="loadTypes"
        @reset-columns="resetTypeColumns"
      >
        <template #header>
          <div class="flex items-center justify-between">
            <span class="font-medium text-slate-700">{{ t('system.dict.dictType') }}</span>
          </div>
        </template>

        <template #toolbar>
          <el-button v-perm="'system:dict:add'" type="primary" :icon="Plus" @click="openTypeDlg()">{{ t('system.dict.addType') }}</el-button>
        </template>

        <el-table
          ref="typeTableRef"
          :data="pagedTypes"
          row-key="id"
          v-loading="loadingTypes"
          height="100%"
          highlight-current-row
          border
          @current-change="onTypeCurrentChange"
        >
          <el-table-column v-if="isTypeColVisible('name')" prop="name" :label="t('system.dict.name')" min-width="140" show-overflow-tooltip sortable />
          <el-table-column v-if="isTypeColVisible('code')" prop="code" :label="t('system.dict.code')" min-width="160" show-overflow-tooltip sortable />
          <AuditColumns :is-visible="isTypeColVisible" />
          <el-table-column :label="t('common.actions')" width="120" fixed="right">
            <template #default="{ row }">
              <div class="ba-row-actions">
                <el-button v-perm="'system:dict:edit'" link type="primary" @click.stop="openTypeDlg(row)">{{ t('common.edit') }}</el-button>
                <el-button v-perm="'system:dict:remove'" link type="danger" @click.stop="onDeleteType(row)">{{ t('common.delete') }}</el-button>
              </div>
            </template>
          </el-table-column>
        </el-table>
      </ListPageLayout>
    </div>

    <div class="dict-split-pane">
      <ListPageLayout
        v-model:visible-keys="dataVisibleKeys"
        v-model:page="dataPage"
        v-model:page-size="dataPageSize"
        :loading="loadingData"
        :columns="dataColumnDefs"
        :total="items.length"
        @refresh="reloadData"
        @reset-columns="resetDataColumns"
      >
        <template #header>
          <div class="flex items-center">
            <span class="font-medium text-slate-700">{{ t('system.dict.dictData') }}</span>
            <el-tag v-if="selectedCode" size="small" class="ml-2">{{ selectedCode }}</el-tag>
          </div>
        </template>

        <template #toolbar>
          <el-button v-perm="'system:dict:add'" type="primary" :icon="Plus" :disabled="!selectedCode" @click="openDataDlg()">{{ t('system.dict.addData') }}</el-button>
        </template>

        <el-table :data="pagedItems" v-loading="loadingData" height="100%" border stripe>
          <el-table-column v-if="isDataColVisible('label')" prop="label" :label="t('system.dict.label')" min-width="150" show-overflow-tooltip sortable />
          <el-table-column v-if="isDataColVisible('value')" prop="value" :label="t('system.dict.value')" min-width="130" show-overflow-tooltip sortable />
          <el-table-column v-if="isDataColVisible('tagType')" prop="tagType" :label="t('system.dict.tagType')" width="100" sortable>
            <template #default="{ row }">
              <el-tag v-if="row.tagType" :type="row.tagType" size="small">{{ row.tagType }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column v-if="isDataColVisible('sort')" prop="sort" :label="t('common.sort')" width="75" sortable :sort-method="sortNumeric('sort')" />
          <el-table-column v-if="isDataColVisible('status')" prop="status" :label="t('common.status')" width="95" sortable>
            <template #default="{ row }"><DictTag code="sys_common_status" :value="row.status" /></template>
          </el-table-column>
          <AuditColumns :is-visible="isDataColVisible" />
          <el-table-column :label="t('common.actions')" width="120" fixed="right">
            <template #default="{ row }">
              <div class="ba-row-actions">
                <el-button v-perm="'system:dict:edit'" link type="primary" @click="openDataDlg(row)">{{ t('common.edit') }}</el-button>
                <el-button v-perm="'system:dict:remove'" link type="danger" @click="onDeleteData(row)">{{ t('common.delete') }}</el-button>
              </div>
            </template>
          </el-table-column>
        </el-table>

        <template #extra>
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
      </ListPageLayout>
    </div>
  </div>
</template>

<style scoped>
.dict-split-page {
  display: grid;
  grid-template-columns: minmax(0, 5fr) minmax(0, 7fr);
  gap: 12px;
  height: 100%;
  min-height: 460px;
}

.dict-split-pane {
  min-width: 0;
  min-height: 0;
  height: 100%;
}

.dict-split-pane :deep(.ba-list-pagination .el-pagination) {
  flex-wrap: wrap;
  row-gap: 6px;
  justify-content: flex-end;
}

@media (max-width: 1024px) {
  .dict-split-page {
    grid-template-columns: 1fr;
    height: auto;
  }
}
</style>
