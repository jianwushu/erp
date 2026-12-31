<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, QuestionFilled, Refresh, Search } from '@element-plus/icons-vue'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { AuditColumns, ListPageLayout, useColumnConfig, type ColumnDef } from '@/kit'
import {
  createChannel,
  deleteChannel,
  listChannels,
  testChannel,
  updateChannel,
  type ChannelConfig,
} from '@/modules/platform/api'
import SceneRoutePanel from './SceneRoutePanel.vue'

const { t } = useI18n()
const activeTab = ref<'channels' | 'routes'>('channels')
const routePanelRef = ref<InstanceType<typeof SceneRoutePanel> | null>(null)
const channelTypeDict = useDict('msg_channel_type')

const webhookTip = computed(() => {
  if (form.channelType === 'feishu') return t('platform.message.channel.webhookTipFeishu')
  if (form.channelType === 'dingtalk') return t('platform.message.channel.webhookTipDingtalk')
  return t('platform.message.channel.webhookTipWecom')
})

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listChannels,
  { keyword: '', channelType: '' },
)

const listColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'name', label: t('platform.message.channel.name'), locked: true },
  { key: 'channelType', label: t('platform.message.channel.channelType') },
  { key: 'remark', label: t('platform.message.channel.remark') },
  { key: 'status', label: t('common.status') },
  { key: 'createdBy', label: t('common.createdBy'), defaultVisible: false },
  { key: 'createdAt', label: t('common.createdAt'), defaultVisible: false },
  { key: 'updatedBy', label: t('common.updatedBy'), defaultVisible: false },
  { key: 'updatedAt', label: t('common.updatedAt'), defaultVisible: false },
]))

