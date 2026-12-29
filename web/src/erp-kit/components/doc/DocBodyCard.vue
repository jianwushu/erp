<script setup lang="ts">
/**
 * 单据详情页表体与扩展页签卡片（风格 A+ 双卡布局第二卡）：
 * 统一承载明细页签、业务扩展页签，以及已有单据的「附件 / 关联追溯 / 操作日志」内置页签。
 */
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { countVouchers } from '@/modules/erp/bill/api'
import DocAttachmentsPanel from './DocAttachmentsPanel.vue'
import DocTraceGraph from '../trace/DocTraceGraph.vue'
import DocLogsPanel from './DocLogsPanel.vue'

export interface DocBodyTabDef {
  name: string
  label: string
  count?: number | null
  visible?: boolean
}

export interface DocTotalItem {
  label: string
  value: string | number
  highlight?: boolean
  muted?: boolean
}

const props = withDefaults(
  defineProps<{
    modelValue?: string
    showItems?: boolean
    itemsLabel?: string
    itemsCount?: number | null
    extraTabs?: DocBodyTabDef[]
    billType?: string
    billId?: string
    billNo?: string
    readonly?: boolean
    showAttachments?: boolean
    showTrace?: boolean
    showLogs?: boolean
    /** 关联追溯数量（不含当前单据），未知时不显示角标 */
    traceCount?: number | null
  }>(),
  {
    modelValue: 'items',
    showItems: true,
    itemsLabel: '',
    itemsCount: null,
    extraTabs: () => [],
    billType: '',
    billId: '',
    billNo: '',
    readonly: false,
    showAttachments: true,
    showTrace: true,
    showLogs: true,
    traceCount: null,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: string): void
}>()

const { t } = useI18n()
const resolvedItemsLabel = computed(() => props.itemsLabel || t('erpKit.body.defaultItemsLabel'))

const innerTab = ref(props.modelValue || 'items')
const attachCount = ref<number | null>(null)
const relatedTraceCount = ref<number | null>(props.traceCount ?? null)

watch(
  () => props.modelValue,
  (v) => {
    if (v && v !== innerTab.value) innerTab.value = v
  },
)

watch(
  () => props.traceCount,
  (v) => {
    if (v !== undefined && v !== null) relatedTraceCount.value = v
  },
)

watch(
  () => [props.billType, props.billId],
  () => {
    relatedTraceCount.value = props.traceCount ?? null
  },
)

const activeTab = computed({
  get: () => innerTab.value,
  set: (v: string) => {
    innerTab.value = v
    emit('update:modelValue', v)
  },
})

const hasDoc = computed(() => Boolean(props.billType && props.billId))
const visibleExtraTabs = computed(() => props.extraTabs.filter((t) => t.visible !== false))

let attachReqSeq = 0
async function loadAttachCount() {
  attachCount.value = null
  if (!hasDoc.value || !props.showAttachments) {
    return
  }
  const seq = ++attachReqSeq
  const billType = props.billType
  const billId = props.billId
  try {
    const res = await countVouchers(billType, [billId])
    if (seq !== attachReqSeq) return
    attachCount.value = res?.[billId] ?? 0
  } catch {
    // 忽略无权限或网络错误
  }
}

watch(
  () => [props.billType, props.billId, props.showAttachments] as const,
  () => {
    void loadAttachCount()
  },
  { immediate: true },
)
</script>

<template>
  <section class="erp-bill-card erp-detail-tabs-wrap overflow-hidden">
    <el-tabs v-model="activeTab">
      <el-tab-pane v-if="showItems" name="items">
        <template #label>
          <span>{{ resolvedItemsLabel }}</span>
          <span v-if="itemsCount !== null && itemsCount !== undefined" class="erp-tab-count">
            {{ itemsCount }}
          </span>
        </template>

        <div v-if="$slots.toolbar" class="erp-table-toolbar">
          <slot name="toolbar" />
        </div>

        <slot />

        <div v-if="$slots.footer || $slots['footer-left'] || $slots['footer-right']" class="erp-table-footer">
          <slot name="footer">
            <div class="flex flex-wrap items-center gap-1.5 text-xs text-slate-500">
              <slot name="footer-left" />
            </div>
            <div class="erp-summary-group">
              <slot name="footer-right" />
            </div>
          </slot>
        </div>
      </el-tab-pane>

      <el-tab-pane v-for="tab in visibleExtraTabs" :key="tab.name" :name="tab.name">
        <template #label>
          <span>{{ tab.label }}</span>
          <span v-if="tab.count !== null && tab.count !== undefined" class="erp-tab-count">
            {{ tab.count }}
          </span>
        </template>
        <div class="erp-sub-panel">
          <slot :name="`tab-${tab.name}`" />
        </div>
      </el-tab-pane>

      <el-tab-pane v-if="hasDoc && showAttachments" name="attachments">
        <template #label>
          <span>{{ t('erpKit.body.attachments') }}</span>
          <span v-if="attachCount !== null" class="erp-tab-count">{{ attachCount }}</span>
        </template>
        <div class="erp-sub-panel">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            :bill-type="billType"
            :bill-id="billId"
            :bill-no="billNo"
            @change="(c) => (attachCount = c)"
          />
        </div>
      </el-tab-pane>

      <el-tab-pane v-if="hasDoc && showTrace" name="trace">
        <template #label>
          <span>{{ t('erpKit.body.trace') }}</span>
          <span v-if="relatedTraceCount !== null" class="erp-tab-count">{{ relatedTraceCount }}</span>
        </template>
        <div class="erp-sub-panel">
          <DocTraceGraph
            v-if="activeTab === 'trace'"
            :bill-type="billType"
            :bill-id="billId"
            embedded
          />
        </div>
      </el-tab-pane>

      <el-tab-pane v-if="hasDoc && showLogs" :label="t('erpKit.body.logs')" name="logs">
        <div class="erp-sub-panel">
          <DocLogsPanel
            v-if="activeTab === 'logs'"
            :bill-type="billType"
            :bill-id="billId"
            variant="compact"
          />
        </div>
      </el-tab-pane>
    </el-tabs>
  </section>
</template>
