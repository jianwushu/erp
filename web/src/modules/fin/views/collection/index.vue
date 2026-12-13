<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { listCustomers, unwrapList, type MdmCustomer } from '@/modules/mdm/api'
import {
  auditCollection,
  createCollection,
  deleteCollection,
  executeSettle,
  generateVoucher,
  listCollections,
  unauditCollection,
  type FinCollection,
} from '../../api'

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  FinCollection,
  { docStatus: string; onlyOpen: boolean }
>(listCollections, { docStatus: '', onlyOpen: false })

const customers = ref<MdmCustomer[]>([])
const dialogVisible = ref(false)
const form = reactive({
  partnerId: '',
  billDate: new Date().toISOString().slice(0, 10),
  fundType: 'normal',
  payMethod: 'bank_transfer',
  bankAccount: '',
  amount: 0,
  remark: '',
})

async function handleCreate() {
  if (!form.partnerId || form.amount <= 0) {
    ElMessage.warning('请选择客户并填写正数收款金额')
    return
  }
  await createCollection({ ...form })
  ElMessage.success('收款单已创建')
  dialogVisible.value = false
  await load()
}

async function handleAudit(row: FinCollection) {
  await auditCollection(row.id)
  ElMessage.success('已审核')
  await load()
}

async function handleUnaudit(row: FinCollection) {
  await unauditCollection(row.id)
  ElMessage.success('已反审核')
  await load()
}

async function handleDelete(row: FinCollection) {
  await ElMessageBox.confirm(`确认删除收款单 ${row.billNo}？`, '提示', { type: 'warning' })
  await deleteCollection(row.id)
  ElMessage.success('已删除')
  await load()
}

async function handleAutoFIFO(row: FinCollection) {
  const res = await executeSettle({ direction: 'ar', fundBillId: row.id, autoFifo: true })
  ElMessage.success(`已自动 FIFO 核销 ${res.length} 笔应收单`)
  await load()
}

async function handleGenVoucher(row: FinCollection) {
  const v = await generateVoucher({ sourceBillType: 'fin_collection', sourceBillId: row.id })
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
        <div class="flex items-center gap-2">
          <el-checkbox v-model="query.onlyOpen" @change="search">仅看未核销完</el-checkbox>
          <el-button type="primary" size="small" @click="search">查询</el-button>
          <el-button size="small" @click="reset">重置</el-button>
        </div>
        <el-button v-perm="'fin:collection:add'" type="primary" size="small" @click="dialogVisible = true">新增收款单</el-button>
      </div>

      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column prop="billNo" label="收款单号" width="150" />
        <el-table-column prop="billDate" label="日期" width="105" />
        <el-table-column prop="customerName" label="客户" min-width="150" show-overflow-tooltip />
        <el-table-column prop="collectType" label="类型" width="85" />
        <el-table-column prop="payMethod" label="结算方式" width="105" />
        <el-table-column prop="amount" label="收款金额" width="110" align="right" />
        <el-table-column prop="settledAmount" label="已核销" width="100" align="right" />
        <el-table-column prop="unsettledAmount" label="未核销余额" width="110" align="right" />
        <el-table-column prop="docStatus" label="状态" width="85" align="center" />
        <el-table-column label="操作" width="240" fixed="right" align="center">
          <template #default="{ row }">
            <el-button v-if="row.docStatus !== 'approved'" v-perm="'fin:collection:audit'" link type="success" @click="handleAudit(row)">审核</el-button>
            <el-button v-if="row.docStatus === 'approved' && Number(row.unsettledAmount) > 0" v-perm="'fin:settle:execute'" link type="primary" @click="handleAutoFIFO(row)">自动核销</el-button>
            <el-button v-if="row.docStatus === 'approved' && !row.voucherId" v-perm="'fin:voucher:add'" link type="primary" @click="handleGenVoucher(row)">制证</el-button>
            <el-button v-if="row.docStatus === 'approved' && Number(row.settledAmount) === 0" v-perm="'fin:collection:unaudit'" link type="warning" @click="handleUnaudit(row)">反审</el-button>
            <el-button v-if="row.docStatus !== 'approved'" v-perm="'fin:collection:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="mt-4 flex justify-end">
        <el-pagination v-model:current-page="page" v-model:page-size="pageSize" :total="total" layout="total, prev, pager, next" size="small" @current-change="load" />
      </div>
    </el-card>

    <el-dialog v-model="dialogVisible" title="新增收款单" width="480px">
      <el-form label-width="95px" size="small">
        <el-form-item label="客户" required>
          <el-select v-model="form.partnerId" filterable style="width: 100%">
            <el-option v-for="c in customers" :key="c.id" :label="`${c.customerCode} ${c.customerName}`" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="收款日期"><el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" /></el-form-item>
        <el-form-item label="收款类型">
          <el-radio-group v-model="form.fundType">
            <el-radio value="normal">货款回收</el-radio>
            <el-radio value="precollect">预收款</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="收款金额" required><el-input-number v-model="form.amount" :min="0.01" :precision="2" style="width: 100%" /></el-form-item>
        <el-form-item label="银行账户"><el-input v-model="form.bankAccount" /></el-form-item>
        <el-form-item label="备注"><el-input v-model="form.remark" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button size="small" @click="dialogVisible = false">取消</el-button>
        <el-button size="small" type="primary" @click="handleCreate">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>
