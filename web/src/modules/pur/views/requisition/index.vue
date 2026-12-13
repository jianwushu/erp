<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { calcDocPricing, toRfc3339Date, useFieldPerm } from '@/erp-kit'
import {
  listItems,
  listSuppliers,
  listTaxRates,
  unwrapList,
  type MdmItem,
  type MdmSupplier,
  type MdmTaxRate,
} from '@/modules/mdm/api'
import {
  addDaysStr,
  auditRequisition,
  closeRequisition,
  createRequisition,
  deleteRequisition,
  DOC_STATUS_OPTIONS,
  EXEC_STATUS_OPTIONS,
  formatDate,
  formatDateTime,
  formatMoney,
  formatPrice,
  formatQty,
  getRequisition,
  gradeTagType,
  listRequisitions,
  metaOf,
  PRICE_SOURCE_OPTIONS,
  pushRequisitionToRfq,
  queryPriceCandidates,
  SOURCE_CHANNEL_OPTIONS,
  todayStr,
  toNumber,
  unauditRequisition,
  updateRequisition,
  type PriceCandidatesResp,
  type PurRequisition,
  type PurRequisitionItem,
  type SupplierPriceCandidate,
} from '../../api'

const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const items = ref<MdmItem[]>([])
const suppliers = ref<MdmSupplier[]>([])
const taxRates = ref<MdmTaxRate[]>([])

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const supplierMap = computed(() => {
  const m = new Map<string, MdmSupplier>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

const defaultTaxRate = computed(() => {
  const found = taxRates.value.find((t) => t.isDefault)
  return found ? String(found.rate) : '13'
})

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  PurRequisition,
  {
    billNo: string
    docStatus: string
    execStatus: string
    closed: boolean | ''
  }
>(listRequisitions, {
  billNo: '',
  docStatus: '',
  execStatus: '',
  closed: '',
})

// ==================== 抽屉编辑状态 ====================
const drawerVisible = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const readonlyMode = ref(false)

interface EditableReqLine extends PurRequisitionItem {
  qty: string
  estPrice: string
  taxRate: string
  estPriceWithTax: string
  estAmount: string
  estTaxAmount: string
  estAmountWithTax: string
}

const form = reactive({
  id: '',
  billNo: '',
  bizDate: todayStr(),
  requiredDate: addDaysStr(14),
  remark: '',
  items: [] as EditableReqLine[],
})

function emptyLine(): EditableReqLine {
  return {
    itemId: '',
    itemCode: '',
    itemName: '',
    spec: '',
    unitName: '',
    qty: '1',
    requiredDate: form.requiredDate || addDaysStr(14),
    suggestSupplierId: null,
    estPrice: '0',
    taxRate: defaultTaxRate.value,
    estPriceWithTax: '0',
    estAmount: '0',
    estTaxAmount: '0',
    estAmountWithTax: '0',
    remark: '',
  }
}

const docTotals = computed(() => {
  const res = calcDocPricing({
    taxIncluded: false,
    lines: form.items.map((l) => ({
      qty: l.qty || '0',
      price: l.estPrice || '0',
      taxRate: l.taxRate || '0',
    })),
  })
  return res
})

function recalcLine(line: EditableReqLine, byTaxIncluded = false) {
  const res = calcDocPricing({
    taxIncluded: byTaxIncluded,
    lines: [
      {
        qty: line.qty || '0',
        price: line.estPrice || '0',
        priceWithTax: line.estPriceWithTax || '0',
        taxRate: line.taxRate || '0',
      },
    ],
  })
  const calc = res.lines[0]
  if (calc) {
    line.estPrice = calc.price
    line.estPriceWithTax = calc.priceWithTax
    line.estAmount = calc.amount
    line.estTaxAmount = calc.taxAmount
    line.estAmountWithTax = calc.amountWithTax
  }
}

function onItemChange(line: EditableReqLine) {
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.itemCode = it.itemCode
  line.itemName = it.itemName
  line.spec = it.spec
  line.unitName = it.baseUnitName || ''
  if (it.refPurPrice !== null && it.refPurPrice !== undefined) {
    line.estPrice = String(it.refPurPrice)
    recalcLine(line, false)
  }
}

function addLine() {
  form.items.push(emptyLine())
}

function removeLine(idx: number) {
  form.items.splice(idx, 1)
}

function openCreate() {
  isEdit.value = false
  readonlyMode.value = false
  Object.assign(form, {
    id: '',
    billNo: '',
    bizDate: todayStr(),
    requiredDate: addDaysStr(14),
    remark: '',
    items: [emptyLine()],
  })
  drawerVisible.value = true
}

async function openDetail(row: PurRequisition, readonly: boolean) {
  isEdit.value = true
  readonlyMode.value = readonly
  const detail = await getRequisition(row.id)
  const rawLines = detail.items || detail.lines || []
  Object.assign(form, {
    id: detail.id,
    billNo: detail.billNo,
    bizDate:
      formatDate(detail.billDate || detail.bizDate) === '-'
        ? todayStr()
        : formatDate(detail.billDate || detail.bizDate),
    requiredDate: detail.requiredDate ? formatDate(detail.requiredDate) : '',
    remark: detail.remark || '',
    items: rawLines.map((l) => {
      const it = itemMap.value.get(l.itemId)
      const line: EditableReqLine = {
        ...l,
        itemCode: l.itemCode || it?.itemCode || '',
        itemName: l.itemName || it?.itemName || '',
        spec: l.spec || it?.spec || '',
        unitName: l.unitName || it?.baseUnitName || '',
        qty: String(l.qty ?? '1'),
        requiredDate: l.requiredDate ? formatDate(l.requiredDate) : null,
        suggestSupplierId: l.suggestedSupplierId || l.suggestSupplierId || null,
        estPrice: l.estPrice !== null && l.estPrice !== undefined ? String(l.estPrice) : '0',
        taxRate: String(l.taxRate ?? defaultTaxRate.value),
        estPriceWithTax:
          l.estPriceWithTax !== null && l.estPriceWithTax !== undefined
            ? String(l.estPriceWithTax)
            : '0',
        estAmount: l.estAmount !== null && l.estAmount !== undefined ? String(l.estAmount) : '0',
        estTaxAmount:
          l.estTaxAmount !== null && l.estTaxAmount !== undefined ? String(l.estTaxAmount) : '0',
        estAmountWithTax:
          l.estAmountWithTax !== null && l.estAmountWithTax !== undefined
            ? String(l.estAmountWithTax)
            : '0',
        remark: l.remark || '',
      }
      if (toNumber(line.estAmountWithTax) === 0 && toNumber(line.estPrice) > 0) {
        recalcLine(line, false)
      }
      return line
    }),
  })
  if (!form.items.length && !readonly) form.items.push(emptyLine())
  drawerVisible.value = true
}

async function handleSave() {
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning('请至少录入一条有效的物料与需求数量')
    return
  }
  saving.value = true
  try {
    const payload = {
      billDate: toRfc3339Date(form.bizDate) || toRfc3339Date(todayStr())!,
      requiredDate: toRfc3339Date(form.requiredDate),
      remark: form.remark,
      items: validItems.map((l, idx) => ({
        lineNo: idx + 1,
        itemId: l.itemId,
        unitId: l.unitId || itemMap.value.get(l.itemId)?.baseUnitId || undefined,
        qty: String(l.qty),
        requiredDate: toRfc3339Date(l.requiredDate || form.requiredDate),
        suggestedSupplierId: l.suggestSupplierId || null,
        estPrice: String(l.estPrice || '0'),
        taxRate: String(l.taxRate || '0'),
        estPriceWithTax: String(l.estPriceWithTax || '0'),
        remark: l.remark || '',
      })),
    }
    if (isEdit.value) {
      await updateRequisition(form.id, payload)
      ElMessage.success('采购申请单已更新')
    } else {
      await createRequisition(payload)
      ElMessage.success('采购申请单已创建')
    }
    drawerVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: PurRequisition) {
  await ElMessageBox.confirm(`确认审核采购申请单「${row.billNo}」？`, '审核确认', {
    type: 'warning',
  })
  await auditRequisition(row.id)
  ElMessage.success('审核成功')
  await load()
}

async function handleUnaudit(row: PurRequisition) {
  await ElMessageBox.confirm(`确认反审核采购申请单「${row.billNo}」？`, '反审核确认', {
    type: 'warning',
  })
  await unauditRequisition(row.id)
  ElMessage.success('反审核成功')
  await load()
}

async function handleClose(row: PurRequisition) {
  const { value } = await ElMessageBox.prompt(
    `确认关闭采购申请单「${row.billNo}」？关闭后将不可再下推询价或订单。`,
    '关闭确认',
    {
      inputPlaceholder: '请输入关闭原因（可选）',
      confirmButtonText: '确认关闭',
      cancelButtonText: '取消',
      type: 'warning',
    },
  )
  await closeRequisition(row.id, { reason: value || '' })
  ElMessage.success('采购申请单已关闭')
  await load()
}

async function handleDelete(row: PurRequisition) {
  await ElMessageBox.confirm(`确认删除草稿采购申请单「${row.billNo}」？`, '删除确认', {
    type: 'warning',
  })
  await deleteRequisition(row.id)
  ElMessage.success('已删除')
  await load()
}

// ==================== 候选供应商采购成本分析弹窗 ====================
const costDialogVisible = ref(false)
const costLoading = ref(false)
const costCanApply = ref(false)
const costResult = ref<PriceCandidatesResp | null>(null)

async function openCostPreviewFromDrawer() {
  const validLines = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请先选择至少一条物料与数量')
    return
  }
  costCanApply.value = !readonlyMode.value
  await loadCostCandidates(
    validLines.map((l) => ({ itemId: l.itemId, qty: String(l.qty) })),
  )
}

async function openCostPreviewFromRow(row: PurRequisition) {
  const detail = await getRequisition(row.id)
  const rawLines = detail.items || detail.lines || []
  const validLines = rawLines.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('该申请单没有有效明细')
    return
  }
  costCanApply.value = false
  await loadCostCandidates(
    validLines.map((l) => ({ itemId: l.itemId, qty: String(l.qty) })),
  )
}

