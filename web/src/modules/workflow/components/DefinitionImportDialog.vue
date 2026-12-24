<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { UploadFilled } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import {
  importDefinition,
  type BizObjectOption,
  type DefinitionExportPayload,
} from '@/modules/workflow/api'

const props = defineProps<{
  modelValue: boolean
  bizObjects: BizObjectOption[]
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'imported'): void
}>()

const { t } = useI18n()
const rawText = ref('')
const parseError = ref('')
const submitting = ref(false)
const parsed = ref<DefinitionExportPayload | null>(null)

const overrideForm = reactive({
  code: '',
  name: '',
  bizType: '',
})

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const nodeCount = computed(() => {
  const d = parsed.value?.definition
  if (!d) return 0
  if (d.graph?.nodes?.length) return d.graph.nodes.length
  return d.nodes?.length || 0
})

const fieldCount = computed(() => parsed.value?.definition?.formSchema?.length || 0)

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      rawText.value = ''
      parseError.value = ''
      parsed.value = null
      overrideForm.code = ''
      overrideForm.name = ''
      overrideForm.bizType = ''
    }
  },
)

function parseJson() {
  parseError.value = ''
  parsed.value = null
  const text = rawText.value.trim()
  if (!text) return
  let obj: any
  try {
    obj = JSON.parse(text)
  } catch {
    parseError.value = t('workflow.impexp.invalidJson')
    return
  }
  if (obj?.schemaVersion !== 1 || obj?.kind !== 'workflow.definition' || !obj?.definition || typeof obj.definition !== 'object' || Array.isArray(obj.definition)) {
    parseError.value = t('workflow.impexp.invalidFormat')
    return
  }
  parsed.value = obj as DefinitionExportPayload
  overrideForm.code = obj.definition.code || ''
  overrideForm.name = obj.definition.name || ''
  overrideForm.bizType = obj.definition.bizType || ''
}

function handleFileChange(file: any) {
  const raw: File | undefined = file?.raw
  if (!raw) return
  if (raw.size > 2 * 1024 * 1024) {
    parseError.value = t('workflow.impexp.invalidFormat')
    return
  }
  const reader = new FileReader()
  reader.onload = () => {
    rawText.value = String(reader.result || '')
    parseJson()
  }
  reader.readAsText(raw)
}

async function submit() {
  if (!parsed.value) {
    parseJson()
  }
  if (!parsed.value) return
  if (!overrideForm.code.trim() || !overrideForm.name.trim()) {
    ElMessage.warning(t('workflow.def.codeNameRequired'))
    return
  }
  submitting.value = true
  try {
    const payload: DefinitionExportPayload = {
      schemaVersion: 1,
      kind: 'workflow.definition',
      definition: {
        ...parsed.value.definition,
        code: overrideForm.code.trim(),
        name: overrideForm.name.trim(),
        bizType: overrideForm.bizType.trim(),
      },
    }
    await importDefinition(payload)
    ElMessage.success(t('workflow.impexp.importSuccess'))
    visible.value = false
    emit('imported')
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <el-dialog v-model="visible" :title="t('workflow.impexp.importTitle')" width="600px" destroy-on-close>
    <div class="space-y-3">
      <div class="flex items-center gap-3">
        <el-upload
          :auto-upload="false"
          :show-file-list="false"
          accept=".json,application/json"
          :on-change="handleFileChange"
        >
          <el-button :icon="UploadFilled">{{ t('workflow.impexp.selectFile') }}</el-button>
        </el-upload>
        <el-button type="primary" plain @click="parseJson">{{ t('workflow.impexp.parseBtn') }}</el-button>
      </div>

      <el-input
        v-model="rawText"
        type="textarea"
        :rows="6"
        :placeholder="t('workflow.impexp.pasteHint')"
      />

      <el-alert v-if="parseError" type="error" :title="parseError" show-icon :closable="false" />

      <div v-if="parsed" class="border rounded-md p-3 bg-slate-50 space-y-3">
        <div class="flex items-center gap-4 text-xs text-slate-600">
          <span>{{ t('workflow.impexp.nodeCount') }}：<strong>{{ nodeCount }}</strong></span>
          <span>{{ t('workflow.impexp.fieldCount') }}：<strong>{{ fieldCount }}</strong></span>
        </div>
        <el-form label-width="110px" size="small">
          <el-form-item :label="t('workflow.def.code')" required>
            <el-input v-model="overrideForm.code" />
          </el-form-item>
          <el-form-item :label="t('workflow.def.name')" required>
            <el-input v-model="overrideForm.name" />
          </el-form-item>
          <el-form-item :label="t('workflow.biz.label')">
            <el-select v-model="overrideForm.bizType" clearable filterable :placeholder="t('workflow.biz.general')" class="w-full">
              <el-option :label="t('workflow.biz.general')" value="" />
              <el-option
                v-for="b in bizObjects"
                :key="b.code"
                :label="`${b.name} (${b.code})`"
                :value="b.code"
              />
            </el-select>
          </el-form-item>
        </el-form>
      </div>
    </div>

    <template #footer>
      <el-button @click="visible = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :disabled="!parsed" :loading="submitting" @click="submit">
        {{ t('workflow.impexp.submitImport') }}
      </el-button>
    </template>
  </el-dialog>
</template>
