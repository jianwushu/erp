<script setup lang="ts">
import { hasPerm } from '@/kernel/directives/perm'
/**
 * 销售发运表单主体（新建 / 编辑共用，专属页面 edit/index.vue 使用）。
 * 通过 defineExpose 暴露 handleSave/isDirty/saving；保存成功后 emit('saved', shipment) 由页面返回列表。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import {
  DocAttachmentsPanel,
  DocLogsPanel,
  DocTraceGraph,
  unifiedStatusMeta,
  useFieldPerm,
} from '@/erp-kit'
import {
  createShipment,
  formatDate,
  formatMoney,
  getShipment,
  listOutbounds,
  listSalOrgOptions,
  updateShipment,
  type SalCustomerOption,
  type SalOutbound,
  type SalShipment,
} from '../../api'

const props = withDefaults(
  defineProps<{
    /** 空表示新建，否则为编辑/查看的发运单 ID */
    orderId?: string
    /** 是否只读查看模式 */
    readonly?: boolean
  }>(),
  { orderId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', doc: SalShipment): void
  (e: 'loaded', detail: SalShipment | null): void
  (e: 'loading', v: boolean): void
}>()

const { canViewPartnerContact } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const customers = ref<SalCustomerOption[]>([])
const outbounds = ref<SalOutbound[]>([])
const currentDetail = ref<SalShipment | null>(null)
const activeTab = ref('items')

const form = reactive({
  customerId: '',
  outboundIds: [] as string[],
  carrier: '',
  trackingNo: '',
  receiverName: '',
  receiverPhone: '',
  shippingAddress: '',
  freightAmount: '0',
  remark: '',
})

let initialSnapshot = ''
function snapshot(): string {
  return JSON.stringify(form)
}

const statusMeta = computed(() => {
  if (!currentDetail.value) return { label: '', tagType: 'info' as const }
  return unifiedStatusMeta(
    currentDetail.value.status,
    currentDetail.value.statusLabel,
    currentDetail.value.statusTag,
  )
})

const selectedOutbounds = computed(() => {
  const ids = new Set(form.outboundIds)
  return outbounds.value.filter((ob) => ids.has(ob.id))
})

function resetForCreate() {
  Object.assign(form, {
    customerId: '',
    outboundIds: [],
    carrier: '',
    trackingNo: '',
    receiverName: '',
    receiverPhone: '',
    shippingAddress: '',
    freightAmount: '0',
    remark: '',
  })
  currentDetail.value = null
  emit('loaded', null)
  initialSnapshot = snapshot()
}

