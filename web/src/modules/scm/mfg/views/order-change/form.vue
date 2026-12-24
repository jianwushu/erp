<script setup lang="ts">
/**
 * 生产订单变更单表单主体（新建 / 查看共用，专属页面 edit/index.vue 使用）。
 * 变更单仅支持新建草稿与只读查看，审核生效后不可反审核。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import {
  DocHeaderCard,
  DocKvField,
  DocBodyCard,
  DocColumnSelector,
  useColumnConfig,
  type DocTotalItem,
} from '@/erp-kit'
import {
  createMfgOrderChange,
  formatDate,
  formatQty,
  getMfgOrder,
  getMfgOrderChange,
  listMfgOrderOptions,
  listMfgOrgOptions,
  todayStr,
  type MfgItemOption,
  type MfgOrderChange,
  type MfgOrderDetailResp,
  type MfgOrderView,
} from '@/modules/scm/mfg/api'

const props = withDefaults(
  defineProps<{
    /** 空表示新建，否则为变更单 ID（仅只读查看） */
    docId?: string
    /** 只读查看模式 */
    readonly?: boolean
    /** 从生产订单跳转过来时的预填工单 ID */
    prefillMoId?: string
  }>(),
  { docId: '', readonly: false, prefillMoId: '' },
)

const emit = defineEmits<{
  (e: 'saved', doc: MfgOrderChange | null): void
  (e: 'loaded', doc: MfgOrderChange | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const router = useRouter()
const { t } = useI18n()

const isView = computed(() => props.readonly || Boolean(props.docId))

// ==================== 引用选项 ====================

const approvedOrders = ref<MfgOrderView[]>([])
const mdmItems = ref<MfgItemOption[]>([])
let refsLoaded = false

const itemMap = computed(() => {
  const m = new Map<string, MfgItemOption>()
  for (const it of mdmItems.value) m.set(it.id, it)
  return m
})

async function ensureRefs() {
  if (refsLoaded) return
  const [ordRes, orgRes] = await Promise.all([
    listMfgOrderOptions().then((list) => ({ list: list as unknown as MfgOrderView[] })).catch(() => ({ list: [] as MfgOrderView[] })),
    listMfgOrgOptions().catch(() => ({ users: [], depts: [], items: [], warehouses: [], locations: [] })),
  ])
  approvedOrders.value = (ordRes.list || []).filter(
    (o) => !o.closed && o.mfgStatus !== 'finished' && o.mfgStatus !== 'closed',
  )
  mdmItems.value = orgRes.items || []
  refsLoaded = true
}

// ==================== 详情列筛选配置 ====================

const {
  columns: detailColumns,
  presets: detailPresets,
  visibleKeys: detailVisibleKeys,
  activePresetKey: detailActivePreset,
  isVisible: isDetailColVisible,
  applyPreset: applyDetailPreset,
  resetColumns: resetDetailColumns,
} = useColumnConfig(
  'mfg_order_change_detail_lines',
  [
    { key: 'changeType', get label() { return t('mfg.orderChange.columns.changeType') }, get group() { return t('mfg.common.columnGroups.coreDiff') }, locked: true },
    { key: 'item', get label() { return t('mfg.common.fields.childItem') }, get group() { return t('mfg.common.columnGroups.coreDiff') }, locked: true },
    { key: 'qtyDiff', get label() { return t('mfg.orderChange.columns.qtyDiff') }, get group() { return t('mfg.common.columnGroups.coreDiff') }, locked: true },
    { key: 'issuedQty', get label() { return t('mfg.orderChange.columns.issuedQty') }, get group() { return t('mfg.common.columnGroups.execStatus') }, defaultVisible: true },
    { key: 'remark', get label() { return t('mfg.common.fields.lineRemark') }, get group() { return t('mfg.common.columnGroups.other') }, defaultVisible: false },
  ],
  [
    { key: 'all', get label() { return t('mfg.common.presets.all') }, keys: '*' },
    { key: 'core', get label() { return t('mfg.common.presets.coreDiff') }, keys: ['changeType', 'item', 'qtyDiff'] },
    { key: 'exec', get label() { return t('mfg.common.presets.withExec') }, keys: ['changeType', 'item', 'qtyDiff', 'issuedQty', 'remark'] },
  ],
)

// ==================== 表单与详情状态 ====================

interface ChangeBomLine {
  changeType: 'modify' | 'add'
  orderBomId?: string
  childItemId: string
  itemLabel: string
  unitId: string
  oldRequiredQty: string
  issuedQty: string
  newRequiredQty: string
  remark: string
}

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')
const selectedOrder = ref<MfgOrderDetailResp | null>(null)
const currentDetail = ref<MfgOrderChange | null>(null)

const form = reactive({
  orderId: '',
  billDate: todayStr(),
  changeReason: '',
  newPlanQty: '1',
  newPlanStartDate: '',
  newPlanEndDate: '',
  remark: '',
  items: [] as ChangeBomLine[],
})

let initialSnapshot = ''
function snapshot(): string {
  return JSON.stringify(form)
}

const createTotals = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [{ label: t('mfg.orderChange.body.lineCountLabel'), value: form.items.length }]
  if (selectedOrder.value) {
    arr.push({
      label: t('mfg.orderChange.columns.planQtyDiff'),
      value: `${formatQty(selectedOrder.value.planQty)} → ${formatQty(form.newPlanQty || '0')}`,
      highlight: true,
    })
  } else {
    arr.push({ label: t('mfg.orderChange.header.newPlanQty'), value: formatQty(form.newPlanQty || '0'), highlight: true })
  }
  return arr
})

