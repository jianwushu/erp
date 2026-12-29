<script setup lang="ts">
import { ref, watch } from 'vue'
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
  ElMessage.success('已复制 AI 规范与当前系统已注册能力清单，可直接发给 AI 生成 JSON')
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
    ElMessage.error(`JSON 语法错误：${e.message}`)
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
    ElMessage.success(props.targetId ? '已导入覆盖当前流程草稿' : '已导入创建新流程（默认停用）')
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
    :title="targetId ? 'AI 辅助 / JSON 导入（覆盖当前草稿）' : 'AI 辅助 / JSON 导入新建流程'"
    width="760px"
    destroy-on-close
    @update:model-value="(v: boolean) => emit('update:modelValue', v)"
  >
    <div class="space-y-3">
      <!-- 顶部 AI 规范提示栏 -->
      <div class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-blue-100 bg-blue-50/70 px-4 py-3">
        <div class="text-xs text-slate-600">
          <div class="font-semibold text-blue-800">AI 辅助生成流程与动态表单</div>
          <div class="mt-0.5">复制含当前系统已注册业务节点、审批人解析器、预加载数据源的规范提示词发给 AI，再粘贴生成的 JSON 一键校验导入。</div>
        </div>
        <div class="flex items-center gap-2">
          <el-button size="small" type="primary" :icon="CopyDocument" :loading="specLoading" @click="copySpec">
            复制 AI 规范文档
          </el-button>
          <el-dropdown @command="(cmd: string) => loadExample(cmd)">
            <el-button size="small" :icon="DocumentCopy">载入标准范例</el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="oa_leave_request">OA 请假申请（含预加载年假+附件）</el-dropdown-item>
                <el-dropdown-item command="purchase_requisition">采购申请单（含表头+明细行汇总）</el-dropdown-item>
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
        placeholder='请粘贴 schemaVersion: 2 的流程与表单 JSON...'
        class="font-mono text-xs"
      />

      <!-- 校验预览结果 -->
      <div v-if="previewResult" class="rounded-xl border p-3 text-xs" :class="previewResult.valid ? 'border-emerald-200 bg-emerald-50/60' : 'border-red-200 bg-red-50/60'">
        <div class="flex items-center justify-between font-semibold" :class="previewResult.valid ? 'text-emerald-700' : 'text-red-700'">
          <span>
            {{ previewResult.valid ? '校验通过，可安全导入' : '校验未通过，请修正以下问题' }}
          </span>
          <span>
            流程：{{ previewResult.pkg.name }} ({{ previewResult.pkg.code }}) · 表单 {{ previewResult.pkg.formSchema?.length || 0 }} 字段
          </span>
        </div>
        <ul v-if="previewResult.issues.length" class="mt-2 list-disc space-y-1 pl-4">
          <li
            v-for="(it, i) in previewResult.issues"
            :key="i"
            :class="it.level === 'error' ? 'text-red-600' : 'text-amber-700'"
          >
            [{{ it.level === 'error' ? '错误' : '提示' }}] {{ it.message }}
          </li>
        </ul>
      </div>
    </div>

    <template #footer>
      <el-button @click="emit('update:modelValue', false)">取消</el-button>
      <el-button :icon="MagicStick" :loading="previewing" @click="handlePreview">校验并预览</el-button>
      <el-button type="primary" :icon="Check" :loading="importing" :disabled="!jsonText.trim()" @click="handleImport">
        确认导入
      </el-button>
    </template>
  </el-dialog>
</template>
