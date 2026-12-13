<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import {
  listItems,
  listWarehouses,
  unwrapList,
  type MdmItem,
  type MdmWarehouse,
} from '@/modules/mdm/api'
import {
  ALERT_STATUS_OPTIONS,
  ALERT_TYPE_OPTIONS,
  createAlertRule,
  deleteAlertRule,
  formatDateTime,
  formatQty,
  listAlertRules,
  listAlerts,
  metaOf,
  resolveAlert,
  scanAlerts,
  updateAlertRule,
  type InvAlertLog,
  type InvAlertRule,
} from '../../api'

const activeTab = ref<'alerts' | 'rules'>('alerts')
const warehouses = ref<MdmWarehouse[]>([])
const items = ref<MdmItem[]>([])
const scanning = ref(false)

const whMap = computed(() => {
  const m = new Map<string, string>()
  for (const w of warehouses.value) m.set(w.id, w.whName)
  return m
})

// Tab 1: 预警清单
const alertTable = useTable<
  InvAlertLog,
  { alertType: string; warehouseId: string; status: string }
>(listAlerts, {
  alertType: '',
  warehouseId: '',
  status: 'open',
})

// Tab 2: 预警规则
const rulesLoading = ref(false)
const rules = ref<InvAlertRule[]>([])
const ruleDialogVisible = ref(false)
const ruleSaving = ref(false)
const ruleIsEdit = ref(false)

const ruleForm = reactive({
  id: '',
  ruleName: '',
  alertType: 'below_safety',
  warehouseId: '' as string | null,
  itemId: '' as string | null,
  includeInTransit: false,
  advanceDays: 30,
  slowMovingDays: 90,
  thresholdQty: '',
  enabled: true,
  remark: '',
})

async function loadRules() {
  rulesLoading.value = true
  try {
    rules.value = unwrapList(await listAlertRules())
  } finally {
    rulesLoading.value = false
  }
}

async function handleScan() {
  scanning.value = true
  try {
    const res = await scanAlerts()
    ElMessage.success(
      res?.message ||
        `巡检完成：新增预警 ${res?.created ?? 0} 条，自动解除 ${res?.resolved ?? 0} 条`,
    )
    await alertTable.load()
  } finally {
    scanning.value = false
  }
}

async function handleResolve(row: InvAlertLog) {
  await ElMessageBox.confirm('确认将该条库存预警标记为已解除？', '解除确认', {
    type: 'warning',
  })
  await resolveAlert(row.id)
  ElMessage.success('预警已解除')
  await alertTable.load()
}

function openCreateRule() {
  ruleIsEdit.value = false
  Object.assign(ruleForm, {
    id: '',
    ruleName: '',
    alertType: 'below_safety',
    warehouseId: null,
    itemId: null,
    includeInTransit: false,
    advanceDays: 30,
    slowMovingDays: 90,
    thresholdQty: '',
    enabled: true,
    remark: '',
  })
  ruleDialogVisible.value = true
}

function openEditRule(row: InvAlertRule) {
  ruleIsEdit.value = true
  Object.assign(ruleForm, {
    id: row.id,
    ruleName: row.ruleName || '',
    alertType: row.alertType,
    warehouseId: row.warehouseId || null,
    itemId: row.itemId || null,
    includeInTransit: !!row.includeInTransit,
    advanceDays: row.advanceDays ?? 30,
    slowMovingDays: row.slowMovingDays ?? 90,
    thresholdQty: row.thresholdQty != null ? String(row.thresholdQty) : '',
    enabled: row.enabled !== false,
    remark: row.remark || '',
  })
  ruleDialogVisible.value = true
}

async function handleSaveRule() {
  ruleSaving.value = true
  try {
    const payload: Partial<InvAlertRule> = {
      ruleName: ruleForm.ruleName || undefined,
      alertType: ruleForm.alertType,
      warehouseId: ruleForm.warehouseId || null,
      itemId: ruleForm.itemId || null,
      includeInTransit: ruleForm.includeInTransit,
      advanceDays: ruleForm.advanceDays,
      slowMovingDays: ruleForm.slowMovingDays,
      thresholdQty: ruleForm.thresholdQty ? ruleForm.thresholdQty : null,
      enabled: ruleForm.enabled,
      remark: ruleForm.remark,
    }
    if (ruleIsEdit.value) {
      await updateAlertRule(ruleForm.id, payload)
      ElMessage.success('预警规则已更新')
    } else {
      await createAlertRule(payload)
      ElMessage.success('预警规则已创建')
    }
    ruleDialogVisible.value = false
    await loadRules()
  } finally {
    ruleSaving.value = false
  }
}

async function handleDeleteRule(row: InvAlertRule) {
  await ElMessageBox.confirm('确认删除该条预警规则？', '删除确认', { type: 'warning' })
  await deleteAlertRule(row.id)
  ElMessage.success('已删除')
  await loadRules()
}