const detailTotals = computed<DocTotalItem[]>(() => {
  if (!currentDetail.value) return []
  return [
    { label: t('mfg.orderChange.body.lineCountLabel'), value: currentDetail.value.items?.length || 0 },
    {
      label: t('mfg.orderChange.columns.planQtyDiff'),
      value: `${formatQty(currentDetail.value.oldPlanQty)} → ${formatQty(currentDetail.value.newPlanQty)}`,
      highlight: true,
    },
  ]
})

async function onSelectOrder(orderId: string) {
  if (!orderId) {
    selectedOrder.value = null
    form.items = []
    return
  }
  const detail = await getMfgOrder(orderId)
  selectedOrder.value = detail
  form.newPlanQty = String(detail.planQty || '1')
  form.newPlanStartDate = detail.planStartDate ? detail.planStartDate.slice(0, 10) : ''
  form.newPlanEndDate = detail.planEndDate ? detail.planEndDate.slice(0, 10) : ''
  form.items = (detail.boms || []).map((b) => ({
    changeType: 'modify',
    orderBomId: b.id,
    childItemId: b.childItemId,
    itemLabel: `${b.itemCode || ''} ${b.itemName || ''}`.trim(),
    unitId: b.unitId || '',
    oldRequiredQty: String(b.requiredQty || '0'),
    issuedQty: String(b.issuedQty || '0'),
    newRequiredQty: String(b.requiredQty || '0'),
    remark: '',
  }))
}

async function resetForCreate() {
  currentDetail.value = null
  selectedOrder.value = null
  activeTab.value = 'items'
  Object.assign(form, {
    orderId: props.prefillMoId || '',
    billDate: todayStr(),
    changeReason: '',
    newPlanQty: '1',
    newPlanStartDate: '',
    newPlanEndDate: '',
    remark: '',
    items: [],
  })
  if (props.prefillMoId) {
    loading.value = true
    emit('loading', true)
    try {
      await onSelectOrder(props.prefillMoId)
    } finally {
      loading.value = false
      emit('loading', false)
    }
  }
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
  emit('loaded', null)
}

