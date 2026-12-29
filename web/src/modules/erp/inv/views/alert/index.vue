<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Bell, Plus, Refresh, Check, Setting, Delete, Edit } from '@element-plus/icons-vue'
import { ListPageLayout, sortNumeric, useColumnConfig } from '@/kit'
import { RemoteSelect, type RemoteSelectFallback } from '@/erp-kit'
import { formatDate, formatDateTime } from '@/utils/time'
import {
  getInvOptions,
  pageInvItems,
  listAlertLogs,
  scanAlerts,
  resolveAlertLog,
  batchResolveAlertLogs,
  listAlertRules,
  createAlertRule,
  updateAlertRule,
  toggleAlertRule,
  deleteAlertRule,
  type InvWarehouseOption,
  type InvCategoryOption,
  type InvAlertLog,
  type InvAlertRule,
  type AlertType,
  type AlertRulePayload,
} from '@/modules/erp/inv/api'

const { t } = useI18n()
const router = useRouter()

const activeTab = ref<'logs' | 'rules'>('logs')

// 公共下拉选项（按需懒加载）
const warehouses = ref<InvWarehouseOption[]>([])
const categories = ref<InvCategoryOption[]>([])
const warehousesLoaded = ref(false)
const categoriesLoaded = ref(false)
const ruleItemFallback = ref<RemoteSelectFallback | null>(null)

async function ensureWarehouses() {
  if (warehousesLoaded.value) return
  try {
    const res = await getInvOptions({ include: ['warehouses'] })
    warehouses.value = res.warehouses || []
    warehousesLoaded.value = true
  } catch {
    // 忽略选项加载失败
  }
}

async function ensureRuleDialogOptions() {
  const inc: Array<'warehouses' | 'categories'> = []
  if (!warehousesLoaded.value) inc.push('warehouses')
  if (!categoriesLoaded.value) inc.push('categories')
  if (inc.length === 0) return
  try {
    const res = await getInvOptions({ include: inc })
    if (inc.includes('warehouses')) {
      warehouses.value = res.warehouses || []
      warehousesLoaded.value = true
    }
    if (inc.includes('categories')) {
      categories.value = res.categories || []
      categoriesLoaded.value = true
    }
  } catch {
    // 忽略选项加载失败
  }
}

const alertTypeOptions = computed<Array<{ value: AlertType; label: string; tagType: 'warning' | 'danger' | 'info' }>>(() => [
  { value: 'below_safety', label: t('inv.alert.types.below_safety'), tagType: 'warning' },
  { value: 'below_min', label: t('inv.alert.types.below_min'), tagType: 'danger' },
  { value: 'above_max', label: t('inv.alert.types.above_max'), tagType: 'warning' },
  { value: 'near_expiry', label: t('inv.alert.types.near_expiry'), tagType: 'warning' },
  { value: 'expired', label: t('inv.alert.types.expired'), tagType: 'danger' },
  { value: 'slow_moving', label: t('inv.alert.types.slow_moving'), tagType: 'info' },
])

function alertTypeMeta(type: string) {
  return alertTypeOptions.value.find((o) => o.value === type) || { label: type, tagType: 'info' as const }
}

function isQtyType(type: string) {
  return type === 'below_safety' || type === 'below_min' || type === 'above_max'
}

// --- Tab 1: 预警记录 ---
const logLoading = ref(false)
const scanning = ref(false)
const logList = ref<InvAlertLog[]>([])
const logTotal = ref(0)
const selectedLogIds = ref<string[]>([])

const logQuery = reactive({
  status: 'active',
  alertType: '',
  level: '',
  warehouseId: '',
  keyword: '',
  page: 1,
  pageSize: 20,
})

