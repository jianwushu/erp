<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ImpExpDialog } from '@/erp-kit'
import { exportProvider } from '@/modules/impexp/api'
import {
  createLocation,
  createWarehouse,
  deleteLocation,
  deleteWarehouse,
  listLocations,
  listWarehouses,
  unwrapList,
  updateLocation,
  updateWarehouse,
  WH_TYPE_OPTIONS,
  type MdmLocation,
  type MdmWarehouse,
} from '../../api'

const whLoading = ref(false)
const whKeyword = ref('')
const whTypeFilter = ref('')
const warehouses = ref<MdmWarehouse[]>([])
const selectedWh = ref<MdmWarehouse | null>(null)
const importVisible = ref(false)
const exporting = ref(false)

const locLoading = ref(false)
const locKeyword = ref('')
const locations = ref<MdmLocation[]>([])

const whDialogVisible = ref(false)
const whSaving = ref(false)
const whIsEdit = ref(false)
const whForm = reactive({
  id: '',
  whCode: '',
  whName: '',
  whType: 'normal',
  allowNegative: false,
  enableLocation: false,
  isMrpIncluded: true,
  status: 'active',
  address: '',
  remark: '',
})

const locDialogVisible = ref(false)
const locSaving = ref(false)
const locIsEdit = ref(false)
const locForm = reactive({
  id: '',
  warehouseId: '',
  locCode: '',
  locName: '',
  zone: '',
  status: 'active',
  remark: '',
})

const filteredWarehouses = computed(() => {
  const kw = whKeyword.value.trim().toLowerCase()
  return warehouses.value.filter((w) => {
    if (whTypeFilter.value && w.whType !== whTypeFilter.value) return false
    if (!kw) return true
    return w.whCode.toLowerCase().includes(kw) || w.whName.toLowerCase().includes(kw)
  })
})

const filteredLocations = computed(() => {
  const kw = locKeyword.value.trim().toLowerCase()
  if (!kw) return locations.value
  return locations.value.filter(
    (l) =>
      l.locCode.toLowerCase().includes(kw) ||
      l.locName.toLowerCase().includes(kw) ||
      (l.zone || '').toLowerCase().includes(kw),
  )
})

function whTypeMeta(type: string) {
  return WH_TYPE_OPTIONS.find((o) => o.value === type) || { label: type, tagType: 'info' }
}

async function loadWarehouses() {
  whLoading.value = true
  try {
    warehouses.value = unwrapList(await listWarehouses())
    if (selectedWh.value) {
      const updated = warehouses.value.find((w) => w.id === selectedWh.value!.id) || null
      selectedWh.value = updated
    }
    if (!selectedWh.value && warehouses.value.length > 0) {
      selectedWh.value = warehouses.value[0]
    }
    if (selectedWh.value) {
      await loadLocations(selectedWh.value.id)
    } else {
      locations.value = []
    }
  } finally {
    whLoading.value = false
  }
}

async function loadLocations(warehouseId: string) {
  locLoading.value = true
  try {
    locations.value = unwrapList(await listLocations({ warehouseId }))
  } finally {
    locLoading.value = false
  }
}

function handleSelectWarehouse(row: MdmWarehouse | null) {
  selectedWh.value = row
  if (row) {
    loadLocations(row.id)
  } else {
    locations.value = []
  }
}

function openCreateWh() {
  whIsEdit.value = false
  Object.assign(whForm, {
    id: '',
    whCode: '',
    whName: '',
    whType: 'normal',
    allowNegative: false,
    enableLocation: false,
    isMrpIncluded: true,
    status: 'active',
    address: '',
    remark: '',
  })
  whDialogVisible.value = true
}

function openEditWh(row: MdmWarehouse) {
  whIsEdit.value = true
  Object.assign(whForm, {
    id: row.id,
    whCode: row.whCode,
    whName: row.whName,
    whType: row.whType || 'normal',
    allowNegative: !!row.allowNegative,
    enableLocation: !!row.enableLocation,
    isMrpIncluded: row.isMrpIncluded ?? true,
    status: row.status || 'active',
    address: row.address || '',
    remark: row.remark || '',
  })
  whDialogVisible.value = true
}

