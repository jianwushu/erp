<script setup lang="ts">
import { hasPerm } from '@/kernel/directives/perm'
/**
 * 销售价目变更单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
 * 支持通过 priceListId 预填目标销售价目表；通过 defineExpose 暴露 handleSave/handleSubmit/isDirty。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'
import {
  DocHeaderCard,
  DocKvField,
  DocBodyCard,
  RemoteSelect,
  TaxRateSelect,
  useFieldPerm,
  type RemoteSelectFallback,
} from '@/erp-kit'
import {
  createPriceChange,
  formatDate,
  formatPrice,
  formatQty,
  getPriceChange,
  getPriceList,
  listPriceLists,
  listSalOrgOptions,
  pageSalItemOptions,
  submitPriceChange,
  todayStr,
  updatePriceChange,
  type SalItemOption,
  type SalPriceChange,
  type SalPriceList,
  type SalTaxRateOption,
} from '@/modules/erp/sal/api'

const props = withDefaults(
  defineProps<{
    /** 空表示新建，否则为编辑/查看的价目变更单 ID */
    orderId?: string
    /** 新建时可选预选的目标价目表 ID */
    priceListId?: string
    /** 是否只读查看模式 */
    readonly?: boolean
  }>(),
  { orderId: '', priceListId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', detail: SalPriceChange): void
  (e: 'loaded', detail: SalPriceChange | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const { t } = useI18n()
const { canViewSalPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')

const activePriceLists = ref<SalPriceList[]>([])
const taxRates = ref<SalTaxRateOption[]>([])
const currentDetail = ref<SalPriceChange | null>(null)
const selectedPriceList = ref<SalPriceList | null>(null)

function fetchItemPage(params: { keyword: string; page: number; pageSize: number }) {
  return pageSalItemOptions(params)
}

function lineItemFallback(row: ChangeLineForm): RemoteSelectFallback | null {
  if (!row.itemId) return null
  const label = `${row.itemCode || ''} ${row.itemName || ''}`.trim()
  return label ? { value: row.itemId, label } : null
}

interface ChangeLineForm {
  changeType: 'modify' | 'add' | 'cancel'
  priceListItemId?: string
  itemId: string
  itemCode?: string
  itemName?: string
  unitId: string
  unitName?: string
  minQty: string
  oldPrice: string
  newPrice: string
  oldPriceWithTax: string
  newPriceWithTax: string
  oldFloorPrice: string
  newFloorPrice: string
  oldFloorPriceWithTax: string
  newFloorPriceWithTax: string
  oldTaxRate: string
  newTaxRate: string
  newClosed: boolean
  remark: string
}

const form = reactive({
  priceListId: '',
  billDate: todayStr(),
  changeReason: '',
  remark: '',
  items: [] as ChangeLineForm[],
})

let initialSnapshot = ''
let refsLoaded = false

function snapshot(): string {
  return JSON.stringify(form)
}

async function loadRefs() {
  if (props.readonly || refsLoaded) return
  const [plRes, orgRes] = await Promise.all([
    hasPerm('sal:price_list:list')
      ? listPriceLists({ status: 'approved', page: 1, pageSize: 200 }).catch(() => ({ list: [] as SalPriceList[] }))
      : Promise.resolve({ list: [] as SalPriceList[] }),
    listSalOrgOptions(['taxRates']).catch(() => ({ taxRates: [] as SalTaxRateOption[] })),
  ])
  activePriceLists.value = (plRes.list || []).filter((p: SalPriceList) => !p.closed)
  taxRates.value = orgRes?.taxRates || []
  refsLoaded = true
}

async function handleSelectPriceList(plId: string) {
  if (!plId) {
    selectedPriceList.value = null
    form.items = []
    return
  }
  const pl = await getPriceList(plId)
  selectedPriceList.value = pl
  form.items = (pl.items || [])
    .filter((it) => !it.closed)
    .map((it) => ({
      changeType: 'modify' as const,
      priceListItemId: it.id,
      itemId: it.itemId,
      itemCode: it.itemCode,
      itemName: it.itemName,
      unitId: it.unitId,
      unitName: it.unitName,
      minQty: String(it.minQty || '1'),
      oldPrice: String(it.price ?? '0'),
      newPrice: String(it.price ?? '0'),
      oldPriceWithTax: String(it.priceWithTax ?? '0'),
      newPriceWithTax: String(it.priceWithTax ?? '0'),
      oldFloorPrice: String(it.floorPrice ?? '0'),
      newFloorPrice: String(it.floorPrice ?? '0'),
      oldFloorPriceWithTax: String(it.floorPriceWithTax ?? '0'),
      newFloorPriceWithTax: String(it.floorPriceWithTax ?? '0'),
      oldTaxRate: String(it.taxRate ?? '13'),
      newTaxRate: String(it.taxRate ?? '13'),
      newClosed: false,
      remark: '',
    }))
}

async function resetForCreate(prefillPriceListId = '') {
  currentDetail.value = null
  selectedPriceList.value = null
  activeTab.value = 'items'
  emit('loaded', null)
  Object.assign(form, {
    priceListId: prefillPriceListId,
    billDate: todayStr(),
    changeReason: '',
    remark: '',
    items: [],
  })
  if (prefillPriceListId) {
    loading.value = true
    emit('loading', true)
    try {
      await handleSelectPriceList(prefillPriceListId)
    } finally {
      loading.value = false
      emit('loading', false)
    }
  }
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
}

async function loadDetail(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getPriceChange(id)
    currentDetail.value = detail
    emit('loaded', detail)
    Object.assign(form, {
      priceListId: detail.priceListId,
      billDate: formatDate(detail.billDate),
      changeReason: detail.changeReason || '',
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        changeType: (it.changeType as 'modify' | 'add' | 'cancel') || 'modify',
        priceListItemId: it.priceListItemId || undefined,
        itemId: it.itemId,
        itemCode: it.itemCode,
        itemName: it.itemName,
        unitId: it.unitId,
        unitName: it.unitName,
        minQty: String(it.minQty || '1'),
        oldPrice: String(it.oldPrice ?? '0'),
        newPrice: String(it.newPrice ?? '0'),
        oldPriceWithTax: String(it.oldPriceWithTax ?? '0'),
        newPriceWithTax: String(it.newPriceWithTax ?? '0'),
        oldFloorPrice: String(it.oldFloorPrice ?? '0'),
        newFloorPrice: String(it.newFloorPrice ?? '0'),
        oldFloorPriceWithTax: String(it.oldFloorPriceWithTax ?? '0'),
        newFloorPriceWithTax: String(it.newFloorPriceWithTax ?? '0'),
        oldTaxRate: String(it.oldTaxRate ?? '13'),
        newTaxRate: String(it.newTaxRate ?? '13'),
        newClosed: Boolean(it.newClosed),
        remark: it.remark || '',
      })),
    })
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

let mountedDone = false

onMounted(async () => {
  const tasks: Promise<unknown>[] = []
  if (!props.readonly) {
    tasks.push(loadRefs())
  }
  if (props.orderId) {
    tasks.push(loadDetail(props.orderId))
  } else {
    tasks.push(resetForCreate(props.priceListId))
  }
  await Promise.all(tasks)
  mountedDone = true
})

watch(
  () => [props.orderId, props.priceListId, props.readonly] as const,
  async ([id, plId, ro], [oldId, oldPlId, oldRo]) => {
    if (!mountedDone) return
    if (!ro && oldRo && !refsLoaded) {
      await loadRefs()
    }
    if (id !== oldId || plId !== oldPlId) {
      if (id) {
        await loadDetail(id)
      } else {
        await resetForCreate(plId)
      }
    }
  },
)

function addNewItemLine() {
  form.items.push({
    changeType: 'add',
    itemId: '',
    unitId: '',
    minQty: '1',
    oldPrice: '0',
    newPrice: '0',
    oldPriceWithTax: '0',
    newPriceWithTax: '0',
    oldFloorPrice: '0',
    newFloorPrice: '0',
    oldFloorPriceWithTax: '0',
    newFloorPriceWithTax: '0',
    oldTaxRate: '13',
    newTaxRate: '13',
    newClosed: false,
    remark: '',
  })
}

function handleNewLineItemSelected(line: ChangeLineForm, info: SalItemOption | null) {
  if (!info) return
  line.itemCode = info.itemCode
  line.itemName = info.itemName
  line.unitId = info.baseUnitId || ''
  line.unitName = info.baseUnitName || ''
}

function buildPayload() {
  return {
    priceListId: form.priceListId,
    billDate: `${form.billDate}T00:00:00Z`,
    changeReason: form.changeReason,
    remark: form.remark,
    items: form.items.map((l) => ({
      changeType: l.newClosed && l.priceListItemId ? 'cancel' : l.changeType,
      priceListItemId: l.priceListItemId || null,
      itemId: l.itemId,
      unitId: l.unitId,
      minQty: l.minQty || '1',
      newPrice: l.newPrice || '0',
      newPriceWithTax: l.newPriceWithTax || '0',
      newFloorPrice: l.newFloorPrice || '0',
      newFloorPriceWithTax: l.newFloorPriceWithTax || '0',
      newTaxRate: l.newTaxRate || '13',
      newClosed: l.changeType === 'cancel' ? true : l.newClosed,
      remark: l.remark,
    })),
  }
}

async function save(): Promise<SalPriceChange | null> {
  if (!form.priceListId) {
    ElMessage.warning(t('sal.priceChange.priceListRequiredWarning'))
    return null
  }
  if (!form.items.length) {
    ElMessage.warning(t('sal.priceChange.itemsRequiredWarning'))
    return null
  }
  saving.value = true
  try {
    const payload = buildPayload()
    let res: SalPriceChange
    if (!props.orderId) {
      res = await createPriceChange(payload)
      ElMessage.success(t('sal.priceChange.createdMsg'))
    } else {
      res = await updatePriceChange(props.orderId, payload)
      ElMessage.success(t('sal.priceChange.updatedMsg'))
    }
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    return res
  } finally {
    saving.value = false
  }
}

async function handleSave(): Promise<boolean> {
  if (saving.value) return false
  const res = await save()
  if (!res) return false
  emit('saved', res)
  return true
}

async function handleSubmit(): Promise<boolean> {
  if (saving.value) return false
  const tip = currentDetail.value
    ? t('sal.priceChange.submitConfirm', { billNo: currentDetail.value.billNo })
    : t('sal.priceChange.submitCreateConfirm', '确认保存并提交此销售价目变更单审批？')
  try {
    await ElMessageBox.confirm(tip, t('sal.common.confirmSubmitApprovalTitle'))
  } catch {
    return false
  }
  const saved = await save()
  if (!saved) return false
  saving.value = true
  try {
    const submitted = await submitPriceChange(saved.id)
    ElMessage.success(submitted.docStatus === 'pending' ? t('sal.common.submittedMsg') : t('sal.common.approvedDirectMsg'))
    emit('saved', submitted)
    return true
  } finally {
    saving.value = false
  }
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

async function reload() {
  if (props.orderId) {
    await loadDetail(props.orderId)
  } else {
    await resetForCreate(props.priceListId)
  }
}

const priceListViewLabel = computed(() => {
  if (currentDetail.value?.priceListBillNo) return currentDetail.value.priceListBillNo
  const pl = activePriceLists.value.find((p) => p.id === form.priceListId)
  return pl ? `${pl.billNo} · ${pl.name || pl.customerName || pl.priceLevel}` : ''
})

defineExpose({ handleSave, handleSubmit, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <DocHeaderCard :audit-doc="currentDetail">
      <DocKvField
        :label="t('sal.priceChange.colPriceListBillNo')"
        required
        :readonly="readonly"
        :locked="!readonly && Boolean(orderId)"
        :value="priceListViewLabel"
      >
        <el-select
          v-model="form.priceListId"
          filterable
          :disabled="Boolean(orderId)"
          style="width: 100%"
          @change="handleSelectPriceList"
        >
          <el-option
            v-for="pl in activePriceLists"
            :key="pl.id"
            :label="`${pl.billNo} · ${pl.name || pl.customerName || pl.priceLevel}`"
            :value="pl.id"
          />
        </el-select>
      </DocKvField>
      <DocKvField :label="t('sal.priceChange.changeDate')" required :readonly="readonly" mono :value="form.billDate">
        <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>
      <DocKvField :label="t('sal.priceChange.colChangeReason')" :span="2" :readonly="readonly" :value="form.changeReason">
        <el-input v-model="form.changeReason" :placeholder="t('sal.priceChange.changeReasonPlaceholder')" />
      </DocKvField>
      <DocKvField :label="t('sal.common.remark')" :span="4" :readonly="readonly" :value="form.remark">
        <el-input v-model="form.remark" :placeholder="t('sal.common.remarkPlaceholder')" />
      </DocKvField>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="sal_price_change"
      :bill-id="currentDetail?.id"
      :bill-no="currentDetail?.billNo"
      :readonly="readonly"
      :items-label="t('sal.priceChange.itemsLabel')"
      :items-count="form.items.length"
    >
      <template #toolbar>
        <div class="ml-auto flex items-center gap-2">
          <el-button v-if="!readonly" size="small" class="!border-dashed" :icon="Plus" @click="addNewItemLine">
            {{ t('sal.priceChange.addItemLine') }}
          </el-button>
        </div>
      </template>

      <el-table :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column type="index" label="#" width="46" fixed="left" align="center" />
        <el-table-column :label="t('sal.priceChange.colType')" width="85" align="center">
          <template #default="{ row }">
            <el-tag size="small" :type="row.changeType === 'add' ? 'success' : row.newClosed ? 'danger' : 'warning'">
              {{ row.changeType === 'add' ? t('sal.priceChange.typeAdd') : row.newClosed ? t('sal.priceChange.typeDisable') : t('sal.priceChange.typeAdjust') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('sal.common.item')" min-width="180">
          <template #default="{ row }">
            <RemoteSelect
              v-if="!readonly && row.changeType === 'add'"
              v-model="row.itemId"
              :fetcher="fetchItemPage"
              :page-size="10"
              :fallback-option="lineItemFallback(row)"
              :label-formatter="(it: SalItemOption) => `${it.itemCode} ${it.itemName}`"
              size="small"
              style="width: 100%"
              @select="(it: SalItemOption | null) => handleNewLineItemSelected(row, it)"
            />
            <span v-else class="font-medium text-gray-900">{{ row.itemCode }} {{ row.itemName }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('sal.priceList.minQty')" width="90" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.minQty" size="small" />
            <span v-else class="tabular-nums">{{ formatQty(row.minQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" :label="t('sal.priceChange.oldPriceWithTax')" width="105" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-gray-500">{{ row.changeType === 'add' ? '—' : formatPrice(row.oldPriceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" :label="t('sal.priceChange.newPriceWithTax')" width="115" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.newPriceWithTax" size="small" />
            <span v-else class="font-semibold tabular-nums">{{ formatPrice(row.newPriceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" :label="t('sal.priceChange.oldFloorPriceWithTax')" width="105" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-gray-500">{{ row.changeType === 'add' ? '—' : formatPrice(row.oldFloorPriceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" :label="t('sal.priceChange.newFloorPriceWithTax')" width="115" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.newFloorPriceWithTax" size="small" />
            <span v-else class="tabular-nums">{{ formatPrice(row.newFloorPriceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('sal.common.taxRatePct')" width="92" align="right">
          <template #default="{ row }">
            <TaxRateSelect v-if="!readonly" v-model="row.newTaxRate" :options="taxRates" />
            <span v-else class="tabular-nums">{{ row.newTaxRate }}%</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('sal.priceChange.colDisable')" width="70" align="center">
          <template #default="{ row }">
            <el-checkbox v-if="!readonly && row.changeType !== 'add'" v-model="row.newClosed" />
            <span v-else>{{ row.newClosed ? t('sal.common.yes') : t('sal.common.no') }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!readonly" :label="t('sal.common.action')" width="70" align="center">
          <template #default="{ $index }">
            <el-button link type="danger" size="small" @click="form.items.splice($index, 1)">{{ t('sal.common.remove') }}</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>{{ t('sal.common.footerLinesPrefix') }} <strong class="font-semibold text-slate-900">{{ form.items.length }}</strong> {{ t('sal.common.footerLinesSuffix') }}</span>
      </template>
    </DocBodyCard>
  </div>
</template>

<style scoped>
.erp-doc-body-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
</style>
