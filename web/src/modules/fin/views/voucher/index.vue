<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { ImpExpDialog } from '@/erp-kit'
import { exportProvider } from '@/modules/impexp/api'
import {
  auditVoucher,
  createVoucher,
  deleteVoucher,
  getVoucher,
  listVouchers,
  unauditVoucher,
  type FinVoucher,
  type FinVoucherItem,
} from '../../api'

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  FinVoucher,
  { periodMonth: string; docStatus: string; keyword: string }
>(listVouchers, { periodMonth: '', docStatus: '', keyword: '' })

const importVisible = ref(false)
const exporting = ref(false)

const detailVisible = ref(false)
const currentVoucher = ref<FinVoucher | null>(null)

const createVisible = ref(false)
const form = reactive({
  voucherWord: '记',
  voucherDate: new Date().toISOString().slice(0, 10),
  summary: '',
  items: [
    { lineNo: 1, summary: '', accountCode: '1002', accountName: '银行存款', direction: 'debit', debitAmount: 0, creditAmount: 0 },
    { lineNo: 2, summary: '', accountCode: '1122', accountName: '应收账款', direction: 'credit', debitAmount: 0, creditAmount: 0 },
  ] as FinVoucherItem[],
})

async function openDetail(row: FinVoucher) {
  currentVoucher.value = await getVoucher(row.id)
  detailVisible.value = true
}

function addLine() {
  form.items.push({
    lineNo: form.items.length + 1,
    summary: form.summary,
    accountCode: '',
    accountName: '',
    direction: 'debit',
    debitAmount: 0,
    creditAmount: 0,
  })
}

async function handleCreate() {
  await createVoucher({
    voucherWord: form.voucherWord,
    voucherDate: form.voucherDate,
    summary: form.summary,
    items: form.items,
  })
  ElMessage.success('业务凭证已保存')
  createVisible.value = false
  await load()
}

async function handleAudit(row: FinVoucher) {
  await auditVoucher(row.id)
  ElMessage.success('已审核')
  await load()
}

async function handleUnaudit(row: FinVoucher) {
  await unauditVoucher(row.id)
  ElMessage.success('已反审核')
  await load()
}

async function handleDelete(row: FinVoucher) {
  await ElMessageBox.confirm(`确认删除凭证 ${row.billNo}？`, '提示', { type: 'warning' })
  await deleteVoucher(row.id)
  ElMessage.success('已删除')
  await load()
}

