<script setup lang="ts">
import { hasPerm } from '@/kernel/directives/perm'
/**
 * 采购订单变更单表单主体（新建 / 查看共用，供 edit/index.vue 挂载）。
 * 变更单仅支持新建与查看（无编辑接口）；有 docId 时一律以只读详情态展示。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  DocAttachmentsPanel,
  DocAuditInfo,
  DocColumnSelector,
  DocLogsPanel,
  DocTraceGraph,
  ERP_FIELD_PERMS,
  useColumnConfig,
  useFieldPerm,
  type DocTotalItem,
} from '@/erp-kit'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  createOrderChange,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getOrder,
  getOrderChange,
  listOrders,
  lookupBestPrice,
  submitOrderChange,
  todayStr,
  type PurOrder,
  type PurOrderChange,
  listPurOrgOptions,
} from '../../api'

const props = withDefaults(
  defineProps<{
    docId?: string
    readonly?: boolean
    prefillOrderId?: string
  }>(),
  { docId: '', readonly: false, prefillOrderId: '' },
)

const emit = defineEmits<{
  (e: 'saved', doc: PurOrderChange): void
  (e: 'loaded', doc: PurOrderChange | null): void
  (e: 'loading', v: boolean): void
}>()

const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const refsLoaded = ref(false)
const activeTab = ref('items')

const approvedOrders = ref<PurOrder[]>([])
const mdmItems = ref<MdmItem[]>([])
const currentDetail = ref<PurOrderChange | null>(null)
const selectedOrder = ref<PurOrder | null>(null)

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of mdmItems.value) m.set(it.id, it)
  return m
})

const isViewMode = computed(() => Boolean(props.docId) || props.readonly)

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
  'pur_order_change_detail_lines',
  [
    { key: 'changeType', label: '变更类型', group: '核心差异', locked: true },
    { key: 'item', label: '物料', group: '核心差异', locked: true },
    { key: 'qtyDiff', label: '数量变化', group: '核心差异', locked: true },
    { key: 'executedQty', label: '已执行量', group: '执行与交付', defaultVisible: true },
    { key: 'priceDiff', label: '未税单价变化', group: '价格财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'priceTaxDiff', label: '含税单价变化', group: '价格财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'dateDiff', label: '交期变化', group: '执行与交付', defaultVisible: true },
    { key: 'bizStatus', label: '业务状态变化', group: '执行与交付', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'core', label: '核心差异', keys: ['changeType', 'item', 'qtyDiff', 'priceTaxDiff', 'bizStatus'] },
    { key: 'price', label: '价格财务', keys: ['changeType', 'item', 'qtyDiff', 'priceDiff', 'priceTaxDiff'] },
    { key: 'delivery', label: '执行交期', keys: ['changeType', 'item', 'qtyDiff', 'executedQty', 'dateDiff', 'bizStatus'] },
  ],
)

// ==================== 新建表单状态 ====================

interface ChangeFormLine {
  changeType: 'modify' | 'add' | 'cancel'
  orderItemId?: string
  itemId: string
  itemLabel: string
  unitId: string
  oldQty: string
  linkedQty: string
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

function hasDownstream(row: ChangeFormLine): boolean {
  return Number(row.linkedQty || 0) > 0 || Number(row.executedQty || 0) > 0
}

function changeTypeLabel(ct: string): string {
  if (ct === 'add') return '新增'
  if (ct === 'cancel') return '取消'
  return '修改'
}

function changeTypeTag(ct: string): 'success' | 'danger' | 'warning' {
  if (ct === 'add') return 'success'
  if (ct === 'cancel') return 'danger'
  return 'warning'
}

function onChangeTypeSelect(row: ChangeFormLine) {
  if (row.changeType === 'cancel') {
    row.newClosed = true
    row.newQty = '0'
  } else {
    row.newClosed = row.oldClosed
    if (Number(row.newQty) <= 0) {
      row.newQty = row.oldQty || '1'
    }
  }
}

const createTotals = computed<DocTotalItem[]>(() => {
  const oldQty = form.items.reduce((s, r) => s + (Number(r.oldQty) || 0), 0)
  const newQty = form.items.reduce((s, r) => s + (r.changeType === 'cancel' ? 0 : Number(r.newQty) || 0), 0)
  return [
    { label: '明细行数', value: form.items.length },
    { label: '原总数量', value: formatQty(oldQty) },
    { label: '变更后总数量', value: formatQty(newQty), highlight: true },
  ]
})

const detailTotals = computed<DocTotalItem[]>(() => {
  if (!currentDetail.value) return []
  const arr: DocTotalItem[] = [
    { label: '变更行数', value: currentDetail.value.items?.length || 0 },
    {
      label: '数量对比',
      value: `${formatQty(currentDetail.value.oldTotalQty)} → ${formatQty(currentDetail.value.newTotalQty)}`,
    },
  ]
  if (canViewPurPrice.value) {
    const diff = Number(currentDetail.value.newAmountWithTax || 0) - Number(currentDetail.value.oldAmountWithTax || 0)
    arr.push(
      {
        label: '含税总额对比',
        value: `¥${formatMoney(currentDetail.value.oldAmountWithTax)} → ¥${formatMoney(currentDetail.value.newAmountWithTax)}`,
        highlight: true,
      },
      {
        label: '含税净额增减',
        value: `${diff >= 0 ? '+' : ''}¥${formatMoney(diff)}`,
        muted: diff === 0,
      },
    )
  }
  return arr
})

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
      linkedQty: String(it.linkedQty ?? '0'),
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

async function resetForCreate(prefillOrderId = '') {
  currentDetail.value = null
  activeTab.value = 'items'
  emit('loaded', null)
  form.orderId = prefillOrderId
  form.billDate = todayStr()
  form.changeReason = ''
  form.remark = ''
  form.items = []
  selectedOrder.value = null
  if (prefillOrderId) {
    await onSelectOrder(prefillOrderId)
  }
  initialSnapshot = snapshot()
}

async function loadDoc(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getOrderChange(id)
    currentDetail.value = detail
    activeTab.value = 'items'
    emit('loaded', detail)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function loadRefs() {
  const [ordRes, orgRes] = await Promise.all([
    hasPerm('pur:order:list')
      ? listOrders({ docStatus: 'approved', page: 1, pageSize: 200 }).catch(() => ({ list: [] as PurOrder[], total: 0 }))
      : Promise.resolve({ list: [] as PurOrder[], total: 0 }),
    listPurOrgOptions().catch(() => ({ items: [] })),
  ])
  approvedOrders.value = (ordRes.list || []).filter((o: PurOrder) => !o.closed)
  mdmItems.value = (orgRes?.items || []) as unknown as MdmItem[]
  refsLoaded.value = true
}

onMounted(async () => {
  if (props.docId) {
    await loadDoc(props.docId)
  } else {
    await loadRefs()
    await resetForCreate(props.prefillOrderId)
  }
})

watch(
  () => [props.docId, props.prefillOrderId] as const,
  async ([newId, newPrefill], [oldId, oldPrefill]) => {
    if (newId === oldId && newPrefill === oldPrefill) return
    if (newId) {
      await loadDoc(newId)
    } else {
      if (!refsLoaded.value) await loadRefs()
      await resetForCreate(newPrefill)
    }
  },
)

function addNewLine() {
  form.items.push({
    changeType: 'add',
    itemId: '',
    itemLabel: '',
    unitId: '',
    oldQty: '0',
    linkedQty: '0',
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

async function fillChangeLineBestPrice(line: ChangeFormLine) {
  if (!line.itemId) return
  const targetItemId = line.itemId
  const targetSupplierId = selectedOrder.value?.supplierId || ''
  try {
    const res = await lookupBestPrice({
      supplierId: targetSupplierId || undefined,
      itemId: targetItemId,
      qty: line.newQty || '1',
      billDate: form.billDate ? `${form.billDate}T00:00:00Z` : undefined,
    })
    if (line.itemId !== targetItemId || (selectedOrder.value?.supplierId || '') !== targetSupplierId) return
    if (res.matched && (res.price !== null || res.priceWithTax !== null)) {
      line.newPrice = res.price !== null && res.price !== undefined ? String(res.price) : '0'
      line.newTaxRate = String(res.taxRate ?? line.newTaxRate ?? '0')
      line.newPriceWithTax =
        res.priceWithTax !== null && res.priceWithTax !== undefined ? String(res.priceWithTax) : '0'
    }
  } catch {
    // 查价失败时保留 0 等待人工填写，不回退基础资料参考价
  }
}

function onNewLineItemChange(line: ChangeFormLine) {
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.unitId = info.baseUnitId || ''
  line.itemLabel = `${info.itemCode} ${info.itemName}`
  if (Number(line.newPrice || 0) === 0 && Number(line.newPriceWithTax || 0) === 0) {
    void fillChangeLineBestPrice(line)
  }
}

async function handleSave(): Promise<boolean> {
  if (isViewMode.value) return false
  if (!form.orderId) {
    ElMessage.warning('请选择需要变更的采购订单')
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
    const res = await createOrderChange({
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
    ElMessage.success('采购订单变更单已创建')
    initialSnapshot = snapshot()
    emit('saved', res)
    return true
  } finally {
    saving.value = false
  }
}

async function handleSubmit(): Promise<boolean> {
  if (!currentDetail.value) return false
  await ElMessageBox.confirm(
    `确认提交采购订单变更单「${currentDetail.value.billNo}」审批？提交后将按审批流规则流转给采购经理。`,
    '提交审批',
    { type: 'warning' },
  )
  const res = await submitOrderChange(currentDetail.value.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，变更已直接生效')
  await loadDoc(currentDetail.value.id)
  emit('saved', currentDetail.value)
  return true
}

function isDirty(): boolean {
  if (isViewMode.value) return false
  return snapshot() !== initialSnapshot
}

defineExpose({ handleSave, handleSubmit, isDirty, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <!-- 新建模式 -->
    <template v-if="!isViewMode">
      <div class="rounded-lg border border-gray-200 bg-white px-4 pt-3.5 pb-3">
        <el-form :model="form" label-width="84px" size="small">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
            <el-form-item label="原采购订单" required>
              <el-select v-model="form.orderId" filterable placeholder="选择已审核未关闭订单" style="width: 100%" @change="onSelectOrder">
                <el-option v-for="o in approvedOrders" :key="o.id" :label="`${o.billNo} (${o.supplierName || ''})`" :value="o.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="变更日期">
              <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
            <el-form-item label="变更原因" required class="md:col-span-2">
              <el-input v-model="form.changeReason" placeholder="如：客户追加需求 / 价格调整 / 交期变更" />
            </el-form-item>
            <el-form-item label="变更备注" class="md:col-span-4">
              <el-input v-model="form.remark" placeholder="补充变更说明" />
            </el-form-item>
          </div>
        </el-form>
      </div>

      <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
        <div class="mb-2.5 flex flex-wrap items-center justify-between gap-2">
          <span class="text-xs text-gray-500">
            支持新增 / 修改 / 取消；存在下游入库或关联单据的行不可取消，修改与取消会自动反写上游采购申请单数量
          </span>
          <el-button v-if="form.orderId" size="small" type="primary" plain @click="addNewLine">+ 新增采购行</el-button>
        </div>

        <el-table :data="form.items" border stripe size="small">
          <el-table-column label="变更类型" width="105" align="center">
            <template #default="{ row }">
              <el-tag v-if="row.changeType === 'add'" type="success" size="small">新增</el-tag>
              <el-select v-else v-model="row.changeType" size="small" style="width: 82px" @change="onChangeTypeSelect(row)">
                <el-option label="修改" value="modify" />
                <el-option label="取消" value="cancel" :disabled="hasDownstream(row)" />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column label="物料" min-width="190">
            <template #default="{ row }">
              <span v-if="row.changeType !== 'add'" :class="row.changeType === 'cancel' ? 'line-through text-gray-400' : ''">{{ row.itemLabel }}</span>
              <el-select v-else v-model="row.itemId" filterable placeholder="选择物料" size="small" style="width: 100%" @change="onNewLineItemChange(row)">
                <el-option v-for="it in mdmItems" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column label="原数量 / 已关联 / 已入库" width="155" align="right">
            <template #default="{ row }">{{ formatQty(row.oldQty) }} / {{ formatQty(row.linkedQty) }} / {{ formatQty(row.executedQty) }}</template>
          </el-table-column>
          <el-table-column label="新数量" width="105">
            <template #default="{ row }">
              <el-input v-model="row.newQty" :disabled="row.changeType === 'cancel'" size="small" />
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" label="参考采购价(未税)" width="118" align="right">
            <template #default="{ row }">
              <span class="font-mono text-gray-400">
                {{ itemMap.get(row.itemId)?.refPurPrice !== null && itemMap.get(row.itemId)?.refPurPrice !== undefined ? formatPrice(itemMap.get(row.itemId)?.refPurPrice) : '-' }}
              </span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" label="新未税单价" width="115" align="right">
            <template #default="{ row }">
              <el-input v-if="!selectedOrder?.taxIncluded" v-model="row.newPrice" :disabled="row.changeType === 'cancel'" size="small" />
              <span v-else class="font-mono text-gray-600">{{ formatPrice(row.newPrice) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" label="新含税单价" width="115" align="right">
            <template #default="{ row }">
              <el-input v-if="selectedOrder?.taxIncluded" v-model="row.newPriceWithTax" :disabled="row.changeType === 'cancel'" size="small" />
              <span v-else class="font-mono text-gray-600">{{ formatPrice(row.newPriceWithTax) }}</span>
            </template>
          </el-table-column>
          <el-table-column label="税率%" width="80">
            <template #default="{ row }"><el-input v-model="row.newTaxRate" :disabled="row.changeType === 'cancel'" size="small" /></template>
          </el-table-column>
          <el-table-column label="新预计交期" width="135">
            <template #default="{ row }">
              <el-date-picker v-model="row.newExpectedDate" type="date" value-format="YYYY-MM-DD" :disabled="row.changeType === 'cancel'" size="small" style="width: 100%" />
            </template>
          </el-table-column>
          <el-table-column label="业务状态" width="90" align="center">
            <template #default="{ row }">
              <el-tag v-if="row.changeType === 'cancel'" type="danger" size="small">业务终止</el-tag>
              <el-tag v-else-if="row.changeType === 'add'" type="success" size="small">新增行</el-tag>
              <el-tag v-else type="info" size="small">正常</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="" width="55" align="center" fixed="right">
            <template #default="{ row, $index }">
              <el-button v-if="row.changeType === 'add'" link type="danger" @click="form.items.splice($index, 1)">删</el-button>
            </template>
          </el-table-column>
        </el-table>

        <div class="mt-3 flex flex-wrap items-center justify-end gap-6 rounded-md border border-slate-200/80 bg-slate-50 px-4 py-2.5 text-sm">
          <div
            v-for="(item, idx) in createTotals"
            :key="idx"
            :class="item.highlight ? 'text-base text-blue-700' : item.muted ? 'text-gray-500' : 'text-gray-700'"
          >
            <span>{{ item.label }}：</span>
            <span class="tabular-nums" :class="item.highlight ? 'font-bold' : 'font-semibold'">{{ item.value }}</span>
          </div>
        </div>
      </div>
    </template>

    <!-- 查看模式 -->
    <template v-else-if="currentDetail">
      <div class="rounded-lg border border-gray-200 bg-white px-4 py-3.5">
        <el-descriptions :column="4" border size="small">
          <el-descriptions-item label="原采购订单">
            <el-link
              type="primary"
              @click="router.push({ path: '/pur/order', query: { billNo: currentDetail.orderBillNo } })"
            >
              {{ currentDetail.orderBillNo }}
            </el-link>
          </el-descriptions-item>
          <el-descriptions-item label="供应商">{{ currentDetail.supplierName || '-' }}</el-descriptions-item>
          <el-descriptions-item label="变更日期">{{ formatDate(currentDetail.billDate) }}</el-descriptions-item>
          <el-descriptions-item label="变更次序">第 {{ currentDetail.changeSeq }} 次</el-descriptions-item>
          <el-descriptions-item label="变更原因" :span="2">{{ currentDetail.changeReason || '-' }}</el-descriptions-item>
          <el-descriptions-item label="变更备注" :span="2">{{ currentDetail.remark || '-' }}</el-descriptions-item>
        </el-descriptions>
      </div>

      <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
        <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
          <el-tab-pane label="变更明细对比" name="items">
            <div class="mb-2.5 flex flex-wrap items-center justify-between gap-2">
              <span class="text-xs text-gray-500">注：变更单审核生效后不可反审核，如需恢复请发起新的反向变更单</span>
              <DocColumnSelector
                v-model="detailVisibleKeys"
                :columns="detailColumns"
                :presets="detailPresets"
                :active-preset="detailActivePreset"
                @apply-preset="applyDetailPreset"
                @reset="resetDetailColumns"
              />
            </div>

            <el-table :data="currentDetail.items || []" border stripe size="small">
              <el-table-column prop="lineNo" label="#" width="45" align="center" />
              <el-table-column label="类型" width="75" align="center">
                <template #default="{ row }">
                  <el-tag :type="changeTypeTag(row.changeType)" size="small">{{ changeTypeLabel(row.changeType) }}</el-tag>
                </template>
              </el-table-column>
              <el-table-column label="物料" min-width="180">
                <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
              </el-table-column>
              <el-table-column label="数量变化" width="140" align="right">
                <template #default="{ row }">
                  <span class="tabular-nums">{{ formatQty(row.oldQty) }} → <b>{{ formatQty(row.newQty) }}</b></span>
                </template>
              </el-table-column>
              <el-table-column v-if="isDetailColVisible('executedQty')" label="已执行量" width="90" align="right">
                <template #default="{ row }">{{ formatQty(row.executedQty) }}</template>
              </el-table-column>
              <el-table-column v-if="canViewPurPrice && isDetailColVisible('priceDiff')" label="未税单价变化" width="150" align="right">
                <template #default="{ row }">{{ formatPrice(row.oldPrice) }} → {{ formatPrice(row.newPrice) }}</template>
              </el-table-column>
              <el-table-column v-if="canViewPurPrice && isDetailColVisible('priceTaxDiff')" label="含税单价变化" width="150" align="right">
                <template #default="{ row }">{{ formatPrice(row.oldPriceWithTax) }} → {{ formatPrice(row.newPriceWithTax) }}</template>
              </el-table-column>
              <el-table-column v-if="isDetailColVisible('dateDiff')" label="交期变化" width="175" align="center">
                <template #default="{ row }">{{ row.oldExpectedDate || '-' }} → {{ row.newExpectedDate || '-' }}</template>
              </el-table-column>
              <el-table-column v-if="isDetailColVisible('bizStatus')" label="业务状态" width="115" align="center">
                <template #default="{ row }">{{ row.oldClosed ? '终止' : '正常' }} → {{ row.newClosed ? '终止' : '正常' }}</template>
              </el-table-column>
              <el-table-column v-if="isDetailColVisible('remark')" prop="remark" label="行备注" min-width="120" />
            </el-table>

            <div class="mt-3 flex flex-wrap items-center justify-end gap-6 rounded-md border border-slate-200/80 bg-slate-50 px-4 py-2.5 text-sm">
              <div
                v-for="(item, idx) in detailTotals"
                :key="idx"
                :class="item.highlight ? 'text-base text-blue-700' : item.muted ? 'text-gray-500' : 'text-gray-700'"
              >
                <span>{{ item.label }}：</span>
                <span class="tabular-nums" :class="item.highlight ? 'font-bold' : 'font-semibold'">{{ item.value }}</span>
              </div>
            </div>
          </el-tab-pane>

          <el-tab-pane label="凭证附件" name="attachments">
            <DocAttachmentsPanel
              v-if="activeTab === 'attachments'"
              bill-type="pur_order_change"
              :bill-id="currentDetail.id"
              :bill-no="currentDetail.billNo"
            />
          </el-tab-pane>

          <el-tab-pane label="关联追溯" name="trace">
            <DocTraceGraph v-if="activeTab === 'trace'" bill-type="pur_order_change" :bill-id="currentDetail.id" embedded />
          </el-tab-pane>

          <el-tab-pane label="操作日志" name="logs">
            <DocLogsPanel v-if="activeTab === 'logs'" bill-type="pur_order_change" :bill-id="currentDetail.id" />
          </el-tab-pane>
        </el-tabs>

        <DocAuditInfo :doc="currentDetail" />
      </div>
    </template>
  </div>
</template>

<style scoped>
.erp-doc-body-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
</style>
