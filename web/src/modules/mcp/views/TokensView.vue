<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import { AuditColumns, ListPageLayout, useColumnConfig, type ColumnDef } from '@/kit'
import { formatDateTime } from '@/utils/time'
import { appPath } from '@/utils/base'
import { useAuthStore } from '@/kernel/stores/auth'
import {
  createManagedToken,
  createMyToken,
  listAllTokens,
  listMyTokens,
  listRegisteredTools,
  revokeManagedToken,
  revokeMyToken,
  setTokenStatus,
  updateManagedToken,
  updateMyToken,
  type McpToken,
  type McpToolInfo,
} from '../api'

const { t } = useI18n()
const auth = useAuthStore()
const canManageAll = computed(() => hasPerm('mcp:token:manage'))
const activeTab = ref<'my' | 'all' | 'tools'>('my')
const innerShowSearch = ref(true)

const myLoading = ref(false)
const myTokens = ref<McpToken[]>([])
const tools = ref<McpToolInfo[]>([])
const managedTools = ref<McpToolInfo[]>([])
const selectableTools = computed(() => (createForAll.value ? managedTools.value : tools.value))

const allTable = useTable(listAllTokens, { keyword: '' })

const myColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'name', label: t('mcp.name'), locked: true },
  { key: 'tokenPrefix', label: t('mcp.prefix') },
  { key: 'mode', label: t('mcp.mode') },
  { key: 'maxSensitivity', label: t('mcp.maxSensitivity') },
  { key: 'allowedTools', label: t('mcp.allowedTools') },
  { key: 'expiresAt', label: t('mcp.expiresAt') },
  { key: 'createdBy', label: t('common.createdBy'), defaultVisible: false },
  { key: 'createdAt', label: t('common.createdAt'), defaultVisible: false },
  { key: 'updatedBy', label: t('common.updatedBy'), defaultVisible: false },
  { key: 'updatedAt', label: t('common.updatedAt'), defaultVisible: false },
]))

const allColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'name', label: t('mcp.name'), locked: true },
  { key: 'userId', label: t('mcp.userId') },
  { key: 'tokenPrefix', label: t('mcp.prefix') },
  { key: 'mode', label: t('mcp.mode') },
  { key: 'maxSensitivity', label: t('mcp.maxSensitivity') },
  { key: 'status', label: t('common.status') },
  { key: 'createdBy', label: t('common.createdBy'), defaultVisible: false },
  { key: 'createdAt', label: t('common.createdAt'), defaultVisible: false },
  { key: 'updatedBy', label: t('common.updatedBy'), defaultVisible: false },
  { key: 'updatedAt', label: t('common.updatedAt'), defaultVisible: false },
]))

const toolsColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'name', label: t('mcp.toolName'), locked: true },
  { key: 'description', label: t('mcp.description') },
  { key: 'perm', label: t('mcp.permCode') },
  { key: 'risk', label: t('mcp.risk') },
]))

const {
  visibleKeys: myVisibleKeys,
  isVisible: isMyColVisible,
  resetColumns: resetMyColumns,
} = useColumnConfig('mcp.my_tokens.list', myColumnDefs)

const {
  visibleKeys: allVisibleKeys,
  isVisible: isAllColVisible,
  resetColumns: resetAllColumns,
} = useColumnConfig('mcp.all_tokens.list', allColumnDefs)

const {
  visibleKeys: toolsVisibleKeys,
  isVisible: isToolsColVisible,
  resetColumns: resetToolsColumns,
} = useColumnConfig('mcp.tools.list', toolsColumnDefs)

const effectiveShowSearch = computed({
  get: () => (activeTab.value === 'my' ? false : innerShowSearch.value),
  set: (val: boolean) => {
    if (activeTab.value !== 'my') innerShowSearch.value = val
  },
})

const activeColumns = computed(() => {
  if (activeTab.value === 'all') return allColumnDefs.value
  if (activeTab.value === 'tools') return toolsColumnDefs.value
  return myColumnDefs.value
})

