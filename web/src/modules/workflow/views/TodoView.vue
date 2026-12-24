<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Search, Refresh } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { ListPageLayout, useActionColWidth, useColumnConfig } from '@/erp-kit'
import { useTable } from '@/kernel/composables/useTable'
import { hasPerm } from '@/kernel/directives/perm'
import { formatDateTime } from '@/utils/time'
import {
  addSignTask,
  getInstanceDetail,
  listTodoTasks,
  listUserOptions,
  returnTask,
  type ReturnableNode,
  type TaskItem,
  type UserOption,
} from '@/modules/workflow/api'
import InstanceDetailDrawer from '../components/InstanceDetailDrawer.vue'

const { t } = useI18n()
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listTodoTasks, {
  keyword: '',
})

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('workflow.todo.list', [
  { key: 'title', label: t('workflow.common.title'), locked: true },
  { key: 'definitionName', label: t('workflow.common.definition') },
  { key: 'nodeName', label: t('workflow.common.node') },
  { key: 'approveMode', label: t('workflow.common.mode') },
  { key: 'initiatorName', label: t('workflow.common.initiator') },
  { key: 'createdAt', label: t('workflow.common.createdAt') },
])

const actionColWidth = useActionColWidth(list, () => {
  if (!hasPerm('workflow:task:handle')) return []
  return [t('workflow.detail.handleTitle'), t('workflow.common.return'), t('workflow.common.addSign')]
})

const drawerVisible = ref(false)
const activeInstanceId = ref('')
const activeTaskId = ref('')

// 快捷退回弹窗
const returnVisible = ref(false)
const returnLoading = ref(false)
const returnTaskId = ref('')
const returnTargetNodeId = ref('')
const returnComment = ref('')
const returnNodes = ref<ReturnableNode[]>([])

// 快捷加签弹窗
const addSignVisible = ref(false)
const addSignLoading = ref(false)
const addSignTaskId = ref('')
const addSignMode = ref<'before' | 'after'>('before')
const addSignUserIds = ref<string[]>([])
const addSignComment = ref('')
const userOptions = ref<UserOption[]>([])

function modeLabel(mode: string): string {
  switch (mode) {
    case 'all':
      return t('workflow.common.modeAll')
    case 'percent':
      return t('workflow.common.modePercent')
    case 'sequential':
      return t('workflow.common.modeSequential')
    default:
      return t('workflow.common.modeAny')
  }
}

function openHandle(row: TaskItem) {
  activeInstanceId.value = row.instanceId
  activeTaskId.value = row.id
  drawerVisible.value = true
}

async function openReturnDialog(row: TaskItem) {
  returnTaskId.value = row.id
  returnTargetNodeId.value = ''
  returnComment.value = ''
  returnNodes.value = []
  returnLoading.value = true
  try {
    const detail = await getInstanceDetail(row.instanceId)
    returnNodes.value = detail.returnableNodes || []
    if (returnNodes.value.length === 0) {
      ElMessage.warning(t('workflow.task.noReturnableNodes'))
      return
    }
    returnTargetNodeId.value = returnNodes.value[0].nodeId
    returnVisible.value = true
  } finally {
    returnLoading.value = false
  }
}

async function confirmReturn() {
  if (!returnTaskId.value || !returnTargetNodeId.value) {
    ElMessage.warning(t('workflow.task.selectReturnNode'))
    return
  }
  returnLoading.value = true
  try {
    await returnTask(returnTaskId.value, returnTargetNodeId.value, returnComment.value)
    ElMessage.success(t('workflow.task.returned'))
    returnVisible.value = false
    await load()
  } finally {
    returnLoading.value = false
  }
}

async function openAddSignDialog(row: TaskItem) {
  addSignTaskId.value = row.id
  addSignMode.value = 'before'
  addSignUserIds.value = []
  addSignComment.value = ''
  if (userOptions.value.length === 0) {
    userOptions.value = (await listUserOptions().catch(() => [])) || []
  }
  addSignVisible.value = true
}

async function confirmAddSign() {
  if (!addSignTaskId.value || addSignUserIds.value.length === 0) {
    ElMessage.warning(t('workflow.task.selectAddSignUsers'))
    return
  }
  addSignLoading.value = true
  try {
    await addSignTask(addSignTaskId.value, addSignMode.value, addSignUserIds.value, addSignComment.value)
    ElMessage.success(t('workflow.task.addSigned'))
    addSignVisible.value = false
    await load()
  } finally {
    addSignLoading.value = false
  }
}

