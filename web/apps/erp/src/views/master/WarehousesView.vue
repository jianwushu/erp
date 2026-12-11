<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '@/api'

const list = ref<any[]>([])
const drawerVisible = ref(false)
const form = reactive({
  whCode: '',
  whName: '',
  whType: 'normal',
  allowNegative: false,
  enableLocation: false,
  address: ''
})

async function loadData() {
  list.value = (await api.listWarehouses()) || []
}

async function submitCreate() {
  if (!form.whCode || !form.whName) {
    ElMessage.warning('请填写仓库编码与名称')
    return
  }
  await api.createWarehouse(form)
  ElMessage.success('仓库创建成功')
  drawerVisible.value = false
  loadData()
}

onMounted(loadData)
</script>

<template>
  <div class="erp-card">
    <div class="flex justify-between items-center mb-3">
      <span class="font-medium text-slate-700">仓库档案</span>
      <el-button type="primary" @click="drawerVisible = true">+ 新建仓库</el-button>
    </div>

    <el-table :data="list" border stripe>
      <el-table-column prop="whCode" label="仓库编码" width="140" />
      <el-table-column prop="whName" label="仓库名称" min-width="180" />
      <el-table-column prop="whType" label="类型" width="100" />
      <el-table-column label="允许负库存" width="110" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="row.allowNegative ? 'danger' : 'success'">
            {{ row.allowNegative ? '允许' : '禁止' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="启用库位" width="100" align="center">
        <template #default="{ row }">{{ row.enableLocation ? '是' : '否' }}</template>
      </el-table-column>
      <el-table-column prop="address" label="地址" min-width="200" />
    </el-table>

    <el-drawer v-model="drawerVisible" title="新建仓库" size="420px">
      <el-form :model="form" label-width="100px">
        <el-form-item label="仓库编码" required><el-input v-model="form.whCode" /></el-form-item>
        <el-form-item label="仓库名称" required><el-input v-model="form.whName" /></el-form-item>
        <el-form-item label="仓库类型">
          <el-select v-model="form.whType" class="w-full">
            <el-option label="正常仓" value="normal" />
            <el-option label="残次品仓" value="defect" />
            <el-option label="虚拟/直发仓" value="virtual" />
          </el-select>
        </el-form-item>
        <el-form-item label="允许负库存"><el-switch v-model="form.allowNegative" /></el-form-item>
        <el-form-item label="启用库位"><el-switch v-model="form.enableLocation" /></el-form-item>
        <el-form-item label="地址"><el-input v-model="form.address" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="drawerVisible = false">取消</el-button>
        <el-button type="primary" @click="submitCreate">保存</el-button>
      </template>
    </el-drawer>
  </div>
</template>