function onWhTypeChange(val: string) {
  if (val === 'defect') {
    whForm.isMrpIncluded = false
  }
}

async function saveWh() {
  if (!whForm.whCode.trim() || !whForm.whName.trim()) {
    ElMessage.warning('请填写仓库编码与名称')
    return
  }
  whSaving.value = true
  try {
    const payload = {
      whCode: whForm.whCode.trim(),
      whName: whForm.whName.trim(),
      whType: whForm.whType,
      allowNegative: whForm.allowNegative,
      enableLocation: whForm.enableLocation,
      isMrpIncluded: whForm.isMrpIncluded,
      status: whForm.status,
      address: whForm.address.trim(),
      remark: whForm.remark.trim(),
    }
    if (whIsEdit.value) {
      await updateWarehouse(whForm.id, payload)
      ElMessage.success('仓库已更新')
    } else {
      await createWarehouse(payload)
      ElMessage.success('仓库已创建')
    }
    whDialogVisible.value = false
    await loadWarehouses()
  } finally {
    whSaving.value = false
  }
}

async function handleDeleteWh(row: MdmWarehouse) {
  await ElMessageBox.confirm(`确认删除仓库「${row.whName}」？`, '删除确认', { type: 'warning' })
  await deleteWarehouse(row.id)
  ElMessage.success('已删除')
  if (selectedWh.value?.id === row.id) selectedWh.value = null
  await loadWarehouses()
}

function openCreateLoc() {
  if (!selectedWh.value) {
    ElMessage.warning('请先选择左侧仓库')
    return
  }
  locIsEdit.value = false
  Object.assign(locForm, {
    id: '',
    warehouseId: selectedWh.value.id,
    locCode: '',
    locName: '',
    zone: '',
    status: 'active',
    remark: '',
  })
  locDialogVisible.value = true
}

function openEditLoc(row: MdmLocation) {
  locIsEdit.value = true
  Object.assign(locForm, {
    id: row.id,
    warehouseId: row.warehouseId,
    locCode: row.locCode,
    locName: row.locName,
    zone: row.zone || '',
    status: row.status || 'active',
    remark: row.remark || '',
  })
  locDialogVisible.value = true
}

async function saveLoc() {
  if (!locForm.locCode.trim() || !locForm.locName.trim()) {
    ElMessage.warning('请填写库位编码与名称')
    return
  }
  locSaving.value = true
  try {
    const payload = {
      warehouseId: locForm.warehouseId,
      locCode: locForm.locCode.trim(),
      locName: locForm.locName.trim(),
      zone: locForm.zone.trim(),
      status: locForm.status,
      remark: locForm.remark.trim(),
    }
    if (locIsEdit.value) {
      await updateLocation(locForm.id, payload)
      ElMessage.success('库位已更新')
    } else {
      await createLocation(payload)
      ElMessage.success('库位已创建')
    }
    locDialogVisible.value = false
    if (selectedWh.value) await loadLocations(selectedWh.value.id)
  } finally {
    locSaving.value = false
  }
}

async function handleDeleteLoc(row: MdmLocation) {
  await ElMessageBox.confirm(`确认删除库位「${row.locName}」？`, '删除确认', { type: 'warning' })
  await deleteLocation(row.id)
  ElMessage.success('已删除')
  if (selectedWh.value) await loadLocations(selectedWh.value.id)
}

async function handleExport() {
  exporting.value = true
  try {
    const res = await exportProvider('mdm.warehouse', {
      keyword: whKeyword.value || undefined,
      whType: whTypeFilter.value || undefined,
    })
    if (res.async) ElMessage.info('导出任务已提交，完成后可在「附件管理」下载')
  } finally {
    exporting.value = false
  }
}

onMounted(loadWarehouses)
</script>

