<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '@/api'

const tab = ref<'supplier' | 'customer'>('supplier')
const suppliers = ref<any[]>([])
const customers = ref<any[]>([])
const drawerVisible = ref(false)

const form = reactive({
  code: '',
  name: '',
  contactName: '',
  phone: '',
  address: ''
})

async function loadData() {
  const [s, c] = await Promise.all([api.listSuppliers(), api.listCustomers()])
  suppliers.value = s?.list || []
  customers.value = c?.list || []
}

function openCreate() {
  Object.assign(form, { code: '', name: '', contactName: '', phone: '', address: '' })
  drawerVisible.value = true
}

async function submitCreate() {
  if (!form.code || !form.name) {
    ElMessage.warning('请填写编码与名称')
    return
  }
  if (tab.value === 'supplier') {
    await api.createSupplier({
      supplierCode: form.code,
      supplierName: form.name,
      contactName: form.contactName,
      phone: form.phone,
      address: form.address
    })
  } else {
    await api.createCustomer({
      customerCode: form.code,
      customerName: form.name,
      contactName: form.contactName,
      phone: form.phone
    })
  }
  ElMessage.success('保存成功')
  drawerVisible.value = false
  loadData()
}

onMounted(loadData)
</script>

<template>
  <div class="erp-card">
    <div class="flex items-center justify-between mb-3">
      <el-radio-group v-model="tab">
        <el-radio-button value="supplier">供应商档案</el-radio-button>
        <el-radio-button value="customer">客户档案</el-radio-button>
      </el-radio-group>
      <el-button type="primary" @click="openCreate">+ 新建{{ tab === 'supplier' ? '供应商' : '客户' }}</el-button>
    </div>

    <el-table v-if="tab === 'supplier'" :data="suppliers" border stripe>
      <el-table-column prop="supplierCode" label="供应商编码" width="140" />
      <el-table-column prop="supplierName" label="供应商名称" min-width="200" />
      <el-table-column prop="contactName" label="联系人" width="120" />
      <el-table-column prop="phone" label="联系电话" width="140" />
      <el-table-column prop="defaultTaxRate" label="默认税率(%)" width="110" align="right" />
    </el-table>

    <el-table v-else :data="customers" border stripe>
      <el-table-column prop="customerCode" label="客户编码" width="140" />
      <el-table-column prop="customerName" label="客户名称" min-width="200" />
      <el-table-column prop="contactName" label="联系人" width="120" />
      <el-table-column prop="phone" label="联系电话" width="140" />
      <el-table-column prop="creditLimit" label="信用额度" width="120" align="right" />
    </el-table>

    <el-drawer v-model="drawerVisible" :title="`新建${tab === 'supplier' ? '供应商' : '客户'}`" size="420px">
      <el-form :model="form" label-width="90px">
        <el-form-item label="编码" required><el-input v-model="form.code" /></el-form-item>
        <el-form-item label="名称" required><el-input v-model="form.name" /></el-form-item>
        <el-form-item label="联系人"><el-input v-model="form.contactName" /></el-form-item>
        <el-form-item label="联系电话"><el-input v-model="form.phone" /></el-form-item>
        <el-form-item v-if="tab === 'supplier'" label="地址"><el-input v-model="form.address" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="drawerVisible = false">取消</el-button>
        <el-button type="primary" @click="submitCreate">保存</el-button>
      </template>
    </el-drawer>
  </div>
</template>
