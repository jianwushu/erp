<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '@/api'

const list = ref<any[]>([])
const drawerVisible = ref(false)
const form = reactive({
  tenantCode: '',
  tenantName: '',
  isolationMode: 'shared',
  contactName: '',
  contactPhone: ''
})

async function loadData() {
  list.value = (await api.listTenants()) || []
}

async function submitCreate() {
  if (!form.tenantCode || !form.tenantName) {
    ElMessage.warning('请填写企业编码与企业名称')
    return
  }
  await api.createTenant(form)
  ElMessage.success('租户创建成功，请点击「一键初始化」写入默认组织与超管账号')
  drawerVisible.value = false
  loadData()
}

async function handleInit(row: any) {
  const { value } = await ElMessageBox.prompt(
    `将为租户「${row.tenantName}」初始化根部门、admin 超管、5 大标准角色、常用单位、主仓库与 15 套编码规则。请设置初始 admin 密码：`,
    '一键初始化租户',
    { inputValue: 'admin123' }
  )
  await api.initTenantSeed(row.id, value)
  ElMessage.success(`租户 ${row.tenantCode} 初始化完成，可使用 admin / ${value} 登录`)
}

onMounted(loadData)
</script>

<template>
  <div class="erp-card">
    <div class="flex items-center justify-between mb-3">
      <div>
        <span class="font-medium text-slate-700">多租户控制面管理</span>
        <span class="text-xs text-slate-400 ml-2">支持共享库逻辑隔离与独立库物理隔离混合共存</span>
      </div>
      <el-button type="primary" @click="drawerVisible = true">+ 开通新租户</el-button>
    </div>

    <el-table :data="list" border stripe>
      <el-table-column prop="tenantCode" label="企业编码" width="130" />
      <el-table-column prop="tenantName" label="企业名称" min-width="180" />
      <el-table-column label="隔离模式" width="120" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="row.isolationMode === 'dedicated' ? 'warning' : 'primary'">
            {{ row.isolationMode === 'dedicated' ? '独立库' : '共享库' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="status" label="状态" width="100" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 'active' ? 'success' : 'danger'">{{ row.status }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="contactName" label="联系人" width="110" />
      <el-table-column label="操作" width="150">
        <template #default="{ row }">
          <el-button link type="primary" @click="handleInit(row)">一键初始化种子</el-button>
        </template>
      </el-table-column>
    </el-table>

    <el-drawer v-model="drawerVisible" title="开通新租户" size="420px">
      <el-form :model="form" label-width="90px">
        <el-form-item label="企业编码" required><el-input v-model="form.tenantCode" placeholder="如 acme（登录标识）" /></el-form-item>
        <el-form-item label="企业名称" required><el-input v-model="form.tenantName" /></el-form-item>
        <el-form-item label="隔离模式">
          <el-radio-group v-model="form.isolationMode">
            <el-radio value="shared">共享库 (tenant_id)</el-radio>
            <el-radio value="dedicated">独立数据库</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="联系人"><el-input v-model="form.contactName" /></el-form-item>
        <el-form-item label="联系电话"><el-input v-model="form.contactPhone" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="drawerVisible = false">取消</el-button>
        <el-button type="primary" @click="submitCreate">开通</el-button>
      </template>
    </el-drawer>
  </div>
</template>
