<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Delete, Plus } from '@element-plus/icons-vue'
import type {
  ApproverResolverMeta,
  ConditionRule,
  FieldPerm,
  FlowBranch,
  FlowNode,
  FormField,
  NodePresetMeta,
  RoleOption,
  UserOption,
} from '@/modules/workflow/api'

const props = withDefaults(
  defineProps<{
    visible: boolean
    node?: FlowNode | null
    branch?: FlowBranch | null
    isParallelBranch?: boolean
    formSchema?: FormField[]
    presets?: NodePresetMeta[]
    resolvers?: ApproverResolverMeta[]
    users?: UserOption[]
    roles?: RoleOption[]
    readonly?: boolean
  }>(),
  {
    node: null,
    branch: null,
    isParallelBranch: false,
    formSchema: () => [],
    presets: () => [],
    resolvers: () => [],
    users: () => [],
    roles: () => [],
    readonly: false,
  },
)

const emit = defineEmits<{
  (e: 'update:visible', v: boolean): void
  (e: 'update-node', v: FlowNode): void
  (e: 'update-branch', branchId: string, patch: Partial<FlowBranch>): void
}>()

const { t } = useI18n()

const activePreset = computed(() =>
  props.node?.presetKey ? props.presets.find((p) => p.key === props.node?.presetKey) || null : null,
)
const activeResolver = computed(() =>
  props.node?.approver?.resolverKey
    ? props.resolvers.find((r) => r.key === props.node?.approver?.resolverKey) || null
    : null,
)

const userFormFields = computed(() =>
  props.formSchema.filter((f) => f.type === 'user' || f.type === 'text'),
)

function patchNode(p: Partial<FlowNode>) {
  if (!props.node) return
  emit('update-node', { ...props.node, ...p })
}

function patchApprover(p: Record<string, any>) {
  if (!props.node) return
  patchNode({
    approver: {
      type: 'dept_leader',
      ...(props.node.approver || {}),
      ...p,
    },
  })
}

function patchBizConfig(key: string, val: any) {
  if (!props.node) return
  patchNode({
    bizConfig: { ...(props.node.bizConfig || {}), [key]: val },
  })
}

function patchResolverParam(key: string, val: any) {
  if (!props.node) return
  patchApprover({
    resolverParams: { ...(props.node.approver?.resolverParams || {}), [key]: val },
  })
}

function setFieldPerm(key: string, perm: FieldPerm) {
  if (!props.node) return
  patchNode({
    fieldPerms: { ...(props.node.fieldPerms || {}), [key]: perm },
  })
}

// 分支条件编辑
function updateBranchField(patch: Partial<FlowBranch>) {
  if (!props.branch) return
  emit('update-branch', props.branch.id, patch)
}

function addConditionRule() {
  if (!props.branch) return
  const rules = [...(props.branch.condition?.rules || [])]
  rules.push({
    field: props.formSchema[0]?.key || '',
    operator: 'eq',
    value: '',
  })
  updateBranchField({
    condition: { logic: props.branch.condition?.logic || 'and', rules },
  })
}

function updateRule(idx: number, patch: Partial<ConditionRule>) {
  if (!props.branch) return
  const rules = [...(props.branch.condition?.rules || [])]
  rules[idx] = { ...rules[idx], ...patch }
  updateBranchField({
    condition: { logic: props.branch.condition?.logic || 'and', rules },
  })
}

function removeRule(idx: number) {
  if (!props.branch) return
  const rules = [...(props.branch.condition?.rules || [])]
  rules.splice(idx, 1)
  updateBranchField({
    condition: { logic: props.branch.condition?.logic || 'and', rules },
  })
}
</script>

