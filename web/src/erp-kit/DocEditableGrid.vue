<script setup lang="ts">
import { computed, watch } from 'vue'
import { calcDocPricing, type PricingDocResult } from './pricing'
import { syncPricesOnTaxModeChange } from './useDocPricing'
import { useFieldPerm } from './useFieldPerm'

export interface GridLineRow {
  _key?: string
  itemId?: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
  qty: string | number
  price?: string | number
  priceWithTax?: string | number
  taxRate?: string | number
  discountRate?: string | number
  amount?: string
  taxAmount?: string
  amountWithTax?: string
  remark?: string
  [key: string]: any
}

const props = withDefaults(
  defineProps<{
    modelValue: GridLineRow[]
    readonly?: boolean
    taxIncluded?: boolean
    exchangeRate?: number | string
    pricePerm?: string
    showDiscount?: boolean
    showRemark?: boolean
    currencySymbol?: string
  }>(),
  {
    readonly: false,
    taxIncluded: true,
    exchangeRate: 1,
    pricePerm: '',
    showDiscount: true,
    showRemark: true,
    currencySymbol: '¥',
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', rows: GridLineRow[]): void
  (e: 'change', summary: PricingDocResult): void
  (e: 'addRow'): void
  (e: 'pickItem', index: number, row: GridLineRow): void
  (e: 'viewPriceHistory', index: number, row: GridLineRow): void
}>()

const { hasFieldPerm } = useFieldPerm()
const canSeePrice = computed(() => hasFieldPerm(props.pricePerm))

const summary = computed<PricingDocResult>(() =>
  calcDocPricing({
    taxIncluded: props.taxIncluded,
    exchangeRate: props.exchangeRate,
    lines: props.modelValue.map((r) => ({
      qty: r.qty ?? 0,
      price: r.price ?? 0,
      priceWithTax: r.priceWithTax ?? 0,
      taxRate: r.taxRate ?? 0,
      discountRate: r.discountRate ?? 0,
    })),
  }),
)

const totalQty = computed(() =>
  props.modelValue.reduce((acc, r) => acc + (Number(r.qty) || 0), 0),
)

watch(
  summary,
  (val) => {
    emit('change', val)
  },
  { deep: true, immediate: true },
)

watch(
  () => props.taxIncluded,
  (nextVal, prevVal) => {
    if (prevVal === undefined || nextVal === prevVal) return
    const next = props.modelValue.map((r) => ({ ...r }))
    syncPricesOnTaxModeChange(next, prevVal, undefined, props.exchangeRate)
    emit('update:modelValue', next)
  },
)

function recalcRow(index: number) {
  const next = props.modelValue.map((r) => ({ ...r }))
  const doc = calcDocPricing({
    taxIncluded: props.taxIncluded,
    exchangeRate: props.exchangeRate,
    lines: next.map((r) => ({
      qty: r.qty ?? 0,
      price: r.price ?? 0,
      priceWithTax: r.priceWithTax ?? 0,
      taxRate: r.taxRate ?? 0,
      discountRate: r.discountRate ?? 0,
    })),
  })
  const calcLine = doc.lines[index]
  if (calcLine && next[index]) {
    next[index].price = calcLine.price
    next[index].priceWithTax = calcLine.priceWithTax
    next[index].amount = calcLine.amount
    next[index].taxAmount = calcLine.taxAmount
    next[index].amountWithTax = calcLine.amountWithTax
  }
  emit('update:modelValue', next)
}

function handleAddRow() {
  const next = [
    ...props.modelValue,
    {
      _key: `${Date.now()}_${Math.random().toString(36).slice(2, 7)}`,
      itemCode: '',
      itemName: '',
      spec: '',
      unitName: '',
      qty: 1,
      price: 0,
      priceWithTax: 0,
      taxRate: 13,
      discountRate: 0,
      amount: '0.00',
      taxAmount: '0.00',
      amountWithTax: '0.00',
      remark: '',
    },
  ]
  emit('update:modelValue', next)
  emit('addRow')
}

function handleDuplicateRow(index: number) {
  const src = props.modelValue[index]
  if (!src) return
  const next = [...props.modelValue]
  next.splice(index + 1, 0, {
    ...src,
    _key: `${Date.now()}_${Math.random().toString(36).slice(2, 7)}`,
  })
  emit('update:modelValue', next)
}

function handleRemoveRow(index: number) {
  const next = props.modelValue.filter((_, i) => i !== index)
  emit('update:modelValue', next)
}
</script>

<template>
  <div class="erp-editable-grid">
    <div v-if="!readonly" class="mb-2 flex items-center justify-between">
      <div class="flex items-center gap-2">
        <el-button type="primary" size="small" @click="handleAddRow">+ 新增明细行</el-button>
        <slot name="toolbar" />
      </div>
      <span v-if="canSeePrice" class="text-xs text-gray-500">
        计价模式：{{ taxIncluded ? '含税单价录入' : '未税单价录入' }}（精确四舍五入，与后端一致）
      </span>
    </div>

    <el-table :data="modelValue" border stripe size="small" style="width: 100%">
      <el-table-column type="index" label="#" width="46" align="center" />

      <el-table-column label="物料编码 / 名称" min-width="200">
        <template #default="{ row, $index }">
          <div class="flex items-center justify-between gap-1">
            <div class="min-w-0 flex-1">
              <div class="truncate font-medium text-gray-800">{{ row.itemName || '未选择物料' }}</div>
              <div class="truncate text-xs text-gray-400">
                {{ row.itemCode || '-' }} <span v-if="row.spec">· {{ row.spec }}</span>
              </div>
            </div>
            <el-button
              v-if="!readonly"
              link
              type="primary"
              size="small"
              @click="emit('pickItem', $index, row)"
            >
              选料
            </el-button>
          </div>
        </template>
      </el-table-column>

      <el-table-column prop="unitName" label="单位" width="76" align="center" />

      <el-table-column label="数量" width="115" align="right">
        <template #default="{ row, $index }">
          <el-input-number
            v-if="!readonly"
            v-model="row.qty"
            :min="0"
            :precision="4"
            :controls="false"
            size="small"
            class="w-full"
            @change="recalcRow($index)"
          />
          <span v-else class="tabular-nums">{{ row.qty }}</span>
        </template>
      </el-table-column>

      <slot name="extra-columns" />

      <el-table-column v-if="canSeePrice" label="未税单价" width="130" align="right">
        <template #default="{ row, $index }">
          <div class="flex items-center justify-end gap-1">
            <el-input-number
              v-if="!readonly && !taxIncluded"
              v-model="row.price"
              :min="0"
              :precision="6"
              :controls="false"
              size="small"
              class="w-full"
              @change="recalcRow($index)"
            />
            <span v-else class="tabular-nums text-gray-600">
              {{ summary.lines[$index]?.price || '0' }}
            </span>
          </div>
        </template>
      </el-table-column>

      <el-table-column v-if="canSeePrice" label="含税单价" width="130" align="right">
        <template #default="{ row, $index }">
          <div class="flex items-center justify-end gap-1">
            <el-input-number
              v-if="!readonly && taxIncluded"
              v-model="row.priceWithTax"
              :min="0"
              :precision="6"
              :controls="false"
              size="small"
              class="w-full"
              @change="recalcRow($index)"
            />
            <span v-else class="tabular-nums text-gray-600">
              {{ summary.lines[$index]?.priceWithTax || '0' }}
            </span>
            <el-button
              v-if="row.itemId"
              link
              type="info"
              size="small"
              title="查看历史价"
              @click="emit('viewPriceHistory', $index, row)"
            >
              史
            </el-button>
          </div>
        </template>
      </el-table-column>

      <el-table-column v-if="canSeePrice" label="税率(%)" width="90" align="right">
        <template #default="{ row, $index }">
          <el-input-number
            v-if="!readonly"
            v-model="row.taxRate"
            :min="0"
            :max="100"
            :precision="2"
            :controls="false"
            size="small"
            class="w-full"
            @change="recalcRow($index)"
          />
          <span v-else class="tabular-nums">{{ row.taxRate }}%</span>
        </template>
      </el-table-column>

      <el-table-column v-if="canSeePrice && showDiscount" label="折扣(%)" width="90" align="right">
        <template #default="{ row, $index }">
          <el-input-number
            v-if="!readonly"
            v-model="row.discountRate"
            :min="0"
            :max="100"
            :precision="2"
            :controls="false"
            size="small"
            class="w-full"
            @change="recalcRow($index)"
          />
          <span v-else class="tabular-nums">{{ row.discountRate || 0 }}%</span>
        </template>
      </el-table-column>

      <el-table-column v-if="canSeePrice" label="未税金额" width="115" align="right">
        <template #default="{ $index }">
          <span class="tabular-nums">{{ summary.lines[$index]?.amount || '0.00' }}</span>
        </template>
      </el-table-column>

      <el-table-column v-if="canSeePrice" label="税额" width="100" align="right">
        <template #default="{ $index }">
          <span class="tabular-nums">{{ summary.lines[$index]?.taxAmount || '0.00' }}</span>
        </template>
      </el-table-column>

      <el-table-column v-if="canSeePrice" label="含税金额" width="120" align="right">
        <template #default="{ $index }">
          <span class="font-medium tabular-nums text-gray-900">
            {{ summary.lines[$index]?.amountWithTax || '0.00' }}
          </span>
        </template>
      </el-table-column>

      <el-table-column v-if="showRemark" label="行备注" min-width="130">
        <template #default="{ row }">
          <el-input v-if="!readonly" v-model="row.remark" size="small" placeholder="备注" />
          <span v-else>{{ row.remark || '-' }}</span>
        </template>
      </el-table-column>

      <el-table-column v-if="!readonly" label="操作" width="95" fixed="right" align="center">
        <template #default="{ $index }">
          <el-button link type="primary" size="small" @click="handleDuplicateRow($index)">复制</el-button>
          <el-button link type="danger" size="small" @click="handleRemoveRow($index)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <!-- 底部汇总栏 -->
    <div class="mt-2 flex flex-wrap items-center justify-end gap-6 rounded bg-gray-50 px-4 py-2 text-sm">
      <div>
        总行数：<span class="font-semibold tabular-nums">{{ modelValue.length }}</span>
      </div>
      <div>
        总数量：<span class="font-semibold tabular-nums">{{ totalQty.toFixed(4).replace(/\.?0+$/, '') || '0' }}</span>
      </div>
      <template v-if="canSeePrice">
        <div>
          未税合计：<span class="font-semibold tabular-nums">{{ currencySymbol }}{{ summary.amount }}</span>
        </div>
        <div>
          税额合计：<span class="font-semibold tabular-nums">{{ currencySymbol }}{{ summary.taxAmount }}</span>
        </div>
        <div class="text-base text-blue-700">
          含税合计(价税合计)：<span class="font-bold tabular-nums">{{ currencySymbol }}{{ summary.amountWithTax }}</span>
        </div>
      </template>
    </div>
  </div>
</template>
