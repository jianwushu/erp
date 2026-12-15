<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { ListPageLayout, useColumnConfig } from '@/erp-kit'
import { listParams, upsertParam, type BillParam } from '../api'

const loading = ref(false)
const activeModule = ref('all')
const rows = ref<BillParam[]>([])
const savingKey = ref('')

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('bill.param.list', [
  { key: 'paramKey', label: '参数键', locked: true },
  { key: 'module', label: '模块' },
  { key: 'name', label: '参数名称' },
  { key: 'paramValue', label: '参数值' },
  { key: 'remark', label: '说明' },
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
    ElMessage.success(`参数 ${row.paramKey} 已保存`)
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
          {{ m === 'all' ? '全部模块' : m.toUpperCase() }}
        </el-radio-button>
      </el-radio-group>
    </template>

    <el-table v-loading="loading" :data="filtered" border stripe height="100%">
      <el-table-column v-if="isVisible('module')" prop="module" label="模块" width="100" align="center" />
      <el-table-column prop="paramKey" label="参数键" min-width="220" show-overflow-tooltip />
      <el-table-column
        v-if="isVisible('name')"
        prop="name"
        label="参数名称"
        min-width="170"
        show-overflow-tooltip
      />
      <el-table-column v-if="isVisible('paramValue')" label="参数值" width="220">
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
        label="说明"
        min-width="220"
        show-overflow-tooltip
      />
      <el-table-column label="操作" width="90" fixed="right" align="center">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button
              v-perm="'bill:param:edit'"
              link
              type="primary"
              :loading="savingKey === row.paramKey"
              @click="saveRow(row)"
            >
              保存
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>
  </ListPageLayout>
</template>
