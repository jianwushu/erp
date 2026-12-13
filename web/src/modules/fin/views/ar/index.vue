<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { listCustomers, unwrapList, type MdmCustomer } from '@/modules/mdm/api'
import { auditAR, createAR, generateVoucher, listARs, type FinAR } from '../../api'

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  FinAR,
  { keyword: string; docStatus: string; onlyOpen: boolean }
>(listARs, { keyword: '', docStatus: '', onlyOpen: false })

const customers = ref<MdmCustomer[]>([])
const dialogVisible = ref(false)
const form = reactive({
  partnerId: '',
  billDate: new Date().toISOString().slice(0, 10),
  dueDate: '',
  amount: 0,
  taxAmount: 0,
  amountWithTax: 0,
  remark: '',
})

async function handleCreate() {
  if (!form.partnerId || !form.amountWithTax) {
    ElMessage.warning('请选择客户并填写含税金额')
    return
  }
  await createAR({ ...form })
  ElMessage.success('应收单已创建')
  dialogVisible.value = false
  await load()
}

async function handleAudit(row: FinAR) {
  await auditAR(row.id)
  ElMessage.success('已审核')
  await load()
}

async function handleGenVoucher(row: FinAR) {
  const v = await generateVoucher({ sourceBillType: 'fin_ar', sourceBillId: row.id })
  ElMessage.success(`已生成业务凭证 ${v.billNo}`)
  await load()
}

onMounted(async () => {
  customers.value = unwrapList(await listCustomers({ pageSize: 200 }))
  await load()
})
</script>

<template>
  <div class="p-4">
    <el-card shadow="never">
      <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
        <div class="flex flex-wrap items-center gap-2">
          <el-input v-model="query.keyword" placeholder="应收单号 / 来源单号" clearable size="small" style="width: 210px" @keyup.enter="search" />
          <el-checkbox v-model="query.onlyOpen" @change="search">仅看未收清</el-checkbox>
          <el-button type="primary" size="small" @click="search">查询</el-button>
          <el-button size="small" @click="reset">重置</el-button>
        </div>
        <el-button v-perm="'fin:ar:add'" type="primary" size="small" @click="dialogVisible = true">手工新增应收</el-button>
      </div>

      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column prop="billNo" label="应收单号" width="150" />
        <el-table-column prop="billDate" label="单据日期" width="105" />
        <el-table-column prop="customerName" label="客户" min-width="150" show-overflow-tooltip />
        <el-table-column prop="sourceBillNo" label="来源单号" width="140" />
        <el-table-column prop="amountWithTax" label="含税总额" width="110" align="right" />
        <el-table-column prop="settledAmount" label="已核销" width="100" align="right" />
        <el-table-column prop="balanceAmount" label="应收余额" width="110" align="right" />
        <el-table-column prop="dueDate" label="到期日" width="105" />
        <el-table-column label="状态" width="85" align="center">
          <template #default="{ row }">
            <el-tag :type="row.docStatus === 'approved' ? 'success' : 'info'" size="small">{{ row.docStatus }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="150" fixed="right" align="center">
          <template #default="{ row }">
            <el-button v-if="row.docStatus !== 'approved'" v-perm="'fin:ar:audit'" link type="success" @click="handleAudit(row)">审核</el-button>
            <el-button v-if="row.docStatus === 'approved' && !row.voucherId" v-perm="'fin:voucher:add'" link type="primary" @click="handleGenVoucher(row)">生成凭证</el-button>
            <el-tag v-else-if="row.voucherId" size="small" type="info">已制证</el-tag>
          </template>
        </el-table-column>
      </el-table>

      <div class="mt-4 flex justify-end">
        <el-pagination v-model:current-page="page" v-model:page-size="pageSize" :total="total" layout="total, prev, pager, next" size="small" @current-change="load" />
      </div>
    </el-card>

    <el-dialog v-model="dialogVisible" title="手工新增应收单" width="480px">
      <el-form label-width="95px" size="small">
        <el-form-item label="客户" required>
          <el-select v-model="form.partnerId" filterable style="width: 100%">
            <el-option v-for="c in customers" :key="c.id" :label="`${c.customerCode} ${c.customerName}`" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="单据日期"><el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" /></el-form-item>
        <el-form-item label="到期日"><el-date-picker v-model="form.dueDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" /></el-form-item>
        <el-form-item label="未税金额"><el-input-number v-model="form.amount" :precision="2" style="width: 100%" /></el-form-item>
        <el-form-item label="税额"><el-input-number v-model="form.taxAmount" :precision="2" style="width: 100%" /></el-form-item>
        <el-form-item label="含税总额" required><el-input-number v-model="form.amountWithTax" :precision="2" style="width: 100%" /></el-form-item>
        <el-form-item label="备注"><el-input v-model="form.remark" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button size="small" @click="dialogVisible = false">取消</el-button>
        <el-button size="small" type="primary" @click="handleCreate">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>
