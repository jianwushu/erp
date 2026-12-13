<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { createVoucherTpl, listVoucherTpls, updateVoucherTpl, type FinVoucherTpl, type VoucherTplEntry } from '../../api'

const loading = ref(false)
const list = ref<FinVoucherTpl[]>([])
const dialogVisible = ref(false)
const editId = ref('')

const form = reactive({
  code: '',
  name: '',
  sourceBillType: 'fin_ap',
  voucherWord: '记',
  summaryTpl: '',
  enabled: true,
  entries: [] as VoucherTplEntry[],
})

async function load() {
  loading.value = true
  try {
    list.value = await listVoucherTpls()
  } finally {
    loading.value = false
  }
}

function openEdit(row?: FinVoucherTpl) {
  if (row) {
    editId.value = row.id || ''
    form.code = row.code
    form.name = row.name
    form.sourceBillType = row.sourceBillType
    form.voucherWord = row.voucherWord
    form.summaryTpl = row.summaryTpl
    form.enabled = row.enabled
    try {
      form.entries = JSON.parse(row.entriesJson || '[]')
    } catch {
      form.entries = []
    }
  } else {
    editId.value = ''
    Object.assign(form, {
      code: '',
      name: '',
      sourceBillType: 'fin_ap',
      voucherWord: '记',
      summaryTpl: '',
      enabled: true,
      entries: [
        { direction: 'debit', accountCode: '1403', accountName: '原材料', amountExpr: 'amount', auxPartner: false },
        { direction: 'credit', accountCode: '2202', accountName: '应付账款', amountExpr: 'amount_with_tax', auxPartner: true },
      ],
    })
  }
  dialogVisible.value = true
}

function addEntry() {
  form.entries.push({ direction: 'debit', accountCode: '', accountName: '', amountExpr: 'amount', auxPartner: false })
}

async function save() {
  if (editId.value) {
    await updateVoucherTpl(editId.value, { ...form })
  } else {
    await createVoucherTpl({ ...form })
  }
  ElMessage.success('凭证模板已保存')
  dialogVisible.value = false
  await load()
}

onMounted(load)
</script>

<template>
  <div class="p-4">
    <el-card shadow="never">
      <div class="mb-4 flex items-center justify-between">
        <span class="text-sm font-semibold">业务凭证生成模板</span>
        <el-button v-perm="'fin:voucher_tpl:edit'" type="primary" size="small" @click="openEdit()">新增模板</el-button>
      </div>
      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column prop="code" label="模板编码" width="150" />
        <el-table-column prop="name" label="模板名称" width="160" />
        <el-table-column prop="sourceBillType" label="来源单据类型" width="130" />
        <el-table-column prop="voucherWord" label="凭证字" width="75" align="center" />
        <el-table-column prop="summaryTpl" label="默认摘要" min-width="180" />
        <el-table-column label="启用" width="75" align="center">
          <template #default="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'" size="small">{{ row.enabled ? '是' : '否' }}</el-tag></template>
        </el-table-column>
        <el-table-column label="操作" width="100" align="center">
          <template #default="{ row }">
            <el-button v-perm="'fin:voucher_tpl:edit'" link type="primary" @click="openEdit(row)">配置</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="维护凭证模板" width="760px">
      <el-form label-width="95px" size="small">
        <div class="grid grid-cols-2 gap-3">
          <el-form-item label="模板编码" required><el-input v-model="form.code" /></el-form-item>
          <el-form-item label="模板名称" required><el-input v-model="form.name" /></el-form-item>
          <el-form-item label="来源单据">
            <el-select v-model="form.sourceBillType" style="width: 100%">
              <el-option label="应付单 (fin_ap)" value="fin_ap" />
              <el-option label="应收单 (fin_ar)" value="fin_ar" />
              <el-option label="付款单 (fin_payment)" value="fin_payment" />
              <el-option label="收款单 (fin_collection)" value="fin_collection" />
            </el-select>
          </el-form-item>
          <el-form-item label="凭证字"><el-input v-model="form.voucherWord" /></el-form-item>
          <el-form-item label="摘要模板"><el-input v-model="form.summaryTpl" /></el-form-item>
          <el-form-item label="启用"><el-switch v-model="form.enabled" /></el-form-item>
        </div>
      </el-form>
      <div class="mb-2 flex justify-end"><el-button size="small" @click="addEntry">+ 添加分录规则</el-button></div>
      <el-table :data="form.entries" border size="small">
        <el-table-column label="方向" width="95">
          <template #default="{ row }">
            <el-select v-model="row.direction" size="small">
              <el-option label="借方" value="debit" />
              <el-option label="贷方" value="credit" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="科目编码" width="110"><template #default="{ row }"><el-input v-model="row.accountCode" size="small" /></template></el-table-column>
        <el-table-column label="科目名称" min-width="140"><template #default="{ row }"><el-input v-model="row.accountName" size="small" /></template></el-table-column>
        <el-table-column label="金额字段" width="145">
          <template #default="{ row }">
            <el-select v-model="row.amountExpr" size="small">
              <el-option label="未税金额(amount)" value="amount" />
              <el-option label="税额(tax_amount)" value="tax_amount" />
              <el-option label="含税总额(amount_with_tax)" value="amount_with_tax" />
              <el-option label="结转成本(cost_amount)" value="cost_amount" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="往来辅助" width="80" align="center"><template #default="{ row }"><el-checkbox v-model="row.auxPartner" /></template></el-table-column>
      </el-table>
      <template #footer>
        <el-button size="small" @click="dialogVisible = false">取消</el-button>
        <el-button size="small" type="primary" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>
