<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { ListPageLayout, useColumnConfig } from '@/erp-kit'
import { listParams, upsertParam, type BillParam } from '@/modules/erp/bill/api'

const { t } = useI18n()

const loading = ref(false)
const activeModule = ref('all')
const rows = ref<BillParam[]>([])
const savingKey = ref('')

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('bill.param.list', [
  { key: 'paramKey', get label() { return t('bill.param.paramKey') }, locked: true },
  { key: 'module', get label() { return t('bill.param.module') } },
  { key: 'name', get label() { return t('bill.param.paramName') } },
  { key: 'paramValue', get label() { return t('bill.param.paramValue') } },
  { key: 'remark', get label() { return t('bill.param.description') } },
])

const modules = computed(() => {
  const set = new Set(rows.value.map((r) => r.module))
  return ['all', ...Array.from(set).sort()]
})

const filtered = computed(() =>
  activeModule.value === 'all'
    ? rows.value
    : rows.value.filter((r) => r.module === activeModule.value),
)

async function load() {
  loading.value = true
  try {
    rows.value = await listParams()
  } finally {
    loading.value = false
  }
}

async function saveRow(row: BillParam) {
  savingKey.value = row.paramKey
  try {
    await upsertParam(row.paramKey, {
      paramValue: row.paramValue,
      remark: row.remark,
    })
    ElMessage.success(t('bill.param.savedMsg', { key: row.paramKey }))
    await load()
  } finally {
    savingKey.value = ''
  }
}

onMounted(load)
</script>

<template>
  <ListPageLayout
    :loading="loading"
    :columns="columns"
    v-model:visible-keys="visibleKeys"
    @reset-columns="resetColumns"
    @refresh="load"
  >
    <template #toolbar>
      <el-radio-group v-model="activeModule">
        <el-radio-button v-for="m in modules" :key="m" :value="m">
          {{ m === 'all' ? t('bill.param.allModules') : m.toUpperCase() }}
        </el-radio-button>
      </el-radio-group>
    </template>

    <el-table v-loading="loading" :data="filtered" border stripe height="100%">
      <el-table-column v-if="isVisible('module')" prop="module" :label="t('bill.param.module')" width="100" align="center" sortable />
      <el-table-column prop="paramKey" :label="t('bill.param.paramKey')" min-width="220" sortable show-overflow-tooltip />
      <el-table-column
        v-if="isVisible('name')"
        prop="name"
        :label="t('bill.param.paramName')"
        min-width="170"
        sortable
        show-overflow-tooltip
      />
      <el-table-column v-if="isVisible('paramValue')" prop="paramValue" :label="t('bill.param.paramValue')" width="220" sortable>
        <template #default="{ row }">
          <el-switch
            v-if="row.valueType === 'bool'"
            :model-value="row.paramValue === 'true'"
            @update:model-value="(v: boolean) => (row.paramValue = v ? 'true' : 'false')"
          />
          <el-select
            v-else-if="row.valueType === 'enum' && row.options?.length"
            v-model="row.paramValue"
            size="small"
            style="width: 100%"
          >
            <el-option v-for="opt in row.options" :key="opt" :label="opt" :value="opt" />
          </el-select>
          <el-input v-else v-model="row.paramValue" size="small" />
        </template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('remark')"
        prop="remark"
        :label="t('bill.param.description')"
        min-width="220"
        show-overflow-tooltip
      />
      <el-table-column :label="t('bill.common.actions')" width="90" fixed="right" align="center">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button
              v-perm="'bill:param:edit'"
              link
              type="primary"
              :loading="savingKey === row.paramKey"
              @click="saveRow(row)"
            >
              {{ t('bill.common.save') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>
  </ListPageLayout>
</template>
