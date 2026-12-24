<script setup lang="ts">
import { hasPerm } from '@/kernel/directives/perm'
/**
 * 销售订单变更表单主体（新建 / 查看共用；专属页面 edit/index.vue 使用）。
 * 后端无更新接口，新建保存成功即创建变更草稿并返回列表；传入 changeId 时按只读详情展示。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  calcDocPricing,
  DocHeaderCard,
  DocKvField,
  DocBodyCard,
  DocColumnSelector,
  useColumnConfig,
  useFieldPerm,
  type DocTotalItem,
} from '@/erp-kit'
import type { MdmItem } from '@/modules/mdm/api'
import {
  createOrderChange,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getOrder,
  getOrderChange,
  listOrders,
  todayStr,
  type SalOrder,
  type SalOrderChange,
  listSalOrgOptions,
} from '../../api'

const props = withDefaults(
  defineProps<{
    /** 可选：查看的变更单 ID（有值时按只读详情展示） */
    changeId?: string
    /** 可选：预选源销售订单 ID（来自 /sal/order-change/edit?orderId=xxx） */
    orderId?: string
    /** 是否只读查看模式 */
    readonly?: boolean
  }>(),
  { changeId: '', orderId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', doc: SalOrderChange): void
  (e: 'loaded', detail: SalOrderChange | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const router = useRouter()
const { canViewSalPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const approvedOrders = ref<SalOrder[]>([])
const mdmItems = ref<MdmItem[]>([])
const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of mdmItems.value) m.set(it.id, it)
  return m
})

interface ChangeFormLine {
  changeType: 'modify' | 'add'
  orderItemId?: string
  itemId: string
  itemLabel: string
  unitId: string
  oldQty: string
  executedQty: string
  newQty: string
  oldPrice: string
  newPrice: string
  oldPriceWithTax: string
  newPriceWithTax: string
  oldTaxRate: string
  newTaxRate: string
  oldExpectedDate: string
  newExpectedDate: string
  oldClosed: boolean
  newClosed: boolean
  remark: string
}

const selectedOrder = ref<SalOrder | null>(null)
const currentDetail = ref<SalOrderChange | null>(null)
const activeTab = ref('items')

const form = reactive({
  orderId: '',
  billDate: todayStr(),
  changeReason: '',
  remark: '',
  items: [] as ChangeFormLine[],
})

let initialSnapshot = ''

function snapshot(): string {
  return JSON.stringify(form)
}

const {
  columns: lineColumns,
  presets: linePresets,
  visibleKeys: lineVisibleKeys,
  activePresetKey: lineActivePreset,
  isVisible: isColVisible,
  applyPreset: applyLinePreset,
  resetColumns: resetLineColumns,
} = useColumnConfig(
  'sal_order_change_form_lines',
  [
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'changeType', label: '变更类型', group: '核心字段', defaultVisible: true },
    { key: 'oldQty', label: '原数量', group: '数量与交期', defaultVisible: true },
    { key: 'newQty', label: '变更后数量', group: '数量与交期', defaultVisible: true },
    { key: 'executedQty', label: '已执行量', group: '数量与交期', defaultVisible: true },
    { key: 'oldPriceWithTax', label: '原含税单价', group: '价格', defaultVisible: true },
    { key: 'newPriceWithTax', label: '新含税单价', group: '价格', defaultVisible: true },
    { key: 'newExpectedDate', label: '新交期', group: '数量与交期', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'changeType', 'oldQty', 'newQty', 'newPriceWithTax'] },
    { key: 'qty', label: '数量交期', keys: ['item', 'changeType', 'oldQty', 'newQty', 'executedQty', 'newExpectedDate'] },
  ],
)

const createPricing = computed(() => {
  try {
    return calcDocPricing({
      taxIncluded: selectedOrder.value?.taxIncluded ?? true,
      exchangeRate: selectedOrder.value?.exchangeRate || '1',
      lines: form.items.map((l) => ({
        qty: l.newQty || '0',
        price: l.newPrice || '0',
        priceWithTax: l.newPriceWithTax || '0',
        taxRate: l.newTaxRate || '0',
        discountRate: '0',
      })),
    })
  } catch {
    return null
  }
})

