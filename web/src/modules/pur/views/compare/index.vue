<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { calcDocPricing, toRfc3339Date, useFieldPerm } from '@/erp-kit'
import { unwrapList } from '@/modules/mdm/api'
import {
  auditCompare,
  createCompare,
  deleteCompare,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatDateTime,
  formatMoney,
  formatPrice,
  formatQty,
  getCompare,
  getCompareMatrix,
  gradeTagType,
  listCompares,
  listRfqs,
  metaOf,
  todayStr,
  toNumber,
  pushCompareToOrders,
  unauditCompare,
  updateCompare,
  type CompareMatrixCell,
  type CompareMatrixResp,
  type CompareMatrixRow,
  type PurCompare,
  type PurRfq,
} from '../../api'

const route = useRoute()
const { canViewPurPrice } = useFieldPerm()

const rfqs = ref<PurRfq[]>([])
const rfqMap = computed(() => {
  const m = new Map<string, PurRfq>()
  for (const r of rfqs.value) m.set(r.id, r)
  return m
})

const initialRfqId = typeof route.query.rfqId === 'string' ? route.query.rfqId : ''

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  PurCompare,
  { rfqId: string; billNo: string; docStatus: string }
>(listCompares, {
  rfqId: initialRfqId,
  billNo: '',
  docStatus: '',
})

// ==================== 抽屉与比价矩阵状态 ====================
const drawerVisible = ref(false)
const matrixLoading = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const readonlyMode = ref(false)

const matrix = ref<CompareMatrixResp | null>(null)
// key = `${rfqItemId}__${supplierId}` -> awardQty string
const awardQtyMap = reactive<Record<string, string>>({})

const form = reactive({
  id: '',
  billNo: '',
  rfqId: '',
  billDate: todayStr(),
  syncToPriceList: false,
  overrideReason: '',
  remark: '',
})

function cellKey(rfqItemId: string, supplierId: string): string {
  return `${rfqItemId}__${supplierId}`
}

function isCellQuoted(cell?: CompareMatrixCell | null): boolean {
  return Boolean(cell && (cell.quoted ?? cell.present))
}

function getRowCell(row: CompareMatrixRow, supplierId: string): CompareMatrixCell | null {
  if (!row.cells) return null
  if (Array.isArray(row.cells)) {
    return row.cells.find((c) => c.supplierId === supplierId) || null
  }
  return row.cells[supplierId] || null
}

function rowRequiredQty(row: CompareMatrixRow): number {
  return toNumber(row.requiredQty ?? (row as any).demandQty ?? (row as any).qty)
}

function rowAwardedQty(row: CompareMatrixRow): number {
  if (!matrix.value) return 0
  let sum = 0
  for (const sup of matrix.value.suppliers) {
    sum += toNumber(awardQtyMap[cellKey(row.rfqItemId, sup.supplierId)])
  }
  return Number(sum.toFixed(6))
}

function isRowOverAwarded(row: CompareMatrixRow): boolean {
  return rowAwardedQty(row) > rowRequiredQty(row) + 1e-6
}

function clearAwards() {
  for (const k of Object.keys(awardQtyMap)) {
    delete awardQtyMap[k]
  }
}

function setFullAward(row: CompareMatrixRow, supplierId: string) {
  if (readonlyMode.value || !matrix.value) return
  const reqQty = rowRequiredQty(row)
  for (const sup of matrix.value.suppliers) {
    const k = cellKey(row.rfqItemId, sup.supplierId)
    if (sup.supplierId === supplierId) {
      awardQtyMap[k] = String(reqQty)
    } else {
      awardQtyMap[k] = ''
    }
  }
}

function setRemainingAward(row: CompareMatrixRow, supplierId: string) {
  if (readonlyMode.value) return
  const k = cellKey(row.rfqItemId, supplierId)
  const cur = toNumber(awardQtyMap[k])
  const others = rowAwardedQty(row) - cur
  const remain = Math.max(0, Number((rowRequiredQty(row) - others).toFixed(6)))
  awardQtyMap[k] = remain > 0 ? String(remain) : ''
}

