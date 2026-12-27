<script setup lang="ts">
import { onActivated, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Search, Refresh, Plus, Upload, Download } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { ListPageLayout, useActionColWidth, useColumnConfig } from '@/erp-kit'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { hasPerm } from '@/kernel/directives/perm'
import { resolveDictLabel } from '@/kernel/i18n'
import { formatDateTime } from '@/utils/time'
import {
  deleteDefinition,
  exportDefinition,
  GENERAL_BIZ_TYPE_FILTER,
  listBizObjectOptions,
  listDefinitions,
  listDeptOptions,
  setDefinitionStatus,
  type BizObjectOption,
  type DeptOption,
  type FormField,
  type WfDefinition,
  type WorkflowGraph,
} from '@/modules/workflow/api'
import { createDefaultGraph, resolveDefinitionGraph } from '../utils/graph'
import SimulateDialog from '../components/SimulateDialog.vue'
import DefinitionImportDialog from '../components/DefinitionImportDialog.vue'

const { t } = useI18n()
const router = useRouter()
const catDict = useDict('wf_category')
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listDefinitions, {
  keyword: '',
  category: '',
  bizType: '',
})

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('workflow.definition.list', [
  { key: 'code', label: t('workflow.def.code'), locked: true },
  { key: 'name', label: t('workflow.def.name') },
  { key: 'bizType', label: t('workflow.biz.label') },
  { key: 'category', label: t('workflow.common.category') },
  { key: 'nodeCount', label: t('workflow.def.nodeCount') },
  { key: 'version', label: t('workflow.def.version') },
  { key: 'status', label: t('common.status') },
  { key: 'createdAt', label: t('common.createdAt') },
])

const actionColWidth = useActionColWidth(list, () => {
  const labels: string[] = []
  if (hasPerm('workflow:definition:list')) labels.push(t('workflow.simulate.btn'))
  if (hasPerm('workflow:definition:export')) labels.push(t('workflow.impexp.exportBtn'))
  if (hasPerm('workflow:definition:edit')) labels.push(t('common.edit'))
  if (hasPerm('workflow:definition:remove')) labels.push(t('common.delete'))
  return labels
})

const simulateVisible = ref(false)
const importVisible = ref(false)
const simulateGraph = ref<WorkflowGraph>(createDefaultGraph())
const simulateFormSchema = ref<FormField[]>([])
const deptOptions = ref<DeptOption[]>([])
const bizObjectOptions = ref<BizObjectOption[]>([])
const switchingId = ref('')
let initialMounted = false

async function ensureBizObjectsLoaded() {
  if (bizObjectOptions.value.length === 0) {
    bizObjectOptions.value = (await listBizObjectOptions().catch(() => [])) || []
  }
}

const LEGACY_BIZ_TYPE_LABELS: Record<string, string> = {
  mdm_bom: 'BOM 物料清单',
  inv_count_diff: '盘盈盘亏单',
  pur_compare: '采购比价单',
}

function bizTypeLabel(code?: string): string {
  if (!code) return t('workflow.biz.general')
  const hit = bizObjectOptions.value.find((b) => b.code === code)
  if (hit) return hit.name
  return LEGACY_BIZ_TYPE_LABELS[code] || code
}

