<script setup lang="ts">
import { onActivated, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Download, EditPen, MagicStick, Plus, Search } from '@element-plus/icons-vue'
import { sortNumeric } from '@/kit'
import {
  createDefinition,
  deleteDefinition,
  exportDefinition,
  getExtensions,
  listDefinitions,
  setDefinitionStatus,
  type BizObjectOption,
  type WfDefinition,
} from '@/modules/workflow/api'
import AiJsonImportDialog from '@/modules/workflow/components/AiJsonImportDialog.vue'

const { t } = useI18n()
const router = useRouter()
const loading = ref(false)
const keyword = ref('')
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const list = ref<WfDefinition[]>([])
const bizObjects = ref<BizObjectOption[]>([])

const createVisible = ref(false)
const importVisible = ref(false)
const creating = ref(false)
const createForm = ref({
  code: '',
  name: '',
  bizType: '',
  category: 'general',
  description: '',
})

async function load() {
  loading.value = true
  try {
    const res = await listDefinitions({
      page: page.value,
      pageSize: pageSize.value,
      keyword: keyword.value.trim() || undefined,
    })
    list.value = res.list || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

async function loadBizObjects() {
  try {
    const ext = await getExtensions()
    bizObjects.value = ext.bizObjects || []
  } catch {
    // 忽略
  }
}

function openCreateDialog() {
  createVisible.value = true
  void loadBizObjects()
}

onMounted(async () => {
  await load()
  await loadBizObjects()
})
onActivated(load)

async function submitCreate() {
  if (!createForm.value.code.trim() || !createForm.value.name.trim()) {
    ElMessage.warning(t('workflow.def.codeNameRequired'))
    return
  }
  creating.value = true
  try {
    const def = await createDefinition({
      code: createForm.value.code.trim(),
      name: createForm.value.name.trim(),
      bizType: createForm.value.bizType,
      category: createForm.value.category,
      description: createForm.value.description.trim(),
    })
    createVisible.value = false
    createForm.value = { code: '', name: '', bizType: '', category: 'general', description: '' }
    ElMessage.success(t('workflow.def.createdOpening'))
    router.push({ path: '/workflow/definitions/design', query: { id: def.id } })
  } finally {
    creating.value = false
  }
}

function openDesign(def: WfDefinition) {
  router.push({ path: '/workflow/definitions/design', query: { id: def.id } })
}

async function toggleStatus(def: WfDefinition, val: boolean) {
  await setDefinitionStatus(def.id, val ? 1 : 0)
  ElMessage.success(val ? t('workflow.common.enabled') : t('workflow.common.disabled'))
  await load()
}

async function handleExport(def: WfDefinition) {
  const pkg = await exportDefinition(def.id)
  const blob = new Blob([JSON.stringify(pkg, null, 2)], { type: 'application/json' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `${def.code}.workflow.json`
  a.click()
  URL.revokeObjectURL(url)
}

async function handleDelete(def: WfDefinition) {
  await ElMessageBox.confirm(t('workflow.def.deleteConfirm', { name: def.name }), t('workflow.def.deleteTitle'), { type: 'warning' })
  await deleteDefinition(def.id)
  ElMessage.success(t('workflow.common.deleted'))
  await load()
}
</script>

<template>
  <div class="p-5">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <el-input
        v-model="keyword"
        :placeholder="t('workflow.def.searchPlaceholder')"
        :prefix-icon="Search"
        clearable
        class="!w-64"
        @keyup.enter="load"
        @clear="load"
      />
      <div class="flex items-center gap-2">
        <el-button v-perm="'workflow:definition:io'" :icon="MagicStick" @click="importVisible = true">{{ t('workflow.def.aiImportBtn') }}</el-button>
        <el-button v-perm="'workflow:definition:add'" type="primary" :icon="Plus" @click="openCreateDialog">{{ t('workflow.def.createBtn') }}</el-button>
      </div>
    </div>

    <div class="rounded-xl border border-slate-200 bg-white p-4">
      <el-table v-loading="loading" :data="list" stripe>
        <el-table-column prop="name" :label="t('workflow.def.colName')" min-width="160" sortable />
        <el-table-column prop="code" :label="t('workflow.def.colCode')" width="160" sortable />
        <el-table-column prop="bizType" :label="t('workflow.def.colBizObject')" width="130" sortable>
          <template #default="{ row }">
            <el-tag v-if="row.bizType" size="small" type="info" effect="plain">{{ row.bizType }}</el-tag>
            <span v-else class="text-xs text-slate-400">{{ t('workflow.def.generalManual') }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="publishedVersion" :label="t('workflow.def.colPublishedVersion')" width="110" align="center" sortable :sort-method="sortNumeric('publishedVersion')">
          <template #default="{ row }">
            <el-tag v-if="row.publishedVersion > 0" size="small" type="success">v{{ row.publishedVersion }}</el-tag>
            <el-tag v-else size="small" type="warning">{{ t('workflow.def.unpublished') }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="status" :label="t('workflow.def.colEnabled')" width="100" align="center" sortable>
          <template #default="{ row }">
            <el-switch
              v-perm="'workflow:definition:publish'"
              :model-value="row.status === 1"
              @change="(v: any) => toggleStatus(row, Boolean(v))"
            />
          </template>
        </el-table-column>
        <el-table-column prop="updatedAt" :label="t('workflow.def.colUpdatedAt')" width="165" sortable>
          <template #default="{ row }">{{ row.updatedAt?.slice(0, 19).replace('T', ' ') }}</template>
        </el-table-column>
        <el-table-column :label="t('workflow.common.actions')" width="210" fixed="right">
          <template #default="{ row }">
            <el-button v-perm="'workflow:definition:edit'" size="small" type="primary" link :icon="EditPen" @click="openDesign(row)">{{ t('workflow.def.designBtn') }}</el-button>
            <el-button v-perm="'workflow:definition:io'" size="small" link :icon="Download" @click="handleExport(row)">{{ t('workflow.def.exportBtn') }}</el-button>
            <el-button v-perm="'workflow:definition:remove'" size="small" type="danger" link :icon="Delete" @click="handleDelete(row)">{{ t('workflow.common.delete') }}</el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="mt-4 flex justify-end">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          layout="total, prev, pager, next"
          @current-change="load"
        />
      </div>
    </div>

    <!-- 新建流程弹窗 -->
    <el-dialog v-model="createVisible" :title="t('workflow.def.createDialogTitle')" width="460px" destroy-on-close>
      <el-form label-position="top">
        <el-form-item :label="t('workflow.def.colName')" required>
          <el-input v-model="createForm.name" :placeholder="t('workflow.def.namePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('workflow.def.codeLabel')" required>
          <el-input v-model="createForm.code" :placeholder="t('workflow.def.codePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('workflow.def.categoryLabel')">
          <el-select v-model="createForm.category" class="w-full">
            <el-option :label="t('workflow.category.shortGeneral')" value="general" />
            <el-option :label="t('workflow.category.shortHr')" value="hr" />
            <el-option :label="t('workflow.category.shortFinance')" value="finance" />
            <el-option :label="t('workflow.category.shortPurchase')" value="purchase" />
            <el-option :label="t('workflow.category.shortOther')" value="other" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="bizObjects.length > 0" :label="t('workflow.def.bizObjectLabel')">
          <el-select v-model="createForm.bizType" clearable :placeholder="t('workflow.def.bizObjectPlaceholder')" class="w-full">
            <el-option v-for="b in bizObjects" :key="b.code" :label="`${b.name} (${b.code})`" :value="b.code" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('workflow.def.descLabel')">
          <el-input v-model="createForm.description" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">{{ t('workflow.common.cancel') }}</el-button>
        <el-button type="primary" :loading="creating" @click="submitCreate">{{ t('workflow.def.createAndDesign') }}</el-button>
      </template>
    </el-dialog>

    <AiJsonImportDialog
      v-model="importVisible"
      @imported="(def) => { load(); openDesign(def) }"
    />
  </div>
</template>
