<script setup lang="ts">
import { hasPerm } from '@/kernel/directives/perm'
/**
 * 销售价目变更单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
 * 支持通过 priceListId 预填目标销售价目表；通过 defineExpose 暴露 handleSave/handleSubmit/isDirty。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'
import {
  DocAttachmentsPanel,
  DocAuditInfo,
  DocLogsPanel,
  DocTraceGraph,
  useFieldPerm,
} from '@/erp-kit'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  createPriceChange,
  formatDate,
  formatPrice,
  formatQty,
  getPriceChange,
  getPriceList,
  listPriceLists,
  submitPriceChange,
  todayStr,
  updatePriceChange,
  type SalPriceChange,
  type SalPriceList,
  listSalOrgOptions,
} from '../../api'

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
}>()

const { canViewSalPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')

const activePriceLists = ref<SalPriceList[]>([])
const mdmItems = ref<MdmItem[]>([])
const itemMap = computed(() => new Map(mdmItems.value.map((it) => [it.id, it])))
const currentDetail = ref<SalPriceChange | null>(null)
const selectedPriceList = ref<SalPriceList | null>(null)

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
  const [plRes, orgRes] = await Promise.all([
    hasPerm('sal:price_list:list')
      ? listPriceLists({ status: 'approved', page: 1, pageSize: 200 }).catch(() => ({ list: [] as SalPriceList[] }))
      : Promise.resolve({ list: [] as SalPriceList[] }),
    listSalOrgOptions().catch(() => ({ items: [] })),
  ])
  activePriceLists.value = (plRes.list || []).filter((p: SalPriceList) => !p.closed)
  mdmItems.value = (orgRes?.items || []) as unknown as MdmItem[]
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
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

onMounted(async () => {
  await loadRefs()
  refsLoaded = true
  if (props.orderId) {
    await loadDetail(props.orderId)
  } else {
    await resetForCreate(props.priceListId)
  }
})

watch(
  () => [props.orderId, props.priceListId] as const,
  async ([id, plId], [oldId, oldPlId]) => {
    if (!refsLoaded || (id === oldId && plId === oldPlId)) return
    if (id) {
      await loadDetail(id)
    } else {
      await resetForCreate(plId)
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

function handleNewLineItemChange(line: ChangeLineForm) {
  const info = itemMap.value.get(line.itemId)
  if (info) {
    line.unitId = info.baseUnitId || ''
    line.unitName = info.baseUnitName || ''
  }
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
    ElMessage.warning('请选择目标销售价目表')
    return null
  }
  if (!form.items.length) {
    ElMessage.warning('至少保留一条变更明细')
    return null
  }
  saving.value = true
  try {
    const payload = buildPayload()
    let res: SalPriceChange
    if (!props.orderId) {
      res = await createPriceChange(payload)
      ElMessage.success('销售价目变更单已创建')
    } else {
      res = await updatePriceChange(props.orderId, payload)
      ElMessage.success('销售价目变更单已更新')
    }
    initialSnapshot = snapshot()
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
  if (!currentDetail.value || saving.value) return false
  await ElMessageBox.confirm(
    `确认提交销售价目变更单「${currentDetail.value.billNo}」审批？审批通过后将自动反写目标价目表，且不可反审核。`,
    '提交审批确认',
  )
  saving.value = true
  try {
    await submitPriceChange(currentDetail.value.id)
    ElMessage.success('已提交审批')
    initialSnapshot = snapshot()
    return true
  } finally {
    saving.value = false
  }
}

function isDirty(): boolean {
  if (props.readonly) return false
  return snapshot() !== initialSnapshot
}

defineExpose({ handleSave, handleSubmit, isDirty, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <div class="rounded-lg border border-gray-200 bg-white px-4 pt-3.5 pb-3">
      <el-form :model="form" label-width="96px" size="small" :disabled="readonly">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-3">
          <el-form-item label="目标价目表" required>
            <el-select
              v-model="form.priceListId"
              filterable
              :disabled="readonly || Boolean(orderId)"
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
          </el-form-item>
          <el-form-item label="变更日期" required>
            <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="变更原因">
            <el-input v-model="form.changeReason" placeholder="例如：季度调价/调整底价" />
          </el-form-item>
          <el-form-item label="备注" class="md:col-span-3">
            <el-input v-model="form.remark" />
          </el-form-item>
        </div>
      </el-form>
    </div>

    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <el-tab-pane label="变更明细" name="items">
          <div v-if="!readonly" class="mb-2 flex items-center justify-between">
            <el-button size="small" type="primary" plain :icon="Plus" @click="addNewItemLine">新增物料行</el-button>
            <span class="text-xs text-gray-500">审批通过后将自动反写目标销售价目表，且不可反审核</span>
          </div>

          <el-table :data="form.items" border stripe size="small">
            <el-table-column type="index" label="#" width="44" align="center" />
            <el-table-column label="类型" width="85" align="center">
              <template #default="{ row }">
                <el-tag size="small" :type="row.changeType === 'add' ? 'success' : row.newClosed ? 'danger' : 'warning'">
                  {{ row.changeType === 'add' ? '新增' : row.newClosed ? '停用' : '调价' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="物料" min-width="180">
              <template #default="{ row }">
                <el-select
                  v-if="!readonly && row.changeType === 'add'"
                  v-model="row.itemId"
                  filterable
                  size="small"
                  style="width: 100%"
                  @change="handleNewLineItemChange(row)"
                >
                  <el-option v-for="it in mdmItems" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
                </el-select>
                <span v-else>{{ row.itemCode }} {{ row.itemName }}</span>
              </template>
            </el-table-column>
            <el-table-column label="起订量" width="90" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.minQty" size="small" />
                <span v-else class="tabular-nums">{{ formatQty(row.minQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice" label="原含税价" width="105" align="right">
              <template #default="{ row }">
                <span class="tabular-nums">{{ row.changeType === 'add' ? '-' : formatPrice(row.oldPriceWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice" label="新含税价" width="115" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.newPriceWithTax" size="small" />
                <span v-else class="font-medium tabular-nums">{{ formatPrice(row.newPriceWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice" label="原底价(含税)" width="105" align="right">
              <template #default="{ row }">
                <span class="tabular-nums">{{ row.changeType === 'add' ? '-' : formatPrice(row.oldFloorPriceWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice" label="新底价(含税)" width="115" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.newFloorPriceWithTax" size="small" />
                <span v-else class="tabular-nums">{{ formatPrice(row.newFloorPriceWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column label="税率(%)" width="85" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.newTaxRate" size="small" />
                <span v-else class="tabular-nums">{{ row.newTaxRate }}%</span>
              </template>
            </el-table-column>
            <el-table-column label="停用" width="70" align="center">
              <template #default="{ row }">
                <el-checkbox v-if="!readonly && row.changeType !== 'add'" v-model="row.newClosed" />
                <span v-else>{{ row.newClosed ? '是' : '否' }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="!readonly" label="操作" width="70" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="form.items.splice($index, 1)">移除</el-button>
              </template>
            </el-table-column>
          </el-table>

          <DocAuditInfo v-if="currentDetail" :doc="currentDetail" />
        </el-tab-pane>
        <el-tab-pane v-if="currentDetail" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="sal_price_change"
            :bill-id="currentDetail.id"
            :bill-no="currentDetail.billNo"
            :readonly="readonly"
          />
        </el-tab-pane>
        <el-tab-pane v-if="currentDetail" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="sal_price_change" :bill-id="currentDetail.id" embedded />
        </el-tab-pane>
        <el-tab-pane v-if="currentDetail" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="sal_price_change" :bill-id="currentDetail.id" />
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