const logColDefs = computed(() => [
  { key: 'level', label: t('inv.alert.colLevel'), defaultVisible: true },
  { key: 'alertType', label: t('inv.alert.colType'), defaultVisible: true },
  { key: 'status', label: t('inv.alert.colStatus'), defaultVisible: true },
  { key: 'warehouseName', label: t('inv.alert.colWarehouse'), defaultVisible: true },
  { key: 'item', label: t('inv.alert.colItem'), defaultVisible: true, locked: true },
  { key: 'batchNo', label: t('inv.alert.colBatch'), defaultVisible: true },
  { key: 'currentQty', label: t('inv.alert.colCurrentQty'), defaultVisible: true },
  { key: 'thresholdQty', label: t('inv.alert.colThreshold'), defaultVisible: true },
  { key: 'suggestQty', label: t('inv.alert.colSuggestQty'), defaultVisible: true },
  { key: 'message', label: t('inv.alert.colMessage'), defaultVisible: true },
  { key: 'firstRaisedAt', label: t('inv.alert.colFirstRaised'), defaultVisible: true },
  { key: 'lastCheckedAt', label: t('inv.alert.colLastChecked'), defaultVisible: false },
])
const {
  columns: logColumns,
  visibleKeys: logVisibleKeys,
  isVisible: isLogColVisible,
  resetColumns: resetLogCols,
} = useColumnConfig('inv_alert_log_list', logColDefs)

async function loadLogs() {
  logLoading.value = true
  try {
    const res = await listAlertLogs({
      status: logQuery.status || undefined,
      alertType: logQuery.alertType || undefined,
      level: logQuery.level || undefined,
      warehouseId: logQuery.warehouseId || undefined,
      keyword: logQuery.keyword || undefined,
      page: logQuery.page,
      pageSize: logQuery.pageSize,
    })
    logList.value = res.list || []
    logTotal.value = res.total || 0
  } catch (e: any) {
    ElMessage.error(e?.message || t('inv.alert.loadFailed'))
  } finally {
    logLoading.value = false
  }
}

function resetLogQuery() {
  logQuery.status = 'active'
  logQuery.alertType = ''
  logQuery.level = ''
  logQuery.warehouseId = ''
  logQuery.keyword = ''
  logQuery.page = 1
  loadLogs()
}

function onLogSelectionChange(rows: InvAlertLog[]) {
  selectedLogIds.value = rows.filter((r) => r.status === 'active').map((r) => r.id)
}

async function handleScan() {
  scanning.value = true
  try {
    const res = await scanAlerts()
    ElMessage.success(
      t('inv.alert.scanDone', {
        active: res.activeCount,
        newCount: res.newCount,
        resolved: res.resolvedCount,
      }),
    )
    await loadLogs()
  } catch (e: any) {
    ElMessage.error(e?.message || t('inv.alert.scanFailed'))
  } finally {
    scanning.value = false
  }
}

async function handleResolveOne(row: InvAlertLog) {
  try {
    const { value } = await ElMessageBox.prompt(
      t('inv.alert.resolvePrompt'),
      t('inv.alert.resolveTitle'),
      {
        inputPlaceholder: t('inv.alert.resolvePlaceholder'),
        confirmButtonText: t('inv.alert.confirmResolve'),
        cancelButtonText: t('inv.alert.cancel'),
      },
    )
    await resolveAlertLog(row.id, value)
    ElMessage.success(t('inv.alert.resolveSuccess'))
    await loadLogs()
  } catch (e: any) {
    if (e !== 'cancel' && e !== 'close') {
      ElMessage.error(e?.message || t('inv.alert.resolveFailed'))
    }
  }
}

async function handleBatchResolve() {
  if (selectedLogIds.value.length === 0) return
  try {
    const { value } = await ElMessageBox.prompt(
      t('inv.alert.batchResolvePrompt', { count: selectedLogIds.value.length }),
      t('inv.alert.resolveTitle'),
      {
        inputPlaceholder: t('inv.alert.resolvePlaceholder'),
        confirmButtonText: t('inv.alert.confirmResolve'),
        cancelButtonText: t('inv.alert.cancel'),
      },
    )
    const res = await batchResolveAlertLogs(selectedLogIds.value, value)
    ElMessage.success(t('inv.alert.batchResolveSuccess', { count: res.resolvedCount }))
    selectedLogIds.value = []
    await loadLogs()
  } catch (e: any) {
    if (e !== 'cancel' && e !== 'close') {
      ElMessage.error(e?.message || t('inv.alert.resolveFailed'))
    }
  }
}

