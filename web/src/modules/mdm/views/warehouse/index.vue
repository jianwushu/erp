<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { ImpExpDialog, ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
import { exportProvider } from '@/modules/platform/api'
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

const listColumnDefs: ColumnDef[] = [
  { key: 'whCode', label: '编码', locked: true },
  { key: 'whName', label: '仓库名称' },
  { key: 'whType', label: '类型' },
  { key: 'allowNegative', label: '负库存' },
  { key: 'enableLocation', label: '库位' },
  { key: 'isMrpIncluded', label: 'MRP' },
  { key: 'status', label: '状态' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mdm.warehouse.list', listColumnDefs)

function resetWhSearch() {
  whKeyword.value = ''
  whTypeFilter.value = ''
}

onMounted(loadWarehouses)
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    :loading="whLoading"
    :columns="listColumnDefs"
    @refresh="loadWarehouses"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="loadWarehouses">
        <el-form-item label="关键词">
          <el-input
            v-model="whKeyword"
            placeholder="仓库编码 / 名称"
            clearable
            style="width: 200px"
            @keyup.enter="loadWarehouses"
          />
        </el-form-item>
        <el-form-item label="仓库类型">
          <el-select v-model="whTypeFilter" placeholder="全部" clearable style="width: 130px">
            <el-option
              v-for="opt in WH_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="loadWarehouses">查询</el-button>
          <el-button :icon="Refresh" @click="resetWhSearch">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mdm:warehouse:add'" type="primary" :icon="Plus" @click="openCreateWh">
        新增仓库
      </el-button>
      <el-button v-perm="'mdm:warehouse:import'" :icon="Upload" @click="importVisible = true">
        导入
      </el-button>
      <el-button
        v-perm="'mdm:warehouse:export'"
        :icon="Download"
        :loading="exporting"
        @click="handleExport"
      >
        导出
      </el-button>
    </template>

    <div class="grid h-full grid-cols-1 gap-4 lg:grid-cols-12">
      <!-- 左侧：仓库列表 -->
      <div class="h-full min-h-0 lg:col-span-7">
        <el-table
          v-loading="whLoading"
          :data="filteredWarehouses"
          height="100%"
          row-key="id"
          highlight-current-row
          border
          stripe
          @current-change="handleSelectWarehouse"
        >
          <el-table-column v-if="isListColVisible('whCode')" prop="whCode" label="编码" width="110" />
          <el-table-column
            v-if="isListColVisible('whName')"
            prop="whName"
            label="仓库名称"
            min-width="140"
            show-overflow-tooltip
          />
          <el-table-column v-if="isListColVisible('whType')" label="类型" width="90" align="center">
            <template #default="{ row }">
              <el-tag :type="(whTypeMeta(row.whType).tagType || undefined) as any" size="small">
                {{ whTypeMeta(row.whType).label }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isListColVisible('allowNegative')"
            label="负库存"
            width="75"
            align="center"
          >
            <template #default="{ row }">
              <el-tag :type="row.allowNegative ? 'danger' : 'info'" size="small">
                {{ row.allowNegative ? '允许' : '禁止' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isListColVisible('enableLocation')"
            label="库位"
            width="75"
            align="center"
          >
            <template #default="{ row }">
              <el-tag :type="row.enableLocation ? 'success' : 'info'" size="small">
                {{ row.enableLocation ? '启用' : '关闭' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isListColVisible('isMrpIncluded')"
            label="MRP"
            width="75"
            align="center"
          >
            <template #default="{ row }">
              <el-tag :type="row.isMrpIncluded ? 'success' : 'info'" size="small">
                {{ row.isMrpIncluded ? '参与' : '不参与' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column v-if="isListColVisible('status')" label="状态" width="75" align="center">
            <template #default="{ row }">
              <el-tag :type="row.status === 'active' ? 'success' : 'info'" size="small">
                {{ row.status === 'active' ? '启用' : '停用' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="操作" width="110" fixed="right">
            <template #default="{ row }">
              <div class="erp-row-actions">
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
              </div>
            </template>
          </el-table-column>
        </el-table>
      </div>

      <!-- 右侧：选中仓库的库位列表 -->
      <div class="flex h-full min-h-0 flex-col rounded border border-gray-200 p-3 lg:col-span-5">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2 border-b border-gray-100 pb-2.5">
          <div class="min-w-0 truncate">
            <span class="text-sm font-medium text-gray-800">库位列表</span>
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
            :icon="Plus"
            :disabled="!selectedWh"
            @click="openCreateLoc"
          >
            新增库位
          </el-button>
        </div>

        <div class="mb-3 flex items-center gap-2">
          <el-input
            v-model="locKeyword"
            placeholder="搜索库位编码 / 名称 / 区域"
            clearable
            class="flex-1"
          />
          <el-button
            :icon="Refresh"
            :disabled="!selectedWh"
            @click="selectedWh && loadLocations(selectedWh.id)"
          >
            刷新
          </el-button>
        </div>

        <div class="min-h-0 flex-1">
          <el-empty v-if="!selectedWh" description="请点击左侧仓库查看库位" :image-size="60" />
          <el-table v-else v-loading="locLoading" :data="filteredLocations" height="100%" border stripe>
            <el-table-column prop="locCode" label="库位编码" width="110" />
            <el-table-column
              prop="locName"
              label="库位名称"
              min-width="120"
              show-overflow-tooltip
            />
            <el-table-column prop="zone" label="库区" width="85" show-overflow-tooltip />
            <el-table-column label="状态" width="75" align="center">
              <template #default="{ row }">
                <el-tag :type="row.status === 'active' ? 'success' : 'info'" size="small">
                  {{ row.status === 'active' ? '启用' : '停用' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="110" fixed="right">
              <template #default="{ row }">
                <div class="erp-row-actions">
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
                </div>
              </template>
            </el-table-column>
          </el-table>
        </div>
      </div>
    </div>

    <template #extra>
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
    </template>
  </ListPageLayout>
</template>