const createTotals = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '变更行数', value: form.items.length },
    { label: '原总数量', value: formatQty(selectedOrder.value?.totalQty) },
  ]
  if (canViewSalPrice.value && createPricing.value) {
    arr.push(
      { label: '变更后含税总额', value: `¥${formatMoney(createPricing.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
})

async function loadRefs() {
  const [ordRes, orgRes] = await Promise.all([
    hasPerm('sal:order:list')
      ? listOrders({ docStatus: 'approved', page: 1, pageSize: 200 }).catch(() => ({ list: [] as SalOrder[] }))
      : Promise.resolve({ list: [] as SalOrder[] }),
    listSalOrgOptions().catch(() => ({ items: [] })),
  ])
  approvedOrders.value = (ordRes.list || []).filter((o: SalOrder) => !o.closed)
  mdmItems.value = (orgRes?.items || []) as unknown as MdmItem[]
}

async function onSelectOrder(orderId: string) {
  if (!orderId) {
    selectedOrder.value = null
    form.items = []
    return
  }
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getOrder(orderId)
    selectedOrder.value = detail
    form.items = (detail.items || []).map((it) => ({
      changeType: 'modify',
      orderItemId: it.id,
      itemId: it.itemId,
      itemLabel: `${it.itemCode || ''} ${it.itemName || ''}`.trim(),
      unitId: it.unitId || '',
      oldQty: String(it.qty ?? '0'),
      executedQty: String(it.executedQty ?? '0'),
      newQty: String(it.qty ?? '0'),
      oldPrice: String(it.price ?? '0'),
      newPrice: String(it.price ?? '0'),
      oldPriceWithTax: String(it.priceWithTax ?? '0'),
      newPriceWithTax: String(it.priceWithTax ?? '0'),
      oldTaxRate: String(it.taxRate ?? '13'),
      newTaxRate: String(it.taxRate ?? '13'),
      oldExpectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
      newExpectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
      oldClosed: Boolean(it.closed),
      newClosed: Boolean(it.closed),
      remark: it.remark || '',
    }))
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function loadChangeDetail(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getOrderChange(id)
    currentDetail.value = detail
    emit('loaded', detail)
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

function resetForCreate() {
  form.orderId = ''
  form.billDate = todayStr()
  form.changeReason = ''
  form.remark = ''
  form.items = []
  selectedOrder.value = null
  currentDetail.value = null
  activeTab.value = 'items'
  emit('loaded', null)
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
}

function addNewLine() {
  form.items.push({
    changeType: 'add',
    itemId: '',
    itemLabel: '',
    unitId: '',
    oldQty: '0',
    executedQty: '0',
    newQty: '1',
    oldPrice: '0',
    newPrice: '0',
    oldPriceWithTax: '0',
    newPriceWithTax: '0',
    oldTaxRate: '13',
    newTaxRate: '13',
    oldExpectedDate: '',
    newExpectedDate: '',
    oldClosed: false,
    newClosed: false,
    remark: '',
  })
}

function onNewLineItemChange(line: ChangeFormLine) {
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.unitId = info.baseUnitId || ''
  line.itemLabel = `${info.itemCode} ${info.itemName}`
  if (info.refSalPrice && Number(line.newPrice) === 0 && Number(line.newPriceWithTax) === 0) {
    line.newPrice = String(info.refSalPrice)
    line.newPriceWithTax = (Number(info.refSalPrice) * (1 + Number(line.newTaxRate || 0) / 100)).toFixed(4)
  }
}

function changeTypeLabel(t?: string): string {
  if (t === 'add') return '新增'
  if (t === 'cancel') return '取消'
  return '变更'
}

async function save(): Promise<SalOrderChange | null> {
  if (!form.orderId) {
    ElMessage.warning('请选择需要变更的销售订单')
    return null
  }
  if (!form.changeReason.trim()) {
    ElMessage.warning('请填写变更原因')
    return null
  }
  if (!form.items.length) {
    ElMessage.warning('请至少保留一条变更明细')
    return null
  }
  saving.value = true
  try {
    const created = await createOrderChange({
      orderId: form.orderId,
      billDate: `${form.billDate}T00:00:00Z`,
      changeReason: form.changeReason.trim(),
      remark: form.remark.trim(),
      items: form.items.map((l) => ({
        changeType: l.changeType,
        orderItemId: l.orderItemId || undefined,
        itemId: l.itemId,
        unitId: l.unitId,
        newQty: l.newQty,
        newPrice: l.newPrice,
        newPriceWithTax: l.newPriceWithTax,
        newTaxRate: l.newTaxRate,
        newExpectedDate: l.newExpectedDate ? `${l.newExpectedDate}T00:00:00Z` : undefined,
        newClosed: l.newClosed,
        remark: l.remark,
      })),
    })
    ElMessage.success(`销售订单变更单已创建：${created.billNo}`)
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    return created
  } finally {
    saving.value = false
  }
}

async function handleSave(): Promise<boolean> {
  const res = await save()
  if (!res) return false
  emit('saved', res)
  return true
}

function isDirty(): boolean {
  if (props.readonly || props.changeId) return false
  return snapshot() !== initialSnapshot
}

watch(
  form,
  () => {
    emit('dirtyChange', isDirty())
  },
  { deep: true },
)

async function reload() {
  await initByProps()
}

let mountedDone = false

async function initByProps() {
  if (props.changeId) {
    await loadChangeDetail(props.changeId)
    return
  }
  if (!approvedOrders.value.length && !mdmItems.value.length) {
    await loadRefs()
  }
  resetForCreate()
  if (props.orderId) {
    form.orderId = props.orderId
    await onSelectOrder(props.orderId)
    initialSnapshot = snapshot()
  }
}

onMounted(async () => {
  await initByProps()
  mountedDone = true
})

watch(
  () => [props.changeId, props.orderId] as const,
  async ([cid, oid], [oldCid, oldOid]) => {
    if (!mountedDone || (cid === oldCid && oid === oldOid)) return
    await initByProps()
  },
)

defineExpose({ handleSave, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <DocHeaderCard :audit-doc="currentDetail">
      <template v-if="readonly && currentDetail">
        <DocKvField label="变更单号" readonly mono :value="currentDetail.billNo" />
        <DocKvField label="原销售订单" readonly mono :value="currentDetail.orderBillNo">
          <template #view>
            <el-link
              type="primary"
              @click="router.push({ path: '/sal/order/edit', query: { id: currentDetail.orderId, mode: 'view' } })"
            >
              {{ currentDetail.orderBillNo }}
            </el-link>
          </template>
        </DocKvField>
        <DocKvField label="客户" readonly :value="currentDetail.customerName" />
        <DocKvField label="变更次序" readonly :value="`第 ${currentDetail.changeSeq} 次`" />
        <DocKvField label="变更日期" readonly mono :value="formatDate(currentDetail.billDate)" />
        <DocKvField
          label="数量变化"
          readonly
          mono
          :value="`${formatQty(currentDetail.oldTotalQty)} → ${formatQty(currentDetail.newTotalQty)}`"
        />
        <DocKvField
          v-if="canViewSalPrice"
          label="含税总额变化"
          readonly
          mono
          :value="`¥${formatMoney(currentDetail.oldAmountWithTax)} → ¥${formatMoney(currentDetail.newAmountWithTax)}`"
        />
        <DocKvField label="变更原因" readonly :span="canViewSalPrice ? 2 : 3" :value="currentDetail.changeReason" />
        <DocKvField label="变更备注" readonly :span="2" :value="currentDetail.remark" />
      </template>
      <template v-else>
        <DocKvField label="原销售订单" required>
          <el-select v-model="form.orderId" filterable placeholder="选择已审核未关闭的销售订单" style="width: 100%" @change="onSelectOrder">
            <el-option v-for="o in approvedOrders" :key="o.id" :label="`${o.billNo} (${o.customerName || ''})`" :value="o.id" />
          </el-select>
        </DocKvField>
        <DocKvField label="变更日期">
          <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </DocKvField>
        <DocKvField label="客户" readonly locked :value="selectedOrder?.customerName" />
        <DocKvField label="原含税总额" readonly locked mono :value="selectedOrder ? `¥${formatMoney(selectedOrder.totalAmountWithTax)}` : '—'" />
        <DocKvField label="变更原因" required :span="2">
          <el-input v-model="form.changeReason" placeholder="如：客户追加数量 / 调整交期" />
        </DocKvField>
        <DocKvField label="变更备注" :span="2">
          <el-input v-model="form.remark" placeholder="备注说明" />
        </DocKvField>
      </template>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="sal_order_change"
      :bill-id="currentDetail?.id"
      :bill-no="currentDetail?.billNo"
      :readonly="readonly"
      items-label="变更明细"
      :items-count="readonly ? (currentDetail?.items?.length || 0) : form.items.length"
    >
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-2">
          <span v-if="!readonly" class="text-xs text-slate-400">变更单审核后即生效且不支持反审核</span>
        </div>
        <div class="ml-auto flex items-center gap-2">
          <el-button v-if="!readonly" size="small" class="!border-dashed" @click="addNewLine">+ 新增明细行</el-button>
          <DocColumnSelector
            v-model="lineVisibleKeys"
            compact
            :columns="lineColumns"
            :presets="linePresets"
            :active-preset="lineActivePreset"
            @apply-preset="applyLinePreset"
            @reset="resetLineColumns"
          />
        </div>
      </template>

      <el-table v-if="readonly && currentDetail" :data="currentDetail.items || []" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column prop="lineNo" label="#" width="46" fixed="left" align="center" />
        <el-table-column label="类型" width="80" align="center">
          <template #default="{ row }">
            <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">{{ changeTypeLabel(row.changeType) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="物料" min-width="180">
          <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column v-if="isColVisible('oldQty')" label="原数量" width="95" align="right">
          <template #default="{ row }"><span class="tabular-nums text-gray-500">{{ row.changeType === 'add' ? '—' : formatQty(row.oldQty) }}</span></template>
        </el-table-column>
        <el-table-column label="新数量" width="95" align="right">
          <template #default="{ row }"><span class="tabular-nums font-semibold">{{ formatQty(row.newQty) }}</span></template>
        </el-table-column>
        <el-table-column v-if="isColVisible('executedQty')" label="已执行量" width="90" align="right">
          <template #default="{ row }">{{ formatQty(row.executedQty) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('oldPriceWithTax')" label="原含税单价" width="115" align="right">
          <template #default="{ row }">{{ row.changeType === 'add' ? '—' : formatPrice(row.oldPriceWithTax) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('newPriceWithTax')" label="新含税单价" width="115" align="right">
          <template #default="{ row }">{{ formatPrice(row.newPriceWithTax) }}</template>
        </el-table-column>
        <el-table-column label="税率变化" width="105" align="right">
          <template #default="{ row }">{{ row.oldTaxRate }}% → {{ row.newTaxRate }}%</template>
        </el-table-column>
        <el-table-column v-if="isColVisible('newExpectedDate')" label="交期变化" width="175" align="center">
          <template #default="{ row }">{{ row.oldExpectedDate || '—' }} → {{ row.newExpectedDate || '—' }}</template>
        </el-table-column>
        <el-table-column label="终止变化" width="110" align="center">
          <template #default="{ row }">{{ row.oldClosed ? '终止' : '正常' }} → {{ row.newClosed ? '终止' : '正常' }}</template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" prop="remark" label="行备注" min-width="110" />
      </el-table>

      <el-table v-else :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column type="index" label="#" width="46" fixed="left" align="center" />
        <el-table-column label="变更类型" width="90" align="center">
          <template #default="{ row }">
            <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">
              {{ changeTypeLabel(row.changeType) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="物料" min-width="200">
          <template #default="{ row }">
            <el-select
              v-if="row.changeType === 'add'"
              v-model="row.itemId"
              filterable
              placeholder="选择新增物料"
              size="small"
              style="width: 100%"
              @change="onNewLineItemChange(row)"
            >
              <el-option v-for="it in mdmItems" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
            <span v-else>{{ row.itemLabel }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('oldQty')" label="原数量" width="95" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-gray-500">{{ row.changeType === 'add' ? '—' : formatQty(row.oldQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="变更后数量" width="110" align="right">
          <template #default="{ row }">
            <el-input v-model="row.newQty" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('executedQty')" label="已执行量" width="90" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatQty(row.executedQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('oldPriceWithTax')" label="原含税单价" width="115" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-gray-500">{{ row.changeType === 'add' ? '—' : formatPrice(row.oldPriceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" label="新未税单价" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="selectedOrder && !selectedOrder.taxIncluded" v-model="row.newPrice" size="small" />
            <span v-else class="tabular-nums text-gray-600">{{ formatPrice(createPricing?.lines[$index]?.price ?? row.newPrice) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('newPriceWithTax')" label="新含税单价" width="120" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!selectedOrder || selectedOrder.taxIncluded" v-model="row.newPriceWithTax" size="small" />
            <span v-else class="tabular-nums text-gray-600">{{ formatPrice(createPricing?.lines[$index]?.priceWithTax ?? row.newPriceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="新税率%" width="90" align="right">
          <template #default="{ row }">
            <el-input v-model="row.newTaxRate" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('newExpectedDate')" label="新交期" width="135">
          <template #default="{ row }">
            <el-date-picker v-model="row.newExpectedDate" type="date" value-format="YYYY-MM-DD" size="small" style="width: 100%" />
          </template>
        </el-table-column>
        <el-table-column label="行终止" width="80" align="center">
          <template #default="{ row }">
            <el-switch v-model="row.newClosed" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="120">
          <template #default="{ row }">
            <el-input v-model="row.remark" size="small" />
          </template>
        </el-table-column>
        <el-table-column label="操作" width="55" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>共 <strong class="font-semibold text-slate-900">{{ readonly ? (currentDetail?.items?.length || 0) : form.items.length }}</strong> 行明细</span>
      </template>

      <template v-if="!readonly" #footer-right>
        <span
          v-for="(item, idx) in createTotals"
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