async function loadDetail(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    currentDetail.value = await getMfgOrderChange(id)
    emit('loaded', currentDetail.value)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function init() {
  await ensureRefs()
  if (props.docId) {
    await loadDetail(props.docId)
  } else {
    await resetForCreate()
  }
}

onMounted(() => {
  void init()
})

watch(
  () => props.docId,
  (id, prev) => {
    if (id === prev) return
    if (id) {
      void loadDetail(id)
    } else {
      void resetForCreate()
    }
  },
)

watch(
  () => props.prefillMoId,
  (moId, prev) => {
    if (moId === prev || props.docId || !moId) return
    form.orderId = moId
    void onSelectOrder(moId)
  },
)

function addNewBomLine() {
  form.items.push({
    changeType: 'add',
    childItemId: '',
    itemLabel: '',
    unitId: '',
    oldRequiredQty: '0',
    issuedQty: '0',
    newRequiredQty: '1',
    remark: '',
  })
}

function onNewItemChange(line: ChangeBomLine) {
  const info = itemMap.value.get(line.childItemId)
  if (!info) return
  line.unitId = info.baseUnitId
  line.itemLabel = `${info.itemCode} ${info.itemName}`
}

async function handleSave(): Promise<boolean> {
  if (isView.value) return false
  if (!form.orderId) {
    ElMessage.warning(t('mfg.orderChange.messages.selectOrder'))
    return false
  }
  if (!form.changeReason.trim()) {
    ElMessage.warning(t('mfg.orderChange.messages.reasonRequired'))
    return false
  }
  if (!form.items.length) {
    ElMessage.warning(t('mfg.orderChange.messages.atLeastOneLine'))
    return false
  }
  saving.value = true
  try {
    const res = await createMfgOrderChange({
      orderId: form.orderId,
      billDate: `${form.billDate}T00:00:00Z`,
      changeReason: form.changeReason.trim(),
      newPlanQty: form.newPlanQty,
      newPlanStartDate: form.newPlanStartDate ? `${form.newPlanStartDate}T00:00:00Z` : undefined,
      newPlanEndDate: form.newPlanEndDate ? `${form.newPlanEndDate}T00:00:00Z` : undefined,
      remark: form.remark.trim(),
      items: form.items.map((l) => ({
        changeType: l.changeType,
        orderBomId: l.orderBomId || undefined,
        childItemId: l.childItemId,
        unitId: l.unitId,
        newRequiredQty: l.newRequiredQty,
        remark: l.remark,
      })),
    })
    ElMessage.success(t('mfg.orderChange.messages.created'))
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    emit('saved', res)
    return true
  } finally {
    saving.value = false
  }
}

function isDirty(): boolean {
  if (isView.value) return false
  return snapshot() !== initialSnapshot
}

watch(
  form,
  () => {
    emit('dirtyChange', isDirty())
  },
  { deep: true },
)

const orderViewLabel = computed(() => {
  if (currentDetail.value?.orderBillNo) return currentDetail.value.orderBillNo
  const o = approvedOrders.value.find((x) => x.id === form.orderId)
  return o ? `${o.billNo} (${o.itemName || ''})` : ''
})

async function reload() {
  if (props.docId) {
    await loadDetail(props.docId)
  }
}

defineExpose({ handleSave, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <DocHeaderCard :audit-doc="currentDetail">
      <template v-if="isView && currentDetail">
        <DocKvField :label="t('mfg.orderChange.columns.orderBillNo')" readonly mono :value="currentDetail.orderBillNo">
          <template #view>
            <el-link
              type="primary"
              @click="router.push({ path: '/mfg/order/edit', query: { id: currentDetail.orderId, mode: 'view' } })"
            >
              {{ currentDetail.orderBillNo }}
            </el-link>
          </template>
        </DocKvField>
        <DocKvField :label="t('mfg.orderChange.columns.item')" readonly :value="`${currentDetail.itemCode || ''} ${currentDetail.itemName || ''}`.trim()" />
        <DocKvField :label="t('mfg.orderChange.columns.billDate')" readonly mono :value="formatDate(currentDetail.billDate)" />
        <DocKvField :label="t('mfg.orderChange.columns.changeSeq')" readonly :value="t('mfg.orderChange.changeSeqCell', { seq: currentDetail.changeSeq })" />

        <DocKvField
          :label="t('mfg.orderChange.columns.planQtyDiff')"
          readonly
          mono
          :value="`${formatQty(currentDetail.oldPlanQty)} → ${formatQty(currentDetail.newPlanQty)}`"
        />
        <DocKvField
          :label="t('mfg.orderChange.header.planStartDiff')"
          readonly
          mono
          :value="`${formatDate(currentDetail.oldPlanStartDate)} → ${formatDate(currentDetail.newPlanStartDate)}`"
        />
        <DocKvField
          :label="t('mfg.orderChange.header.planEndDiff')"
          readonly
          mono
          :value="`${formatDate(currentDetail.oldPlanEndDate)} → ${formatDate(currentDetail.newPlanEndDate)}`"
        />
        <DocKvField :label="t('mfg.orderChange.header.completedQty')" readonly num :value="formatQty(currentDetail.completedQty)" />

        <DocKvField :label="t('mfg.orderChange.columns.changeReason')" readonly :span="2" :value="currentDetail.changeReason" />
        <DocKvField :label="t('mfg.orderChange.header.changeRemark')" readonly :span="2" :value="currentDetail.remark" />
      </template>
      <template v-else>
        <DocKvField :label="t('mfg.orderChange.columns.orderBillNo')" required :readonly="false" :value="orderViewLabel">
          <el-select
            v-model="form.orderId"
            filterable
            :placeholder="t('mfg.orderChange.header.selectOrderPlaceholder')"
            style="width: 100%"
            @change="onSelectOrder"
          >
            <el-option
              v-for="o in approvedOrders"
              :key="o.id"
              :label="`${o.billNo} (${o.itemName || ''})`"
              :value="o.id"
            />
          </el-select>
        </DocKvField>
        <DocKvField :label="t('mfg.orderChange.columns.billDate')" :readonly="false">
          <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </DocKvField>
        <DocKvField :label="t('mfg.orderChange.header.newPlanQty')" required :readonly="false">
          <el-input v-model="form.newPlanQty" :placeholder="t('mfg.orderChange.header.newPlanQtyPlaceholder', { qty: selectedOrder?.completedQty || 0 })" />
        </DocKvField>
        <DocKvField :label="t('mfg.orderChange.header.newPlanStartDate')" :readonly="false">
          <el-date-picker v-model="form.newPlanStartDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </DocKvField>
        <DocKvField :label="t('mfg.orderChange.header.newPlanEndDate')" :readonly="false">
          <el-date-picker v-model="form.newPlanEndDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </DocKvField>
        <DocKvField :label="t('mfg.orderChange.columns.changeReason')" required :span="2" :readonly="false">
          <el-input v-model="form.changeReason" :placeholder="t('mfg.orderChange.header.changeReasonPlaceholder')" />
        </DocKvField>
        <DocKvField :label="t('mfg.orderChange.header.changeRemark')" :readonly="false">
          <el-input v-model="form.remark" :placeholder="t('mfg.orderChange.header.changeRemarkPlaceholder')" />
        </DocKvField>
      </template>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="mfg_order_change"
      :bill-id="currentDetail?.id"
      :bill-no="currentDetail?.billNo"
      :readonly="isView"
      :items-label="isView ? t('mfg.orderChange.body.viewItemsTab') : t('mfg.orderChange.body.editItemsTab')"
      :items-count="isView ? (currentDetail?.items?.length || 0) : form.items.length"
    >
      <template #toolbar>
        <template v-if="isView">
          <DocColumnSelector
            v-model="detailVisibleKeys"
            compact
            :columns="detailColumns"
            :presets="detailPresets"
            :active-preset="detailActivePreset"
            @apply-preset="applyDetailPreset"
            @reset="resetDetailColumns"
          />
        </template>
        <template v-else>
          <el-button v-if="form.orderId" size="small" class="!border-dashed" @click="addNewBomLine">
            {{ t('mfg.orderChange.body.addBomLineBtn') }}
          </el-button>
        </template>
      </template>

      <el-table v-if="isView" :data="currentDetail?.items || []" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column prop="lineNo" label="#" width="46" fixed="left" align="center" />
        <el-table-column v-if="isDetailColVisible('changeType')" :label="t('mfg.orderChange.columns.changeTypeShort')" width="75" align="center">
          <template #default="{ row }">
            <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">
              {{ row.changeType === 'add' ? t('mfg.orderChange.changeType.add') : t('mfg.orderChange.changeType.modify') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column v-if="isDetailColVisible('item')" :label="t('mfg.common.fields.childItem')" min-width="190">
          <template #default="{ row }">{{ row.childItemCode }} {{ row.childItemName }}</template>
        </el-table-column>
        <el-table-column v-if="isDetailColVisible('qtyDiff')" :label="t('mfg.orderChange.columns.qtyDiff')" width="150" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">
              {{ formatQty(row.oldRequiredQty) }} → <b>{{ formatQty(row.newRequiredQty) }}</b>
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="isDetailColVisible('issuedQty')" prop="issuedQty" :label="t('mfg.orderChange.columns.issuedQty')" width="95" align="right" />
        <el-table-column v-if="isDetailColVisible('remark')" prop="remark" :label="t('mfg.common.fields.lineRemark')" min-width="140" />
      </el-table>

      <el-table v-else :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%" :empty-text="t('mfg.orderChange.body.emptySelectOrder')">
        <el-table-column :label="t('mfg.orderChange.columns.changeTypeShort')" width="75" align="center">
          <template #default="{ row }">
            <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">
              {{ row.changeType === 'add' ? t('mfg.orderChange.changeType.add') : t('mfg.orderChange.changeType.modify') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('mfg.common.fields.childItem')" min-width="200">
          <template #default="{ row }">
            <span v-if="row.changeType === 'modify'">{{ row.itemLabel }}</span>
            <el-select
              v-else
              v-model="row.childItemId"
              filterable
              :placeholder="t('mfg.orderChange.body.selectItemPlaceholder')"
              size="small"
              style="width: 100%"
              @change="onNewItemChange(row)"
            >
              <el-option v-for="it in mdmItems" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column :label="t('mfg.orderChange.columns.oldVsIssued')" width="140" align="right">
          <template #default="{ row }">{{ formatQty(row.oldRequiredQty) }} / {{ formatQty(row.issuedQty) }}</template>
        </el-table-column>
        <el-table-column :label="t('mfg.orderChange.columns.newRequiredQty')" width="120">
          <template #default="{ row }"><el-input v-model="row.newRequiredQty" size="small" /></template>
        </el-table-column>
        <el-table-column :label="t('mfg.common.fields.remark')" min-width="140">
          <template #default="{ row }"><el-input v-model="row.remark" size="small" /></template>
        </el-table-column>
        <el-table-column :label="t('mfg.common.fields.operation')" width="55" align="center" fixed="right">
          <template #default="{ row, $index }">
            <el-button v-if="row.changeType === 'add'" link type="danger" @click="form.items.splice($index, 1)">{{ t('mfg.common.actions.removeShort') }}</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>
          {{ t('mfg.common.footer.totalLinesPrefix') }}<strong class="font-semibold text-slate-900">{{ isView ? (currentDetail?.items?.length || 0) : form.items.length }}</strong>{{ t('mfg.common.footer.totalLinesSuffix') }}
        </span>
      </template>

      <template #footer-right>
        <span
          v-for="(item, idx) in (isView ? detailTotals : createTotals).filter((x) => x.label !== t('mfg.orderChange.body.lineCountLabel'))"
          :key="idx"
          class="erp-summary-item"
          :class="{ 'is-total': item.highlight }"
        >
          {{ item.label }}<strong>{{ item.value }}</strong>
        </span>
      </template>
    </DocBodyCard>
  </div>
</template>

<style scoped>
.erp-doc-body-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
</style>