const activeVisibleKeys = computed({
  get: () => {
    if (activeTab.value === 'all') return allVisibleKeys.value
    if (activeTab.value === 'tools') return toolsVisibleKeys.value
    return myVisibleKeys.value
  },
  set: (val: string[]) => {
    if (activeTab.value === 'all') allVisibleKeys.value = val
    else if (activeTab.value === 'tools') toolsVisibleKeys.value = val
    else myVisibleKeys.value = val
  },
})

const activeLoading = computed(() => {
  if (activeTab.value === 'all') return allTable.loading.value
  if (activeTab.value === 'my') return myLoading.value
  return false
})

function onRefresh() {
  if (activeTab.value === 'all') allTable.load()
  else if (activeTab.value === 'tools') loadTools()
  else loadMy()
}

function onResetColumns() {
  if (activeTab.value === 'all') resetAllColumns()
  else if (activeTab.value === 'tools') resetToolsColumns()
  else resetMyColumns()
}

const createDlg = ref(false)
const createForAll = ref(false)
const editingId = ref('')
const resetExpiry = ref(false)
const saving = ref(false)
const form = reactive({
  userId: '',
  name: '',
  allowWrite: false,
  maxSensitivity: 'S1' as 'S0' | 'S1' | 'S2',
  allowedTools: [] as string[],
  allowedPerms: [] as string[],
  expiresDays: 90,
  remark: '',
})

const toolKeyword = ref('')
const toolRiskFilter = ref('')

function resetToolFilters() {
  toolKeyword.value = ''
  toolRiskFilter.value = ''
}

const selectablePerms = computed(() => {
  const set = new Set<string>(form.allowedPerms)
  for (const tl of selectableTools.value) {
    if (tl.perm) set.add(tl.perm)
  }
  return Array.from(set).sort()
})

const filteredTools = computed(() => {
  const kw = toolKeyword.value.trim().toLowerCase()
  const risk = toolRiskFilter.value
  return tools.value.filter((tl) => {
    if (risk && tl.risk !== risk) return false
    if (!kw) return true
    return (
      tl.name.toLowerCase().includes(kw) ||
      tl.description.toLowerCase().includes(kw) ||
      (tl.perm || '').toLowerCase().includes(kw)
    )
  })
})

const createdPlain = ref('')
const createdDlg = ref(false)

function openClientConfig(plain = '') {
  createdPlain.value = plain
  createdDlg.value = true
}

