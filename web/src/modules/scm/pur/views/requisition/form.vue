<script setup lang="ts">
/**
 * 采购申请单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useAuthStore } from '@/kernel/stores/auth'
import {
  calcDocPricing,
  DocAttachmentsPanel,
  DocAuditInfo,
  DocColumnSelector,
  DocLogsPanel,
  DocTraceGraph,
  ERP_FIELD_PERMS,
  toRfc3339Date,
  useColumnConfig,
  useFieldPerm,
  type DocTotalItem,
} from '@/erp-kit'
import LineChangeDrawer from '../../components/LineChangeDrawer.vue'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  addDaysStr,
  createRequisition,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getRequisition,
  listPurOrgOptions,
  metaOf,
  SOURCE_CHANNEL_OPTIONS,
  submitRequisition,
  todayStr,
  toNumber,
  updateRequisition,
  type PurOrgDept,
  type PurOrgUser,
  type PurRequisition,
  type PurRequisitionItem,
  type PurSupplierOption,
  type PurTaxRateOption,
} from '../../api'

interface EditableReqLine
  extends Omit<PurRequisitionItem, 'qty' | 'taxRate' | 'estPriceWithTax'> {
  qty: string
  taxRate: string
  estPriceWithTax: string
  changeStatus?: string
  changeCount?: number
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
  (e: 'saved', doc: PurRequisition): void
  (e: 'loaded', doc: (PurRequisition & { changed?: boolean; lastChangeBillNo?: string }) | null): void
  (e: 'loading', v: boolean): void
}>()

const authStore = useAuthStore()
const { canViewPurEstPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')

const items = ref<MdmItem[]>([])
const suppliers = ref<PurSupplierOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])
const orgUsers = ref<PurOrgUser[]>([])
const orgDepts = ref<PurOrgDept[]>([])
const currentDetail = ref<(PurRequisition & { changed?: boolean; lastChangeBillNo?: string }) | null>(null)

const defaultTaxRate = computed(() => {
  const found = taxRates.value.find((t) => t.isDefault)
  return found ? String(found.rate) : '13'
})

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

// ==================== 明细列筛选配置 ====================
const {
  columns: lineColumns,
  presets: linePresets,
  visibleKeys: lineVisibleKeys,
  activePresetKey: lineActivePreset,
  isVisible: isColVisible,
  applyPreset: applyLinePreset,
  resetColumns: resetLineColumns,
} = useColumnConfig(
  'pur_requisition_lines',
  [
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'unit', label: '单位', group: '核心字段', defaultVisible: true },
    { key: 'changeStatus', label: '变更状态', group: '执行与流转', defaultVisible: true },
    { key: 'qty', label: '需求数量', group: '核心字段', locked: true },
    { key: 'estPriceWithTax', label: '预估含税单价', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_EST_PRICE },
    { key: 'taxRate', label: '税率(%)', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_EST_PRICE },
    { key: 'estAmountWithTax', label: '预估含税金额', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_EST_PRICE },
    { key: 'progress', label: '已转单/已审订单/可下推', group: '执行与流转', defaultVisible: true },
    { key: 'requiredDate', label: '需求日期', group: '执行与流转', defaultVisible: true },
    { key: 'suggestSupplier', label: '意向供应商', group: '执行与流转', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'unit', 'qty', 'progress'] },
    {
      key: 'exec',
      label: '执行进度',
      keys: ['item', 'unit', 'changeStatus', 'qty', 'estPriceWithTax', 'taxRate', 'estAmountWithTax', 'progress', 'requiredDate', 'suggestSupplier', 'remark'],
    },
  ],
)

const form = reactive({
  id: '',
  billNo: '',
  bizDate: todayStr(),
  deptId: '',
  applicantId: '',
  requiredDate: addDaysStr(14),
  remark: '',
  items: [] as EditableReqLine[],
})

let initialSnapshot = ''
function snapshot(): string {
  return JSON.stringify(form)
}

function onApplicantChange(uid: string) {
  const u = orgUsers.value.find((item) => item.id === uid)
  if (u?.deptId) {
    form.deptId = u.deptId
  }
}

function emptyLine(): EditableReqLine {
  return {
    itemId: '',
    itemCode: '',
    itemName: '',
    spec: '',
    unitName: '',
    qty: '1',
    taxRate: defaultTaxRate.value,
    estPriceWithTax: '0',
    requiredDate: form.requiredDate || addDaysStr(14),
    suggestSupplierId: null,
    remark: '',
  }
}

const totalQty = computed(() => form.items.reduce((acc, l) => acc + toNumber(l.qty), 0))

const localPricing = computed(() => {
  try {
    return calcDocPricing({
      taxIncluded: true,
      exchangeRate: '1',
      lines: form.items.map((l) => ({
        qty: l.qty || '0',
        price: '0',
        priceWithTax: l.estPriceWithTax || '0',
        taxRate: l.taxRate || '0',
        discountRate: '0',
      })),
    })
  } catch {
    return null
  }
})

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '需求总量', value: formatQty(totalQty.value), highlight: true },
  ]
  if (canViewPurEstPrice.value && localPricing.value) {
    arr.push(
      { label: '预估未税金额', value: `¥${formatMoney(localPricing.value.amount)}` },
      { label: '预估税额', value: `¥${formatMoney(localPricing.value.taxAmount)}`, muted: true },
      { label: '预估含税金额', value: `¥${formatMoney(localPricing.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
})

function lineRemainQty(line: PurRequisitionItem, headerClosed = false): number {
  if (headerClosed || line.closed) return 0
  return Math.max(0, toNumber(line.qty) - toNumber(line.linkedQty))
}

function onItemChange(line: EditableReqLine) {
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.itemCode = it.itemCode
  line.itemName = it.itemName
  line.spec = it.spec
  line.unitName = it.baseUnitName || ''
}

function addLine() {
  form.items.push(emptyLine())
}

function removeLine(idx: number) {
  form.items.splice(idx, 1)
}

function changeTypeLabel(t?: string): string {
  if (t === 'add') return '新增'
  if (t === 'cancel') return '取消'
  if (t === 'modify') return '变更'
  return '原始'
}

function changeTypeTag(t?: string): 'success' | 'warning' | 'danger' | 'info' {
  if (t === 'add') return 'success'
  if (t === 'cancel') return 'danger'
  if (t === 'modify') return 'warning'
  return 'info'
}

const lineChangeVisible = ref(false)
const lineChangeLineId = ref('')
const lineChangeLabel = ref('')

function openLineChange(line: EditableReqLine) {
  if (!line.id) return
  const info = itemMap.value.get(line.itemId)
  lineChangeLineId.value = line.id
  lineChangeLabel.value = info ? `${info.itemCode} ${info.itemName}` : ''
  lineChangeVisible.value = true
}

function resetForm() {
  currentDetail.value = null
  activeTab.value = 'items'
  const defaultUid = authStore.user?.id || ''
  const defaultUser = orgUsers.value.find((u) => u.id === defaultUid)
  Object.assign(form, {
    id: '',
    billNo: '',
    bizDate: todayStr(),
    deptId: authStore.user?.deptId || defaultUser?.deptId || '',
    applicantId: defaultUid,
    requiredDate: addDaysStr(14),
    remark: '',
    items: [emptyLine()],
  })
}

async function loadOptions() {
  const [itemRes, orgRes] = await Promise.all([
    listItems({ page: 1, pageSize: 200 }).catch(() => []),
    listPurOrgOptions().catch(() => ({ users: [], depts: [], suppliers: [], taxRates: [], currencies: [] })),
  ])
  items.value = unwrapList(itemRes)
  suppliers.value = orgRes?.suppliers || []
  taxRates.value = orgRes?.taxRates || []
  orgUsers.value = orgRes?.users || []
  orgDepts.value = orgRes?.depts || []
}

async function loadDoc() {
  loading.value = true
  emit('loading', true)
  try {
    if (props.docId) {
      const detail = await getRequisition(props.docId)
      currentDetail.value = detail as PurRequisition & { changed?: boolean; lastChangeBillNo?: string }
      const rawLines = detail.items || []
      Object.assign(form, {
        id: detail.id,
        billNo: detail.billNo,
        bizDate:
          formatDate(detail.billDate || detail.bizDate) === '-'
            ? todayStr()
            : formatDate(detail.billDate || detail.bizDate),
        deptId: detail.deptId || '',
        applicantId: detail.applicantId || '',
        requiredDate: detail.requiredDate ? formatDate(detail.requiredDate) : '',
        remark: detail.remark || '',
        items: rawLines.map((l) => {
          const it = itemMap.value.get(l.itemId)
          return {
            ...l,
            itemCode: l.itemCode || it?.itemCode || '',
            itemName: l.itemName || it?.itemName || '',
            spec: l.spec || it?.spec || '',
            unitName: l.unitName || it?.baseUnitName || '',
            qty: String(l.qty ?? '1'),
            taxRate: String(l.taxRate ?? defaultTaxRate.value),
            estPriceWithTax: String(l.estPriceWithTax ?? l.estPrice ?? '0'),
            requiredDate: l.requiredDate ? formatDate(l.requiredDate) : null,
            suggestSupplierId: l.suggestedSupplierId || l.suggestSupplierId || null,
            remark: l.remark || '',
          }
        }),
      })
      if (!form.items.length && !props.readonly) form.items.push(emptyLine())
      emit('loaded', currentDetail.value)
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

async function save(): Promise<PurRequisition | null> {
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning('请至少录入一条有效的物料与需求数量')
    return null
  }
  saving.value = true
  try {
    const payload = {
      billDate: toRfc3339Date(form.bizDate) || toRfc3339Date(todayStr())!,
      deptId: form.deptId || null,
      applicantId: form.applicantId || null,
      requiredDate: toRfc3339Date(form.requiredDate),
      taxIncluded: true,
      remark: form.remark,
      items: validItems.map((l, idx) => ({
        lineNo: idx + 1,
        itemId: l.itemId,
        unitId: l.unitId || itemMap.value.get(l.itemId)?.baseUnitId || undefined,
        qty: String(l.qty),
        estPriceWithTax: l.estPriceWithTax || '0',
        taxRate: l.taxRate || '0',
        requiredDate: toRfc3339Date(l.requiredDate || form.requiredDate),
        suggestedSupplierId: l.suggestSupplierId || null,
        remark: l.remark || '',
      })),
    }
    let saved: PurRequisition
    if (props.docId) {
      saved = await updateRequisition(props.docId, payload)
      ElMessage.success('采购申请单已更新')
    } else {
      saved = await createRequisition(payload)
      ElMessage.success('采购申请单已创建')
    }
    initialSnapshot = snapshot()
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
  await ElMessageBox.confirm(
    `确认提交采购申请单「${currentDetail.value.billNo}」审批？提交后将按审批流规则流转给对应审批人。`,
    '提交审批',
    { type: 'warning' },
  )
  const saved = await save()
  if (!saved) return false
  const res = await submitRequisition(saved.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  emit('saved', saved)
  return true
}

function isDirty(): boolean {
  if (props.readonly) return false
  return snapshot() !== initialSnapshot
}

let masterReady = false
onMounted(async () => {
  await loadOptions()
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

defineExpose({ handleSave, handleSubmit, isDirty, reload: loadDoc })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <div class="rounded-lg border border-gray-200 bg-white px-4 pt-3.5 pb-3">
      <el-form :model="form" label-width="84px" size="small" :disabled="readonly">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
          <el-form-item label="需求人" required>
            <el-select
              v-model="form.applicantId"
              filterable
              clearable
              placeholder="选择需求人"
              style="width: 100%"
              @change="onApplicantChange"
            >
              <el-option
                v-for="u in orgUsers"
                :key="u.id"
                :label="`${u.nickname || u.username}${u.deptName ? '（' + u.deptName + '）' : ''}`"
                :value="u.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="需求部门" required>
            <el-select
              v-model="form.deptId"
              filterable
              clearable
              placeholder="选择需求部门"
              style="width: 100%"
            >
              <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="申请日期" required>
            <el-date-picker
              v-model="form.bizDate"
              type="date"
              value-format="YYYY-MM-DD"
              style="width: 100%"
            />
          </el-form-item>
          <el-form-item label="需求日期">
            <el-date-picker
              v-model="form.requiredDate"
              type="date"
              value-format="YYYY-MM-DD"
              style="width: 100%"
            />
          </el-form-item>
          <el-form-item label="用途/备注" class="md:col-span-4">
            <el-input v-model="form.remark" placeholder="采购用途、项目号或紧急程度说明" />
          </el-form-item>
        </div>
      </el-form>

      <div
        v-if="currentDetail"
        class="mt-1.5 flex flex-wrap items-center gap-x-4 gap-y-1 border-t border-gray-100 pt-2.5 text-xs text-gray-500"
      >
        <span>来源：<b class="font-medium text-gray-700">{{ metaOf(SOURCE_CHANNEL_OPTIONS, currentDetail.sourceChannel || 'manual').label }}</b></span>
        <span>申请总量：<b class="font-medium tabular-nums text-gray-700">{{ formatQty(currentDetail.totalQty) }}</b></span>
        <span v-if="canViewPurEstPrice">预估含税金额：<b class="font-medium tabular-nums text-gray-700">¥{{ formatMoney(currentDetail.estAmountWithTax ?? 0) }}</b></span>
        <span>已转订单：<b class="font-medium tabular-nums text-gray-700">{{ formatQty(currentDetail.linkedQty) }}</b></span>
        <span>已审订单：<b class="font-medium tabular-nums text-gray-700">{{ formatQty(currentDetail.orderedQty) }}</b></span>
        <span>剩余可下推：<b class="font-medium tabular-nums text-gray-700">{{ formatQty(currentDetail.remainQty) }}</b></span>
      </div>
    </div>

    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <el-tab-pane label="请购明细" name="items">
          <div class="mb-2.5 flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <el-button v-if="!readonly" type="primary" plain size="small" @click="addLine">
                + 新增明细行
              </el-button>
              <span class="text-xs text-gray-500">
                点击行内「变更状态」徽标可查看上游/下游变更明细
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
            <el-table-column label="物料" min-width="210">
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
                <span v-else>{{ row.itemCode }} {{ row.itemName }} {{ row.spec }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('unit')" label="单位" width="65" align="center">
              <template #default="{ row }">
                {{ row.unitName || itemMap.get(row.itemId)?.baseUnitName || '-' }}
              </template>
            </el-table-column>
            <el-table-column v-if="readonly && isColVisible('changeStatus')" label="变更状态" width="95" align="center">
              <template #default="{ row }">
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
                <span v-else class="text-gray-400">原始</span>
              </template>
            </el-table-column>
            <el-table-column label="需求数量" width="105" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.qty" size="small" />
                <span v-else class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
              </template>
            </el-table-column>
            <el-table-column
              v-if="canViewPurEstPrice && isColVisible('estPriceWithTax')"
              label="预估含税单价"
              width="115"
              align="right"
            >
              <template #default="{ row, $index }">
                <el-input v-if="!readonly" v-model="row.estPriceWithTax" size="small" />
                <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.estPriceWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="80" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.taxRate" size="small" />
                <span v-else class="tabular-nums">{{ row.taxRate }}%</span>
              </template>
            </el-table-column>
            <el-table-column
              v-if="canViewPurEstPrice && isColVisible('estAmountWithTax')"
              label="预估含税金额"
              width="120"
              align="right"
            >
              <template #default="{ row, $index }">
                <span class="font-medium tabular-nums">
                  {{ formatMoney(localPricing?.lines[$index]?.amountWithTax ?? row.estAmountWithTax ?? 0) }}
                </span>
              </template>
            </el-table-column>
            <el-table-column v-if="readonly && isColVisible('progress')" label="已转单 / 已审订单 / 可下推" width="180" align="right">
              <template #default="{ row }">
                <span class="tabular-nums text-blue-700">{{ formatQty(row.linkedQty) }}</span>
                <span class="mx-1 text-gray-400">/</span>
                <span class="tabular-nums text-emerald-700">{{ formatQty(row.executedQty) }}</span>
                <span class="mx-1 text-gray-400">/</span>
                <span class="tabular-nums text-amber-700">{{ formatQty(lineRemainQty(row, Boolean(currentDetail?.closed))) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('requiredDate')" label="需求日期" width="135">
              <template #default="{ row }">
                <el-date-picker
                  v-if="!readonly"
                  v-model="row.requiredDate"
                  type="date"
                  value-format="YYYY-MM-DD"
                  size="small"
                  style="width: 120px"
                />
                <span v-else class="tabular-nums">{{ formatDate(row.requiredDate) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('suggestSupplier')" label="意向供应商" min-width="165">
              <template #default="{ row }">
                <el-select
                  v-if="!readonly"
                  v-model="row.suggestSupplierId"
                  clearable
                  filterable
                  placeholder="可选"
                  size="small"
                  style="width: 100%"
                >
                  <el-option
                    v-for="s in suppliers"
                    :key="s.id"
                    :label="`${s.supplierCode} ${s.supplierName}`"
                    :value="s.id"
                  />
                </el-select>
                <span v-else>
                  {{ row.suggestSupplierName || (row.suggestSupplierId ? supplierMap.get(row.suggestSupplierId)?.supplierName : '-') }}
                </span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="110">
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

        <el-tab-pane v-if="currentDetail?.id" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="pur_requisition"
            :bill-id="currentDetail.id"
            :bill-no="currentDetail.billNo"
            :readonly="readonly"
          />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail?.id" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="pur_requisition" :bill-id="currentDetail.id" embedded />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail?.id" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="pur_requisition" :bill-id="currentDetail.id" />
        </el-tab-pane>
      </el-tabs>
    </div>

    <LineChangeDrawer
      v-model="lineChangeVisible"
      src-type="pur_requisition"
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
