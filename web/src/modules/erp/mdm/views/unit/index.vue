<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { ImpExpDialog, ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
import { exportProvider } from '@/modules/platform/api'
import {
  createUnit,
  deleteUnit,
  listUnits,
  unwrapList,
  updateUnit,
  type MdmUnit,
} from '@/modules/erp/mdm/api'

const { t } = useI18n()

const loading = ref(false)
const keyword = ref('')
const rows = ref<MdmUnit[]>([])
const importVisible = ref(false)
const exporting = ref(false)

const dialogVisible = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const form = reactive({
  id: '',
  unitCode: '',
  unitName: '',
  precision: 2,
  remark: '',
})

const filtered = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return rows.value
  return rows.value.filter(
    (r) =>
      r.unitCode.toLowerCase().includes(kw) || r.unitName.toLowerCase().includes(kw),
  )
})

async function load() {
  loading.value = true
  try {
    rows.value = unwrapList(await listUnits())
  } finally {
    loading.value = false
  }
}

function openCreate() {
  isEdit.value = false
  Object.assign(form, {
    id: '',
    unitCode: '',
    unitName: '',
    precision: 2,
    remark: '',
  })
  dialogVisible.value = true
}

function openEdit(row: MdmUnit) {
  isEdit.value = true
  Object.assign(form, {
    id: row.id,
    unitCode: row.unitCode,
    unitName: row.unitName,
    precision: row.precision ?? 2,
    remark: row.remark || '',
  })
  dialogVisible.value = true
}

async function save() {
  if (!form.unitCode.trim() || !form.unitName.trim()) {
    ElMessage.warning(t('mdm.unit.requiredMsg'))
    return
  }
  saving.value = true
  try {
    const payload = {
      unitCode: form.unitCode.trim(),
      unitName: form.unitName.trim(),
      precision: Number(form.precision),
      remark: form.remark.trim(),
    }
    if (isEdit.value) {
      await updateUnit(form.id, payload)
      ElMessage.success(t('mdm.unit.updated'))
    } else {
      await createUnit(payload)
      ElMessage.success(t('mdm.unit.created'))
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleDelete(row: MdmUnit) {
  await ElMessageBox.confirm(t('mdm.unit.deleteConfirm', { name: row.unitName }), t('mdm.common.deleteConfirmTitle'), {
    type: 'warning',
  })
  await deleteUnit(row.id)
  ElMessage.success(t('mdm.common.deleted'))
  await load()
}

async function handleExport() {
  exporting.value = true
  try {
    const res = await exportProvider('mdm.unit', { keyword: keyword.value || undefined })
    if (res.async) ElMessage.info(t('mdm.common.exportSubmitted'))
  } finally {
    exporting.value = false
  }
}

const listColumnDefs: ColumnDef[] = [
  { key: 'unitCode', get label() { return t('mdm.unit.code') }, locked: true },
  { key: 'unitName', get label() { return t('mdm.unit.name') } },
  { key: 'precision', get label() { return t('mdm.unit.precision') } },
  { key: 'remark', get label() { return t('mdm.common.remark') } },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mdm.unit.list', listColumnDefs)

function resetSearch() {
  keyword.value = ''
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
        <el-form-item :label="t('mdm.common.keyword')">
          <el-input
            v-model="keyword"
            :placeholder="t('mdm.unit.keywordPlaceholder')"
            clearable
            style="width: 220px"
            @keyup.enter="load"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="load">{{ t('mdm.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="resetSearch">{{ t('mdm.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mdm:unit:add'" type="primary" :icon="Plus" @click="openCreate">
        {{ t('mdm.unit.add') }}
      </el-button>
      <el-button v-perm="'mdm:unit:import'" :icon="Upload" @click="importVisible = true">
        {{ t('mdm.common.import') }}
      </el-button>
      <el-button
        v-perm="'mdm:unit:export'"
        :icon="Download"
        :loading="exporting"
        @click="handleExport"
      >
        {{ t('mdm.common.export') }}
      </el-button>
    </template>

    <el-table v-loading="loading" :data="filtered" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('unitCode')" prop="unitCode" :label="t('mdm.unit.code')" width="160" sortable />
      <el-table-column
        v-if="isListColVisible('unitName')"
        prop="unitName"
        :label="t('mdm.unit.name')"
        min-width="180"
        sortable
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isListColVisible('precision')"
        prop="precision"
        :label="t('mdm.unit.precision')"
        width="110"
        align="center"
        sortable
      >
        <template #default="{ row }">
          <el-tag size="small" type="info">{{ t('mdm.unit.precisionDigits', { n: row.precision }) }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isListColVisible('remark')"
        prop="remark"
        :label="t('mdm.common.remark')"
        min-width="220"
        show-overflow-tooltip
      />
      <el-table-column :label="t('mdm.common.actions')" width="120" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-perm="'mdm:unit:edit'" link type="primary" @click="openEdit(row)">
              {{ t('mdm.common.edit') }}
            </el-button>
            <el-button v-perm="'mdm:unit:remove'" link type="danger" @click="handleDelete(row)">
              {{ t('mdm.common.delete') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="isEdit ? t('mdm.unit.editTitle') : t('mdm.unit.createTitle')" width="460px">
      <el-form label-width="90px" size="small">
        <el-form-item :label="t('mdm.unit.code')" required>
          <el-input v-model="form.unitCode" :disabled="isEdit" :placeholder="t('mdm.unit.codePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('mdm.unit.name')" required>
          <el-input v-model="form.unitName" :placeholder="t('mdm.unit.namePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('mdm.unit.precision')" required>
          <el-input-number v-model="form.precision" :min="0" :max="6" />
          <span class="ml-2 text-xs text-gray-400">{{ t('mdm.unit.precisionHint') }}</span>
        </el-form-item>
        <el-form-item :label="t('mdm.common.remark')">
          <el-input v-model="form.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">{{ t('mdm.common.cancel') }}</el-button>
        <el-button type="primary" :loading="saving" @click="save">{{ t('mdm.common.save') }}</el-button>
      </template>
    </el-dialog>

      <ImpExpDialog
        v-model="importVisible"
        provider-key="mdm.unit"
        :title="t('mdm.unit.importTitle')"
        @imported="load"
      />
    </template>
  </ListPageLayout>
</template>
