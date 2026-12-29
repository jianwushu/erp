<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Check, CopyDocument, DocumentCopy, MagicStick } from '@element-plus/icons-vue'
import {
  getAISpec,
  importDefinition,
  previewImport,
  type AISpecResponse,
  type DefinitionPackage,
  type ValidationIssue,
  type WfDefinition,
} from '@/modules/workflow/api'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    targetId?: string
    bizType?: string
  }>(),
  {
    targetId: '',
    bizType: '',
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'imported', def: WfDefinition): void
}>()

const { t } = useI18n()

const jsonText = ref('')
const spec = ref<AISpecResponse | null>(null)
const specLoading = ref(false)
const previewing = ref(false)
const importing = ref(false)
const previewResult = ref<{ valid: boolean; issues: ValidationIssue[]; pkg: DefinitionPackage } | null>(null)

watch(
  () => props.modelValue,
  async (open) => {
    if (!open) return
    previewResult.value = null
    if (!spec.value) {
      specLoading.value = true
      try {
        spec.value = await getAISpec(props.bizType)
      } finally {
        specLoading.value = false
      }
    }
  },
)

async function copySpec() {
  if (!spec.value?.markdown) return
  await navigator.clipboard.writeText(spec.value.markdown)
  ElMessage.success(t('workflow.aiImport.specCopied'))
}

function loadExample(key: string) {
  const ex = spec.value?.examples?.[key]
  if (!ex) return
  jsonText.value = JSON.stringify(ex, null, 2)
  previewResult.value = null
}

async function handlePreview() {
  let parsed: DefinitionPackage
  try {
    parsed = JSON.parse(jsonText.value)
  } catch (e: any) {
    ElMessage.error(t('workflow.aiImport.jsonError', { msg: e.message }))
    return
  }
  previewing.value = true
  try {
    const res = await previewImport(parsed)
    previewResult.value = { valid: res.valid, issues: res.issues || [], pkg: res.package }
  } finally {
    previewing.value = false
  }
}

async function handleImport() {
  if (!previewResult.value?.valid) {
    await handlePreview()
    if (!previewResult.value?.valid) return
  }
  importing.value = true
  try {
    const res = await importDefinition(previewResult.value.pkg, props.targetId || undefined)
    ElMessage.success(props.targetId ? t('workflow.aiImport.importedOverwrite') : t('workflow.aiImport.importedCreate'))
    emit('imported', res.definition)
    emit('update:modelValue', false)
  } finally {
    importing.value = false
  }
}
</script>

<template>
  <el-dialog
    :model-value="modelValue"
    :title="targetId ? t('workflow.aiImport.titleOverwrite') : t('workflow.aiImport.titleCreate')"
    width="760px"
    destroy-on-close
    @update:model-value="(v: boolean) => emit('update:modelValue', v)"
  >
    <div class="space-y-3">
      <!-- 顶部 AI 规范提示栏 -->
      <div class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-blue-100 bg-blue-50/70 px-4 py-3">
        <div class="text-xs text-slate-600">
          <div class="font-semibold text-blue-800">{{ t('workflow.aiImport.bannerTitle') }}</div>
          <div class="mt-0.5">{{ t('workflow.aiImport.bannerDesc') }}</div>
        </div>
        <div class="flex items-center gap-2">
          <el-button size="small" type="primary" :icon="CopyDocument" :loading="specLoading" @click="copySpec">
            {{ t('workflow.aiImport.copySpecBtn') }}
          </el-button>
          <el-dropdown @command="(cmd: string) => loadExample(cmd)">
            <el-button size="small" :icon="DocumentCopy">{{ t('workflow.aiImport.loadExampleBtn') }}</el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="oa_leave_request">{{ t('workflow.aiImport.exampleLeave') }}</el-dropdown-item>
                <el-dropdown-item command="purchase_requisition">{{ t('workflow.aiImport.examplePur') }}</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </div>

      <!-- JSON 输入框 -->
      <el-input
        v-model="jsonText"
        type="textarea"
        :rows="13"
        :placeholder="t('workflow.aiImport.jsonPlaceholder')"
        class="font-mono text-xs"
      />

      <!-- 校验预览结果 -->
      <div v-if="previewResult" class="rounded-xl border p-3 text-xs" :class="previewResult.valid ? 'border-emerald-200 bg-emerald-50/60' : 'border-red-200 bg-red-50/60'">
        <div class="flex items-center justify-between font-semibold" :class="previewResult.valid ? 'text-emerald-700' : 'text-red-700'">
          <span>
            {{ previewResult.valid ? t('workflow.aiImport.validPass') : t('workflow.aiImport.validFail') }}
          </span>
          <span>
            {{ t('workflow.aiImport.summary', { name: previewResult.pkg.name, code: previewResult.pkg.code, count: previewResult.pkg.formSchema?.length || 0 }) }}
          </span>
        </div>
        <ul v-if="previewResult.issues.length" class="mt-2 list-disc space-y-1 pl-4">
          <li
            v-for="(it, i) in previewResult.issues"
            :key="i"
            :class="it.level === 'error' ? 'text-red-600' : 'text-amber-700'"
          >
            [{{ it.level === 'error' ? t('workflow.aiImport.levelError') : t('workflow.aiImport.levelWarn') }}] {{ it.message }}
          </li>
        </ul>
      </div>
    </div>

    <template #footer>
      <el-button @click="emit('update:modelValue', false)">{{ t('workflow.common.cancel') }}</el-button>
      <el-button :icon="MagicStick" :loading="previewing" @click="handlePreview">{{ t('workflow.aiImport.previewBtn') }}</el-button>
      <el-button type="primary" :icon="Check" :loading="importing" :disabled="!jsonText.trim()" @click="handleImport">
        {{ t('workflow.aiImport.confirmImport') }}
      </el-button>
    </template>
  </el-dialog>
</template>
