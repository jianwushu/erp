<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import { formatDateTime } from '@/utils/time'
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
const canManageAll = computed(() => hasPerm('mcp:token:manage'))
const activeTab = ref<'my' | 'all' | 'tools'>('my')

const myLoading = ref(false)
const myTokens = ref<McpToken[]>([])
const tools = ref<McpToolInfo[]>([])
const managedTools = ref<McpToolInfo[]>([])
const selectableTools = computed(() => (createForAll.value ? managedTools.value : tools.value))

const allTable = useTable(listAllTokens, { keyword: '' })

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
  expiresDays: 90,
  remark: '',
})

const createdPlain = ref('')
const createdDlg = ref(false)

function openClientConfig(plain = '') {
  createdPlain.value = plain
  createdDlg.value = true
}

const mcpEndpoint = computed(() => `${window.location.origin}/mcp`)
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
  await navigator.clipboard.writeText(text)
  ElMessage.success(t('mcp.copied'))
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
  <el-card shadow="never">
    <div class="flex items-center justify-between mb-3">
      <div class="text-sm text-slate-500">
        {{ t('mcp.endpointLabel') }}
        <code class="px-1.5 py-0.5 rounded bg-slate-100 text-slate-800">{{ mcpEndpoint }}</code>
      </div>
      <div class="flex gap-2">
        <el-button @click="openClientConfig('')">
          {{ t('mcp.clientConfigBtn') }}
        </el-button>
        <el-button v-perm="'mcp:token:self'" type="primary" @click="openCreate(false)">
          {{ t('mcp.createToken') }}
        </el-button>
        <el-button v-if="canManageAll" type="success" plain @click="openCreate(true)">
          {{ t('mcp.createForAccount') }}
        </el-button>
      </div>
    </div>

    <el-tabs v-model="activeTab">
      <el-tab-pane :label="t('mcp.myTokens')" name="my">
        <el-table :data="myTokens" v-loading="myLoading" border stripe>
          <el-table-column prop="name" :label="t('mcp.name')" min-width="150" />
          <el-table-column prop="tokenPrefix" :label="t('mcp.prefix')" width="170">
            <template #default="{ row }">
              <code>{{ row.tokenPrefix }}...</code>
            </template>
          </el-table-column>
          <el-table-column :label="t('mcp.mode')" width="125">
            <template #default="{ row }">
              <el-tag :type="row.allowWrite ? 'warning' : 'success'" size="small">
                {{ row.allowWrite ? t('mcp.allowWriteLabel') : t('mcp.readOnlyLabel') }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="敏感上限" width="100" align="center">
            <template #default="{ row }">
              <el-tag :type="row.maxSensitivity === 'S2' ? 'danger' : row.maxSensitivity === 'S0' ? 'info' : 'primary'" size="small">
                {{ row.maxSensitivity || 'S1' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('mcp.allowedTools')" min-width="180">
            <template #default="{ row }">
              <span v-if="!row.allowedTools?.length" class="text-slate-400">{{ t('mcp.allowedToolsAll') }}</span>
              <el-tag v-for="tool in row.allowedTools" :key="tool" size="small" class="mr-1">{{ tool }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('mcp.expiresAt')" width="175">
            <template #default="{ row }">
              {{ row.expiresAt ? formatDateTime(row.expiresAt) : t('mcp.expiresNever') }}
            </template>
          </el-table-column>
          <el-table-column :label="t('common.actions')" width="140" fixed="right">
            <template #default="{ row }">
              <el-button link type="primary" @click="openEdit(row, false)">{{ t('common.edit') }}</el-button>
              <el-button link type="danger" @click="handleRevoke(row, false)">{{ t('mcp.revoke') }}</el-button>
            </template>
          </el-table-column>
        </el-table>
      </el-tab-pane>

      <el-tab-pane v-if="canManageAll" :label="t('mcp.allTokens')" name="all">
        <div class="flex gap-2 mb-3">
          <el-input v-model="allTable.query.keyword" :placeholder="t('mcp.searchPlaceholder')" clearable style="width: 260px" @keyup.enter="allTable.search" />
          <el-button type="primary" @click="allTable.search">{{ t('common.search') }}</el-button>
        </div>
        <el-table :data="allTable.list.value" v-loading="allTable.loading.value" border stripe>
          <el-table-column prop="name" :label="t('mcp.name')" min-width="140" />
          <el-table-column prop="userId" :label="t('mcp.userId')" min-width="200" show-overflow-tooltip />
          <el-table-column prop="tokenPrefix" :label="t('mcp.prefix')" width="160">
            <template #default="{ row }"><code>{{ row.tokenPrefix }}...</code></template>
          </el-table-column>
          <el-table-column :label="t('mcp.mode')" width="120">
            <template #default="{ row }">
              <el-tag :type="row.allowWrite ? 'warning' : 'success'" size="small">
                {{ row.allowWrite ? t('mcp.allowWriteLabel') : t('mcp.readOnlyLabel') }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('common.status')" width="95">
            <template #default="{ row }">
              <el-tag :type="row.status === 1 ? 'success' : 'danger'" size="small">
                {{ row.status === 1 ? t('common.enabled') : t('common.disabled') }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('common.actions')" width="200" fixed="right">
            <template #default="{ row }">
              <el-button link type="primary" @click="openEdit(row, true)">{{ t('common.edit') }}</el-button>
              <el-button link type="primary" @click="toggleStatus(row)">
                {{ row.status === 1 ? t('common.disable') : t('common.enable') }}
              </el-button>
              <el-button link type="danger" @click="handleRevoke(row, true)">{{ t('mcp.revoke') }}</el-button>
            </template>
          </el-table-column>
        </el-table>
        <div class="flex justify-end mt-3">
          <el-pagination
            v-model:current-page="allTable.page.value"
            v-model:page-size="allTable.pageSize.value"
            :total="allTable.total.value"
            layout="total, prev, pager, next"
            @current-change="allTable.load"
          />
        </div>
      </el-tab-pane>

      <el-tab-pane :label="t('mcp.toolsList')" name="tools">
        <el-table :data="tools" border stripe>
          <el-table-column prop="name" :label="t('mcp.toolName')" width="200">
            <template #default="{ row }"><code>{{ row.name }}</code></template>
          </el-table-column>
          <el-table-column prop="description" :label="t('mcp.description')" min-width="240" />
          <el-table-column prop="perm" :label="t('mcp.permCode')" width="180">
            <template #default="{ row }"><code>{{ row.perm || '-' }}</code></template>
          </el-table-column>
          <el-table-column prop="risk" :label="t('mcp.risk')" width="110">
            <template #default="{ row }">
              <el-tag :type="row.risk === 'read' ? 'success' : row.risk === 'write' ? 'warning' : 'danger'" size="small">
                {{ row.risk }}
              </el-tag>
            </template>
          </el-table-column>
        </el-table>
      </el-tab-pane>
    </el-tabs>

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
        <el-form-item label="敏感上限">
          <el-select v-model="form.maxSensitivity" class="w-full">
            <el-option label="S0 — 公开基础数据（物料编码/名称/规格）" value="S0" />
            <el-option label="S1 — 业务脱敏数据（数量/状态/交期/等级，默认）" value="S1" />
            <el-option label="S2 — 含价格/成本/毛利（仍需账号拥有对应字段权限）" value="S2" />
          </el-select>
          <div class="text-xs text-slate-400 mt-1">注：S3（手机/银行账号/税号等）永久禁止经 MCP 返回</div>
        </el-form-item>
        <el-form-item :label="t('mcp.allowedTools')">
          <el-select v-model="form.allowedTools" multiple clearable :placeholder="t('mcp.allowedToolsPlaceholder')" class="w-full">
            <el-option v-for="tool in selectableTools" :key="tool.name" :label="`${tool.name} (${tool.risk})`" :value="tool.name" />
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
  </el-card>
</template>