async function loadCostCandidates(lines: { itemId: string; qty: string }[]) {
  costDialogVisible.value = true
  costLoading.value = true
  costResult.value = null
  try {
    costResult.value = await queryPriceCandidates({ lines })
  } finally {
    costLoading.value = false
  }
}

function applyCandidateToForm(itemId: string, cand: SupplierPriceCandidate) {
  let matched = 0
  for (const line of form.items) {
    if (line.itemId === itemId) {
      line.suggestSupplierId = cand.supplierId
      if (cand.price !== null && cand.price !== undefined) {
        line.estPrice = String(cand.price)
      }
      line.taxRate = String(cand.taxRate ?? line.taxRate)
      recalcLine(line, false)
      matched++
    }
  }
  if (matched > 0) {
    ElMessage.success(`已将「${cand.supplierName}」应用到 ${matched} 条申请明细`)
  }
}

// ==================== 一键下推生成询价单 ====================
const pushVisible = ref(false)
const pushing = ref(false)
const pushTargetRow = ref<PurRequisition | null>(null)
const pushForm = reactive({
  title: '',
  deadlineDate: addDaysStr(7),
  supplierIds: [] as string[],
  remark: '',
})

function openPushRfq(row: PurRequisition) {
  pushTargetRow.value = row
  pushForm.title = `采购申请 ${row.billNo} 询价`
  pushForm.deadlineDate = addDaysStr(7)
  pushForm.supplierIds = []
  pushForm.remark = ''
  pushVisible.value = true
}