async function handleExport(providerKey: 'fin.voucher' | 'fin.voucher.kingdee' | 'fin.voucher.yonyou') {
  exporting.value = true
  try {
    const res = await exportProvider(providerKey, { ...query })
    if (res.async) ElMessage.info('导出任务已提交，请前往导入导出中心下载')
  } finally {
    exporting.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="p-4">
    <el-card shadow="never">
      <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
        <div class="flex flex-wrap items-center gap-2">
          <el-input v-model="query.periodMonth" placeholder="期间如 2026-12" clearable size="small" style="width: 130px" />
          <el-input v-model="query.keyword" placeholder="凭证号 / 来源单号 / 摘要" clearable size="small" style="width: 210px" @keyup.enter="search" />
          <el-button type="primary" size="small" @click="search">查询</el-button>
          <el-button size="small" @click="reset">重置</el-button>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <el-button v-perm="'fin:voucher:add'" type="primary" size="small" @click="createVisible = true">手工制证</el-button>
          <el-button v-perm="'fin:voucher:import'" size="small" @click="importVisible = true">导入凭证/外部号</el-button>
          <el-dropdown v-perm="'fin:voucher:export'" @command="handleExport">
            <el-button size="small" :loading="exporting">导出凭证 ▾</el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="fin.voucher">标准 Excel 格式</el-dropdown-item>
                <el-dropdown-item command="fin.voucher.kingdee">金蝶云星空导入格式</el-dropdown-item>
                <el-dropdown-item command="fin.voucher.yonyou">用友 U8 / YonSuite 格式</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </div>

      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column prop="billNo" label="凭证号" width="150" />
        <el-table-column prop="voucherWord" label="字" width="55" align="center" />
        <el-table-column prop="voucherDate" label="凭证日期" width="105" />
        <el-table-column prop="periodMonth" label="期间" width="85" />
        <el-table-column prop="sourceBillNo" label="来源单号" width="140" />
        <el-table-column prop="summary" label="摘要" min-width="180" show-overflow-tooltip />
        <el-table-column prop="totalDebit" label="借方合计" width="110" align="right" />
        <el-table-column prop="totalCredit" label="贷方合计" width="110" align="right" />
        <el-table-column prop="externalVoucherNo" label="外部总账凭证号" width="130" />
        <el-table-column prop="docStatus" label="状态" width="85" align="center" />
        <el-table-column label="操作" width="190" fixed="right" align="center">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row)">分录</el-button>
            <el-button v-if="row.docStatus !== 'approved'" v-perm="'fin:voucher:audit'" link type="success" @click="handleAudit(row)">审核</el-button>
            <el-button v-else v-perm="'fin:voucher:unaudit'" link type="warning" @click="handleUnaudit(row)">反审</el-button>
            <el-button v-if="row.docStatus !== 'approved'" v-perm="'fin:voucher:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="mt-4 flex justify-end">
        <el-pagination v-model:current-page="page" v-model:page-size="pageSize" :total="total" layout="total, prev, pager, next" size="small" @current-change="load" />
      </div>
    </el-card>

    <!-- 分录详情 -->
    <el-drawer v-model="detailVisible" :title="`业务凭证 · ${currentVoucher?.billNo || ''}`" size="780px">
      <div v-if="currentVoucher">
        <el-descriptions :column="3" border size="small" class="mb-4">
          <el-descriptions-item label="凭证字号">{{ currentVoucher.voucherWord }}-{{ currentVoucher.billNo }}</el-descriptions-item>
          <el-descriptions-item label="日期">{{ currentVoucher.voucherDate }}</el-descriptions-item>
          <el-descriptions-item label="外部凭证号">{{ currentVoucher.externalVoucherNo || '-' }}</el-descriptions-item>
          <el-descriptions-item label="借方合计">{{ currentVoucher.totalDebit }}</el-descriptions-item>
          <el-descriptions-item label="贷方合计">{{ currentVoucher.totalCredit }}</el-descriptions-item>
          <el-descriptions-item label="来源单号">{{ currentVoucher.sourceBillNo || '-' }}</el-descriptions-item>
        </el-descriptions>
        <el-table :data="currentVoucher.items || []" border size="small">
          <el-table-column prop="lineNo" label="#" width="50" align="center" />
          <el-table-column prop="summary" label="摘要" min-width="150" />
          <el-table-column prop="accountCode" label="科目编码" width="110" />
          <el-table-column prop="accountName" label="科目名称" min-width="140" />
          <el-table-column prop="debitAmount" label="借方金额" width="110" align="right" />
          <el-table-column prop="creditAmount" label="贷方金额" width="110" align="right" />
          <el-table-column prop="auxPartnerName" label="往来辅助" width="130" />
        </el-table>
      </div>
    </el-drawer>

    <!-- 手工制证 -->
    <el-dialog v-model="createVisible" title="手工新增业务凭证（强制校验借贷平衡）" width="760px">
      <el-form label-width="85px" size="small">
        <div class="grid grid-cols-3 gap-3">
          <el-form-item label="凭证字"><el-input v-model="form.voucherWord" /></el-form-item>
          <el-form-item label="日期"><el-date-picker v-model="form.voucherDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" /></el-form-item>
          <el-form-item label="摘要"><el-input v-model="form.summary" /></el-form-item>
        </div>
      </el-form>
      <div class="mb-2 flex justify-end">
        <el-button size="small" @click="addLine">+ 添加分录行</el-button>
      </div>
      <el-table :data="form.items" border size="small">
        <el-table-column label="摘要" min-width="130">
          <template #default="{ row }"><el-input v-model="row.summary" size="small" /></template>
        </el-table-column>
        <el-table-column label="科目编码" width="110">
          <template #default="{ row }"><el-input v-model="row.accountCode" size="small" /></template>
        </el-table-column>
        <el-table-column label="科目名称" width="130">
          <template #default="{ row }"><el-input v-model="row.accountName" size="small" /></template>
        </el-table-column>
        <el-table-column label="借方金额" width="120">
          <template #default="{ row }"><el-input-number v-model="row.debitAmount" :precision="2" :controls="false" size="small" style="width: 100%" /></template>
        </el-table-column>
        <el-table-column label="贷方金额" width="120">
          <template #default="{ row }"><el-input-number v-model="row.creditAmount" :precision="2" :controls="false" size="small" style="width: 100%" /></template>
        </el-table-column>
      </el-table>
      <template #footer>
        <el-button size="small" @click="createVisible = false">取消</el-button>
        <el-button size="small" type="primary" @click="handleCreate">校验并保存</el-button>
      </template>
    </el-dialog>

    <ImpExpDialog v-model="importVisible" provider-key="fin.voucher" title="导入业务凭证 / 回写外部总账凭证号" @imported="load" />
  </div>
</template>