function fmtNum(v: string | number | null | undefined) {
  if (v === null || v === undefined || v === '') return '-'
  const n = Number(v)
  return Number.isNaN(n) ? String(v) : n.toFixed(2)
}

// --- Tab 2: 预警规则 ---
const ruleLoading = ref(false)
const ruleList = ref<InvAlertRule[]>([])
const ruleFilterType = ref('')

const ruleDialogVisible = ref(false)
const ruleSaving = ref(false)
const editingRuleId = ref<string | null>(null)
const ruleForm = reactive<AlertRulePayload>({
  ruleName: '',
  alertType: 'below_safety',
  warehouseId: null,
  categoryId: null,
  itemId: null,
  includeInTransit: false,
  nearExpiryDays: 30,
  slowMovingDays: 90,
  cooldownHours: 24,
  enabled: true,
  remark: '',
})

async function loadRules() {
  ruleLoading.value = true
  try {
    ruleList.value = await listAlertRules({ alertType: ruleFilterType.value || undefined })
  } catch (e: any) {
    ElMessage.error(e?.message || t('inv.alert.loadFailed'))
  } finally {
    ruleLoading.value = false
  }
}

function openCreateRule() {
  editingRuleId.value = null
  ruleItemFallback.value = null
  Object.assign(ruleForm, {
    ruleName: '',
    alertType: 'below_safety' as AlertType,
    warehouseId: null,
    categoryId: null,
    itemId: null,
    includeInTransit: false,
    nearExpiryDays: 30,
    slowMovingDays: 90,
    cooldownHours: 24,
    enabled: true,
    remark: '',
  })
  ruleDialogVisible.value = true
  void ensureRuleDialogOptions()
}

function openEditRule(row: InvAlertRule) {
  editingRuleId.value = row.id
  ruleItemFallback.value = row.itemId
    ? { value: row.itemId, label: `${row.itemCode || ''} ${row.itemName || ''}`.trim() || row.itemId }
    : null
  Object.assign(ruleForm, {
    ruleName: row.ruleName,
    alertType: row.alertType,
    warehouseId: row.warehouseId || null,
    categoryId: row.categoryId || null,
    itemId: row.itemId || null,
    includeInTransit: row.includeInTransit,
    nearExpiryDays: row.nearExpiryDays || 30,
    slowMovingDays: row.slowMovingDays || 90,
    cooldownHours: row.cooldownHours || 24,
    enabled: row.enabled,
    remark: row.remark || '',
  })
  ruleDialogVisible.value = true
  void ensureRuleDialogOptions()
}

async function submitRule() {
  if (!ruleForm.ruleName?.trim()) {
    ElMessage.warning(t('inv.alert.ruleNameRequired'))
    return
  }
  ruleSaving.value = true
  try {
    const payload: AlertRulePayload = {
      ...ruleForm,
      ruleName: ruleForm.ruleName.trim(),
      warehouseId: ruleForm.warehouseId || null,
      categoryId: ruleForm.categoryId || null,
      itemId: ruleForm.itemId || null,
    }
    if (editingRuleId.value) {
      await updateAlertRule(editingRuleId.value, payload)
      ElMessage.success(t('inv.alert.ruleUpdated'))
    } else {
      await createAlertRule(payload)
      ElMessage.success(t('inv.alert.ruleCreated'))
    }
    ruleDialogVisible.value = false
    await loadRules()
  } catch (e: any) {
    ElMessage.error(e?.message || t('inv.alert.ruleSaveFailed'))
  } finally {
    ruleSaving.value = false
  }
}

