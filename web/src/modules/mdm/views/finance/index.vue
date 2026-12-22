<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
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
} from '../../api'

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
    ElMessage.warning('请填写税率编码与名称')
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
      ElMessage.success('税率已更新')
    } else {
      await createTaxRate(payload)
      ElMessage.success('税率已创建')
    }
    taxDialogVisible.value = false
    await loadTaxRates()
  } finally {
    taxSaving.value = false
  }
}

async function handleDeleteTax(row: MdmTaxRate) {
  await ElMessageBox.confirm(`确认删除税率「${row.taxName}」？`, '删除确认', { type: 'warning' })
  await deleteTaxRate(row.id)
  ElMessage.success('已删除')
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
    ElMessage.warning('请填写币种编码与名称')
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
      ElMessage.success('币种已更新')
    } else {
      await createCurrency(payload)
      ElMessage.success('币种已创建')
    }
    curDialogVisible.value = false
    await loadCurrencies()
  } finally {
    curSaving.value = false
  }
}

async function handleDeleteCur(row: MdmCurrency) {
  await ElMessageBox.confirm(`确认删除币种「${row.currencyName}」？`, '删除确认', {
    type: 'warning',
  })
  await deleteCurrency(row.id)
  ElMessage.success('已删除')
  await loadCurrencies()
}

const taxColumnDefs: ColumnDef[] = [
  { key: 'taxCode', label: '税率编码', locked: true },
  { key: 'taxName', label: '税率名称' },
  { key: 'rate', label: '税率 (%)' },
  { key: 'isDefault', label: '默认' },
  { key: 'remark', label: '备注' },
]

const curColumnDefs: ColumnDef[] = [
  { key: 'currencyCode', label: '币种编码', locked: true },
  { key: 'currencyName', label: '币种名称' },
  { key: 'symbol', label: '符号' },
  { key: 'exchangeRate', label: '默认汇率' },
  { key: 'isBase', label: '本位币' },
  { key: 'remark', label: '备注' },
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
        <el-tab-pane label="税率档案" name="tax" />
        <el-tab-pane label="币种与汇率" name="currency" />
      </el-tabs>
    </template>

    <template #toolbar>
      <template v-if="activeTab === 'tax'">
        <el-button v-perm="'mdm:tax_rate:add'" type="primary" :icon="Plus" @click="openCreateTax">
          新增税率
        </el-button>
        <span class="ml-2 text-xs text-gray-500">税率按百分数存储（如 13% 录入 13）</span>
      </template>
      <template v-else>
        <el-button v-perm="'mdm:currency:add'" type="primary" :icon="Plus" @click="openCreateCur">
          新增币种
        </el-button>
        <span class="ml-2 text-xs text-gray-500">本位币汇率固定为 1，外币汇率为 1 外币折合本位币金额</span>
      </template>
    </template>

    <el-table v-if="activeTab === 'tax'" v-loading="taxLoading" :data="taxList" height="100%" border stripe>
      <el-table-column v-if="isTaxColVisible('taxCode')" prop="taxCode" label="税率编码" width="150" />
      <el-table-column
        v-if="isTaxColVisible('taxName')"
        prop="taxName"
        label="税率名称"
        min-width="180"
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isTaxColVisible('rate')"
        prop="rate"
        label="税率 (%)"
        width="130"
        align="right"
      >
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ row.rate }}%</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isTaxColVisible('isDefault')" label="默认" width="90" align="center">
        <template #default="{ row }">
          <el-tag v-if="row.isDefault" type="success" size="small">默认</el-tag>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isTaxColVisible('remark')"
        prop="remark"
        label="备注"
        min-width="200"
        show-overflow-tooltip
      />
      <el-table-column label="操作" width="120" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button
              v-perm="'mdm:tax_rate:edit'"
              link
              type="primary"
              @click="openEditTax(row)"
            >
              编辑
            </el-button>
            <el-button
              v-perm="'mdm:tax_rate:remove'"
              link
              type="danger"
              @click="handleDeleteTax(row)"
            >
              删除
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <el-table v-else v-loading="curLoading" :data="curList" height="100%" border stripe>
      <el-table-column
        v-if="isCurColVisible('currencyCode')"
        prop="currencyCode"
        label="币种编码"
        width="120"
      />
      <el-table-column
        v-if="isCurColVisible('currencyName')"
        prop="currencyName"
        label="币种名称"
        min-width="160"
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isCurColVisible('symbol')"
        prop="symbol"
        label="符号"
        width="80"
        align="center"
      />
      <el-table-column
        v-if="isCurColVisible('exchangeRate')"
        prop="exchangeRate"
        label="默认汇率"
        width="160"
        align="right"
      >
        <template #default="{ row }">
          <span class="tabular-nums">{{ row.exchangeRate }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isCurColVisible('isBase')" label="本位币" width="90" align="center">
        <template #default="{ row }">
          <el-tag v-if="row.isBase" type="success" size="small">本位币</el-tag>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isCurColVisible('remark')"
        prop="remark"
        label="备注"
        min-width="200"
        show-overflow-tooltip
      />
      <el-table-column label="操作" width="120" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button
              v-perm="'mdm:currency:edit'"
              link
              type="primary"
              @click="openEditCur(row)"
            >
              编辑
            </el-button>
            <el-button
              v-perm="'mdm:currency:remove'"
              link
              type="danger"
              @click="handleDeleteCur(row)"
            >
              删除
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog
        v-model="taxDialogVisible"
        :title="taxIsEdit ? '编辑税率' : '新增税率'"
        width="460px"
      >
      <el-form label-width="90px" size="small">
        <el-form-item label="税率编码" required>
          <el-input v-model="taxForm.taxCode" :disabled="taxIsEdit" placeholder="如 VAT13" />
        </el-form-item>
        <el-form-item label="税率名称" required>
          <el-input v-model="taxForm.taxName" placeholder="如 13% 增值税" />
        </el-form-item>
        <el-form-item label="税率 (%)" required>
          <el-input v-model="taxForm.rate" placeholder="13.0000" />
        </el-form-item>
        <el-form-item label="设为默认">
          <el-switch v-model="taxForm.isDefault" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="taxForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="taxDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="taxSaving" @click="saveTax">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog
      v-model="curDialogVisible"
      :title="curIsEdit ? '编辑币种' : '新增币种'"
      width="460px"
    >
      <el-form label-width="90px" size="small">
        <el-form-item label="币种编码" required>
          <el-input v-model="curForm.currencyCode" :disabled="curIsEdit" placeholder="如 CNY / USD" />
        </el-form-item>
        <el-form-item label="币种名称" required>
          <el-input v-model="curForm.currencyName" placeholder="如 人民币 / 美元" />
        </el-form-item>
        <el-form-item label="币种符号">
          <el-input v-model="curForm.symbol" placeholder="如 ¥ / $" />
        </el-form-item>
        <el-form-item label="默认汇率" required>
          <el-input
            v-model="curForm.exchangeRate"
            :disabled="curForm.isBase"
            placeholder="1.00000000"
          />
        </el-form-item>
        <el-form-item label="设为本位币">
          <el-switch v-model="curForm.isBase" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="curForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="curDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="curSaving" @click="saveCur">保存</el-button>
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
