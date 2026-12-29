<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Plus, Refresh } from '@element-plus/icons-vue'
import DictTag from '@/kernel/components/DictTag.vue'
import {
  deleteSceneRoute,
  listChannels,
  listScenes,
  upsertSceneRoute,
  type ChannelConfig,
  type RouteTarget,
  type SceneView,
} from '@/modules/platform/api'

const { t } = useI18n()

const loading = ref(false)
const scenes = ref<SceneView[]>([])
const channels = ref<ChannelConfig[]>([])

const channelMap = computed(() => {
  const m = new Map<string, ChannelConfig>()
  for (const ch of channels.value) {
    m.set(ch.id, ch)
  }
  return m
})

const enabledChannels = computed(() => channels.value.filter(c => c.status === 1))

function getChannel(channelId: string): ChannelConfig | undefined {
  return channels.value.find(c => c.id === channelId)
}

function isAppChannel(channelId: string): boolean {
  const ct = getChannel(channelId)?.channelType
  return ct === 'wecom_app' || ct === 'feishu_app'
}

function isBotChannel(channelId: string): boolean {
  const ct = getChannel(channelId)?.channelType
  return ct === 'wecom' || ct === 'feishu' || ct === 'dingtalk'
}

function isWeComApp(channelId: string): boolean {
  return getChannel(channelId)?.channelType === 'wecom_app'
}

async function load() {
  loading.value = true
  try {
    const [sceneList, chRes] = await Promise.all([
      listScenes(),
      listChannels({ page: 1, pageSize: 200 }),
    ])
    scenes.value = sceneList || []
    channels.value = chRes?.list || []
  } finally {
    loading.value = false
  }
}

interface EditableTarget {
  channelId: string
  deliverMode: 'per_user' | 'batch'
  batchAll: boolean
  mentionMode: 'none' | 'all' | 'recipients' | 'custom'
  mentionEmailsText: string
}

const dialogVisible = ref(false)
const saving = ref(false)
const activeScene = ref<SceneView | null>(null)

const form = reactive({
  enabled: true,
  inboxEnabled: true,
  msgFormat: 'auto' as 'auto' | 'text' | 'markdown',
  titleTpl: '',
  contentTpl: '',
  targets: [] as EditableTarget[],
  extraEmailsText: '',
  extraRolesText: '',
  remark: '',
})

function splitList(raw: string): string[] {
  return raw
    .split(/[\n,;，；]+/)
    .map(s => s.trim())
    .filter(Boolean)
}

function openConfig(row: SceneView) {
  activeScene.value = row
  const r = row.route
  form.enabled = r ? r.enabled : true
  form.inboxEnabled = r ? r.inboxEnabled : row.defaultInbox
  form.msgFormat = r?.msgFormat || 'auto'
  form.titleTpl = r?.titleTpl || ''
  form.contentTpl = r?.contentTpl || ''
  form.targets = (r?.targets || []).map((tg: RouteTarget) => ({
    channelId: tg.channelId,
    deliverMode: tg.deliverMode || 'per_user',
    batchAll: !!tg.batchAll,
    mentionMode: tg.mentionMode || 'none',
    mentionEmailsText: (tg.mentionEmails || []).join('\n'),
  }))
  form.extraEmailsText = (r?.extraEmails || []).join('\n')
  form.extraRolesText = (r?.extraRoleCodes || []).join(', ')
  form.remark = r?.remark || ''
  dialogVisible.value = true
}

function addTarget() {
  const used = new Set(form.targets.map(x => x.channelId))
  const firstAvail = enabledChannels.value.find(c => !used.has(c.id))
  form.targets.push({
    channelId: firstAvail?.id || '',
    deliverMode: activeScene.value?.isBroadcast ? 'batch' : 'per_user',
    batchAll: false,
    mentionMode: 'none',
    mentionEmailsText: '',
  })
}

function removeTarget(idx: number) {
  form.targets.splice(idx, 1)
}

