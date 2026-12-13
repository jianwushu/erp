<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { ImpExpDialog, useFieldPerm } from '@/erp-kit'
import Customer360Drawer from './Customer360Drawer.vue'
import { exportProvider } from '@/modules/impexp/api'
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
} from '../../api'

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
const view360Visible = ref(false)
const view360CustomerId = ref('')

function open360(row: MdmCustomer) {
  view360CustomerId.value = row.id
  view360Visible.value = true
}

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
  const [tr, cur, pt] = await Promise.all([
    listTaxRates(),
    listCurrencies(),
    listPaymentTerms(),
  ])
  taxRates.value = unwrapList(tr)
  currencies.value = unwrapList(cur)
  paymentTerms.value = unwrapList(pt)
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
    label: '收货地址',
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
    ElMessage.warning('请填写客户编码与名称')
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
      ElMessage.success('客户已更新')
    } else {
      await createCustomer(payload)
      ElMessage.success('客户已创建')
    }
    drawerVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleDelete(row: MdmCustomer) {
  await ElMessageBox.confirm(`确认删除客户「${row.customerName}」？`, '删除确认', {
    type: 'warning',
  })
  await deleteCustomer(row.id)
  ElMessage.success('已删除')
  await load()
}

async function handleExport() {
  exporting.value = true
  try {
    const res = await exportProvider('mdm.customer', { ...query })
    if (res.async) ElMessage.info('导出任务已提交，请前往导入导出中心下载')
  } finally {
    exporting.value = false
  }
}

onMounted(() => {
  loadOptions()
  load()
})
</script>