async function handlePushRfq() {
  if (!pushTargetRow.value) return
  pushing.value = true
  try {
    const rfq = await pushRequisitionToRfq(pushTargetRow.value.id, {
      title: pushForm.title,
      deadline: toRfc3339Date(pushForm.deadlineDate),
      supplierIds: pushForm.supplierIds,
      remark: pushForm.remark,
    })
    pushVisible.value = false
    await load()
    try {
      await ElMessageBox.confirm(
        `已生成询价单「${rfq?.billNo || ''}」，是否立即前往询价单页面？`,
        '下推成功',
        { confirmButtonText: '前往询价单', cancelButtonText: '留在当前页', type: 'success' },
      )
      router.push({ path: '/pur/rfq', query: rfq?.id ? { rfqId: rfq.id } : {} })
    } catch {
      // 用户选择留在当前页
    }
  } finally {
    pushing.value = false
  }
}

async function loadOptions() {
  const [itemRes, supRes, taxRes] = await Promise.all([
    listItems({ page: 1, pageSize: 200 }),
    listSuppliers({ page: 1, pageSize: 200 }),
    listTaxRates(),
  ])
  items.value = unwrapList(itemRes)
  suppliers.value = unwrapList(supRes)
  taxRates.value = unwrapList(taxRes)
}