function applyAllByLowest() {
  if (readonlyMode.value || !matrix.value) return
  clearAwards()
  for (const row of matrix.value.rows) {
    let bestSupId = ''
    for (const sup of matrix.value.suppliers) {
      const cell = getRowCell(row, sup.supplierId)
      if (isCellQuoted(cell) && cell?.isLowestPrice) {
        bestSupId = sup.supplierId
        break
      }
    }
    if (bestSupId) {
      awardQtyMap[cellKey(row.rfqItemId, bestSupId)] = String(rowRequiredQty(row))
    }
  }
}

function applyAllByRecommended() {
  if (readonlyMode.value || !matrix.value) return
  clearAwards()
  for (const row of matrix.value.rows) {
    let bestSupId = ''
    for (const sup of matrix.value.suppliers) {
      const cell = getRowCell(row, sup.supplierId)
      if (isCellQuoted(cell) && cell?.isRecommended) {
        bestSupId = sup.supplierId
        break
      }
    }
    if (!bestSupId) {
      for (const sup of matrix.value.suppliers) {
        const cell = getRowCell(row, sup.supplierId)
        if (isCellQuoted(cell) && cell?.isLowestPrice) {
          bestSupId = sup.supplierId
          break
        }
      }
    }
    if (bestSupId) {
      awardQtyMap[cellKey(row.rfqItemId, bestSupId)] = String(rowRequiredQty(row))
    }
  }
}

interface ComputedAwardItem {
  row: CompareMatrixRow
  supplierId: string
  cell: CompareMatrixCell
  awardQty: string
  isLowest: boolean
}

const selectedAwardItems = computed<ComputedAwardItem[]>(() => {
  if (!matrix.value) return []
  const result: ComputedAwardItem[] = []
  for (const row of matrix.value.rows) {
    for (const sup of matrix.value.suppliers) {
      const cell = getRowCell(row, sup.supplierId)
      if (!cell || !isCellQuoted(cell)) continue
      const qty = toNumber(awardQtyMap[cellKey(row.rfqItemId, sup.supplierId)])
      if (qty > 0) {
        result.push({
          row,
          supplierId: sup.supplierId,
          cell,
          awardQty: String(qty),
          isLowest: Boolean(cell.isLowestPrice),
        })
      }
    }
  }
  return result
})

const awardTotals = computed(() => {
  const res = calcDocPricing({
    taxIncluded: false,
    lines: selectedAwardItems.value.map((a) => ({
      qty: a.awardQty,
      price: a.cell.price ?? '0',
      taxRate: a.cell.taxRate ?? '0',
    })),
  })
  return res
})

const hasNonLowestAward = computed(() =>
  selectedAwardItems.value.some((a) => !a.isLowest),
)

const awardedRowCount = computed(() => {
  if (!matrix.value) return 0
  return matrix.value.rows.filter((r) => rowAwardedQty(r) > 0).length
})

const awardedSupplierCount = computed(() => {
  const s = new Set<string>()
  for (const a of selectedAwardItems.value) s.add(a.supplierId)
  return s.size
})

const hasOverAwardedRow = computed(() => {
  if (!matrix.value) return false
  return matrix.value.rows.some((r) => isRowOverAwarded(r))
})

async function loadMatrixForRfq(rfqId: string, preserveAwards = false) {
  if (!preserveAwards) clearAwards()
  matrix.value = null
  if (!rfqId) return
  matrixLoading.value = true
  try {
    matrix.value = await getCompareMatrix(rfqId)
  } finally {
    matrixLoading.value = false
  }
}

async function openCreate(presetRfqId = '') {
  isEdit.value = false
  readonlyMode.value = false
  clearAwards()
  matrix.value = null
  Object.assign(form, {
    id: '',
    billNo: '',
    rfqId: presetRfqId || query.rfqId || '',
    billDate: todayStr(),
    syncToPriceList: false,
    overrideReason: '',
    remark: '',
  })
  drawerVisible.value = true
  if (form.rfqId) {
    await loadMatrixForRfq(form.rfqId)
  }
}

