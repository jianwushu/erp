<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { calcDocPricing, toRfc3339Date, useFieldPerm } from '@/erp-kit'
import {
  listCurrencies,
  listItems,
  listSuppliers,
  listTaxRates,
  unwrapList,
  type MdmCurrency,
  type MdmItem,
  type MdmSupplier,
  type MdmTaxRate,
} from '@/modules/mdm/api'
import {
  addDaysStr,
  auditPriceList,
  createPriceList,
  deletePriceList,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatDateTime,
  formatPrice,
  formatQty,
  getPriceList,
  gradeTagType,
  listPriceLists,
  metaOf,
  todayStr,
  toNumber,
  unauditPriceList,
  updatePriceList,
  type PurPriceList,
  type PurPriceListItem,
} from '../../api'

const { canViewPurPrice } = useFieldPerm()

const suppliers = ref<MdmSupplier[]>([])
const items = ref<MdmItem[]>([])
const currencies = ref<MdmCurrency[]>([])
const taxRates = ref<MdmTaxRate[]>([])

const supplierMap = computed(() => {
  const m = new Map<string, MdmSupplier>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const defaultTaxRate = computed(() => {
  const found = taxRates.value.find((t) => t.isDefault)
  return found ? String(found.rate) : '13'
})

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  PurPriceList,
  {
    supplierId: string
    billNo: string
    docStatus: string
    effectiveDate: string
    onlyEffective: boolean
  }
>(listPriceLists, {
  supplierId: '',
  billNo: '',
  docStatus: '',
  effectiveDate: '',
  onlyEffective: false,
})

const drawerVisible = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const readonlyMode = ref(false)

interface EditablePriceLine extends PurPriceListItem {
  price: string
  priceWithTax: string
  taxRate: string
  minQty: string
}

const form = reactive({
  id: '',
  billNo: '',
  supplierId: '',
  currencyCode: 'CNY',
  taxIncluded: true,
  effectiveFrom: todayStr(),
  effectiveTo: addDaysStr(365),
  remark: '',
  items: [] as EditablePriceLine[],
})

function emptyLine(itemId = '', minQty = '1'): EditablePriceLine {
  const it = itemId ? itemMap.value.get(itemId) : undefined
  const refP = it?.refPurPrice ? String(it.refPurPrice) : '0'
  const line: EditablePriceLine = {
    itemId,
    itemCode: it?.itemCode || '',
    itemName: it?.itemName || '',
    spec: it?.spec || '',
    unitName: it?.baseUnitName || '',
    minQty,
    price: refP,
    taxRate: defaultTaxRate.value,
    priceWithTax: '0',
    leadTimeDays: it?.leadTimeDays || 7,
    remark: '',
  }
  recalcSingleLine(line, false)
  return line
}

function recalcSingleLine(line: EditablePriceLine, useTaxIncluded = form.taxIncluded) {
  const res = calcDocPricing({
    taxIncluded: useTaxIncluded,
    lines: [
      {
        qty: 1,
        price: line.price || '0',
        priceWithTax: line.priceWithTax || '0',
        taxRate: line.taxRate || '0',
      },
    ],
  })
  const calc = res.lines[0]
  if (calc) {
    line.price = calc.price
    line.priceWithTax = calc.priceWithTax
  }
}

function recalcAllLines() {
  for (const line of form.items) {
    recalcSingleLine(line, form.taxIncluded)
  }
}

function onSupplierChange(supplierId: string) {
  const sup = supplierMap.value.get(supplierId)
  if (sup?.currencyCode) {
    form.currencyCode = sup.currencyCode
  }
}

function onItemChange(line: EditablePriceLine) {
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.itemCode = it.itemCode
  line.itemName = it.itemName
  line.spec = it.spec
  line.unitName = it.baseUnitName || ''
  if (!line.leadTimeDays && it.leadTimeDays) {
    line.leadTimeDays = it.leadTimeDays
  }
  if (toNumber(line.price) === 0 && toNumber(line.priceWithTax) === 0 && it.refPurPrice) {
    line.price = String(it.refPurPrice)
    recalcSingleLine(line, false)
  }
}

function addLine() {
  form.items.push(emptyLine())
}

function duplicateTierLine(line: EditablePriceLine, idx: number) {
  const nextMin = toNumber(line.minQty) > 0 ? String(toNumber(line.minQty) * 10) : '100'
  const copy: EditablePriceLine = {
    ...line,
    id: undefined,
    minQty: nextMin,
    remark: '阶梯价',
  }
  form.items.splice(idx + 1, 0, copy)
}

function removeLine(idx: number) {
  form.items.splice(idx, 1)
}

function resetForm() {
  const baseCur = currencies.value.find((c) => c.isBase)?.currencyCode || 'CNY'
  Object.assign(form, {
    id: '',
    billNo: '',
    supplierId: '',
    currencyCode: baseCur,
    taxIncluded: true,
    effectiveFrom: todayStr(),
    effectiveTo: addDaysStr(365),
    remark: '',
    items: [emptyLine()],
  })
}

function openCreate() {
  isEdit.value = false
  readonlyMode.value = false
  resetForm()
  drawerVisible.value = true
}

async function openDetail(row: PurPriceList, readonly: boolean) {
  isEdit.value = true
  readonlyMode.value = readonly
  const detail = await getPriceList(row.id)
  const rawLines = detail.items || detail.lines || []
  Object.assign(form, {
    id: detail.id,
    billNo: detail.billNo,
    supplierId: detail.supplierId,
    currencyCode: detail.currencyCode || 'CNY',
    taxIncluded: detail.taxIncluded ?? true,
    effectiveFrom: formatDate(detail.effectiveFrom) === '-' ? todayStr() : formatDate(detail.effectiveFrom),
    effectiveTo: detail.effectiveTo ? formatDate(detail.effectiveTo) : '',
    remark: detail.remark || '',
    items: rawLines.map((l) => {
      const it = itemMap.value.get(l.itemId)
      return {
        ...l,
        itemCode: l.itemCode || it?.itemCode || '',
        itemName: l.itemName || it?.itemName || '',
        spec: l.spec || it?.spec || '',
        unitName: l.unitName || it?.baseUnitName || '',
        minQty: String(l.minQty ?? '1'),
        price: l.price !== null && l.price !== undefined ? String(l.price) : '0',
        taxRate: String(l.taxRate ?? defaultTaxRate.value),
        priceWithTax:
          l.priceWithTax !== null && l.priceWithTax !== undefined ? String(l.priceWithTax) : '0',
        leadTimeDays: Number(l.leadTimeDays ?? 0),
        remark: l.remark || '',
      }
    }),
  })
  if (!form.items.length && !readonly) form.items.push(emptyLine())
  drawerVisible.value = true
}

async function handleSave() {
  if (!form.supplierId) {
    ElMessage.warning('请选择供应商')
    return
  }
  if (!form.effectiveFrom) {
    ElMessage.warning('请选择生效开始日期')
    return
  }
  if (form.effectiveTo && form.effectiveTo < form.effectiveFrom) {
    ElMessage.warning('生效截止日期不能早于开始日期')
    return
  }
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.minQty) >= 0)
  if (!validItems.length) {
    ElMessage.warning('请至少录入一条有效的物料价目明细')
    return
  }

  // 校验同物料阶梯起订量不可重复
  const tierKeys = new Set<string>()
  for (const l of validItems) {
    const k = `${l.itemId}__${toNumber(l.minQty)}`
    if (tierKeys.has(k)) {
      ElMessage.warning('同一物料存在相同的阶梯起订量，请检查后重试')
      return
    }
    tierKeys.add(k)
  }

  saving.value = true
  try {
    const payload = {
      supplierId: form.supplierId,
      currencyCode: form.currencyCode || 'CNY',
      taxIncluded: form.taxIncluded,
      effectiveFrom: toRfc3339Date(form.effectiveFrom)!,
      effectiveTo: toRfc3339Date(form.effectiveTo),
      remark: form.remark,
      items: validItems.map((l, idx) => ({
        lineNo: idx + 1,
        itemId: l.itemId,
        unitId: l.unitId || itemMap.value.get(l.itemId)?.baseUnitId || undefined,
        minQty: String(l.minQty || '0'),
        price: String(l.price || '0'),
        taxRate: String(l.taxRate || '0'),
        priceWithTax: String(l.priceWithTax || '0'),
        leadTimeDays: Number(l.leadTimeDays || 0),
        remark: l.remark || '',
      })),
    }
    if (isEdit.value) {
      await updatePriceList(form.id, payload)
      ElMessage.success('采购价目表已更新')
    } else {
      await createPriceList(payload)
      ElMessage.success('采购价目表已创建')
    }
    drawerVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: PurPriceList) {
  await ElMessageBox.confirm(`确认审核采购价目表「${row.billNo}」？审核后将在有效期内参与自动取价。`, '审核确认', {
    type: 'warning',
  })
  await auditPriceList(row.id)
  ElMessage.success('审核成功')
  await load()
}

async function handleUnaudit(row: PurPriceList) {
  await ElMessageBox.confirm(`确认反审核采购价目表「${row.billNo}」？反审核后退回草稿状态。`, '反审核确认', {
    type: 'warning',
  })
  await unauditPriceList(row.id)
  ElMessage.success('反审核成功')
  await load()
}

async function handleDelete(row: PurPriceList) {
  await ElMessageBox.confirm(`确认删除草稿价目表「${row.billNo}」？`, '删除确认', {
    type: 'warning',
  })
  await deletePriceList(row.id)
  ElMessage.success('已删除')
  await load()
}

async function loadOptions() {
  const [supRes, itemRes, curRes, taxRes] = await Promise.all([
    listSuppliers({ page: 1, pageSize: 200 }),
    listItems({ page: 1, pageSize: 200 }),
    listCurrencies(),
    listTaxRates(),
  ])
  suppliers.value = unwrapList(supRes)
  items.value = unwrapList(itemRes)
  currencies.value = unwrapList(curRes)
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
        <el-form-item label="供应商">
          <el-select
            v-model="query.supplierId"
            clearable
            filterable
            placeholder="全部供应商"
            style="width: 200px"
          >
            <el-option
              v-for="s in suppliers"
              :key="s.id"
              :label="`${s.supplierCode} ${s.supplierName}`"
              :value="s.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="单据编号">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="PPL 单号"
            style="width: 160px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.docStatus" clearable placeholder="全部状态" style="width: 120px">
            <el-option
              v-for="opt in DOC_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="有效日期">
          <el-date-picker
            v-model="query.effectiveDate"
            type="date"
            value-format="YYYY-MM-DD"
            clearable
            placeholder="按日期筛选有效"
            style="width: 155px"
          />
        </el-form-item>
        <el-form-item>
          <el-checkbox v-model="query.onlyEffective" @change="search">仅看当前有效</el-checkbox>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          <el-button v-perm="'pur:price_list:add'" type="primary" @click="openCreate">
            新建采购价目表
          </el-button>
        </div>
        <el-text type="info" size="small">
          审核后的采购价目表将在采购申请、比价、订单中按阶梯起订量优先参与自动取价
        </el-text>
      </div>

      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column prop="billNo" label="价目表编号" min-width="155" fixed="left" />
        <el-table-column label="供应商" min-width="200" show-overflow-tooltip>
          <template #default="{ row }">
            <span>{{ row.supplierName || supplierMap.get(row.supplierId)?.supplierName || '-' }}</span>
            <el-tag
              v-if="supplierMap.get(row.supplierId)?.grade"
              :type="gradeTagType(supplierMap.get(row.supplierId)?.grade)"
              size="small"
              class="ml-1"
            >
              {{ supplierMap.get(row.supplierId)?.grade }}级
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="currencyCode" label="币种" width="80" align="center" />
        <el-table-column label="计价方式" width="95" align="center">
          <template #default="{ row }">
            <el-tag :type="row.taxIncluded ? 'warning' : 'info'" size="small">
              {{ row.taxIncluded ? '含税录入' : '未税录入' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="有效期" min-width="195">
          <template #default="{ row }">
            {{ formatDate(row.effectiveFrom) }} ~
            {{ row.effectiveTo ? formatDate(row.effectiveTo) : '长期有效' }}
          </template>
        </el-table-column>
        <el-table-column label="明细行" width="80" align="center">
          <template #default="{ row }">
            {{ row.itemCount ?? row.items?.length ?? '-' }}
          </template>
        </el-table-column>
        <el-table-column label="状态" width="95" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="审核时间" width="160">
          <template #default="{ row }">{{ formatDateTime(row.approvedAt || row.auditedAt) }}</template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="140" show-overflow-tooltip />
        <el-table-column label="操作" width="210" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openDetail(row, true)">
              查看
            </el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              v-perm="'pur:price_list:edit'"
              link
              type="primary"
              size="small"
              @click="openDetail(row, false)"
            >
              编辑
            </el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              v-perm="'pur:price_list:audit'"
              link
              type="success"
              size="small"
              @click="handleAudit(row)"
            >
              审核
            </el-button>
            <el-button
              v-if="row.docStatus === 'approved'"
              v-perm="'pur:price_list:unaudit'"
              link
              type="warning"
              size="small"
              @click="handleUnaudit(row)"
            >
              反审核
            </el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              v-perm="'pur:price_list:remove'"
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

    <el-drawer
      v-model="drawerVisible"
      :title="
        readonlyMode
          ? `采购价目表详情 - ${form.billNo}`
          : isEdit
            ? `编辑采购价目表 - ${form.billNo}`
            : '新建采购价目表'
      "
      size="78%"
      destroy-on-close
    >
      <el-form :model="form" label-width="100px" :disabled="readonlyMode">
        <el-row :gutter="16">
          <el-col :span="8">
            <el-form-item label="供应商" required>
              <el-select
                v-model="form.supplierId"
                filterable
                placeholder="选择供应商"
                style="width: 100%"
                @change="onSupplierChange"
              >
                <el-option
                  v-for="s in suppliers"
                  :key="s.id"
                  :label="`${s.supplierCode} ${s.supplierName} (${s.grade || '-'}级)`"
                  :value="s.id"
                />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="6">
            <el-form-item label="币种">
              <el-select v-model="form.currencyCode" style="width: 100%">
                <el-option
                  v-for="c in currencies"
                  :key="c.currencyCode"
                  :label="`${c.currencyCode} ${c.currencyName}`"
                  :value="c.currencyCode"
                />
                <el-option v-if="!currencies.length" label="CNY 人民币" value="CNY" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="10">
            <el-form-item label="计价方式">
              <el-switch
                v-model="form.taxIncluded"
                active-text="按含税单价录入"
                inactive-text="按未税单价录入"
                @change="recalcAllLines"
              />
            </el-form-item>
          </el-col>
        </el-row>

        <el-row :gutter="16">
          <el-col :span="8">
            <el-form-item label="生效开始" required>
              <el-date-picker
                v-model="form.effectiveFrom"
                type="date"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="生效截止">
              <el-date-picker
                v-model="form.effectiveTo"
                type="date"
                value-format="YYYY-MM-DD"
                clearable
                placeholder="留空表示长期有效"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="备注">
              <el-input v-model="form.remark" placeholder="框架协议编号/备注" />
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>

      <div class="mb-2 mt-2 flex items-center justify-between">
        <div class="font-medium text-sm">
          阶梯价格明细（同一物料可维护多档起订量）
        </div>
        <el-button v-if="!readonlyMode" type="primary" plain size="small" @click="addLine">
          + 新增明细行
        </el-button>
      </div>

      <el-table :data="form.items" border size="small">
        <el-table-column type="index" label="#" width="48" align="center" />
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
        <el-table-column label="单位" width="70" align="center">
          <template #default="{ row }">
            {{ row.unitName || itemMap.get(row.itemId)?.baseUnitName || '-' }}
          </template>
        </el-table-column>
        <el-table-column label="阶梯起订量(≥)" width="125" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.minQty"
              size="small"
              placeholder="1"
            />
            <span v-else>{{ formatQty(row.minQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="税率(%)" width="100" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.taxRate"
              size="small"
              @change="recalcSingleLine(row)"
            />
            <span v-else>{{ row.taxRate }}%</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="未税单价" width="130" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode && !form.taxIncluded"
              v-model="row.price"
              size="small"
              @change="recalcSingleLine(row, false)"
            />
            <span v-else class="font-mono">{{ formatPrice(row.price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="含税单价" width="130" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode && form.taxIncluded"
              v-model="row.priceWithTax"
              size="small"
              @change="recalcSingleLine(row, true)"
            />
            <span v-else class="font-mono font-medium text-blue-600">
              {{ formatPrice(row.priceWithTax) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="交期(天)" width="95" align="center">
          <template #default="{ row }">
            <el-input-number
              v-if="!readonlyMode"
              v-model="row.leadTimeDays"
              :min="0"
              :max="365"
              :controls="false"
              size="small"
              style="width: 72px"
            />
            <span v-else>{{ row.leadTimeDays }} 天</span>
          </template>
        </el-table-column>
        <el-table-column label="备注" min-width="120">
          <template #default="{ row }">
            <el-input v-if="!readonlyMode" v-model="row.remark" size="small" />
            <span v-else>{{ row.remark || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!readonlyMode" label="操作" width="115" align="center" fixed="right">
          <template #default="{ row, $index }">
            <el-button
              link
              type="primary"
              size="small"
              @click="duplicateTierLine(row, $index)"
            >
              +阶梯
            </el-button>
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
  </div>
</template>
