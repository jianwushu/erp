<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '@/api'

const tab = ref<'rules' | 'users'>('rules')
const rules = ref<any[]>([])
const users = ref<any[]>([])

async function loadData() {
  const [r, u] = await Promise.all([api.listCodeRules(), api.listUsers()])
  rules.value = r || []
  users.value = u?.list || []
}

function previewRule(r: any) {
  const datePart = r.dateFormat === 'YYYYMMDD' ? '20261210' : r.dateFormat === 'YYYYMM' ? '202612' : ''
  const seq = '1'.padStart(r.seqLength || 4, '0')
  return datePart ? `${r.prefix}${r.separator}${datePart}${r.separator}${seq}` : `${r.prefix}${r.separator}${seq}`
}

onMounted(loadData)
</script>

<template>
  <div class="erp-card">
    <el-radio-group v-model="tab" class="mb-3">
      <el-radio-button value="rules">单据编码规则</el-radio-button>
      <el-radio-button value="users">租户账号管理</el-radio-button>
    </el-radio-group>

    <el-table v-if="tab === 'rules'" :data="rules" border stripe>
      <el-table-column prop="ruleCode" label="规则代码" width="110" />
      <el-table-column prop="ruleName" label="单据名称" width="160" />
      <el-table-column prop="prefix" label="前缀" width="90" />
      <el-table-column prop="dateFormat" label="日期格式" width="120" />
      <el-table-column prop="seqLength" label="流水位数" width="90" align="center" />
      <el-table-column label="生成单号示例" min-width="180">
        <template #default="{ row }">
          <el-tag type="info" effect="plain">{{ previewRule(row) }}</el-tag>
        </template>
      </el-table-column>
    </el-table>

    <el-table v-else :data="users" border stripe>
      <el-table-column prop="username" label="账号" width="140" />
      <el-table-column prop="nickname" label="姓名" width="140" />
      <el-table-column label="租户超管" width="100" align="center">
        <template #default="{ row }">{{ row.isTenantAdmin ? '是' : '否' }}</template>
      </el-table-column>
      <el-table-column prop="lastLoginAt" label="最近登录时间" min-width="180" />
    </el-table>
  </div>
</template>