onMounted(async () => {
  await loadOptions()
  await load()
})
</script>

<template>
  <div class="p-4 space-y-3">
    <el-card shadow="never">
      <el-form :inline="true" :model="query" class="flex flex-wrap items-center gap-y-2">
        <el-form-item label="申请单号">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="PR 单号"
            style="width: 160px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="审批状态">
          <el-select v-model="query.docStatus" clearable placeholder="全部" style="width: 120px">
            <el-option
              v-for="opt in DOC_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="执行状态">
          <el-select v-model="query.execStatus" clearable placeholder="全部" style="width: 120px">
            <el-option
              v-for="opt in EXEC_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="关闭标记">
          <el-select v-model="query.closed" clearable placeholder="全部" style="width: 110px">
            <el-option label="未关闭" :value="false" />
            <el-option label="已关闭" :value="true" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <el-button v-perm="'pur:requisition:add'" type="primary" @click="openCreate">
          新建采购申请
        </el-button>
        <el-text type="info" size="small">
          审核后的采购申请可查看候选供应商采购成本（未税/含税）并一键下推生成询价单
        </el-text>
      </div>

      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column prop="billNo" label="申请单号" min-width="155" fixed="left" />
        <el-table-column label="申请日期" width="110" align="center">
          <template #default="{ row }">{{ formatDate(row.billDate || row.bizDate) }}</template>
        </el-table-column>
        <el-table-column label="需求日期" width="110" align="center">
          <template #default="{ row }">{{ formatDate(row.requiredDate) }}</template>
        </el-table-column>
        <el-table-column label="来源" width="95" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(SOURCE_CHANNEL_OPTIONS, row.sourceChannel || 'manual').tagType" size="small">
              {{ metaOf(SOURCE_CHANNEL_OPTIONS, row.sourceChannel || 'manual').label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="审批状态" width="90" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="执行状态" width="95" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(EXEC_STATUS_OPTIONS, row.execStatus || 'none').tagType" size="small">
              {{ metaOf(EXEC_STATUS_OPTIONS, row.execStatus || 'none').label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="关闭" width="80" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.closed" type="danger" size="small">已关闭</el-tag>
            <span v-else class="text-gray-400">正常</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="预估未税额" width="125" align="right">
          <template #default="{ row }">
            <span class="font-mono">{{ formatMoney(row.estAmount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="预估含税额" width="125" align="right">
          <template #default="{ row }">
            <span class="font-mono font-medium text-blue-600">
              {{ formatMoney(row.estAmountWithTax) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="审核时间" width="155">
          <template #default="{ row }">{{ formatDateTime(row.approvedAt || row.auditedAt) }}</template>
        </el-table-column>
        <el-table-column prop="remark" label="用途/备注" min-width="140" show-overflow-tooltip />
        <el-table-column label="操作" width="310" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openDetail(row, true)">
              查看
            </el-button>
            <el-button link type="primary" size="small" @click="openCostPreviewFromRow(row)">
              成本分析
            </el-button>
            <el-button
              v-if="(row.docStatus === 'draft' || row.docStatus === 'rejected') && !row.closed"
              v-perm="'pur:requisition:edit'"
              link
              type="primary"
              size="small"
              @click="openDetail(row, false)"
            >
              编辑
            </el-button>
            <el-button
              v-if="(row.docStatus === 'draft' || row.docStatus === 'rejected') && !row.closed"
              v-perm="'pur:requisition:audit'"
              link
              type="success"
              size="small"
              @click="handleAudit(row)"
            >
              审核
            </el-button>
            <el-button
              v-if="row.docStatus === 'approved' && !row.closed"
              v-perm="'pur:requisition:push'"
              link
              type="success"
              size="small"
              @click="openPushRfq(row)"
            >
              下推询价
            </el-button>
            <el-button
              v-if="row.docStatus === 'approved' && !row.closed && (row.execStatus || 'none') === 'none'"
              v-perm="'pur:requisition:unaudit'"
              link
              type="warning"
              size="small"
              @click="handleUnaudit(row)"
            >
              反审核
            </el-button>
            <el-button
              v-if="!row.closed && row.docStatus === 'approved'"
              v-perm="'pur:requisition:close'"
              link
              type="warning"
              size="small"
              @click="handleClose(row)"
            >
              关闭
            </el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              v-perm="'pur:requisition:remove'"
              link
              type="danger"
              size="small"
              @click="handleDelete(row)"
            >
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="mt-3 flex justify-end">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[20, 50, 100]"
          layout="total, sizes, prev, pager, next"
          @change="load"
        />
      </div>
    </el-card>

    <!-- 新建/编辑/详情抽屉 -->
    <el-drawer
      v-model="drawerVisible"
      :title="
        readonlyMode
          ? `采购申请详情 - ${form.billNo}`
          : isEdit
            ? `编辑采购申请 - ${form.billNo}`
            : '新建采购申请'
      "
      size="84%"
      destroy-on-close
    >
      <el-form :model="form" label-width="95px" :disabled="readonlyMode">
        <el-row :gutter="16">
          <el-col :span="6">
            <el-form-item label="申请日期" required>
              <el-date-picker
                v-model="form.bizDate"
                type="date"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
          <el-col :span="6">
            <el-form-item label="需求日期">
              <el-date-picker
                v-model="form.requiredDate"
                type="date"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="用途/备注">
              <el-input v-model="form.remark" placeholder="采购用途、项目号或紧急程度说明" />
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>

      <div class="mb-2 mt-1 flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-3">
          <span class="font-medium text-sm">请购明细</span>
          <el-button type="success" plain size="small" @click="openCostPreviewFromDrawer">
            查看候选供应商采购成本（未税/含税）
          </el-button>
        </div>
        <div class="flex items-center gap-4">
          <div v-if="canViewPurPrice" class="text-xs text-gray-600 flex items-center gap-3">
            <span>
              预估未税总额：<b class="font-mono text-gray-900">{{ formatMoney(docTotals.amount) }}</b>
            </span>
            <span>
              税额：<b class="font-mono text-gray-900">{{ formatMoney(docTotals.taxAmount) }}</b>
            </span>
            <span>
              预估含税总额：<b class="font-mono text-blue-600 text-sm">{{ formatMoney(docTotals.amountWithTax) }}</b>
            </span>
          </div>
          <el-button v-if="!readonlyMode" type="primary" plain size="small" @click="addLine">
            + 新增明细行
          </el-button>
        </div>
      </div>

      <el-table :data="form.items" border size="small">
        <el-table-column type="index" label="#" width="45" align="center" />
        <el-table-column label="物料" min-width="220">
          <template #default="{ row }">
            <el-select
              v-if="!readonlyMode"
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
        <el-table-column label="单位" width="65" align="center">
          <template #default="{ row }">
            {{ row.unitName || itemMap.get(row.itemId)?.baseUnitName || '-' }}
          </template>
        </el-table-column>
        <el-table-column label="需求数量" width="110" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.qty"
              size="small"
              @change="recalcLine(row, false)"
            />
            <span v-else>{{ formatQty(row.qty) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="需求日期" width="140">
          <template #default="{ row }">
            <el-date-picker
              v-if="!readonlyMode"
              v-model="row.requiredDate"
              type="date"
              value-format="YYYY-MM-DD"
              size="small"
              style="width: 122px"
            />
            <span v-else>{{ formatDate(row.requiredDate) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="意向供应商" min-width="170">
          <template #default="{ row }">
            <el-select
              v-if="!readonlyMode"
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
        <el-table-column v-if="canViewPurPrice" label="预估未税价" width="110" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.estPrice"
              size="small"
              @change="recalcLine(row, false)"
            />
            <span v-else class="font-mono">{{ formatPrice(row.estPrice) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="税率%" width="82" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.taxRate"
              size="small"
              @change="recalcLine(row, false)"
            />
            <span v-else>{{ row.taxRate }}%</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="预估含税价" width="110" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.estPriceWithTax"
              size="small"
              @change="recalcLine(row, true)"
            />
            <span v-else class="font-mono">{{ formatPrice(row.estPriceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="预估含税额" width="115" align="right">
          <template #default="{ row }">
            <span class="font-mono font-medium text-blue-600">
              {{ formatMoney(row.estAmountWithTax) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="备注" min-width="110">
          <template #default="{ row }">
            <el-input v-if="!readonlyMode" v-model="row.remark" size="small" />
            <span v-else>{{ row.remark || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!readonlyMode" label="操作" width="65" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button
              link
              type="danger"
              size="small"
              :disabled="form.items.length <= 1"
              @click="removeLine($index)"
            >
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer>
        <div class="flex justify-end gap-2">
          <el-button @click="drawerVisible = false">取消</el-button>
          <el-button v-if="!readonlyMode" type="primary" :loading="saving" @click="handleSave">
            保存
          </el-button>
        </div>
      </template>
    </el-drawer>

    <!-- 候选供应商采购成本分析弹窗（未税/含税三套方案） -->
    <el-dialog
      v-model="costDialogVisible"
      title="候选供应商采购成本分析（未税 / 含税三套方案）"
      width="86%"
      top="5vh"
      destroy-on-close
    >
      <div v-loading="costLoading" class="space-y-4 min-h-[220px]">
        <template v-if="costResult">
          <!-- 三套成本汇总方案 -->
          <el-row :gutter="14">
            <el-col :span="8">
              <div class="rounded-lg border border-green-200 bg-green-50/70 p-3">
                <div class="flex items-center justify-between mb-1">
                  <span class="font-semibold text-green-800">最低价方案</span>
                  <el-tag type="success" size="small">
                    覆盖 {{ costResult.lowestPlan?.coveredLines ?? 0 }} / {{ costResult.items?.length ?? 0 }} 行
                  </el-tag>
                </div>
                <div v-if="canViewPurPrice" class="space-y-1 text-xs text-gray-700 mt-2">
                  <div class="flex justify-between">
                    <span>未税总额：</span>
                    <span class="font-mono font-semibold text-sm text-gray-900">
                      {{ formatMoney(costResult.lowestPlan?.amount) }}
                    </span>
                  </div>
                  <div class="flex justify-between">
                    <span>税额：</span>
                    <span class="font-mono">{{ formatMoney(costResult.lowestPlan?.taxAmount) }}</span>
                  </div>
                  <div class="flex justify-between border-t border-green-200 pt-1">
                    <span>含税总额：</span>
                    <span class="font-mono font-bold text-base text-green-700">
                      {{ formatMoney(costResult.lowestPlan?.amountWithTax) }}
                    </span>
                  </div>
                </div>
                <div v-else class="text-xs text-gray-400 mt-2">无采购价格查看权限（***）</div>
              </div>
            </el-col>
            <el-col :span="8">
              <div class="rounded-lg border border-blue-200 bg-blue-50/70 p-3">
                <div class="flex items-center justify-between mb-1">
                  <span class="font-semibold text-blue-800">推荐供应商方案（综合评分最高）</span>
                  <el-tag type="primary" size="small">
                    覆盖 {{ costResult.recommendedPlan?.coveredLines ?? 0 }} / {{ costResult.items?.length ?? 0 }} 行
                  </el-tag>
                </div>
                <div v-if="canViewPurPrice" class="space-y-1 text-xs text-gray-700 mt-2">
                  <div class="flex justify-between">
                    <span>未税总额：</span>
                    <span class="font-mono font-semibold text-sm text-gray-900">
                      {{ formatMoney(costResult.recommendedPlan?.amount) }}
                    </span>
                  </div>
                  <div class="flex justify-between">
                    <span>税额：</span>
                    <span class="font-mono">{{ formatMoney(costResult.recommendedPlan?.taxAmount) }}</span>
                  </div>
                  <div class="flex justify-between border-t border-blue-200 pt-1">
                    <span>含税总额：</span>
                    <span class="font-mono font-bold text-base text-blue-700">
                      {{ formatMoney(costResult.recommendedPlan?.amountWithTax) }}
                    </span>
                  </div>
                </div>
                <div v-else class="text-xs text-gray-400 mt-2">无采购价格查看权限（***）</div>
              </div>
            </el-col>
            <el-col :span="8">
              <div class="rounded-lg border border-amber-200 bg-amber-50/70 p-3">
                <div class="flex items-center justify-between mb-1">
                  <span class="font-semibold text-amber-800">历史/参考均价方案</span>
                  <el-tag type="warning" size="small">
                    覆盖 {{ costResult.referenceAvgPlan?.coveredLines ?? 0 }} / {{ costResult.items?.length ?? 0 }} 行
                  </el-tag>
                </div>
                <div v-if="canViewPurPrice" class="space-y-1 text-xs text-gray-700 mt-2">
                  <div class="flex justify-between">
                    <span>未税总额：</span>
                    <span class="font-mono font-semibold text-sm text-gray-900">
                      {{ formatMoney(costResult.referenceAvgPlan?.amount) }}
                    </span>
                  </div>
                  <div class="flex justify-between">
                    <span>税额：</span>
                    <span class="font-mono">{{ formatMoney(costResult.referenceAvgPlan?.taxAmount) }}</span>
                  </div>
                  <div class="flex justify-between border-t border-amber-200 pt-1">
                    <span>含税总额：</span>
                    <span class="font-mono font-bold text-base text-amber-700">
                      {{ formatMoney(costResult.referenceAvgPlan?.amountWithTax) }}
                    </span>
                  </div>
                </div>
                <div v-else class="text-xs text-gray-400 mt-2">无采购价格查看权限（***）</div>
              </div>
            </el-col>
          </el-row>

          <!-- 逐物料候选供应商明细 -->
          <div
            v-for="item in costResult.items"
            :key="item.itemId"
            class="rounded border border-gray-200 overflow-hidden"
          >
            <div class="bg-gray-50 px-3 py-2 flex flex-wrap items-center justify-between gap-2 border-b border-gray-200">
              <div class="text-sm font-medium">
                {{ item.itemCode }} {{ item.itemName }}
                <span v-if="item.spec" class="text-gray-500 font-normal">({{ item.spec }})</span>
              </div>
              <div class="text-xs text-gray-600 flex items-center gap-4">
                <span>需求量：<b>{{ formatQty(item.qty) }} {{ item.unitName }}</b></span>
                <span v-if="canViewPurPrice">
                  参考采购价：<b class="font-mono">{{ formatPrice(item.refPurPrice) }}</b>
                </span>
              </div>
            </div>

            <el-table
              v-if="item.candidates && item.candidates.length"
              :data="item.candidates"
              size="small"
              stripe
            >
              <el-table-column label="候选供应商" min-width="200">
                <template #default="{ row }">
                  <div class="flex items-center gap-1 flex-wrap">
                    <span class="font-medium">{{ row.supplierCode }} {{ row.supplierName }}</span>
                    <el-tag :type="gradeTagType(row.grade)" size="small">{{ row.grade || '-' }}级</el-tag>
                    <el-tag v-if="row.isLowest" type="success" effect="dark" size="small">最低价</el-tag>
                    <el-tag v-if="row.isRecommended" type="warning" effect="dark" size="small">推荐</el-tag>
                  </div>
                </template>
              </el-table-column>
              <el-table-column label="价格来源" width="135">
                <template #default="{ row }">
                  <el-tag :type="metaOf(PRICE_SOURCE_OPTIONS, row.priceSource).tagType" size="small">
                    {{ metaOf(PRICE_SOURCE_OPTIONS, row.priceSource).label }}
                  </el-tag>
                  <div v-if="row.sourceBillNo" class="text-[11px] text-gray-400">
                    {{ row.sourceBillNo }}
                  </div>
                </template>
              </el-table-column>
              <el-table-column v-if="canViewPurPrice" label="未税单价" width="110" align="right">
                <template #default="{ row }">
                  <span class="font-mono">{{ formatPrice(row.price) }}</span>
                </template>
              </el-table-column>
              <el-table-column label="税率" width="70" align="right">
                <template #default="{ row }">{{ row.taxRate }}%</template>
              </el-table-column>
              <el-table-column v-if="canViewPurPrice" label="含税单价" width="110" align="right">
                <template #default="{ row }">
                  <span class="font-mono font-medium text-blue-600">
                    {{ formatPrice(row.priceWithTax) }}
                  </span>
                </template>
              </el-table-column>
              <el-table-column v-if="canViewPurPrice" label="未税小计" width="115" align="right">
                <template #default="{ row }">
                  <span class="font-mono">{{ formatMoney(row.amount) }}</span>
                </template>
              </el-table-column>
              <el-table-column v-if="canViewPurPrice" label="含税小计" width="115" align="right">
                <template #default="{ row }">
                  <span class="font-mono font-semibold text-blue-700">
                    {{ formatMoney(row.amountWithTax) }}
                  </span>
                </template>
              </el-table-column>
              <el-table-column label="交期" width="75" align="center">
                <template #default="{ row }">{{ row.leadTimeDays }} 天</template>
              </el-table-column>
              <el-table-column label="综合评分" width="85" align="center">
                <template #default="{ row }">
                  <span class="font-mono font-semibold">{{ row.compositeScore }}</span>
                </template>
              </el-table-column>
              <el-table-column label="报价日期" width="105" align="center">
                <template #default="{ row }">{{ formatDate(row.quoteDate) }}</template>
              </el-table-column>
              <el-table-column v-if="costCanApply" label="操作" width="105" align="center" fixed="right">
                <template #default="{ row }">
                  <el-button
                    link
                    type="primary"
                    size="small"
                    @click="applyCandidateToForm(item.itemId, row)"
                  >
                    选为意向
                  </el-button>
                </template>
              </el-table-column>
            </el-table>
            <div v-else class="p-4 text-center text-xs text-gray-400">
              暂无有效候选供应商报价，建议下推询价单向多家供应商询价
            </div>
          </div>
        </template>
      </div>
      <template #footer>
        <el-button @click="costDialogVisible = false">关闭</el-button>
      </template>
    </el-dialog>

    <!-- 一键下推询价单弹窗 -->
    <el-dialog v-model="pushVisible" title="下推生成询价单（RFQ）" width="560px" destroy-on-close>
      <el-form :model="pushForm" label-width="105px">
        <el-form-item label="来源申请单">
          <el-input :model-value="pushTargetRow?.billNo" disabled />
        </el-form-item>
        <el-form-item label="询价标题" required>
          <el-input v-model="pushForm.title" placeholder="请输入询价单标题" />
        </el-form-item>
        <el-form-item label="报价截止日">
          <el-date-picker
            v-model="pushForm.deadlineDate"
            type="date"
            value-format="YYYY-MM-DD"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="候选供应商">
          <el-select
            v-model="pushForm.supplierIds"
            multiple
            filterable
            placeholder="建议至少选择 3 家候选供应商进行货比三家"
            style="width: 100%"
          >
            <el-option
              v-for="s in suppliers"
              :key="s.id"
              :label="`${s.supplierCode} ${s.supplierName} (${s.grade || '-'}级)`"
              :value="s.id"
            />
          </el-select>
          <el-alert
            v-if="pushForm.supplierIds.length > 0 && pushForm.supplierIds.length < 3"
            type="warning"
            :closable="false"
            show-icon
            title="当前已选少于 3 家供应商，货比三家建议至少邀请 3 家候选供应商。"
            class="mt-2"
          />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="pushForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pushVisible = false">取消</el-button>
        <el-button type="primary" :loading="pushing" @click="handlePushRfq">确认生成询价单</el-button>
      </template>
    </el-dialog>
  </div>
</template>
