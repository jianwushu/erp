<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'
import {
  simulateDefinition,
  type DeptOption,
  type FormField,
  type SimulateResult,
  type SimulateStep,
  type WorkflowGraph,
} from '@/modules/workflow/api'
import { ensureGraphLayout } from '../utils/graph'
import FlowCanvas from './FlowCanvas.vue'

const props = defineProps<{
  modelValue: boolean
  graph: WorkflowGraph
  formSchema?: FormField[]
  deptOptions?: DeptOption[]
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
}>()

const { t } = useI18n()

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
})

const initiatorDeptId = ref('')
const jsonMode = ref(false)
const jsonText = ref('{}')
const kvRows = ref<Array<{ key: string; value: string }>>([])
const running = ref(false)
const result = ref<SimulateResult | null>(null)

const displayGraph = computed(() => ensureGraphLayout(props.graph))

function initInputs() {
  result.value = null
  const schema = props.formSchema || []
  if (schema.length > 0) {
    kvRows.value = schema.map((f) => ({
      key: f.key,
      value: f.type === 'number' ? '0' : '',
    }))
  } else {
    kvRows.value = [
      { key: 'totalAmountWithTax', value: '50000' },
      { key: 'lowMargin', value: 'false' },
      { key: 'belowFloorPrice', value: 'false' },
    ]
  }
  syncKvToJson()
}

function parseSmartValue(raw: string): any {
  const trimmed = raw.trim()
  if (trimmed === '') return ''
  if (trimmed === 'true') return true
  if (trimmed === 'false') return false
  if (/^-?\d+(\.\d+)?$/.test(trimmed)) return Number(trimmed)
  if ((trimmed.startsWith('[') && trimmed.endsWith(']')) || (trimmed.startsWith('{') && trimmed.endsWith('}'))) {
    try {
      return JSON.parse(trimmed)
    } catch {
      return trimmed
    }
  }
  return trimmed
}

function buildFormDataFromKv(): Record<string, any> {
  const obj: Record<string, any> = {}
  for (const row of kvRows.value) {
    const k = row.key.trim()
    if (k) obj[k] = parseSmartValue(row.value)
  }
  return obj
}

function syncKvToJson() {
  jsonText.value = JSON.stringify(buildFormDataFromKv(), null, 2)
}

function addKvRow() {
  kvRows.value.push({ key: '', value: '' })
}

function removeKvRow(idx: number) {
  kvRows.value.splice(idx, 1)
}

function switchMode(toJson: boolean) {
  if (toJson) {
    syncKvToJson()
  } else {
    try {
      const parsed = JSON.parse(jsonText.value || '{}')
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
        kvRows.value = Object.entries(parsed).map(([k, v]) => ({
          key: k,
          value: typeof v === 'object' ? JSON.stringify(v) : String(v ?? ''),
        }))
      }
    } catch {
      // 保留原 kvRows
    }
  }
  jsonMode.value = toJson
}

async function runSimulate() {
  let formData: Record<string, any> = {}
  if (jsonMode.value) {
    try {
      formData = JSON.parse(jsonText.value || '{}')
    } catch {
      ElMessage.warning(t('workflow.simulate.invalidJson'))
      return
    }
  } else {
    formData = buildFormDataFromKv()
  }

  running.value = true
  try {
    result.value = await simulateDefinition({
      graph: props.graph,
      formData,
      initiatorDeptId: initiatorDeptId.value || undefined,
    })
  } finally {
    running.value = false
  }
}

const highlightedNodeIds = computed(() => {
  if (!result.value) return []
  if (result.value.visitedNodeIds?.length) return result.value.visitedNodeIds
  return (result.value.steps || result.value.path || []).map((s) => s.nodeId).filter(Boolean)
})

const highlightedEdgeIds = computed(() => {
  if (!result.value) return []
  return result.value.takenEdgeIds || result.value.matchedEdges || []
})

const simulatedSteps = computed(() => result.value?.steps || result.value?.path || [])

function formatApprovers(step: SimulateStep): string {
  if (step.approverNames && step.approverNames.length > 0) {
    return step.approverNames.join('、')
  }
  const people = step.assignees || step.approvers
  if (people && people.length > 0) {
    return people.map((a) => a.name || a.nickname || a.username || a.id || '').filter(Boolean).join('、')
  }
  return '-'
}