<template>
  <div class="p-4">
    <el-card shadow="never">
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-wrap items-center gap-2">
          <el-input
            v-model="query.keyword"
            placeholder="编码 / 名称 / 简称"
            clearable
            size="small"
            style="width: 220px"
            @keyup.enter="search"
          />
          <el-select
            v-model="query.status"
            placeholder="状态"
            clearable
            size="small"
            style="width: 110px"
          >
            <el-option
              v-for="opt in PARTNER_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
          <el-select
            v-model="query.grade"
            placeholder="等级"
            clearable
            size="small"
            style="width: 90px"
          >
            <el-option v-for="g in PARTNER_GRADE_OPTIONS" :key="g" :label="`${g} 级`" :value="g" />
          </el-select>
          <el-button type="primary" size="small" @click="search">查询</el-button>
          <el-button size="small" @click="reset">重置</el-button>
        </div>

        <div class="flex items-center gap-2">
          <el-button v-perm="'mdm:customer:add'" type="primary" size="small" @click="openCreate">
            新增客户
          </el-button>
          <el-button v-perm="'mdm:customer:import'" size="small" @click="importVisible = true">
            导入
          </el-button>
          <el-button
            v-perm="'mdm:customer:export'"
            size="small"
            :loading="exporting"
            @click="handleExport"
          >
            导出
          </el-button>
        </div>
      </div>

      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column prop="customerCode" label="编码" width="130" />
        <el-table-column prop="customerName" label="客户名称" min-width="180" show-overflow-tooltip />
        <el-table-column prop="shortName" label="简称" width="105" show-overflow-tooltip />
        <el-table-column prop="priceLevel" label="价等级" width="90" align="center" />
        <el-table-column prop="creditLimit" label="信用额度" width="115" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ row.creditLimit }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="creditDays" label="账期(天)" width="80" align="center" />
        <el-table-column label="等级" width="65" align="center">
          <template #default="{ row }">
            <el-tag
              size="small"
              :type="row.grade === 'A' ? 'success' : row.grade === 'D' ? 'danger' : 'info'"
            >
              {{ row.grade || '-' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="creditScore" label="信誉分" width="75" align="right" />
        <el-table-column label="状态" width="90" align="center">
          <template #default="{ row }">
            <el-tag :type="statusMeta(row.status).tagType as any" size="small">
              {{ statusMeta(row.status).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="180" fixed="right" align="center">
          <template #default="{ row }">
            <el-button v-perm="'sal:customer360:view'" link type="success" @click="open360(row)">
              360
            </el-button>
            <el-button v-perm="'mdm:customer:edit'" link type="primary" @click="openEdit(row)">
              编辑
            </el-button>
            <el-button v-perm="'mdm:customer:remove'" link type="danger" @click="handleDelete(row)">
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="mt-4 flex justify-end">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[20, 50, 100]"
          layout="total, sizes, prev, pager, next"
          size="small"
          @current-change="load"
          @size-change="load"
        />
      </div>
    </el-card>

    <el-drawer
      v-model="drawerVisible"
      :title="isEdit ? '编辑客户' : '新增客户'"
      size="760px"
      destroy-on-close
    >
      <el-tabs v-model="drawerTab">
        <el-tab-pane label="基本信息" name="basic">
          <el-form label-width="95px" size="small">
            <div class="grid grid-cols-2 gap-x-4">
              <el-form-item label="客户编码" required>
                <el-input v-model="form.customerCode" :disabled="isEdit" placeholder="如 CUS-001" />
              </el-form-item>
              <el-form-item label="客户名称" required>
                <el-input v-model="form.customerName" />
              </el-form-item>
              <el-form-item label="简称">
                <el-input v-model="form.shortName" />
              </el-form-item>
              <el-form-item label="客户分类">
                <el-input v-model="form.category" placeholder="如 渠道/终端/外贸" />
              </el-form-item>
              <el-form-item label="状态">
                <el-select v-model="form.status" style="width: 100%">
                  <el-option
                    v-for="opt in PARTNER_STATUS_OPTIONS"
                    :key="opt.value"
                    :label="opt.label"
                    :value="opt.value"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="等级 / 信誉分">
                <div class="flex w-full gap-2">
                  <el-select v-model="form.grade" style="width: 90px">
                    <el-option v-for="g in PARTNER_GRADE_OPTIONS" :key="g" :label="g" :value="g" />
                  </el-select>
                  <el-input v-model="form.creditScore" placeholder="0~100" />
                </div>
              </el-form-item>
              <el-form-item label="信用额度">
                <el-input v-model="form.creditLimit" placeholder="0.00" />
              </el-form-item>
              <el-form-item label="信用账期(天)">
                <el-input-number v-model="form.creditDays" :min="0" :max="3650" style="width: 100%" />
              </el-form-item>
              <el-form-item label="客户价等级">
                <el-input v-model="form.priceLevel" placeholder="如 standard / vip / wholesale" />
              </el-form-item>
              <el-form-item label="默认币种">
                <el-select v-model="form.currencyCode" style="width: 100%">
                  <el-option
                    v-for="c in currencies"
                    :key="c.currencyCode"
                    :label="`${c.currencyCode} - ${c.currencyName}`"
                    :value="c.currencyCode"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="默认税率">
                <el-select v-model="form.defaultTaxRateId" clearable style="width: 100%">
                  <el-option
                    v-for="t in taxRates"
                    :key="t.id"
                    :label="`${t.taxName} (${t.rate}%)`"
                    :value="t.id"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="结算条件">
                <el-select v-model="form.paymentTermId" clearable style="width: 100%">
                  <el-option
                    v-for="p in paymentTerms"
                    :key="p.id"
                    :label="`${p.termName} (${p.creditDays}天)`"
                    :value="p.id"
                  />
                </el-select>
              </el-form-item>
            </div>

            <template v-if="canViewPartnerContact">
              <el-divider content-position="left">开票与银行信息（敏感字段）</el-divider>
              <div class="grid grid-cols-2 gap-x-4">
                <el-form-item label="纳税人识别号">
                  <el-input v-model="form.taxNo" />
                </el-form-item>
                <el-form-item label="开户银行">
                  <el-input v-model="form.bankName" />
                </el-form-item>
                <el-form-item label="银行账号" class="col-span-2">
                  <el-input v-model="form.bankAccount" />
                </el-form-item>
              </div>
            </template>
            <el-alert
              v-else
              type="info"
              :closable="false"
              title="您暂无「查看伙伴联系方式/税号/银行账号」(erp:field:partner_contact) 权限，敏感字段已隐藏。"
              class="mb-3"
            />

            <el-form-item label="备注">
              <el-input v-model="form.remark" type="textarea" :rows="2" />
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane v-if="canViewPartnerContact" :label="`联系人 (${form.contacts.length})`" name="contacts">
          <div class="mb-2 flex justify-end">
            <el-button type="primary" link size="small" @click="addContact">+ 新增联系人</el-button>
          </div>
          <el-table :data="form.contacts" border size="small">
            <el-table-column label="姓名" width="110">
              <template #default="{ row }">
                <el-input v-model="row.name" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="职务" width="100">
              <template #default="{ row }">
                <el-input v-model="row.title" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="电话" width="135">
              <template #default="{ row }">
                <el-input v-model="row.phone" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="邮箱" min-width="150">
              <template #default="{ row }">
                <el-input v-model="row.email" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="默认" width="60" align="center">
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
            <el-table-column label="操作" width="60" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="form.contacts.splice($index, 1)">
                  删
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane v-if="canViewPartnerContact" :label="`收货地址 (${form.addresses.length})`" name="addresses">
          <div class="mb-2 flex justify-end">
            <el-button type="primary" link size="small" @click="addAddress">+ 新增地址</el-button>
          </div>
          <el-table :data="form.addresses" border size="small">
            <el-table-column label="标签" width="95">
              <template #default="{ row }">
                <el-input v-model="row.label" size="small" placeholder="收货/开票" />
              </template>
            </el-table-column>
            <el-table-column label="详细地址" min-width="190">
              <template #default="{ row }">
                <el-input v-model="row.address" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="收货人" width="95">
              <template #default="{ row }">
                <el-input v-model="row.receiver" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="电话" width="125">
              <template #default="{ row }">
                <el-input v-model="row.phone" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="默认" width="55" align="center">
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
            <el-table-column label="操作" width="55" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="form.addresses.splice($index, 1)">
                  删
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>
      </el-tabs>

      <template #footer>
        <el-button @click="drawerVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-drawer>

    <ImpExpDialog
      v-model="importVisible"
      provider-key="mdm.customer"
      title="导入客户档案"
      @imported="load"
    />

    <Customer360Drawer
      v-model="view360Visible"
      :customer-id="view360CustomerId"
      @updated="load"
    />
  </div>
</template>