async function openDetail(row: PurCompare, readonly: boolean) {
  isEdit.value = true
  readonlyMode.value = readonly
  clearAwards()
  matrix.value = null
  drawerVisible.value = true

  const detail = await getCompare(row.id)
  Object.assign(form, {
    id: detail.id,
    billNo: detail.billNo,
    rfqId: detail.rfqId,
    billDate:
      formatDate(detail.billDate || detail.bizDate) === '-'
        ? todayStr()
        : formatDate(detail.billDate || detail.bizDate),
    syncToPriceList: Boolean(detail.syncToPriceList ?? detail.syncPriceList),
    overrideReason: detail.overrideReason || detail.nonLowestReason || '',
    remark: detail.remark || '',
  })

  if (detail.rfqId) {
    await loadMatrixForRfq(detail.rfqId, true)
  }

  const rawItems = detail.items || detail.lines || []
  for (const it of rawItems) {
    const supId = it.awardSupplierId || it.supplierId
    const rfqItemId = it.rfqItemId || ''
    if (rfqItemId && supId) {
      awardQtyMap[cellKey(rfqItemId, supId)] = String(it.awardQty ?? '0')
    }
  }
}

async function handleSave() {
  if (!form.rfqId) {
    ElMessage.warning('请选择要定标的询价单')
    return
  }
  if (!selectedAwardItems.value.length) {
    ElMessage.warning('请至少为一条物料分配中标供应商及中标数量')
    return
  }
  if (hasOverAwardedRow.value) {
    ElMessage.error('存在物料的合计中标数量超过需求量，请调整后再保存')
    return
  }
  if (hasNonLowestAward.value && !form.overrideReason.trim()) {
    ElMessage.warning('存在非最低价中标，请填写「非最低价定标说明」')
    return
  }

  saving.value = true
  try {
    const payload = {
      rfqId: form.rfqId,
      billDate: toRfc3339Date(form.billDate) || toRfc3339Date(todayStr())!,
      syncToPriceList: form.syncToPriceList,
      hasNonLowest: hasNonLowestAward.value,
      overrideReason: hasNonLowestAward.value ? form.overrideReason.trim() : '',
      remark: form.remark,
      items: selectedAwardItems.value.map((a, idx) => ({
        lineNo: idx + 1,
        rfqItemId: a.row.rfqItemId,
        itemId: a.row.itemId,
        unitId: a.row.unitId || undefined,
        demandQty: String(rowRequiredQty(a.row)),
        awardSupplierId: a.supplierId,
        supplierId: a.supplierId,
        quoteId: a.cell.quoteId,
        quoteItemId: a.cell.quoteItemId,
        awardQty: a.awardQty,
        price: String(a.cell.price ?? '0'),
        taxRate: String(a.cell.taxRate ?? '0'),
        priceWithTax: String(a.cell.priceWithTax ?? '0'),
        leadTimeDays: Number(a.cell.leadTimeDays ?? 0),
        isLowest: a.isLowest,
        nonLowestReason: !a.isLowest ? form.overrideReason.trim() : '',
        remark: a.cell.remark || '',
      })),
    }
    if (isEdit.value) {
      await updateCompare(form.id, payload)
      ElMessage.success('比价定标单已更新')
    } else {
      await createCompare(payload)
      ElMessage.success('比价定标单已创建')
    }
    drawerVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: PurCompare) {
  const syncTip =
    row.syncToPriceList || row.syncPriceList
      ? '，并将自动把中标价同步更新至采购价目表'
      : ''
  await ElMessageBox.confirm(`确认审核比价定标单「${row.billNo}」${syncTip}？`, '审核确认', {
    type: 'warning',
  })
  await auditCompare(row.id)
  ElMessage.success('审核成功')
  await load()
}

async function handleUnaudit(row: PurCompare) {
  await ElMessageBox.confirm(`确认反审核比价定标单「${row.billNo}」？`, '反审核确认', {
    type: 'warning',
  })
  await unauditCompare(row.id)
  ElMessage.success('反审核成功')
  await load()
}

async function handlePushPO(row: PurCompare) {
  await ElMessageBox.confirm(
    `确认将已审核比价定标单「${row.billNo}」按中标供应商拆分生成采购订单草稿？`,
    '拆单生成采购订单',
  )
  const orders = await pushCompareToOrders(row.id)
  const nos = (orders || []).map((o) => o.billNo).join('、')
  ElMessage.success(`已按供应商生成 ${orders?.length || 0} 张采购订单草稿${nos ? `：${nos}` : ''}`)
  await load()
}

async function handleDelete(row: PurCompare) {
  await ElMessageBox.confirm(`确认删除草稿比价定标单「${row.billNo}」？`, '删除确认', {
    type: 'warning',
  })
  await deleteCompare(row.id)
  ElMessage.success('已删除')
  await load()
}

async function loadOptions() {
  const rfqRes = await listRfqs({ page: 1, pageSize: 200 })
  rfqs.value = unwrapList(rfqRes)
}

onMounted(async () => {
  await loadOptions()
  await load()
  if (initialRfqId) {
    await openCreate(initialRfqId)
  }
})

watch(
  () => route.query.rfqId,
  async (val) => {
    if (route.path !== '/pur/compare') return
    const nextRfqId = typeof val === 'string' ? val : ''
    if (nextRfqId && nextRfqId !== query.rfqId) {
      query.rfqId = nextRfqId
      await search()
      await openCreate(nextRfqId)
    }
  },
)
</script>

<template>
  <div class="p-4 space-y-3">
    <!-- 筛选区 -->
    <el-card shadow="never">
      <el-form :inline="true" :model="query" class="flex flex-wrap items-center gap-y-2">
        <el-form-item label="定标单号">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="CMP 单号"
            style="width: 160px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="关联询价单">
          <el-select
            v-model="query.rfqId"
            clearable
            filterable
            placeholder="全部询价单"
            style="width: 220px"
          >
            <el-option
              v-for="r in rfqs"
              :key="r.id"
              :label="`${r.billNo} ${r.title}`"
              :value="r.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.docStatus" clearable placeholder="全部" style="width: 120px">
            <el-option
              v-for="opt in DOC_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <!-- 上半部：比价定标单列表 -->
    <el-card shadow="never">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <el-button v-perm="'pur:compare:add'" type="primary" @click="openCreate()">
          新建货比三家定标单
        </el-button>
        <el-text type="info" size="small">
          横向对比多家供应商未税/含税单价、交期与信誉等级，支持同料拆单中标与中标价自动回写价目表
        </el-text>
      </div>

      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column prop="billNo" label="定标单号" min-width="155" fixed="left" />
        <el-table-column label="关联询价单" min-width="190" show-overflow-tooltip>
          <template #default="{ row }">
            <span>{{ row.rfqBillNo || rfqMap.get(row.rfqId)?.billNo || '-' }}</span>
            <span v-if="row.rfqTitle || rfqMap.get(row.rfqId)?.title" class="text-gray-400 ml-1">
              {{ row.rfqTitle || rfqMap.get(row.rfqId)?.title }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="定标日期" width="105" align="center">
          <template #default="{ row }">{{ formatDate(row.billDate || row.bizDate) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="定标未税总额" width="125" align="right">
          <template #default="{ row }">
            <span class="font-mono">{{ formatMoney(row.totalAmount ?? row.amount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="税额" width="105" align="right">
          <template #default="{ row }">
            <span class="font-mono">{{ formatMoney(row.totalTaxAmount ?? row.taxAmount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="定标含税总额" width="130" align="right">
          <template #default="{ row }">
            <span class="font-mono font-semibold text-blue-600">
              {{ formatMoney(row.totalAmountWithTax ?? row.amountWithTax) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="合规标记" width="125" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.hasNonLowest" type="warning" size="small">含非最低价中标</el-tag>
            <el-tag v-else type="success" size="small">全最低价中标</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="同步价目表" width="95" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.syncToPriceList || row.syncPriceList" type="primary" size="small">
              同步更新
            </el-tag>
            <span v-else class="text-gray-400">否</span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="90" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="下推订单" width="165" align="center" show-overflow-tooltip>
          <template #default="{ row }">
            <el-tag v-if="row.pushedOrderCount" type="success" size="small">
              已下推 {{ row.pushedOrderCount }} 单
            </el-tag>
            <span v-else class="text-gray-400">未下推</span>
            <div v-if="row.pushedOrderBillNos?.length" class="mt-1 text-xs text-gray-400">
              {{ row.pushedOrderBillNos.join('、') }}
            </div>
          </template>
        </el-table-column>
        <el-table-column label="审核时间" width="155">
          <template #default="{ row }">{{ formatDateTime(row.approvedAt || row.auditedAt) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="220" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openDetail(row, true)">
              查看矩阵
            </el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              v-perm="'pur:compare:edit'"
              link
              type="primary"
              size="small"
              @click="openDetail(row, false)"
            >
              编辑
            </el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              v-perm="'pur:compare:audit'"
              link
              type="success"
              size="small"
              @click="handleAudit(row)"
            >
              审核
            </el-button>
            <el-button
              v-if="row.docStatus === 'approved'"
              v-perm="'pur:compare:push'"
              link
              type="primary"
              size="small"
              :disabled="!!row.pushedOrderCount"
              @click="handlePushPO(row)"
            >
              {{ row.pushedOrderCount ? '已下推' : '生成订单' }}
            </el-button>
            <el-button
              v-if="row.docStatus === 'approved'"
              v-perm="'pur:compare:unaudit'"
              link
              type="warning"
              size="small"
              @click="handleUnaudit(row)"
            >
              反审核
            </el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              v-perm="'pur:compare:remove'"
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

    <!-- 新建/编辑/查看 货比三家比价定标矩阵抽屉 -->
    <el-drawer
      v-model="drawerVisible"
      :title="
        readonlyMode
          ? `货比三家比价定标详情 - ${form.billNo}`
          : isEdit
            ? `编辑货比三家比价定标 - ${form.billNo}`
            : '新建货比三家比价定标'
      "
      size="94%"
      destroy-on-close
    >
      <div class="space-y-4">
        <!-- 基本信息 -->
        <el-form :model="form" label-width="95px" :disabled="readonlyMode">
          <el-row :gutter="16">
            <el-col :span="9">
              <el-form-item label="关联询价单" required>
                <el-select
                  v-model="form.rfqId"
                  filterable
                  :disabled="isEdit || readonlyMode"
                  placeholder="请选择询价单，立即拉取横向比价矩阵"
                  style="width: 100%"
                  @change="(val: string) => loadMatrixForRfq(val)"
                >
                  <el-option
                    v-for="r in rfqs"
                    :key="r.id"
                    :label="`${r.billNo} ${r.title} (已收 ${r.quotedCount ?? 0} 份报价${(r.quotedCount ?? 0) > (r.confirmedQuoteCount ?? r.quotedCount ?? 0) ? `，已确认 ${r.confirmedQuoteCount ?? 0} 份` : ''})`"
                    :value="r.id"
                  />
                </el-select>
              </el-form-item>
            </el-col>
            <el-col :span="5">
              <el-form-item label="定标日期" required>
                <el-date-picker
                  v-model="form.billDate"
                  type="date"
                  value-format="YYYY-MM-DD"
                  style="width: 100%"
                />
              </el-form-item>
            </el-col>
            <el-col :span="10">
              <el-form-item label="备注">
                <el-input v-model="form.remark" placeholder="本次定标综合评审意见或交货约定" />
              </el-form-item>
            </el-col>
          </el-row>
        </el-form>

        <!-- 顶部汇总卡 -->
        <div class="rounded-lg border border-blue-200 bg-gradient-to-r from-blue-50/80 to-indigo-50/60 p-4">
          <div class="flex flex-wrap items-center justify-between gap-4">
            <div class="flex flex-wrap items-center gap-6">
              <div>
                <div class="text-xs text-gray-500">本次定标未税总额</div>
                <div class="font-mono text-lg font-bold text-gray-900">
                  {{ canViewPurPrice ? formatMoney(awardTotals.amount) : '***' }}
                </div>
              </div>
              <div>
                <div class="text-xs text-gray-500">税额</div>
                <div class="font-mono text-lg font-semibold text-gray-700">
                  {{ canViewPurPrice ? formatMoney(awardTotals.taxAmount) : '***' }}
                </div>
              </div>
              <div>
                <div class="text-xs text-gray-500">本次定标含税总额</div>
                <div class="font-mono text-xl font-bold text-blue-700">
                  {{ canViewPurPrice ? formatMoney(awardTotals.amountWithTax) : '***' }}
                </div>
              </div>
              <div class="border-l border-blue-200 pl-5 flex items-center gap-4 text-xs text-gray-600">
                <div>
                  已定标物料：
                  <b class="text-sm text-gray-900">
                    {{ awardedRowCount }} / {{ matrix?.rows?.length ?? 0 }}
                  </b>
                </div>
                <div>
                  中标供应商：
                  <b class="text-sm text-gray-900">{{ awardedSupplierCount }} 家</b>
                </div>
              </div>
            </div>

            <div class="flex flex-wrap items-center gap-3">
              <el-checkbox
                v-model="form.syncToPriceList"
                :disabled="readonlyMode"
                border
                size="small"
              >
                审核通过时将中标价同步更新至采购价目表
              </el-checkbox>
              <template v-if="!readonlyMode && matrix?.suppliers?.length">
                <el-button type="success" plain size="small" @click="applyAllByLowest">
                  按最低价一键全选
                </el-button>
                <el-button type="warning" plain size="small" @click="applyAllByRecommended">
                  按推荐中标一键全选
                </el-button>
                <el-button plain size="small" @click="clearAwards">清空分配</el-button>
              </template>
            </div>
          </div>
        </div>

        <!-- 少于 3 家报价合规提示 -->
        <el-alert
          v-if="matrix && matrix.suppliers.length > 0 && matrix.suppliers.length < (matrix.minQuotes || 3)"
          type="warning"
          show-icon
          :closable="false"
          :title="`当前仅收到 ${matrix.suppliers.length} 家有效供应商报价，少于货比三家建议门槛（${matrix.minQuotes || 3} 家）。`"
        />

        <!-- 横向比价矩阵表 -->
        <div v-loading="matrixLoading" class="min-h-[260px]">
          <el-empty
            v-if="!form.rfqId"
            description="请先在上方选择关联询价单，系统将自动加载货比三家比价定标矩阵"
          />
          <el-empty
            v-else-if="matrix && !matrix.suppliers.length"
            description="该询价单暂无已确认的供应商报价，请先前往「供应商报价」录入并确认报价"
          />
          <div
            v-else-if="matrix && matrix.rows.length"
            class="overflow-x-auto rounded-lg border border-gray-200 bg-white"
          >
            <table class="w-full border-collapse text-xs">
              <thead>
                <tr class="bg-gray-50 border-b border-gray-200">
                  <th
                    class="sticky left-0 z-20 bg-gray-100 border-r border-gray-200 p-3 text-left align-top min-w-[260px]"
                  >
                    <div class="font-semibold text-sm text-gray-800">询价物料 / 需求量</div>
                    <div class="text-[11px] text-gray-500 mt-1">
                      支持同料拆单中标，实时校验 ∑中标量 ≤ 需求量
                    </div>
                  </th>
                  <th
                    v-for="sup in matrix.suppliers"
                    :key="sup.supplierId"
                    class="border-r border-gray-200 p-3 text-left align-top min-w-[255px]"
                  >
                    <div class="flex items-center justify-between gap-1">
                      <span class="font-semibold text-sm text-gray-900 truncate" :title="sup.supplierName">
                        {{ sup.supplierName }}
                      </span>
                      <el-tag :type="gradeTagType(sup.grade)" effect="dark" size="small">
                        {{ sup.grade || '-' }}级
                      </el-tag>
                    </div>
                    <div class="text-[11px] text-gray-500 mt-1 flex flex-wrap gap-x-2 gap-y-0.5">
                      <span>{{ sup.supplierCode }}</span>
                      <span>报价单：{{ sup.quoteBillNo }}</span>
                    </div>
                    <div class="text-[11px] text-gray-500 mt-0.5 flex flex-wrap gap-x-3">
                      <span v-if="sup.paymentTermName">账期：{{ sup.paymentTermName }}</span>
                      <span v-if="sup.creditScore !== undefined">信用分：{{ sup.creditScore }}</span>
                    </div>
                  </th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="row in matrix.rows"
                  :key="row.rfqItemId"
                  class="border-b border-gray-200 hover:bg-gray-50/40"
                >
                  <!-- 固定左侧物料列 -->
                  <td
                    class="sticky left-0 z-10 bg-white border-r border-gray-200 p-3 align-top"
                  >
                    <div class="font-semibold text-gray-900 text-sm">
                      {{ row.itemCode }} {{ row.itemName }}
                    </div>
                    <div v-if="row.spec" class="text-gray-500 mt-0.5">规格：{{ row.spec }}</div>
                    <div class="mt-2 space-y-1">
                      <div class="flex items-center justify-between">
                        <span class="text-gray-500">需求数量：</span>
                        <span class="font-mono font-semibold text-gray-900">
                          {{ formatQty(rowRequiredQty(row)) }} {{ row.unitName }}
                        </span>
                      </div>
                      <div v-if="canViewPurPrice && row.refPurPrice" class="flex items-center justify-between">
                        <span class="text-gray-500">参考价：</span>
                        <span class="font-mono text-gray-700">{{ formatPrice(row.refPurPrice) }}</span>
                      </div>
                      <div
                        class="flex items-center justify-between pt-1 border-t border-dashed border-gray-200"
                      >
                        <span class="text-gray-500">已分配中标：</span>
                        <span
                          class="font-mono font-bold"
                          :class="
                            isRowOverAwarded(row)
                              ? 'text-red-600'
                              : rowAwardedQty(row) >= rowRequiredQty(row)
                                ? 'text-green-600'
                                : 'text-amber-600'
                          "
                        >
                          {{ formatQty(rowAwardedQty(row)) }} / {{ formatQty(rowRequiredQty(row)) }}
                        </span>
                      </div>
                      <div v-if="isRowOverAwarded(row)" class="text-red-600 font-medium text-[11px]">
                        ⚠ 合计中标量超出需求量，请调减！
                      </div>
                    </div>
                  </td>

                  <!-- 右侧各供应商报价单元格 -->
                  <td
                    v-for="sup in matrix.suppliers"
                    :key="`${row.rfqItemId}_${sup.supplierId}`"
                    class="border-r border-gray-200 p-2.5 align-top transition-colors"
                    :class="
                      toNumber(awardQtyMap[cellKey(row.rfqItemId, sup.supplierId)]) > 0
                        ? 'bg-emerald-50/70 ring-1 ring-inset ring-emerald-400'
                        : ''
                    "
                  >
                    <template v-if="isCellQuoted(getRowCell(row, sup.supplierId))">
                      <div class="space-y-1.5">
                        <!-- 自动高亮徽标 -->
                        <div class="flex flex-wrap items-center gap-1 min-h-[22px]">
                          <el-tag
                            v-if="getRowCell(row, sup.supplierId)?.isLowestPrice"
                            type="success"
                            effect="dark"
                            size="small"
                          >
                            最低价
                          </el-tag>
                          <el-tag
                            v-if="getRowCell(row, sup.supplierId)?.isShortestLeadTime ?? getRowCell(row, sup.supplierId)?.isShortestLead"
                            type="primary"
                            effect="dark"
                            size="small"
                          >
                            最短交期
                          </el-tag>
                          <el-tag
                            v-if="getRowCell(row, sup.supplierId)?.isRecommended"
                            type="warning"
                            effect="dark"
                            size="small"
                          >
                            推荐中标
                          </el-tag>
                        </div>

                        <!-- 价格信息（受 canViewPurPrice 控制） -->
                        <div
                          v-if="canViewPurPrice"
                          class="rounded bg-white/80 border border-gray-100 p-2 space-y-1"
                        >
                          <div class="flex justify-between">
                            <span class="text-gray-500">未税单价：</span>
                            <span class="font-mono font-semibold text-gray-900">
                              {{ formatPrice(getRowCell(row, sup.supplierId)?.price) }}
                            </span>
                          </div>
                          <div class="flex justify-between">
                            <span class="text-gray-500">含税单价 ({{ getRowCell(row, sup.supplierId)?.taxRate }}%)：</span>
                            <span class="font-mono font-semibold text-blue-700">
                              {{ formatPrice(getRowCell(row, sup.supplierId)?.priceWithTax) }}
                            </span>
                          </div>
                          <div class="flex justify-between text-[11px] text-gray-600 pt-0.5 border-t border-gray-100">
                            <span>小计(未税/含税)：</span>
                            <span class="font-mono">
                              {{ formatMoney(getRowCell(row, sup.supplierId)?.amount) }} /
                              <b class="text-blue-700">
                                {{ formatMoney(getRowCell(row, sup.supplierId)?.amountWithTax) }}
                              </b>
                            </span>
                          </div>
                        </div>
                        <div v-else class="text-gray-400 text-[11px] py-1">
                          价格已脱敏（无 pur_price 权限）
                        </div>

                        <!-- 交期与综合评分 -->
                        <div class="flex items-center justify-between text-[11px] text-gray-600 px-0.5">
                          <span>交期：<b>{{ getRowCell(row, sup.supplierId)?.leadTimeDays }} 天</b></span>
                          <span>
                            综合评分：
                            <b class="font-mono text-indigo-700">
                              {{ getRowCell(row, sup.supplierId)?.compositeScore ?? '-' }}
                            </b>
                          </span>
                        </div>

                        <!-- 中标数量录入与快捷拆单操作 -->
                        <div class="pt-1.5 border-t border-gray-200/80 flex items-center gap-1.5">
                          <span class="text-gray-600 shrink-0">中标量</span>
                          <el-input
                            v-model="awardQtyMap[cellKey(row.rfqItemId, sup.supplierId)]"
                            :disabled="readonlyMode"
                            size="small"
                            placeholder="0"
                            style="width: 82px"
                          />
                          <el-button
                            v-if="!readonlyMode"
                            type="success"
                            plain
                            size="small"
                            @click="setFullAward(row, sup.supplierId)"
                          >
                            全量中标
                          </el-button>
                          <el-button
                            v-if="!readonlyMode && rowAwardedQty(row) > 0 && rowAwardedQty(row) < rowRequiredQty(row)"
                            link
                            type="primary"
                            size="small"
                            @click="setRemainingAward(row, sup.supplierId)"
                          >
                            补余
                          </el-button>
                        </div>
                      </div>
                    </template>
                    <div v-else class="py-8 text-center text-gray-400">未报价</div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <!-- 非最低价定标说明（自动触发必填） -->
        <div
          v-if="hasNonLowestAward"
          class="rounded-lg border border-amber-300 bg-amber-50/70 p-4 space-y-2"
        >
          <div class="flex items-center gap-2 font-semibold text-amber-800 text-sm">
            <span>⚠ 检测到存在非最低价供应商中标，必须填写「非最低价定标说明」</span>
          </div>
          <el-input
            v-model="form.overrideReason"
            :disabled="readonlyMode"
            type="textarea"
            :rows="2"
            placeholder="请说明未选择最低价供应商的具体原因（例如：交期紧急、质量认证要求、最低价供应商信誉等级不足等）"
          />
        </div>
      </div>

      <template #footer>
        <div class="flex justify-end gap-2">
          <el-button @click="drawerVisible = false">关闭</el-button>
          <el-button
            v-if="!readonlyMode"
            type="primary"
            :loading="saving"
            :disabled="hasOverAwardedRow"
            @click="handleSave"
          >
            保存比价定标单
          </el-button>
        </div>
      </template>
    </el-drawer>
  </div>
</template>
