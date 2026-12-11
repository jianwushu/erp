<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { api } from '@/api'
import { useAuthStore } from '@/stores/auth'

const authStore = useAuthStore()
const loading = ref(false)
const list = ref<any[]>([])
const query = reactive({ page: 1, pageSize: 30, keyword: '' })

async function loadData() {
  loading.value = true
  try {
    const res = await api.listLedgers(query)
    list.value = res?.list || []
  } finally {
    loading.value = false
  }
}

onMounted(loadData)
</script>

<template>
  <div class="erp-card">
    <div class="flex items-center justify-between mb-3">
      <div class="flex gap-2">
        <el-input v-model="query.keyword" placeholder="搜索来源单号 / 流水号" clearable class="!w-64" @keyup.enter="loadData" />
        <el-button type="primary" plain @click="loadData">查询</el-button>
      </div>
      <el-tag type="info" effect="plain">不可变台账（Append-Only 单一事实来源）</el-tag>
    </div>

    <el-table data-tour="ledger-table" :data="list" v-loading="loading" border stripe>
      <el-table-column prop="ledgerNo" label="流水号" width="180" />
      <el-table-column prop="bizType" label="业务类型" width="110" />
      <el-table-column prop="bizNo" label="来源单号" width="170" />
      <el-table-column label="方向" width="75" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="row.direction === 'in' ? 'success' : 'warning'">
            {{ row.direction === 'in' ? '入库' : '出库' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="beforeQty" label="变动前" width="100" align="right" />
      <el-table-column prop="changeQty" label="变动数量" width="110" align="right">
        <template #default="{ row }">
          <span :class="row.direction === 'in' ? 'text-emerald-600 font-bold' : 'text-amber-600 font-bold'">
            {{ row.changeQty }}
          </span>
        </template>
      </el-table-column>
      <el-table-column prop="afterQty" label="结存数量" width="100" align="right" />
      <el-table-column v-if="authStore.fieldPerms.invCost" prop="unitCost" label="单位成本" width="110" align="right" />
      <el-table-column v-if="authStore.fieldPerms.invCost" prop="totalCost" label="成本总额" width="110" align="right" />
      <el-table-column prop="postedBy" label="过账人" width="100" />
      <el-table-column prop="postedAt" label="过账时间" min-width="170" />
    </el-table>
  </div>
</template>