async function ensureDeptsLoaded() {
  if (deptOptions.value.length === 0) {
    deptOptions.value = (await listDeptOptions().catch(() => [])) || []
  }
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

async function onToggleStatus(row: WfDefinition, nextVal: number) {
  const targetStatus: 0 | 1 = nextVal === 1 ? 1 : 0
  const hasBiz = Boolean(row.bizType)
  const msg =
    targetStatus === 1
      ? hasBiz
        ? t('workflow.statusSwitch.enableConfirm', { name: row.name })
        : t('workflow.statusSwitch.enableSimpleConfirm', { name: row.name })
      : hasBiz
        ? t('workflow.statusSwitch.disableConfirm', { name: row.name })
        : t('workflow.statusSwitch.disableSimpleConfirm', { name: row.name })
  try {
    await ElMessageBox.confirm(msg, t('common.confirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  switchingId.value = row.id
  try {
    await setDefinitionStatus(row.id, targetStatus)
    ElMessage.success(
      targetStatus === 1 ? t('workflow.statusSwitch.enabledMsg') : t('workflow.statusSwitch.disabledMsg'),
    )
    await load()
  } finally {
    switchingId.value = ''
  }
}

async function onExport(row: WfDefinition) {
  const payload = await exportDefinition(row.id)
  const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `${row.code}.workflow.json`
  document.body.appendChild(a)
  a.click()
  document.body.removeChild(a)
  URL.revokeObjectURL(url)
}

async function onDelete(row: WfDefinition) {
  if (row.status === 1) {
    ElMessage.warning(t('workflow.statusSwitch.deleteEnabledTip'))
    return
  }
  try {
    await ElMessageBox.confirm(
      t('workflow.statusSwitch.deleteConfirmTip', { name: row.name }),
      t('common.confirmTitle'),
      { type: 'warning' },
    )
  } catch {
    return
  }
  await deleteDefinition(row.id)
  ElMessage.success(t('common.deleted'))
  await load()
}

onMounted(async () => {
  await ensureBizObjectsLoaded()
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
  <ListPageLayout
    :loading="loading"
    :columns="columns"
    v-model:visible-keys="visibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :total="total"
    @reset-columns="resetColumns"
    @refresh="load"
    @page-change="load"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="search">
        <el-form-item :label="t('workflow.common.keyword')">
          <el-input v-model="query.keyword" :placeholder="t('workflow.def.namePlaceholder')" clearable />
        </el-form-item>
        <el-form-item :label="t('workflow.biz.label')">
          <el-select v-model="query.bizType" :placeholder="t('workflow.biz.allPlaceholder')" clearable filterable style="width: 170px">
            <el-option :label="t('workflow.biz.general')" :value="GENERAL_BIZ_TYPE_FILTER" />
            <el-option v-for="b in bizObjectOptions" :key="b.code" :label="b.name" :value="b.code" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('workflow.common.category')">
          <el-select v-model="query.category" :placeholder="t('common.all')" clearable style="width: 140px">
            <el-option v-for="d in catDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'workflow:definition:add'" type="primary" :icon="Plus" @click="openEditor()">
        {{ t('workflow.def.add') }}
      </el-button>
      <el-button v-perm="'workflow:definition:import'" :icon="Upload" @click="importVisible = true">
        {{ t('workflow.impexp.importBtn') }}
      </el-button>
    </template>

    <el-table :data="list" v-loading="loading" border stripe height="100%">
      <el-table-column prop="code" :label="t('workflow.def.code')" min-width="160" show-overflow-tooltip />
      <el-table-column
        v-if="isVisible('name')"
        prop="name"
        :label="t('workflow.def.name')"
        min-width="180"
        show-overflow-tooltip
      />
      <el-table-column v-if="isVisible('bizType')" :label="t('workflow.biz.label')" min-width="140" show-overflow-tooltip>
        <template #default="{ row }">
          <el-tag size="small" :type="row.bizType ? 'primary' : 'info'" effect="plain">
            {{ bizTypeLabel(row.bizType) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('category')" :label="t('workflow.common.category')" width="120">
        <template #default="{ row }"><DictTag code="wf_category" :value="row.category" /></template>
      </el-table-column>
      <el-table-column v-if="isVisible('nodeCount')" :label="t('workflow.def.nodeCount')" width="90" align="center">
        <template #default="{ row }">{{ getNodeCount(row) }}</template>
      </el-table-column>
      <el-table-column v-if="isVisible('version')" :label="t('workflow.def.version')" width="80" align="center">
        <template #default="{ row }">v{{ row.version }}</template>
      </el-table-column>
      <el-table-column v-if="isVisible('status')" :label="t('common.status')" width="95" align="center">
        <template #default="{ row }">
          <el-switch
            v-if="hasPerm('workflow:definition:edit')"
            :model-value="row.status"
            :active-value="1"
            :inactive-value="0"
            :loading="switchingId === row.id"
            @change="(val: string | number | boolean) => onToggleStatus(row, Number(val))"
          />
          <el-tag v-else size="small" :type="row.status === 1 ? 'success' : 'info'">
            {{ row.status === 1 ? t('common.enabled') : t('common.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('createdAt')" :label="t('common.createdAt')" width="175">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-perm="'workflow:definition:list'" link type="success" @click="openSimulateFromRow(row)">
              {{ t('workflow.simulate.btn') }}
            </el-button>
            <el-button v-perm="'workflow:definition:export'" link type="info" :icon="Download" @click="onExport(row)">
              {{ t('workflow.impexp.exportBtn') }}
            </el-button>
            <el-button v-perm="'workflow:definition:edit'" link type="primary" @click="openEditor(row)">
              {{ t('common.edit') }}
            </el-button>
            <el-tooltip
              v-if="hasPerm('workflow:definition:remove')"
              :disabled="row.status !== 1"
              :content="t('workflow.statusSwitch.deleteEnabledTip')"
              placement="top"
            >
              <span>
                <el-button link type="danger" :disabled="row.status === 1" @click="onDelete(row)">
                  {{ t('common.delete') }}
                </el-button>
              </span>
            </el-tooltip>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <SimulateDialog
        v-model="simulateVisible"
        :graph="simulateGraph"
        :form-schema="simulateFormSchema"
        :dept-options="deptOptions"
      />
      <DefinitionImportDialog
        v-model="importVisible"
        :biz-objects="bizObjectOptions"
        @imported="load"
      />
    </template>
  </ListPageLayout>
</template>
