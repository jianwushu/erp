<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { listCustomers, listSuppliers, unwrapList, type MdmCustomer, type MdmSupplier } from '@/modules/mdm/api'
import {
  getPartnerStatement,
  listSettles,
  reverseSettle,
  type FinSettle,
  type StatementResp,
} from '../../api'

const activeTab = ref('statement')
const suppliers = ref<MdmSupplier[]>([])
const customers = ref<MdmCustomer[]>([])

const today = new Date().toISOString().slice(0, 10)
const monthStart = `${today.slice(0, 8)}01`

const query = reactive({
  partnerType: 'customer' as 'customer' | 'supplier',
  partnerId: '',
  from: monthStart,
  to: today,
})

const loading = ref(false)
const statement = ref<StatementResp | null>(null)
const settles = ref<FinSettle[]>([])

async function queryStatement() {
  if (!query.partnerId) {
    ElMessage.warning('请先选择往来伙伴')
    return
  }
  loading.value = true
  try {
    statement.value = await getPartnerStatement({ ...query })
  } finally {
    loading.value = false
  }
}

async function loadSettles() {
  const res = await listSettles({ pageSize: 100 })
  settles.value = res.list || []
}

async function handleReverse(row: FinSettle) {
  await ElMessageBox.confirm(`确认取消核销记录（${row.fundBillNo} ↔ ${row.targetBillNo}）？`, '提示', { type: 'warning' })
  await reverseSettle(row.id)
  ElMessage.success('已取消核销并恢复余额')
  await loadSettles()
}

onMounted(async () => {
  const [s, c] = await Promise.all([listSuppliers({ pageSize: 200 }), listCustomers({ pageSize: 200 })])
  suppliers.value = unwrapList(s)
  customers.value = unwrapList(c)
  await loadSettles()
})
</script>

<template>
  <div class="p-4">
    <el-card shadow="never">
      <el-tabs v-model="activeTab">
        <el-tab-pane label="往来对账单" name="statement">
          <div class="mb-4 flex flex-wrap items-center gap-2">
            <el-radio-group v-model="query.partnerType" size="small" @change="query.partnerId = ''">
              <el-radio-button value="customer">客户对账单</el-radio-button>
              <el-radio-button value="supplier">供应商对账单</el-radio-button>
            </el-radio-group>
            <el-select v-model="query.partnerId" filterable placeholder="选择伙伴" size="small" style="width: 240px">
              <template v-if="query.partnerType === 'customer'">
                <el-option v-for="c in customers" :key="c.id" :label="`${c.customerCode} ${c.customerName}`" :value="c.id" />
              </template>
              <template v-else>
                <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
              </template>
            </el-select>
            <el-date-picker v-model="query.from" type="date" value-format="YYYY-MM-DD" size="small" style="width: 135px" />
            <span>至</span>
            <el-date-picker v-model="query.to" type="date" value-format="YYYY-MM-DD" size="small" style="width: 135px" />
            <el-button type="primary" size="small" :loading="loading" @click="queryStatement">生成对账单</el-button>
          </div>

          <div v-if="statement" class="mb-4 grid grid-cols-4 gap-3">
            <el-card shadow="never" body-class="p-3">
              <div class="text-xs text-gray-500">期初余额</div>
              <div class="mt-1 text-lg font-semibold">{{ statement.openingBalance }}</div>
            </el-card>
            <el-card shadow="never" body-class="p-3">
              <div class="text-xs text-gray-500">本期增加（应收/应付）</div>
              <div class="mt-1 text-lg font-semibold text-blue-600">{{ statement.periodIncrease }}</div>
            </el-card>
            <el-card shadow="never" body-class="p-3">
              <div class="text-xs text-gray-500">本期减少（收款/付款）</div>
              <div class="mt-1 text-lg font-semibold text-green-600">{{ statement.periodDecrease }}</div>
            </el-card>
            <el-card shadow="never" body-class="p-3">
              <div class="text-xs text-gray-500">期末余额</div>
              <div class="mt-1 text-lg font-bold text-red-600">{{ statement.closingBalance }}</div>
            </el-card>
          </div>

          <el-table :data="statement?.lines || []" border stripe size="small">
            <el-table-column prop="date" label="日期" width="110" />
            <el-table-column prop="billNo" label="单据号" width="150" />
            <el-table-column prop="sourceBillNo" label="来源业务单号" width="150" />
            <el-table-column prop="summary" label="摘要" min-width="140" />
            <el-table-column prop="increaseAmount" label="本期增加" width="120" align="right" />
            <el-table-column prop="decreaseAmount" label="本期减少" width="120" align="right" />
            <el-table-column prop="runningBalance" label="累计余额" width="120" align="right" />
          </el-table>
        </el-tab-pane>

        <el-tab-pane label="核销流水记录" name="settles">
          <el-table :data="settles" border stripe size="small">
            <el-table-column prop="settleDate" label="核销日期" width="110" />
            <el-table-column prop="direction" label="方向" width="75" align="center" />
            <el-table-column prop="fundBillNo" label="收/付款单号" width="155" />
            <el-table-column prop="targetBillNo" label="应收/应付单号" width="155" />
            <el-table-column prop="settleAmount" label="核销金额" width="115" align="right" />
            <el-table-column label="状态" width="90" align="center">
              <template #default="{ row }">
                <el-tag :type="row.isReversed ? 'info' : 'success'" size="small">{{ row.isReversed ? '已取消' : '已生效' }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="100" align="center">
              <template #default="{ row }">
                <el-button v-if="!row.isReversed" v-perm="'fin:settle:execute'" link type="danger" @click="handleReverse(row)">取消核销</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>
      </el-tabs>
    </el-card>
  </div>
</template>
