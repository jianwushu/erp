<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { useTable } from '@/kernel/composables/useTable'
import {
  ImpExpDialog,
  ListPageLayout,
  sortNumeric,
  useColumnConfig,
  useFieldPerm,
  type ColumnDef,
} from '@/erp-kit'
import { exportProvider } from '@/modules/platform/api'
import {
  createCustomer,
  deleteCustomer,
  getCustomer,
  listCurrencies,
  listCustomers,
  listPaymentTerms,
  listTaxRates,
  PARTNER_GRADE_OPTIONS,
  PARTNER_STATUS_OPTIONS,
  unwrapList,
  updateCustomer,
  type MdmCurrency,
  type MdmCustomer,
  type MdmPartnerAddress,
  type MdmPartnerContact,
  type MdmPaymentTerm,
  type MdmTaxRate,
  listMdmOptions,
} from '@/modules/erp/mdm/api'

const { t } = useI18n()
const { canViewPartnerContact } = useFieldPerm()

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  MdmCustomer,
  { keyword: string; status: string; grade: string }
>(listCustomers, { keyword: '', status: '', grade: '' })

const taxRates = ref<MdmTaxRate[]>([])
const currencies = ref<MdmCurrency[]>([])
const paymentTerms = ref<MdmPaymentTerm[]>([])

const importVisible = ref(false)
const exporting = ref(false)

const drawerVisible = ref(false)
const drawerTab = ref('basic')
const saving = ref(false)
const isEdit = ref(false)

const form = reactive({
  id: '',
  customerCode: '',
  customerName: '',
  shortName: '',
  category: '',
  grade: 'B',
  creditScore: '80',
  status: 'active',
  creditLimit: '0',
  creditDays: 30,
  priceLevel: 'standard',
  taxNo: '',
  bankName: '',
  bankAccount: '',
  defaultTaxRateId: '' as string | null,
  currencyCode: 'CNY',
  paymentTermId: '' as string | null,
  remark: '',
  contacts: [] as MdmPartnerContact[],
  addresses: [] as MdmPartnerAddress[],
})

function statusMeta(status: string) {
  return (
    PARTNER_STATUS_OPTIONS.find((o) => o.value === status) || {
      label: status,
      tagType: 'info',
    }
  )
}

async function loadOptions() {
  const opts = await listMdmOptions(['taxRates', 'currencies', 'paymentTerms'])
  taxRates.value = opts.taxRates || []
  currencies.value = opts.currencies || []
  paymentTerms.value = opts.paymentTerms || []
}

function resetForm() {
  Object.assign(form, {
    id: '',
    customerCode: '',
    customerName: '',
    shortName: '',
    category: '',
    grade: 'B',
    creditScore: '80',
    status: 'active',
    creditLimit: '0',
    creditDays: 30,
    priceLevel: 'standard',
    taxNo: '',
    bankName: '',
    bankAccount: '',
    defaultTaxRateId: taxRates.value.find((t) => t.isDefault)?.id || null,
    currencyCode: currencies.value.find((c) => c.isBase)?.currencyCode || 'CNY',
    paymentTermId: null,
    remark: '',
    contacts: [],
    addresses: [],
  })
}

function openCreate() {
  isEdit.value = false
  drawerTab.value = 'basic'
  resetForm()
  drawerVisible.value = true
}

async function openEdit(row: MdmCustomer) {
  isEdit.value = true
  drawerTab.value = 'basic'
  const detail = await getCustomer(row.id)
  Object.assign(form, {
    id: detail.id,
    customerCode: detail.customerCode,
    customerName: detail.customerName,
    shortName: detail.shortName || '',
    category: detail.category || '',
    grade: detail.grade || 'B',
    creditScore: String(detail.creditScore ?? '80'),
    status: detail.status || 'active',
    creditLimit: String(detail.creditLimit ?? '0'),
    creditDays: detail.creditDays ?? 0,
    priceLevel: detail.priceLevel || 'standard',
    taxNo: detail.taxNo || '',
    bankName: detail.bankName || '',
    bankAccount: detail.bankAccount || '',
    defaultTaxRateId: detail.defaultTaxRateId || null,
    currencyCode: detail.currencyCode || 'CNY',
    paymentTermId: detail.paymentTermId || null,
    remark: detail.remark || '',
    contacts: (detail.contacts || []).map((c) => ({ ...c })),
    addresses: (detail.addresses || []).map((a) => ({ ...a })),
  })
  drawerVisible.value = true
}

function addContact() {
  form.contacts.push({
    name: '',
    title: '',
    phone: '',
    email: '',
    isDefault: form.contacts.length === 0,
  })
}

function setDefaultContact(idx: number) {
  form.contacts.forEach((c, i) => {
    c.isDefault = i === idx
  })
}