// MCP 端点直连后端：优先使用后端 mcp.publicEndpoint 配置（绝对地址），其次使用构建/开发环境配置的直连地址。
const mcpEndpoint = computed(() => {
  const configured = auth.capabilities.config?.mcp?.endpoint
  if (typeof configured === 'string' && /^https?:\/\//i.test(configured)) return configured
  if (typeof __BA_MCP_FALLBACK__ === 'string' && __BA_MCP_FALLBACK__) return __BA_MCP_FALLBACK__
  return `${window.location.origin}${appPath('/mcp')}`
})
const clientConfigSnippet = computed(() =>
  JSON.stringify(
    {
      mcpServers: {
        'base-admin': {
          url: mcpEndpoint.value,
          headers: {
            Authorization: `Bearer ${createdPlain.value || '<YOUR_PAT_TOKEN>'}`,
          },
        },
      },
    },
    null,
    2,
  ),
)

async function loadMy() {
  myLoading.value = true
  try {
    myTokens.value = (await listMyTokens()) || []
  } finally {
    myLoading.value = false
  }
}

async function loadTools() {
  tools.value = (await listRegisteredTools('self')) || []
  if (canManageAll.value) {
    managedTools.value = (await listRegisteredTools('all')) || []
  } else {
    managedTools.value = tools.value
  }
}

function openCreate(managed: boolean) {
  editingId.value = ''
  createForAll.value = managed
  resetExpiry.value = false
  Object.assign(form, {
    userId: '',
    name: '',
    allowWrite: false,
    maxSensitivity: 'S1',
    allowedTools: [],
    allowedPerms: [],
    expiresDays: 90,
    remark: '',
  })
  createDlg.value = true
}

function openEdit(row: McpToken, managed: boolean) {
  editingId.value = row.id
  createForAll.value = managed
  resetExpiry.value = false
  Object.assign(form, {
    userId: row.userId,
    name: row.name,
    allowWrite: !!row.allowWrite,
    maxSensitivity: row.maxSensitivity || 'S1',
    allowedTools: [...(row.allowedTools || [])],
    allowedPerms: [...(row.allowedPerms || [])],
    expiresDays: 90,
    remark: row.remark || '',
  })
  createDlg.value = true
}

async function submitCreate() {
  if (!form.name.trim()) {
    ElMessage.warning(t('mcp.tokenNameRequired'))
    return
  }
  saving.value = true
  try {
    if (editingId.value) {
      const updatePayload = {
        name: form.name.trim(),
        allowWrite: form.allowWrite,
        maxSensitivity: form.maxSensitivity,
        allowedTools: form.allowedTools,
        allowedPerms: form.allowedPerms,
        expiresDays: resetExpiry.value ? form.expiresDays : undefined,
        remark: form.remark,
      }
      if (createForAll.value) {
        await updateManagedToken(editingId.value, updatePayload)
      } else {
        await updateMyToken(editingId.value, updatePayload)
      }
      createDlg.value = false
      ElMessage.success(t('mcp.updatedMsg'))
    } else {
      const payload = {
        userId: createForAll.value && form.userId.trim() ? form.userId.trim() : undefined,
        name: form.name.trim(),
        allowWrite: form.allowWrite,
        maxSensitivity: form.maxSensitivity,
        allowedTools: form.allowedTools,
        allowedPerms: form.allowedPerms,
        expiresDays: form.expiresDays,
        remark: form.remark,
      }
      const res = createForAll.value ? await createManagedToken(payload) : await createMyToken(payload)
      createDlg.value = false
      createdPlain.value = res.plainToken
      createdDlg.value = true
    }
    await loadMy()
    if (canManageAll.value) {
      await allTable.load()
    }
  } finally {
    saving.value = false
  }
}

async function handleRevoke(row: McpToken, managed: boolean) {
  try {
    await ElMessageBox.confirm(t('mcp.revokeConfirm', { name: row.name }), t('common.confirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  if (managed) {
    await revokeManagedToken(row.id)
    await allTable.load()
  } else {
    await revokeMyToken(row.id)
    await loadMy()
  }
  ElMessage.success(t('mcp.revoked'))
}

async function toggleStatus(row: McpToken) {
  const next = row.status === 1 ? 0 : 1
  await setTokenStatus(row.id, next)
  ElMessage.success(next === 1 ? t('mcp.enabledMsg') : t('mcp.disabledMsg'))
  await allTable.load()
}

async function copyText(text: string) {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text)
    } else {
      const ta = document.createElement('textarea')
      ta.value = text
      ta.setAttribute('readonly', '')
      ta.style.position = 'fixed'
      ta.style.top = '-9999px'
      ta.style.left = '-9999px'
      ta.style.opacity = '0'
      document.body.appendChild(ta)
      ta.focus()
      ta.select()
      ta.setSelectionRange(0, text.length)
      const ok = document.execCommand('copy')
      document.body.removeChild(ta)
      if (!ok) {
        throw new Error('execCommand copy failed')
      }
    }
    ElMessage.success(t('mcp.copied'))
  } catch {
    ElMessage.warning(t('mcp.copyFailed'))
  }
}

onMounted(() => {
  loadMy()
  loadTools()
  if (canManageAll.value) {
    allTable.load()
  }
})
</script>