onMounted(load)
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
          <el-input v-model="query.keyword" :placeholder="t('workflow.common.keywordPlaceholder')" clearable />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <el-table :data="list" v-loading="loading" border stripe height="100%">
      <el-table-column :label="t('workflow.common.title')" min-width="240" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openHandle(row)">{{ row.title }}</el-link>
          <el-tag v-if="row.originalAssigneeName" size="small" type="warning" class="ml-1.5">
            {{ t('workflow.task.delegatedFrom', { name: row.originalAssigneeName }) }}
          </el-tag>
          <el-tag v-if="row.addSignType" size="small" type="primary" class="ml-1">
            {{
              row.addSignType === 'before'
                ? t('workflow.task.addSignBefore')
                : t('workflow.task.addSignAfter')
            }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('definitionName')"
        prop="definitionName"
        :label="t('workflow.common.definition')"
        min-width="150"
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isVisible('nodeName')"
        prop="nodeName"
        :label="t('workflow.common.node')"
        min-width="150"
        show-overflow-tooltip
      />
      <el-table-column v-if="isVisible('approveMode')" :label="t('workflow.common.mode')" width="110" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="row.approveMode === 'all' ? 'warning' : 'info'">
            {{ modeLabel(row.approveMode) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('initiatorName')"
        prop="initiatorName"
        :label="t('workflow.common.initiator')"
        width="120"
      />
      <el-table-column v-if="isVisible('createdAt')" :label="t('workflow.common.createdAt')" width="175">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button v-perm="'workflow:task:handle'" link type="primary" @click="openHandle(row)">
              {{ t('workflow.detail.handleTitle') }}
            </el-button>
            <el-button v-perm="'workflow:task:handle'" link type="warning" @click="openReturnDialog(row)">
              {{ t('workflow.common.return') }}
            </el-button>
            <el-button v-perm="'workflow:task:handle'" link type="primary" @click="openAddSignDialog(row)">
              {{ t('workflow.common.addSign') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <InstanceDetailDrawer
        v-model="drawerVisible"
        :instance-id="activeInstanceId"
        :task-id="activeTaskId"
        @handled="load"
      />

      <!-- 快捷退回弹窗 -->
      <el-dialog v-model="returnVisible" :title="t('workflow.task.returnTitle')" width="420px" destroy-on-close>
        <el-form label-width="88px">
          <el-form-item :label="t('workflow.task.returnTargetNode')" required>
            <el-select v-model="returnTargetNodeId" :placeholder="t('workflow.task.selectReturnNode')" class="w-full">
              <el-option v-for="n in returnNodes" :key="n.nodeId" :label="n.nodeName" :value="n.nodeId" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('workflow.common.comment')">
            <el-input v-model="returnComment" type="textarea" :rows="2" :placeholder="t('workflow.common.commentPlaceholder')" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="returnVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="warning" :loading="returnLoading" @click="confirmReturn">{{ t('common.confirm') }}</el-button>
        </template>
      </el-dialog>

      <!-- 快捷加签弹窗 -->
      <el-dialog v-model="addSignVisible" :title="t('workflow.task.addSignTitle')" width="460px" destroy-on-close>
        <el-form label-width="88px">
          <el-form-item :label="t('workflow.task.addSignMode')" required>
            <el-radio-group v-model="addSignMode">
              <el-radio value="before">{{ t('workflow.task.addSignBefore') }}</el-radio>
              <el-radio value="after">{{ t('workflow.task.addSignAfter') }}</el-radio>
            </el-radio-group>
          </el-form-item>
          <el-form-item :label="t('workflow.task.addSignUsers')" required>
            <el-select
              v-model="addSignUserIds"
              multiple
              filterable
              :placeholder="t('workflow.task.selectAddSignUsers')"
              class="w-full"
            >
              <el-option
                v-for="u in userOptions"
                :key="u.id"
                :label="u.nickname ? `${u.nickname} (${u.username})` : u.username"
                :value="u.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('workflow.common.comment')">
            <el-input v-model="addSignComment" type="textarea" :rows="2" :placeholder="t('workflow.common.commentPlaceholder')" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="addSignVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="addSignLoading" @click="confirmAddSign">{{ t('common.confirm') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
