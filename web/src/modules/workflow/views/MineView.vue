<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { formatDateTime } from '@/utils/time'
import {
  listEnabledDefinitions,
  listMyInstances,
  startInstance,
  withdrawInstance,
  type WfDefinition,
  type WfInstance,
} from '../api'
import InstanceDetailDrawer from '../components/InstanceDetailDrawer.vue'

const { t } = useI18n()
const statusDict = useDict('wf_instance_status')
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listMyInstances, {
  keyword: '',
  status: '',
})

const drawerVisible = ref(false)
const activeInstanceId = ref('')

const startVisible = ref(false)
const saving = ref(false)
const enabledDefs = ref<WfDefinition[]>([])
const startForm = reactive({
  definitionId: '',
  title: '',
  summary: '',
  formData: {} as Record<string, any>,
})

const selectedDef = computed(() => enabledDefs.value.find((d) => d.id === startForm.definitionId) || null)

async function openStartDialog() {
  enabledDefs.value = (await listEnabledDefinitions().catch(() => [])) || []
  startForm.definitionId = enabledDefs.value[0]?.id || ''
  startForm.title = ''
  startForm.summary = ''
  startForm.formData = {}
  startVisible.value = true
}

function onDefChange() {
  startForm.formData = {}
}

async function submitStart() {
  if (!startForm.definitionId) {
    ElMessage.warning(t('workflow.instance.selectDef'))
    return
  }
  if (!startForm.title.trim()) {
    ElMessage.warning(t('workflow.instance.titlePlaceholder'))
    return
  }
  const fields = selectedDef.value?.formSchema || []
  for (const f of fields) {
    if (f.required && (startForm.formData[f.key] === undefined || startForm.formData[f.key] === '')) {
      ElMessage.warning(`${f.label} is required`)
      return
    }
  }
  saving.value = true
  try {
    await startInstance({
      definitionId: startForm.definitionId,
      title: startForm.title.trim(),
      summary: startForm.summary.trim(),
      formData: startForm.formData,
    })
    ElMessage.success(t('workflow.instance.started'))
    startVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function onWithdraw(row: WfInstance) {
  try {
    await ElMessageBox.confirm(t('workflow.instance.withdrawConfirm', { title: row.title }), t('common.confirmTitle'), {
      type: 'warning',
    })
  } catch {
    return
  }
  await withdrawInstance(row.id)
  ElMessage.success(t('workflow.instance.withdrawn'))
  await load()
}

function openDetail(row: WfInstance) {
  activeInstanceId.value = row.id
  drawerVisible.value = true
}

onMounted(load)
</script>

<template>
  <el-card shadow="never">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
      <el-form inline @submit.prevent="search">
        <el-form-item :label="t('workflow.common.keyword')">
          <el-input v-model="query.keyword" :placeholder="t('workflow.common.keywordPlaceholder')" clearable />
        </el-form-item>
        <el-form-item :label="t('workflow.common.status')">
          <el-select v-model="query.status" :placeholder="t('common.all')" clearable style="width: 130px">
            <el-option v-for="d in statusDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
      <el-button v-perm="'workflow:instance:start'" type="primary" @click="openStartDialog">
        {{ t('workflow.common.start') }}
      </el-button>
    </div>

    <el-table :data="list" v-loading="loading" border stripe>
      <el-table-column :label="t('workflow.common.title')" min-width="220">
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetail(row)">{{ row.title }}</el-link>
        </template>
      </el-table-column>
      <el-table-column prop="definitionName" :label="t('workflow.common.definition')" width="150" />
      <el-table-column :label="t('workflow.common.currentNode')" width="150">
        <template #default="{ row }">{{ row.currentNodeName || '-' }}</template>
      </el-table-column>
      <el-table-column :label="t('workflow.common.status')" width="100">
        <template #default="{ row }"><DictTag code="wf_instance_status" :value="row.status" /></template>
      </el-table-column>
      <el-table-column :label="t('workflow.common.createdAt')" width="180">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="160" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="openDetail(row)">{{ t('workflow.common.detail') }}</el-button>
          <el-button
            v-if="row.status === 'pending'"
            v-perm="'workflow:instance:withdraw'"
            link
            type="danger"
            @click="onWithdraw(row)"
          >
            {{ t('workflow.common.withdraw') }}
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

  <el-dialog v-model="startVisible" :title="t('workflow.instance.startTitle')" width="560px" destroy-on-close>
    <div v-if="enabledDefs.length === 0" class="text-sm text-slate-500 py-4 text-center">
      {{ t('workflow.instance.noEnabledDefs') }}
    </div>
    <el-form v-else label-width="100px">
      <el-form-item :label="t('workflow.common.definition')" required>
        <el-select v-model="startForm.definitionId" class="w-full" @change="onDefChange">
          <el-option v-for="d in enabledDefs" :key="d.id" :label="`${d.name} (${d.code})`" :value="d.id" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('workflow.common.title')" required>
        <el-input v-model="startForm.title" :placeholder="t('workflow.instance.titlePlaceholder')" />
      </el-form-item>
      <el-form-item :label="t('workflow.common.summary')">
        <el-input
          v-model="startForm.summary"
          type="textarea"
          :rows="2"
          :placeholder="t('workflow.instance.summaryPlaceholder')"
        />
      </el-form-item>

      <!-- 动态表单字段 -->
      <template v-if="selectedDef && (selectedDef.formSchema || []).length > 0">
        <el-divider content-position="left">{{ t('workflow.detail.formData') }}</el-divider>
        <el-form-item
          v-for="field in selectedDef.formSchema"
          :key="field.key"
          :label="field.label"
          :required="field.required"
        >
          <el-input-number
            v-if="field.type === 'number'"
            v-model="startForm.formData[field.key]"
            class="w-full"
          />
          <el-select
            v-else-if="field.type === 'select'"
            v-model="startForm.formData[field.key]"
            class="w-full"
            clearable
          >
            <el-option v-for="opt in field.options || []" :key="opt" :label="opt" :value="opt" />
          </el-select>
          <el-date-picker
            v-else-if="field.type === 'date'"
            v-model="startForm.formData[field.key]"
            type="date"
            value-format="YYYY-MM-DD"
            class="w-full"
          />
          <el-input
            v-else-if="field.type === 'textarea'"
            v-model="startForm.formData[field.key]"
            type="textarea"
            :rows="2"
            :placeholder="field.placeholder"
          />
          <el-input v-else v-model="startForm.formData[field.key]" :placeholder="field.placeholder" />
        </el-form-item>
      </template>
    </el-form>
    <template #footer>
      <el-button @click="startVisible = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :disabled="enabledDefs.length === 0" :loading="saving" @click="submitStart">
        {{ t('common.confirm') }}
      </el-button>
    </template>
  </el-dialog>

  <InstanceDetailDrawer v-model="drawerVisible" :instance-id="activeInstanceId" />
</template>