async function submit() {
  if (!activeScene.value) return
  saving.value = true
  try {
    const targets: RouteTarget[] = form.targets
      .filter(x => !!x.channelId)
      .map(x => ({
        channelId: x.channelId,
        deliverMode: x.deliverMode,
        batchAll: x.deliverMode === 'batch' && x.batchAll,
        mentionMode: x.mentionMode,
        mentionEmails: x.mentionMode === 'custom' ? splitList(x.mentionEmailsText) : [],
      }))
    await upsertSceneRoute(activeScene.value.code, {
      enabled: form.enabled,
      inboxEnabled: form.inboxEnabled,
      msgFormat: form.msgFormat,
      titleTpl: form.titleTpl,
      contentTpl: form.contentTpl,
      targets,
      extraEmails: splitList(form.extraEmailsText),
      extraRoleCodes: splitList(form.extraRolesText),
      remark: form.remark,
    })
    ElMessage.success(t('platform.message.route.saved'))
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function onReset(row: SceneView) {
  try {
    await ElMessageBox.confirm(
      t('platform.message.route.resetConfirm', { name: row.name || row.code }),
      t('common.confirmTitle'),
      { type: 'warning' },
    )
  } catch {
    return
  }
  await deleteSceneRoute(row.code)
  ElMessage.success(t('platform.message.route.resetDone'))
  await load()
}

function sortInbox(a: SceneView, b: SceneView): number {
  const va = Number(Boolean(a.configured ? a.route?.inboxEnabled : a.defaultInbox))
  const vb = Number(Boolean(b.configured ? b.route?.inboxEnabled : b.defaultInbox))
  return va - vb
}

function sceneStatusRank(row: SceneView): number {
  if (!row.registered) return 0
  if (!row.configured) return 1
  return row.route?.enabled ? 3 : 2
}

function sortSceneStatus(a: SceneView, b: SceneView): number {
  return sceneStatusRank(a) - sceneStatusRank(b)
}

defineExpose({ load })
onMounted(load)
</script>

<template>
  <div class="flex flex-col gap-3 h-full">
    <div class="flex items-center justify-between">
      <div class="text-xs text-slate-500">
        {{ t('platform.message.route.targets') }}
      </div>
      <el-button :icon="Refresh" @click="load">{{ t('common.refresh') }}</el-button>
    </div>

    <el-table :data="scenes" v-loading="loading" border stripe class="flex-1">
      <el-table-column prop="name" :label="t('platform.message.route.scene')" min-width="220" sortable>
        <template #default="{ row }">
          <div class="font-medium">{{ row.name }}</div>
          <div class="text-xs text-slate-400 font-mono">{{ row.code }}</div>
          <div v-if="row.description" class="text-xs text-slate-500 mt-0.5">{{ row.description }}</div>
        </template>
      </el-table-column>
      <el-table-column prop="module" :label="t('platform.message.route.module')" width="110" sortable />
      <el-table-column prop="category" :label="t('platform.message.inbox.category')" width="110" sortable>
        <template #default="{ row }">
          <DictTag code="msg_category" :value="row.category" />
        </template>
      </el-table-column>
      <el-table-column prop="defaultInbox" :label="t('platform.message.route.inbox')" width="90" align="center" sortable :sort-method="sortInbox">
        <template #default="{ row }">
          <el-tag
            size="small"
            :type="(row.configured ? row.route?.inboxEnabled : row.defaultInbox) ? 'success' : 'info'"
          >
            {{ (row.configured ? row.route?.inboxEnabled : row.defaultInbox) ? t('platform.message.channel.enabled') : t('platform.message.channel.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('platform.message.route.channels')" min-width="240">
        <template #default="{ row }">
          <template v-if="row.configured && row.route?.targets?.length">
            <div class="flex flex-wrap gap-1">
              <el-tag v-for="tg in row.route.targets" :key="tg.channelId" size="small" type="primary">
                {{ channelMap.get(tg.channelId)?.name || tg.channelId }}
              </el-tag>
            </div>
          </template>
          <span v-else class="text-xs text-slate-400">
            {{ row.configured ? t('platform.message.route.noChannels') : t('platform.message.route.defaultFallback') }}
          </span>
        </template>
      </el-table-column>
      <el-table-column prop="registered" :label="t('platform.message.route.status')" width="110" align="center" sortable :sort-method="sortSceneStatus">
        <template #default="{ row }">
          <el-tag v-if="!row.registered" size="small" type="warning">{{ t('platform.message.route.unregistered') }}</el-tag>
          <el-tag v-else-if="!row.configured" size="small" type="info">{{ t('platform.message.route.defaultFallback') }}</el-tag>
          <el-tag v-else size="small" :type="row.route?.enabled ? 'success' : 'danger'">
            {{ row.route?.enabled ? t('platform.message.channel.enabled') : t('platform.message.channel.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="160" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-perm="'message:channel:manage'" link type="primary" @click="openConfig(row)">
              {{ t('platform.message.route.configure') }}
            </el-button>
            <el-button v-if="row.configured" v-perm="'message:channel:manage'" link type="danger" @click="onReset(row)">
              {{ t('platform.message.route.resetDefault') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <el-dialog
      v-model="dialogVisible"
      :title="`${t('platform.message.route.configure')} - ${activeScene?.name || activeScene?.code || ''}`"
      width="720px"
      append-to-body
      destroy-on-close
    >
      <el-form :model="form" label-width="130px">
        <div v-if="activeScene?.audienceHint" class="mb-3 px-3 py-2 rounded bg-slate-50 text-xs text-slate-600">
          <strong>{{ t('platform.message.route.audienceHint') }}：</strong>{{ activeScene.audienceHint }}
        </div>

        <div class="grid grid-cols-2 gap-2">
          <el-form-item :label="t('platform.message.route.enabled')">
            <el-switch v-model="form.enabled" />
          </el-form-item>
          <el-form-item :label="t('platform.message.route.inboxEnabled')">
            <el-switch v-model="form.inboxEnabled" />
          </el-form-item>
        </div>

        <el-form-item :label="t('platform.message.route.msgFormat')">
          <el-radio-group v-model="form.msgFormat">
            <el-radio value="auto">{{ t('platform.message.route.formatAuto') }}</el-radio>
            <el-radio value="markdown">{{ t('platform.message.route.formatMarkdown') }}</el-radio>
            <el-radio value="text">{{ t('platform.message.route.formatText') }}</el-radio>
          </el-radio-group>
        </el-form-item>

        <el-form-item :label="t('platform.message.route.channels')">
          <div class="w-full flex flex-col gap-2">
            <div
              v-for="(tg, idx) in form.targets"
              :key="idx"
              class="p-3 rounded border border-slate-200 flex flex-col gap-2"
            >
              <div class="flex items-center gap-2">
                <div class="flex-1 min-w-0">
                  <el-select
                    v-model="tg.channelId"
                    style="width: 100%"
                    :teleported="false"
                    :placeholder="t('platform.message.route.selectChannel')"
                  >
                    <el-option
                      v-for="ch in enabledChannels"
                      :key="ch.id"
                      :label="`${ch.name} (${ch.channelType})`"
                      :value="ch.id"
                    />
                  </el-select>
                </div>
                <el-button :icon="Delete" type="danger" plain @click="removeTarget(idx)" />
              </div>

              <div v-if="isAppChannel(tg.channelId)" class="flex flex-wrap items-center gap-3 text-xs">
                <el-radio-group v-model="tg.deliverMode" size="small">
                  <el-radio-button value="per_user">{{ t('platform.message.route.deliverPerUser') }}</el-radio-button>
                  <el-radio-button value="batch">{{ t('platform.message.route.deliverBatch') }}</el-radio-button>
                </el-radio-group>
                <el-checkbox v-if="tg.deliverMode === 'batch' && isWeComApp(tg.channelId)" v-model="tg.batchAll">
                  {{ t('platform.message.route.batchAll') }}
                </el-checkbox>
              </div>

              <div v-if="isBotChannel(tg.channelId)" class="flex flex-col gap-2">
                <el-radio-group v-model="tg.mentionMode" size="small">
                  <el-radio-button value="none">{{ t('platform.message.route.mentionNone') }}</el-radio-button>
                  <el-radio-button value="all">{{ t('platform.message.route.mentionAll') }}</el-radio-button>
                  <el-radio-button value="recipients">{{ t('platform.message.route.mentionRecipients') }}</el-radio-button>
                  <el-radio-button value="custom">{{ t('platform.message.route.mentionCustom') }}</el-radio-button>
                </el-radio-group>
                <el-input
                  v-if="tg.mentionMode === 'custom'"
                  v-model="tg.mentionEmailsText"
                  type="textarea"
                  :rows="2"
                  :placeholder="t('platform.message.route.mentionEmailsPlaceholder')"
                />
              </div>
            </div>

            <div>
              <el-button size="small" :icon="Plus" @click="addTarget">
                {{ t('platform.message.route.addTarget') }}
              </el-button>
            </div>
          </div>
        </el-form-item>

        <el-form-item :label="t('platform.message.route.extraEmails')">
          <el-input
            v-model="form.extraEmailsText"
            type="textarea"
            :rows="2"
            :placeholder="t('platform.message.route.extraEmailsPlaceholder')"
          />
        </el-form-item>

        <el-form-item :label="t('platform.message.route.extraRoles')">
          <el-input v-model="form.extraRolesText" :placeholder="t('platform.message.route.extraRolesPlaceholder')" />
        </el-form-item>

        <el-divider content-position="left">{{ t('platform.message.route.templateSection') }}</el-divider>

        <div v-if="activeScene?.varHints?.length" class="mb-2 ml-[130px] flex flex-wrap gap-1 text-xs">
          <span class="text-slate-400 mr-1">{{ t('platform.message.route.varHints') }}:</span>
          <el-tag v-for="v in activeScene.varHints" :key="v.key" size="small" type="info">
            {{ `\{\{.${v.key}\}\}` }} ({{ v.label }})
          </el-tag>
        </div>

        <el-form-item :label="t('platform.message.route.titleTpl')">
          <el-input v-model="form.titleTpl" placeholder="{{.title}}" />
        </el-form-item>
        <el-form-item :label="t('platform.message.route.contentTpl')">
          <el-input v-model="form.contentTpl" type="textarea" :rows="3" placeholder="{{.content}}" />
        </el-form-item>
        <el-form-item :label="t('platform.message.channel.remark')">
          <el-input v-model="form.remark" />
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="dialogVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>