const {
  visibleKeys: listVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('message.channel.list', listColumnDefs)

const dialogVisible = ref(false)
const editingId = ref('')
const saving = ref(false)
const testingId = ref('')

const form = reactive({
  name: '',
  channelType: 'wecom',
  webhookUrl: '',
  secret: '',
  corpId: '',
  agentId: 0,
  appId: '',
  portalBaseUrl: '',
  smtpHost: '',
  smtpPort: 587,
  smtpUser: '',
  smtpPass: '',
  smtpFrom: '',
  minLevel: 'warn',
  categories: [] as string[],
  status: 1,
  remark: '',
})

function openDialog(row?: ChannelConfig) {
  editingId.value = row?.id || ''
  Object.assign(form, {
    name: row?.name || '',
    channelType: row?.channelType || 'wecom',
    webhookUrl: row?.webhookUrl || '',
    secret: '',
    corpId: row?.corpId || '',
    agentId: row?.agentId || 0,
    appId: row?.appId || '',
    portalBaseUrl: row?.portalBaseUrl || '',
    smtpHost: row?.smtpHost || '',
    smtpPort: row?.smtpPort || 587,
    smtpUser: row?.smtpUser || '',
    smtpPass: '',
    smtpFrom: row?.smtpFrom || '',
    minLevel: row?.minLevel || 'warn',
    categories: row?.categories ? [...row.categories] : [],
    status: row?.status ?? 1,
    remark: row?.remark || '',
  })
  dialogVisible.value = true
}

async function submit() {
  saving.value = true
  try {
    if (editingId.value) {
      await updateChannel(editingId.value, form)
      ElMessage.success(t('platform.message.channel.updated'))
    } else {
      await createChannel(form)
      ElMessage.success(t('platform.message.channel.created'))
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function onTest(row: ChannelConfig) {
  let receiver = ''
  if (row.channelType === 'wecom_app' || row.channelType === 'feishu_app') {
    const placeholder =
      row.channelType === 'wecom_app'
        ? t('platform.message.channel.testReceiverWecomPlaceholder')
        : t('platform.message.channel.testReceiverFeishuPlaceholder')
    try {
      const res = await ElMessageBox.prompt(t('platform.message.channel.testReceiverTip'), t('platform.message.channel.sendTest'), {
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel'),
        inputPlaceholder: placeholder,
        inputValidator: (v: string) => !!v?.trim() || t('platform.message.channel.testReceiverRequired'),
      })
      receiver = (res.value || '').trim()
    } catch {
      return
    }
  } else if (row.channelType === 'smtp') {
    try {
      const res = await ElMessageBox.prompt(
        t('platform.message.channel.testReceiverSmtpTip'),
        t('platform.message.channel.sendTest'),
        {
          confirmButtonText: t('common.confirm'),
          cancelButtonText: t('common.cancel'),
          inputPlaceholder: t('platform.message.channel.testReceiverSmtpPlaceholder'),
          inputValidator: (v: string) => {
            const raw = (v || '').trim()
            if (!raw) return true
            const parts = raw.split(/[,，;；\s]+/).filter(Boolean)
            if (parts.length === 0) return true
            const valid = parts.every((item) => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(item))
            return valid || t('platform.message.channel.testReceiverSmtpInvalid')
          },
        },
      )
      receiver = (res.value || '').trim()
    } catch {
      return
    }
  }
  testingId.value = row.id
  try {
    await testChannel(row.id, receiver)
    ElMessage.success(t('platform.message.channel.testSuccess'))
  } finally {
    testingId.value = ''
  }
}

async function onDelete(row: ChannelConfig) {
  try {
    await ElMessageBox.confirm(
      t('platform.message.channel.deleteConfirm', { name: row.name }),
      t('common.confirmTitle'),
      { type: 'warning' },
    )
  } catch {
    return
  }
  await deleteChannel(row.id)
  ElMessage.success(t('common.deleted'))
  await load()
}

onMounted(load)

function onTabChange(name: string | number) {
  if (name === 'routes') {
    routePanelRef.value?.load()
  }
}
</script>

<template>
  <div class="flex flex-col h-full">
    <el-tabs v-model="activeTab" class="px-1" @tab-change="onTabChange">
      <el-tab-pane :label="t('platform.message.channel.tabChannels')" name="channels" />
      <el-tab-pane :label="t('platform.message.channel.tabRoutes')" name="routes" />
    </el-tabs>

    <div v-if="activeTab === 'routes'" class="flex-1 min-h-0 p-1">
      <SceneRoutePanel ref="routePanelRef" />
    </div>

    <div v-else class="flex-1 min-h-0">
      <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="listColumnDefs"
    :total="total"
    @refresh="load"
    @page-change="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="search">
        <el-form-item :label="t('platform.message.channel.name')">
          <el-input v-model="query.keyword" :placeholder="t('platform.message.channel.namePlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('platform.message.channel.channelType')">
          <el-select v-model="query.channelType" :placeholder="t('common.all')" clearable style="width: 140px">
            <el-option v-for="d in channelTypeDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'message:channel:manage'" type="primary" :icon="Plus" @click="openDialog()">
        {{ t('platform.message.channel.add') }}
      </el-button>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isColVisible('name')" prop="name" :label="t('platform.message.channel.name')" min-width="180" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('channelType')" prop="channelType" :label="t('platform.message.channel.channelType')" width="150" sortable>
        <template #default="{ row }">
          <DictTag code="msg_channel_type" :value="row.channelType" />
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('remark')" prop="remark" :label="t('platform.message.channel.remark')" min-width="180" show-overflow-tooltip />
      <el-table-column v-if="isColVisible('status')" prop="status" :label="t('common.status')" width="96" sortable>
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">
            {{ row.status === 1 ? t('platform.message.channel.enabled') : t('platform.message.channel.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <AuditColumns :is-visible="isColVisible" />
      <el-table-column :label="t('common.actions')" width="210" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button
              v-perm="'message:channel:manage'"
              link
              type="success"
              :loading="testingId === row.id"
              @click="onTest(row)"
            >
              {{ t('platform.message.channel.sendTest') }}
            </el-button>
            <el-button v-perm="'message:channel:manage'" link type="primary" @click="openDialog(row)">
              {{ t('common.edit') }}
            </el-button>
            <el-button v-perm="'message:channel:manage'" link type="danger" @click="onDelete(row)">
              {{ t('common.delete') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog
        v-model="dialogVisible"
        :title="editingId ? t('platform.message.channel.edit') : t('platform.message.channel.add')"
        width="580px"
        append-to-body
      >
        <el-form :model="form" label-width="124px">
          <el-form-item :label="t('platform.message.channel.name')" required>
            <el-input v-model="form.name" />
          </el-form-item>
          <el-form-item :label="t('platform.message.channel.channelType')" required>
            <el-select v-model="form.channelType" class="w-full">
              <el-option v-for="d in channelTypeDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
            </el-select>
          </el-form-item>

          <template v-if="form.channelType === 'wecom_app'">
            <el-form-item :label="t('platform.message.channel.corpId')" required>
              <el-input v-model="form.corpId" placeholder="ww1234567890abcdef" />
            </el-form-item>
            <el-form-item :label="t('platform.message.channel.agentId')" required>
              <el-input-number v-model="form.agentId" :min="1" :max="2147483647" />
            </el-form-item>
            <el-form-item :label="t('platform.message.channel.appSecret')" required>
              <el-input
                v-model="form.secret"
                type="password"
                show-password
                :placeholder="t('platform.message.channel.appSecretPlaceholder')"
              />
            </el-form-item>
            <el-form-item>
              <template #label>
                <span class="inline-flex items-center gap-1">
                  {{ t('platform.message.channel.portalBaseUrl') }}
                  <el-tooltip :content="t('platform.message.channel.portalBaseUrlTip')" placement="top">
                    <el-icon class="cursor-help text-slate-400"><QuestionFilled /></el-icon>
                  </el-tooltip>
                </span>
              </template>
              <el-input v-model="form.portalBaseUrl" placeholder="https://portal.example.com" />
            </el-form-item>
          </template>
          <template v-else-if="form.channelType === 'feishu_app'">
            <el-form-item :label="t('platform.message.channel.appId')" required>
              <el-input v-model="form.appId" placeholder="cli_xxxxxxxxxxxx" />
            </el-form-item>
            <el-form-item :label="t('platform.message.channel.appSecret')" required>
              <el-input
                v-model="form.secret"
                type="password"
                show-password
                :placeholder="t('platform.message.channel.appSecretPlaceholder')"
              />
            </el-form-item>
            <el-form-item>
              <template #label>
                <span class="inline-flex items-center gap-1">
                  {{ t('platform.message.channel.portalBaseUrl') }}
                  <el-tooltip :content="t('platform.message.channel.portalBaseUrlTip')" placement="top">
                    <el-icon class="cursor-help text-slate-400"><QuestionFilled /></el-icon>
                  </el-tooltip>
                </span>
              </template>
              <el-input v-model="form.portalBaseUrl" placeholder="https://portal.example.com" />
            </el-form-item>
          </template>
          <template v-else-if="form.channelType !== 'smtp'">
            <el-form-item required>
              <template #label>
                <span class="inline-flex items-center gap-1">
                  {{ t('platform.message.channel.webhookUrl') }}
                  <el-tooltip :content="webhookTip" placement="top" :popper-style="{ maxWidth: '340px' }">
                    <el-icon class="cursor-help text-slate-400"><QuestionFilled /></el-icon>
                  </el-tooltip>
                </span>
              </template>
              <el-input v-model="form.webhookUrl" placeholder="https://..." />
            </el-form-item>
            <el-form-item v-if="form.channelType === 'dingtalk' || form.channelType === 'feishu'" :label="t('platform.message.channel.secret')">
              <el-input
                v-model="form.secret"
                type="password"
                show-password
                :placeholder="t('platform.message.channel.secretPlaceholder')"
              />
            </el-form-item>
            <el-form-item>
              <template #label>
                <span class="inline-flex items-center gap-1">
                  {{ t('platform.message.channel.portalBaseUrl') }}
                  <el-tooltip :content="t('platform.message.channel.portalBaseUrlTip')" placement="top">
                    <el-icon class="cursor-help text-slate-400"><QuestionFilled /></el-icon>
                  </el-tooltip>
                </span>
              </template>
              <el-input v-model="form.portalBaseUrl" placeholder="https://portal.example.com" />
            </el-form-item>
          </template>

          <template v-else>
            <el-form-item :label="t('platform.message.channel.smtpHost')" required>
              <el-input v-model="form.smtpHost" placeholder="smtp.example.com" />
            </el-form-item>
            <el-form-item :label="t('platform.message.channel.smtpPort')">
              <el-input-number v-model="form.smtpPort" :min="1" :max="65535" />
            </el-form-item>
            <el-form-item :label="t('platform.message.channel.smtpUser')">
              <el-input v-model="form.smtpUser" />
            </el-form-item>
            <el-form-item :label="t('platform.message.channel.smtpPass')">
              <el-input
                v-model="form.smtpPass"
                type="password"
                show-password
                :placeholder="t('platform.message.channel.smtpPassPlaceholder')"
              />
            </el-form-item>
            <el-form-item :label="t('platform.message.channel.smtpFrom')">
              <el-input v-model="form.smtpFrom" />
            </el-form-item>
          </template>

          <el-form-item :label="t('common.status')">
            <el-radio-group v-model="form.status">
              <el-radio :value="1">{{ t('platform.message.channel.enabled') }}</el-radio>
              <el-radio :value="0">{{ t('platform.message.channel.disabled') }}</el-radio>
            </el-radio-group>
          </el-form-item>
          <el-form-item :label="t('platform.message.channel.remark')">
            <el-input v-model="form.remark" type="textarea" :rows="2" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="dialogVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
    </div>
  </div>
</template>
