<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'
import { ListPageLayout, sortNumeric, useColumnConfig, type ColumnDef } from '@/erp-kit'
import {
  createCurrency,
  createTaxRate,
  deleteCurrency,
  deleteTaxRate,
  listCurrencies,
  listTaxRates,
  unwrapList,
  updateCurrency,
  updateTaxRate,
  type MdmCurrency,
  type MdmTaxRate,
} from '@/modules/erp/mdm/api'

const { t } = useI18n()

const activeTab = ref<'tax' | 'currency'>('tax')

// ==================== 税率档案 ====================
const taxLoading = ref(false)
const taxList = ref<MdmTaxRate[]>([])
const taxDialogVisible = ref(false)
const taxSaving = ref(false)
const taxIsEdit = ref(false)
const taxForm = reactive({
  id: '',
  taxCode: '',
  taxName: '',
  rate: '13.0000',
  isDefault: false,
  remark: '',
})

async function loadTaxRates() {
  taxLoading.value = true
  try {
    taxList.value = unwrapList(await listTaxRates())
  } finally {
    taxLoading.value = false
  }
}

function openCreateTax() {
  taxIsEdit.value = false
  Object.assign(taxForm, {
    id: '',
    taxCode: '',
    taxName: '',
    rate: '13.0000',
    isDefault: false,
    remark: '',
  })
  taxDialogVisible.value = true
}

function openEditTax(row: MdmTaxRate) {
  taxIsEdit.value = true
  Object.assign(taxForm, {
    id: row.id,
    taxCode: row.taxCode,
    taxName: row.taxName,
    rate: String(row.rate ?? '0'),
    isDefault: !!row.isDefault,
    remark: row.remark || '',
  })
  taxDialogVisible.value = true
}

async function saveTax() {
  if (!taxForm.taxCode.trim() || !taxForm.taxName.trim()) {
    ElMessage.warning(t('mdm.finance.taxRequiredMsg'))
    return
  }
  taxSaving.value = true
  try {
    const payload = {
      taxCode: taxForm.taxCode.trim(),
      taxName: taxForm.taxName.trim(),
      rate: String(taxForm.rate).trim() || '0',
      isDefault: taxForm.isDefault,
      remark: taxForm.remark.trim(),
    }
    if (taxIsEdit.value) {
      await updateTaxRate(taxForm.id, payload)
      ElMessage.success(t('mdm.finance.taxUpdated'))
    } else {
      await createTaxRate(payload)
      ElMessage.success(t('mdm.finance.taxCreated'))
    }
    taxDialogVisible.value = false
    await loadTaxRates()
  } finally {
    taxSaving.value = false
  }
}

async function handleDeleteTax(row: MdmTaxRate) {
  await ElMessageBox.confirm(t('mdm.finance.taxDeleteConfirm', { name: row.taxName }), t('mdm.common.deleteConfirmTitle'), { type: 'warning' })
  await deleteTaxRate(row.id)
  ElMessage.success(t('mdm.common.deleted'))
  await loadTaxRates()
}

// ==================== 币种与汇率 ====================
const curLoading = ref(false)
const curList = ref<MdmCurrency[]>([])
const curDialogVisible = ref(false)
const curSaving = ref(false)
const curIsEdit = ref(false)
const curForm = reactive({
  id: '',
  currencyCode: '',
  currencyName: '',
  symbol: '',
  exchangeRate: '1.00000000',
  isBase: false,
  remark: '',
})

async function loadCurrencies() {
  curLoading.value = true
  try {
    curList.value = unwrapList(await listCurrencies())
  } finally {
    curLoading.value = false
  }
}

function openCreateCur() {
  curIsEdit.value = false
  Object.assign(curForm, {
    id: '',
    currencyCode: '',
    currencyName: '',
    symbol: '',
    exchangeRate: '1.00000000',
    isBase: false,
    remark: '',
  })
  curDialogVisible.value = true
}

function openEditCur(row: MdmCurrency) {
  curIsEdit.value = true
  Object.assign(curForm, {
    id: row.id,
    currencyCode: row.currencyCode,
    currencyName: row.currencyName,
    symbol: row.symbol || '',
    exchangeRate: String(row.exchangeRate ?? '1'),
    isBase: !!row.isBase,
    remark: row.remark || '',
  })
  curDialogVisible.value = true
}

async function saveCur() {
  if (!curForm.currencyCode.trim() || !curForm.currencyName.trim()) {
    ElMessage.warning(t('mdm.finance.curRequiredMsg'))
    return
  }
  curSaving.value = true
  try {
    const payload = {
      currencyCode: curForm.currencyCode.trim().toUpperCase(),
      currencyName: curForm.currencyName.trim(),
      symbol: curForm.symbol.trim(),
      exchangeRate: curForm.isBase ? '1' : String(curForm.exchangeRate).trim() || '1',
      isBase: curForm.isBase,
      remark: curForm.remark.trim(),
    }
    if (curIsEdit.value) {
      await updateCurrency(curForm.id, payload)
      ElMessage.success(t('mdm.finance.curUpdated'))
    } else {
      await createCurrency(payload)
      ElMessage.success(t('mdm.finance.curCreated'))
    }
    curDialogVisible.value = false
    await loadCurrencies()
  } finally {
    curSaving.value = false
  }
}

