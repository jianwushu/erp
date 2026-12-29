<script setup lang="ts">
import { computed, h, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  CopyDocument,
  Delete,
  Document,
  Plus,
  Promotion,
  Refresh,
  Search,
  Setting,
} from '@element-plus/icons-vue'
import { useTable } from '@/kernel/composables/useTable'
import { ListPageLayout, RemoteSelect, sortNumeric, useColumnConfig, type ColumnDef } from '@/erp-kit'
import {
  batchPushOrdersToMes,
  getMesConfig,
  listMesPushLogs,
  listMesPushOrders,
  pageMfgItems,
  pushOrderToMes,
  saveMesConfig,
  type MesConfigView,
  type MesPushLogView,
  type MesPushOrderView,
} from '@/modules/erp/mfg/api'

const { t } = useI18n()

const activeTab = ref<'orders' | 'logs'>('orders')

// ==================== 格式化 ====================

const fmtQty = (v?: string | number | null) => {
  if (v === null || v === undefined || v === '') return '0'
  const n = Number(v)
  if (!Number.isFinite(n)) return String(v)
  return String(Math.round(n * 1e6) / 1e6)
}

const fmtDate = (v?: string | null) => (v ? String(v).slice(0, 10) : '-')

const fmtDateTime = (v?: string | null) => {
  if (!v) return '-'
  const d = new Date(v)
  if (Number.isNaN(d.getTime())) return String(v).slice(0, 19).replace('T', ' ')
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

const prettyJson = (raw?: string | null) => {
  if (!raw) return ''
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}

// ==================== MES 接口配置 ====================

const mesConfig = ref<MesConfigView | null>(null)
const configDialogVisible = ref(false)
const configSaving = ref(false)

interface HeaderRow {
  key: string
  value: string
}

const configForm = reactive({
  name: '默认MES接口',
  endpointUrl: '',
  httpMethod: 'POST',
  authType: 'none',
  authHeader: 'Authorization',
  authUsername: '',
  authToken: '',
  clearAuthToken: false,
  timeoutSeconds: 15,
  enabled: true,
  remark: '',
  customHeadersList: [] as HeaderRow[],
})

const mesReady = computed(() => Boolean(mesConfig.value?.configured && mesConfig.value?.enabled))

const configStatusMeta = computed(() => {
  if (!mesConfig.value?.configured) {
    return { type: 'warning' as const, text: t('mfg.mesPush.configStatus.unconfigured') }
  }
  if (!mesConfig.value.enabled) {
    return { type: 'info' as const, text: t('mfg.mesPush.configStatus.disabled') }
  }
  return {
    type: 'success' as const,
    text: t('mfg.mesPush.configStatus.enabled', { name: mesConfig.value.name || 'MES' }),
  }
})

async function loadMesConfig() {
  try {
    mesConfig.value = await getMesConfig()
  } catch {
    mesConfig.value = null
  }
}

function openConfigDialog() {
  const cfg = mesConfig.value
  configForm.name = cfg?.name || '默认MES接口'
  configForm.endpointUrl = cfg?.endpointUrl || ''
  configForm.httpMethod = cfg?.httpMethod || 'POST'
  configForm.authType = cfg?.authType || 'none'
  configForm.authHeader = cfg?.authHeader || 'Authorization'
  configForm.authUsername = cfg?.authUsername || ''
  configForm.authToken = ''
  configForm.clearAuthToken = false
  configForm.timeoutSeconds = cfg?.timeoutSeconds || 15
  configForm.enabled = cfg?.enabled ?? true
  configForm.remark = cfg?.remark || ''
  const headers = cfg?.customHeaders || {}
  configForm.customHeadersList = Object.entries(headers).map(([key, value]) => ({ key, value }))
  configDialogVisible.value = true
}

function addHeaderRow() {
  configForm.customHeadersList.push({ key: '', value: '' })
}

function removeHeaderRow(idx: number) {
  configForm.customHeadersList.splice(idx, 1)
}

async function onSaveConfig() {
  const endpoint = configForm.endpointUrl.trim()
  if (!/^https?:\/\/.+/i.test(endpoint)) {
    ElMessage.warning(t('mfg.mesPush.messages.endpointRequired'))
    return
  }
  const customHeaders: Record<string, string> = {}
  for (const row of configForm.customHeadersList) {
    const k = row.key.trim()
    if (k) customHeaders[k] = row.value.trim()
  }
  configSaving.value = true
  try {
    mesConfig.value = await saveMesConfig({
      name: configForm.name.trim() || '默认MES接口',
      endpointUrl: endpoint,
      httpMethod: configForm.httpMethod,
      authType: configForm.authType,
      authHeader: configForm.authHeader.trim() || 'Authorization',
      authUsername: configForm.authUsername.trim(),
      authToken: configForm.authToken.trim() || undefined,
      clearAuthToken: configForm.clearAuthToken,
      customHeaders,
      timeoutSeconds: configForm.timeoutSeconds || 15,
      enabled: configForm.enabled,
      remark: configForm.remark.trim(),
    })
    ElMessage.success(t('mfg.mesPush.messages.configSaved'))
    configDialogVisible.value = false
  } finally {
    configSaving.value = false
  }
}

// ==================== Tab 1：已下达工单 ====================

const {
  list: orderRows,
  total: orderTotal,
  page: orderPage,
  pageSize: orderPageSize,
  loading: orderLoading,
  query: orderQuery,
  load: loadOrders,
  search: searchOrders,
  reset: resetOrders,
} = useTable<MesPushOrderView>(listMesPushOrders, {
  billNo: '',
  itemId: '',
  planTrackNo: '',
  pushStatus: '',
})

const orderColumnDefs = computed<ColumnDef[]>(() => [
  { key: 'billNo', label: t('mfg.mesPush.columns.billNo'), locked: true },
  { key: 'billDate', label: t('mfg.mesPush.columns.billDate') },
  { key: 'item', label: t('mfg.mesPush.columns.item') },
  { key: 'bomVersion', label: t('mfg.mesPush.columns.bomVersion') },
  { key: 'planQty', label: t('mfg.mesPush.columns.planQty') },
  { key: 'planSchedule', label: t('mfg.mesPush.columns.planSchedule') },
  { key: 'targetWh', label: t('mfg.mesPush.columns.targetWh') },
  { key: 'trackNo', label: t('mfg.mesPush.columns.trackNo'), defaultVisible: false },
  { key: 'releasedAt', label: t('mfg.mesPush.columns.releasedAt') },
  { key: 'pushStatus', label: t('mfg.mesPush.columns.pushStatus') },
  { key: 'lastPushError', label: t('mfg.mesPush.columns.errorMessage') },
  { key: 'lastPushAt', label: t('mfg.mesPush.columns.lastPushAt') },
])

const {
  visibleKeys: orderVisibleKeys,
  isVisible: isOrderColVisible,
  resetColumns: resetOrderColumns,
} = useColumnConfig('mfg.mesPush.orders', orderColumnDefs)

const selectedOrders = ref<MesPushOrderView[]>([])
const pushingOrderId = ref('')
const batchPushing = ref(false)

function onSelectionChange(rows: MesPushOrderView[]) {
  selectedOrders.value = rows
}

function pushStatusMeta(status?: string) {
  if (status === 'success') {
    return { type: 'success' as const, label: t('mfg.mesPush.pushStatus.success') }
  }
  if (status === 'failed') {
    return { type: 'danger' as const, label: t('mfg.mesPush.pushStatus.failed') }
  }
  return { type: 'info' as const, label: t('mfg.mesPush.pushStatus.unpushed') }
}

async function onPushSingle(row: MesPushOrderView) {
  if (!mesReady.value) {
    ElMessage.warning(t('mfg.mesPush.messages.configRequired'))
    openConfigDialog()
    return
  }
  await ElMessageBox.confirm(
    t('mfg.mesPush.confirm.pushSingle', { billNo: row.billNo }),
    t('mfg.mesPush.actions.push'),
    { type: 'info' },
  )
  pushingOrderId.value = row.id
  try {
    const log = await pushOrderToMes(row.id)
    if (log.status === 'success') {
      ElMessage.success(
        t('mfg.mesPush.messages.pushSuccess', {
          billNo: row.billNo,
          status: log.responseStatus,
          ms: log.durationMs,
        }),
      )
    } else {
      ElMessage.error({
        message: t('mfg.mesPush.messages.pushFailed', {
          billNo: row.billNo,
          error: log.errorMessage || `HTTP ${log.responseStatus}`,
        }),
        duration: 8000,
        showClose: true,
      })
    }
    await loadOrders()
    if (logsLoaded.value) {
      await loadLogs()
    }
  } finally {
    pushingOrderId.value = ''
  }
}

async function onBatchPush() {
  if (!selectedOrders.value.length) {
    ElMessage.warning(t('mfg.mesPush.messages.selectOrdersFirst'))
    return
  }
  if (!mesReady.value) {
    ElMessage.warning(t('mfg.mesPush.messages.configRequired'))
    openConfigDialog()
    return
  }
  await ElMessageBox.confirm(
    t('mfg.mesPush.confirm.batchPush', { count: selectedOrders.value.length }),
    t('mfg.mesPush.actions.batchPush'),
    { type: 'info' },
  )
  batchPushing.value = true
  try {
    const res = await batchPushOrdersToMes(selectedOrders.value.map((r) => r.id))
    const msg = t('mfg.mesPush.messages.batchDone', {
      success: res.successCount,
      fail: res.failCount,
    })
    if (res.failCount > 0) {
      const failedItems = (res.results || []).filter((item) => item.status === 'failed')
      const detailLines = failedItems
        .slice(0, 10)
        .map((item) => `${item.orderBillNo || item.orderId}: ${item.errorMessage || '-'}`)
      if (failedItems.length > 10) {
        detailLines.push(`... (${failedItems.length})`)
      }
      await ElMessageBox.alert(
        h(
          'div',
          {
            style:
              'white-space: pre-wrap; word-break: break-all; max-height: 360px; overflow-y: auto; line-height: 1.5;',
          },
          [
            h('div', { style: 'font-weight: 500; margin-bottom: 8px;' }, msg),
            ...detailLines.map((line) =>
              h(
                'div',
                { style: 'color: var(--el-color-danger); font-size: 12px; margin-bottom: 4px;' },
                line,
              ),
            ),
          ],
        ),
        t('mfg.mesPush.actions.batchPush'),
        { type: 'error' },
      ).catch(() => {})
    } else {
      ElMessage.success(msg)
    }
    await loadOrders()
    if (logsLoaded.value) {
      await loadLogs()
    }
  } finally {
    batchPushing.value = false
  }
}

function jumpToOrderLogs(billNo: string) {
  logQuery.orderBillNo = billNo
  logQuery.status = ''
  activeTab.value = 'logs'
  logsLoaded.value = true
  searchLogs()
}

// ==================== Tab 2：调用日志 ====================

const logsLoaded = ref(false)
const {
  list: logRows,
  total: logTotal,
  page: logPage,
  pageSize: logPageSize,
  loading: logLoading,
  query: logQuery,
  load: loadLogs,
  search: searchLogs,
  reset: resetLogs,
} = useTable<MesPushLogView>(listMesPushLogs, {
  orderBillNo: '',
  status: '',
})

const logColumnDefs = computed<ColumnDef[]>(() => [
  { key: 'pushedAt', label: t('mfg.mesPush.columns.pushedAt'), locked: true },
  { key: 'orderBillNo', label: t('mfg.mesPush.columns.billNo'), locked: true },
  { key: 'item', label: t('mfg.mesPush.columns.item') },
  { key: 'planQty', label: t('mfg.mesPush.columns.planQty') },
  { key: 'endpoint', label: t('mfg.mesPush.columns.endpoint') },
  { key: 'status', label: t('mfg.mesPush.columns.callResult') },
  { key: 'responseStatus', label: t('mfg.mesPush.columns.httpStatus') },
  { key: 'durationMs', label: t('mfg.mesPush.columns.durationMs') },
  { key: 'pushedBy', label: t('mfg.mesPush.columns.pushedBy') },
  { key: 'errorMessage', label: t('mfg.mesPush.columns.errorMessage') },
])

const {
  visibleKeys: logVisibleKeys,
  isVisible: isLogColVisible,
  resetColumns: resetLogColumns,
} = useColumnConfig('mfg.mesPush.logs', logColumnDefs)

const logDrawerVisible = ref(false)
const activeLog = ref<MesPushLogView | null>(null)

function openLogDrawer(row: MesPushLogView) {
  activeLog.value = row
  logDrawerVisible.value = true
}

async function copyText(text: string) {
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success(t('mfg.mesPush.messages.copied'))
  } catch {
    // 忽略无剪贴板权限的环境异常
  }
}