<template>
  <div class="p-4">
    <div class="grid grid-cols-1 gap-4 lg:grid-cols-12">
      <!-- 左侧：仓库列表 -->
      <el-card shadow="never" class="lg:col-span-7">
        <template #header>
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="font-medium">仓库档案</span>
            <div class="flex items-center gap-2">
              <el-button v-perm="'mdm:warehouse:add'" type="primary" size="small" @click="openCreateWh">
                新增仓库
              </el-button>
              <el-button v-perm="'mdm:warehouse:import'" size="small" @click="importVisible = true">
                导入
              </el-button>
              <el-button
                v-perm="'mdm:warehouse:export'"
                size="small"
                :loading="exporting"
                @click="handleExport"
              >
                导出
              </el-button>
            </div>
          </div>
        </template>

        <div class="mb-3 flex flex-wrap items-center gap-2">
          <el-input
            v-model="whKeyword"
            placeholder="搜索仓库编码 / 名称"
            clearable
            size="small"
            style="width: 200px"
          />
          <el-select
            v-model="whTypeFilter"
            placeholder="仓库类型"
            clearable
            size="small"
            style="width: 120px"
          >
            <el-option
              v-for="opt in WH_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
          <el-button size="small" @click="loadWarehouses">刷新</el-button>
        </div>

        <el-table
          v-loading="whLoading"
          :data="filteredWarehouses"
          row-key="id"
          highlight-current-row
          border
          stripe
          size="small"
          @current-change="handleSelectWarehouse"
        >
          <el-table-column prop="whCode" label="编码" width="110" />
          <el-table-column prop="whName" label="仓库名称" min-width="130" />
          <el-table-column label="类型" width="90" align="center">
            <template #default="{ row }">
              <el-tag :type="(whTypeMeta(row.whType).tagType || undefined) as any" size="small">
                {{ whTypeMeta(row.whType).label }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="负库存" width="70" align="center">
            <template #default="{ row }">
              <el-tag :type="row.allowNegative ? 'danger' : 'info'" size="small">
                {{ row.allowNegative ? '允许' : '禁止' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="库位" width="70" align="center">
            <template #default="{ row }">
              <el-tag :type="row.enableLocation ? 'success' : 'info'" size="small">
                {{ row.enableLocation ? '启用' : '关闭' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="MRP" width="70" align="center">
            <template #default="{ row }">
              <el-tag :type="row.isMrpIncluded ? 'success' : 'info'" size="small">
                {{ row.isMrpIncluded ? '参与' : '不参与' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="状态" width="70" align="center">
            <template #default="{ row }">
              <el-tag :type="row.status === 'active' ? 'success' : 'info'" size="small">
                {{ row.status === 'active' ? '启用' : '停用' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="操作" width="110" fixed="right" align="center">
            <template #default="{ row }">
              <el-button
                v-perm="'mdm:warehouse:edit'"
                link
                type="primary"
                @click.stop="openEditWh(row)"
              >
                编辑
              </el-button>
              <el-button
                v-perm="'mdm:warehouse:remove'"
                link
                type="danger"
                @click.stop="handleDeleteWh(row)"
              >
                删除
              </el-button>
            </template>
          </el-table-column>
        </el-table>
      </el-card>

      <!-- 右侧：选中仓库的库位列表 -->
      <el-card shadow="never" class="lg:col-span-5">
        <template #header>
          <div class="flex items-center justify-between gap-2">
            <div class="truncate">
              <span class="font-medium">库位列表</span>
              <span v-if="selectedWh" class="ml-2 text-xs text-gray-500">
                {{ selectedWh.whCode }} - {{ selectedWh.whName }}
                <el-tag v-if="!selectedWh.enableLocation" size="small" type="info" class="ml-1">
                  未启用库位
                </el-tag>
              </span>
            </div>
            <el-button
              v-perm="'mdm:location:add'"
              type="primary"
              size="small"
              :disabled="!selectedWh"
              @click="openCreateLoc"
            >
              新增库位
            </el-button>
          </div>
        </template>

        <div class="mb-3 flex items-center gap-2">
          <el-input
            v-model="locKeyword"
            placeholder="搜索库位编码 / 名称 / 区域"
            clearable
            size="small"
            style="width: 220px"
          />
          <el-button
            size="small"
            :disabled="!selectedWh"
            @click="selectedWh && loadLocations(selectedWh.id)"
          >
            刷新
          </el-button>
        </div>

        <el-empty v-if="!selectedWh" description="请点击左侧仓库查看库位" :image-size="60" />
        <el-table v-else v-loading="locLoading" :data="filteredLocations" border stripe size="small">
          <el-table-column prop="locCode" label="库位编码" width="110" />
          <el-table-column prop="locName" label="库位名称" min-width="110" />
          <el-table-column prop="zone" label="库区" width="85" />
          <el-table-column label="状态" width="70" align="center">
            <template #default="{ row }">
              <el-tag :type="row.status === 'active' ? 'success' : 'info'" size="small">
                {{ row.status === 'active' ? '启用' : '停用' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="操作" width="100" fixed="right" align="center">
            <template #default="{ row }">
              <el-button
                v-perm="'mdm:location:edit'"
                link
                type="primary"
                @click="openEditLoc(row)"
              >
                编辑
              </el-button>
              <el-button
                v-perm="'mdm:location:remove'"
                link
                type="danger"
                @click="handleDeleteLoc(row)"
              >
                删除
              </el-button>
            </template>
          </el-table-column>
        </el-table>
      </el-card>
    </div>

    <!-- 仓库弹窗 -->
    <el-dialog v-model="whDialogVisible" :title="whIsEdit ? '编辑仓库' : '新增仓库'" width="540px">
      <el-form label-width="100px" size="small">
        <el-form-item label="仓库编码" required>
          <el-input v-model="whForm.whCode" :disabled="whIsEdit" placeholder="如 WH-MAIN" />
        </el-form-item>
        <el-form-item label="仓库名称" required>
          <el-input v-model="whForm.whName" placeholder="如 原材料主仓" />
        </el-form-item>
        <el-form-item label="仓库类型">
          <el-select v-model="whForm.whType" style="width: 100%" @change="onWhTypeChange">
            <el-option
              v-for="opt in WH_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <div class="grid grid-cols-3 gap-2">
          <el-form-item label="允许负库存">
            <el-switch v-model="whForm.allowNegative" />
          </el-form-item>
          <el-form-item label="启用库位">
            <el-switch v-model="whForm.enableLocation" />
          </el-form-item>
          <el-form-item label="参与 MRP">
            <el-switch v-model="whForm.isMrpIncluded" />
          </el-form-item>
        </div>
        <el-form-item label="状态">
          <el-radio-group v-model="whForm.status">
            <el-radio value="active">启用</el-radio>
            <el-radio value="disabled">停用</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="仓库地址">
          <el-input v-model="whForm.address" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="whForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="whDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="whSaving" @click="saveWh">保存</el-button>
      </template>
    </el-dialog>

    <!-- 库位弹窗 -->
    <el-dialog v-model="locDialogVisible" :title="locIsEdit ? '编辑库位' : '新增库位'" width="460px">
      <el-form label-width="90px" size="small">
        <el-form-item label="所属仓库">
          <el-input :model-value="selectedWh ? `${selectedWh.whCode} - ${selectedWh.whName}` : ''" disabled />
        </el-form-item>
        <el-form-item label="库位编码" required>
          <el-input v-model="locForm.locCode" :disabled="locIsEdit" placeholder="如 A-01-01" />
        </el-form-item>
        <el-form-item label="库位名称" required>
          <el-input v-model="locForm.locName" placeholder="如 A区1排1层" />
        </el-form-item>
        <el-form-item label="所属库区">
          <el-input v-model="locForm.zone" placeholder="如 A区 / 恒温区" />
        </el-form-item>
        <el-form-item label="状态">
          <el-radio-group v-model="locForm.status">
            <el-radio value="active">启用</el-radio>
            <el-radio value="disabled">停用</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="locForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="locDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="locSaving" @click="saveLoc">保存</el-button>
      </template>
    </el-dialog>

    <ImpExpDialog
      v-model="importVisible"
      provider-key="mdm.warehouse"
      title="导入仓库档案"
      @imported="loadWarehouses"
    />
  </div>
</template>
