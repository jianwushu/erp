<script setup lang="ts">
/**
 * 采购询价单表单主体（新建 / 编辑 / 查看共用，风格 A+ 双卡布局）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Plus } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  QUOTE_STATUS_OPTIONS,
  addRFQSuppliers,
  createRFQ,
  formatDate,
  formatPrice,
  formatQty,
  getRFQ,
  listPurOrgOptions,
  metaOf,
  removeRFQSupplier,
  submitRFQ,
  todayStr,
  updateRFQ,
  type PurCurrencyOption,
  type PurRFQ,
  type PurSupplierOption,
  type PurTaxRateOption,
} from '../../api'
import { type MdmItem } from '@/modules/mdm/api'
import {
  DocBodyCard,
  DocHeaderCard,
  DocKvField,
  useFieldPerm,
  type DocBodyTabDef,
} from '@/erp-kit'

interface EditableRFQItem {
  id?: string
  itemId: string
  unitId: string
  qty: string
  requiredDate: string
  targetPrice: string
  srcType?: string
  srcId?: string | null
  srcLineId?: string | null
  remark: string
  awardedSupplierName?: string
  awardedPrice?: string | number | null
}

interface EditableRFQSupplier {
  supplierId: string
  contactName: string
  contactPhone: string
  inviteStatus?: string
  quoteId?: string | null
  quoteBillNo?: string
  quoteStatus?: string
  quoteAmountWithTax?: string | number | null
  remark: string
}

const props = withDefaults(
  defineProps<{
    docId?: string
    readonly?: boolean
  }>(),
  {
    docId: '',
    readonly: false,
  },
)

const emit = defineEmits<{
  (e: 'saved', doc: PurRFQ): void
  (e: 'loaded', doc: PurRFQ | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
  (e: 'open-quote', payload: { rfqId: string; supplierId?: string; quoteId?: string }): void
  (
    e: 'master-loaded',
    payload: {
      items: MdmItem[]
      suppliers: PurSupplierOption[]
      currencies: PurCurrencyOption[]
      taxRates: PurTaxRateOption[]
    },
  ): void
}>()

const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')

const items = ref<MdmItem[]>([])
const suppliers = ref<PurSupplierOption[]>([])
const currencies = ref<PurCurrencyOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])
const currentDetail = ref<PurRFQ | null>(null)

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const supplierMap = computed(() => {
  const m = new Map<string, PurSupplierOption>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

const canQuoteCurrent = computed(() => {
  const d = currentDetail.value
  return Boolean(d && d.docStatus === 'approved' && !d.closed && d.rfqStatus !== 'awarded' && d.awardStatus !== 'pending')
})

const canManagePublishedSuppliers = computed(() => {
  const d = currentDetail.value
  return Boolean(
    props.readonly &&
      d &&
      d.docStatus === 'approved' &&
      !d.closed &&
      d.rfqStatus !== 'awarded' &&
      d.awardStatus !== 'pending' &&
      hasPerm('pur:rfq:edit'),
  )
})

const invitedSupplierIds = computed(() => {
  const set = new Set<string>()
  for (const s of form.suppliers) {
    if (s.supplierId) set.add(s.supplierId)
  }
  return set
})

const addSupDialogVisible = ref(false)
const addSupSaving = ref(false)
const addSupRows = ref<EditableRFQSupplier[]>([])

function openAddSuppliersDialog() {
  addSupRows.value = [emptySupplier()]
  addSupDialogVisible.value = true
}

function isSupplierOptionDisabledInAddDialog(supplierId: string, currentRowIndex: number): boolean {
  if (invitedSupplierIds.value.has(supplierId)) return true
  return addSupRows.value.some((r, idx) => idx !== currentRowIndex && r.supplierId === supplierId)
}

async function confirmAddSuppliers() {
  if (!currentDetail.value) return
  const valid = addSupRows.value
    .filter((s) => s.supplierId)
    .map((s) => ({
      supplierId: s.supplierId,
      contactName: s.contactName.trim(),
      contactPhone: s.contactPhone.trim(),
      remark: s.remark.trim(),
    }))
  if (!valid.length) {
    ElMessage.warning('请至少选择一家要增补的供应商')
    return
  }
  addSupSaving.value = true
  try {
    const updated = await addRFQSuppliers(currentDetail.value.id, valid)
    applyDetail(updated)
    emit('loaded', updated)
    addSupDialogVisible.value = false
    ElMessage.success(`已增补 ${valid.length} 家受邀供应商`)
  } finally {
    addSupSaving.value = false
  }
}

async function handleRemoveSupplier(row: EditableRFQSupplier) {
  if (!currentDetail.value) return
  const sup = supplierMap.value.get(row.supplierId)
  const label = sup ? `${sup.supplierCode} ${sup.supplierName}` : row.supplierId
  await ElMessageBox.confirm(`确认将「${label}」移出本次询价的受邀供应商名单？`, '移出受邀供应商', {
    confirmButtonText: '确认移出',
    cancelButtonText: '取消',
    type: 'warning',
  })
  const updated = await removeRFQSupplier(currentDetail.value.id, row.supplierId)
  applyDetail(updated)
  emit('loaded', updated)
  ElMessage.success('已移出受邀供应商')
}

const activeStep = computed(() => {
  const d = currentDetail.value
  if (!d) return 0
  if (d.docStatus !== 'approved') return 0
  if (d.rfqStatus === 'awarded') {
    return d.pushedOrderNos && d.pushedOrderNos.length > 0 ? 4 : 3
  }
  if ((d.quotedCount || 0) > 0 || d.rfqStatus === 'evaluating') return 2
  return 1
})

const form = reactive({
  billNo: '',
  title: '',
  billDate: todayStr(),
  deadlineAt: '',
  currencyCode: 'CNY',
  taxIncluded: true,
  remark: '',
  items: [] as EditableRFQItem[],
  suppliers: [] as EditableRFQSupplier[],
})

let initialSnapshot = ''
function snapshot(): string {
  return JSON.stringify(form)
}

function isDirty(): boolean {
  if (props.readonly) return false
  return snapshot() !== initialSnapshot
}

watch(
  form,
  () => {
    emit('dirtyChange', isDirty())
  },
  { deep: true },
)

const isSourceLocked = computed(() =>
  Boolean(currentDetail.value?.sourcePrId || form.items.some((l) => Boolean(l.srcId || l.srcLineId))),
)

const currencyDisplay = computed(() => {
  const c = currencies.value.find((cur) => cur.currencyCode === form.currencyCode)
  return c ? `${c.currencyCode} ${c.currencyName}` : form.currencyCode
})

const extraTabs = computed<DocBodyTabDef[]>(() => [
  {
    name: 'suppliers',
    label: '受邀供应商',
    count: form.suppliers.filter((s) => s.supplierId).length,
    visible: true,
  },
])

function emptyItem(): EditableRFQItem {
  return { itemId: '', unitId: '', qty: '1', requiredDate: '', targetPrice: '0', remark: '' }
}

function emptySupplier(): EditableRFQSupplier {
  return { supplierId: '', contactName: '', contactPhone: '', remark: '' }
}

function onItemChange(line: EditableRFQItem) {
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.unitId = it.baseUnitId || ''
}

function supplierQuoteStatusMeta(row: EditableRFQSupplier) {
  if (row.quoteStatus) return metaOf(QUOTE_STATUS_OPTIONS, row.quoteStatus)
  if (row.inviteStatus === 'quoted') return { value: 'confirmed', label: '已报价', tagType: 'success' as const }
  return { value: 'pending', label: '待报价', tagType: 'info' as const }
}

function goOrderList(billNo?: string) {
  void router.push({ path: '/pur/order', query: billNo ? { billNo } : undefined })
}

function resetForm() {
  currentDetail.value = null
  activeTab.value = 'items'
  form.billNo = ''
  form.title = ''
  form.billDate = todayStr()
  form.deadlineAt = ''
  form.currencyCode = 'CNY'
  form.taxIncluded = true
  form.remark = ''
  form.items = [emptyItem()]
  form.suppliers = [emptySupplier()]
}

function applyDetail(d: PurRFQ) {
  currentDetail.value = d
  form.billNo = d.billNo
  form.title = d.title || ''
  form.billDate = formatDate(d.billDate) === '-' ? todayStr() : formatDate(d.billDate)
  form.deadlineAt = d.deadlineAt ? d.deadlineAt.slice(0, 16) : ''
  form.currencyCode = d.currencyCode || 'CNY'
  form.taxIncluded = Boolean(d.taxIncluded)
  form.remark = d.remark || ''
  form.items = (d.items || []).map((it) => ({
    id: it.id,
    itemId: it.itemId,
    unitId: it.unitId || '',
    qty: String(it.qty ?? '1'),
    requiredDate: it.requiredDate ? formatDate(it.requiredDate) : '',
    targetPrice: it.targetPrice != null ? String(it.targetPrice) : '0',
    srcType: it.srcType || '',
    srcId: it.srcId || null,
    srcLineId: it.srcLineId || null,
    remark: it.remark || '',
    awardedSupplierName: it.awardedSupplierName,
    awardedPrice: it.awardedPrice,
  }))
  if (!form.items.length && !props.readonly) form.items = [emptyItem()]
  form.suppliers = (d.suppliers || []).map((s) => ({
    supplierId: s.supplierId,
    contactName: s.contactName || '',
    contactPhone: s.contactPhone || '',
    inviteStatus: s.inviteStatus,
    quoteId: s.quoteId,
    quoteBillNo: s.quoteBillNo,
    quoteStatus: s.quoteStatus,
    quoteAmountWithTax: s.quoteAmountWithTax,
    remark: s.remark || '',
  }))
}

async function loadMaster() {
  const orgRes = await listPurOrgOptions()
  items.value = (orgRes.items || []) as unknown as MdmItem[]
  suppliers.value = orgRes.suppliers || []
  currencies.value = orgRes.currencies || []
  taxRates.value = orgRes.taxRates || []
  emit('master-loaded', {
    items: items.value,
    suppliers: suppliers.value,
    currencies: currencies.value,
    taxRates: taxRates.value,
  })
}

async function loadDoc() {
  loading.value = true
  emit('loading', true)
  try {
    if (props.docId) {
      const d = await getRFQ(props.docId)
      applyDetail(d)
      emit('loaded', d)
    } else {
      resetForm()
      emit('loaded', null)
    }
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function save(): Promise<PurRFQ | null> {
  const validItems = form.items.filter((i) => i.itemId)
  if (!validItems.length) {
    ElMessage.warning('请至少填写一条询价物料')
    return null
  }
  saving.value = true
  try {
    const payload = {
      title: form.title.trim(),
      billDate: form.billDate ? `${form.billDate}T00:00:00Z` : undefined,
      deadlineAt: form.deadlineAt ? new Date(form.deadlineAt).toISOString() : null,
      currencyCode: form.currencyCode,
      taxIncluded: form.taxIncluded,
      remark: form.remark.trim(),
      items: validItems.map((i) => ({
        itemId: i.itemId,
        unitId: i.unitId || itemMap.value.get(i.itemId)?.baseUnitId || '',
        qty: i.qty || '1',
        requiredDate: i.requiredDate ? `${i.requiredDate}T00:00:00Z` : null,
        targetPrice: i.targetPrice || '0',
        srcType: i.srcType || '',
        srcId: i.srcId || null,
        srcLineId: i.srcLineId || null,
        remark: i.remark.trim(),
      })),
      suppliers: form.suppliers
        .filter((s) => s.supplierId)
        .map((s) => ({
          supplierId: s.supplierId,
          contactName: s.contactName.trim(),
          contactPhone: s.contactPhone.trim(),
          remark: s.remark.trim(),
        })),
    }
    const saved = props.docId ? await updateRFQ(props.docId, payload) : await createRFQ(payload)
    ElMessage.success(props.docId ? '询价单已更新' : '询价单已创建')
    applyDetail(saved)
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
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
  if (!currentDetail.value && !props.docId) {
    const saved = await save()
    if (!saved) return false
    await ElMessageBox.confirm(
      `确认发布采购询价单「${saved.billNo}」？发布后将直接进入询价中，可录入供应商报价。`,
      '发布询价',
    )
    await submitRFQ(saved.id)
    ElMessage.success('询价单已发布，进入询价中')
    emit('saved', saved)
    return true
  }
  if (!currentDetail.value) return false
  await ElMessageBox.confirm(
    `确认发布采购询价单「${currentDetail.value.billNo}」？发布后将直接进入询价中，可录入供应商报价。`,
    '发布询价',
  )
  const saved = await save()
  if (!saved) return false
  await submitRFQ(saved.id)
  ElMessage.success('询价单已发布，进入询价中')
  emit('saved', saved)
  return true
}

let masterReady = false
onMounted(async () => {
  await loadMaster()
  masterReady = true
  await loadDoc()
})

watch(
  () => props.docId,
  () => {
    if (!masterReady) return
    void loadDoc()
  },
)

watch(
  () => props.readonly,
  (ro) => {
    if (!ro) activeTab.value = 'items'
  },
)

defineExpose({ handleSave, handleSubmit, isDirty, reload: loadDoc })
</script>

<template>
  <div v-loading="loading" class="space-y-3.5">
    <!-- ==================== 卡 1：表头卡片 ==================== -->
    <DocHeaderCard :audit-doc="currentDetail">
      <div v-if="readonly && currentDetail" class="span-4 mb-1 rounded-lg bg-slate-50 px-4 py-2.5">
        <el-steps :active="activeStep" finish-status="success" simple>
          <el-step title="发布询价" />
          <el-step title="收集报价" />
          <el-step title="比价定标" />
          <el-step title="下推订单" />
        </el-steps>
        <div v-if="currentDetail.pushedOrderNos?.length" class="mt-2 flex flex-wrap items-center gap-2 text-xs text-slate-600">
          <span>已生成采购订单：</span>
          <el-link
            v-for="no in currentDetail.pushedOrderNos"
            :key="no"
            type="success"
            underline="never"
            class="font-mono"
            @click="goOrderList(no)"
          >
            {{ no }}
          </el-link>
        </div>
      </div>

      <DocKvField label="询价主题" :span="2" required :readonly="readonly" :value="form.title">
        <el-input v-model="form.title" size="small" placeholder="如：2026Q2 不锈钢板集中询价" />
      </DocKvField>

      <DocKvField label="询价日期" required num :readonly="readonly" :value="form.billDate">
        <el-date-picker v-model="form.billDate" type="date" size="small" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>

      <DocKvField label="报价截止" num :readonly="readonly" :value="form.deadlineAt">
        <el-date-picker v-model="form.deadlineAt" type="datetime" size="small" value-format="YYYY-MM-DD HH:mm" style="width: 100%" />
      </DocKvField>

      <DocKvField v-if="canViewPurPrice" label="币别" :readonly="readonly" :value="currencyDisplay">
        <el-select v-model="form.currencyCode" size="small" style="width: 100%">
          <el-option v-for="c in currencies" :key="c.currencyCode" :label="`${c.currencyCode} ${c.currencyName}`" :value="c.currencyCode" />
        </el-select>
      </DocKvField>

      <DocKvField v-if="canViewPurPrice" label="含税口径" :readonly="readonly" :value="form.taxIncluded ? '含税' : '未税'">
        <el-switch v-model="form.taxIncluded" active-text="含税" inactive-text="未税" />
      </DocKvField>

      <DocKvField label="备注" :span="canViewPurPrice ? 2 : 4" multiline :readonly="readonly" :value="form.remark">
        <el-input
          v-model="form.remark"
          type="textarea"
          size="small"
          :autosize="{ minRows: 1, maxRows: 4 }"
          placeholder="交货要求、质保要求等"
        />
      </DocKvField>
    </DocHeaderCard>

    <!-- ==================== 卡 2：明细与关联页签卡片 ==================== -->
    <DocBodyCard
      v-model="activeTab"
      items-label="询价物料明细"
      :items-count="form.items.length"
      :extra-tabs="extraTabs"
      bill-type="pur_rfq"
      :bill-id="currentDetail?.id || ''"
      :bill-no="currentDetail?.billNo || ''"
      :readonly="readonly"
    >
      <template #toolbar>
        <div class="ml-auto">
          <el-button
            v-if="!readonly && !isSourceLocked"
            size="small"
            class="!border-dashed"
            :icon="Plus"
            @click="form.items.push(emptyItem())"
          >
            新增询价物料
          </el-button>
        </div>
      </template>

      <el-table :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column type="index" label="#" width="46" fixed="left" align="center" />

        <el-table-column label="物料" min-width="230" fixed="left">
          <template #default="{ row }">
            <el-select
              v-if="!readonly && !row.srcLineId"
              v-model="row.itemId"
              filterable
              size="small"
              placeholder="选择物料"
              class="erp-cell-select w-full"
              @change="onItemChange(row)"
            >
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}${it.spec ? ' (' + it.spec + ')' : ''}`" :value="it.id" />
            </el-select>
            <div v-else class="min-w-0 py-0.5">
              <div class="font-mono text-xs font-semibold leading-snug text-slate-900">
                {{ itemMap.get(row.itemId)?.itemCode || '—' }}
              </div>
              <div class="mt-0.5 line-clamp-2 text-xs leading-snug text-slate-500">
                {{ itemMap.get(row.itemId)?.itemName || '—' }}
                <span v-if="itemMap.get(row.itemId)?.spec">· {{ itemMap.get(row.itemId)?.spec }}</span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="单位" width="60" align="center">
          <template #default="{ row }">
            <span class="text-slate-500">{{ itemMap.get(row.itemId)?.baseUnitName || '—' }}</span>
          </template>
        </el-table-column>

        <el-table-column label="询价数量" width="110" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.qty" size="small" class="erp-cell-input is-num" />
            <strong v-else class="erp-num font-semibold text-slate-900">{{ formatQty(row.qty) }}</strong>
          </template>
        </el-table-column>

        <el-table-column label="需求日期" width="132">
          <template #default="{ row }">
            <el-date-picker v-if="!readonly" v-model="row.requiredDate" type="date" value-format="YYYY-MM-DD" size="small" class="erp-cell-input" style="width: 118px" />
            <span v-else class="erp-num">{{ formatDate(row.requiredDate) }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" label="目标价(含税)" width="118" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.targetPrice" size="small" class="erp-cell-input is-num" />
            <span v-else class="erp-num text-slate-800">{{ formatPrice(row.targetPrice) }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="readonly" label="中标供应商 / 中标价(含税)" min-width="190">
          <template #default="{ row }">
            <template v-if="row.awardedSupplierName">
              <span class="erp-status-badge is-success"><i class="dot" />{{ row.awardedSupplierName }}</span>
              <span v-if="canViewPurPrice && row.awardedPrice != null" class="erp-num ml-2 font-semibold text-emerald-700">
                {{ formatPrice(row.awardedPrice) }}
              </span>
            </template>
            <span v-else class="text-slate-400">待定标</span>
          </template>
        </el-table-column>

        <el-table-column label="备注" min-width="130">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.remark" size="small" placeholder="备注" class="erp-cell-input" />
            <span v-else class="text-slate-600">{{ row.remark || '—' }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="!readonly" label="操作" width="58" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link size="small" :icon="Delete" class="!text-slate-500 hover:!text-red-600" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)" />
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>共 <strong class="font-semibold text-slate-900">{{ form.items.filter((i) => i.itemId).length }}</strong> 行询价物料</span>
        <span class="text-slate-300">·</span>
        <span>受邀供应商 <strong class="font-semibold text-slate-900">{{ form.suppliers.filter((s) => s.supplierId).length }}</strong> 家</span>
      </template>

      <template v-if="canViewPurPrice" #footer-right>
        <span class="erp-summary-item">
          计价口径<strong>{{ form.taxIncluded ? '含税' : '未税' }}</strong>
        </span>
      </template>

      <!-- ==================== 扩展页签：受邀供应商 ==================== -->
      <template #tab-suppliers>
        <div class="mb-3 flex items-center justify-between text-xs text-slate-500">
          <span>受邀供应商与报价进度（{{ form.suppliers.filter((s) => s.supplierId).length }} 家）</span>
          <el-button v-if="!readonly" size="small" class="!border-dashed" :icon="Plus" @click="form.suppliers.push(emptySupplier())">
            添加受邀供应商
          </el-button>
          <el-button v-else-if="canManagePublishedSuppliers" size="small" class="!border-dashed" :icon="Plus" @click="openAddSuppliersDialog">
            增补供应商
          </el-button>
        </div>

        <div class="overflow-hidden rounded-[10px] border border-slate-200">
          <el-table :data="form.suppliers" class="erp-bill-table" size="small" empty-text="暂未指定受邀供应商">
            <el-table-column label="供应商" min-width="210">
              <template #default="{ row }">
                <el-select v-if="!readonly" v-model="row.supplierId" filterable placeholder="选择供应商" class="erp-cell-select w-full">
                  <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
                </el-select>
                <span v-else class="font-medium text-slate-900">
                  {{ supplierMap.get(row.supplierId)?.supplierCode }} {{ supplierMap.get(row.supplierId)?.supplierName }}
                </span>
              </template>
            </el-table-column>
            <el-table-column label="联系人" width="120">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.contactName" size="small" class="erp-cell-input" />
                <span v-else>{{ row.contactName || '—' }}</span>
              </template>
            </el-table-column>
            <el-table-column label="联系电话" width="140">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.contactPhone" size="small" class="erp-cell-input" />
                <span v-else class="erp-num">{{ row.contactPhone || '—' }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="readonly" label="报价状态" width="100" align="center">
              <template #default="{ row }">
                <el-tag :type="supplierQuoteStatusMeta(row).tagType" size="small">
                  {{ supplierQuoteStatusMeta(row).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column v-if="readonly && canViewPurPrice" label="含税报价总额" width="136" align="right">
              <template #default="{ row }">
                <span v-if="row.quoteAmountWithTax != null" class="erp-num font-semibold text-slate-900">
                  {{ form.currencyCode }} {{ formatPrice(row.quoteAmountWithTax) }}
                </span>
                <span v-else class="text-slate-400">—</span>
              </template>
            </el-table-column>
            <el-table-column v-if="readonly" label="报价单 / 操作" width="175" align="center">
              <template #default="{ row }">
                <template v-if="row.quoteId">
                  <el-link
                    type="primary"
                    underline="never"
                    class="font-mono text-xs"
                    @click="emit('open-quote', { rfqId: currentDetail!.id, supplierId: row.supplierId, quoteId: row.quoteId })"
                  >
                    {{ row.quoteBillNo || '查看报价' }}
                  </el-link>
                  <el-button
                    v-if="(row.quoteStatus === 'draft' || row.quoteStatus === 'rejected') && canQuoteCurrent"
                    link
                    type="success"
                    size="small"
                    class="ml-2"
                    @click="emit('open-quote', { rfqId: currentDetail!.id, supplierId: row.supplierId, quoteId: row.quoteId })"
                  >
                    去确认
                  </el-button>
                </template>
                <template v-else>
                  <el-button
                    v-if="canQuoteCurrent"
                    v-perm="'pur:quote:add'"
                    link
                    type="primary"
                    size="small"
                    @click="emit('open-quote', { rfqId: currentDetail!.id, supplierId: row.supplierId })"
                  >
                    录入报价
                  </el-button>
                  <el-button
                    v-if="canManagePublishedSuppliers && row.inviteStatus !== 'quoted'"
                    link
                    type="danger"
                    size="small"
                    class="ml-2"
                    @click="handleRemoveSupplier(row)"
                  >
                    移出
                  </el-button>
                  <span v-if="!canQuoteCurrent && !canManagePublishedSuppliers" class="text-xs text-slate-400">
                    {{ currentDetail?.docStatus !== 'approved' ? '发布后可录' : '—' }}
                  </span>
                </template>
              </template>
            </el-table-column>
            <el-table-column v-if="!readonly" label="操作" width="58" align="center">
              <template #default="{ $index }">
                <el-button link size="small" :icon="Delete" class="!text-slate-500 hover:!text-red-600" @click="form.suppliers.splice($index, 1)" />
              </template>
            </el-table-column>
          </el-table>
        </div>
      </template>
    </DocBodyCard>

    <el-dialog v-model="addSupDialogVisible" title="增补受邀供应商" width="680px" destroy-on-close append-to-body>
      <div class="mb-2.5 flex items-center justify-between text-xs text-gray-500">
        <span>询价发布后物料明细已冻结，可在定标前中途增补受邀供应商参与报价。</span>
        <el-button type="primary" plain size="small" @click="addSupRows.push(emptySupplier())">+ 添加一行</el-button>
      </div>
      <el-table :data="addSupRows" border size="small">
        <el-table-column label="供应商" min-width="220">
          <template #default="{ row, $index }">
            <el-select v-model="row.supplierId" filterable placeholder="选择供应商" style="width: 100%">
              <el-option
                v-for="s in suppliers"
                :key="s.id"
                :label="`${s.supplierCode} ${s.supplierName}${invitedSupplierIds.has(s.id) ? ' (已受邀)' : ''}`"
                :value="s.id"
                :disabled="isSupplierOptionDisabledInAddDialog(s.id, $index)"
              />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="联系人" width="110">
          <template #default="{ row }">
            <el-input v-model="row.contactName" size="small" placeholder="可选" />
          </template>
        </el-table-column>
        <el-table-column label="联系电话" width="130">
          <template #default="{ row }">
            <el-input v-model="row.contactPhone" size="small" placeholder="可选" />
          </template>
        </el-table-column>
        <el-table-column label="操作" width="55" align="center">
          <template #default="{ $index }">
            <el-button link type="danger" size="small" :disabled="addSupRows.length <= 1" @click="addSupRows.splice($index, 1)">删</el-button>
          </template>
        </el-table-column>
      </el-table>
      <template #footer>
        <el-button @click="addSupDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="addSupSaving" @click="confirmAddSuppliers">确认增补</el-button>
      </template>
    </el-dialog>
  </div>
</template>
