<script setup lang="ts">
import { hasPerm } from '@/kernel/directives/perm'
/**
 * 采购价目变更单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  PRICE_SCOPE_OPTIONS,
  createPriceChange,
  formatDate,
  formatPrice,
  formatQty,
  getPriceChange,
  getPriceList,
  listPriceLists,
  metaOf,
  submitPriceChange,
  todayStr,
  toNumber,
  updatePriceChange,
  type PurPriceChange,
  type PurPriceChangeItem,
  type PurPriceList,
  listPurOrgOptions,
} from '../../api'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  DocAttachmentsPanel,
  DocAuditInfo,
  DocLogsPanel,
  DocTraceGraph,
  roundPrice,
  toDecimal,
  useFieldPerm,
  type DocTotalItem,
} from '@/erp-kit'

interface EditableChangeLine {
  uid: string
  selected: boolean
  changeType: 'modify' | 'add' | 'cancel'
  priceListItemId: string
  itemId: string
  itemCode: string
  itemName: string
  spec: string
  unitId: string
  unitName: string
  minQty: string
  oldPrice: string
  newPrice: string
  oldTaxRate: string
  newTaxRate: string
  oldPriceWithTax: string
  newPriceWithTax: string
  oldLeadTimeDays: number
  newLeadTimeDays: number
  remark: string
}

const props = withDefaults(
  defineProps<{
    docId?: string
    readonly?: boolean
    prefillPriceListId?: string
  }>(),
  {
    docId: '',
    readonly: false,
    prefillPriceListId: '',
  },
)

const emit = defineEmits<{
  (e: 'saved', doc: PurPriceChange): void
  (e: 'loaded', doc: PurPriceChange | null): void
  (e: 'loading', v: boolean): void
}>()

const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')

const items = ref<MdmItem[]>([])
const approvedPriceLists = ref<PurPriceList[]>([])
const currentDetail = ref<PurPriceChange | null>(null)
const selectedPriceList = ref<PurPriceList | null>(null)
const onlySelected = ref(false)

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

let uidCounter = 0
function nextUid(): string {
  uidCounter += 1
  return `pc_line_${uidCounter}`
}

const form = reactive({
  billNo: '',
  priceListId: '',
  priceListBillNo: '',
  priceListName: '',
  scope: 'supplier',
  supplierName: '',
  priceType: 'purchase',
  currencyCode: 'CNY',
  taxIncluded: true,
  billDate: todayStr(),
  changeReason: '',
  remark: '',
  items: [] as EditableChangeLine[],
})

let initialSnapshot = ''
function snapshot(): string {
  return JSON.stringify(form)
}

const displayLines = computed(() => {
  if (props.readonly || !onlySelected.value) return form.items
  return form.items.filter((l) => l.selected)
})

const selectedCount = computed(() => form.items.filter((l) => l.selected).length)

const sourceRef = computed(() => {
  const plId = currentDetail.value?.priceListId || form.priceListId
  const plBillNo = currentDetail.value?.priceListBillNo || form.priceListBillNo
  if (!plId || !plBillNo) return null
  return { id: plId, billNo: plBillNo }
})

const totalBarItems = computed<DocTotalItem[]>(() => {
  const active = props.readonly ? form.items : form.items.filter((l) => l.selected)
  const modCnt = active.filter((l) => l.changeType === 'modify').length
  const addCnt = active.filter((l) => l.changeType === 'add').length
  const cancelCnt = active.filter((l) => l.changeType === 'cancel').length
  return [
    { label: '调价行数', value: modCnt, highlight: modCnt > 0 },
    { label: '新增行数', value: addCnt, highlight: addCnt > 0 },
    { label: '停用行数', value: cancelCnt, muted: cancelCnt === 0 },
  ]
})

function recalcNewPrice(line: EditableChangeLine, fromTaxIncluded: boolean) {
  line.selected = true
  const tr = toDecimal(line.newTaxRate || '0')
  const factor = toDecimal(1).add(tr.div(100))
  if (fromTaxIncluded) {
    const pwt = roundPrice(toDecimal(line.newPriceWithTax || '0'))
    line.newPriceWithTax = pwt.toString()
    line.newPrice = roundPrice(pwt.div(factor)).toString()
  } else {
    const p = roundPrice(toDecimal(line.newPrice || '0'))
    line.newPrice = p.toString()
    line.newPriceWithTax = roundPrice(p.mul(factor)).toString()
  }
}

function refPriceText(itemId: string): string {
  const it = itemMap.value.get(itemId)
  if (!it || it.refPurPrice === null || it.refPurPrice === undefined || it.refPurPrice === '') {
    return '-'
  }
  return formatPrice(it.refPurPrice)
}

function typeLabel(t: string): string {
  if (t === 'add') return '新增'
  if (t === 'cancel') return '停用'
  return '调价'
}

function typeTag(t: string): 'success' | 'danger' | 'warning' {
  if (t === 'add') return 'success'
  if (t === 'cancel') return 'danger'
  return 'warning'
}

function onChangeTypeSwitch(line: EditableChangeLine) {
  line.selected = true
  if (line.changeType === 'cancel') {
    line.newPrice = line.oldPrice
    line.newPriceWithTax = line.oldPriceWithTax
    line.newTaxRate = line.oldTaxRate
    line.newLeadTimeDays = line.oldLeadTimeDays
  }
}

function onAddLineItemChange(line: EditableChangeLine) {
  line.selected = true
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.itemCode = it.itemCode
  line.itemName = it.itemName
  line.spec = it.spec || ''
  line.unitId = it.baseUnitId || ''
  line.unitName = it.baseUnitName || ''
  if (!line.newLeadTimeDays && it.leadTimeDays) {
    line.newLeadTimeDays = it.leadTimeDays
  }
}

function addNewPriceLine() {
  if (!form.priceListId) {
    ElMessage.warning('请先选择需要变更的源价目表')
    return
  }
  form.items.push({
    uid: nextUid(),
    selected: true,
    changeType: 'add',
    priceListItemId: '',
    itemId: '',
    itemCode: '',
    itemName: '',
    spec: '',
    unitId: '',
    unitName: '',
    minQty: '1',
    oldPrice: '0',
    newPrice: '0',
    oldTaxRate: '13',
    newTaxRate: '13',
    oldPriceWithTax: '0',
    newPriceWithTax: '0',
    oldLeadTimeDays: 7,
    newLeadTimeDays: 7,
    remark: '',
  })
}

function toEditableFromExistingItem(it: PurPriceChangeItem): EditableChangeLine {
  const itemMeta = itemMap.value.get(it.itemId)
  return {
    uid: nextUid(),
    selected: true,
    changeType: (it.changeType as 'modify' | 'add' | 'cancel') || 'modify',
    priceListItemId: it.priceListItemId || '',
    itemId: it.itemId,
    itemCode: it.itemCode || itemMeta?.itemCode || '',
    itemName: it.itemName || itemMeta?.itemName || '',
    spec: it.spec || itemMeta?.spec || '',
    unitId: it.unitId || itemMeta?.baseUnitId || '',
    unitName: it.unitName || itemMeta?.baseUnitName || '',
    minQty: String(it.minQty ?? '1'),
    oldPrice: it.oldPrice !== null && it.oldPrice !== undefined ? String(it.oldPrice) : '0',
    newPrice: it.newPrice !== null && it.newPrice !== undefined ? String(it.newPrice) : '0',
    oldTaxRate: String(it.oldTaxRate ?? '0'),
    newTaxRate: String(it.newTaxRate ?? '0'),
    oldPriceWithTax:
      it.oldPriceWithTax !== null && it.oldPriceWithTax !== undefined ? String(it.oldPriceWithTax) : '0',
    newPriceWithTax:
      it.newPriceWithTax !== null && it.newPriceWithTax !== undefined ? String(it.newPriceWithTax) : '0',
    oldLeadTimeDays: it.oldLeadTimeDays ?? 0,
    newLeadTimeDays: it.newLeadTimeDays ?? 0,
    remark: it.remark || '',
  }
}

async function onSelectPriceList(plId: string, existingChanges?: PurPriceChangeItem[]) {
  form.priceListId = plId
  if (!plId) {
    selectedPriceList.value = null
    form.items = []
    return
  }
  const pl = await getPriceList(plId)
  selectedPriceList.value = pl
  form.priceListBillNo = pl.billNo
  form.priceListName = pl.name || ''
  form.scope = pl.scope || 'supplier'
  form.supplierName = pl.scope === 'general' ? '全供应商通用' : pl.supplierName || ''
  form.priceType = pl.priceType || 'purchase'
  form.currencyCode = pl.currencyCode || 'CNY'
  form.taxIncluded = Boolean(pl.taxIncluded)

  const existingByLineId = new Map<string, PurPriceChangeItem>()
  const addedItems: PurPriceChangeItem[] = []
  for (const ch of existingChanges || []) {
    if (ch.changeType === 'add' || !ch.priceListItemId) {
      addedItems.push(ch)
    } else {
      existingByLineId.set(ch.priceListItemId, ch)
    }
  }

  const plLines = (pl.items || []).filter((it) => !it.closed)
  const merged: EditableChangeLine[] = plLines.map((it) => {
    const itMeta = itemMap.value.get(it.itemId)
    const savedCh = it.id ? existingByLineId.get(it.id) : undefined
    if (savedCh) {
      return toEditableFromExistingItem(savedCh)
    }
    const p = it.price !== null && it.price !== undefined ? String(it.price) : '0'
    const pwt = it.priceWithTax !== null && it.priceWithTax !== undefined ? String(it.priceWithTax) : '0'
    const tr = String(it.taxRate ?? '13')
    const lt = it.leadTimeDays ?? 7
    return {
      uid: nextUid(),
      selected: false,
      changeType: 'modify',
      priceListItemId: it.id || '',
      itemId: it.itemId,
      itemCode: it.itemCode || itMeta?.itemCode || '',
      itemName: it.itemName || itMeta?.itemName || '',
      spec: it.spec || itMeta?.spec || '',
      unitId: it.unitId || itMeta?.baseUnitId || '',
      unitName: it.unitName || itMeta?.baseUnitName || '',
      minQty: String(it.minQty ?? '1'),
      oldPrice: p,
      newPrice: p,
      oldTaxRate: tr,
      newTaxRate: tr,
      oldPriceWithTax: pwt,
      newPriceWithTax: pwt,
      oldLeadTimeDays: lt,
      newLeadTimeDays: lt,
      remark: '',
    }
  })
  for (const ad of addedItems) {
    merged.push(toEditableFromExistingItem(ad))
  }
  form.items = merged
}

function resetForm() {
  currentDetail.value = null
  selectedPriceList.value = null
  onlySelected.value = false
  activeTab.value = 'items'
  form.billNo = ''
  form.priceListId = ''
  form.priceListBillNo = ''
  form.priceListName = ''
  form.scope = 'supplier'
  form.supplierName = ''
  form.priceType = 'purchase'
  form.currencyCode = 'CNY'
  form.taxIncluded = true
  form.billDate = todayStr()
  form.changeReason = ''
  form.remark = ''
  form.items = []
}

function applyDetailView(d: PurPriceChange) {
  currentDetail.value = d
  form.billNo = d.billNo
  form.priceListId = d.priceListId
  form.priceListBillNo = d.priceListBillNo
  form.priceListName = d.priceListName || ''
  form.scope = d.scope || 'supplier'
  form.supplierName = d.scope === 'general' ? '全供应商通用' : d.supplierName || ''
  form.priceType = d.priceType || 'purchase'
  form.currencyCode = d.currencyCode || 'CNY'
  form.taxIncluded = Boolean(d.taxIncluded)
  form.billDate = formatDate(d.billDate) === '-' ? todayStr() : formatDate(d.billDate)
  form.changeReason = d.changeReason || ''
  form.remark = d.remark || ''
  form.items = (d.items || []).map(toEditableFromExistingItem)
}

async function loadMaster() {
  const [orgRes, plRes] = await Promise.all([
    listPurOrgOptions().catch(() => ({ items: [] })),
    hasPerm('pur:price_list:list')
      ? listPriceLists({ docStatus: 'approved', pageSize: 200 }).catch(() => ({ list: [] as PurPriceList[] }))
      : Promise.resolve({ list: [] as PurPriceList[] }),
  ])
  items.value = (orgRes?.items || []) as unknown as MdmItem[]
  approvedPriceLists.value = (plRes.list || []).filter((p: PurPriceList) => !p.closed)
}

async function loadDoc() {
  loading.value = true
  emit('loading', true)
  onlySelected.value = false
  try {
    if (props.docId) {
      const d = await getPriceChange(props.docId)
      applyDetailView(d)
      if (!props.readonly) {
        await onSelectPriceList(d.priceListId, d.items || [])
      }
      emit('loaded', d)
    } else {
      resetForm()
      if (props.prefillPriceListId) {
        await onSelectPriceList(props.prefillPriceListId)
      }
      emit('loaded', null)
    }
    initialSnapshot = snapshot()
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function save(): Promise<PurPriceChange | null> {
  if (!form.priceListId) {
    ElMessage.warning('请选择需要调整的已审核价目表')
    return null
  }
  if (!form.changeReason.trim()) {
    ElMessage.warning('请填写调价/变更原因')
    return null
  }
  const chosen = form.items.filter((l) => l.selected)
  if (!chosen.length) {
    ElMessage.warning('请至少勾选或修改一条变更明细')
    return null
  }
  for (let i = 0; i < chosen.length; i++) {
    const l = chosen[i]
    if (!l.itemId) {
      ElMessage.warning(`第 ${i + 1} 条选中变更行请选择物料`)
      return null
    }
    if (toNumber(l.minQty) <= 0) {
      ElMessage.warning(`第 ${i + 1} 条起订量必须大于 0`)
      return null
    }
    if (l.changeType !== 'cancel' && toNumber(l.newPrice) <= 0 && toNumber(l.newPriceWithTax) <= 0) {
      ElMessage.warning(`第 ${i + 1} 条请填写有效调整后单价`)
      return null
    }
  }

  saving.value = true
  try {
    const payload = {
      priceListId: form.priceListId,
      billDate: form.billDate ? `${form.billDate}T00:00:00Z` : undefined,
      changeReason: form.changeReason.trim(),
      remark: form.remark.trim(),
      items: chosen.map((l) => ({
        changeType: l.changeType,
        priceListItemId: l.changeType === 'add' ? null : l.priceListItemId || null,
        itemId: l.itemId,
        unitId: l.unitId || itemMap.value.get(l.itemId)?.baseUnitId || '',
        minQty: l.minQty || '1',
        newPrice: l.newPrice || '0',
        newPriceWithTax: l.newPriceWithTax || '0',
        newTaxRate: l.newTaxRate || '0',
        newLeadTimeDays: Number(l.newLeadTimeDays || 0),
        remark: l.remark.trim(),
      })),
    }

    const saved = props.docId
      ? await updatePriceChange(props.docId, payload)
      : await createPriceChange(payload)
    ElMessage.success(props.docId ? '变更单更新成功' : '变更单创建成功')
    applyDetailView(saved)
    initialSnapshot = snapshot()
    emit('loaded', saved)
    return saved
  } finally {
    saving.value = false
  }
}

async function handleSave(): Promise<boolean> {
  const saved = await save()
  if (!saved) return false
  emit('saved', saved)
  return true
}

async function handleSubmit(): Promise<boolean> {
  if (!props.docId || !currentDetail.value) return false
  await ElMessageBox.confirm(`确认提交价目变更单「${currentDetail.value.billNo}」进入审批？`, '提交审批', {
    type: 'info',
  })
  const saved = await save()
  if (!saved) return false
  const updated = await submitPriceChange(saved.id)
  ElMessage.success('已提交审批')
  applyDetailView(updated)
  initialSnapshot = snapshot()
  emit('loaded', updated)
  emit('saved', updated)
  return true
}

function isDirty(): boolean {
  if (props.readonly) return false
  return snapshot() !== initialSnapshot
}

let masterReady = false
onMounted(async () => {
  await loadMaster()
  masterReady = true
  await loadDoc()
})

watch(
  () => [props.docId, props.readonly, props.prefillPriceListId],
  () => {
    if (!masterReady) return
    void loadDoc()
  },
)

defineExpose({ handleSave, handleSubmit, isDirty, reload: loadDoc })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <div class="rounded-lg border border-gray-200 bg-white px-4 pt-3.5 pb-3">
      <el-alert
        v-if="!readonly"
        type="info"
        :closable="false"
        class="mb-3"
        title="局部调价：从已审核且未截止的价目表中选择需要调整或停用的物料行，也可补充新增物料阶梯价；审核生效后直接更新原价目表对应分录（不支持反审核）。"
      />
      <el-form :model="form" label-width="84px" size="small" :disabled="readonly">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-3">
          <el-form-item label="源价目表" required>
            <el-select
              v-if="!readonly"
              v-model="form.priceListId"
              filterable
              :disabled="Boolean(docId)"
              placeholder="选择已审核价目表"
              style="width: 100%"
              @change="(v: string) => onSelectPriceList(v)"
            >
              <el-option
                v-for="pl in approvedPriceLists"
                :key="pl.id"
                :label="`${pl.billNo} | ${pl.scope === 'general' ? '通用' : pl.supplierName || ''} | ${pl.name || ''}`"
                :value="pl.id"
              />
            </el-select>
            <el-input v-else :model-value="`${form.priceListBillNo} ${form.priceListName}`" disabled />
          </el-form-item>
          <el-form-item label="范围/供应商">
            <el-input
              :model-value="canViewPurPrice ? `${metaOf(PRICE_SCOPE_OPTIONS, form.scope).label} / ${form.supplierName || '-'} / ${form.currencyCode} (${form.taxIncluded ? '含税' : '未税'})` : `${metaOf(PRICE_SCOPE_OPTIONS, form.scope).label} / ${form.supplierName || '-'}`"
              disabled
            />
          </el-form-item>
          <el-form-item label="变更日期" required>
            <el-date-picker
              v-model="form.billDate"
              type="date"
              value-format="YYYY-MM-DD"
              style="width: 100%"
            />
          </el-form-item>
          <el-form-item label="变更原因" required class="md:col-span-2">
            <el-input v-model="form.changeReason" placeholder="如：原材料上涨调价 / 新增阶梯报价 / 停用旧物料报价" />
          </el-form-item>
          <el-form-item label="备注">
            <el-input v-model="form.remark" placeholder="可选补充说明" />
          </el-form-item>
        </div>
      </el-form>
      <div v-if="sourceRef" class="mt-1.5 border-t border-gray-100 pt-2.5 text-xs text-gray-500">
        源价目表：
        <el-link
          type="primary"
          underline="never"
          class="font-mono text-xs"
          @click="router.push({ path: '/pur/price-list/edit', query: { id: sourceRef.id, mode: 'view' } })"
        >
          {{ sourceRef.billNo }}
        </el-link>
      </div>
    </div>

    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <el-tab-pane label="调价分录" name="items">
          <div class="mb-2.5 flex flex-wrap items-center gap-3">
            <template v-if="!readonly">
              <el-button type="primary" plain size="small" @click="addNewPriceLine">
                + 新增物料/阶梯报价
              </el-button>
              <el-checkbox v-model="onlySelected">仅显示已选中调整行 ({{ selectedCount }})</el-checkbox>
            </template>
            <span class="text-xs text-gray-500">
              修改目标行的调整后单价/税率/交期或切换为「停用」时将自动勾选该行
            </span>
          </div>

          <el-table :data="displayLines" border stripe size="small">
            <el-table-column v-if="!readonly" label="选" width="46" align="center">
              <template #default="{ row }">
                <el-checkbox v-model="row.selected" />
              </template>
            </el-table-column>
            <el-table-column label="变更类型" width="105" align="center">
              <template #default="{ row }">
                <el-select
                  v-if="!readonly && row.changeType !== 'add'"
                  v-model="row.changeType"
                  size="small"
                  @change="onChangeTypeSwitch(row)"
                >
                  <el-option label="调价" value="modify" />
                  <el-option label="停用" value="cancel" />
                </el-select>
                <el-tag v-else :type="typeTag(row.changeType)" size="small">{{ typeLabel(row.changeType) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="物料" min-width="220">
              <template #default="{ row }">
                <el-select
                  v-if="!readonly && row.changeType === 'add'"
                  v-model="row.itemId"
                  filterable
                  placeholder="选择物料"
                  style="width: 100%"
                  @change="onAddLineItemChange(row)"
                >
                  <el-option
                    v-for="it in items"
                    :key="it.id"
                    :label="`${it.itemCode} ${it.itemName}${it.spec ? ' (' + it.spec + ')' : ''}`"
                    :value="it.id"
                  />
                </el-select>
                <div v-else>
                  <span class="font-medium">{{ row.itemCode }} {{ row.itemName }}</span>
                  <span v-if="row.spec" class="ml-1 text-xs text-gray-400">({{ row.spec }})</span>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="单位" width="65" align="center">
              <template #default="{ row }">{{ row.unitName || '-' }}</template>
            </el-table-column>
            <el-table-column label="起订量" width="90" align="right">
              <template #default="{ row }">
                <el-input
                  v-if="!readonly && row.changeType === 'add'"
                  v-model="row.minQty"
                  size="small"
                  @change="row.selected = true"
                />
                <span v-else class="tabular-nums">{{ formatQty(row.minQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="参考采购价(未税)" width="120" align="right">
              <template #default="{ row }">
                <span class="font-mono text-gray-400">{{ refPriceText(row.itemId) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="原未税单价" width="105" align="right">
              <template #default="{ row }">
                <span class="font-mono text-gray-400">
                  {{ row.changeType === 'add' ? '-' : formatPrice(row.oldPrice) }}
                </span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="新未税单价" width="115" align="right">
              <template #default="{ row }">
                <el-input
                  v-if="!readonly && !form.taxIncluded"
                  v-model="row.newPrice"
                  size="small"
                  :disabled="row.changeType === 'cancel'"
                  @change="recalcNewPrice(row, false)"
                />
                <span v-else class="font-mono text-gray-600">
                  {{ row.changeType === 'cancel' ? '-' : formatPrice(row.newPrice) }}
                </span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="税率%" width="80" align="right">
              <template #default="{ row }">
                <el-input
                  v-if="!readonly"
                  v-model="row.newTaxRate"
                  size="small"
                  :disabled="row.changeType === 'cancel'"
                  @change="recalcNewPrice(row, form.taxIncluded)"
                />
                <span v-else class="tabular-nums">{{ row.newTaxRate }}%</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="原含税单价" width="105" align="right">
              <template #default="{ row }">
                <span class="font-mono text-gray-400">
                  {{ row.changeType === 'add' ? '-' : formatPrice(row.oldPriceWithTax) }}
                </span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="新含税单价" width="115" align="right">
              <template #default="{ row }">
                <el-input
                  v-if="!readonly && form.taxIncluded"
                  v-model="row.newPriceWithTax"
                  size="small"
                  :disabled="row.changeType === 'cancel'"
                  @change="recalcNewPrice(row, true)"
                />
                <span v-else class="font-mono font-medium text-blue-600">
                  {{ row.changeType === 'cancel' ? '-' : formatPrice(row.newPriceWithTax) }}
                </span>
              </template>
            </el-table-column>
            <el-table-column label="交期(原→新)" width="115" align="center">
              <template #default="{ row }">
                <el-input-number
                  v-if="!readonly"
                  v-model="row.newLeadTimeDays"
                  :min="0"
                  :controls="false"
                  size="small"
                  :disabled="row.changeType === 'cancel'"
                  style="width: 72px"
                  @change="row.selected = true"
                />
                <span v-else class="tabular-nums">
                  {{ row.changeType === 'add' ? `${row.newLeadTimeDays}天` : `${row.oldLeadTimeDays} → ${row.newLeadTimeDays}天` }}
                </span>
              </template>
            </el-table-column>
            <el-table-column label="行备注" min-width="120">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.remark" size="small" @change="row.selected = true" />
                <span v-else>{{ row.remark || '-' }}</span>
              </template>
            </el-table-column>
          </el-table>

          <div class="mt-3 flex flex-wrap items-center justify-end gap-6 rounded-md border border-slate-200/80 bg-slate-50 px-4 py-2.5 text-sm">
            <div
              v-for="(item, idx) in totalBarItems"
              :key="idx"
              :class="item.highlight ? 'text-base text-blue-700' : item.muted ? 'text-gray-500' : 'text-gray-700'"
            >
              <span>{{ item.label }}：</span>
              <span class="tabular-nums" :class="item.highlight ? 'font-bold' : 'font-semibold'">{{ item.value }}</span>
            </div>
          </div>

          <DocAuditInfo v-if="currentDetail" :doc="currentDetail" />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail?.id" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="pur_price_change"
            :bill-id="currentDetail.id"
            :bill-no="currentDetail.billNo"
            :readonly="readonly"
          />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail?.id" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="pur_price_change" :bill-id="currentDetail.id" embedded />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail?.id" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="pur_price_change" :bill-id="currentDetail.id" />
        </el-tab-pane>
      </el-tabs>
    </div>
  </div>
</template>

<style scoped>
.erp-doc-body-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
</style>
