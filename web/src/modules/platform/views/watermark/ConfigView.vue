<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { QuestionFilled, Refresh } from '@element-plus/icons-vue'
import { useAuthStore } from '@/kernel/stores/auth'
import {
  emitWatermarkUpdated,
  getWatermarkConfig,
  saveWatermarkConfig,
  type SaveWatermarkConfigReq,
  type WatermarkScope,
} from '@/modules/platform/api'
import { renderWatermarkLines } from '../../utils/watermark'

const { t } = useI18n()
const auth = useAuthStore()

const loading = ref(false)
const saving = ref(false)
const excludePathsText = ref('')
const includePathsText = ref('')

const form = reactive<SaveWatermarkConfigReq>({
  enabled: false,
  contentTpl: '{nickname} {username}\n{date}',
  fontSize: 14,
  fontColor: 'rgba(100, 116, 139, 0.14)',
  rotate: -22,
  gapX: 140,
  gapY: 110,
  zIndex: 3500,
  scope: 'all',
  excludePaths: [],
  includePaths: [],
  remark: '',
})

const TEMPLATE_VARS = [
  { token: '{nickname}', labelKey: 'platform.watermark.varNickname' },
  { token: '{username}', labelKey: 'platform.watermark.varUsername' },
  { token: '{phone}', labelKey: 'platform.watermark.varPhone' },
  { token: '{email}', labelKey: 'platform.watermark.varEmail' },
  { token: '{date}', labelKey: 'platform.watermark.varDate' },
  { token: '{datetime}', labelKey: 'platform.watermark.varDatetime' },
]

const PREDEFINE_COLORS = [
  'rgba(100, 116, 139, 0.14)',
  'rgba(15, 23, 42, 0.10)',
  'rgba(37, 99, 235, 0.12)',
  'rgba(220, 38, 38, 0.12)',
  'rgba(100, 116, 139, 0.22)',
]

const previewLines = computed(() => renderWatermarkLines(form.contentTpl, auth.user))

const previewFont = computed(() => ({
  color: form.fontColor || 'rgba(100, 116, 139, 0.14)',
  fontSize: form.fontSize || 14,
}))

const previewGap = computed<[number, number]>(() => [form.gapX || 140, form.gapY || 110])

function parsePathLines(raw: string): string[] {
  return raw
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean)
}

function insertToken(token: string) {
  form.contentTpl = form.contentTpl ? `${form.contentTpl} ${token}` : token
}

function resetDefaults() {
  form.contentTpl = '{nickname} {username}\n{date}'
  form.fontSize = 14
  form.fontColor = 'rgba(100, 116, 139, 0.14)'
  form.rotate = -22
  form.gapX = 140
  form.gapY = 110
  form.zIndex = 3500
  form.scope = 'all'
  excludePathsText.value = ''
  includePathsText.value = ''
}

async function load() {
  loading.value = true
  try {
    const data = await getWatermarkConfig()
    form.enabled = Boolean(data.enabled)
    form.contentTpl = data.contentTpl || '{nickname} {username}\n{date}'
    form.fontSize = data.fontSize || 14
    form.fontColor = data.fontColor || 'rgba(100, 116, 139, 0.14)'
    form.rotate = data.rotate ?? -22
    form.gapX = data.gapX || 140
    form.gapY = data.gapY || 110
    form.zIndex = data.zIndex || 3500
    form.scope = (data.scope || 'all') as WatermarkScope
    form.excludePaths = data.excludePaths || []
    form.includePaths = data.includePaths || []
    form.remark = data.remark || ''
    excludePathsText.value = form.excludePaths.join('\n')
    includePathsText.value = form.includePaths.join('\n')
  } finally {
    loading.value = false
  }
}

