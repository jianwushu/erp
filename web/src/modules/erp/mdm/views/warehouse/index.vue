<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { FieldLabel, ImpExpDialog, ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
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
} from '@/modules/erp/mdm/api'

const { t } = useI18n()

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
  if (!hasPerm('mdm:location:list')) {
    locations.value = []
    return
  }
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
    status: row.status || 'active',
    address: row.address || '',
    remark: row.remark || '',
  })
  whDialogVisible.value = true
}

async function saveWh() {
  if (!whForm.whCode.trim() || !whForm.whName.trim()) {
    ElMessage.warning(t('mdm.warehouse.whRequiredMsg'))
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
      status: whForm.status,
      address: whForm.address.trim(),
      remark: whForm.remark.trim(),
    }
    if (whIsEdit.value) {
      await updateWarehouse(whForm.id, payload)
      ElMessage.success(t('mdm.warehouse.whUpdated'))
    } else {
      await createWarehouse(payload)
      ElMessage.success(t('mdm.warehouse.whCreated'))
    }
    whDialogVisible.value = false
    await loadWarehouses()
  } finally {
    whSaving.value = false
  }
}

async function handleDeleteWh(row: MdmWarehouse) {
  await ElMessageBox.confirm(t('mdm.warehouse.whDeleteConfirm', { name: row.whName }), t('mdm.common.deleteConfirmTitle'), { type: 'warning' })
  await deleteWarehouse(row.id)
  ElMessage.success(t('mdm.common.deleted'))
  if (selectedWh.value?.id === row.id) selectedWh.value = null
  await loadWarehouses()
}

function openCreateLoc() {
  if (!selectedWh.value) {
    ElMessage.warning(t('mdm.warehouse.selectWhFirstMsg'))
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
    ElMessage.warning(t('mdm.warehouse.locRequiredMsg'))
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
      ElMessage.success(t('mdm.warehouse.locUpdated'))
    } else {
      await createLocation(payload)
      ElMessage.success(t('mdm.warehouse.locCreated'))
    }
    locDialogVisible.value = false
    if (selectedWh.value) await loadLocations(selectedWh.value.id)
  } finally {
    locSaving.value = false
  }
}

async function handleDeleteLoc(row: MdmLocation) {
  await ElMessageBox.confirm(t('mdm.warehouse.locDeleteConfirm', { name: row.locName }), t('mdm.common.deleteConfirmTitle'), { type: 'warning' })
  await deleteLocation(row.id)
  ElMessage.success(t('mdm.common.deleted'))
  if (selectedWh.value) await loadLocations(selectedWh.value.id)
}

async function handleExport() {
  exporting.value = true
  try {
    const res = await exportProvider('mdm.warehouse', {
      keyword: whKeyword.value || undefined,
      whType: whTypeFilter.value || undefined,
    })
    if (res.async) ElMessage.info(t('mdm.common.exportSubmitted'))
  } finally {
    exporting.value = false
  }
}

