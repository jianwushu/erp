<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Close } from '@element-plus/icons-vue'
import { formatDateTime } from './date'
import DocTraceGraph from './DocTraceGraph.vue'
import DocLogsPanel from './DocLogsPanel.vue'
import type { AuditInfoDoc } from './DocAuditInfo.vue'

export type StatusTagType = 'primary' | 'success' | 'warning' | 'danger' | 'info'

export interface DocBadgeItem {
  label: string
  type?: StatusTagType
  effect?: 'dark' | 'light' | 'plain'
}

export interface DocTabItem {
  name: string
  label: string
  badge?: string | number
}

export interface DocTotalItem {
  label: string
  value: string | number
  highlight?: boolean
  muted?: boolean
}

export interface DocSourceRef {
  label: string
  billNo: string
  onClick?: () => void
}

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    title: string
    mode?: 'create' | 'edit' | 'view'
    size?: string
    loading?: boolean
    /** 单据标识与类型（用于内嵌关联追溯与操作日志） */
    billType?: string
    billId?: string
    billNo?: string
    /** 审批状态 */
    docStatus?: string
    /** 流转/执行状态 */
    execLabel?: string
    execTagType?: StatusTagType
    /** 变更状态（如「已变更 2 次」「变更审批中」） */
    changeLabel?: string
    changeTagType?: StatusTagType
    /** 是否已关闭 */
    closed?: boolean
    /** 额外状态徽标 */
    badges?: DocBadgeItem[]
    /** 可折叠表头页签定义 */
    headerTabs?: DocTabItem[]
    /** 表头页签默认是否展开 */
    headerTabsDefaultOpen?: boolean
    /** 表体明细页签标题 */
    detailTabLabel?: string
    /** 额外的表体页签定义 */
    bodyTabs?: DocTabItem[]
    /** 合计行数据 */
    totals?: DocTotalItem[]
    /** 表头审计信息 */
    auditDoc?: AuditInfoDoc | null
    /** 源单信息（展示在表头审计栏） */
    sourceRef?: DocSourceRef | null
    /** 是否在已有单据时自动展示关联追溯页签 */
    showTraceTab?: boolean
    /** 是否在已有单据时自动展示操作日志页签 */
    showLogTab?: boolean
  }>(),
  {
    mode: 'view',
    size: '90%',
    loading: false,
    billType: '',
    billId: '',
    billNo: '',
    docStatus: '',
    execLabel: '',
    execTagType: 'info',
    changeLabel: '',
    changeTagType: 'warning',
    closed: false,
    badges: () => [],
    headerTabs: () => [],
    headerTabsDefaultOpen: false,
    detailTabLabel: '单据明细',
    bodyTabs: () => [],
    totals: () => [],
    auditDoc: null,
    sourceRef: null,
    showTraceTab: true,
    showLogTab: true,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'tabChange', tab: string): void
}>()

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const headerTabExpanded = ref(props.headerTabsDefaultOpen)
const activeHeaderTab = ref('')
const activeBodyTab = ref('items')

watch(
  () => [props.modelValue, props.billId, props.mode],
  ([open]) => {
    if (open) {
      activeBodyTab.value = 'items'
      headerTabExpanded.value = props.headerTabsDefaultOpen
      activeHeaderTab.value = props.headerTabs[0]?.name || ''
    }
  },
  { immediate: true },
)

const DOC_STATUS_MAP: Record<string, { label: string; type: StatusTagType }> = {
  draft: { label: '草稿', type: 'info' },
  pending: { label: '审批中', type: 'warning' },
  approved: { label: '已审核', type: 'success' },
  rejected: { label: '已驳回', type: 'danger' },
  voided: { label: '已作废', type: 'info' },
}

const docStatusMeta = computed(() => {
  if (!props.docStatus) return null
  return DOC_STATUS_MAP[props.docStatus] || { label: props.docStatus, type: 'info' as StatusTagType }
})

const hasExistingDoc = computed(() => Boolean(props.billType && props.billId && props.mode !== 'create'))

function selectHeaderTab(name: string) {
  if (activeHeaderTab.value === name && headerTabExpanded.value) {
    headerTabExpanded.value = false
  } else {
    activeHeaderTab.value = name
    headerTabExpanded.value = true
  }
}

function handleBodyTabChange(name: string | number) {
  emit('tabChange', String(name))
}
</script>

