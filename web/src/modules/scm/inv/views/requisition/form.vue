<script setup lang="ts">
/**
 * 领用申请单表单主体（新建 / 编辑 / 查看共用，风格 A+ 双卡布局）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Delete, Plus, Refresh } from '@element-plus/icons-vue'
import { useAuthStore } from '@/kernel/stores/auth'
import {
  DocBodyCard,
  DocHeaderCard,
  DocKvField,
  DocProgressCell,
  toRfc3339Date,
  unifiedStatusMeta,
  useFieldPerm,
  type DocBodyTabDef,
} from '@/erp-kit'
import {
  createInvRequisition,
  formatDate,
  formatMoney,
  formatQty,
  getInvRequisition,
  getInvRequisitionOptions,
  INV_REQUISITION_PURPOSE_OPTIONS,
  listInvStockPickOptions,
  submitInvRequisition,
  todayStr,
  toNumber,
  updateInvRequisition,
  type InvReqDeptOption,
  type InvReqItemOption,
  type InvReqUserOption,
  type InvReqWarehouseOption,
  type InvRequisition,
  type InvRequisitionItem,
} from '@/modules/scm/inv/api'
import { useLineAvailableStock } from '../../../composables/useLineAvailableStock'
import LineStockCell from '../../../components/LineStockCell.vue'
import StockPickerDialog, {
  type StockPickLine,
  type StockPickQuery,
} from '../../../components/StockPickerDialog.vue'

interface EditableLine {
  id?: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  qty: string
  linkedQty?: string | number
  executedQty?: string | number
  availableQty?: string | number
  estUnitCost?: string | number | null
  estAmount?: string | number | null
  requiredDate?: string
  closed?: boolean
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
  (e: 'saved', doc: InvRequisition): void
  (e: 'loaded', doc: InvRequisition | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const router = useRouter()
const authStore = useAuthStore()
const { t } = useI18n()
const { canViewInvCost } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')

const depts = ref<InvReqDeptOption[]>([])
const users = ref<InvReqUserOption[]>([])
const warehouses = ref<InvReqWarehouseOption[]>([])
const items = ref<InvReqItemOption[]>([])
const currentDetail = ref<InvRequisition | null>(null)

const itemMap = computed(() => {
  const m = new Map<string, InvReqItemOption>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const userMap = computed(() => {
  const m = new Map<string, InvReqUserOption>()
  for (const u of users.value) m.set(u.id, u)
  return m
})

const deptMap = computed(() => {
  const m = new Map<string, InvReqDeptOption>()
  for (const d of depts.value) m.set(d.id, d)
  return m
})

const whMap = computed(() => {
  const m = new Map<string, InvReqWarehouseOption>()
  for (const w of warehouses.value) m.set(w.id, w)
  return m
})

const form = reactive({
  id: '',
  billNo: '',
  billDate: todayStr(),
  deptId: '',
  applicantId: '',
  warehouseId: '',
  purposeCode: 'personal',
  requiredDate: todayStr(),
  remark: '',
  items: [] as EditableLine[],
})

let initialSnapshot = ''
function snapshot(): string {
  return JSON.stringify({
    billDate: form.billDate,
    deptId: form.deptId,
    applicantId: form.applicantId,
    warehouseId: form.warehouseId,
    purposeCode: form.purposeCode,
    requiredDate: form.requiredDate,
    remark: form.remark,
    items: form.items.map((l) => ({
      itemId: l.itemId,
      qty: String(l.qty ?? ''),
      requiredDate: l.requiredDate || '',
      remark: l.remark || '',
    })),
  })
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

function emptyLine(): EditableLine {
  return {
    itemId: '',
    qty: '1',
    requiredDate: form.requiredDate || todayStr(),
    remark: '',
  }
}

function onApplicantChange(uid: string) {
  const u = userMap.value.get(uid)
  if (u?.deptId) {
    form.deptId = u.deptId
  }
}

const { detailOf, totalSupplyOf, loading: stockLoading, error: stockError, refresh: refreshStock } = useLineAvailableStock({
  warehouseId: () => form.warehouseId,
  itemIds: () => form.items.map((l) => l.itemId),
})

// ==================== 库存查询弹窗（通用复用） ====================
const stockPickerVisible = ref(false)
const stockPickerItemId = ref('')
const stockPickerItemLabel = ref('')

function fetchStockOptions(params: StockPickQuery) {
  return listInvStockPickOptions({ ...params, ignoreWhScope: true })
}

function openStockPicker(line?: EditableLine) {
  stockPickerItemId.value = line?.itemId || ''
  const info = line?.itemId ? itemMap.value.get(line.itemId) : undefined
  stockPickerItemLabel.value = line?.itemId
    ? `${line.itemCode || info?.itemCode || ''} ${line.itemName || info?.itemName || ''}`.trim()
    : ''
  stockPickerVisible.value = true
}

function handleStockPickConfirm(picked: StockPickLine[]) {
  if (!picked.length || props.readonly) return
  if (form.items.length === 1 && !form.items[0].itemId) {
    form.items.splice(0, 1)
  }
  for (const p of picked) {
    if (!itemMap.value.has(p.itemId) && (p.itemCode || p.itemName)) {
      items.value.push({
        id: p.itemId,
        itemCode: p.itemCode || '',
        itemName: p.itemName || '',
        spec: p.spec || '',
        baseUnitId: '',
        baseUnitName: p.unitName || '',
      })
    }
    const existing = form.items.find((l) => l.itemId === p.itemId)
    if (existing) {
      existing.qty = String(toNumber(existing.qty) + toNumber(p.qty))
    } else {
      const info = itemMap.value.get(p.itemId)
      const line = emptyLine()
      line.itemId = p.itemId
      line.qty = String(p.qty)
      if (info) {
        line.itemCode = info.itemCode
        line.itemName = info.itemName
        line.spec = info.spec
        line.unitId = info.baseUnitId
        line.unitName = info.baseUnitName
      } else {
        line.itemCode = p.itemCode
        line.itemName = p.itemName
        line.spec = p.spec
        line.unitName = p.unitName
      }
      form.items.push(line)
    }
  }
}

function onItemChange(line: EditableLine, itemId: string) {
  const info = itemMap.value.get(itemId)
  if (info) {
    line.itemCode = info.itemCode
    line.itemName = info.itemName
    line.spec = info.spec
    line.unitId = info.baseUnitId
    line.unitName = info.baseUnitName
  }
}

function addLine() {
  form.items.push(emptyLine())
}

function removeLine(idx: number) {
  form.items.splice(idx, 1)
  if (!form.items.length) form.items.push(emptyLine())
}

const purposeLabel = computed(() => {
  const found = INV_REQUISITION_PURPOSE_OPTIONS.find((p) => p.value === form.purposeCode)
  return found ? t(found.labelKey) : form.purposeCode || '-'
})

const applicantDisplay = computed(() => {
  if (currentDetail.value?.applicantName) return currentDetail.value.applicantName
  const u = userMap.value.get(form.applicantId)
  return u ? u.nickname || u.username : '-'
})

const deptDisplay = computed(() => {
  if (currentDetail.value?.deptName) return currentDetail.value.deptName
  return deptMap.value.get(form.deptId)?.name || '-'
})

const whDisplay = computed(() => {
  if (currentDetail.value?.whName) return currentDetail.value.whName
  if (!form.warehouseId) return t('inv.requisition.warehouseAny')
  return whMap.value.get(form.warehouseId)?.whName || '-'
})

const totalQty = computed(() => form.items.reduce((sum, l) => sum + toNumber(l.qty), 0))

const extraTabs = computed<DocBodyTabDef[]>(() => {
  if (!props.docId) return []
  return [
    {
      name: 'downstream',
      label: t('inv.requisition.tabDownstream'),
      count: currentDetail.value?.downstreamDocs?.length || 0,
    },
  ]
})

function resetForCreate() {
  currentDetail.value = null
  activeTab.value = 'items'
  const curUid = authStore.user?.id || ''
  const curUser = userMap.value.get(curUid)
  Object.assign(form, {
    id: '',
    billNo: '',
    billDate: todayStr(),
    applicantId: curUid,
    deptId: curUser?.deptId || authStore.user?.deptId || '',
    warehouseId: '',
    purposeCode: 'personal',
    requiredDate: todayStr(),
    remark: '',
    items: [emptyLine()],
  })
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
  emit('loaded', null)
}

async function loadDetail(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getInvRequisition(id)
    currentDetail.value = detail
    activeTab.value = 'items'
    Object.assign(form, {
      id: detail.id,
      billNo: detail.billNo,
      billDate: formatDate(detail.billDate) === '-' ? todayStr() : formatDate(detail.billDate),
      deptId: detail.deptId || '',
      applicantId: detail.applicantId || '',
      warehouseId: detail.warehouseId || '',
      purposeCode: detail.purposeCode || 'dept_consume',
      requiredDate: detail.requiredDate ? formatDate(detail.requiredDate) : '',
      remark: detail.remark || '',
      items: (detail.items || []).map((it: InvRequisitionItem) => ({
        id: it.id,
        itemId: it.itemId,
        itemCode: it.itemCode,
        itemName: it.itemName,
        spec: it.spec,
        unitId: it.unitId,
        unitName: it.unitName,
        qty: String(it.qty ?? '0'),
        linkedQty: it.linkedQty,
        executedQty: it.executedQty,
        availableQty: it.availableQty,
        estUnitCost: it.estUnitCost,
        estAmount: it.estAmount,
        requiredDate: it.requiredDate ? formatDate(it.requiredDate) : '',
        closed: it.closed,
        remark: it.remark || '',
      })),
    })
    if (!form.items.length && !props.readonly) form.items.push(emptyLine())
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    emit('loaded', detail)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

let optionsLoaded = false
async function loadOptions() {
  if (optionsLoaded) return
  const opt = await getInvRequisitionOptions().catch(() => ({ depts: [], users: [], warehouses: [], items: [] }))
  depts.value = opt.depts || []
  users.value = opt.users || []
  warehouses.value = opt.warehouses || []
  items.value = opt.items || []
  optionsLoaded = true
}

async function save(andSubmit = false): Promise<InvRequisition | null> {
  if (props.readonly) return null
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning(t('inv.requisition.errMinOneLine'))
    return null
  }
  if (andSubmit) {
    // 若库存仍在加载中，等待本轮查询完成后再校验；若瞬时查询失败则放行由后端权威校验
    if (stockLoading.value) {
      await refreshStock()
    }
    // 含在途放行校验：当前可用 + 调拨在途 + 预计入库 >= 申请数量
    const qtyByItem = new Map<string, number>()
    const lineNoByItem = new Map<string, number>()
    validItems.forEach((l, idx) => {
      qtyByItem.set(l.itemId, (qtyByItem.get(l.itemId) || 0) + toNumber(l.qty))
      if (!lineNoByItem.has(l.itemId)) lineNoByItem.set(l.itemId, idx + 1)
    })
    for (const [itemId, reqQty] of qtyByItem.entries()) {
      const supply = totalSupplyOf(itemId)
      if (supply !== null && reqQty > supply + 1e-9) {
        const lineNo = lineNoByItem.get(itemId) || 1
        ElMessage.warning(
          t('inv.requisition.msgStockShortage', {
            lineNo,
            supply: formatQty(supply),
            reqQty: formatQty(reqQty),
          }),
        )
        return null
      }
    }
  }
  saving.value = true
  try {
    const payload = {
      billDate: toRfc3339Date(form.billDate) || toRfc3339Date(todayStr())!,
      deptId: form.deptId || null,
      applicantId: form.applicantId || null,
      warehouseId: form.warehouseId || null,
      purposeCode: form.purposeCode || 'dept_consume',
      requiredDate: form.requiredDate ? toRfc3339Date(form.requiredDate) : null,
      remark: form.remark,
      items: validItems.map((l) => ({
        itemId: l.itemId,
        unitId: l.unitId || undefined,
        qty: String(l.qty),
        requiredDate: l.requiredDate ? toRfc3339Date(l.requiredDate) : null,
        remark: l.remark || '',
      })),
    }
    let res: InvRequisition
    if (props.docId) {
      res = await updateInvRequisition(props.docId, payload)
      if (!andSubmit) ElMessage.success(t('inv.requisition.updated'))
    } else {
      res = await createInvRequisition(payload)
      if (!andSubmit) ElMessage.success(t('inv.requisition.created'))
    }
    if (andSubmit && res?.id) {
      res = await submitInvRequisition(res.id)
      ElMessage.success(
        t(res.docStatus === 'pending' ? 'inv.requisition.submitPending' : 'inv.requisition.submitAutoApproved'),
      )
    }
    currentDetail.value = res
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    emit('saved', res)
    return res
  } finally {
    saving.value = false
  }
}

function openOtherOut(id: string) {
  void router.push({ path: '/inv/other-out/edit', query: { id, mode: 'view' } })
}

async function reload() {
  if (props.docId) {
    await loadDetail(props.docId)
  } else {
    resetForCreate()
  }
}

watch(
  () => props.docId,
  (id) => {
    if (id) void loadDetail(id)
    else resetForCreate()
  },
)

watch(
  () => props.readonly,
  (ro) => {
    if (!ro && !optionsLoaded) {
      void loadOptions()
    }
  },
)

onMounted(async () => {
  if (props.readonly && props.docId) {
    // 查看态详情已包含全部显示名称，仅轻量拉取仓库列表供「库存查询」弹窗筛选使用
    await Promise.all([
      reload(),
      getInvRequisitionOptions({ lite: true })
        .then((res) => {
          warehouses.value = res.warehouses || []
        })
        .catch(() => {}),
    ])
    return
  }
  await Promise.all([loadOptions(), reload()])
})

defineExpose({
  save,
  reload,
  isDirty,
})
</script>

<template>
  <div v-loading="loading" class="erp-doc-form-body">
    <!-- 卡 1：单据头（标准 4 列 KV 网格 + 整单领用进度 + 审计条） -->
    <DocHeaderCard
      :closed="currentDetail?.closed"
      :close-reason="currentDetail?.closeReason"
      :audit-doc="currentDetail"
      :show-progress="readonly && Boolean(props.docId)"
      :progress-label="t('inv.requisition.colProgress')"
      :progress-current="toNumber(currentDetail?.executedQty)"
      :progress-total="toNumber(currentDetail?.totalQty)"
    >
      <DocKvField
        data-tour="req-purpose"
        :label="t('inv.requisition.colPurpose')"
        required
        :readonly="readonly"
        :value="purposeLabel"
      >
        <el-select v-model="form.purposeCode" size="small" style="width: 100%">
          <el-option
            v-for="p in INV_REQUISITION_PURPOSE_OPTIONS"
            :key="p.value"
            :label="t(p.labelKey)"
            :value="p.value"
          />
        </el-select>
      </DocKvField>

      <DocKvField
        :label="t('inv.requisition.colApplicant')"
        :readonly="readonly"
        :value="applicantDisplay"
      >
        <el-select
          v-model="form.applicantId"
          filterable
          clearable
          size="small"
          style="width: 100%"
          @change="onApplicantChange"
        >
          <el-option
            v-for="u in users"
            :key="u.id"
            :label="u.nickname ? `${u.nickname} (${u.username})` : u.username"
            :value="u.id"
          />
        </el-select>
      </DocKvField>

      <DocKvField
        :label="t('inv.requisition.colDept')"
        :readonly="readonly"
        :value="deptDisplay"
      >
        <el-select v-model="form.deptId" filterable clearable size="small" style="width: 100%">
          <el-option v-for="d in depts" :key="d.id" :label="d.name" :value="d.id" />
        </el-select>
      </DocKvField>

      <DocKvField
        data-tour="req-warehouse"
        :label="t('inv.requisition.colWarehouse')"
        :readonly="readonly"
        :value="whDisplay"
      >
        <el-select
          v-model="form.warehouseId"
          :placeholder="t('inv.requisition.warehouseAny')"
          filterable
          clearable
          size="small"
          style="width: 100%"
        >
          <el-option v-for="w in warehouses" :key="w.id" :label="`${w.whCode} · ${w.whName}`" :value="w.id" />
        </el-select>
      </DocKvField>

      <DocKvField
        :label="t('inv.requisition.colBillDate')"
        required
        num
        :readonly="readonly"
        :value="formatDate(form.billDate)"
      >
        <el-date-picker
          v-model="form.billDate"
          type="date"
          size="small"
          value-format="YYYY-MM-DD"
          style="width: 100%"
        />
      </DocKvField>

      <DocKvField
        :label="t('inv.requisition.colRequiredDate')"
        num
        :readonly="readonly"
        :value="form.requiredDate ? formatDate(form.requiredDate) : ''"
      >
        <el-date-picker
          v-model="form.requiredDate"
          type="date"
          size="small"
          value-format="YYYY-MM-DD"
          style="width: 100%"
        />
      </DocKvField>

      <DocKvField
        :label="t('inv.requisition.colRemark')"
        :span="2"
        multiline
        :readonly="readonly"
        :value="form.remark"
      >
        <el-input
          v-model="form.remark"
          type="textarea"
          size="small"
          :autosize="{ minRows: 1, maxRows: 3 }"
          maxlength="500"
          show-word-limit
        />
      </DocKvField>
    </DocHeaderCard>

    <!-- 卡 2：明细 / 下游出库单 / 附件 / 追溯 / 日志 -->
    <DocBodyCard
      v-model="activeTab"
      :items-label="t('inv.requisition.tabItems')"
      :items-count="form.items.length"
      :extra-tabs="extraTabs"
      bill-type="inv_requisition"
      :bill-id="props.docId"
      :bill-no="currentDetail?.billNo"
      :readonly="currentDetail?.status === 'done' || currentDetail?.status === 'closed'"
      :show-attachments="Boolean(props.docId)"
      :show-trace="Boolean(props.docId)"
      :show-logs="Boolean(props.docId)"
    >
      <template #toolbar>
        <el-button size="small" plain @click="openStockPicker()">
          {{ t('inv.common.stockLookup') }}
        </el-button>
        <el-button size="small" :icon="Refresh" :loading="stockLoading" @click="refreshStock">
          {{ t('inv.common.refreshStock') }}
        </el-button>
        <div class="flex-1" />
        <el-button v-if="!readonly" type="primary" plain size="small" :icon="Plus" @click="addLine">
          {{ t('inv.requisition.addLine') }}
        </el-button>
      </template>

      <el-table :data="form.items" border stripe style="width: 100%">
        <el-table-column type="index" label="#" width="48" align="center" />

        <el-table-column :label="t('inv.requisition.colItem')" min-width="240">
          <template #default="{ row }">
            <el-select
              v-if="!readonly"
              v-model="row.itemId"
              filterable
              style="width: 100%"
              @change="(v: string) => onItemChange(row, v)"
            >
              <el-option
                v-for="it in items"
                :key="it.id"
                :label="`${it.itemCode} · ${it.itemName}${it.spec ? ` (${it.spec})` : ''}`"
                :value="it.id"
              />
            </el-select>
            <span v-else>
              {{ row.itemCode }} · {{ row.itemName }}
              <span v-if="row.spec" style="color: var(--el-text-color-secondary)"> ({{ row.spec }})</span>
            </span>
          </template>
        </el-table-column>

        <el-table-column :label="t('inv.requisition.colUnit')" width="80" align="center">
          <template #default="{ row }">
            {{ row.unitName || itemMap.get(row.itemId)?.baseUnitName || '-' }}
          </template>
        </el-table-column>

        <el-table-column :label="t('inv.requisition.colQty')" width="130" align="right">
          <template #default="{ row }">
            <el-input-number
              v-if="!readonly"
              v-model="row.qty"
              :min="0.0001"
              :precision="4"
              :controls="false"
              size="small"
              style="width: 100%"
            />
            <span v-else>{{ formatQty(row.qty) }}</span>
          </template>
        </el-table-column>

        <el-table-column :label="t('inv.requisition.colAvailableQty')" width="155" align="right">
          <template #default="{ row }">
            <LineStockCell
              :item-id="row.itemId"
              :detail="detailOf(row.itemId)"
              :req-qty="row.qty"
              :loading="stockLoading"
              :error="stockError"
              :show-detail-link="Boolean(row.itemId)"
              mode="out"
              @detail="openStockPicker(row)"
            />
          </template>
        </el-table-column>

        <el-table-column v-if="readonly && props.docId" :label="t('inv.requisition.colProgress')" width="150">
          <template #default="{ row }">
            <DocProgressCell :current="toNumber(row.executedQty)" :total="toNumber(row.qty)" />
          </template>
        </el-table-column>

        <el-table-column v-if="canViewInvCost && props.docId" :label="t('inv.requisition.colEstUnitCost')" width="110" align="right">
          <template #default="{ row }">{{ formatMoney(row.estUnitCost) }}</template>
        </el-table-column>

        <el-table-column v-if="canViewInvCost && props.docId" :label="t('inv.requisition.colLineEstAmount')" width="115" align="right">
          <template #default="{ row }">{{ formatMoney(row.estAmount) }}</template>
        </el-table-column>

        <el-table-column :label="t('inv.requisition.colRequiredDate')" width="145">
          <template #default="{ row }">
            <el-date-picker
              v-if="!readonly"
              v-model="row.requiredDate"
              type="date"
              value-format="YYYY-MM-DD"
              size="small"
              style="width: 100%"
            />
            <span v-else>{{ row.requiredDate ? formatDate(row.requiredDate) : '-' }}</span>
          </template>
        </el-table-column>

        <el-table-column :label="t('inv.requisition.colLineRemark')" min-width="150">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.remark" size="small" maxlength="255" />
            <span v-else>{{ row.remark || '-' }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="!readonly" width="60" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button type="danger" link :icon="Delete" @click="removeLine($index)" />
          </template>
        </el-table-column>
      </el-table>

      <template #footer-right>
        <div class="erp-summary-item">
          <span class="erp-summary-label">{{ t('inv.requisition.colTotalQty') }}</span>
          <span class="erp-summary-val is-primary">{{ formatQty(totalQty) }}</span>
        </div>
        <div v-if="canViewInvCost && currentDetail?.estAmount != null" class="erp-summary-item">
          <span class="erp-summary-label">{{ t('inv.requisition.colEstAmount') }}</span>
          <span class="erp-summary-val">¥ {{ formatMoney(currentDetail.estAmount) }}</span>
        </div>
      </template>

      <template #tab-downstream>
        <el-empty v-if="!currentDetail?.downstreamDocs?.length" :description="t('inv.requisition.downstreamEmpty')" />
        <el-table v-else :data="currentDetail.downstreamDocs" border size="small">
          <el-table-column prop="tgtBillNo" :label="t('inv.requisition.downstreamBillNo')" min-width="180">
            <template #default="{ row }">
              <el-link type="primary" :underline="false" @click="openOtherOut(row.tgtId)">{{ row.tgtBillNo }}</el-link>
            </template>
          </el-table-column>
          <el-table-column prop="qty" :label="t('inv.requisition.downstreamQty')" width="120" align="right">
            <template #default="{ row }">{{ formatQty(row.qty) }}</template>
          </el-table-column>
          <el-table-column prop="tgtStatus" :label="t('inv.requisition.downstreamStatus')" width="120" align="center">
            <template #default="{ row }">
              <el-tag size="small" :type="unifiedStatusMeta(row.tgtStatus).tagType">
                {{ unifiedStatusMeta(row.tgtStatus).label }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('inv.requisition.colAction')" width="120" align="center">
            <template #default="{ row }">
              <el-button type="primary" link @click="openOtherOut(row.tgtId)">
                {{ t('inv.requisition.goOtherOut') }}
              </el-button>
            </template>
          </el-table-column>
        </el-table>
      </template>
    </DocBodyCard>

    <StockPickerDialog
      v-model="stockPickerVisible"
      :fetcher="fetchStockOptions"
      :warehouse-id="form.warehouseId"
      :warehouses="warehouses"
      :item-id="stockPickerItemId"
      :item-label="stockPickerItemLabel"
      :selectable="!readonly"
      @confirm="handleStockPickConfirm"
    />
  </div>
</template>
