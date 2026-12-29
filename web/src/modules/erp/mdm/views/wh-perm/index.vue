<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Check, Refresh, Search } from '@element-plus/icons-vue'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
import { getSystemOptions, type RoleOption } from '@/modules/system/api'
import {
  getRoleWarehouse,
  listMdmOptions,
  saveRoleWarehouse,
  WH_TYPE_OPTIONS,
  type MdmWarehouse,
} from '@/modules/erp/mdm/api'

const { t } = useI18n()

const loadingRoles = ref(false)
const loadingConfig = ref(false)
const saving = ref(false)

const roles = ref<RoleOption[]>([])
const warehouses = ref<MdmWarehouse[]>([])
const selectedRole = ref<RoleOption | null>(null)

const allWarehouse = ref(false)
const checkedWarehouseIds = ref<string[]>([])

function whTypeLabel(type: string) {
  return WH_TYPE_OPTIONS.find((o) => o.value === type)?.label || type
}

async function init() {
  loadingRoles.value = true
  try {
    const [sysOpts, mdmOpts] = await Promise.all([getSystemOptions(), listMdmOptions(['warehouses'])])
    roles.value = sysOpts?.roles || []
    warehouses.value = mdmOpts?.warehouses || []
    if (roles.value.length > 0) {
      await selectRole(roles.value[0])
    }
  } finally {
    loadingRoles.value = false
  }
}

async function selectRole(role: RoleOption) {
  selectedRole.value = role
  loadingConfig.value = true
  try {
    const cfg = await getRoleWarehouse(role.id)
    allWarehouse.value = !!cfg?.allWarehouse
    checkedWarehouseIds.value = Array.isArray(cfg?.warehouseIds) ? [...cfg.warehouseIds] : []
  } finally {
    loadingConfig.value = false
  }
}

function selectAllWarehouses() {
  checkedWarehouseIds.value = warehouses.value.map((w) => w.id)
}

function clearSelection() {
  checkedWarehouseIds.value = []
}

async function handleSave() {
  if (!selectedRole.value) return
  saving.value = true
  try {
    await saveRoleWarehouse(selectedRole.value.id, {
      allWarehouse: allWarehouse.value,
      warehouseIds: allWarehouse.value ? [] : checkedWarehouseIds.value,
    })
    ElMessage.success(t('mdm.whPerm.savedMsg', { name: selectedRole.value.name }))
  } finally {
    saving.value = false
  }
}

const roleKeyword = ref('')

const filteredRoles = computed(() => {
  const kw = roleKeyword.value.trim().toLowerCase()
  if (!kw) return roles.value
  return roles.value.filter(
    (r) => r.name.toLowerCase().includes(kw) || r.code.toLowerCase().includes(kw),
  )
})

const listColumnDefs: ColumnDef[] = [
  { key: 'name', get label() { return t('mdm.whPerm.roleName') }, locked: true },
  { key: 'code', get label() { return t('mdm.whPerm.roleCode') } },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mdm.wh_perm.list', listColumnDefs)

function resetRoleSearch() {
  roleKeyword.value = ''
}

onMounted(init)
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    :loading="loadingRoles"
    :columns="listColumnDefs"
    @refresh="init"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="init">
        <el-form-item :label="t('mdm.whPerm.role')">
          <el-input
            v-model="roleKeyword"
            :placeholder="t('mdm.whPerm.rolePlaceholder')"
            clearable
            style="width: 220px"
            @keyup.enter="init"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="init">{{ t('mdm.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="resetRoleSearch">{{ t('mdm.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button
        v-perm="'mdm:wh_perm:edit'"
        type="primary"
        :icon="Check"
        :disabled="!selectedRole"
        :loading="saving"
        @click="handleSave"
      >
        {{ t('mdm.whPerm.savePerm') }}
      </el-button>
      <span v-if="selectedRole" class="ml-2 text-xs text-gray-500">
        {{ t('mdm.whPerm.currentRole', { name: selectedRole.name, code: selectedRole.code }) }}
      </span>
    </template>

    <div class="grid h-full grid-cols-1 gap-4 lg:grid-cols-12">
      <!-- 左侧：角色列表 -->
      <div class="h-full min-h-0 lg:col-span-4">
        <el-table
          v-loading="loadingRoles"
          :data="filteredRoles"
          height="100%"
          row-key="id"
          highlight-current-row
          border
          stripe
          @current-change="(row: RoleOption | null) => row && selectRole(row)"
        >
          <el-table-column
            v-if="isListColVisible('name')"
            prop="name"
            :label="t('mdm.whPerm.roleName')"
            min-width="130"
            sortable
            show-overflow-tooltip
          />
          <el-table-column
            v-if="isListColVisible('code')"
            prop="code"
            :label="t('mdm.whPerm.roleCode')"
            min-width="110"
            sortable
            show-overflow-tooltip
          />
        </el-table>
      </div>

      <!-- 右侧：仓库权限配置 -->
      <div class="flex h-full min-h-0 flex-col overflow-y-auto rounded border border-gray-200 p-4 lg:col-span-8">
        <div class="mb-3 border-b border-gray-100 pb-2 text-sm font-medium text-gray-800">
          {{ t('mdm.whPerm.panelTitle') }}
        </div>

        <el-empty v-if="!selectedRole" :description="t('mdm.whPerm.selectRoleHint')" :image-size="60" />

        <div v-else v-loading="loadingConfig" class="space-y-4">
          <div class="flex items-center justify-between rounded-lg border border-gray-200 bg-gray-50 p-3">
            <div>
              <div class="text-sm font-medium text-gray-800">{{ t('mdm.whPerm.allowAllTitle') }}</div>
              <div class="mt-0.5 text-xs text-gray-500">
                {{ t('mdm.whPerm.allowAllDesc') }}
              </div>
            </div>
            <el-switch v-model="allWarehouse" />
          </div>

          <div :class="{ 'opacity-50 pointer-events-none': allWarehouse }">
            <div class="mb-2 flex items-center justify-between">
              <span class="text-sm font-medium text-gray-700">
                {{ t('mdm.whPerm.specifiedTitle', { checked: checkedWarehouseIds.length, total: warehouses.length }) }}
              </span>
              <div class="flex items-center gap-2">
                <el-button link type="primary" @click="selectAllWarehouses">{{ t('mdm.common.selectAll') }}</el-button>
                <el-button link type="info" @click="clearSelection">{{ t('mdm.common.clear') }}</el-button>
              </div>
            </div>

            <el-empty v-if="warehouses.length === 0" :description="t('mdm.whPerm.emptyWh')" :image-size="60" />

            <el-checkbox-group
              v-else
              v-model="checkedWarehouseIds"
              class="grid grid-cols-1 gap-2 sm:grid-cols-2"
            >
              <div
                v-for="wh in warehouses"
                :key="wh.id"
                class="flex items-center justify-between rounded border border-gray-200 px-3 py-2"
              >
                <el-checkbox :value="wh.id">
                  <span class="font-medium">{{ wh.whName }}</span>
                  <span class="ml-1.5 text-xs text-gray-400">({{ wh.whCode }})</span>
                </el-checkbox>
                <el-tag size="small" type="info">{{ whTypeLabel(wh.whType) }}</el-tag>
              </div>
            </el-checkbox-group>
          </div>
        </div>
      </div>
    </div>
  </ListPageLayout>
</template>