function formatSkipReason(step: SimulateStep): string {
  return step.skipReason || step.reason || '-'
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      initInputs()
    }
  },
)
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="t('workflow.simulate.title')"
    width="1040px"
    destroy-on-close
    append-to-body
  >
    <div class="grid grid-cols-12 gap-4">
      <!-- 左侧：测试变量输入 -->
      <div class="col-span-4 border rounded-lg p-3 bg-slate-50/70 flex flex-col gap-3">
        <div class="flex items-center justify-between">
          <span class="text-sm font-semibold text-slate-700">{{ t('workflow.simulate.inputTitle') }}</span>
          <el-button-group size="small">
            <el-button :type="!jsonMode ? 'primary' : 'default'" @click="switchMode(false)">KV</el-button>
            <el-button :type="jsonMode ? 'primary' : 'default'" @click="switchMode(true)">JSON</el-button>
          </el-button-group>
        </div>

        <el-form label-position="top" size="small">
          <el-form-item :label="t('workflow.simulate.initiatorDept')">
            <el-select
              v-model="initiatorDeptId"
              clearable
              filterable
              class="w-full"
              :placeholder="t('workflow.simulate.initiatorDeptPlaceholder')"
            >
              <el-option
                v-for="d in deptOptions || []"
                :key="d.id"
                :label="d.leader ? `${d.name} (${d.leader})` : d.name"
                :value="d.id"
              />
            </el-select>
          </el-form-item>
        </el-form>

        <div v-if="!jsonMode" class="space-y-2 max-h-[300px] overflow-y-auto pr-1">
          <div v-for="(row, idx) in kvRows" :key="idx" class="flex items-center gap-1.5">
            <el-input v-model="row.key" size="small" :placeholder="t('workflow.def.condField')" />
            <el-input v-model="row.value" size="small" :placeholder="t('workflow.def.condValue')" />
            <el-button size="small" link type="danger" @click="removeKvRow(idx)">×</el-button>
          </div>
          <el-button size="small" plain class="w-full" @click="addKvRow">
            + {{ t('workflow.simulate.addVar') }}
          </el-button>
        </div>

        <el-input
          v-else
          v-model="jsonText"
          type="textarea"
          :rows="11"
          placeholder='{"amountWithTax": 50000}'
        />

        <el-button type="primary" :loading="running" class="w-full mt-auto" @click="runSimulate">
          {{ t('workflow.simulate.run') }}
        </el-button>
      </div>

      <!-- 右侧：命中路径画布 + 逐步审批人解析结果 -->
      <div class="col-span-8 flex flex-col gap-3">
        <FlowCanvas
          :model-value="displayGraph"
          readonly
          height="300px"
          :highlight-node-ids="highlightedNodeIds"
          :highlight-edge-ids="highlightedEdgeIds"
        />

        <div v-if="result" class="space-y-2.5">
          <el-alert
            v-if="result.warnings && result.warnings.length > 0"
            type="warning"
            show-icon
            :closable="false"
            :title="t('workflow.simulate.warnings')"
          >
            <ul class="list-disc pl-4 text-xs space-y-0.5">
              <li v-for="(w, i) in result.warnings" :key="i">{{ w }}</li>
            </ul>
          </el-alert>

          <div class="border rounded-lg p-3 bg-white">
            <div class="text-sm font-semibold text-slate-700 mb-2">{{ t('workflow.simulate.pathTitle') }}</div>
            <el-table :data="simulatedSteps" size="small" border max-height="220">
              <el-table-column type="index" label="#" width="48" align="center" />
              <el-table-column prop="nodeName" :label="t('workflow.common.node')" min-width="130" />
              <el-table-column prop="nodeType" :label="t('workflow.def.fieldType')" width="130" />
              <el-table-column :label="t('workflow.def.approvers')" min-width="160">
                <template #default="{ row }">{{ formatApprovers(row) }}</template>
              </el-table-column>
              <el-table-column :label="t('workflow.common.status')" width="110">
                <template #default="{ row }">
                  <el-tag size="small" :type="row.skipped ? 'info' : 'success'">
                    {{ row.skipped ? t('workflow.simulate.skipped') : t('workflow.simulate.hit') }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column :label="t('workflow.simulate.reason')" min-width="140" show-overflow-tooltip>
                <template #default="{ row }">{{ formatSkipReason(row) }}</template>
              </el-table-column>
            </el-table>
          </div>
        </div>

        <el-empty v-else :description="t('workflow.simulate.emptyTip')" :image-size="64" />
      </div>
    </div>

    <template #footer>
      <el-button @click="visible = false">{{ t('common.cancel') }}</el-button>
    </template>
  </el-dialog>
</template>