function addAddress() {
  form.addresses.push({
    label: t('mdm.customer.defaultAddressLabel'),
    address: '',
    receiver: '',
    phone: '',
    isDefault: form.addresses.length === 0,
  })
}

function setDefaultAddress(idx: number) {
  form.addresses.forEach((a, i) => {
    a.isDefault = i === idx
  })
}

async function save() {
  if (!form.customerCode.trim() || !form.customerName.trim()) {
    ElMessage.warning(t('mdm.customer.requiredMsg'))
    return
  }
  saving.value = true
  try {
    const payload: Partial<MdmCustomer> = {
      customerCode: form.customerCode.trim(),
      customerName: form.customerName.trim(),
      shortName: form.shortName.trim(),
      category: form.category.trim(),
      grade: form.grade,
      creditScore: form.creditScore || '80',
      status: form.status,
      creditLimit: form.creditLimit || '0',
      creditDays: Number(form.creditDays) || 0,
      priceLevel: form.priceLevel.trim() || 'standard',
      defaultTaxRateId: form.defaultTaxRateId || null,
      currencyCode: form.currencyCode || 'CNY',
      paymentTermId: form.paymentTermId || null,
      remark: form.remark.trim(),
    }
    if (canViewPartnerContact.value) {
      payload.taxNo = form.taxNo.trim()
      payload.bankName = form.bankName.trim()
      payload.bankAccount = form.bankAccount.trim()
      payload.contacts = form.contacts.filter((c) => c.name.trim())
      payload.addresses = form.addresses.filter((a) => a.address.trim())
    }
    if (isEdit.value) {
      await updateCustomer(form.id, payload)
      ElMessage.success(t('mdm.customer.updated'))
    } else {
      await createCustomer(payload)
      ElMessage.success(t('mdm.customer.created'))
    }
    drawerVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleDelete(row: MdmCustomer) {
  await ElMessageBox.confirm(t('mdm.customer.deleteConfirm', { name: row.customerName }), t('mdm.common.deleteConfirmTitle'), {
    type: 'warning',
  })
  await deleteCustomer(row.id)
  ElMessage.success(t('mdm.common.deleted'))
  await load()
}

async function handleExport() {
  exporting.value = true
  try {
    const res = await exportProvider('mdm.customer', { ...query })
    if (res.async) ElMessage.info(t('mdm.common.exportSubmitted'))
  } finally {
    exporting.value = false
  }
}

const listColumnDefs: ColumnDef[] = [
  { key: 'customerCode', get label() { return t('mdm.common.code') }, locked: true },
  { key: 'customerName', get label() { return t('mdm.customer.name') } },
  { key: 'shortName', get label() { return t('mdm.common.shortName') } },
  { key: 'priceLevel', get label() { return t('mdm.customer.priceLevelShort') } },
  { key: 'creditLimit', get label() { return t('mdm.customer.creditLimit') } },
  { key: 'creditDays', get label() { return t('mdm.customer.creditDaysShort') } },
  { key: 'grade', get label() { return t('mdm.common.grade') } },
  { key: 'creditScore', get label() { return t('mdm.common.creditScore') } },
  { key: 'status', get label() { return t('mdm.common.status') } },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mdm.customer.list', listColumnDefs)

onMounted(() => {
  loadOptions()
  load()
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="listColumnDefs"
    :total="total"
    @refresh="load"
    @page-change="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item :label="t('mdm.common.keyword')">
          <el-input
            v-model="query.keyword"
            :placeholder="t('mdm.customer.keywordPlaceholder')"
            clearable
            style="width: 220px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item :label="t('mdm.common.status')">
          <el-select v-model="query.status" :placeholder="t('mdm.common.all')" clearable style="width: 110px">
            <el-option
              v-for="opt in PARTNER_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('mdm.common.grade')">
          <el-select v-model="query.grade" :placeholder="t('mdm.common.all')" clearable style="width: 100px">
            <el-option v-for="g in PARTNER_GRADE_OPTIONS" :key="g" :label="t('mdm.common.gradeSuffix', { grade: g })" :value="g" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('mdm.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('mdm.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mdm:customer:add'" type="primary" :icon="Plus" @click="openCreate">
        {{ t('mdm.customer.add') }}
      </el-button>
      <el-button v-perm="'mdm:customer:import'" :icon="Upload" @click="importVisible = true">
        {{ t('mdm.common.import') }}
      </el-button>
      <el-button
        v-perm="'mdm:customer:export'"
        :icon="Download"
        :loading="exporting"
        @click="handleExport"
      >
        {{ t('mdm.common.export') }}
      </el-button>
    </template>

    <el-table v-loading="loading" :data="list" height="100%" border stripe>
      <el-table-column
        v-if="isListColVisible('customerCode')"
        prop="customerCode"
        :label="t('mdm.common.code')"
        width="135"
        fixed="left"
        sortable
      />
      <el-table-column
        v-if="isListColVisible('customerName')"
        prop="customerName"
        :label="t('mdm.customer.name')"
        min-width="180"
        sortable
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isListColVisible('shortName')"
        prop="shortName"
        :label="t('mdm.common.shortName')"
        min-width="110"
        sortable
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isListColVisible('priceLevel')"
        prop="priceLevel"
        :label="t('mdm.customer.priceLevelShort')"
        width="95"
        align="center"
        sortable
      />
      <el-table-column
        v-if="isListColVisible('creditLimit')"
        prop="creditLimit"
        :label="t('mdm.customer.creditLimit')"
        width="120"
        align="right"
        sortable
        :sort-method="sortNumeric('creditLimit')"
      >
        <template #default="{ row }">
          <span class="tabular-nums">{{ row.creditLimit }}</span>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isListColVisible('creditDays')"
        prop="creditDays"
        :label="t('mdm.customer.creditDaysShort')"
        width="90"
        align="center"
        sortable
      />
      <el-table-column v-if="isListColVisible('grade')" prop="grade" :label="t('mdm.common.grade')" width="75" align="center" sortable>
        <template #default="{ row }">
          <el-tag
            size="small"
            :type="row.grade === 'A' ? 'success' : row.grade === 'D' ? 'danger' : 'info'"
          >
            {{ row.grade || '-' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isListColVisible('creditScore')"
        prop="creditScore"
        :label="t('mdm.common.creditScore')"
        width="80"
        align="right"
        sortable
        :sort-method="sortNumeric('creditScore')"
      />
      <el-table-column v-if="isListColVisible('status')" prop="status" :label="t('mdm.common.status')" width="90" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="statusMeta(row.status).tagType as any" size="small">
            {{ statusMeta(row.status).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('mdm.common.actions')" width="120" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-perm="'mdm:customer:edit'" link type="primary" @click="openEdit(row)">
              {{ t('mdm.common.edit') }}
            </el-button>
            <el-button v-perm="'mdm:customer:remove'" link type="danger" @click="handleDelete(row)">
              {{ t('mdm.common.delete') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-drawer
        v-model="drawerVisible"
        :title="isEdit ? t('mdm.customer.editTitle') : t('mdm.customer.createTitle')"
        size="760px"
        destroy-on-close
      >
      <el-tabs v-model="drawerTab">
        <el-tab-pane :label="t('mdm.common.basicInfo')" name="basic">
          <el-form label-width="95px" size="small">
            <div class="grid grid-cols-2 gap-x-4">
              <el-form-item :label="t('mdm.customer.code')" required>
                <el-input v-model="form.customerCode" :disabled="isEdit" :placeholder="t('mdm.customer.codePlaceholder')" />
              </el-form-item>
              <el-form-item :label="t('mdm.customer.name')" required>
                <el-input v-model="form.customerName" />
              </el-form-item>
              <el-form-item :label="t('mdm.common.shortName')">
                <el-input v-model="form.shortName" />
              </el-form-item>
              <el-form-item :label="t('mdm.customer.category')">
                <el-input v-model="form.category" :placeholder="t('mdm.customer.categoryPlaceholder')" />
              </el-form-item>
              <el-form-item :label="t('mdm.common.status')">
                <el-select v-model="form.status" style="width: 100%">
                  <el-option
                    v-for="opt in PARTNER_STATUS_OPTIONS"
                    :key="opt.value"
                    :label="opt.label"
                    :value="opt.value"
                  />
                </el-select>
              </el-form-item>
              <el-form-item :label="t('mdm.common.gradeAndCredit')">
                <div class="flex w-full gap-2">
                  <el-select v-model="form.grade" style="width: 90px">
                    <el-option v-for="g in PARTNER_GRADE_OPTIONS" :key="g" :label="g" :value="g" />
                  </el-select>
                  <el-input v-model="form.creditScore" placeholder="0~100" />
                </div>
              </el-form-item>
              <el-form-item :label="t('mdm.customer.creditLimit')">
                <el-input v-model="form.creditLimit" placeholder="0.00" />
              </el-form-item>
              <el-form-item :label="t('mdm.customer.creditDays')">
                <el-input-number v-model="form.creditDays" :min="0" :max="3650" style="width: 100%" />
              </el-form-item>
              <el-form-item :label="t('mdm.customer.priceLevel')">
                <el-input v-model="form.priceLevel" :placeholder="t('mdm.customer.priceLevelPlaceholder')" />
              </el-form-item>
              <el-form-item :label="t('mdm.common.defaultCurrency')">
                <el-select v-model="form.currencyCode" style="width: 100%">
                  <el-option
                    v-for="c in currencies"
                    :key="c.currencyCode"
                    :label="`${c.currencyCode} - ${c.currencyName}`"
                    :value="c.currencyCode"
                  />
                </el-select>
              </el-form-item>
              <el-form-item :label="t('mdm.common.defaultTaxRate')">
                <el-select v-model="form.defaultTaxRateId" clearable style="width: 100%">
                  <el-option
                    v-for="tr in taxRates"
                    :key="tr.id"
                    :label="`${tr.taxName} (${tr.rate}%)`"
                    :value="tr.id"
                  />
                </el-select>
              </el-form-item>
              <el-form-item :label="t('mdm.common.paymentTerm')">
                <el-select v-model="form.paymentTermId" clearable style="width: 100%">
                  <el-option
                    v-for="p in paymentTerms"
                    :key="p.id"
                    :label="`${p.termName} (${t('mdm.common.creditDaysSuffix', { days: p.creditDays })})`"
                    :value="p.id"
                  />
                </el-select>
              </el-form-item>
            </div>

            <template v-if="canViewPartnerContact">
              <el-divider content-position="left">{{ t('mdm.common.taxAndBankSensitive') }}</el-divider>
              <div class="grid grid-cols-2 gap-x-4">
                <el-form-item :label="t('mdm.common.taxNo')">
                  <el-input v-model="form.taxNo" />
                </el-form-item>
                <el-form-item :label="t('mdm.common.bankName')">
                  <el-input v-model="form.bankName" />
                </el-form-item>
                <el-form-item :label="t('mdm.common.bankAccount')" class="col-span-2">
                  <el-input v-model="form.bankAccount" />
                </el-form-item>
              </div>
            </template>

            <el-form-item :label="t('mdm.common.remark')">
              <el-input v-model="form.remark" type="textarea" :rows="2" />
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane v-if="canViewPartnerContact" :label="t('mdm.common.contactsCount', { count: form.contacts.length })" name="contacts">
          <div class="mb-2 flex justify-end">
            <el-button type="primary" link size="small" @click="addContact">{{ t('mdm.common.addContact') }}</el-button>
          </div>
          <el-table :data="form.contacts" border size="small">
            <el-table-column :label="t('mdm.common.contactName')" width="110">
              <template #default="{ row }">
                <el-input v-model="row.name" size="small" />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.common.contactTitle')" width="100">
              <template #default="{ row }">
                <el-input v-model="row.title" size="small" />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.common.phone')" width="135">
              <template #default="{ row }">
                <el-input v-model="row.phone" size="small" />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.common.email')" min-width="150">
              <template #default="{ row }">
                <el-input v-model="row.email" size="small" />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.common.default')" width="60" align="center">
              <template #default="{ row, $index }">
                <el-radio
                  :model-value="row.isDefault"
                  :value="true"
                  @change="setDefaultContact($index)"
                >
                  &nbsp;
                </el-radio>
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.common.actions')" width="60" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="form.contacts.splice($index, 1)">
                  {{ t('mdm.common.shortDelete') }}
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane v-if="canViewPartnerContact" :label="t('mdm.customer.shippingAddressesCount', { count: form.addresses.length })" name="addresses">
          <div class="mb-2 flex justify-end">
            <el-button type="primary" link size="small" @click="addAddress">{{ t('mdm.common.addAddress') }}</el-button>
          </div>
          <el-table :data="form.addresses" border size="small">
            <el-table-column :label="t('mdm.common.addressLabel')" width="95">
              <template #default="{ row }">
                <el-input v-model="row.label" size="small" :placeholder="t('mdm.customer.addressLabelPlaceholder')" />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.common.addressDetail')" min-width="190">
              <template #default="{ row }">
                <el-input v-model="row.address" size="small" />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.customer.receiver')" width="95">
              <template #default="{ row }">
                <el-input v-model="row.receiver" size="small" />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.common.phone')" width="125">
              <template #default="{ row }">
                <el-input v-model="row.phone" size="small" />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.common.default')" width="55" align="center">
              <template #default="{ row, $index }">
                <el-radio
                  :model-value="row.isDefault"
                  :value="true"
                  @change="setDefaultAddress($index)"
                >
                  &nbsp;
                </el-radio>
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.common.actions')" width="55" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="form.addresses.splice($index, 1)">
                  {{ t('mdm.common.shortDelete') }}
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>
      </el-tabs>

      <template #footer>
        <el-button @click="drawerVisible = false">{{ t('mdm.common.cancel') }}</el-button>
        <el-button type="primary" :loading="saving" @click="save">{{ t('mdm.common.save') }}</el-button>
      </template>
    </el-drawer>

      <ImpExpDialog
        v-model="importVisible"
        provider-key="mdm.customer"
        :title="t('mdm.customer.importTitle')"
        @imported="load"
      />
    </template>
  </ListPageLayout>
</template>
