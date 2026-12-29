<script setup lang="ts">
import { hasPerm } from '@/kernel/directives/perm'
/**
 * 销售发运表单主体（新建 / 编辑共用，专属页面 edit/index.vue 使用）。
 * 通过 defineExpose 暴露 handleSave/isDirty/saving；保存成功后 emit('saved', shipment) 由页面返回列表。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import {
  DocHeaderCard,
  DocKvField,
  DocBodyCard,
  RemoteSelect,
  unifiedStatusMeta,
  useFieldPerm,
  type RemoteSelectFallback,
} from '@/erp-kit'
import {
  createShipment,
  formatDate,
  formatMoney,
  getShipment,
  listOutbounds,
  pageSalCustomerOptions,
  updateShipment,
  type SalCustomerOption,
  type SalOutbound,
  type SalShipment,
} from '@/modules/erp/sal/api'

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
  (e: 'dirtyChange', dirty: boolean): void
}>()

const { t } = useI18n()
const { canViewPartnerContact, canViewSalPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const selectedCustomerMeta = ref<SalCustomerOption | null>(null)
const outbounds = ref<SalOutbound[]>([])
const currentDetail = ref<SalShipment | null>(null)
const activeTab = ref('items')

function fetchCustomerPage(params: { keyword: string; page: number; pageSize: number }) {
  return pageSalCustomerOptions(params)
}

const customerFallbackOption = computed<RemoteSelectFallback | null>(() => {
  if (!form.customerId) return null
  if (selectedCustomerMeta.value && selectedCustomerMeta.value.id === form.customerId) {
    return { value: form.customerId, label: selectedCustomerMeta.value.customerName }
  }
  if (currentDetail.value && currentDetail.value.customerId === form.customerId && currentDetail.value.customerName) {
    return { value: form.customerId, label: currentDetail.value.customerName }
  }
  return null
})

function onCustomerSelected(c: SalCustomerOption | null) {
  selectedCustomerMeta.value = c
}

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
  activeTab.value = 'items'
  emit('loaded', null)
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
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
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function loadRefs() {
  if (props.readonly || refsLoaded) return
  if (hasPerm('sal:outbound:list')) {
    const obRes = await listOutbounds({ page: 1, pageSize: 200, status: 'done' }).catch(() => ({ list: [] }))
    outbounds.value = obRes.list || []
  }
  refsLoaded = true
}

let refsLoaded = false
let mountedDone = false

onMounted(async () => {
  const tasks: Promise<unknown>[] = []
  if (!props.readonly) {
    tasks.push(loadRefs())
  }
  if (props.orderId) {
    tasks.push(loadShipment(props.orderId))
  } else {
    resetForCreate()
  }
  await Promise.all(tasks)
  mountedDone = true
})

watch(
  () => [props.orderId, props.readonly] as const,
  async ([id, ro], [oldId, oldRo]) => {
    if (!mountedDone) return
    if (!ro && oldRo && !refsLoaded) {
      await loadRefs()
    }
    if (id !== oldId) {
      if (id) {
        await loadShipment(id)
      } else {
        resetForCreate()
      }
    }
  },
)

async function save(): Promise<SalShipment | null> {
  if (!form.customerId) {
    ElMessage.warning(t('sal.common.selectCustomerWarning'))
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
      ElMessage.success(t('sal.shipment.createdMsg'))
    } else {
      res = await updateShipment(props.orderId, payload)
      ElMessage.success(t('sal.shipment.updatedMsg'))
    }
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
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

watch(
  form,
  () => {
    emit('dirtyChange', isDirty())
  },
  { deep: true },
)

async function reload() {
  if (props.orderId) {
    await loadShipment(props.orderId)
  } else {
    resetForCreate()
  }
}

const customerViewLabel = computed(() => {
  if (currentDetail.value?.customerName) return currentDetail.value.customerName
  if (selectedCustomerMeta.value && selectedCustomerMeta.value.id === form.customerId) {
    return selectedCustomerMeta.value.customerName
  }
  return ''
})

defineExpose({ handleSave, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <DocHeaderCard>
      <DocKvField :label="t('sal.common.customer')" required :readonly="readonly" :value="customerViewLabel">
        <RemoteSelect
          v-model="form.customerId"
          :fetcher="fetchCustomerPage"
          :page-size="10"
          :fallback-option="customerFallbackOption"
          :label-formatter="(c: SalCustomerOption) => c.customerName"
          :placeholder="t('sal.common.selectCustomerWarning')"
          style="width: 100%"
          @select="onCustomerSelected"
        />
      </DocKvField>
      <DocKvField :label="t('sal.shipment.colShipStatus')" readonly :value="currentDetail ? statusMeta.label : t('sal.shipment.pendingAfterSave')">
        <template #view>
          <el-tag v-if="currentDetail" :type="statusMeta.tagType" size="small">
            {{ statusMeta.label }}
          </el-tag>
          <span v-else class="text-xs text-gray-400">{{ t('sal.shipment.pendingAfterSave') }}</span>
        </template>
      </DocKvField>
      <DocKvField
        :label="t('sal.shipment.colOutboundNos')"
        :span="2"
        :readonly="readonly"
        :value="selectedOutbounds.map((ob) => ob.billNo).join(', ') || currentDetail?.outboundNos"
      >
        <el-select v-model="form.outboundIds" multiple filterable :placeholder="t('sal.shipment.selectOutboundsPlaceholder')" style="width: 100%">
          <el-option v-for="ob in outbounds" :key="ob.id" :label="`${ob.billNo} (${ob.customerName || ''})`" :value="ob.id" />
        </el-select>
      </DocKvField>

      <DocKvField :label="t('sal.outbound.carrier')" :readonly="readonly" :value="form.carrier">
        <el-input v-model="form.carrier" :placeholder="t('sal.outbound.carrierPlaceholder')" />
      </DocKvField>
      <DocKvField :label="t('sal.outbound.trackingNo')" :readonly="readonly" mono :value="form.trackingNo">
        <el-input v-model="form.trackingNo" :placeholder="t('sal.outbound.trackingNoPlaceholder')" />
      </DocKvField>
      <DocKvField :label="t('sal.outbound.receiverName')" :readonly="readonly" :value="form.receiverName">
        <el-input v-model="form.receiverName" />
      </DocKvField>
      <DocKvField v-if="!readonly || canViewPartnerContact" :label="t('sal.outbound.receiverPhone')" :readonly="readonly" mono :value="form.receiverPhone">
        <el-input v-model="form.receiverPhone" />
      </DocKvField>

      <DocKvField v-if="canViewSalPrice" :label="t('sal.shipment.colFreight')" :readonly="readonly" num :value="`¥${formatMoney(form.freightAmount)}`">
        <el-input v-model="form.freightAmount" />
      </DocKvField>
      <DocKvField :label="t('sal.outbound.shippingAddress')" :readonly="readonly" :span="3" :value="form.shippingAddress">
        <el-input v-model="form.shippingAddress" />
      </DocKvField>
      <template v-if="readonly && currentDetail">
        <DocKvField :label="t('sal.shipment.shippedAt')" readonly mono :value="formatDate(currentDetail.shippedAt)" />
        <DocKvField :label="t('sal.shipment.deliveredAt')" readonly mono :value="formatDate(currentDetail.deliveredAt)" />
        <DocKvField :label="t('sal.shipment.receiptNote')" readonly :span="2" :value="currentDetail.receiptNote" />
      </template>
      <DocKvField :label="t('sal.common.remark')" :span="4" :readonly="readonly" :value="form.remark">
        <el-input v-model="form.remark" :placeholder="t('sal.common.remarkPlaceholder')" />
      </DocKvField>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="sal_shipment"
      :bill-id="currentDetail?.id"
      :bill-no="currentDetail?.shipmentNo"
      :readonly="readonly"
      :items-label="t('sal.shipment.colOutboundNos')"
      :items-count="selectedOutbounds.length"
    >
      <el-table v-if="selectedOutbounds.length" :data="selectedOutbounds" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column type="index" label="#" width="46" fixed="left" align="center" />
        <el-table-column prop="billNo" :label="t('sal.outbound.colBillNo')" min-width="170" />
        <el-table-column prop="customerName" :label="t('sal.common.customer')" min-width="150" show-overflow-tooltip />
        <el-table-column v-if="canViewSalPrice" :label="t('sal.common.amountWithTax')" width="130" align="right">
          <template #default="{ row }">¥{{ formatMoney(row.totalAmountWithTax) }}</template>
        </el-table-column>
        <el-table-column :label="t('sal.common.status')" width="110" align="center">
          <template #default="{ row }">
            <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
              {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
            </el-tag>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-else :description="t('sal.shipment.noOutboundsEmpty')" :image-size="60" />

      <template #footer-left>
        <span>{{ t('sal.shipment.footerLinkedPrefix') }} <strong class="font-semibold text-slate-900">{{ selectedOutbounds.length }}</strong> {{ t('sal.shipment.footerLinkedSuffix') }}</span>
      </template>
    </DocBodyCard>
  </div>
</template>

<style scoped>
.erp-doc-body-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
</style>
