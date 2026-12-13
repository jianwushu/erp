<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { formatDateTime } from '@/utils/time'
import {
  closePeriod,
  initYearPeriods,
  listPeriods,
  reopenPeriod,
  type BillPeriod,
} from '../api'

const loading = ref(false)
const year = ref(new Date().getFullYear())
const rows = ref<BillPeriod[]>([])

async function load() {
  loading.value = true
  try {
    rows.value = await listPeriods(year.value)
  } finally {
    loading.value = false
  }
}

async function handleInit() {
  await ElMessageBox.confirm(`确认为 ${year.value} 年度初始化 1~12 月会计期间？`, '初始化期间')
  rows.value = await initYearPeriods(year.value)
  ElMessage.success(`${year.value} 年度会计期间已初始化`)
}

async function handleClose(row: BillPeriod, domain: 'inv' | 'fin') {
  const label = domain === 'inv' ? '库存' : '财务'
  await ElMessageBox.confirm(
    `确认对 ${row.year}-${String(row.month).padStart(2, '0')} 执行「${label}关账」？关账后该期间单据将禁止过账或反审核。`,
    `${label}关账`,
  )
  await closePeriod(row.id, domain)
  ElMessage.success(`${label}关账成功`)
  await load()
}

async function handleReopen(row: BillPeriod, domain: 'inv' | 'fin') {
  const label = domain === 'inv' ? '库存' : '财务'
  await ElMessageBox.confirm(
    `确认对 ${row.year}-${String(row.month).padStart(2, '0')} 执行「${label}反关账」？`,
    `${label}反关账`,
  )
  await reopenPeriod(row.id, domain)
  ElMessage.success(`${label}反关账成功`)
  await load()
}

onMounted(load)
</script>

<template>
  <div class="p-4">
    <el-card shadow="never">
      <div class="mb-4 flex items-center justify-between gap-3">
        <div class="flex items-center gap-2">
          <el-input-number v-model="year" :min="2020" :max="2099" style="width: 130px" @change="load" />
          <el-button type="primary" @click="load">查询</el-button>
        </div>
        <el-button v-perm="'bill:period:add'" type="primary" @click="handleInit">
          初始化 {{ year }} 年度期间
        </el-button>
      </div>

      <el-table v-loading="loading" :data="rows" border stripe size="small">
        <el-table-column label="会计期间" width="120" align="center">
          <template #default="{ row }">{{ row.year }}-{{ String(row.month).padStart(2, '0') }}</template>
        </el-table-column>
        <el-table-column label="库存期间状态" width="130" align="center">
          <template #default="{ row }">
            <el-tag :type="row.invStatus === 'closed' ? 'danger' : 'success'" size="small">
              {{ row.invStatus === 'closed' ? '已关账' : '开放' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="库存关账时间" width="170">
          <template #default="{ row }">{{ row.invClosedAt ? formatDateTime(row.invClosedAt) : '-' }}</template>
        </el-table-column>
        <el-table-column label="财务期间状态" width="130" align="center">
          <template #default="{ row }">
            <el-tag :type="row.finStatus === 'closed' ? 'danger' : 'success'" size="small">
              {{ row.finStatus === 'closed' ? '已关账' : '开放' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="财务关账时间" width="170">
          <template #default="{ row }">{{ row.finClosedAt ? formatDateTime(row.finClosedAt) : '-' }}</template>
        </el-table-column>
        <el-table-column label="操作" min-width="240" fixed="right">
          <template #default="{ row }">
            <el-button
              v-if="row.invStatus === 'open'"
              v-perm="'bill:period:close'"
              link
              type="warning"
              @click="handleClose(row, 'inv')"
            >
              库存关账
            </el-button>
            <el-button
              v-else
              v-perm="'bill:period:reopen'"
              link
              type="primary"
              @click="handleReopen(row, 'inv')"
            >
              库存反关账
            </el-button>
            <el-button
              v-if="row.finStatus === 'open'"
              v-perm="'bill:period:close'"
              link
              type="warning"
              @click="handleClose(row, 'fin')"
            >
              财务关账
            </el-button>
            <el-button
              v-else
              v-perm="'bill:period:reopen'"
              link
              type="primary"
              @click="handleReopen(row, 'fin')"
            >
              财务反关账
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>