async function loadShipment(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getShipment(id)
    currentDetail.value = detail
    emit('loaded', detail)
    Object.assign(form, {
      customerId: detail.customerId || '',
      outboundIds: detail.outboundIds || [],
      carrier: detail.carrier || '',
      trackingNo: detail.trackingNo || '',
      receiverName: detail.receiverName || '',
      receiverPhone: detail.receiverPhone || '',
      shippingAddress: detail.shippingAddress || '',
      freightAmount: String(detail.freightAmount ?? '0'),
      remark: detail.remark || '',
    })
    initialSnapshot = snapshot()
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function loadRefs() {
  const [orgRes, obRes] = await Promise.all([
    listSalOrgOptions().catch(() => ({ users: [], depts: [], customers: [], taxRates: [], currencies: [], paymentTerms: [] })),
    hasPerm('sal:outbound:list')
      ? listOutbounds({ page: 1, pageSize: 200, status: 'done' }).catch(() => ({ list: [] }))
      : Promise.resolve({ list: [] }),
  ])
  customers.value = orgRes?.customers || []
  outbounds.value = obRes.list || []
}

let refsLoaded = false

onMounted(async () => {
  await loadRefs()
  refsLoaded = true
  if (props.orderId) {
    await loadShipment(props.orderId)
  } else {
    resetForCreate()
  }
})

watch(
  () => props.orderId,
  async (id, oldId) => {
    if (!refsLoaded || id === oldId) return
    if (id) {
      await loadShipment(id)
    } else {
      resetForCreate()
    }
  },
)

async function save(): Promise<SalShipment | null> {
  if (!form.customerId) {
    ElMessage.warning('请选择客户')
    return null
  }
  saving.value = true
  try {
    const payload = {
      customerId: form.customerId,
      outboundIds: [...form.outboundIds],
      carrier: form.carrier,
      trackingNo: form.trackingNo,
      receiverName: form.receiverName,
      receiverPhone: form.receiverPhone,
      shippingAddress: form.shippingAddress,
      freightAmount: form.freightAmount || '0',
      remark: form.remark,
    }
    let res: SalShipment
    if (!props.orderId) {
      res = await createShipment(payload)
      ElMessage.success('发运记录创建成功')
    } else {
      res = await updateShipment(props.orderId, payload)
      ElMessage.success('发运记录已更新')
    }
    initialSnapshot = snapshot()
    return res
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
  if (props.readonly) return false
  return snapshot() !== initialSnapshot
}

defineExpose({ handleSave, isDirty, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <div class="rounded-lg border border-gray-200 bg-white px-4 pt-3.5 pb-3">
      <el-form :model="form" label-width="84px" size="small" :disabled="readonly">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-2">
          <el-form-item label="客户" required>
            <el-select v-model="form.customerId" filterable style="width: 100%">
              <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="物流状态">
            <el-tag v-if="currentDetail" :type="statusMeta.tagType" size="small">
              {{ statusMeta.label }}
            </el-tag>
            <span v-else class="text-xs text-gray-400">保存后为待发运</span>
          </el-form-item>
          <el-form-item label="关联出库单" class="md:col-span-2">
            <el-select v-model="form.outboundIds" multiple filterable placeholder="选择已审核销售出库单（支持分批发货）" style="width: 100%">
              <el-option v-for="ob in outbounds" :key="ob.id" :label="`${ob.billNo} (${ob.customerName || ''})`" :value="ob.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="承运商"><el-input v-model="form.carrier" placeholder="如：顺丰 / 德邦 / 自提" /></el-form-item>
          <el-form-item label="运单号"><el-input v-model="form.trackingNo" placeholder="物流单号" /></el-form-item>
          <el-form-item label="收货人"><el-input v-model="form.receiverName" /></el-form-item>
          <el-form-item v-if="!readonly || canViewPartnerContact" label="联系电话"><el-input v-model="form.receiverPhone" /></el-form-item>
          <el-form-item label="运费(含税)"><el-input v-model="form.freightAmount" /></el-form-item>
          <el-form-item label="收货地址"><el-input v-model="form.shippingAddress" /></el-form-item>
          <el-form-item label="备注" class="md:col-span-2"><el-input v-model="form.remark" type="textarea" :rows="2" /></el-form-item>
        </div>
      </el-form>
    </div>

    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <el-tab-pane label="单据明细" name="items">
          <el-descriptions v-if="currentDetail" :column="3" size="small" border class="mb-3">
            <el-descriptions-item label="发货时间">{{ formatDate(currentDetail.shippedAt) }}</el-descriptions-item>
            <el-descriptions-item label="签收时间">{{ formatDate(currentDetail.deliveredAt) }}</el-descriptions-item>
            <el-descriptions-item label="签收回执">{{ currentDetail.receiptNote || '-' }}</el-descriptions-item>
          </el-descriptions>
          <el-table v-if="selectedOutbounds.length" :data="selectedOutbounds" border stripe size="small">
            <el-table-column type="index" label="#" width="45" align="center" />
            <el-table-column prop="billNo" label="出库单号" min-width="170" />
            <el-table-column prop="customerName" label="客户" min-width="150" show-overflow-tooltip />
            <el-table-column label="含税金额" width="130" align="right">
              <template #default="{ row }">¥{{ formatMoney(row.totalAmountWithTax) }}</template>
            </el-table-column>
            <el-table-column label="状态" width="110" align="center">
              <template #default="{ row }">
                <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
                  {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
                </el-tag>
              </template>
            </el-table-column>
          </el-table>
          <el-empty v-else description="暂未关联出库单" :image-size="60" />
        </el-tab-pane>
        <el-tab-pane v-if="currentDetail" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="sal_shipment"
            :bill-id="currentDetail.id"
            :bill-no="currentDetail.shipmentNo"
            :readonly="readonly"
          />
        </el-tab-pane>
        <el-tab-pane v-if="currentDetail" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="sal_shipment" :bill-id="currentDetail.id" embedded />
        </el-tab-pane>
        <el-tab-pane v-if="currentDetail" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="sal_shipment" :bill-id="currentDetail.id" />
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