<template>
  <el-drawer
    :model-value="visible"
    size="420px"
    :title="branch ? t('workflow.flow.drawerBranchTitle', { name: branch.name }) : node ? t('workflow.flow.drawerNodeTitle', { name: node.name }) : t('workflow.flow.drawerDefaultTitle')"
    destroy-on-close
    @update:model-value="(v: boolean) => emit('update:visible', v)"
  >
    <!-- A. 分支配置 -->
    <template v-if="branch">
      <el-form label-position="top" :disabled="readonly">
        <el-form-item :label="t('workflow.flow.branchName')">
          <el-input :model-value="branch.name" @update:model-value="(v: string) => updateBranchField({ name: v })" />
        </el-form-item>

        <template v-if="!isParallelBranch && !branch.isDefault">
          <el-form-item :label="t('workflow.flow.branchPriority')">
            <el-input-number
              :model-value="branch.priority || 1"
              :min="1"
              :max="99"
              @update:model-value="(v: number | undefined) => updateBranchField({ priority: v || 1 })"
            />
          </el-form-item>

          <el-form-item :label="t('workflow.flow.condLogic')">
            <el-radio-group
              :model-value="branch.condition?.logic || 'and'"
              @update:model-value="(v: any) => updateBranchField({ condition: { ...(branch?.condition || {}), logic: v as 'and' | 'or' } })"
            >
              <el-radio-button value="and">{{ t('workflow.flow.condAnd') }}</el-radio-button>
              <el-radio-button value="or">{{ t('workflow.flow.condOr') }}</el-radio-button>
            </el-radio-group>
          </el-form-item>

          <div class="mb-2 flex items-center justify-between">
            <span class="text-xs font-semibold text-slate-600">{{ t('workflow.flow.condRules') }}</span>
            <el-button size="small" type="primary" link :icon="Plus" @click="addConditionRule">{{ t('workflow.flow.addRule') }}</el-button>
          </div>
          <div
            v-for="(r, idx) in branch.condition?.rules || []"
            :key="idx"
            class="mb-2 flex items-center gap-1.5 rounded-lg border border-slate-200 bg-slate-50 p-2"
          >
            <el-select
              :model-value="r.field"
              :placeholder="t('workflow.flow.formFieldPlaceholder')"
              size="small"
              class="w-32"
              filterable
              allow-create
              @update:model-value="(v: any) => updateRule(idx, { field: v })"
            >
              <el-option v-for="f in formSchema" :key="f.key" :label="f.label" :value="f.key" />
            </el-select>
            <el-select
              :model-value="r.operator"
              size="small"
              class="w-24"
              @update:model-value="(v: any) => updateRule(idx, { operator: v })"
            >
              <el-option :label="t('workflow.flow.opEq')" value="eq" />
              <el-option :label="t('workflow.flow.opNe')" value="ne" />
              <el-option :label="t('workflow.flow.opGt')" value="gt" />
              <el-option :label="t('workflow.flow.opGte')" value="gte" />
              <el-option :label="t('workflow.flow.opLt')" value="lt" />
              <el-option :label="t('workflow.flow.opLte')" value="lte" />
              <el-option :label="t('workflow.flow.opContainsLabel')" value="contains" />
              <el-option :label="t('workflow.flow.opInLabel')" value="in" />
              <el-option :label="t('workflow.flow.opNotInLabel')" value="not_in" />
              <el-option :label="t('workflow.flow.opExistsLabel')" value="exists" />
            </el-select>
            <el-input
              v-if="r.operator !== 'exists'"
              :model-value="String(r.value ?? '')"
              size="small"
              :placeholder="t('workflow.flow.valuePlaceholder')"
              class="flex-1"
              @update:model-value="(v: string) => updateRule(idx, { value: v })"
            />
            <el-button size="small" text type="danger" :icon="Delete" @click="removeRule(idx)" />
          </div>
        </template>
        <el-alert
          v-else-if="branch.isDefault"
          type="info"
          :closable="false"
          :title="t('workflow.flow.defaultBranchAlert')"
        />
      </el-form>
    </template>

    <!-- B. 节点配置 -->
    <template v-else-if="node">
      <el-form label-position="top" :disabled="readonly">
        <el-form-item :label="t('workflow.flow.nodeName')">
          <el-input :model-value="node.name" @update:model-value="(v: string) => patchNode({ name: v })" />
        </el-form-item>

        <!-- 业务节点模板选择（approve / service） -->
        <el-form-item
          v-if="(node.type === 'approve' || node.type === 'service') && presets.length > 0"
          :label="t('workflow.flow.presetLabel')"
        >
          <el-select
            :model-value="node.presetKey || ''"
            clearable
            :placeholder="t('workflow.flow.presetPlaceholder')"
            class="w-full"
            @update:model-value="(v: any) => patchNode({ presetKey: v || '', bizConfig: {} })"
          >
            <el-option
              v-for="p in presets.filter((x) => x.nodeType === node?.type)"
              :key="p.key"
              :label="`${p.name} (${p.key})`"
              :value="p.key"
            />
          </el-select>
        </el-form-item>

        <!-- 动态渲染业务节点模板专属配置表单（ConfigSchema） -->
        <div
          v-if="activePreset?.configSchema?.length"
          class="mb-4 rounded-lg border border-indigo-100 bg-indigo-50/50 p-3"
        >
          <div class="mb-2 text-xs font-semibold text-indigo-700">{{ t('workflow.flow.presetConfigTitle', { name: activePreset.name }) }}</div>
          <el-form-item v-for="cf in activePreset.configSchema" :key="cf.key" :label="cf.label" class="!mb-2.5">
            <el-switch
              v-if="cf.type === 'switch'"
              :model-value="Boolean(node.bizConfig?.[cf.key] ?? cf.defaultValue)"
              @update:model-value="(v: any) => patchBizConfig(cf.key, v)"
            />
            <el-select
              v-else-if="cf.type === 'select'"
              :model-value="node.bizConfig?.[cf.key] ?? cf.defaultValue"
              class="w-full"
              @update:model-value="(v: any) => patchBizConfig(cf.key, v)"
            >
              <el-option v-for="o in cf.options || []" :key="o.value" :label="o.label" :value="o.value" />
            </el-select>
            <el-input-number
              v-else-if="cf.type === 'number' || cf.type === 'money'"
              :model-value="Number(node.bizConfig?.[cf.key] ?? cf.defaultValue ?? 0)"
              class="w-full"
              @update:model-value="(v: any) => patchBizConfig(cf.key, v)"
            />
            <el-input
              v-else
              :model-value="String(node.bizConfig?.[cf.key] ?? cf.defaultValue ?? '')"
              :placeholder="cf.placeholder"
              @update:model-value="(v: any) => patchBizConfig(cf.key, v)"
            />
          </el-form-item>
        </div>

        <!-- 审批人 / 抄送人配置 -->
        <template v-if="node.type === 'approve' || node.type === 'cc'">
          <el-form-item :label="node.type === 'cc' ? t('workflow.flow.ccTargetType') : t('workflow.flow.approverType')">
            <el-select
              :model-value="node.approver?.type || 'dept_leader'"
              class="w-full"
              @update:model-value="(v: any) => patchApprover({ type: v })"
            >
              <el-option :label="t('workflow.flow.typeDeptLeader')" value="dept_leader" />
              <el-option :label="t('workflow.flow.typeMultiDeptLeader')" value="multi_dept_leader" />
              <el-option :label="t('workflow.flow.typeUser')" value="user" />
              <el-option :label="t('workflow.flow.typeRole')" value="role" />
              <el-option :label="t('workflow.flow.typeFormField')" value="form_field" />
              <el-option :label="t('workflow.flow.typeInitiatorSelf')" value="initiator_self" />
              <el-option :label="t('workflow.flow.typeCustomResolver')" value="custom_resolver" />
            </el-select>
          </el-form-item>

          <el-form-item v-if="node.approver?.type === 'user'" :label="t('workflow.flow.selectUsers')">
            <el-select
              :model-value="node.approver?.userIds || []"
              multiple
              filterable
              class="w-full"
              @update:model-value="(v: any) => patchApprover({ userIds: v })"
            >
              <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
            </el-select>
          </el-form-item>

          <el-form-item v-if="node.approver?.type === 'role'" :label="t('workflow.flow.selectRoles')">
            <el-select
              :model-value="node.approver?.roleIds || []"
              multiple
              filterable
              class="w-full"
              @update:model-value="(v: any) => patchApprover({ roleIds: v })"
            >
              <el-option v-for="r in roles" :key="r.id" :label="`${r.name} (${r.code})`" :value="r.id" />
            </el-select>
          </el-form-item>

          <el-form-item
            v-if="node.approver?.type === 'dept_leader' || node.approver?.type === 'multi_dept_leader'"
            :label="t('workflow.flow.leaderLevel')"
          >
            <el-input-number
              :model-value="node.approver?.leaderLevel || 1"
              :min="1"
              :max="10"
              @update:model-value="(v: number | undefined) => patchApprover({ leaderLevel: v || 1 })"
            />
          </el-form-item>

          <el-form-item v-if="node.approver?.type === 'form_field'" :label="t('workflow.flow.relatedFormField')">
            <el-select
              :model-value="node.approver?.formField || ''"
              class="w-full"
              @update:model-value="(v: any) => patchApprover({ formField: v })"
            >
              <el-option v-for="f in userFormFields" :key="f.key" :label="f.label" :value="f.key" />
            </el-select>
          </el-form-item>

          <template v-if="node.approver?.type === 'custom_resolver'">
            <el-form-item :label="t('workflow.flow.customResolver')">
              <el-select
                :model-value="node.approver?.resolverKey || ''"
                class="w-full"
                filterable
                allow-create
                :placeholder="t('workflow.flow.selectResolver')"
                @update:model-value="(v: any) => patchApprover({ resolverKey: v, resolverParams: {} })"
              >
                <el-option v-for="r in resolvers" :key="r.key" :label="`${r.name} (${r.key})`" :value="r.key" />
              </el-select>
            </el-form-item>
            <div v-if="activeResolver?.paramsSchema?.length" class="mb-3 rounded-lg bg-slate-50 p-3">
              <div class="mb-2 text-xs font-semibold text-slate-600">{{ t('workflow.flow.resolverParams') }}</div>
              <el-form-item v-for="pf in activeResolver.paramsSchema" :key="pf.key" :label="pf.label" class="!mb-2">
                <el-input
                  :model-value="String(node.approver?.resolverParams?.[pf.key] ?? '')"
                  :placeholder="pf.placeholder"
                  @update:model-value="(v: string) => patchResolverParam(pf.key, v)"
                />
              </el-form-item>
            </div>
          </template>
        </template>

        <!-- 审批节点高级策略 -->
        <template v-if="node.type === 'approve'">
          <el-divider content-position="left">{{ t('workflow.flow.approvePolicy') }}</el-divider>
          <el-form-item :label="t('workflow.flow.multiModeLabel')">
            <el-radio-group
              :model-value="node.multiMode || 'any'"
              size="small"
              @update:model-value="(v: any) => patchNode({ multiMode: v })"
            >
              <el-radio-button value="any">{{ t('workflow.flow.multiAny') }}</el-radio-button>
              <el-radio-button value="all">{{ t('workflow.flow.multiAll') }}</el-radio-button>
              <el-radio-button value="sequential">{{ t('workflow.flow.multiSeq') }}</el-radio-button>
              <el-radio-button value="percent">{{ t('workflow.flow.multiPercent') }}</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <el-form-item v-if="node.multiMode === 'percent'" :label="t('workflow.flow.passThreshold')">
            <el-input-number
              :model-value="node.passThreshold || 60"
              :min="1"
              :max="100"
              @update:model-value="(v: number | undefined) => patchNode({ passThreshold: v || 60 })"
            />
          </el-form-item>
          <el-form-item :label="t('workflow.flow.emptyActionLabel')">
            <el-select
              :model-value="node.emptyAction || 'assign_admin'"
              class="w-full"
              @update:model-value="(v: any) => patchNode({ emptyAction: v })"
            >
              <el-option :label="t('workflow.flow.emptyAssignAdmin')" value="assign_admin" />
              <el-option :label="t('workflow.flow.emptyAutoPass')" value="auto_pass" />
              <el-option :label="t('workflow.flow.emptyReject')" value="reject" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('workflow.flow.timeoutLabel')">
            <div class="flex w-full gap-2">
              <el-input-number
                :model-value="node.timeoutHours || 0"
                :min="0"
                :max="720"
                class="w-32"
                @update:model-value="(v: number | undefined) => patchNode({ timeoutHours: v || 0 })"
              />
              <el-select
                :model-value="node.timeoutAction || 'remind'"
                class="flex-1"
                @update:model-value="(v: any) => patchNode({ timeoutAction: v })"
              >
                <el-option :label="t('workflow.flow.timeoutRemind')" value="remind" />
                <el-option :label="t('workflow.flow.timeoutAutoPass')" value="auto_pass" />
                <el-option :label="t('workflow.flow.timeoutAutoReject')" value="auto_reject" />
              </el-select>
            </div>
          </el-form-item>
          <el-form-item>
            <el-checkbox
              :model-value="Boolean(node.dedupeInitiator)"
              @update:model-value="(v: any) => patchNode({ dedupeInitiator: Boolean(v) })"
            >
              {{ t('workflow.flow.dedupeInitiator') }}
            </el-checkbox>
          </el-form-item>

          <!-- 节点字段权限矩阵 -->
          <template v-if="formSchema.length > 0">
            <el-divider content-position="left">{{ t('workflow.flow.fieldPermsTitle') }}</el-divider>
            <div class="space-y-1.5">
              <div
                v-for="f in formSchema"
                :key="f.key"
                class="flex items-center justify-between rounded-md bg-slate-50 px-2.5 py-1.5 text-xs"
              >
                <span class="truncate font-medium text-slate-700">{{ f.label }}</span>
                <el-radio-group
                  :model-value="node.fieldPerms?.[f.key] || 'read'"
                  size="small"
                  @update:model-value="(v: any) => setFieldPerm(f.key, v as FieldPerm)"
                >
                  <el-radio-button value="read">{{ t('workflow.flow.permRead') }}</el-radio-button>
                  <el-radio-button value="edit">{{ t('workflow.flow.permEdit') }}</el-radio-button>
                  <el-radio-button value="hide">{{ t('workflow.flow.permHide') }}</el-radio-button>
                </el-radio-group>
              </div>
            </div>
          </template>
        </template>
      </el-form>
    </template>
  </el-drawer>
</template>