async function handleSave() {
  if (form.enabled && !form.contentTpl.trim()) {
    ElMessage.warning(t('platform.watermark.contentRequired'))
    return
  }
  saving.value = true
  try {
    const payload: SaveWatermarkConfigReq = {
      ...form,
      excludePaths: parsePathLines(excludePathsText.value),
      includePaths: parsePathLines(includePathsText.value),
    }
    const saved = await saveWatermarkConfig(payload)
    emitWatermarkUpdated({
      enabled: saved.enabled,
      contentTpl: saved.contentTpl,
      fontSize: saved.fontSize,
      fontColor: saved.fontColor,
      rotate: saved.rotate,
      gapX: saved.gapX,
      gapY: saved.gapY,
      zIndex: saved.zIndex,
      scope: saved.scope,
      excludePaths: saved.excludePaths || [],
      includePaths: saved.includePaths || [],
    })
    ElMessage.success(t('platform.watermark.saveSuccess'))
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<template>
  <div v-loading="loading" class="grid grid-cols-1 lg:grid-cols-12 gap-4">
    <!-- 左侧配置卡片 -->
    <el-card shadow="never" class="lg:col-span-7">
      <template #header>
        <div class="flex items-center justify-between">
          <span class="font-medium text-slate-800">{{ t('platform.watermark.configTitle') }}</span>
          <el-button text size="small" :icon="Refresh" @click="load">
            {{ t('common.refresh') }}
          </el-button>
        </div>
      </template>

      <el-form :model="form" label-width="128px" class="max-w-2xl">
        <el-form-item>
          <template #label>
            <span class="inline-flex items-center gap-1">
              <span>{{ t('platform.watermark.enabled') }}</span>
              <el-tooltip :content="t('platform.watermark.enabledHint')" placement="top">
                <el-icon class="cursor-help text-slate-400" :size="14"><QuestionFilled /></el-icon>
              </el-tooltip>
            </span>
          </template>
          <el-switch v-model="form.enabled" />
        </el-form-item>

        <el-form-item required>
          <template #label>
            <span class="inline-flex items-center gap-1">
              <span>{{ t('platform.watermark.contentTpl') }}</span>
              <el-tooltip :content="t('platform.watermark.contentTplHint')" placement="top">
                <el-icon class="cursor-help text-slate-400" :size="14"><QuestionFilled /></el-icon>
              </el-tooltip>
            </span>
          </template>
          <div class="w-full space-y-2">
            <el-input
              v-model="form.contentTpl"
              type="textarea"
              :rows="3"
              maxlength="500"
              show-word-limit
              :placeholder="t('platform.watermark.contentTplPlaceholder')"
            />
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="text-xs text-slate-500">{{ t('platform.watermark.insertVar') }}</span>
              <el-tag
                v-for="item in TEMPLATE_VARS"
                :key="item.token"
                size="small"
                type="info"
                class="cursor-pointer select-none"
                @click="insertToken(item.token)"
              >
                {{ t(item.labelKey) }} {{ item.token }}
              </el-tag>
            </div>
          </div>
        </el-form-item>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-x-4">
          <el-form-item :label="t('platform.watermark.fontSize')">
            <el-input-number v-model="form.fontSize" :min="10" :max="40" class="w-full!" />
          </el-form-item>

          <el-form-item :label="t('platform.watermark.fontColor')">
            <div class="flex items-center gap-2 w-full">
              <el-color-picker v-model="form.fontColor" show-alpha :predefine="PREDEFINE_COLORS" />
              <el-input v-model="form.fontColor" size="small" />
            </div>
          </el-form-item>

          <el-form-item :label="t('platform.watermark.rotate')">
            <el-input-number v-model="form.rotate" :min="-90" :max="90" class="w-full!" />
          </el-form-item>

          <el-form-item>
            <template #label>
              <span class="inline-flex items-center gap-1">
                <span>{{ t('platform.watermark.zIndex') }}</span>
                <el-tooltip :content="t('platform.watermark.zIndexHint')" placement="top">
                  <el-icon class="cursor-help text-slate-400" :size="14"><QuestionFilled /></el-icon>
                </el-tooltip>
              </span>
            </template>
            <el-input-number v-model="form.zIndex" :min="1" :max="9999" :step="100" class="w-full!" />
          </el-form-item>

          <el-form-item :label="t('platform.watermark.gapX')">
            <el-input-number v-model="form.gapX" :min="40" :max="400" :step="10" class="w-full!" />
          </el-form-item>

          <el-form-item :label="t('platform.watermark.gapY')">
            <el-input-number v-model="form.gapY" :min="40" :max="400" :step="10" class="w-full!" />
          </el-form-item>
        </div>

        <el-form-item>
          <template #label>
            <span class="inline-flex items-center gap-1">
              <span>{{ t('platform.watermark.scope') }}</span>
              <el-tooltip :content="t('platform.watermark.scopeHint')" placement="top">
                <el-icon class="cursor-help text-slate-400" :size="14"><QuestionFilled /></el-icon>
              </el-tooltip>
            </span>
          </template>
          <el-radio-group v-model="form.scope">
            <el-radio-button value="all">{{ t('platform.watermark.scopeAll') }}</el-radio-button>
            <el-radio-button value="exclude">{{ t('platform.watermark.scopeExclude') }}</el-radio-button>
            <el-radio-button value="include">{{ t('platform.watermark.scopeInclude') }}</el-radio-button>
          </el-radio-group>
        </el-form-item>

        <el-form-item v-if="form.scope === 'exclude'" :label="t('platform.watermark.excludePaths')">
          <el-input
            v-model="excludePathsText"
            type="textarea"
            :rows="3"
            :placeholder="t('platform.watermark.pathsPlaceholder')"
          />
        </el-form-item>

        <el-form-item v-if="form.scope === 'include'" :label="t('platform.watermark.includePaths')">
          <el-input
            v-model="includePathsText"
            type="textarea"
            :rows="3"
            :placeholder="t('platform.watermark.pathsPlaceholder')"
          />
        </el-form-item>

        <el-form-item :label="t('platform.watermark.remark')">
          <el-input v-model="form.remark" maxlength="500" :placeholder="t('platform.watermark.remarkPlaceholder')" />
        </el-form-item>

        <el-form-item>
          <el-button
            v-perm="'watermark:config:edit'"
            type="primary"
            :loading="saving"
            @click="handleSave"
          >
            {{ t('common.save') }}
          </el-button>
          <el-button v-perm="'watermark:config:edit'" @click="resetDefaults">
            {{ t('platform.watermark.resetDefault') }}
          </el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <!-- 右侧实时预览卡片 -->
    <el-card shadow="never" class="lg:col-span-5 flex flex-col">
      <template #header>
        <div class="flex items-center justify-between">
          <span class="font-medium text-slate-800">{{ t('platform.watermark.previewTitle') }}</span>
          <el-tag :type="form.enabled ? 'success' : 'info'" size="small">
            {{ form.enabled ? t('platform.watermark.statusOn') : t('platform.watermark.statusOff') }}
          </el-tag>
        </div>
      </template>

      <div class="border border-slate-200 rounded-md overflow-hidden bg-white min-h-[380px]">
        <el-watermark
          :content="previewLines.length ? previewLines : ['Watermark']"
          :font="previewFont"
          :rotate="form.rotate"
          :gap="previewGap"
          class="min-h-[380px]"
        >
          <div class="p-5 space-y-4">
            <div class="text-sm font-medium text-slate-700">{{ t('platform.watermark.previewSampleTitle') }}</div>
            <div class="grid grid-cols-2 gap-3 text-xs text-slate-600">
              <div class="p-3 rounded bg-slate-50 border border-slate-100">
                <div class="text-slate-400">{{ t('platform.watermark.previewSampleDoc') }}</div>
                <div class="mt-1 font-mono font-medium text-slate-800">PO-20261227-0001</div>
              </div>
              <div class="p-3 rounded bg-slate-50 border border-slate-100">
                <div class="text-slate-400">{{ t('platform.watermark.previewSampleAmount') }}</div>
                <div class="mt-1 font-mono font-medium text-slate-800">¥ 128,600.00</div>
              </div>
            </div>
            <p class="text-xs leading-6 text-slate-500">
              {{ t('platform.watermark.previewHint') }}
            </p>
          </div>
        </el-watermark>
      </div>
    </el-card>
  </div>
</template>