function onTabChange(name: string | number) {
  if (name === 'logs') {
    logsLoaded.value = true
    loadLogs()
  }
}

onMounted(() => {
  loadMesConfig()
  loadOrders()
})
</script>

<template>
  <div class="flex flex-col h-full">
    <el-tabs v-model="activeTab" class="px-1" @tab-change="onTabChange">
      <el-tab-pane :label="t('mfg.mesPush.tabs.orders')" name="orders" />
      <el-tab-pane :label="t('mfg.mesPush.tabs.logs')" name="logs" />
    </el-tabs>

    <!-- Tab 1：已下达工单 -->
    <div v-if="activeTab === 'orders'" class="flex-1 min-h-0">
      <ListPageLayout
        v-model:visible-keys="orderVisibleKeys"
        v-model:page="orderPage"
        v-model:page-size="orderPageSize"
        :loading="orderLoading"
        :columns="orderColumnDefs"
        :total="orderTotal"
        @refresh="loadOrders"
        @page-change="loadOrders"
        @reset-columns="resetOrderColumns"
      >
        <template #search>
          <el-form :inline="true" @submit.prevent="searchOrders">
            <el-form-item :label="t('mfg.mesPush.search.billNo')">
              <el-input
                v-model="orderQuery.billNo"
                :placeholder="t('mfg.mesPush.search.billNoPlaceholder')"
                clearable
                style="width: 170px"
                @keyup.enter="searchOrders"
              />
            </el-form-item>
            <el-form-item :label="t('mfg.mesPush.search.item')">
              <RemoteSelect
                v-model="orderQuery.itemId"
                :fetcher="pageMfgItems"
                :label-formatter="(it: any) => `${it.itemCode} ${it.itemName}`"
                :placeholder="t('mfg.mesPush.search.itemPlaceholder')"
                clearable
                style="width: 210px"
              />
            </el-form-item>
            <el-form-item :label="t('mfg.mesPush.search.trackNo')">
              <el-input
                v-model="orderQuery.planTrackNo"
                :placeholder="t('mfg.mesPush.search.trackNoPlaceholder')"
                clearable
                style="width: 150px"
                @keyup.enter="searchOrders"
              />
            </el-form-item>
            <el-form-item :label="t('mfg.mesPush.search.pushStatus')">
              <el-select
                v-model="orderQuery.pushStatus"
                :placeholder="t('mfg.common.placeholders.all')"
                clearable
                style="width: 130px"
              >
                <el-option :label="t('mfg.mesPush.pushStatus.unpushed')" value="unpushed" />
                <el-option :label="t('mfg.mesPush.pushStatus.success')" value="success" />
                <el-option :label="t('mfg.mesPush.pushStatus.failed')" value="failed" />
              </el-select>
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :icon="Search" native-type="submit">
                {{ t('mfg.common.actions.search') }}
              </el-button>
              <el-button :icon="Refresh" @click="resetOrders">
                {{ t('mfg.common.actions.reset') }}
              </el-button>
            </el-form-item>
          </el-form>
        </template>

        <template #toolbar>
          <el-button
            v-perm="'mfg:mes_push:config'"
            type="primary"
            plain
            :icon="Setting"
            @click="openConfigDialog"
          >
            {{ t('mfg.mesPush.actions.configMes') }}
          </el-button>
          <el-button
            v-perm="'mfg:mes_push:execute'"
            type="primary"
            :icon="Promotion"
            :loading="batchPushing"
            :disabled="!selectedOrders.length"
            @click="onBatchPush"
          >
            {{ t('mfg.mesPush.actions.batchPush') }}
            <span v-if="selectedOrders.length" class="ml-1">({{ selectedOrders.length }})</span>
          </el-button>
          <el-tooltip
            v-if="mesConfig?.endpointUrl"
            :content="`${mesConfig.httpMethod} ${mesConfig.endpointUrl}`"
            placement="top"
          >
            <el-tag :type="configStatusMeta.type" effect="light" class="ml-2">
              {{ configStatusMeta.text }}
            </el-tag>
          </el-tooltip>
          <el-tag v-else :type="configStatusMeta.type" effect="light" class="ml-2">
            {{ configStatusMeta.text }}
          </el-tag>
        </template>

        <el-table
          :data="orderRows"
          v-loading="orderLoading"
          height="100%"
          border
          stripe
          @selection-change="onSelectionChange"
        >
          <el-table-column type="selection" width="46" fixed="left" />
          <el-table-column
            v-if="isOrderColVisible('billNo')"
            prop="billNo"
            sortable
            :label="t('mfg.mesPush.columns.billNo')"
            min-width="155"
            fixed="left"
          >
            <template #default="{ row }">
              <span class="font-mono font-medium">{{ row.billNo }}</span>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isOrderColVisible('billDate')"
            prop="billDate"
            sortable
            :label="t('mfg.mesPush.columns.billDate')"
            width="112"
          >
            <template #default="{ row }">{{ fmtDate(row.billDate) }}</template>
          </el-table-column>
          <el-table-column
            v-if="isOrderColVisible('item')"
            prop="itemName"
            sortable
            :label="t('mfg.mesPush.columns.item')"
            min-width="200"
            show-overflow-tooltip
          >
            <template #default="{ row }">
              <div class="leading-tight">
                <div class="font-medium">{{ row.itemName || '-' }}</div>
                <div class="text-xs text-gray-500">
                  {{ row.itemCode }}<span v-if="row.spec"> · {{ row.spec }}</span><span v-if="row.model"> · {{ row.model }}</span>
                </div>
              </div>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isOrderColVisible('bomVersion')"
            prop="bomVersion"
            sortable
            :label="t('mfg.mesPush.columns.bomVersion')"
            width="96"
          >
            <template #default="{ row }">{{ row.bomVersion || '-' }}</template>
          </el-table-column>
          <el-table-column
            v-if="isOrderColVisible('planQty')"
            prop="planQty"
            sortable
            :sort-method="sortNumeric('planQty')"
            :label="t('mfg.mesPush.columns.planQty')"
            width="120"
            align="right"
          >
            <template #default="{ row }">
              <span class="font-mono">{{ fmtQty(row.planQty) }}</span>
              <span v-if="row.unitName" class="text-xs text-gray-500 ml-1">{{ row.unitName }}</span>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isOrderColVisible('planSchedule')"
            prop="planStartDate"
            sortable
            :label="t('mfg.mesPush.columns.planSchedule')"
            width="190"
          >
            <template #default="{ row }">
              <span v-if="row.planStartDate || row.planEndDate" class="text-xs">
                {{ fmtDate(row.planStartDate) }} ~ {{ fmtDate(row.planEndDate) }}
              </span>
              <span v-else>-</span>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isOrderColVisible('targetWh')"
            prop="targetWhName"
            sortable
            :label="t('mfg.mesPush.columns.targetWh')"
            min-width="120"
            show-overflow-tooltip
          >
            <template #default="{ row }">{{ row.targetWhName || '-' }}</template>
          </el-table-column>
          <el-table-column
            v-if="isOrderColVisible('trackNo')"
            prop="planTrackNo"
            sortable
            :label="t('mfg.mesPush.columns.trackNo')"
            min-width="120"
            show-overflow-tooltip
          >
            <template #default="{ row }">{{ row.planTrackNo || '-' }}</template>
          </el-table-column>
          <el-table-column
            v-if="isOrderColVisible('releasedAt')"
            prop="releasedAt"
            sortable
            :label="t('mfg.mesPush.columns.releasedAt')"
            width="160"
          >
            <template #default="{ row }">{{ fmtDateTime(row.releasedAt) }}</template>
          </el-table-column>
          <el-table-column
            v-if="isOrderColVisible('pushStatus')"
            prop="lastPushStatus"
            sortable
            :label="t('mfg.mesPush.columns.pushStatus')"
            width="140"
          >
            <template #default="{ row }">
              <el-tooltip
                v-if="row.lastPushStatus === 'failed' && row.lastPushError"
                :content="row.lastPushError"
                placement="top"
                popper-style="max-width: 460px; white-space: pre-wrap; word-break: break-all"
              >
                <el-tag :type="pushStatusMeta(row.lastPushStatus).type" size="small">
                  {{ pushStatusMeta(row.lastPushStatus).label }}
                </el-tag>
              </el-tooltip>
              <el-tag v-else :type="pushStatusMeta(row.lastPushStatus).type" size="small">
                {{ pushStatusMeta(row.lastPushStatus).label }}
              </el-tag>
              <span v-if="row.pushCount > 0" class="text-xs text-gray-500 ml-1">
                ({{ t('mfg.mesPush.columns.pushCountBadge', { count: row.pushCount }) }})
              </span>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isOrderColVisible('lastPushError')"
            prop="lastPushError"
            :label="t('mfg.mesPush.columns.errorMessage')"
            min-width="200"
            show-overflow-tooltip
          >
            <template #default="{ row }">
              <span
                v-if="row.lastPushStatus === 'failed' && row.lastPushError"
                class="text-red-500 text-xs"
              >
                {{ row.lastPushError }}
              </span>
              <span v-else class="text-gray-400">-</span>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isOrderColVisible('lastPushAt')"
            prop="lastPushAt"
            sortable
            :label="t('mfg.mesPush.columns.lastPushAt')"
            width="160"
          >
            <template #default="{ row }">{{ fmtDateTime(row.lastPushAt) }}</template>
          </el-table-column>
          <el-table-column :label="t('mfg.common.fields.operation')" width="150" fixed="right">
            <template #default="{ row }">
              <div class="ba-row-actions">
                <el-button
                  v-perm="'mfg:mes_push:execute'"
                  link
                  type="primary"
                  :icon="Promotion"
                  :loading="pushingOrderId === row.id"
                  @click="onPushSingle(row)"
                >
                  {{ row.pushCount > 0 ? t('mfg.mesPush.actions.rePush') : t('mfg.mesPush.actions.push') }}
                </el-button>
                <el-button
                  v-if="row.pushCount > 0"
                  link
                  type="info"
                  :icon="Document"
                  @click="jumpToOrderLogs(row.billNo)"
                >
                  {{ t('mfg.mesPush.actions.viewLogs') }}
                </el-button>
              </div>
            </template>
          </el-table-column>
        </el-table>
      </ListPageLayout>
    </div>

    <!-- Tab 2：调用日志 -->
    <div v-else class="flex-1 min-h-0">
      <ListPageLayout
        v-model:visible-keys="logVisibleKeys"
        v-model:page="logPage"
        v-model:page-size="logPageSize"
        :loading="logLoading"
        :columns="logColumnDefs"
        :total="logTotal"
        @refresh="loadLogs"
        @page-change="loadLogs"
        @reset-columns="resetLogColumns"
      >
        <template #search>
          <el-form :inline="true" @submit.prevent="searchLogs">
            <el-form-item :label="t('mfg.mesPush.search.billNo')">
              <el-input
                v-model="logQuery.orderBillNo"
                :placeholder="t('mfg.mesPush.search.billNoPlaceholder')"
                clearable
                style="width: 180px"
                @keyup.enter="searchLogs"
              />
            </el-form-item>
            <el-form-item :label="t('mfg.mesPush.search.callStatus')">
              <el-select
                v-model="logQuery.status"
                :placeholder="t('mfg.common.placeholders.all')"
                clearable
                style="width: 130px"
              >
                <el-option :label="t('mfg.mesPush.pushStatus.success')" value="success" />
                <el-option :label="t('mfg.mesPush.pushStatus.failed')" value="failed" />
              </el-select>
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :icon="Search" native-type="submit">
                {{ t('mfg.common.actions.search') }}
              </el-button>
              <el-button :icon="Refresh" @click="resetLogs">
                {{ t('mfg.common.actions.reset') }}
              </el-button>
            </el-form-item>
          </el-form>
        </template>

        <el-table :data="logRows" v-loading="logLoading" height="100%" border stripe>
          <el-table-column
            v-if="isLogColVisible('pushedAt')"
            prop="pushedAt"
            sortable
            :label="t('mfg.mesPush.columns.pushedAt')"
            width="165"
            fixed="left"
          >
            <template #default="{ row }">{{ fmtDateTime(row.pushedAt) }}</template>
          </el-table-column>
          <el-table-column
            v-if="isLogColVisible('orderBillNo')"
            prop="orderBillNo"
            sortable
            :label="t('mfg.mesPush.columns.billNo')"
            min-width="150"
            fixed="left"
          >
            <template #default="{ row }">
              <span class="font-mono font-medium">{{ row.orderBillNo }}</span>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isLogColVisible('item')"
            prop="itemCode"
            sortable
            :label="t('mfg.mesPush.columns.item')"
            min-width="180"
            show-overflow-tooltip
          >
            <template #default="{ row }">
              <span>{{ row.itemCode }} {{ row.itemName }}</span>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isLogColVisible('planQty')"
            prop="planQty"
            sortable
            :sort-method="sortNumeric('planQty')"
            :label="t('mfg.mesPush.columns.planQty')"
            width="105"
            align="right"
          >
            <template #default="{ row }">
              <span class="font-mono">{{ fmtQty(row.planQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isLogColVisible('endpoint')"
            prop="endpointUrl"
            sortable
            :label="t('mfg.mesPush.columns.endpoint')"
            min-width="240"
            show-overflow-tooltip
          >
            <template #default="{ row }">
              <el-tag size="small" effect="plain" class="mr-1">{{ row.httpMethod }}</el-tag>
              <span class="font-mono text-xs">{{ row.endpointUrl }}</span>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isLogColVisible('status')"
            prop="status"
            sortable
            :label="t('mfg.mesPush.columns.callResult')"
            width="100"
          >
            <template #default="{ row }">
              <el-tag :type="row.status === 'success' ? 'success' : 'danger'" size="small">
                {{
                  row.status === 'success'
                    ? t('mfg.mesPush.pushStatus.success')
                    : t('mfg.mesPush.pushStatus.failed')
                }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isLogColVisible('responseStatus')"
            prop="responseStatus"
            sortable
            :sort-method="sortNumeric('responseStatus')"
            :label="t('mfg.mesPush.columns.httpStatus')"
            width="105"
            align="center"
          >
            <template #default="{ row }">
              <span v-if="row.responseStatus" class="font-mono">{{ row.responseStatus }}</span>
              <span v-else class="text-gray-400">-</span>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isLogColVisible('durationMs')"
            prop="durationMs"
            sortable
            :sort-method="sortNumeric('durationMs')"
            :label="t('mfg.mesPush.columns.durationMs')"
            width="95"
            align="right"
          >
            <template #default="{ row }">
              <span class="font-mono">{{ row.durationMs }}</span>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isLogColVisible('pushedBy')"
            prop="pushedByName"
            sortable
            :label="t('mfg.mesPush.columns.pushedBy')"
            width="110"
            show-overflow-tooltip
          >
            <template #default="{ row }">{{ row.pushedByName || '-' }}</template>
          </el-table-column>
          <el-table-column
            v-if="isLogColVisible('errorMessage')"
            prop="errorMessage"
            :label="t('mfg.mesPush.columns.errorMessage')"
            min-width="200"
            show-overflow-tooltip
          >
            <template #default="{ row }">
              <span v-if="row.errorMessage" class="text-red-500 text-xs">{{ row.errorMessage }}</span>
              <span v-else class="text-gray-400">-</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('mfg.common.fields.operation')" width="110" fixed="right">
            <template #default="{ row }">
              <el-button link type="primary" :icon="Document" @click="openLogDrawer(row)">
                {{ t('mfg.mesPush.actions.viewPayload') }}
              </el-button>
            </template>
          </el-table-column>
        </el-table>
      </ListPageLayout>
    </div>

    <!-- MES 接口配置弹窗 -->
    <el-dialog
      v-model="configDialogVisible"
      :title="t('mfg.mesPush.configDialog.title')"
      width="620px"
      destroy-on-close
    >
      <el-form :model="configForm" label-width="115px">
        <el-form-item :label="t('mfg.mesPush.configDialog.name')">
          <el-input
            v-model="configForm.name"
            :placeholder="t('mfg.mesPush.configDialog.namePlaceholder')"
            maxlength="128"
          />
        </el-form-item>
        <el-form-item :label="t('mfg.mesPush.configDialog.endpointUrl')" required>
          <el-input
            v-model="configForm.endpointUrl"
            :placeholder="t('mfg.mesPush.configDialog.endpointUrlPlaceholder')"
            maxlength="512"
          />
        </el-form-item>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item :label="t('mfg.mesPush.configDialog.httpMethod')">
              <el-select v-model="configForm.httpMethod" style="width: 100%">
                <el-option label="POST" value="POST" />
                <el-option label="PUT" value="PUT" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item :label="t('mfg.mesPush.configDialog.timeoutSeconds')">
              <el-input-number
                v-model="configForm.timeoutSeconds"
                :min="1"
                :max="120"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item :label="t('mfg.mesPush.configDialog.authType')">
          <el-select v-model="configForm.authType" style="width: 100%">
            <el-option :label="t('mfg.mesPush.configDialog.authNone')" value="none" />
            <el-option :label="t('mfg.mesPush.configDialog.authBearer')" value="bearer" />
            <el-option :label="t('mfg.mesPush.configDialog.authBasic')" value="basic" />
            <el-option :label="t('mfg.mesPush.configDialog.authApiKey')" value="api_key" />
          </el-select>
        </el-form-item>
        <el-form-item
          v-if="configForm.authType === 'api_key'"
          :label="t('mfg.mesPush.configDialog.authHeader')"
        >
          <el-input
            v-model="configForm.authHeader"
            :placeholder="t('mfg.mesPush.configDialog.authHeaderPlaceholder')"
          />
        </el-form-item>
        <el-form-item
          v-if="configForm.authType === 'basic'"
          :label="t('mfg.mesPush.configDialog.authUsername')"
        >
          <el-input
            v-model="configForm.authUsername"
            :placeholder="t('mfg.mesPush.configDialog.authUsernamePlaceholder')"
          />
        </el-form-item>
        <el-form-item
          v-if="configForm.authType !== 'none'"
          :label="
            configForm.authType === 'basic'
              ? t('mfg.mesPush.configDialog.authPassword')
              : t('mfg.mesPush.configDialog.authToken')
          "
        >
          <div class="w-full space-y-1">
            <el-input
              v-model="configForm.authToken"
              type="password"
              show-password
              :disabled="configForm.clearAuthToken"
              :placeholder="
                mesConfig?.hasAuthToken
                  ? t('mfg.mesPush.configDialog.authTokenKeepPlaceholder')
                  : t('mfg.mesPush.configDialog.authTokenPlaceholder')
              "
            />
            <el-checkbox
              v-if="mesConfig?.hasAuthToken"
              v-model="configForm.clearAuthToken"
              size="small"
            >
              {{ t('mfg.mesPush.configDialog.clearToken') }}
            </el-checkbox>
          </div>
        </el-form-item>
        <el-form-item :label="t('mfg.mesPush.configDialog.customHeaders')">
          <div class="w-full space-y-2">
            <div
              v-for="(row, idx) in configForm.customHeadersList"
              :key="idx"
              class="flex items-center gap-2"
            >
              <el-input
                v-model="row.key"
                :placeholder="t('mfg.mesPush.configDialog.headerKeyPlaceholder')"
                style="width: 42%"
              />
              <el-input
                v-model="row.value"
                :placeholder="t('mfg.mesPush.configDialog.headerValPlaceholder')"
                style="flex: 1"
              />
              <el-button :icon="Delete" circle text type="danger" @click="removeHeaderRow(idx)" />
            </div>
            <el-button size="small" :icon="Plus" plain @click="addHeaderRow">
              {{ t('mfg.mesPush.actions.addHeader') }}
            </el-button>
          </div>
        </el-form-item>
        <el-form-item :label="t('mfg.mesPush.configDialog.enabled')">
          <el-switch v-model="configForm.enabled" />
        </el-form-item>
        <el-form-item :label="t('mfg.mesPush.configDialog.remark')">
          <el-input
            v-model="configForm.remark"
            type="textarea"
            :rows="2"
            :placeholder="t('mfg.mesPush.configDialog.remarkPlaceholder')"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="configDialogVisible = false">
          {{ t('mfg.common.actions.cancel') }}
        </el-button>
        <el-button type="primary" :loading="configSaving" @click="onSaveConfig">
          {{ t('mfg.common.actions.save') }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 调用报文详情抽屉 -->
    <el-drawer
      v-model="logDrawerVisible"
      :title="t('mfg.mesPush.logDrawer.title')"
      size="640px"
      destroy-on-close
    >
      <template v-if="activeLog">
        <el-descriptions :column="2" border size="small" class="mb-4">
          <el-descriptions-item :label="t('mfg.mesPush.columns.billNo')">
            <span class="font-mono font-medium">{{ activeLog.orderBillNo }}</span>
          </el-descriptions-item>
          <el-descriptions-item :label="t('mfg.mesPush.columns.callResult')">
            <el-tag :type="activeLog.status === 'success' ? 'success' : 'danger'" size="small">
              {{
                activeLog.status === 'success'
                  ? t('mfg.mesPush.pushStatus.success')
                  : t('mfg.mesPush.pushStatus.failed')
              }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item :label="t('mfg.mesPush.columns.pushedAt')">
            {{ fmtDateTime(activeLog.pushedAt) }}
          </el-descriptions-item>
          <el-descriptions-item :label="t('mfg.mesPush.columns.pushedBy')">
            {{ activeLog.pushedByName || '-' }}
          </el-descriptions-item>
          <el-descriptions-item :label="t('mfg.mesPush.columns.httpStatus')">
            {{ activeLog.responseStatus || '-' }}
          </el-descriptions-item>
          <el-descriptions-item :label="t('mfg.mesPush.columns.durationMs')">
            {{ activeLog.durationMs }} ms
          </el-descriptions-item>
          <el-descriptions-item :label="t('mfg.mesPush.columns.endpoint')" :span="2">
            <el-tag size="small" effect="plain" class="mr-1">{{ activeLog.httpMethod }}</el-tag>
            <span class="font-mono text-xs break-all">{{ activeLog.endpointUrl }}</span>
          </el-descriptions-item>
          <el-descriptions-item
            v-if="activeLog.errorMessage"
            :label="t('mfg.mesPush.columns.errorMessage')"
            :span="2"
          >
            <span class="text-red-500 text-xs break-all whitespace-pre-wrap">{{ activeLog.errorMessage }}</span>
          </el-descriptions-item>
        </el-descriptions>

        <div class="mb-4">
          <div class="flex items-center justify-between mb-1.5">
            <span class="text-sm font-medium">{{ t('mfg.mesPush.logDrawer.requestPayload') }}</span>
            <el-button
              size="small"
              link
              type="primary"
              :icon="CopyDocument"
              @click="copyText(prettyJson(activeLog.requestPayload))"
            >
              {{ t('mfg.mesPush.actions.copy') }}
            </el-button>
          </div>
          <pre class="mes-code-block">{{ prettyJson(activeLog.requestPayload) }}</pre>
        </div>

        <div>
          <div class="flex items-center justify-between mb-1.5">
            <span class="text-sm font-medium">{{ t('mfg.mesPush.logDrawer.responseBody') }}</span>
            <el-button
              v-if="activeLog.responseBody"
              size="small"
              link
              type="primary"
              :icon="CopyDocument"
              @click="copyText(prettyJson(activeLog.responseBody))"
            >
              {{ t('mfg.mesPush.actions.copy') }}
            </el-button>
          </div>
          <pre class="mes-code-block">{{
            activeLog.responseBody ? prettyJson(activeLog.responseBody) : t('mfg.mesPush.logDrawer.emptyResponse')
          }}</pre>
        </div>
      </template>
    </el-drawer>
  </div>
</template>

<style scoped>
.mes-code-block {
  margin: 0;
  padding: 12px;
  border-radius: 6px;
  background: var(--el-fill-color-light);
  border: 1px solid var(--el-border-color-lighter);
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-all;
  max-height: 320px;
  overflow: auto;
}
</style>