async function handleToggleRule(row: InvAlertRule, val: boolean) {
  try {
    await toggleAlertRule(row.id, val)
    row.enabled = val
    ElMessage.success(val ? t('inv.alert.ruleEnabled') : t('inv.alert.ruleDisabled'))
  } catch (e: any) {
    row.enabled = !val
    ElMessage.error(e?.message || t('inv.alert.ruleSaveFailed'))
  }
}

async function handleDeleteRule(row: InvAlertRule) {
  try {
    await ElMessageBox.confirm(
      t('inv.alert.deleteRuleConfirm', { name: row.ruleName }),
      t('inv.alert.deleteRuleTitle'),
      { type: 'warning' },
    )
    await deleteAlertRule(row.id)
    ElMessage.success(t('inv.alert.ruleDeleted'))
    await loadRules()
  } catch (e: any) {
    if (e !== 'cancel' && e !== 'close') {
      ElMessage.error(e?.message || t('inv.alert.ruleDeleteFailed'))
    }
  }
}

function handleTabChange(name: string | number) {
  if (name === 'rules') {
    loadRules()
  } else {
    loadLogs()
  }
}

onMounted(() => {
  loadLogs()
})
</script>

<template>
  <div class="space-y-3">
    <el-tabs v-model="activeTab" type="border-card" @tab-change="handleTabChange">
      <!-- Tab 1: 预警记录 -->
      <el-tab-pane name="logs" :label="t('inv.alert.tabLogs')">
        <ListPageLayout
          v-model:visible-keys="logVisibleKeys"
          v-model:page="logQuery.page"
          v-model:page-size="logQuery.pageSize"
          :columns="logColumns"
          :loading="logLoading"
          :total="logTotal"
          @reset-columns="resetLogCols"
          @refresh="loadLogs"
          @page-change="loadLogs"
        >
          <template #search>
            <el-select v-model="logQuery.status" clearable :placeholder="t('inv.alert.colStatus')" style="width: 110px" @change="logQuery.page = 1; loadLogs()">
              <el-option value="active" :label="t('inv.alert.statusActive')" />
              <el-option value="resolved" :label="t('inv.alert.statusResolved')" />
            </el-select>
            <el-select v-model="logQuery.alertType" clearable :placeholder="t('inv.alert.colType')" style="width: 150px" @change="logQuery.page = 1; loadLogs()">
              <el-option v-for="o in alertTypeOptions" :key="o.value" :value="o.value" :label="o.label" />
            </el-select>
            <el-select v-model="logQuery.level" clearable :placeholder="t('inv.alert.colLevel')" style="width: 110px" @change="logQuery.page = 1; loadLogs()">
              <el-option value="urgent" :label="t('inv.alert.levelUrgent')" />
              <el-option value="warn" :label="t('inv.alert.levelWarn')" />
            </el-select>
            <el-select v-model="logQuery.warehouseId" clearable filterable :placeholder="t('inv.alert.colWarehouse')" style="width: 160px" @visible-change="(v: boolean) => v && ensureWarehouses()" @change="logQuery.page = 1; loadLogs()">
              <el-option v-for="w in warehouses" :key="w.id" :value="w.id" :label="w.whName" />
            </el-select>
            <el-input
              v-model="logQuery.keyword"
              clearable
              :placeholder="t('inv.alert.searchPlaceholder')"
              style="width: 220px"
              @keyup.enter="logQuery.page = 1; loadLogs()"
              @clear="logQuery.page = 1; loadLogs()"
            />
            <el-button type="primary" @click="logQuery.page = 1; loadLogs()">{{ t('inv.alert.search') }}</el-button>
            <el-button @click="resetLogQuery">{{ t('inv.alert.reset') }}</el-button>
          </template>

          <template #toolbar>
            <el-button v-perm="'inv:alert:scan'" type="primary" :icon="Refresh" :loading="scanning" @click="handleScan">
              {{ t('inv.alert.scanNow') }}
            </el-button>
            <el-button
              v-perm="'inv:alert:manage'"
              type="success"
              plain
              :icon="Check"
              :disabled="selectedLogIds.length === 0"
              @click="handleBatchResolve"
            >
              {{ t('inv.alert.batchResolve') }}
            </el-button>
            <el-button plain :icon="Setting" @click="router.push('/message/channels')">
              {{ t('inv.alert.pushRouteConfig') }}
            </el-button>
          </template>

          <el-table
            v-loading="logLoading"
            :data="logList"
            border
            stripe
            size="small"
            @selection-change="onLogSelectionChange"
          >
            <el-table-column type="selection" width="42" :selectable="(row: InvAlertLog) => row.status === 'active'" />
            <el-table-column v-if="isLogColVisible('level')" prop="level" sortable :label="t('inv.alert.colLevel')" width="84" align="center">
              <template #default="{ row }">
                <el-tag size="small" :type="row.level === 'urgent' ? 'danger' : 'warning'">
                  {{ row.level === 'urgent' ? t('inv.alert.levelUrgent') : t('inv.alert.levelWarn') }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column v-if="isLogColVisible('alertType')" prop="alertType" sortable :label="t('inv.alert.colType')" width="130">
              <template #default="{ row }">
                <el-tag size="small" :type="alertTypeMeta(row.alertType).tagType" effect="plain">
                  {{ alertTypeMeta(row.alertType).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column v-if="isLogColVisible('status')" prop="status" sortable :label="t('inv.alert.colStatus')" width="86" align="center">
              <template #default="{ row }">
                <el-tag size="small" :type="row.status === 'active' ? 'danger' : 'success'">
                  {{ row.status === 'active' ? t('inv.alert.statusActive') : t('inv.alert.statusResolved') }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column v-if="isLogColVisible('warehouseName')" prop="warehouseName" sortable :label="t('inv.alert.colWarehouse')" width="130" show-overflow-tooltip />
            <el-table-column v-if="isLogColVisible('item')" prop="itemCode" sortable :label="t('inv.alert.colItem')" min-width="180" show-overflow-tooltip>
              <template #default="{ row }">
                <span class="font-medium">{{ row.itemCode }}</span>
                <span class="ml-1 text-slate-600">{{ row.itemName }}</span>
                <span v-if="row.spec" class="ml-1 text-xs text-slate-400">({{ row.spec }})</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isLogColVisible('batchNo')" prop="batchNo" sortable :label="t('inv.alert.colBatch')" width="140" show-overflow-tooltip>
              <template #default="{ row }">
                <span v-if="row.batchNo">
                  {{ row.batchNo }}
                  <span v-if="row.expiryDate" class="text-xs text-slate-400">({{ formatDate(row.expiryDate) }})</span>
                </span>
                <span v-else class="text-slate-400">-</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isLogColVisible('currentQty')" prop="currentQty" sortable :sort-method="sortNumeric('currentQty')" :label="t('inv.alert.colCurrentQty')" width="100" align="right">
              <template #default="{ row }">
                <span class="tabular-nums font-medium">{{ fmtNum(row.currentQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isLogColVisible('thresholdQty')" prop="thresholdQty" sortable :sort-method="sortNumeric('thresholdQty')" :label="t('inv.alert.colThreshold')" width="100" align="right">
              <template #default="{ row }">
                <span class="tabular-nums">{{ fmtNum(row.thresholdQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isLogColVisible('suggestQty')" prop="suggestQty" sortable :sort-method="sortNumeric('suggestQty')" :label="t('inv.alert.colSuggestQty')" width="100" align="right">
              <template #default="{ row }">
                <span class="tabular-nums text-blue-600">{{ fmtNum(row.suggestQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isLogColVisible('message')" prop="message" :label="t('inv.alert.colMessage')" min-width="240" show-overflow-tooltip />
            <el-table-column v-if="isLogColVisible('firstRaisedAt')" prop="firstRaisedAt" sortable :label="t('inv.alert.colFirstRaised')" width="160">
              <template #default="{ row }">{{ formatDateTime(row.firstRaisedAt) }}</template>
            </el-table-column>
            <el-table-column v-if="isLogColVisible('lastCheckedAt')" prop="lastCheckedAt" sortable :label="t('inv.alert.colLastChecked')" width="160">
              <template #default="{ row }">{{ formatDateTime(row.lastCheckedAt) }}</template>
            </el-table-column>
            <el-table-column :label="t('inv.alert.colActions')" width="150" fixed="right">
              <template #default="{ row }">
                <el-button
                  v-if="row.status === 'active'"
                  v-perm="'inv:alert:manage'"
                  type="success"
                  link
                  size="small"
                  @click="handleResolveOne(row)"
                >
                  {{ t('inv.alert.resolveAction') }}
                </el-button>
                <el-button type="primary" link size="small" @click="router.push({ path: '/inv/stock', query: { keyword: row.itemCode } })">
                  {{ t('inv.alert.viewStock') }}
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </ListPageLayout>
      </el-tab-pane>

      <!-- Tab 2: 预警规则 -->
      <el-tab-pane name="rules" :label="t('inv.alert.tabRules')">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <el-select v-model="ruleFilterType" clearable :placeholder="t('inv.alert.colType')" style="width: 160px" @change="loadRules">
              <el-option v-for="o in alertTypeOptions" :key="o.value" :value="o.value" :label="o.label" />
            </el-select>
            <el-button :icon="Refresh" @click="loadRules">{{ t('inv.alert.refresh') }}</el-button>
          </div>
          <div class="flex items-center gap-2">
            <el-button plain :icon="Bell" @click="router.push('/message/channels')">
              {{ t('inv.alert.pushRouteConfig') }}
            </el-button>
            <el-button v-perm="'inv:alert:manage'" type="primary" :icon="Plus" @click="openCreateRule">
              {{ t('inv.alert.addRule') }}
            </el-button>
          </div>
        </div>

        <el-table v-loading="ruleLoading" :data="ruleList" border stripe size="small">
          <el-table-column prop="ruleName" sortable :label="t('inv.alert.ruleName')" min-width="180" show-overflow-tooltip />
          <el-table-column prop="alertType" sortable :label="t('inv.alert.colType')" width="130">
            <template #default="{ row }">
              <el-tag size="small" :type="alertTypeMeta(row.alertType).tagType" effect="plain">
                {{ alertTypeMeta(row.alertType).label }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('inv.alert.scope')" min-width="200" show-overflow-tooltip>
            <template #default="{ row }">
              <span>{{ row.warehouseName || t('inv.alert.allWarehouses') }}</span>
              <span class="mx-1 text-slate-300">/</span>
              <span>{{ row.categoryName || t('inv.alert.allCategories') }}</span>
              <span v-if="row.itemCode" class="ml-1 text-blue-600">· {{ row.itemCode }} {{ row.itemName }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('inv.alert.params')" min-width="200">
            <template #default="{ row }">
              <span v-if="isQtyType(row.alertType)">
                {{ row.includeInTransit ? t('inv.alert.includeTransitYes') : t('inv.alert.includeTransitNo') }}
              </span>
              <span v-else-if="row.alertType === 'near_expiry'">
                {{ t('inv.alert.nearExpiryParam', { days: row.nearExpiryDays }) }}
              </span>
              <span v-else-if="row.alertType === 'slow_moving'">
                {{ t('inv.alert.slowMovingParam', { days: row.slowMovingDays }) }}
              </span>
              <span v-else>-</span>
              <span class="ml-2 text-xs text-slate-400">
                ({{ t('inv.alert.cooldownParam', { hours: row.cooldownHours || 24 }) }})
              </span>
            </template>
          </el-table-column>
          <el-table-column prop="enabled" sortable :label="t('inv.alert.enabled')" width="90" align="center">
            <template #default="{ row }">
              <el-switch
                :model-value="row.enabled"
                @change="(val: string | number | boolean) => handleToggleRule(row, Boolean(val))"
              />
            </template>
          </el-table-column>
          <el-table-column prop="remark" :label="t('inv.alert.remark')" min-width="150" show-overflow-tooltip />
          <el-table-column :label="t('inv.alert.colActions')" width="130" fixed="right">
            <template #default="{ row }">
              <el-button v-perm="'inv:alert:manage'" type="primary" link size="small" :icon="Edit" @click="openEditRule(row)">
                {{ t('inv.alert.edit') }}
              </el-button>
              <el-button v-perm="'inv:alert:manage'" type="danger" link size="small" :icon="Delete" @click="handleDeleteRule(row)">
                {{ t('inv.alert.delete') }}
              </el-button>
            </template>
          </el-table-column>
        </el-table>
      </el-tab-pane>
    </el-tabs>

    <!-- 规则新建/编辑弹窗 -->
    <el-dialog
      v-model="ruleDialogVisible"
      :title="editingRuleId ? t('inv.alert.editRuleTitle') : t('inv.alert.createRuleTitle')"
      width="560px"
      destroy-on-close
    >
      <el-form label-width="120px" size="default">
        <el-form-item :label="t('inv.alert.ruleName')" required>
          <el-input v-model="ruleForm.ruleName" maxlength="120" :placeholder="t('inv.alert.ruleNamePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('inv.alert.colType')" required>
          <el-select v-model="ruleForm.alertType" style="width: 100%">
            <el-option v-for="o in alertTypeOptions" :key="o.value" :value="o.value" :label="o.label" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.alert.colWarehouse')">
          <el-select v-model="ruleForm.warehouseId" clearable filterable style="width: 100%" :placeholder="t('inv.alert.allWarehouses')">
            <el-option v-for="w in warehouses" :key="w.id" :value="w.id" :label="`${w.whCode} ${w.whName}`" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.alert.category')">
          <el-select v-model="ruleForm.categoryId" clearable filterable style="width: 100%" :placeholder="t('inv.alert.allCategories')">
            <el-option v-for="c in categories" :key="c.id" :value="c.id" :label="c.catName" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.alert.colItem')">
          <RemoteSelect
            v-model="ruleForm.itemId"
            :fetcher="pageInvItems"
            :label-formatter="(it: any) => `${it.itemCode} ${it.itemName}`"
            :fallback-option="ruleItemFallback"
            clearable
            style="width: 100%"
            :placeholder="t('inv.alert.allItems')"
          />
        </el-form-item>
        <el-form-item v-if="isQtyType(ruleForm.alertType)" :label="t('inv.alert.includeInTransit')">
          <el-switch v-model="ruleForm.includeInTransit" />
        </el-form-item>
        <el-form-item v-if="ruleForm.alertType === 'near_expiry'" :label="t('inv.alert.nearExpiryDays')">
          <el-input-number v-model="ruleForm.nearExpiryDays" :min="1" :max="365" />
        </el-form-item>
        <el-form-item v-if="ruleForm.alertType === 'slow_moving'" :label="t('inv.alert.slowMovingDays')">
          <el-input-number v-model="ruleForm.slowMovingDays" :min="1" :max="1095" />
        </el-form-item>
        <el-form-item :label="t('inv.alert.cooldownHours')">
          <el-input-number v-model="ruleForm.cooldownHours" :min="1" :max="720" />
          <span class="ml-2 text-xs text-slate-400">{{ t('inv.alert.cooldownHint') }}</span>
        </el-form-item>
        <el-form-item :label="t('inv.alert.enabled')">
          <el-switch v-model="ruleForm.enabled" />
        </el-form-item>
        <el-form-item :label="t('inv.alert.remark')">
          <el-input v-model="ruleForm.remark" type="textarea" :rows="2" maxlength="255" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="ruleDialogVisible = false">{{ t('inv.alert.cancel') }}</el-button>
        <el-button type="primary" :loading="ruleSaving" @click="submitRule">{{ t('inv.alert.save') }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>
