<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { listRoles, type SysRole } from '@/modules/system/api/role'
import {
  getRoleWarehouse,
  listWarehouses,
  saveRoleWarehouse,
  unwrapList,
  WH_TYPE_OPTIONS,
  type MdmWarehouse,
} from '../../api'

const loadingRoles = ref(false)
const loadingConfig = ref(false)
const saving = ref(false)

const roles = ref<SysRole[]>([])
const warehouses = ref<MdmWarehouse[]>([])
const selectedRole = ref<SysRole | null>(null)

const allWarehouse = ref(false)
const checkedWarehouseIds = ref<string[]>([])

function whTypeLabel(type: string) {
  return WH_TYPE_OPTIONS.find((o) => o.value === type)?.label || type
}

async function init() {
  loadingRoles.value = true
  try {
    const [roleRes, whRes] = await Promise.all([listRoles(), listWarehouses()])
    roles.value = Array.isArray(roleRes) ? roleRes : []
    warehouses.value = unwrapList(whRes)
    if (roles.value.length > 0) {
      await selectRole(roles.value[0])
    }
  } finally {
    loadingRoles.value = false
  }
}

async function selectRole(role: SysRole) {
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
    ElMessage.success(`角色「${selectedRole.value.name}」仓库权限已保存`)
  } finally {
    saving.value = false
  }
}

onMounted(init)
</script>

<template>
  <div class="p-4">
    <div class="grid grid-cols-1 gap-4 lg:grid-cols-12">
      <!-- 左侧：角色列表 -->
      <el-card shadow="never" class="lg:col-span-4">
        <template #header>
          <div class="flex items-center justify-between">
            <span class="font-medium">系统角色</span>
            <el-button size="small" @click="init">刷新</el-button>
          </div>
        </template>

        <el-table
          v-loading="loadingRoles"
          :data="roles"
          row-key="id"
          highlight-current-row
          border
          size="small"
          @current-change="(row: SysRole | null) => row && selectRole(row)"
        >
          <el-table-column prop="name" label="角色名称" min-width="130" />
          <el-table-column prop="code" label="角色编码" width="120" />
        </el-table>
      </el-card>

      <!-- 右侧：仓库权限配置 -->
      <el-card shadow="never" class="lg:col-span-8">
        <template #header>
          <div class="flex items-center justify-between">
            <div>
              <span class="font-medium">仓库数据权限（L4）</span>
              <span v-if="selectedRole" class="ml-2 text-xs text-gray-500">
                当前角色：{{ selectedRole.name }} ({{ selectedRole.code }})
              </span>
            </div>
            <el-button
              v-perm="'mdm:wh_perm:edit'"
              type="primary"
              size="small"
              :disabled="!selectedRole"
              :loading="saving"
              @click="handleSave"
            >
              保存权限
            </el-button>
          </div>
        </template>

        <el-empty v-if="!selectedRole" description="请选择左侧角色" :image-size="60" />

        <div v-else v-loading="loadingConfig" class="space-y-4">
          <div class="flex items-center justify-between rounded-lg border border-gray-200 bg-gray-50 p-3">
            <div>
              <div class="text-sm font-medium text-gray-800">允许访问全部仓库</div>
              <div class="mt-0.5 text-xs text-gray-500">
                开启后该角色可访问所有现有及未来新增的仓库，无需逐个勾选。
              </div>
            </div>
            <el-switch v-model="allWarehouse" />
          </div>

          <div :class="{ 'opacity-50 pointer-events-none': allWarehouse }">
            <div class="mb-2 flex items-center justify-between">
              <span class="text-sm font-medium text-gray-700">
                指定可访问仓库（已选 {{ checkedWarehouseIds.length }} / {{ warehouses.length }}）
              </span>
              <div class="flex items-center gap-2">
                <el-button link type="primary" size="small" @click="selectAllWarehouses">
                  全选
                </el-button>
                <el-button link type="info" size="small" @click="clearSelection">清空</el-button>
              </div>
            </div>

            <el-empty v-if="warehouses.length === 0" description="暂无仓库档案" :image-size="60" />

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
      </el-card>
    </div>
  </div>
</template>
