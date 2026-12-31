<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useTable } from '@/kernel/composables/useTable'
import { DictTag } from '@/kernel'
import { ListPageLayout } from '@/kit'
import { listPrintBizTypes, listPrintLogs, type PrintBizMeta, type PrintLogItem } from '@/modules/print/api'

const bizTypes = ref<PrintBizMeta[]>([])

const { query, list, total, loading, load, search, reset } = useTable<PrintLogItem>(
  (params) => listPrintLogs(params),
  {
    bizType: '',
    bizNo: '',
    printMode: '',
  },
)

onMounted(async () => {
  try {
    bizTypes.value = await listPrintBizTypes()
  } catch {
    bizTypes.value = []
  }
  load()
})
</script>

<template>
  <ListPageLayout
    v-model:page="query.page"
    v-model:page-size="query.pageSize"
    :total="total"
    @page-change="load"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item label="业务类型">
          <el-select v-model="query.bizType" clearable filterable placeholder="全部业务" style="width: 170px">
            <el-option v-for="b in bizTypes" :key="b.bizType" :label="b.name" :value="b.bizType" />
          </el-select>
        </el-form-item>
        <el-form-item label="业务单号">
          <el-input v-model="query.bizNo" clearable placeholder="输入单号/编码搜索" style="width: 180px" />
        </el-form-item>
        <el-form-item label="输出方式">
          <el-select v-model="query.printMode" clearable placeholder="全部方式" style="width: 140px">
            <el-option label="浏览器打印" value="browser" />
            <el-option label="静默客户端" value="client" />
            <el-option label="导出 PDF" value="pdf" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <el-table v-loading="loading" :data="list" border stripe height="100%">
      <el-table-column prop="bizName" label="业务类型" min-width="120">
        <template #default="{ row }">{{ row.bizName || row.bizType }}</template>
      </el-table-column>
      <el-table-column prop="bizNo" label="单据号/编码" min-width="150" show-overflow-tooltip />
      <el-table-column prop="templateName" label="使用模板" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">
          {{ row.templateName }}
          <el-tag size="small" type="info" class="ml-1">v{{ row.templateVersion }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="copies" label="份数" width="80" align="center" />
      <el-table-column prop="printMode" label="输出方式" width="120" align="center">
        <template #default="{ row }">
          <DictTag code="print_mode" :value="row.printMode" />
        </template>
      </el-table-column>
      <el-table-column prop="printerName" label="打印机" min-width="140" show-overflow-tooltip>
        <template #default="{ row }">{{ row.printerName || '-' }}</template>
      </el-table-column>
      <el-table-column prop="operatorName" label="操作人" width="110" />
      <el-table-column prop="printedAt" label="打印时间" width="175" />
    </el-table>
  </ListPageLayout>
</template>
