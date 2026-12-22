<script setup lang="ts">
import { hasPerm } from '@/kernel/directives/perm'
/**
 * 采购价目表表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Download, Upload } from '@element-plus/icons-vue'
import {
  DOC_STATUS_OPTIONS,
  PRICE_TYPE_OPTIONS,
  addDaysStr,
  createPriceList,
  formatDate,
  formatPrice,
  formatQty,
  getPriceList,
  listPriceChanges,
  listPurOrgOptions,
  metaOf,
  submitPriceList,
  todayStr,
  toNumber,
  updatePriceList,
  type PurCurrencyOption,
  type PurPriceChange,
  type PurPriceList,
  type PurPriceListItem,
  type PurSupplierOption,
  type PurTaxRateOption,
} from '../../api'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  DocAttachmentsPanel,
  DocAuditInfo,
  DocColumnSelector,
  DocLogsPanel,
  DocTraceGraph,
  ERP_FIELD_PERMS,
  ImpExpDialog,
  roundPrice,
  toDecimal,
  useColumnConfig,
  useFieldPerm,
  type DocTotalItem,
} from '@/erp-kit'
import { exportProvider } from '@/modules/platform/api'
import LineChangeDrawer from '../../components/LineChangeDrawer.vue'

interface EditablePriceLine {
  id?: string
  itemId: string
  unitId: string
  minQty: string
  price: string
  taxRate: string
  priceWithTax: string
  leadTimeDays: number
  closed?: boolean
  changeStatus?: string
  changeBillNo?: string
  changeSeq?: number
  changeCount?: number
  remark: string
}

const props = withDefaults(
  defineProps<{
    docId?: string
    readonly?: boolean
    prefillScope?: 'supplier' | 'general'
    replaceFromId?: string
  }>(),
  {
    docId: '',
    readonly: false,
    prefillScope: 'supplier',
    replaceFromId: '',
  },
)

const emit = defineEmits<{
  (e: 'saved', doc: PurPriceList): void
  (e: 'loaded', doc: PurPriceList | null): void
  (e: 'loading', v: boolean): void
}>()

const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const exporting = ref(false)
const activeTab = ref('items')

const suppliers = ref<PurSupplierOption[]>([])
const items = ref<MdmItem[]>([])
const currencies = ref<PurCurrencyOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])
const currentDetail = ref<PurPriceList | null>(null)
const relatedChanges = ref<PurPriceChange[]>([])
const relatedChangesLoading = ref(false)

const supplierMap = computed(() => {
  const m = new Map<string, PurSupplierOption>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const defaultTaxRate = computed(() => {
  const d = taxRates.value.find((t) => t.isDefault)
  return d ? String(d.rate) : '13'
})

const form = reactive({
  billNo: '',
  name: '',
  scope: 'supplier' as 'supplier' | 'general',
  supplierId: '',
  priceType: 'purchase' as 'purchase' | 'outsource' | 'vmi',
  isDefault: false,
  currencyCode: 'CNY',
  taxIncluded: true,
  effectiveFrom: todayStr(),
  effectiveTo: addDaysStr(180),
  replacedFromId: '',
  replacedFromBillNo: '',
  remark: '',
  items: [] as EditablePriceLine[],
})

let initialSnapshot = ''
function snapshot(): string {
  return JSON.stringify(form)
}

// 导入 & 行变更抽屉
const impVisible = ref(false)
const impMergeMode = ref<'upsert' | 'append' | 'replace'>('upsert')
const lineChangeVisible = ref(false)
const lineChangeLineId = ref('')
const lineChangeLabel = ref('')

const impExtra = computed(() => ({
  priceListId: props.docId || currentDetail.value?.id || '',
  mergeMode: impMergeMode.value,
}))

// ==================== 明细列筛选 ====================
const {
  columns: lineColumns,
  presets: linePresets,
  visibleKeys: lineVisibleKeys,
  activePresetKey: lineActivePreset,
  isVisible: isColVisible,
  applyPreset: applyLinePreset,
  resetColumns: resetLineColumns,
} = useColumnConfig(
  'pur_price_list_lines',
  [
    { key: 'item', label: '物料', group: '核心', locked: true },
    { key: 'unit', label: '单位', group: '核心', defaultVisible: true },
    { key: 'minQty', label: '起订量', group: '核心', locked: true },
    { key: 'changeStatus', label: '变更/行状态', group: '状态', defaultVisible: true },
    { key: 'refPurPrice', label: '基础资料参考价', group: '价税参考', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'price', label: '未税单价', group: '价税参考', locked: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'taxRate', label: '税率%', group: '价税参考', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'priceWithTax', label: '含税单价', group: '价税参考', locked: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'leadTimeDays', label: '交期(天)', group: '交货', defaultVisible: true },
    { key: 'remark', label: '备注', group: '扩展', defaultVisible: false },
  ],
  [
    { key: 'compact', label: '精简', keys: ['item', 'unit', 'minQty', 'changeStatus', 'price', 'priceWithTax'] },
    { key: 'all', label: '全部列', keys: '*' },
  ],
)

const sourceRef = computed(() => {
  const id = currentDetail.value?.replacedFromId || form.replacedFromId
  const billNo = currentDetail.value?.replacedFromBillNo || form.replacedFromBillNo
  if (!id || !billNo) return null
  return { id, billNo }
})

const totalBarItems = computed<DocTotalItem[]>(() => {
  const activeCount = form.items.filter((l) => l.itemId && !l.closed).length
  const closedCount = form.items.filter((l) => l.itemId && l.closed).length
  return [
    { label: '有效报价行数', value: activeCount, highlight: true },
    { label: '已停用行数', value: closedCount, muted: true },
    { label: '含税口径', value: form.taxIncluded ? '含税定价' : '未税定价' },
  ]
})

function recalcSingleLine(line: EditablePriceLine, fromTaxIncluded: boolean) {
  const tr = toDecimal(line.taxRate || '0')
  const factor = toDecimal(1).add(tr.div(100))
  if (fromTaxIncluded) {
    const pwt = roundPrice(toDecimal(line.priceWithTax || '0'))
    line.priceWithTax = pwt.toString()
    line.price = roundPrice(pwt.div(factor)).toString()
  } else {
    const p = roundPrice(toDecimal(line.price || '0'))
    line.price = p.toString()
    line.priceWithTax = roundPrice(p.mul(factor)).toString()
  }
}

function calcBatchViaKit(fromTaxIncluded: boolean) {
  if (!form.items.length) return
  for (const li of form.items) {
    recalcSingleLine(li, fromTaxIncluded)
  }
}

function emptyLine(itemId = '', minQty = '1'): EditablePriceLine {
  const it = itemId ? itemMap.value.get(itemId) : undefined
  return {
    itemId,
    unitId: it?.baseUnitId || '',
    minQty,
    price: '0',
    taxRate: defaultTaxRate.value,
    priceWithTax: '0',
    leadTimeDays: it?.leadTimeDays || 7,
    closed: false,
    remark: '',
  }
}

function onItemChange(line: EditablePriceLine) {
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.unitId = it.baseUnitId || ''
  if (!line.leadTimeDays && it.leadTimeDays) {
    line.leadTimeDays = it.leadTimeDays
  }
}

function onScopeChange(scope: 'supplier' | 'general') {
  if (scope === 'general') {
    form.supplierId = ''
  }
}

function onSupplierChange(supId: string) {
  const sup = supplierMap.value.get(supId)
  if (sup && sup.currencyCode) {
    form.currencyCode = sup.currencyCode
  }
}

function addLine() {
  form.items.push(emptyLine())
}

function removeLine(idx: number) {
  if (form.items.length <= 1) return
  form.items.splice(idx, 1)
}

function refPriceText(itemId: string): string {
  const it = itemMap.value.get(itemId)
  if (!it || it.refPurPrice === null || it.refPurPrice === undefined || it.refPurPrice === '') {
    return '-'
  }
  return formatPrice(it.refPurPrice)
}

function changeTypeLabel(t?: string): string {
  if (t === 'add') return '新增'
  if (t === 'cancel') return '已停用'
  if (t === 'modify') return '已调价'
  return '原始'
}

function changeTypeTag(t?: string): 'success' | 'danger' | 'warning' | 'info' {
  if (t === 'add') return 'success'
  if (t === 'cancel') return 'danger'
  if (t === 'modify') return 'warning'
  return 'info'
}

function canLaunchChangeOrReplace(row: PurPriceList): boolean {
  return row.docStatus === 'approved' && !row.closed
}

function openLineChange(line: EditablePriceLine) {
  if (!line.id) return
  const it = itemMap.value.get(line.itemId)
  lineChangeLineId.value = line.id
  lineChangeLabel.value = it ? `${it.itemCode} ${it.itemName}` : ''
  lineChangeVisible.value = true
}

function openItemImport() {
  if (!props.docId && !currentDetail.value?.id) {
    ElMessage.warning('请先保存采购价目表草稿，再导入子项行项目明细')
    return
  }
  impMergeMode.value = 'upsert'
  impVisible.value = true
}

function sanitizeFilename(name: string): string {
  return name.replace(/[/\\:*?"<>|]/g, '_').replace(/^[\s.]+|[\s.]+$/g, '')
}

async function handleExportItems() {
  const target = currentDetail.value
  if (!target?.id) return
  exporting.value = true
  try {
    const baseName = sanitizeFilename(target.name?.trim() || target.billNo || '采购价目表')
    const res = await exportProvider('pur.price_list_item', { priceListId: target.id }, false, `${baseName}.xlsx`)
    if (res.async) {
      ElMessage.info('导出任务已提交，完成后可在「附件管理」下载')
    } else {
      ElMessage.success('导出成功')
    }
  } finally {
    exporting.value = false
  }
}

function goPriceChange(row: PurPriceList) {
  void router.push({ path: '/pur/price-change/edit', query: { priceListId: row.id } })
}

function resetForm() {
  currentDetail.value = null
  relatedChanges.value = []
  activeTab.value = 'items'
  form.billNo = ''
  form.name = ''
  form.scope = props.prefillScope || 'supplier'
  form.supplierId = ''
  form.priceType = 'purchase'
  form.isDefault = false
  form.currencyCode = 'CNY'
  form.taxIncluded = true
  form.effectiveFrom = todayStr()
  form.effectiveTo = addDaysStr(180)
  form.replacedFromId = ''
  form.replacedFromBillNo = ''
  form.remark = ''
  form.items = [emptyLine()]
}

function applyDetailToForm(d: PurPriceList) {
  currentDetail.value = d
  form.billNo = d.billNo
  form.name = d.name || ''
  form.scope = (d.scope as 'supplier' | 'general') || (d.supplierId ? 'supplier' : 'general')
  form.supplierId = d.supplierId || ''
  form.priceType = (d.priceType as 'purchase' | 'outsource' | 'vmi') || 'purchase'
  form.isDefault = Boolean(d.isDefault)
  form.currencyCode = d.currencyCode || 'CNY'
  form.taxIncluded = Boolean(d.taxIncluded)
  form.effectiveFrom = formatDate(d.effectiveFrom) === '-' ? todayStr() : formatDate(d.effectiveFrom)
  form.effectiveTo = d.effectiveTo ? formatDate(d.effectiveTo) : ''
  form.replacedFromId = d.replacedFromId || ''
  form.replacedFromBillNo = d.replacedFromBillNo || ''
  form.remark = d.remark || ''
  const rawItems: PurPriceListItem[] = d.items || []
  form.items = rawItems.map((it) => ({
    id: it.id,
    itemId: it.itemId,
    unitId: it.unitId || '',
    minQty: String(it.minQty ?? '1'),
    price: it.price !== null && it.price !== undefined ? String(it.price) : '0',
    taxRate: String(it.taxRate ?? defaultTaxRate.value),
    priceWithTax:
      it.priceWithTax !== null && it.priceWithTax !== undefined ? String(it.priceWithTax) : '0',
    leadTimeDays: it.leadTimeDays ?? 7,
    closed: Boolean(it.closed),
    changeStatus: it.changeStatus || 'none',
    changeBillNo: it.changeBillNo || '',
    changeSeq: it.changeSeq || 0,
    changeCount: it.changeCount || 0,
    remark: it.remark || '',
  }))
  if (!form.items.length && !props.readonly) {
    form.items = [emptyLine()]
  }
}

async function loadRelatedChanges(priceListId: string) {
  if (!priceListId || !hasPerm('pur:price_change:list')) {
    relatedChanges.value = []
    return
  }
  relatedChangesLoading.value = true
  try {
    const res = await listPriceChanges({ priceListId, page: 1, pageSize: 50 })
    relatedChanges.value = res.list || []
  } catch {
    relatedChanges.value = []
  } finally {
    relatedChangesLoading.value = false
  }
}

async function loadMaster() {
  const orgRes = await listPurOrgOptions().catch(() => ({ suppliers: [], currencies: [], taxRates: [], items: [] }))
  suppliers.value = orgRes?.suppliers || []
  items.value = (orgRes?.items || []) as unknown as MdmItem[]
  currencies.value = orgRes?.currencies || []
  taxRates.value = orgRes?.taxRates || []
}

async function loadDoc() {
  loading.value = true
  emit('loading', true)
  try {
    if (props.docId) {
      const d = await getPriceList(props.docId)
      applyDetailToForm(d)
      emit('loaded', d)
      void loadRelatedChanges(d.id)
    } else if (props.replaceFromId) {
      const d = await getPriceList(props.replaceFromId)
      resetForm()
      form.scope = (d.scope as 'supplier' | 'general') || (d.supplierId ? 'supplier' : 'general')
      form.supplierId = form.scope === 'general' ? '' : d.supplierId || ''
      form.name = d.name ? `${d.name}（新期）` : ''
      form.priceType = (d.priceType as 'purchase' | 'outsource' | 'vmi') || 'purchase'
      form.isDefault = Boolean(d.isDefault)
      form.currencyCode = d.currencyCode || 'CNY'
      form.taxIncluded = Boolean(d.taxIncluded)
      const oldEnd = d.effectiveTo ? formatDate(d.effectiveTo) : ''
      if (oldEnd && oldEnd !== '-') {
        const nextDay = new Date(`${oldEnd}T00:00:00Z`)
        nextDay.setUTCDate(nextDay.getUTCDate() + 1)
        form.effectiveFrom = nextDay.toISOString().slice(0, 10)
      } else {
        form.effectiveFrom = todayStr()
      }
      form.effectiveTo = ''
      form.replacedFromId = d.id
      form.replacedFromBillNo = d.billNo
      form.remark = `替换旧价目表 ${d.billNo}`
      const rawItems = (d.items || []).filter((it) => !it.closed)
      form.items = rawItems.map((it) => ({
        itemId: it.itemId,
        unitId: it.unitId || '',
        minQty: String(it.minQty ?? '1'),
        price: it.price !== null && it.price !== undefined ? String(it.price) : '0',
        taxRate: String(it.taxRate ?? defaultTaxRate.value),
        priceWithTax:
          it.priceWithTax !== null && it.priceWithTax !== undefined ? String(it.priceWithTax) : '0',
        leadTimeDays: it.leadTimeDays ?? 7,
        remark: it.remark || '',
      }))
      if (!form.items.length) form.items = [emptyLine()]
      emit('loaded', null)
    } else {
      resetForm()
      emit('loaded', null)
    }
    initialSnapshot = snapshot()
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function save(): Promise<PurPriceList | null> {
  if (form.scope === 'supplier' && !form.supplierId) {
    ElMessage.warning('供应商价目表必须选择供应商')
    return null
  }
  if (!form.effectiveFrom) {
    ElMessage.warning('请选择生效开始日期')
    return null
  }
  const validLines = form.items.filter((l) => l.itemId)
  if (!validLines.length) {
    ElMessage.warning('至少保留一条物料报价明细')
    return null
  }
  for (let i = 0; i < validLines.length; i++) {
    const l = validLines[i]
    if (toNumber(l.minQty) <= 0) {
      ElMessage.warning(`第 ${i + 1} 行起订量必须大于 0`)
      return null
    }
    if (toNumber(l.price) <= 0 && toNumber(l.priceWithTax) <= 0) {
      ElMessage.warning(`第 ${i + 1} 行请填写有效采购单价`)
      return null
    }
  }

  saving.value = true
  try {
    const payload = {
      name: form.name.trim(),
      scope: form.scope,
      supplierId: form.scope === 'general' ? null : form.supplierId,
      priceType: form.priceType,
      isDefault: form.isDefault,
      currencyCode: form.currencyCode || 'CNY',
      taxIncluded: form.taxIncluded,
      effectiveFrom: `${form.effectiveFrom}T00:00:00Z`,
      effectiveTo: form.effectiveTo ? `${form.effectiveTo}T23:59:59Z` : null,
      replacedFromId: form.replacedFromId || null,
      remark: form.remark.trim(),
      items: validLines.map((l) => ({
        itemId: l.itemId,
        unitId: l.unitId || itemMap.value.get(l.itemId)?.baseUnitId || '',
        minQty: l.minQty || '1',
        price: l.price || '0',
        taxRate: l.taxRate || '0',
        priceWithTax: l.priceWithTax || '0',
        leadTimeDays: Number(l.leadTimeDays || 0),
        remark: l.remark.trim(),
      })),
    }

    const saved = props.docId
      ? await updatePriceList(props.docId, payload)
      : await createPriceList(payload)
    ElMessage.success(props.docId ? '更新成功' : '创建成功')
    applyDetailToForm(saved)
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
  await ElMessageBox.confirm(`确认提交价目表「${currentDetail.value.billNo}」进入审批流程吗？`, '提交审批', {
    type: 'info',
  })
  const saved = await save()
  if (!saved) return false
  const updated = await submitPriceList(saved.id)
  ElMessage.success('已提交审批')
  applyDetailToForm(updated)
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
  () => [props.docId, props.replaceFromId, props.prefillScope],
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
        v-if="!readonly && form.replacedFromBillNo"
        type="info"
        :closable="false"
        class="mb-3"
        :title="`正在基于旧价目表「${form.replacedFromBillNo}」创建下期替换表：新表审核后不会自动修改旧表截止日期，如需停用旧表请在旧表点击「手动截止」。`"
      />
      <el-form :model="form" label-width="84px" size="small" :disabled="readonly">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
          <el-form-item label="价目范围" required>
            <el-radio-group v-model="form.scope" @change="onScopeChange">
              <el-radio-button value="supplier">供应商</el-radio-button>
              <el-radio-button value="general">通用</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <el-form-item v-if="form.scope === 'supplier'" label="供应商" required>
            <el-select
              v-model="form.supplierId"
              filterable
              placeholder="选择供应商"
              style="width: 100%"
              @change="onSupplierChange"
            >
              <el-option
                v-for="s in suppliers"
                :key="s.id"
                :label="`${s.supplierCode} ${s.supplierName}`"
                :value="s.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item v-else label="适用范围">
            <el-input model-value="全供应商通用（优先级低于供应商专属价目表）" disabled />
          </el-form-item>
          <el-form-item label="价目表名称">
            <el-input v-model="form.name" placeholder="如：2026Q1框架协议价 / 通用标准价" />
          </el-form-item>
          <el-form-item label="价格类型" required>
            <el-select v-model="form.priceType" style="width: 100%">
              <el-option
                v-for="opt in PRICE_TYPE_OPTIONS"
                :key="opt.value"
                :label="opt.label"
                :value="opt.value"
              />
            </el-select>
          </el-form-item>
          <el-form-item v-if="canViewPurPrice" label="币别" required>
            <el-select v-model="form.currencyCode" style="width: 100%">
              <el-option
                v-for="c in currencies"
                :key="c.currencyCode"
                :label="`${c.currencyCode} ${c.currencyName}`"
                :value="c.currencyCode"
              />
            </el-select>
          </el-form-item>
          <el-form-item v-if="canViewPurPrice" label="含税口径">
            <el-switch v-model="form.taxIncluded" active-text="含税定价" inactive-text="未税定价" />
          </el-form-item>
          <el-form-item label="默认价目表">
            <el-switch v-model="form.isDefault" active-text="是（同范围优先）" inactive-text="否" />
          </el-form-item>
          <el-form-item label="生效开始" required>
            <el-date-picker
              v-model="form.effectiveFrom"
              type="date"
              value-format="YYYY-MM-DD"
              style="width: 100%"
            />
          </el-form-item>
          <el-form-item label="生效截止">
            <el-date-picker
              v-model="form.effectiveTo"
              type="date"
              clearable
              placeholder="留空表示长期有效"
              value-format="YYYY-MM-DD"
              style="width: 100%"
            />
          </el-form-item>
          <el-form-item label="备注" class="md:col-span-3">
            <el-input v-model="form.remark" placeholder="调价背景、框架协议编号等说明" />
          </el-form-item>
        </div>
      </el-form>
      <div v-if="sourceRef" class="mt-1.5 border-t border-gray-100 pt-2.5 text-xs text-gray-500">
        替换自旧表：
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
        <el-tab-pane label="物料报价分录" name="items">
          <div class="mb-2.5 flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
              <el-button v-if="!readonly" type="primary" plain size="small" @click="addLine">
                + 新增物料报价
              </el-button>
              <el-button
                v-if="!readonly"
                v-perm="'pur:price_list:import'"
                size="small"
                :icon="Upload"
                @click="openItemImport"
              >
                导入明细
              </el-button>
              <el-button
                v-if="currentDetail?.id"
                v-perm="'pur:price_list:export'"
                size="small"
                :icon="Download"
                :loading="exporting"
                @click="handleExportItems"
              >
                导出明细
              </el-button>
              <el-button v-if="!readonly && canViewPurPrice" size="small" @click="calcBatchViaKit(form.taxIncluded)">
                按当前口径重算含/未税价
              </el-button>
              <span class="text-xs text-gray-500">
                同一物料可按不同起订量设置多段阶梯价；「基础资料参考价」仅供人工参考，不会自动作为正式报价带入
              </span>
            </div>
            <DocColumnSelector
              v-model="lineVisibleKeys"
              :columns="lineColumns"
              :presets="linePresets"
              :active-preset="lineActivePreset"
              @apply-preset="applyLinePreset"
              @reset="resetLineColumns"
            />
          </div>

          <el-table :data="form.items" border stripe size="small">
            <el-table-column type="index" label="#" width="45" align="center" />
            <el-table-column label="物料" min-width="230">
              <template #default="{ row }">
                <el-select
                  v-if="!readonly"
                  v-model="row.itemId"
                  filterable
                  placeholder="选择物料"
                  style="width: 100%"
                  @change="onItemChange(row)"
                >
                  <el-option
                    v-for="it in items"
                    :key="it.id"
                    :label="`${it.itemCode} ${it.itemName}${it.spec ? ' (' + it.spec + ')' : ''}`"
                    :value="it.id"
                  />
                </el-select>
                <div v-else :class="row.closed ? 'line-through text-gray-400' : ''">
                  {{ itemMap.get(row.itemId)?.itemCode || '' }}
                  {{ itemMap.get(row.itemId)?.itemName || '' }}
                  <span v-if="itemMap.get(row.itemId)?.spec" class="text-xs text-gray-400">
                    ({{ itemMap.get(row.itemId)?.spec }})
                  </span>
                </div>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('unit')" label="单位" width="75" align="center">
              <template #default="{ row }">
                {{ itemMap.get(row.itemId)?.baseUnitName || '-' }}
              </template>
            </el-table-column>
            <el-table-column label="起订量(≥)" width="105" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.minQty" size="small" />
                <span v-else class="tabular-nums">{{ formatQty(row.minQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="readonly && isColVisible('changeStatus')" label="行状态 / 变更" width="125" align="center">
              <template #default="{ row }">
                <div class="flex items-center justify-center gap-1">
                  <el-tag v-if="row.closed" type="danger" size="small">已停用</el-tag>
                  <el-tag
                    v-if="row.changeStatus && row.changeStatus !== 'none'"
                    :type="changeTypeTag(row.changeStatus)"
                    size="small"
                    class="cursor-pointer"
                    @click="openLineChange(row)"
                  >
                    {{ changeTypeLabel(row.changeStatus) }}
                    <span v-if="(row.changeCount || 0) > 1">({{ row.changeCount }})</span>
                  </el-tag>
                  <span v-else-if="!row.closed" class="text-gray-400">生效中</span>
                </div>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice && isColVisible('refPurPrice')" label="基础资料参考价(未税)" width="140" align="right">
              <template #default="{ row }">
                <span class="font-mono text-gray-400">{{ refPriceText(row.itemId) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="未税单价" width="115" align="right">
              <template #default="{ row }">
                <el-input
                  v-if="!readonly && !form.taxIncluded"
                  v-model="row.price"
                  size="small"
                  @change="recalcSingleLine(row, false)"
                />
                <span v-else class="font-mono text-gray-600">{{ formatPrice(row.price) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="85" align="right">
              <template #default="{ row }">
                <el-input
                  v-if="!readonly"
                  v-model="row.taxRate"
                  size="small"
                  @change="recalcSingleLine(row, form.taxIncluded)"
                />
                <span v-else class="tabular-nums">{{ row.taxRate }}%</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="含税单价" width="115" align="right">
              <template #default="{ row }">
                <el-input
                  v-if="!readonly && form.taxIncluded"
                  v-model="row.priceWithTax"
                  size="small"
                  @change="recalcSingleLine(row, true)"
                />
                <span v-else class="font-mono font-medium text-blue-600">{{ formatPrice(row.priceWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('leadTimeDays')" label="交期(天)" width="90" align="center">
              <template #default="{ row }">
                <el-input-number
                  v-if="!readonly"
                  v-model="row.leadTimeDays"
                  :min="0"
                  :controls="false"
                  size="small"
                  style="width: 72px"
                />
                <span v-else class="tabular-nums">{{ row.leadTimeDays }} 天</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('remark')" label="备注" min-width="120">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.remark" size="small" />
                <span v-else>{{ row.remark || '-' }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="!readonly" label="操作" width="60" align="center" fixed="right">
              <template #default="{ $index }">
                <el-button
                  link
                  type="danger"
                  size="small"
                  :disabled="form.items.length <= 1"
                  @click="removeLine($index)"
                >
                  删
                </el-button>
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

        <el-tab-pane v-if="currentDetail?.id" name="changes">
          <template #label>
            <span>价目变更记录</span>
            <el-badge v-if="relatedChanges.length" :value="relatedChanges.length" class="ml-1" type="warning" />
          </template>
          <div class="mb-2 flex items-center justify-between">
            <span class="text-xs text-gray-500">关联价目变更单（{{ relatedChanges.length }}）</span>
            <el-button
              v-if="currentDetail && canLaunchChangeOrReplace(currentDetail)"
              v-perm="'pur:price_change:add'"
              link
              type="warning"
              size="small"
              @click="goPriceChange(currentDetail)"
            >
              + 发起新价目变更
            </el-button>
          </div>
          <el-table v-loading="relatedChangesLoading" :data="relatedChanges" border stripe size="small" empty-text="暂无关联价目变更单">
            <el-table-column label="变更单号" width="180">
              <template #default="{ row }">
                <el-link
                  type="primary"
                  underline="never"
                  @click="router.push({ path: '/pur/price-change/edit', query: { id: row.id, mode: 'view' } })"
                >
                  {{ row.billNo }}
                </el-link>
                <el-tag size="small" type="warning" effect="plain" class="ml-1">第{{ row.changeSeq }}次</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="变更日期" width="105" align="center">
              <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
            </el-table-column>
            <el-table-column prop="itemCount" label="行数" width="65" align="center" />
            <el-table-column prop="changeReason" label="调价原因" min-width="160" show-overflow-tooltip />
            <el-table-column label="状态" width="90" align="center">
              <template #default="{ row }">
                <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
                  {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="生效时间" width="150">
              <template #default="{ row }">{{ formatDate(row.approvedAt) }}</template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail?.id" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="pur_price_list"
            :bill-id="currentDetail.id"
            :bill-no="currentDetail.billNo"
            :readonly="readonly"
          />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail?.id" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="pur_price_list" :bill-id="currentDetail.id" embedded />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail?.id" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="pur_price_list" :bill-id="currentDetail.id" />
        </el-tab-pane>
      </el-tabs>
    </div>

    <ImpExpDialog
      v-model="impVisible"
      provider-key="pur.price_list_item"
      title="导入价目表子项明细"
      tip="请下载纯子项行项目模板（无需填主表信息），按物料编码、起订量、单价填写后上传。"
      :extra="impExtra"
      :show-dedup="false"
      @imported="loadDoc"
    >
      <template #options>
        <div class="flex items-center gap-3 rounded bg-gray-50 px-3 py-2 text-xs">
          <span class="font-medium text-gray-600">合并方式：</span>
          <el-radio-group v-model="impMergeMode" size="small">
            <el-radio value="upsert">按物料+起订量覆盖并追加（推荐）</el-radio>
            <el-radio value="append">仅追加新行</el-radio>
            <el-radio value="replace">清空后全量重导</el-radio>
          </el-radio-group>
        </div>
      </template>
    </ImpExpDialog>

    <LineChangeDrawer
      v-model="lineChangeVisible"
      src-type="pur_price_list"
      :src-line-id="lineChangeLineId"
      :item-label="lineChangeLabel"
    />
  </div>
</template>

<style scoped>
.erp-doc-body-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
</style>