const listColumnDefs: ColumnDef[] = [
  { key: 'whCode', get label() { return t('mdm.common.code') }, locked: true },
  { key: 'whName', get label() { return t('mdm.warehouse.whName') } },
  { key: 'whType', get label() { return t('mdm.warehouse.typeShort') } },
  { key: 'allowNegative', get label() { return t('mdm.warehouse.allowNegativeShort') } },
  { key: 'enableLocation', get label() { return t('mdm.warehouse.locationShort') } },
  { key: 'status', get label() { return t('mdm.common.status') } },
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
        <el-form-item :label="t('mdm.common.keyword')">
          <el-input
            v-model="whKeyword"
            :placeholder="t('mdm.warehouse.keywordPlaceholder')"
            clearable
            style="width: 200px"
            @keyup.enter="loadWarehouses"
          />
        </el-form-item>
        <el-form-item :label="t('mdm.warehouse.whType')">
          <el-select v-model="whTypeFilter" :placeholder="t('mdm.common.all')" clearable style="width: 130px">
            <el-option
              v-for="opt in WH_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="loadWarehouses">{{ t('mdm.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="resetWhSearch">{{ t('mdm.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mdm:warehouse:add'" type="primary" :icon="Plus" @click="openCreateWh">
        {{ t('mdm.warehouse.addWh') }}
      </el-button>
      <el-button v-perm="'mdm:warehouse:import'" :icon="Upload" @click="importVisible = true">
        {{ t('mdm.common.import') }}
      </el-button>
      <el-button
        v-perm="'mdm:warehouse:export'"
        :icon="Download"
        :loading="exporting"
        @click="handleExport"
      >
        {{ t('mdm.common.export') }}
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
          <el-table-column v-if="isListColVisible('whCode')" prop="whCode" :label="t('mdm.common.code')" width="110" sortable />
          <el-table-column
            v-if="isListColVisible('whName')"
            prop="whName"
            :label="t('mdm.warehouse.whName')"
            min-width="140"
            sortable
            show-overflow-tooltip
          />
          <el-table-column v-if="isListColVisible('whType')" prop="whType" :label="t('mdm.warehouse.typeShort')" width="90" align="center" sortable>
            <template #default="{ row }">
              <el-tag :type="(whTypeMeta(row.whType).tagType || undefined) as any" size="small">
                {{ whTypeMeta(row.whType).label }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isListColVisible('allowNegative')"
            prop="allowNegative"
            :label="t('mdm.warehouse.allowNegativeShort')"
            width="75"
            align="center"
            sortable
          >
            <template #default="{ row }">
              <el-tag :type="row.allowNegative ? 'danger' : 'info'" size="small">
                {{ row.allowNegative ? t('mdm.common.allowed') : t('mdm.common.forbidden') }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isListColVisible('enableLocation')"
            prop="enableLocation"
            :label="t('mdm.warehouse.locationShort')"
            width="75"
            align="center"
            sortable
          >
            <template #default="{ row }">
              <el-tag :type="row.enableLocation ? 'success' : 'info'" size="small">
                {{ row.enableLocation ? t('mdm.common.enabled') : t('mdm.common.closed') }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column v-if="isListColVisible('status')" prop="status" :label="t('mdm.common.status')" width="75" align="center" sortable>
            <template #default="{ row }">
              <el-tag :type="row.status === 'active' ? 'success' : 'info'" size="small">
                {{ row.status === 'active' ? t('mdm.common.enabled') : t('mdm.common.disabled') }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('mdm.common.actions')" width="110" fixed="right">
            <template #default="{ row }">
              <div class="ba-row-actions">
                <el-button
                  v-perm="'mdm:warehouse:edit'"
                  link
                  type="primary"
                  @click.stop="openEditWh(row)"
                >
                  {{ t('mdm.common.edit') }}
                </el-button>
                <el-button
                  v-perm="'mdm:warehouse:remove'"
                  link
                  type="danger"
                  @click.stop="handleDeleteWh(row)"
                >
                  {{ t('mdm.common.delete') }}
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
            <span class="text-sm font-medium text-gray-800">{{ t('mdm.warehouse.locListTitle') }}</span>
            <span v-if="selectedWh" class="ml-2 text-xs text-gray-500">
              {{ selectedWh.whCode }} - {{ selectedWh.whName }}
              <el-tag v-if="!selectedWh.enableLocation" size="small" type="info" class="ml-1">
                {{ t('mdm.warehouse.locNotEnabled') }}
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
            {{ t('mdm.warehouse.addLoc') }}
          </el-button>
        </div>

        <div class="mb-3 flex items-center gap-2">
          <el-input
            v-model="locKeyword"
            :placeholder="t('mdm.warehouse.locSearchPlaceholder')"
            clearable
            class="flex-1"
          />
          <el-button
            :icon="Refresh"
            :disabled="!selectedWh"
            @click="selectedWh && loadLocations(selectedWh.id)"
          >
            {{ t('mdm.common.refresh') }}
          </el-button>
        </div>

        <div class="min-h-0 flex-1">
          <el-empty v-if="!selectedWh" :description="t('mdm.warehouse.locEmptyHint')" :image-size="60" />
          <el-table v-else v-loading="locLoading" :data="filteredLocations" height="100%" border stripe>
            <el-table-column prop="locCode" :label="t('mdm.warehouse.locCode')" width="110" sortable />
            <el-table-column
              prop="locName"
              :label="t('mdm.warehouse.locName')"
              min-width="120"
              sortable
              show-overflow-tooltip
            />
            <el-table-column prop="zone" :label="t('mdm.warehouse.zone')" width="85" sortable show-overflow-tooltip />
            <el-table-column prop="status" :label="t('mdm.common.status')" width="75" align="center" sortable>
              <template #default="{ row }">
                <el-tag :type="row.status === 'active' ? 'success' : 'info'" size="small">
                  {{ row.status === 'active' ? t('mdm.common.enabled') : t('mdm.common.disabled') }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.common.actions')" width="110" fixed="right">
              <template #default="{ row }">
                <div class="ba-row-actions">
                  <el-button
                    v-perm="'mdm:location:edit'"
                    link
                    type="primary"
                    @click="openEditLoc(row)"
                  >
                    {{ t('mdm.common.edit') }}
                  </el-button>
                  <el-button
                    v-perm="'mdm:location:remove'"
                    link
                    type="danger"
                    @click="handleDeleteLoc(row)"
                  >
                    {{ t('mdm.common.delete') }}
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
      <el-dialog v-model="whDialogVisible" :title="whIsEdit ? t('mdm.warehouse.editWhTitle') : t('mdm.warehouse.createWhTitle')" width="540px">
      <el-form label-width="100px" size="small">
        <el-form-item :label="t('mdm.warehouse.whCode')" required>
          <el-input v-model="whForm.whCode" :disabled="whIsEdit" :placeholder="t('mdm.warehouse.whCodePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('mdm.warehouse.whName')" required>
          <el-input v-model="whForm.whName" :placeholder="t('mdm.warehouse.whNamePlaceholder')" />
        </el-form-item>
        <el-form-item>
          <template #label>
            <FieldLabel :label="t('mdm.warehouse.whType')" :hint="t('mdm.warehouse.whTypeHint')" />
          </template>
          <el-select v-model="whForm.whType" style="width: 100%">
            <el-option
              v-for="opt in WH_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <div class="grid grid-cols-2 gap-2">
          <el-form-item>
            <template #label>
              <FieldLabel :label="t('mdm.warehouse.allowNegative')" :hint="t('mdm.warehouse.allowNegativeHint')" />
            </template>
            <el-switch v-model="whForm.allowNegative" />
          </el-form-item>
          <el-form-item>
            <template #label>
              <FieldLabel :label="t('mdm.warehouse.enableLocation')" :hint="t('mdm.warehouse.enableLocationHint')" />
            </template>
            <el-switch v-model="whForm.enableLocation" />
          </el-form-item>
        </div>
        <el-form-item :label="t('mdm.common.status')">
          <el-radio-group v-model="whForm.status">
            <el-radio value="active">{{ t('mdm.common.enabled') }}</el-radio>
            <el-radio value="disabled">{{ t('mdm.common.disabled') }}</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item :label="t('mdm.warehouse.whAddress')">
          <el-input v-model="whForm.address" />
        </el-form-item>
        <el-form-item :label="t('mdm.common.remark')">
          <el-input v-model="whForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="whDialogVisible = false">{{ t('mdm.common.cancel') }}</el-button>
        <el-button type="primary" :loading="whSaving" @click="saveWh">{{ t('mdm.common.save') }}</el-button>
      </template>
    </el-dialog>

    <!-- 库位弹窗 -->
    <el-dialog v-model="locDialogVisible" :title="locIsEdit ? t('mdm.warehouse.editLocTitle') : t('mdm.warehouse.createLocTitle')" width="460px">
      <el-form label-width="90px" size="small">
        <el-form-item :label="t('mdm.warehouse.belongWh')">
          <el-input :model-value="selectedWh ? `${selectedWh.whCode} - ${selectedWh.whName}` : ''" disabled />
        </el-form-item>
        <el-form-item :label="t('mdm.warehouse.locCode')" required>
          <el-input v-model="locForm.locCode" :disabled="locIsEdit" :placeholder="t('mdm.warehouse.locCodePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('mdm.warehouse.locName')" required>
          <el-input v-model="locForm.locName" :placeholder="t('mdm.warehouse.locNamePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('mdm.warehouse.belongZone')">
          <el-input v-model="locForm.zone" :placeholder="t('mdm.warehouse.zonePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('mdm.common.status')">
          <el-radio-group v-model="locForm.status">
            <el-radio value="active">{{ t('mdm.common.enabled') }}</el-radio>
            <el-radio value="disabled">{{ t('mdm.common.disabled') }}</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item :label="t('mdm.common.remark')">
          <el-input v-model="locForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="locDialogVisible = false">{{ t('mdm.common.cancel') }}</el-button>
        <el-button type="primary" :loading="locSaving" @click="saveLoc">{{ t('mdm.common.save') }}</el-button>
      </template>
    </el-dialog>

      <ImpExpDialog
        v-model="importVisible"
        provider-key="mdm.warehouse"
        :title="t('mdm.warehouse.importTitle')"
        @imported="loadWarehouses"
      />
    </template>
  </ListPageLayout>
</template>