async function handleDeleteCur(row: MdmCurrency) {
  await ElMessageBox.confirm(t('mdm.finance.curDeleteConfirm', { name: row.currencyName }), t('mdm.common.deleteConfirmTitle'), {
    type: 'warning',
  })
  await deleteCurrency(row.id)
  ElMessage.success(t('mdm.common.deleted'))
  await loadCurrencies()
}

const taxColumnDefs: ColumnDef[] = [
  { key: 'taxCode', get label() { return t('mdm.finance.taxCode') }, locked: true },
  { key: 'taxName', get label() { return t('mdm.finance.taxName') } },
  { key: 'rate', get label() { return t('mdm.finance.taxRate') } },
  { key: 'isDefault', get label() { return t('mdm.common.default') } },
  { key: 'remark', get label() { return t('mdm.common.remark') } },
]

const curColumnDefs: ColumnDef[] = [
  { key: 'currencyCode', get label() { return t('mdm.finance.curCode') }, locked: true },
  { key: 'currencyName', get label() { return t('mdm.finance.curName') } },
  { key: 'symbol', get label() { return t('mdm.finance.symbol') } },
  { key: 'exchangeRate', get label() { return t('mdm.finance.exchangeRate') } },
  { key: 'isBase', get label() { return t('mdm.finance.isBase') } },
  { key: 'remark', get label() { return t('mdm.common.remark') } },
]

const {
  visibleKeys: taxVisibleKeys,
  isVisible: isTaxColVisible,
  resetColumns: resetTaxColumns,
} = useColumnConfig('mdm.tax_rate.list', taxColumnDefs)

const {
  visibleKeys: curVisibleKeys,
  isVisible: isCurColVisible,
  resetColumns: resetCurColumns,
} = useColumnConfig('mdm.currency.list', curColumnDefs)

const activeColumns = computed(() => (activeTab.value === 'tax' ? taxColumnDefs : curColumnDefs))
const activeVisibleKeys = computed({
  get: () => (activeTab.value === 'tax' ? taxVisibleKeys.value : curVisibleKeys.value),
  set: (vals: string[]) => {
    if (activeTab.value === 'tax') taxVisibleKeys.value = vals
    else curVisibleKeys.value = vals
  },
})

function handleRefresh() {
  if (activeTab.value === 'tax') loadTaxRates()
  else loadCurrencies()
}

function handleResetColumns() {
  if (activeTab.value === 'tax') resetTaxColumns()
  else resetCurColumns()
}

import { hasPerm } from '@/kernel/directives/perm'