async function loadOptions() {
  const [whRes, itemRes] = await Promise.all([
    listWarehouses(),
    listItems({ page: 1, pageSize: 200 }),
  ])
  warehouses.value = unwrapList(whRes)
  items.value = unwrapList(itemRes)
}

onMounted(async () => {
  await loadOptions()
  await Promise.all([alertTable.load(), loadRules()])
})
</script>

<template>
  <div class="p-4">
    <el-card shadow="never">
      <el-tabs v-model="activeTab">
        <!-- Tab 1: 预警清单 -->
        <el-tab-pane label="库存预警清单" name="alerts">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <el-form :inline="true" :model="alertTable.query" class="flex flex-wrap gap-y-2">
              <el-form-item label="预警类型">
                <el-select
                  v-model="alertTable.query.alertType"
                  clearable
                  placeholder="全部 6 类预警"
                  style="width: 155px"
                >
                  <el-option
                    v-for="opt in ALERT_TYPE_OPTIONS"
                    :key="opt.value"
                    :label="opt.label"
                    :value="opt.value"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="仓库">
                <el-select
                  v-model="alertTable.query.warehouseId"
                  clearable
                  filterable
                  placeholder="全部仓库"
                  style="width: 165px"
                >
                  <el-option
                    v-for="w in warehouses"
                    :key="w.id"
                    :label="`${w.whCode} ${w.whName}`"
                    :value="w.id"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="状态">
                <el-select
                  v-model="alertTable.query.status"
                  clearable
                  placeholder="全部"
                  style="width: 110px"
                >
                  <el-option
                    v-for="opt in ALERT_STATUS_OPTIONS"
                    :key="opt.value"
                    :label="opt.label"
                    :value="opt.value"
                  />
                </el-select>
              </el-form-item>
              <el-form-item>
                <el-button type="primary" @click="alertTable.search">查询</el-button>
                <el-button @click="alertTable.reset">重置</el-button>
              </el-form-item>
            </el-form>

            <el-button
              v-perm="'inv:alert:scan'"
              type="warning"
              :loading="scanning"
              @click="handleScan"
            >
              立即执行库存巡检
            </el-button>
          </div>

          <el-table v-loading="alertTable.loading.value" :data="alertTable.list.value" border stripe size="small">
            <el-table-column label="预警类型" width="130" align="center">
              <template #default="{ row }">
                <el-tag :type="metaOf(ALERT_TYPE_OPTIONS, row.alertType).tagType" size="small">
                  {{ metaOf(ALERT_TYPE_OPTIONS, row.alertType).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="仓库" width="135" show-overflow-tooltip>
              <template #default="{ row }">
                {{ row.whName || (row.warehouseId ? whMap.get(row.warehouseId) : '-') || '-' }}
              </template>
            </el-table-column>
            <el-table-column label="物料" min-width="180" show-overflow-tooltip>
              <template #default="{ row }">
                <div class="font-medium">{{ row.itemName || row.itemId || '-' }}</div>
                <div v-if="row.itemCode" class="text-xs text-gray-400">{{ row.itemCode }}</div>
              </template>
            </el-table-column>
            <el-table-column prop="message" label="预警内容" min-width="220" show-overflow-tooltip />
            <el-table-column label="当前值 / 阈值" width="130" align="right">
              <template #default="{ row }">
                <span class="tabular-nums">
                  {{ formatQty(row.currentQty) }} / {{ formatQty(row.thresholdVal) }}
                </span>
              </template>
            </el-table-column>
            <el-table-column label="建议补货" width="95" align="right">
              <template #default="{ row }">
                <span v-if="row.suggestQty != null" class="tabular-nums font-medium text-blue-700">
                  {{ formatQty(row.suggestQty) }}
                </span>
                <span v-else class="text-gray-300">-</span>
              </template>
            </el-table-column>
            <el-table-column label="状态" width="90" align="center">
              <template #default="{ row }">
                <el-tag :type="metaOf(ALERT_STATUS_OPTIONS, row.status).tagType" size="small">
                  {{ metaOf(ALERT_STATUS_OPTIONS, row.status).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="触发时间" width="150" align="center">
              <template #default="{ row }">{{ formatDateTime(row.triggeredAt) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="105" fixed="right" align="center">
              <template #default="{ row }">
                <el-button
                  v-if="row.status === 'open'"
                  v-perm="'inv:alert:resolve'"
                  link
                  type="success"
                  size="small"
                  @click="handleResolve(row)"
                >
                  标记已解除
                </el-button>
                <span v-else class="text-xs text-gray-400">已处理</span>
              </template>
            </el-table-column>
          </el-table>

          <div class="mt-3 flex justify-end">
            <el-pagination
              v-model:current-page="alertTable.page.value"
              v-model:page-size="alertTable.pageSize.value"
              :total="alertTable.total.value"
              layout="total, sizes, prev, pager, next"
              @current-change="alertTable.load"
              @size-change="alertTable.search"
            />
          </div>
        </el-tab-pane>

        <!-- Tab 2: 预警规则配置 -->
        <el-tab-pane label="预警规则配置" name="rules">
          <div class="mb-3 flex items-center justify-between">
            <div class="text-xs text-gray-500">
              未指定仓库或物料的规则将作为全局默认规则生效
            </div>
            <div class="flex items-center gap-2">
              <el-button v-perm="'inv:alert:edit'" type="primary" @click="openCreateRule">
                新增预警规则
              </el-button>
              <el-button size="small" @click="loadRules">刷新</el-button>
            </div>
          </div>

          <el-table v-loading="rulesLoading" :data="rules" border stripe size="small">
            <el-table-column prop="ruleName" label="规则名称" min-width="150" show-overflow-tooltip>
              <template #default="{ row }">{{ row.ruleName || '-' }}</template>
            </el-table-column>
            <el-table-column label="预警类型" width="130" align="center">
              <template #default="{ row }">
                <el-tag :type="metaOf(ALERT_TYPE_OPTIONS, row.alertType).tagType" size="small">
                  {{ metaOf(ALERT_TYPE_OPTIONS, row.alertType).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="适用仓库" width="140" show-overflow-tooltip>
              <template #default="{ row }">
                {{ row.whName || (row.warehouseId ? whMap.get(row.warehouseId) : '全部仓库') }}
              </template>
            </el-table-column>
            <el-table-column label="适用物料" min-width="160" show-overflow-tooltip>
              <template #default="{ row }">
                {{ row.itemName ? `${row.itemCode || ''} ${row.itemName}` : '全部物料' }}
              </template>
            </el-table-column>
            <el-table-column label="核心参数" min-width="180">
              <template #default="{ row }">
                <span v-if="row.alertType === 'near_expiry'">
                  提前 {{ row.advanceDays ?? 30 }} 天预警
                </span>
                <span v-else-if="row.alertType === 'slow_moving'">
                  连续 {{ row.slowMovingDays ?? 90 }} 天无出库
                </span>
                <span v-else-if="row.alertType === 'below_safety' || row.alertType === 'below_rop'">
                  {{ row.includeInTransit ? '计入在途/预计供需' : '仅按当前可用库存' }}
                </span>
                <span v-else>默认阈值</span>
              </template>
            </el-table-column>
            <el-table-column label="启用" width="80" align="center">
              <template #default="{ row }">
                <el-tag :type="row.enabled ? 'success' : 'info'" size="small">
                  {{ row.enabled ? '启用' : '停用' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="130" fixed="right" align="center">
              <template #default="{ row }">
                <el-button
                  v-perm="'inv:alert:edit'"
                  link
                  type="primary"
                  size="small"
                  @click="openEditRule(row)"
                >
                  编辑
                </el-button>
                <el-button
                  v-perm="'inv:alert:edit'"
                  link
                  type="danger"
                  size="small"
                  @click="handleDeleteRule(row)"
                >
                  删除
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>
      </el-tabs>
    </el-card>

    <!-- 规则编辑弹窗 -->
    <el-dialog
      v-model="ruleDialogVisible"
      :title="ruleIsEdit ? '编辑预警规则' : '新增预警规则'"
      width="520px"
    >
      <el-form :model="ruleForm" label-width="105px">
        <el-form-item label="规则名称">
          <el-input v-model="ruleForm.ruleName" placeholder="例如：主仓安全库存预警" />
        </el-form-item>
        <el-form-item label="预警类型" required>
          <el-select v-model="ruleForm.alertType" class="w-full">
            <el-option
              v-for="opt in ALERT_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="适用仓库">
          <el-select
            v-model="ruleForm.warehouseId"
            clearable
            filterable
            placeholder="留空表示全部仓库"
            class="w-full"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="适用物料">
          <el-select
            v-model="ruleForm.itemId"
            clearable
            filterable
            placeholder="留空表示全部物料"
            class="w-full"
          >
            <el-option
              v-for="it in items"
              :key="it.id"
              :label="`${it.itemCode} ${it.itemName}`"
              :value="it.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item
          v-if="ruleForm.alertType === 'below_safety' || ruleForm.alertType === 'below_rop'"
          label="计入在途"
        >
          <el-switch v-model="ruleForm.includeInTransit" />
          <span class="ml-2 text-xs text-gray-500">开启后按预计可用量判定</span>
        </el-form-item>
        <el-form-item v-if="ruleForm.alertType === 'near_expiry'" label="提前预警天数">
          <el-input-number v-model="ruleForm.advanceDays" :min="1" :max="365" />
        </el-form-item>
        <el-form-item v-if="ruleForm.alertType === 'slow_moving'" label="呆滞天数">
          <el-input-number v-model="ruleForm.slowMovingDays" :min="1" :max="1095" />
        </el-form-item>
        <el-form-item label="自定义阈值">
          <el-input v-model="ruleForm.thresholdQty" placeholder="留空则读取物料主档参数" />
        </el-form-item>
        <el-form-item label="是否启用">
          <el-switch v-model="ruleForm.enabled" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="ruleForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="ruleDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="ruleSaving" @click="handleSaveRule">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>
