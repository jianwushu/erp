<script setup lang="ts">
import { ref, watch } from 'vue'
import { Cpu, Promotion, User, VideoPlay, Warning } from '@element-plus/icons-vue'
import {
  simulateDefinition,
  type DeptOption,
  type FlowNode,
  type FormField,
  type SimulateResult,
  type UserOption,
} from '@/modules/workflow/api'
import WorkflowDocument from '@/modules/workflow/components/doc/WorkflowDocument.vue'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    defId: string
    defCode?: string
    bizType?: string
    flow: FlowNode | null
    formSchema: FormField[]
    useDraft?: boolean
    users?: UserOption[]
    depts?: DeptOption[]
  }>(),
  {
    defCode: '',
    bizType: '',
    useDraft: true,
    users: () => [],
    depts: () => [],
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
}>()

const initiatorId = ref('')
const testFormData = ref<Record<string, any>>({})
const running = ref(false)
const result = ref<SimulateResult | null>(null)

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    result.value = null
    const init: Record<string, any> = {}
    for (const f of props.formSchema || []) {
      if (f.defaultValue !== undefined) init[f.key] = f.defaultValue
      else if (f.type === 'subtable') init[f.key] = []
      else if (f.type === 'attachment') init[f.key] = []
    }
    testFormData.value = init
  },
)

async function runSimulate() {
  if (!props.defId) return
  running.value = true
  try {
    result.value = await simulateDefinition(props.defId, {
      initiatorId: initiatorId.value || undefined,
      formData: testFormData.value,
      flow: props.flow,
      formSchema: props.formSchema,
      useDraft: props.useDraft,
    })
  } finally {
    running.value = false
  }
}

function stepBadgeClass(type: string): string {
  if (type === 'start') return 'bg-blue-600 text-white'
  if (type === 'cc') return 'bg-sky-500 text-white'
  if (type === 'service') return 'bg-emerald-500 text-white'
  return 'bg-amber-500 text-white'
}
</script>

<template>
  <el-dialog
    :model-value="modelValue"
    :title="`流程模拟试跑（${useDraft ? '当前草稿' : '线上生效版'}，不产生真实单据）`"
    width="960px"
    top="6vh"
    destroy-on-close
    @update:model-value="(v: boolean) => emit('update:modelValue', v)"
  >
    <div class="grid max-h-[70vh] grid-cols-1 gap-5 overflow-hidden lg:grid-cols-12">
      <!-- 左侧：模拟发起人与测试表单输入 -->
      <div class="space-y-3 overflow-y-auto pr-1 lg:col-span-7">
        <div class="rounded-xl border border-slate-200 bg-slate-50/70 p-3">
          <label class="mb-1.5 block text-xs font-semibold text-slate-600">模拟发起人（留空则使用当前登录人）</label>
          <el-select v-model="initiatorId" clearable filterable placeholder="默认当前登录用户" class="w-full" size="small">
            <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
          </el-select>
        </div>

        <WorkflowDocument
          v-if="formSchema.length > 0"
          v-model="testFormData"
          :fields="formSchema"
          mode="create"
          :def-code="defCode"
          :biz-type="bizType"
          :users="users"
          :depts="depts"
        />
        <el-empty v-else description="当前流程无表单字段，可直接点击下方「开始试跑」" :image-size="60" />
      </div>

      <!-- 右侧：试跑路径与解析审批人结果 -->
      <div class="flex flex-col overflow-hidden rounded-xl border border-slate-200 bg-slate-50/60 lg:col-span-5">
        <div class="flex items-center justify-between border-b border-slate-200 bg-white px-4 py-3">
          <span class="text-sm font-semibold text-slate-800">模拟流转路径</span>
          <el-button size="small" type="primary" :icon="VideoPlay" :loading="running" @click="runSimulate">
            开始试跑
          </el-button>
        </div>

        <div class="flex-1 overflow-y-auto p-4">
          <div v-if="!result" class="py-12 text-center text-xs text-slate-400">
            填写左侧测试表单数据后点击「开始试跑」，将实时推演条件分支命中结果并解析各节点真实审批人。
          </div>

          <div v-else class="relative space-y-4 pl-7 before:absolute before:top-3 before:bottom-3 before:left-3 before:w-0.5 before:bg-slate-200">
            <div v-for="(st, idx) in result.steps" :key="st.nodeId + '_' + idx" class="relative">
              <span
                class="absolute top-0.5 -left-7 flex h-6 w-6 items-center justify-center rounded-full shadow-xs"
                :class="stepBadgeClass(st.nodeType)"
              >
                <el-icon :size="12">
                  <VideoPlay v-if="st.nodeType === 'start'" />
                  <Promotion v-else-if="st.nodeType === 'cc'" />
                  <Cpu v-else-if="st.nodeType === 'service'" />
                  <User v-else />
                </el-icon>
              </span>

              <div class="rounded-lg border border-slate-200 bg-white p-3 shadow-2xs">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="text-xs font-semibold text-slate-800">{{ st.nodeName }}</span>
                  <el-tag v-if="st.branchName" size="small" type="info" effect="plain">{{ st.branchName }}</el-tag>
                  <el-tag v-if="st.presetKey" size="small" effect="plain">业务:{{ st.presetKey }}</el-tag>
                  <el-tag v-if="st.parallelGroup" size="small" type="warning" effect="plain">并行</el-tag>
                </div>

                <div v-if="st.assignees?.length" class="mt-2 flex flex-wrap gap-1">
                  <el-tag v-for="name in st.assignees" :key="name" size="small" type="primary" effect="light">
                    {{ name }}
                  </el-tag>
                </div>

                <div v-if="st.warning" class="mt-2 flex items-center gap-1 text-[11px] text-amber-600">
                  <el-icon><Warning /></el-icon>
                  <span>{{ st.warning }}</span>
                </div>
              </div>
            </div>

            <div class="relative">
              <span class="absolute top-1 -left-[25px] h-3.5 w-3.5 rounded-full bg-emerald-500 ring-4 ring-emerald-100" />
              <div class="text-xs font-semibold text-emerald-700">流程结束（审批通过）</div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </el-dialog>
</template>
