<script setup lang="ts">
import { hasPerm } from '@/kernel/directives/perm'
/**
 * 采购发运表单主体（新建 / 编辑 / 查看共用，供 edit/index.vue 挂载）。
 * 通过 defineExpose 暴露 handleSave / isDirty / saving。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import {
  DocAttachmentsPanel,
  DocAuditInfo,
  DocLogsPanel,
  DocTraceGraph,
  formatDate,
  useFieldPerm,
} from '@/erp-kit'
import {
  createShipment,
  getShipment,
  listOrders,
  listPurOrgOptions,
  listReceipts,
  updateShipment,
  type PurOrder,
  type PurReceipt,
  type PurShipment,
  type PurSupplierOption,
} from '../../api'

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
}>()

const { canViewPartnerContact, canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const refsLoaded = ref(false)
const activeTab = ref('info')

const suppliers = ref<PurSupplierOption[]>([])
const orders = ref<PurOrder[]>([])
const receipts = ref<PurReceipt[]>([])
const currentDetail = ref<PurShipment | null>(null)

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

const filteredOrders = computed(() => {
  if (!form.supplierId) return orders.value
  return orders.value.filter((o) => o.supplierId === form.supplierId)
})

const filteredReceipts = computed(() => {
  if (!form.supplierId) return receipts.value
  return receipts.value.filter((r) => r.supplierId === form.supplierId)
})

function resetForCreate() {
  currentDetail.value = null
  activeTab.value = 'info'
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
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function loadRefs() {
  const [orgRes, orderRes, receiptRes] = await Promise.all([
    listPurOrgOptions().catch(() => ({ users: [], depts: [], suppliers: [], taxRates: [], currencies: [] })),
    hasPerm('pur:order:list')
      ? listOrders({ page: 1, pageSize: 200, docStatus: 'approved' }).catch(() => ({ list: [], total: 0 }))
      : Promise.resolve({ list: [], total: 0 }),
    hasPerm('pur:receipt:list')
      ? listReceipts({ page: 1, pageSize: 200 }).catch(() => ({ list: [], total: 0 }))
      : Promise.resolve({ list: [], total: 0 }),
  ])
  suppliers.value = orgRes?.suppliers || []
  orders.value = orderRes.list || []
  receipts.value = receiptRes.list || []
  refsLoaded.value = true
}

onMounted(async () => {
  await loadRefs()
  if (props.docId) {
    await loadDoc(props.docId)
  } else {
    resetForCreate()
  }
})

watch(
  () => props.docId,
  async (newId, oldId) => {
    if (!refsLoaded.value || newId === oldId) return
    if (newId) {
      await loadDoc(newId)
    } else {
      resetForCreate()
    }
  },
)

async function handleSave(): Promise<boolean> {
  if (!form.supplierId) {
    ElMessage.warning('请选择供应商')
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
      ElMessage.success('采购发运记录已更新')
    } else {
      res = await createShipment(payload)
      ElMessage.success('采购发运记录创建成功')
    }
    initialSnapshot = snapshot()
    emit('saved', res)
    return true
  } finally {
    saving.value = false
  }
}

function isDirty(): boolean {
  if (props.readonly) return false
  return snapshot() !== initialSnapshot
}

defineExpose({ handleSave, isDirty, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <el-tab-pane label="物流与收发货信息" name="info">
          <el-form :model="form" :disabled="readonly" label-width="108px" size="small">
            <div class="grid grid-cols-1 gap-x-4 md:grid-cols-2">
              <el-form-item label="供应商" required>
                <el-select v-model="form.supplierId" filterable placeholder="选择供应商" class="w-full">
                  <el-option v-for="s in suppliers" :key="s.id" :label="s.supplierName" :value="s.id" />
                </el-select>
              </el-form-item>
              <el-form-item label="预计到货日">
                <el-date-picker
                  v-model="form.expectedArrivalAt"
                  type="date"
                  value-format="YYYY-MM-DD"
                  placeholder="选择预计到货日"
                  class="!w-full"
                />
              </el-form-item>

              <el-form-item label="关联采购订单" class="md:col-span-2">
                <el-select
                  v-model="form.orderIds"
                  multiple
                  filterable
                  collapse-tags
                  collapse-tags-tooltip
                  placeholder="可多选采购订单（同一订单支持登记多个物流单号）"
                  class="w-full"
                >
                  <el-option
                    v-for="o in filteredOrders"
                    :key="o.id"
                    :label="`${o.billNo}${o.supplierName ? ' · ' + o.supplierName : ''}`"
                    :value="o.id"
                  />
                </el-select>
              </el-form-item>

              <el-form-item label="关联采购入库" class="md:col-span-2">
                <el-select
                  v-model="form.receiptIds"
                  multiple
                  filterable
                  collapse-tags
                  collapse-tags-tooltip
                  placeholder="选填，可关联对应的采购入库单"
                  class="w-full"
                >
                  <el-option
                    v-for="r in filteredReceipts"
                    :key="r.id"
                    :label="`${r.billNo}${r.supplierName ? ' · ' + r.supplierName : ''}`"
                    :value="r.id"
                  />
                </el-select>
              </el-form-item>

              <el-form-item label="承运商">
                <el-input v-model="form.carrier" placeholder="如 顺丰 / 德邦 / 专车物流" />
              </el-form-item>
              <el-form-item label="运单号">
                <el-input v-model="form.trackingNo" placeholder="物流运单号 / 快递单号" />
              </el-form-item>

              <el-form-item label="运费(含税)">
                <el-input v-model="form.freightAmount" :disabled="readonly || !canViewPurPrice" />
              </el-form-item>
              <el-form-item label="运费承担方">
                <el-radio-group v-model="form.freightPayer">
                  <el-radio value="supplier">供方承担</el-radio>
                  <el-radio value="buyer">我方承担</el-radio>
                </el-radio-group>
              </el-form-item>

              <el-form-item label="供方发货人">
                <el-input v-model="form.senderName" placeholder="选填" />
              </el-form-item>
              <el-form-item label="发货人电话">
                <el-input
                  v-model="form.senderPhone"
                  :disabled="readonly || !canViewPartnerContact"
                  :placeholder="canViewPartnerContact ? '选填' : '无权查看'"
                />
              </el-form-item>

              <el-form-item label="收货地址" class="md:col-span-2">
                <el-input v-model="form.shippingAddress" placeholder="收货仓库地址或交货地点" />
              </el-form-item>

              <el-form-item v-if="currentDetail?.receiptNote" label="签收回执备注" class="md:col-span-2">
                <el-input :model-value="currentDetail.receiptNote" disabled />
              </el-form-item>

              <el-form-item label="备注" class="md:col-span-2">
                <el-input v-model="form.remark" type="textarea" :rows="2" />
              </el-form-item>
            </div>
          </el-form>
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="pur_shipment"
            :bill-id="currentDetail.id"
            :bill-no="currentDetail.shipmentNo"
          />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="pur_shipment" :bill-id="currentDetail.id" embedded />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="pur_shipment" :bill-id="currentDetail.id" />
        </el-tab-pane>
      </el-tabs>

      <DocAuditInfo v-if="currentDetail" :doc="currentDetail" />
    </div>
  </div>
</template>

<style scoped>
.erp-doc-body-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
</style>