<template>
  <el-drawer
    v-model="visible"
    :size="size"
    :with-header="false"
    destroy-on-close
    class="erp-doc-form-drawer"
  >
    <div v-loading="loading" class="flex h-full flex-col bg-slate-50/70">
      <!-- ==================== 段 1：工具栏（动作集中在一处） ==================== -->
      <div class="shrink-0 border-b border-gray-200 bg-white px-5 py-3 shadow-2xs">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="flex min-w-0 flex-wrap items-center gap-2">
            <span class="text-base font-semibold text-gray-900">{{ title }}</span>
            <span
              v-if="billNo"
              class="rounded bg-slate-100 px-2 py-0.5 font-mono text-xs font-semibold text-slate-700"
            >
              {{ billNo }}
            </span>
            <el-tag v-if="mode === 'create'" size="small" type="primary" effect="plain">新建</el-tag>
            <el-tag v-else-if="mode === 'edit'" size="small" type="warning" effect="plain">编辑中</el-tag>

            <!-- 审批状态 -->
            <el-tag v-if="docStatusMeta" :type="docStatusMeta.type" size="small">
              {{ docStatusMeta.label }}
            </el-tag>

            <!-- 流转/执行状态 -->
            <el-tag v-if="execLabel" :type="execTagType" size="small" effect="plain">
              {{ execLabel }}
            </el-tag>

            <!-- 变更状态 -->
            <el-tag v-if="changeLabel" :type="changeTagType" size="small" effect="light">
              {{ changeLabel }}
            </el-tag>

            <!-- 关闭标记 -->
            <el-tag v-if="closed" type="info" size="small" effect="dark">已关闭</el-tag>

            <!-- 自定义扩展徽标 -->
            <el-tag
              v-for="(b, idx) in badges"
              :key="idx"
              :type="b.type || 'info'"
              :effect="b.effect || 'plain'"
              size="small"
            >
              {{ b.label }}
            </el-tag>
          </div>

          <!-- 右侧集中操作按钮 -->
          <div class="flex flex-wrap items-center gap-2">
            <slot name="toolbar" />
            <el-divider v-if="$slots.toolbar" direction="vertical" class="!mx-0.5" />
            <el-button
              size="small"
              circle
              text
              :icon="Close"
              title="关闭窗口"
              aria-label="关闭窗口"
              class="!text-gray-500 hover:!bg-gray-100 hover:!text-gray-800"
              @click="visible = false"
            />
          </div>
        </div>
      </div>

      <!-- ==================== 中部滚动主体（段 2 + 段 3 + 段 4 + 段 5） ==================== -->
      <div class="min-h-0 flex-1 space-y-3 overflow-y-auto px-5 py-4">
        <!-- 段 2：表头核心字段区（整单唯一的核心字段 + 源单/审计信息） -->
        <div
          v-if="$slots.header || auditDoc || sourceRef || $slots['status-bar-extra']"
          class="rounded-lg border border-gray-200 bg-white px-4 pt-4 pb-3"
        >
          <template v-if="$slots.header">
            <div class="mb-2.5 flex items-center justify-between">
              <span class="text-xs font-semibold tracking-wide text-gray-500">表头核心信息</span>
              <slot name="header-extra" />
            </div>
            <slot name="header" />
          </template>

          <div
            v-if="auditDoc || sourceRef || $slots['status-bar-extra']"
            :class="$slots.header ? 'mt-2 border-t border-gray-100 pt-2.5' : ''"
            class="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 text-xs text-gray-500"
          >
            <div class="flex flex-wrap items-center gap-x-5 gap-y-1">
              <span v-if="sourceRef">
                源单：
                <el-link
                  v-if="sourceRef.onClick"
                  type="primary"
                  class="text-xs"
                  @click="sourceRef.onClick"
                >
                  {{ sourceRef.label }} {{ sourceRef.billNo }}
                </el-link>
                <span v-else class="font-mono text-gray-700">{{ sourceRef.label }} {{ sourceRef.billNo }}</span>
              </span>
              <template v-if="auditDoc">
                <span>创建人：<b class="font-medium text-gray-700">{{ auditDoc.createdByName || '-' }}</b></span>
                <span v-if="auditDoc.deptName">部门：<b class="font-medium text-gray-700">{{ auditDoc.deptName }}</b></span>
                <span>创建：<span class="tabular-nums">{{ formatDateTime(auditDoc.createdAt) }}</span></span>
                <span v-if="auditDoc.updatedAt">
                  修改：<b class="font-medium text-gray-700">{{ auditDoc.updatedByName || '-' }}</b>
                  <span class="ml-1 tabular-nums">{{ formatDateTime(auditDoc.updatedAt) }}</span>
                </span>
                <span>
                  审核：
                  <template v-if="auditDoc.approvedAt || auditDoc.approvedByName">
                    <b class="font-medium text-emerald-700">{{ auditDoc.approvedByName || '-' }}</b>
                    <span class="ml-1 tabular-nums">{{ formatDateTime(auditDoc.approvedAt) }}</span>
                  </template>
                  <span v-else>-</span>
                </span>
              </template>
            </div>
            <slot name="status-bar-extra" />
          </div>
        </div>

        <!-- 段 3：表头页签（不常用但必须有，折叠起来不占地方） -->
        <div v-if="headerTabs.length" class="rounded-lg border border-gray-200 bg-white">
          <div class="flex flex-wrap items-center justify-between gap-2 px-4 py-2">
            <div class="flex flex-wrap items-center gap-1">
              <button
                v-for="tab in headerTabs"
                :key="tab.name"
                type="button"
                class="rounded px-2.5 py-1 text-xs font-medium transition"
                :class="
                  headerTabExpanded && activeHeaderTab === tab.name
                    ? 'bg-blue-50 text-blue-700'
                    : 'text-gray-600 hover:bg-gray-100 hover:text-gray-900'
                "
                @click="selectHeaderTab(tab.name)"
              >
                {{ tab.label }}
              </button>
            </div>
            <el-button link type="primary" size="small" @click="headerTabExpanded = !headerTabExpanded">
              {{ headerTabExpanded ? '收起扩展信息' : '展开扩展信息' }}
            </el-button>
          </div>

          <div v-show="headerTabExpanded" class="border-t border-gray-100 px-4 pt-3 pb-2">
            <template v-for="tab in headerTabs" :key="tab.name">
              <div v-show="activeHeaderTab === tab.name">
                <slot :name="`header-tab-${tab.name}`" />
              </div>
            </template>
          </div>
        </div>

        <!-- 段 4：表体页签 + 明细 -->
        <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
          <el-tabs v-model="activeBodyTab" class="erp-doc-body-tabs" @tab-change="handleBodyTabChange">
            <el-tab-pane :label="detailTabLabel" name="items">
              <div v-if="$slots['detail-toolbar']" class="mb-2.5 flex flex-wrap items-center justify-between gap-2">
                <slot name="detail-toolbar" />
              </div>
              <slot />
            </el-tab-pane>

            <!-- 业务自定义表体页签（如：变更记录、执行偏差、交货安排等） -->
            <el-tab-pane
              v-for="tab in bodyTabs"
              :key="tab.name"
              :name="tab.name"
            >
              <template #label>
                <span class="inline-flex items-center gap-1">
                  <span>{{ tab.label }}</span>
                  <el-tag v-if="tab.badge !== undefined && tab.badge !== '' && tab.badge !== 0" size="small" round type="warning">
                    {{ tab.badge }}
                  </el-tag>
                </span>
              </template>
              <slot :name="`body-tab-${tab.name}`" />
            </el-tab-pane>

            <!-- 内置关联追溯页签（明确显示订单流转顺序与拆分情况） -->
            <el-tab-pane v-if="hasExistingDoc && showTraceTab" label="关联追溯" name="trace">
              <DocTraceGraph
                v-if="activeBodyTab === 'trace'"
                :bill-type="billType"
                :bill-id="billId"
                embedded
                @navigate="visible = false"
              />
            </el-tab-pane>

            <!-- 内置操作日志页签（流转审计） -->
            <el-tab-pane v-if="hasExistingDoc && showLogTab" label="操作日志" name="logs">
              <DocLogsPanel
                v-if="activeBodyTab === 'logs'"
                :bill-type="billType"
                :bill-id="billId"
              />
            </el-tab-pane>
          </el-tabs>

          <!-- 段 5：合计行（只合计需要看的核心汇总数） -->
          <div
            v-if="$slots.totals || totals.length"
            class="mt-3 flex flex-wrap items-center justify-between gap-4 rounded-md border border-slate-200/80 bg-slate-50 px-4 py-2.5 text-sm"
          >
            <div class="text-xs text-gray-500">
              <slot name="totals-note" />
            </div>
            <div class="flex flex-wrap items-center gap-6">
              <slot name="totals">
                <div
                  v-for="(item, idx) in totals"
                  :key="idx"
                  :class="item.highlight ? 'text-base text-blue-700' : item.muted ? 'text-gray-500' : 'text-gray-700'"
                >
                  <span>{{ item.label }}：</span>
                  <span class="tabular-nums" :class="item.highlight ? 'font-bold' : 'font-semibold'">
                    {{ item.value }}
                  </span>
                </div>
              </slot>
            </div>
          </div>
        </div>
      </div>
    </div>
  </el-drawer>
</template>

<style scoped>
:deep(.el-drawer__body) {
  padding: 0;
  overflow: hidden;
}
.erp-doc-body-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
</style>
