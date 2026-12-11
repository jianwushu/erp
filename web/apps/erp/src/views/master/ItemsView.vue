<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '@/api'
import { useAuthStore } from '@/stores/auth'

const authStore = useAuthStore()
const loading = ref(false)
const list = ref<any[]>([])
const total = ref(0)
const units = ref<any[]>([])
const query = reactive({ page: 1, pageSize: 20, keyword: '' })

const itemTypeOptions = [
  { value: 'goods', label: '商品 / 成品', tag: 'primary' },
  { value: 'raw', label: '原材料', tag: 'success' },
  { value: 'semi', label: '半成品', tag: 'warning' },
  { value: 'service', label: '服务', tag: 'info' }
] as const

function itemTypeMeta(t: string) {
  return itemTypeOptions.find((o) => o.value === t) || { value: t, label: t || '-', tag: 'info' }
}

const drawerVisible = ref(false)
const editingId = ref<string | null>(null)
const form = reactive({
  itemCode: '',
  itemName: '',
  spec: '',
  barcode: '',
  itemType: 'goods',
  baseUnitId: '',
  trackMode: 'none',
  minStock: '0',
  refPurPrice: '0',
  refSalPrice: '0',
  defaultTaxRate: '13'
})

async function loadData() {
  loading.value = true
  try {
    const res = await api.listItems(query)
    list.value = res?.list || []
    total.value = res?.total || 0
  } finally {
    loading.value = false
  }
}

async function openCreate() {
  if (units.value.length === 0) {
    units.value = (await api.listUnits()) || []
  }
  editingId.value = null
  Object.assign(form, {
    itemCode: '',
    itemName: '',
    spec: '',
    barcode: '',
    itemType: 'goods',
    baseUnitId: units.value[0]?.id || '',
    trackMode: 'none',
    minStock: '0',
    refPurPrice: '0',
    refSalPrice: '0',
    defaultTaxRate: '13'
  })
  drawerVisible.value = true
}

async function openEdit(row: any) {
  if (units.value.length === 0) {
    units.value = (await api.listUnits()) || []
  }
  editingId.value = row.id
  Object.assign(form, {
    itemCode: row.itemCode || '',
    itemName: row.itemName || '',
    spec: row.spec || '',
    barcode: row.barcode || '',
    itemType: row.itemType || 'goods',
    baseUnitId: row.baseUnitId || '',
    trackMode: row.trackMode || 'none',
    minStock: String(row.minStock ?? '0'),
    refPurPrice: String(row.refPurPrice ?? '0'),
    refSalPrice: String(row.refSalPrice ?? '0'),
    defaultTaxRate: String(row.defaultTaxRate ?? '13')
  })
  drawerVisible.value = true
}

async function submitForm() {
  if (!form.itemCode || !form.itemName || !form.baseUnitId) {
    ElMessage.warning('请填写物料编码、名称与基本单位')
    return
  }
  if (editingId.value) {
    await api.updateItem(editingId.value, {
      itemName: form.itemName,
      spec: form.spec,
      barcode: form.barcode,
      itemType: form.itemType,
      trackMode: form.trackMode,
      minStock: form.minStock,
      refPurPrice: form.refPurPrice,
      refSalPrice: form.refSalPrice,
      defaultTaxRate: form.defaultTaxRate
    })
    ElMessage.success('物料更新成功')
  } else {
    await api.createItem(form)
    ElMessage.success('物料创建成功')
  }
  drawerVisible.value = false
  loadData()
}

onMounted(loadData)
</script>

<template>
  <div class="erp-card">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
      <div class="flex gap-2">
        <el-input v-model="query.keyword" placeholder="编码 / 名称 / 规格 / 条码" clearable class="!w-64" @keyup.enter="loadData" />
        <el-button type="primary" plain @click="loadData">查询</el-button>
      </div>
      <el-button v-permission="'scm:item:add'" data-tour="item-btn-create" type="primary" @click="openCreate">+ 新建物料</el-button>
    </div>

    <el-table :data="list" v-loading="loading" border stripe>
      <el-table-column prop="itemCode" label="物料编码" width="140" />
      <el-table-column prop="itemName" label="物料名称" min-width="180" />
      <el-table-column prop="spec" label="规格型号" width="140" />
      <el-table-column prop="itemType" label="类型" width="110">
        <template #default="{ row }">
          <el-tag size="small" :type="itemTypeMeta(row.itemType).tag as any">
            {{ itemTypeMeta(row.itemType).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="trackMode" label="追溯模式" width="100">
        <template #default="{ row }">
          <el-tag size="small" :type="row.trackMode === 'none' ? 'info' : 'warning'">
            {{ row.trackMode === 'batch' ? '批次' : row.trackMode === 'serial' ? '序列号' : '普通' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="minStock" label="安全库存下限" width="110" align="right" />
      <el-table-column v-if="authStore.fieldPerms.purPrice" prop="refPurPrice" label="参考采购价" width="110" align="right" />
      <el-table-column v-if="authStore.fieldPerms.salPrice" prop="refSalPrice" label="参考销售价" width="110" align="right" />
      <el-table-column prop="defaultTaxRate" label="税率(%)" width="85" align="right" />
      <el-table-column label="操作" width="90" fixed="right">
        <template #default="{ row }">
          <el-button v-permission="'scm:item:add'" link type="primary" @click="openEdit(row)">编辑</el-button>
        </template>
      </el-table-column>
    </el-table>

    <div class="flex justify-end mt-3">
      <el-pagination
        v-model:current-page="query.page"
        v-model:page-size="query.pageSize"
        :total="total"
        layout="total, prev, pager, next"
        @current-change="loadData"
      />
    </div>

    <el-drawer v-model="drawerVisible" :title="editingId ? '编辑物料 / SKU' : '新建物料 / SKU'" size="480px">
      <el-form :model="form" label-width="100px">
        <el-form-item label="物料编码" required><el-input v-model="form.itemCode" :disabled="!!editingId" placeholder="如 MAT-001" /></el-form-item>
        <el-form-item label="物料名称" required><el-input v-model="form.itemName" /></el-form-item>
        <el-form-item label="物料类型" required>
          <el-select v-model="form.itemType" class="w-full">
            <el-option v-for="opt in itemTypeOptions" :key="opt.value" :label="opt.label" :value="opt.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="规格型号"><el-input v-model="form.spec" /></el-form-item>
        <el-form-item label="条形码"><el-input v-model="form.barcode" /></el-form-item>
        <el-form-item label="基本单位" required>
          <el-select v-model="form.baseUnitId" :disabled="!!editingId" class="w-full">
            <el-option v-for="u in units" :key="u.id" :label="`${u.unitName} (${u.unitCode})`" :value="u.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="追溯模式">
          <el-radio-group v-model="form.trackMode">
            <el-radio value="none">普通</el-radio>
            <el-radio value="batch">批次管理</el-radio>
            <el-radio value="serial">序列号 SN</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="安全库存下限"><el-input v-model="form.minStock" /></el-form-item>
        <el-form-item label="参考采购价"><el-input v-model="form.refPurPrice" /></el-form-item>
        <el-form-item label="参考销售价"><el-input v-model="form.refSalPrice" /></el-form-item>
        <el-form-item label="默认税率(%)"><el-input v-model="form.defaultTaxRate" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="drawerVisible = false">取消</el-button>
        <el-button type="primary" @click="submitForm">保存</el-button>
      </template>
    </el-drawer>
  </div>
</template>