onMounted(() => {
  if (hasPerm('mdm:tax_rate:list')) loadTaxRates()
  if (hasPerm('mdm:currency:list')) loadCurrencies()
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="activeVisibleKeys"
    :loading="activeTab === 'tax' ? taxLoading : curLoading"
    :columns="activeColumns"
    @refresh="handleRefresh"
    @reset-columns="handleResetColumns"
  >
    <template #header>
      <el-tabs v-model="activeTab" class="mdm-finance-tabs">
        <el-tab-pane :label="t('mdm.finance.tabTax')" name="tax" />
        <el-tab-pane :label="t('mdm.finance.tabCurrency')" name="currency" />
      </el-tabs>
    </template>

    <template #toolbar>
      <template v-if="activeTab === 'tax'">
        <el-button v-perm="'mdm:tax_rate:add'" type="primary" :icon="Plus" @click="openCreateTax">
          {{ t('mdm.finance.addTax') }}
        </el-button>
        <span class="ml-2 text-xs text-gray-500">{{ t('mdm.finance.taxHint') }}</span>
      </template>
      <template v-else>
        <el-button v-perm="'mdm:currency:add'" type="primary" :icon="Plus" @click="openCreateCur">
          {{ t('mdm.finance.addCur') }}
        </el-button>
        <span class="ml-2 text-xs text-gray-500">{{ t('mdm.finance.curHint') }}</span>
      </template>
    </template>

    <el-table v-if="activeTab === 'tax'" v-loading="taxLoading" :data="taxList" height="100%" border stripe>
      <el-table-column v-if="isTaxColVisible('taxCode')" prop="taxCode" :label="t('mdm.finance.taxCode')" width="150" sortable />
      <el-table-column
        v-if="isTaxColVisible('taxName')"
        prop="taxName"
        :label="t('mdm.finance.taxName')"
        min-width="180"
        sortable
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isTaxColVisible('rate')"
        prop="rate"
        :label="t('mdm.finance.taxRate')"
        width="130"
        align="right"
        sortable
        :sort-method="sortNumeric('rate')"
      >
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ row.rate }}%</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isTaxColVisible('isDefault')" prop="isDefault" :label="t('mdm.common.default')" width="90" align="center" sortable>
        <template #default="{ row }">
          <el-tag v-if="row.isDefault" type="success" size="small">{{ t('mdm.common.default') }}</el-tag>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isTaxColVisible('remark')"
        prop="remark"
        :label="t('mdm.common.remark')"
        min-width="200"
        show-overflow-tooltip
      />
      <el-table-column :label="t('mdm.common.actions')" width="120" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button
              v-perm="'mdm:tax_rate:edit'"
              link
              type="primary"
              @click="openEditTax(row)"
            >
              {{ t('mdm.common.edit') }}
            </el-button>
            <el-button
              v-perm="'mdm:tax_rate:remove'"
              link
              type="danger"
              @click="handleDeleteTax(row)"
            >
              {{ t('mdm.common.delete') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <el-table v-else v-loading="curLoading" :data="curList" height="100%" border stripe>
      <el-table-column
        v-if="isCurColVisible('currencyCode')"
        prop="currencyCode"
        :label="t('mdm.finance.curCode')"
        width="120"
        sortable
      />
      <el-table-column
        v-if="isCurColVisible('currencyName')"
        prop="currencyName"
        :label="t('mdm.finance.curName')"
        min-width="160"
        sortable
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isCurColVisible('symbol')"
        prop="symbol"
        :label="t('mdm.finance.symbol')"
        width="80"
        align="center"
        sortable
      />
      <el-table-column
        v-if="isCurColVisible('exchangeRate')"
        prop="exchangeRate"
        :label="t('mdm.finance.exchangeRate')"
        width="160"
        align="right"
        sortable
        :sort-method="sortNumeric('exchangeRate')"
      >
        <template #default="{ row }">
          <span class="tabular-nums">{{ row.exchangeRate }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isCurColVisible('isBase')" prop="isBase" :label="t('mdm.finance.isBase')" width="90" align="center" sortable>
        <template #default="{ row }">
          <el-tag v-if="row.isBase" type="success" size="small">{{ t('mdm.finance.isBase') }}</el-tag>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isCurColVisible('remark')"
        prop="remark"
        :label="t('mdm.common.remark')"
        min-width="200"
        show-overflow-tooltip
      />
      <el-table-column :label="t('mdm.common.actions')" width="120" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button
              v-perm="'mdm:currency:edit'"
              link
              type="primary"
              @click="openEditCur(row)"
            >
              {{ t('mdm.common.edit') }}
            </el-button>
            <el-button
              v-perm="'mdm:currency:remove'"
              link
              type="danger"
              @click="handleDeleteCur(row)"
            >
              {{ t('mdm.common.delete') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog
        v-model="taxDialogVisible"
        :title="taxIsEdit ? t('mdm.finance.editTaxTitle') : t('mdm.finance.createTaxTitle')"
        width="460px"
      >
      <el-form label-width="90px" size="small">
        <el-form-item :label="t('mdm.finance.taxCode')" required>
          <el-input v-model="taxForm.taxCode" :disabled="taxIsEdit" :placeholder="t('mdm.finance.taxCodePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('mdm.finance.taxName')" required>
          <el-input v-model="taxForm.taxName" :placeholder="t('mdm.finance.taxNamePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('mdm.finance.taxRate')" required>
          <el-input v-model="taxForm.rate" placeholder="13.0000" />
        </el-form-item>
        <el-form-item :label="t('mdm.finance.setDefault')">
          <el-switch v-model="taxForm.isDefault" />
        </el-form-item>
        <el-form-item :label="t('mdm.common.remark')">
          <el-input v-model="taxForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="taxDialogVisible = false">{{ t('mdm.common.cancel') }}</el-button>
        <el-button type="primary" :loading="taxSaving" @click="saveTax">{{ t('mdm.common.save') }}</el-button>
      </template>
    </el-dialog>

    <el-dialog
      v-model="curDialogVisible"
      :title="curIsEdit ? t('mdm.finance.editCurTitle') : t('mdm.finance.createCurTitle')"
      width="460px"
    >
      <el-form label-width="90px" size="small">
        <el-form-item :label="t('mdm.finance.curCode')" required>
          <el-input v-model="curForm.currencyCode" :disabled="curIsEdit" :placeholder="t('mdm.finance.curCodePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('mdm.finance.curName')" required>
          <el-input v-model="curForm.currencyName" :placeholder="t('mdm.finance.curNamePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('mdm.finance.curSymbol')">
          <el-input v-model="curForm.symbol" :placeholder="t('mdm.finance.curSymbolPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('mdm.finance.exchangeRate')" required>
          <el-input
            v-model="curForm.exchangeRate"
            :disabled="curForm.isBase"
            placeholder="1.00000000"
          />
        </el-form-item>
        <el-form-item :label="t('mdm.finance.setBase')">
          <el-switch v-model="curForm.isBase" />
        </el-form-item>
        <el-form-item :label="t('mdm.common.remark')">
          <el-input v-model="curForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="curDialogVisible = false">{{ t('mdm.common.cancel') }}</el-button>
        <el-button type="primary" :loading="curSaving" @click="saveCur">{{ t('mdm.common.save') }}</el-button>
      </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>

<style scoped>
.mdm-finance-tabs :deep(.el-tabs__header) {
  margin-bottom: 0;
}
</style>
