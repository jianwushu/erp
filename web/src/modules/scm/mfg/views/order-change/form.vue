<script setup lang="ts">
/**
 * 生产订单变更单表单主体（新建 / 查看共用，专属页面 edit/index.vue 使用）。
 * 变更单仅支持新建草稿与只读查看，审核生效后不可反审核。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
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
} from '../../api'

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
    { key: 'changeType', label: '变更类型', group: '核心差异', locked: true },
    { key: 'item', label: '子件物料', group: '核心差异', locked: true },
    { key: 'qtyDiff', label: '需求量变化', group: '核心差异', locked: true },
    { key: 'issuedQty', label: '已领料量', group: '执行情况', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'core', label: '核心差异', keys: ['changeType', 'item', 'qtyDiff'] },
    { key: 'exec', label: '含执行情况', keys: ['changeType', 'item', 'qtyDiff', 'issuedQty', 'remark'] },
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
  const arr: DocTotalItem[] = [{ label: '变更行数', value: form.items.length }]
  if (selectedOrder.value) {
    arr.push({
      label: '计划产量变化',
      value: `${formatQty(selectedOrder.value.planQty)} → ${formatQty(form.newPlanQty || '0')}`,
      highlight: true,
    })
  } else {
    arr.push({ label: '新计划产量', value: formatQty(form.newPlanQty || '0'), highlight: true })
  }
  return arr
})

const detailTotals = computed<DocTotalItem[]>(() => {
  if (!currentDetail.value) return []
  return [
    { label: '变更行数', value: currentDetail.value.items?.length || 0 },
    {
      label: '计划产量变化',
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
    ElMessage.warning('请选择原生产订单')
    return false
  }
  if (!form.changeReason.trim()) {
    ElMessage.warning('请填写变更原因')
    return false
  }
  if (!form.items.length) {
    ElMessage.warning('请至少保留一条变更明细')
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
    ElMessage.success('生产订单变更单已创建')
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
        <DocKvField label="原生产订单" readonly mono :value="currentDetail.orderBillNo">
          <template #view>
            <el-link
              type="primary"
              @click="router.push({ path: '/mfg/order/edit', query: { id: currentDetail.orderId, mode: 'view' } })"
            >
              {{ currentDetail.orderBillNo }}
            </el-link>
          </template>
        </DocKvField>
        <DocKvField label="产成品" readonly :value="`${currentDetail.itemCode || ''} ${currentDetail.itemName || ''}`.trim()" />
        <DocKvField label="变更日期" readonly mono :value="formatDate(currentDetail.billDate)" />
        <DocKvField label="变更次序" readonly :value="`第 ${currentDetail.changeSeq} 次`" />

        <DocKvField
          label="计划产量变化"
          readonly
          mono
          :value="`${formatQty(currentDetail.oldPlanQty)} → ${formatQty(currentDetail.newPlanQty)}`"
        />
        <DocKvField
          label="计划开工变化"
          readonly
          mono
          :value="`${formatDate(currentDetail.oldPlanStartDate)} → ${formatDate(currentDetail.newPlanStartDate)}`"
        />
        <DocKvField
          label="计划完工变化"
          readonly
          mono
          :value="`${formatDate(currentDetail.oldPlanEndDate)} → ${formatDate(currentDetail.newPlanEndDate)}`"
        />
        <DocKvField label="已完工" readonly num :value="formatQty(currentDetail.completedQty)" />

        <DocKvField label="变更原因" readonly :span="2" :value="currentDetail.changeReason" />
        <DocKvField label="变更备注" readonly :span="2" :value="currentDetail.remark" />
      </template>
      <template v-else>
        <DocKvField label="原生产订单" required :readonly="false" :value="orderViewLabel">
          <el-select
            v-model="form.orderId"
            filterable
            placeholder="选择执行中工单"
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
        <DocKvField label="变更日期" :readonly="false">
          <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </DocKvField>
        <DocKvField label="新计划产量" required :readonly="false">
          <el-input v-model="form.newPlanQty" :placeholder="`>= 已完工 ${selectedOrder?.completedQty || 0}`" />
        </DocKvField>
        <DocKvField label="新计划开工" :readonly="false">
          <el-date-picker v-model="form.newPlanStartDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </DocKvField>
        <DocKvField label="新计划完工" :readonly="false">
          <el-date-picker v-model="form.newPlanEndDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </DocKvField>
        <DocKvField label="变更原因" required :span="2" :readonly="false">
          <el-input v-model="form.changeReason" placeholder="如：客户加急改产 / 工程变更 BOM" />
        </DocKvField>
        <DocKvField label="变更备注" :readonly="false">
          <el-input v-model="form.remark" placeholder="补充变更说明" />
        </DocKvField>
      </template>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="mfg_order_change"
      :bill-id="currentDetail?.id"
      :bill-no="currentDetail?.billNo"
      :readonly="isView"
      :items-label="isView ? '变更明细对比' : '用料变更明细'"
      :items-count="isView ? (currentDetail?.items?.length || 0) : form.items.length"
    >
      <template #toolbar>
        <template v-if="isView">
          <span class="text-xs text-gray-500">注：变更单审核生效后不可反审核，如需恢复请发起新的反向变更单</span>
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
          <span class="text-xs text-gray-500">
            支持新增 / 修改；新需求量不得小于已领料量，审核生效后原子更新原工单产量与 BOM
          </span>
          <el-button v-if="form.orderId" size="small" class="!border-dashed" @click="addNewBomLine">
            + 新增用料行
          </el-button>
        </template>
      </template>

      <el-table v-if="isView" :data="currentDetail?.items || []" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column prop="lineNo" label="#" width="46" fixed="left" align="center" />
        <el-table-column v-if="isDetailColVisible('changeType')" label="类型" width="75" align="center">
          <template #default="{ row }">
            <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">
              {{ row.changeType === 'add' ? '新增' : '修改' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column v-if="isDetailColVisible('item')" label="子件物料" min-width="190">
          <template #default="{ row }">{{ row.childItemCode }} {{ row.childItemName }}</template>
        </el-table-column>
        <el-table-column v-if="isDetailColVisible('qtyDiff')" label="需求量变化" width="150" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">
              {{ formatQty(row.oldRequiredQty) }} → <b>{{ formatQty(row.newRequiredQty) }}</b>
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="isDetailColVisible('issuedQty')" prop="issuedQty" label="已领料量" width="95" align="right" />
        <el-table-column v-if="isDetailColVisible('remark')" prop="remark" label="行备注" min-width="140" />
      </el-table>

      <el-table v-else :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%" empty-text="请选择原生产订单">
        <el-table-column label="类型" width="75" align="center">
          <template #default="{ row }">
            <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">
              {{ row.changeType === 'add' ? '新增' : '修改' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="子件物料" min-width="200">
          <template #default="{ row }">
            <span v-if="row.changeType === 'modify'">{{ row.itemLabel }}</span>
            <el-select
              v-else
              v-model="row.childItemId"
              filterable
              placeholder="选择物料"
              size="small"
              style="width: 100%"
              @change="onNewItemChange(row)"
            >
              <el-option v-for="it in mdmItems" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="原需求 / 已领料" width="140" align="right">
          <template #default="{ row }">{{ formatQty(row.oldRequiredQty) }} / {{ formatQty(row.issuedQty) }}</template>
        </el-table-column>
        <el-table-column label="新需求量" width="120">
          <template #default="{ row }"><el-input v-model="row.newRequiredQty" size="small" /></template>
        </el-table-column>
        <el-table-column label="备注" min-width="140">
          <template #default="{ row }"><el-input v-model="row.remark" size="small" /></template>
        </el-table-column>
        <el-table-column label="操作" width="55" align="center" fixed="right">
          <template #default="{ row, $index }">
            <el-button v-if="row.changeType === 'add'" link type="danger" @click="form.items.splice($index, 1)">删</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>共 <strong class="font-semibold text-slate-900">{{ isView ? (currentDetail?.items?.length || 0) : form.items.length }}</strong> 行明细</span>
      </template>

      <template #footer-right>
        <span
          v-for="(item, idx) in (isView ? detailTotals : createTotals).filter((x) => x.label !== '变更行数')"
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