<template>
  <ListPageLayout
    v-model:show-search="effectiveShowSearch"
    v-model:visible-keys="activeVisibleKeys"
    v-model:page="allTable.page.value"
    v-model:page-size="allTable.pageSize.value"
    :search-toggleable="activeTab !== 'my'"
    :loading="activeLoading"
    :columns="activeColumns"
    :total="activeTab === 'all' ? allTable.total.value : undefined"
    @refresh="onRefresh"
    @page-change="allTable.load()"
    @reset-columns="onResetColumns"
  >
    <template #search>
      <el-form v-if="activeTab === 'all'" :inline="true" @submit.prevent="allTable.search()">
        <el-form-item :label="t('mcp.name')">
          <el-input v-model="allTable.query.keyword" :placeholder="t('mcp.searchPlaceholder')" clearable style="width: 260px" @keyup.enter="allTable.search()" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="allTable.reset()">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
      <el-form v-else-if="activeTab === 'tools'" :inline="true" @submit.prevent>
        <el-form-item :label="t('mcp.toolName')">
          <el-input v-model="toolKeyword" :placeholder="t('mcp.toolsSearchPlaceholder')" clearable style="width: 280px" />
        </el-form-item>
        <el-form-item :label="t('mcp.risk')">
          <el-select v-model="toolRiskFilter" clearable :placeholder="t('mcp.allRisk')" style="width: 160px">
            <el-option label="read" value="read" />
            <el-option label="write" value="write" />
            <el-option label="destructive" value="destructive" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button :icon="Refresh" @click="resetToolFilters">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #header>
      <div class="flex flex-wrap items-center justify-between gap-2 mb-2">
        <div class="text-sm text-slate-500">
          {{ t('mcp.endpointLabel') }}
          <code class="px-1.5 py-0.5 rounded bg-slate-100 text-slate-800">{{ mcpEndpoint }}</code>
        </div>
      </div>
      <el-tabs v-model="activeTab" class="mcp-tabs">
        <el-tab-pane :label="t('mcp.myTokens')" name="my" />
        <el-tab-pane v-if="canManageAll" :label="t('mcp.allTokens')" name="all" />
        <el-tab-pane :label="`${t('mcp.toolsList')} (${tools.length})`" name="tools" />
      </el-tabs>
    </template>

    <template #toolbar>
      <el-button v-perm="'mcp:token:self'" type="primary" :icon="Plus" @click="openCreate(false)">
        {{ t('mcp.createToken') }}
      </el-button>
      <el-button v-if="canManageAll" type="success" plain :icon="Plus" @click="openCreate(true)">
        {{ t('mcp.createForAccount') }}
      </el-button>
      <el-button @click="openClientConfig('')">
        {{ t('mcp.clientConfigBtn') }}
      </el-button>
    </template>

    <el-table v-if="activeTab === 'my'" key="my" :data="myTokens" v-loading="myLoading" height="100%" border stripe>
      <el-table-column v-if="isMyColVisible('name')" prop="name" :label="t('mcp.name')" min-width="160" show-overflow-tooltip sortable />
      <el-table-column v-if="isMyColVisible('tokenPrefix')" prop="tokenPrefix" :label="t('mcp.prefix')" width="170" sortable>
        <template #default="{ row }">
          <code>{{ row.tokenPrefix }}...</code>
        </template>
      </el-table-column>
      <el-table-column v-if="isMyColVisible('mode')" prop="allowWrite" :label="t('mcp.mode')" width="125" sortable>
        <template #default="{ row }">
          <el-tag :type="row.allowWrite ? 'warning' : 'success'" size="small">
            {{ row.allowWrite ? t('mcp.allowWriteLabel') : t('mcp.readOnlyLabel') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isMyColVisible('maxSensitivity')" prop="maxSensitivity" :label="t('mcp.maxSensitivity')" width="100" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="row.maxSensitivity === 'S2' ? 'danger' : row.maxSensitivity === 'S0' ? 'info' : 'primary'" size="small">
            {{ row.maxSensitivity || 'S1' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isMyColVisible('allowedTools')" :label="t('mcp.allowedTools')" min-width="220">
        <template #default="{ row }">
          <span v-if="!row.allowedTools?.length && !row.allowedPerms?.length" class="text-slate-400">{{ t('mcp.allowedToolsAll') }}</span>
          <el-tag v-for="tool in row.allowedTools" :key="tool" size="small" class="mr-1 mb-0.5">{{ tool }}</el-tag>
          <el-tag v-for="perm in row.allowedPerms" :key="perm" size="small" type="info" class="mr-1 mb-0.5">{{ perm }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isMyColVisible('expiresAt')" prop="expiresAt" :label="t('mcp.expiresAt')" width="175" sortable>
        <template #default="{ row }">
          {{ row.expiresAt ? formatDateTime(row.expiresAt) : t('mcp.expiresNever') }}
        </template>
      </el-table-column>
      <AuditColumns :is-visible="isMyColVisible" />
      <el-table-column :label="t('common.actions')" width="140" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button link type="primary" @click="openEdit(row, false)">{{ t('common.edit') }}</el-button>
            <el-button link type="danger" @click="handleRevoke(row, false)">{{ t('mcp.revoke') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <el-table v-else-if="activeTab === 'all'" key="all" :data="allTable.list.value" v-loading="allTable.loading.value" height="100%" border stripe>
      <el-table-column v-if="isAllColVisible('name')" prop="name" :label="t('mcp.name')" min-width="150" show-overflow-tooltip sortable />
      <el-table-column v-if="isAllColVisible('userId')" prop="userId" :label="t('mcp.userId')" min-width="200" show-overflow-tooltip sortable />
      <el-table-column v-if="isAllColVisible('tokenPrefix')" prop="tokenPrefix" :label="t('mcp.prefix')" width="160" sortable>
        <template #default="{ row }"><code>{{ row.tokenPrefix }}...</code></template>
      </el-table-column>
      <el-table-column v-if="isAllColVisible('mode')" prop="allowWrite" :label="t('mcp.mode')" width="120" sortable>
        <template #default="{ row }">
          <el-tag :type="row.allowWrite ? 'warning' : 'success'" size="small">
            {{ row.allowWrite ? t('mcp.allowWriteLabel') : t('mcp.readOnlyLabel') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isAllColVisible('maxSensitivity')" prop="maxSensitivity" :label="t('mcp.maxSensitivity')" width="95" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="row.maxSensitivity === 'S2' ? 'danger' : row.maxSensitivity === 'S0' ? 'info' : 'primary'" size="small">
            {{ row.maxSensitivity || 'S1' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isAllColVisible('status')" prop="status" :label="t('common.status')" width="95" sortable>
        <template #default="{ row }">
          <el-tag :type="row.status === 1 ? 'success' : 'danger'" size="small">
            {{ row.status === 1 ? t('common.enabled') : t('common.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <AuditColumns :is-visible="isAllColVisible" />
      <el-table-column :label="t('common.actions')" width="190" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button link type="primary" @click="openEdit(row, true)">{{ t('common.edit') }}</el-button>
            <el-button link type="primary" @click="toggleStatus(row)">
              {{ row.status === 1 ? t('common.disable') : t('common.enable') }}
            </el-button>
            <el-button link type="danger" @click="handleRevoke(row, true)">{{ t('mcp.revoke') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <el-table v-else key="tools" :data="filteredTools" height="100%" border stripe>
      <el-table-column v-if="isToolsColVisible('name')" prop="name" :label="t('mcp.toolName')" min-width="200" show-overflow-tooltip sortable>
        <template #default="{ row }"><code>{{ row.name }}</code></template>
      </el-table-column>
      <el-table-column v-if="isToolsColVisible('description')" prop="description" :label="t('mcp.description')" min-width="260" show-overflow-tooltip />
      <el-table-column v-if="isToolsColVisible('perm')" prop="perm" :label="t('mcp.permCode')" min-width="180" show-overflow-tooltip sortable>
        <template #default="{ row }"><code>{{ row.perm || '-' }}</code></template>
      </el-table-column>
      <el-table-column v-if="isToolsColVisible('risk')" prop="risk" :label="t('mcp.risk')" width="110" sortable>
        <template #default="{ row }">
          <el-tag :type="row.risk === 'read' ? 'success' : row.risk === 'write' ? 'warning' : 'danger'" size="small">
            {{ row.risk }}
          </el-tag>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="createDlg" :title="editingId ? t('mcp.editToken') : (createForAll ? t('mcp.createManagedTitle') : t('mcp.createToken'))" width="560px">
        <el-form :model="form" label-width="130px">
          <el-form-item v-if="createForAll && !editingId" :label="t('mcp.targetUserId')">
            <el-input v-model="form.userId" :placeholder="t('mcp.targetUserIdPlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('mcp.tokenName')" required>
            <el-input v-model="form.name" :placeholder="t('mcp.tokenNamePlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('mcp.allowWrite')">
            <el-switch v-model="form.allowWrite" />
            <span class="ml-2 text-xs text-slate-400">{{ t('mcp.allowWriteHint') }}</span>
          </el-form-item>
          <el-form-item :label="t('mcp.maxSensitivity')">
            <el-select v-model="form.maxSensitivity" class="w-full">
              <el-option :label="t('mcp.sensitivityS0')" value="S0" />
              <el-option :label="t('mcp.sensitivityS1')" value="S1" />
              <el-option :label="t('mcp.sensitivityS2')" value="S2" />
            </el-select>
            <div class="text-xs text-slate-400 mt-1">{{ t('mcp.sensitivityNote') }}</div>
          </el-form-item>
          <el-form-item :label="t('mcp.allowedTools')">
            <el-select v-model="form.allowedTools" multiple filterable clearable :placeholder="t('mcp.allowedToolsPlaceholder')" class="w-full">
              <el-option v-for="tool in selectableTools" :key="tool.name" :label="`${tool.name} (${tool.risk})`" :value="tool.name" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('mcp.allowedPerms')">
            <el-select v-model="form.allowedPerms" multiple filterable clearable :placeholder="t('mcp.allowedPermsPlaceholder')" class="w-full">
              <el-option v-for="p in selectablePerms" :key="p" :label="p" :value="p" />
            </el-select>
          </el-form-item>
          <el-form-item v-if="editingId" :label="t('mcp.resetExpiry')">
            <el-switch v-model="resetExpiry" />
            <span class="ml-2 text-xs text-slate-400">{{ t('mcp.keepExpiryHint') }}</span>
          </el-form-item>
          <el-form-item v-if="!editingId || resetExpiry" :label="t('mcp.expiresDays')">
            <el-input-number v-model="form.expiresDays" :min="0" :max="3650" />
            <span class="ml-2 text-xs text-slate-400">{{ t('mcp.expiresHint') }}</span>
          </el-form-item>
          <el-form-item :label="t('common.remark')">
            <el-input v-model="form.remark" type="textarea" :rows="2" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="createDlg = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="saving" @click="submitCreate">{{ editingId ? t('common.save') : t('mcp.confirmIssue') }}</el-button>
        </template>
      </el-dialog>

      <el-dialog v-model="createdDlg" :title="createdPlain ? t('mcp.tokenCreatedTitle') : t('mcp.clientConfigTitle')" width="600px">
        <el-alert
          v-if="createdPlain"
          type="warning"
          :closable="false"
          show-icon
          class="mb-3"
          :title="t('mcp.tokenCreatedAlert')"
        />
        <el-alert
          v-else
          type="info"
          :closable="false"
          show-icon
          class="mb-3"
          :title="t('mcp.clientConfigNote')"
        />
        <div v-if="createdPlain" class="flex items-center gap-2 mb-4">
          <el-input :model-value="createdPlain" readonly />
          <el-button type="primary" @click="copyText(createdPlain)">{{ t('mcp.copyToken') }}</el-button>
        </div>
        <div class="text-xs text-slate-500 mb-1">{{ t('mcp.clientConfigHint') }}</div>
        <pre class="p-3 rounded bg-slate-900 text-slate-100 text-xs overflow-x-auto">{{ clientConfigSnippet }}</pre>
        <template #footer>
          <el-button @click="copyText(clientConfigSnippet)">{{ t('mcp.copyConfig') }}</el-button>
          <el-button type="primary" @click="createdDlg = false">{{ createdPlain ? t('mcp.savedAck') : t('common.confirm') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>

<style scoped>
.mcp-tabs :deep(.el-tabs__header) {
  margin-bottom: 0;
}
</style>
