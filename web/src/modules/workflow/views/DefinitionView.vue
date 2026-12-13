<script setup lang="ts">
import { onActivated, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { formatDateTime } from '@/utils/time'
import {
  deleteDefinition,
  listDefinitions,
  listDeptOptions,
  type DeptOption,
  type FormField,
  type WfDefinition,
  type WorkflowGraph,
} from '../api'
import { convertV1NodesToGraph, createDefaultGraph, ensureGraphLayout } from '../utils/graph'
import SimulateDialog from '../components/SimulateDialog.vue'

const { t } = useI18n()
const router = useRouter()
const catDict = useDict('wf_category')
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listDefinitions, {
  keyword: '',
  category: '',
})

const simulateVisible = ref(false)
const simulateGraph = ref<WorkflowGraph>(createDefaultGraph())
const simulateFormSchema = ref<FormField[]>([])
const deptOptions = ref<DeptOption[]>([])
let initialMounted = false

async function ensureDeptsLoaded() {
  if (deptOptions.value.length === 0) {
    deptOptions.value = (await listDeptOptions().catch(() => [])) || []
  }
}

function resolveDefinitionGraph(row?: WfDefinition): WorkflowGraph {
  if (!row) return createDefaultGraph()
  if (row.graph && row.graph.nodes && row.graph.nodes.length > 0) {
    return ensureGraphLayout(row.graph)
  }
  return convertV1NodesToGraph(row.nodes || [])
}

function getNodeCount(row: WfDefinition): number {
  if (row.graph && row.graph.nodes && row.graph.nodes.length > 0) {
    return row.graph.nodes.length
  }
  return (row.nodes || []).length
}

function openEditor(row?: WfDefinition) {
  if (row?.id) {
    router.push({ path: '/workflow/definitions/design', query: { id: row.id } })
  } else {
    router.push('/workflow/definitions/design')
  }
}

async function openSimulateFromRow(row: WfDefinition) {
  await ensureDeptsLoaded()
  simulateGraph.value = resolveDefinitionGraph(row)
  simulateFormSchema.value = row.formSchema || []
  simulateVisible.value = true
}

async function onDelete(row: WfDefinition) {
  try {
    await ElMessageBox.confirm(t('workflow.def.deleteConfirm', { name: row.name }), t('common.confirmTitle'), {
      type: 'warning',
    })
  } catch {
    return
  }
  await deleteDefinition(row.id)
  ElMessage.success(t('common.deleted'))
  await load()
}

onMounted(async () => {
  await load()
  initialMounted = true
})

onActivated(() => {
  if (initialMounted) {
    load()
  }
})
</script>

<template>
  <div class="space-y-4">
    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
        <el-form inline @submit.prevent="search">
          <el-form-item :label="t('workflow.common.keyword')">
            <el-input v-model="query.keyword" :placeholder="t('workflow.def.namePlaceholder')" clearable />
          </el-form-item>
          <el-form-item :label="t('workflow.common.category')">
            <el-select v-model="query.category" :placeholder="t('common.all')" clearable style="width: 140px">
              <el-option v-for="d in catDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
            </el-select>
          </el-form-item>
          <el-form-item>
            <el-button type="primary" native-type="submit">{{ t('common.search') }}</el-button>
            <el-button @click="reset">{{ t('common.reset') }}</el-button>
          </el-form-item>
        </el-form>
        <el-button v-perm="'workflow:definition:add'" type="primary" @click="openEditor()">
          {{ t('workflow.def.add') }}
        </el-button>
      </div>

      <el-table :data="list" v-loading="loading" border stripe>
        <el-table-column prop="code" :label="t('workflow.def.code')" width="160" />
        <el-table-column prop="name" :label="t('workflow.def.name')" min-width="180" />
        <el-table-column :label="t('workflow.common.category')" width="120">
          <template #default="{ row }"><DictTag code="wf_category" :value="row.category" /></template>
        </el-table-column>
        <el-table-column :label="t('workflow.def.nodeCount')" width="90" align="center">
          <template #default="{ row }">{{ getNodeCount(row) }}</template>
        </el-table-column>
        <el-table-column :label="t('workflow.def.version')" width="80" align="center">
          <template #default="{ row }">v{{ row.version }}</template>
        </el-table-column>
        <el-table-column :label="t('common.status')" width="95">
          <template #default="{ row }">
            <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">
              {{ row.status === 1 ? t('common.enabled') : t('common.disabled') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('common.createdAt')" width="180">
          <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
        </el-table-column>
        <el-table-column :label="t('common.actions')" width="210" fixed="right">
          <template #default="{ row }">
            <el-button v-perm="'workflow:definition:list'" link type="success" @click="openSimulateFromRow(row)">
              {{ t('workflow.simulate.btn') }}
            </el-button>
            <el-button v-perm="'workflow:definition:edit'" link type="primary" @click="openEditor(row)">
              {{ t('common.edit') }}
            </el-button>
            <el-button v-perm="'workflow:definition:remove'" link type="danger" @click="onDelete(row)">
              {{ t('common.delete') }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="flex justify-end mt-4">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          layout="total, prev, pager, next"
          @current-change="load"
        />
      </div>
    </el-card>

    <SimulateDialog
      v-model="simulateVisible"
      :graph="simulateGraph"
      :form-schema="simulateFormSchema"
      :dept-options="deptOptions"
    />
  </div>
</template>
