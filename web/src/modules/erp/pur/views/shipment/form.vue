<script setup lang="ts">
/**
 * 采购发运表单主体（新建 / 编辑 / 查看共用，风格 A+ 双卡布局）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocBodyCard,
  DocHeaderCard,
  DocKvField,
  formatDate,
  RemoteSelect,
  useFieldPerm,
} from '@/erp-kit'
import {
  createShipment,
  formatMoney,
  getShipment,
  listOrders,
  listReceipts,
  pagePurSuppliers,
  updateShipment,
  type PurOrder,
  type PurReceipt,
  type PurShipment,
  type PurSupplierOption,
} from '@/modules/erp/pur/api'

const props = withDefaults(
  defineProps<{
    docId?: string
    readonly?: boolean
    initialSupplierId?: string
    initialOrderId?: string
    initialReceiptId?: string
  }>(),
  { docId: '', readonly: false, initialSupplierId: '', initialOrderId: '', initialReceiptId: '' },
)

const emit = defineEmits<{
  (e: 'saved', doc: PurShipment): void
  (e: 'loaded', doc: PurShipment | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const { t } = useI18n()
const { canViewPartnerContact, canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const refsLoaded = ref(false)
const activeTab = ref('attachments')

const suppliers = ref<PurSupplierOption[]>([])
const orders = ref<PurOrder[]>([])
const receipts = ref<PurReceipt[]>([])
const currentDetail = ref<PurShipment | null>(null)

function fetchSupplierPage(params: { keyword: string; page: number; pageSize: number }) {
  return pagePurSuppliers(params).then((res) => {
    for (const s of res.list || []) {
      if (!suppliers.value.some((x) => x.id === s.id)) {
        suppliers.value = [...suppliers.value, s]
      }
    }
    return res
  })
}

const supplierFallbackOption = computed(() => {
  if (!form.supplierId) return null
  if (currentDetail.value?.supplierId === form.supplierId && currentDetail.value?.supplierName) {
    return { value: form.supplierId, label: currentDetail.value.supplierName }
  }
  const s = suppliers.value.find((x) => x.id === form.supplierId)
  return s ? { value: s.id, label: s.supplierName } : null
})

const form = reactive({
  supplierId: '',
  orderIds: [] as string[],
  receiptIds: [] as string[],
  carrier: '',
  trackingNo: '',
  expectedArrivalAt: '' as string | null,
  senderName: '',
  senderPhone: '',
  shippingAddress: '',
  freightAmount: '0',
  freightPayer: 'supplier',
  remark: '',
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

const filteredOrders = computed(() => {
  if (!form.supplierId) return orders.value
  return orders.value.filter((o) => o.supplierId === form.supplierId)
})

const filteredReceipts = computed(() => {
  if (!form.supplierId) return receipts.value
  return receipts.value.filter((r) => r.supplierId === form.supplierId)
})

const supplierDisplay = computed(
  () => currentDetail.value?.supplierName || suppliers.value.find((s) => s.id === form.supplierId)?.supplierName || '',
)
const orderNosDisplay = computed(
  () => currentDetail.value?.orderNos || form.orderIds.map((id) => orders.value.find((o) => o.id === id)?.billNo || id).join('、'),
)
const receiptNosDisplay = computed(
  () => currentDetail.value?.receiptNos || form.receiptIds.map((id) => receipts.value.find((r) => r.id === id)?.billNo || id).join('、'),
)

function resetForCreate() {
  currentDetail.value = null
  emit('loaded', null)
  const matchedOrder = props.initialOrderId
    ? orders.value.find((o) => o.id === props.initialOrderId)
    : undefined
  const matchedReceipt = props.initialReceiptId
    ? receipts.value.find((r) => r.id === props.initialReceiptId)
    : undefined
  const supplierId =
    props.initialSupplierId || matchedOrder?.supplierId || matchedReceipt?.supplierId || ''
  Object.assign(form, {
    supplierId,
    orderIds: props.initialOrderId ? [props.initialOrderId] : [],
    receiptIds: props.initialReceiptId ? [props.initialReceiptId] : [],
    carrier: '',
    trackingNo: '',
    expectedArrivalAt: null,
    senderName: '',
    senderPhone: '',
    shippingAddress: '',
    freightAmount: '0',
    freightPayer: 'supplier',
    remark: '',
  })
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
}

function fillForm(row: PurShipment) {
  Object.assign(form, {
    supplierId: row.supplierId,
    orderIds: row.orderIds || [],
    receiptIds: row.receiptIds || [],
    carrier: row.carrier || '',
    trackingNo: row.trackingNo || '',
    expectedArrivalAt: row.expectedArrivalAt ? formatDate(row.expectedArrivalAt) : null,
    senderName: row.senderName || '',
    senderPhone: row.senderPhone || '',
    shippingAddress: row.shippingAddress || '',
    freightAmount: row.freightAmount !== undefined && row.freightAmount !== null ? String(row.freightAmount) : '0',
    freightPayer: row.freightPayer || 'supplier',
    remark: row.remark || '',
  })
}

async function loadDoc(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getShipment(id)
    currentDetail.value = detail
    emit('loaded', detail)
    fillForm(detail)
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function loadRefs() {
  if (refsLoaded.value) return
  const [orderRes, receiptRes] = await Promise.all([
    hasPerm('pur:order:list')
      ? listOrders({ page: 1, pageSize: 200, docStatus: 'approved' }).catch(() => ({ list: [], total: 0 }))
      : Promise.resolve({ list: [], total: 0 }),
    hasPerm('pur:receipt:list')
      ? listReceipts({ page: 1, pageSize: 200 }).catch(() => ({ list: [], total: 0 }))
      : Promise.resolve({ list: [], total: 0 }),
  ])
  orders.value = orderRes.list || []
  receipts.value = receiptRes.list || []
  refsLoaded.value = true
}

onMounted(async () => {
  if (props.readonly && props.docId) {
    await loadDoc(props.docId)
    return
  }
  const refsPromise = loadRefs()
  if (props.docId) {
    await Promise.all([refsPromise, loadDoc(props.docId)])
  } else {
    await refsPromise
    resetForCreate()
  }
})

watch(
  () => props.docId,
  async (newId, oldId) => {
    if (newId === oldId) return
    if (!props.readonly) void loadRefs()
    if (newId) {
      await loadDoc(newId)
    } else {
      await loadRefs()
      resetForCreate()
    }
  },
)

watch(
  () => props.readonly,
  (ro) => {
    if (!ro) void loadRefs()
  },
)

async function handleSave(): Promise<boolean> {
  if (!form.supplierId) {
    ElMessage.warning(t('pur.shipment.supplierRequired'))
    return false
  }
  saving.value = true
  try {
    const payload = {
      supplierId: form.supplierId,
      orderIds: form.orderIds,
      receiptIds: form.receiptIds,
      carrier: form.carrier,
      trackingNo: form.trackingNo,
      expectedArrivalAt: form.expectedArrivalAt ? `${form.expectedArrivalAt}T00:00:00Z` : null,
      senderName: form.senderName,
      senderPhone: form.senderPhone,
      shippingAddress: form.shippingAddress,
      freightAmount: form.freightAmount || '0',
      freightPayer: form.freightPayer || 'supplier',
      remark: form.remark,
    }
    let res: PurShipment
    if (props.docId) {
      res = await updateShipment(props.docId, payload)
      ElMessage.success(t('pur.shipment.updatedSuccess'))
    } else {
      res = await createShipment(payload)
      ElMessage.success(t('pur.shipment.createdSuccess'))
    }
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    emit('saved', res)
    return true
  } finally {
    saving.value = false
  }
}

async function reload() {
  if (props.docId) await loadDoc(props.docId)
}

defineExpose({ handleSave, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3.5">
    <!-- ==================== 卡 1：物流与收发货主卡 ==================== -->
    <DocHeaderCard :audit-doc="currentDetail">
      <DocKvField :label="t('pur.common.fields.supplier')" required :readonly="readonly" :value="supplierDisplay">
        <RemoteSelect
          v-model="form.supplierId"
          :fetcher="fetchSupplierPage"
          :page-size="10"
          :label-formatter="(s: PurSupplierOption) => s.supplierName"
          :fallback-option="supplierFallbackOption"
          :placeholder="t('pur.shipment.selectSupplierPlaceholder')"
          size="small"
        />
      </DocKvField>

      <DocKvField :label="t('pur.shipment.colCarrier')" :readonly="readonly" :value="form.carrier">
        <el-input v-model="form.carrier" size="small" :placeholder="t('pur.shipment.carrierPlaceholder')" />
      </DocKvField>

      <DocKvField :label="t('pur.shipment.colTrackingNo')" mono :readonly="readonly" :value="form.trackingNo">
        <el-input v-model="form.trackingNo" size="small" :placeholder="t('pur.shipment.trackingPlaceholder')" />
      </DocKvField>

      <DocKvField :label="t('pur.shipment.colExpectedArrivalAt')" num :readonly="readonly" :value="form.expectedArrivalAt">
        <el-date-picker
          v-model="form.expectedArrivalAt"
          type="date"
          size="small"
          value-format="YYYY-MM-DD"
          :placeholder="t('pur.shipment.etaPlaceholder')"
          style="width: 100%"
        />
      </DocKvField>

      <DocKvField :label="t('pur.shipment.linkedOrdersLabel')" :span="2" mono :readonly="readonly" :value="orderNosDisplay">
        <el-select
          v-model="form.orderIds"
          multiple
          filterable
          collapse-tags
          collapse-tags-tooltip
          size="small"
          :placeholder="t('pur.shipment.linkedOrdersPlaceholder')"
          style="width: 100%"
        >
          <el-option
            v-for="o in filteredOrders"
            :key="o.id"
            :label="`${o.billNo}${o.supplierName ? ' · ' + o.supplierName : ''}`"
            :value="o.id"
          />
        </el-select>
      </DocKvField>

      <DocKvField :label="t('pur.shipment.linkedReceiptsLabel')" :span="2" mono :readonly="readonly" :value="receiptNosDisplay">
        <el-select
          v-model="form.receiptIds"
          multiple
          filterable
          collapse-tags
          collapse-tags-tooltip
          size="small"
          :placeholder="t('pur.shipment.linkedReceiptsPlaceholder')"
          style="width: 100%"
        >
          <el-option
            v-for="r in filteredReceipts"
            :key="r.id"
            :label="`${r.billNo}${r.supplierName ? ' · ' + r.supplierName : ''}`"
            :value="r.id"
          />
        </el-select>
      </DocKvField>

      <DocKvField
        v-if="canViewPurPrice"
        :label="t('pur.shipment.freightWithTaxLabel')"
        num
        :readonly="readonly"
        :value="`¥${formatMoney(form.freightAmount || 0)}`"
      >
        <el-input v-model="form.freightAmount" size="small">
          <template #prefix>¥</template>
        </el-input>
      </DocKvField>

      <DocKvField
        :label="t('pur.shipment.freightPayerLabel')"
        :readonly="readonly"
        :value="form.freightPayer === 'buyer' ? t('pur.shipment.payerBuyer') : t('pur.shipment.payerSupplier')"
      >
        <el-radio-group v-model="form.freightPayer" size="small">
          <el-radio value="supplier">{{ t('pur.shipment.payerSupplier') }}</el-radio>
          <el-radio value="buyer">{{ t('pur.shipment.payerBuyer') }}</el-radio>
        </el-radio-group>
      </DocKvField>

      <DocKvField :label="t('pur.shipment.senderNameLabel')" :readonly="readonly" :value="form.senderName">
        <el-input v-model="form.senderName" size="small" :placeholder="t('pur.shipment.optionalPlaceholder')" />
      </DocKvField>

      <DocKvField
        :label="t('pur.shipment.senderPhoneLabel')"
        num
        :readonly="readonly"
        :locked="!readonly && !canViewPartnerContact"
        :value="canViewPartnerContact ? form.senderPhone : t('pur.shipment.noViewPerm')"
      >
        <el-input v-model="form.senderPhone" size="small" :placeholder="t('pur.shipment.optionalPlaceholder')" />
      </DocKvField>

      <DocKvField :label="t('pur.shipment.shippingAddressLabel')" :span="2" :readonly="readonly" :value="form.shippingAddress">
        <el-input v-model="form.shippingAddress" size="small" :placeholder="t('pur.shipment.shippingAddressPlaceholder')" />
      </DocKvField>

      <DocKvField
        v-if="currentDetail?.receiptNote"
        :label="t('pur.shipment.receiptNoteLabel')"
        :span="2"
        readonly
        :value="currentDetail.receiptNote"
      />

      <DocKvField
        :label="t('pur.common.fields.remark')"
        :span="currentDetail?.receiptNote ? 4 : 2"
        multiline
        :readonly="readonly"
        :value="form.remark"
      >
        <el-input
          v-model="form.remark"
          type="textarea"
          size="small"
          :autosize="{ minRows: 1, maxRows: 4 }"
          :placeholder="t('pur.shipment.remarkPlaceholder')"
        />
      </DocKvField>
    </DocHeaderCard>

    <!-- ==================== 卡 2：附件 / 追溯 / 日志 ==================== -->
    <DocBodyCard
      v-if="currentDetail"
      v-model="activeTab"
      :show-items="false"
      bill-type="pur_shipment"
      :bill-id="currentDetail.id"
      :bill-no="currentDetail.shipmentNo"
      :readonly="readonly"
    />
  </div>
</template>
