<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useTable } from '@/kernel/composables/useTable'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
import {
  BATCH_STATUS_OPTIONS,
  BILL_TYPE_OPTIONS,
  formatDate,
  formatDateTime,
  getInvOptions,
  getSerialTrace,
  listBatches,
  listSerials,
  metaOf,
  SERIAL_ACTION_OPTIONS,
  SERIAL_STATUS_OPTIONS,
  type InvBatch,
  type InvItemOption,
  type InvSerial,
  type InvWarehouseOption,
  type SerialTraceResp,
} from '@/modules/scm/inv/api'

const { t } = useI18n()
const activeTab = ref<'batch' | 'serial'>('batch')
const warehouses = ref<InvWarehouseOption[]>([])
const items = ref<InvItemOption[]>([])

const itemMap = computed(() => {
  const m = new Map<string, InvItemOption>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const whMap = computed(() => {
  const m = new Map<string, InvWarehouseOption>()
  for (const w of warehouses.value) m.set(w.id, w)
  return m
})

// Tab 1: 批次台账
const batchTable = useTable<
  InvBatch,
  { itemId: string; batchNo: string; status: string }
>(listBatches, {
  itemId: '',
  batchNo: '',
  status: '',
})

// Tab 2: 序列号台账 + 追溯
const serialTable = useTable<
  InvSerial,
  { warehouseId: string; itemId: string; serialNo: string; status: string }
>(listSerials, {
  warehouseId: '',
  itemId: '',
  serialNo: '',
  status: '',
})

const quickSerialNo = ref('')
const traceDrawerVisible = ref(false)
const traceLoading = ref(false)
const traceResp = ref<SerialTraceResp | null>(null)

function expiryDaysLeft(expiryDate?: string | null): number | null {
  if (!expiryDate) return null
  const exp = new Date(expiryDate.slice(0, 10)).getTime()
  if (Number.isNaN(exp)) return null
  const today = new Date()
  today.setHours(0, 0, 0, 0)
  return Math.ceil((exp - today.getTime()) / (1000 * 60 * 60 * 24))
}

function itemLabel(id?: string, code?: string, name?: string): string {
  if (code || name) return `${code || ''} ${name || ''}`.trim()
  if (!id) return '-'
  const it = itemMap.value.get(id)
  return it ? `${it.itemCode} ${it.itemName}` : id
}

function whLabel(id?: string, name?: string): string {
  if (name) return name
  if (!id) return '-'
  return whMap.value.get(id)?.whName || id
}

async function openTrace(sn: string) {
  const target = sn.trim()
  if (!target) {
    ElMessage.warning(t('inv.trace.enterSerialWarn'))
    return
  }
  traceDrawerVisible.value = true
  traceLoading.value = true
  traceResp.value = null
  try {
    traceResp.value = await getSerialTrace(target)
  } finally {
    traceLoading.value = false
  }
}

import { hasPerm } from '@/kernel/directives/perm'

async function loadOptions() {
  const opt = await getInvOptions()
  warehouses.value = opt.warehouses || []
  items.value = opt.items || []
}

onMounted(async () => {
  await loadOptions()
  const tasks: Promise<unknown>[] = []
  if (hasPerm('inv:batch:list')) tasks.push(batchTable.load())
  if (hasPerm('inv:serial:list')) tasks.push(serialTable.load())
  await Promise.all(tasks)
})

// ==================== 列显隐配置（按 Tab 分离） ====================

const batchColumnDefs: ColumnDef[] = [
  { key: 'batchNo', get label() { return t('inv.common.batchNo') }, locked: true },
  { key: 'item', get label() { return t('inv.common.item') } },
  { key: 'prodDate', get label() { return t('inv.trace.prodDate') } },
  { key: 'expiryDate', get label() { return t('inv.trace.expiryDate') } },
  { key: 'expiryStatus', get label() { return t('inv.trace.expiryStatus') } },
  { key: 'status', get label() { return t('inv.common.status') } },
  { key: 'remark', get label() { return t('inv.common.remark') } },
]

const serialColumnDefs: ColumnDef[] = [
  { key: 'serialNo', get label() { return t('inv.trace.serialNoCol') }, locked: true },
  { key: 'item', get label() { return t('inv.common.item') } },
  { key: 'warehouse', get label() { return t('inv.trace.currentWarehouse') } },
  { key: 'status', get label() { return t('inv.common.status') } },
  { key: 'lastBill', get label() { return t('inv.trace.lastBill') } },
  { key: 'updatedAt', get label() { return t('inv.common.updatedAt') } },
]

const batchCols = useColumnConfig('inv.trace.batch.list', batchColumnDefs)
const serialCols = useColumnConfig('inv.trace.serial.list', serialColumnDefs)

const activeLoading = computed(() =>
  activeTab.value === 'batch' ? batchTable.loading.value : serialTable.loading.value,
)
const activeColumns = computed<ColumnDef[]>(() =>
  activeTab.value === 'batch' ? batchColumnDefs : serialColumnDefs,
)
const activeVisibleKeys = computed<string[]>({
  get: () => (activeTab.value === 'batch' ? batchCols.visibleKeys.value : serialCols.visibleKeys.value),
  set: (val) => {
    if (activeTab.value === 'batch') batchCols.visibleKeys.value = val
    else serialCols.visibleKeys.value = val
  },
})
const activePage = computed<number>({
  get: () => (activeTab.value === 'batch' ? batchTable.page.value : serialTable.page.value),
  set: (val) => {
    if (activeTab.value === 'batch') batchTable.page.value = val
    else serialTable.page.value = val
  },
})
const activePageSize = computed<number>({
  get: () => (activeTab.value === 'batch' ? batchTable.pageSize.value : serialTable.pageSize.value),
  set: (val) => {
    if (activeTab.value === 'batch') batchTable.pageSize.value = val
    else serialTable.pageSize.value = val
  },
})
const activeTotal = computed(() =>
  activeTab.value === 'batch' ? batchTable.total.value : serialTable.total.value,
)

function refreshActiveTab() {
  if (activeTab.value === 'batch') void batchTable.load()
  else void serialTable.load()
}

function resetActiveColumns() {
  if (activeTab.value === 'batch') batchCols.resetColumns()
  else serialCols.resetColumns()
}
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="activeVisibleKeys"
    v-model:page="activePage"
    v-model:page-size="activePageSize"
    :loading="activeLoading"
    :columns="activeColumns"
    :total="activeTotal"
    @refresh="refreshActiveTab"
    @page-change="refreshActiveTab"
    @reset-columns="resetActiveColumns"
  >
    <template #search>
      <el-form v-if="activeTab === 'batch'" :inline="true" :model="batchTable.query" @submit.prevent="batchTable.search">
        <el-form-item :label="t('inv.common.item')">
          <el-select
            v-model="batchTable.query.itemId"
            clearable
            filterable
            :placeholder="t('inv.common.allItems')"
            style="width: 210px"
          >
            <el-option
              v-for="it in items"
              :key="it.id"
              :label="`${it.itemCode} ${it.itemName}`"
              :value="it.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.common.batchNo')">
          <el-input
            v-model="batchTable.query.batchNo"
            clearable
            :placeholder="t('inv.trace.batchNoPlaceholder')"
            style="width: 170px"
            @keyup.enter="batchTable.search"
          />
        </el-form-item>
        <el-form-item :label="t('inv.common.status')">
          <el-select
            v-model="batchTable.query.status"
            clearable
            :placeholder="t('inv.common.allStatuses')"
            style="width: 120px"
          >
            <el-option
              v-for="opt in BATCH_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="batchTable.search">{{ t('inv.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="batchTable.reset">{{ t('inv.common.reset') }}</el-button>
        </el-form-item>
      </el-form>

      <el-form v-else :inline="true" :model="serialTable.query" @submit.prevent="serialTable.search">
        <el-form-item :label="t('inv.common.warehouse')">
          <el-select
            v-model="serialTable.query.warehouseId"
            clearable
            filterable
            :placeholder="t('inv.common.allWarehouses')"
            style="width: 170px"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.common.item')">
          <el-select
            v-model="serialTable.query.itemId"
            clearable
            filterable
            :placeholder="t('inv.common.allItems')"
            style="width: 210px"
          >
            <el-option
              v-for="it in items"
              :key="it.id"
              :label="`${it.itemCode} ${it.itemName}`"
              :value="it.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.common.serialNo')">
          <el-input
            v-model="serialTable.query.serialNo"
            clearable
            :placeholder="t('inv.trace.serialNoPlaceholder')"
            style="width: 160px"
            @keyup.enter="serialTable.search"
          />
        </el-form-item>
        <el-form-item :label="t('inv.common.status')">
          <el-select
            v-model="serialTable.query.status"
            clearable
            :placeholder="t('inv.common.allStatuses')"
            style="width: 120px"
          >
            <el-option
              v-for="opt in SERIAL_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="serialTable.search">{{ t('inv.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="serialTable.reset">{{ t('inv.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #header>
      <el-tabs v-model="activeTab" class="inv-trace-tabs">
        <el-tab-pane :label="t('inv.trace.tabBatch')" name="batch" />
        <el-tab-pane :label="t('inv.trace.tabSerial')" name="serial" />
      </el-tabs>
    </template>

    <template #toolbar>
      <template v-if="activeTab === 'serial'">
        <el-input
          v-model="quickSerialNo"
          clearable
          :placeholder="t('inv.trace.quickTracePlaceholder')"
          style="width: 300px"
          @keyup.enter="openTrace(quickSerialNo)"
        />
        <el-button type="primary" :icon="Search" @click="openTrace(quickSerialNo)">
          {{ t('inv.trace.quickTraceBtn') }}
        </el-button>
      </template>
    </template>

    <!-- Tab 1: 批次效期台账 -->
    <el-table v-if="activeTab === 'batch'" v-loading="batchTable.loading.value" :data="batchTable.list.value" height="100%" border stripe>
      <el-table-column v-if="batchCols.isVisible('batchNo')" prop="batchNo" :label="t('inv.common.batchNo')" min-width="160" fixed="left" show-overflow-tooltip />
      <el-table-column v-if="batchCols.isVisible('item')" :label="t('inv.common.item')" min-width="210" show-overflow-tooltip>
        <template #default="{ row }">
          {{ itemLabel(row.itemId, row.itemCode, row.itemName) }}
        </template>
      </el-table-column>
      <el-table-column v-if="batchCols.isVisible('prodDate')" :label="t('inv.trace.prodDate')" width="120" align="center">
        <template #default="{ row }">{{ formatDate(row.prodDate) }}</template>
      </el-table-column>
      <el-table-column v-if="batchCols.isVisible('expiryDate')" :label="t('inv.trace.expiryDate')" width="120" align="center">
        <template #default="{ row }">{{ formatDate(row.expiryDate) }}</template>
      </el-table-column>
      <el-table-column v-if="batchCols.isVisible('expiryStatus')" :label="t('inv.trace.expiryStatus')" width="130" align="center">
        <template #default="{ row }">
          <template v-if="expiryDaysLeft(row.expiryDate) === null">
            <span class="text-gray-400">{{ t('inv.trace.noExpiry') }}</span>
          </template>
          <el-tag
            v-else-if="expiryDaysLeft(row.expiryDate)! < 0"
            type="danger"
            size="small"
          >
            {{ t('inv.trace.expiredDays', { days: Math.abs(expiryDaysLeft(row.expiryDate)!) }) }}
          </el-tag>
          <el-tag
            v-else-if="expiryDaysLeft(row.expiryDate)! <= 30"
            type="warning"
            size="small"
          >
            {{ t('inv.trace.daysLeft', { days: expiryDaysLeft(row.expiryDate) }) }}
          </el-tag>
          <el-tag v-else type="success" size="small">
            {{ t('inv.trace.daysLeft', { days: expiryDaysLeft(row.expiryDate) }) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="batchCols.isVisible('status')" :label="t('inv.common.status')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(BATCH_STATUS_OPTIONS, row.status).tagType" size="small">
            {{ metaOf(BATCH_STATUS_OPTIONS, row.status).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="batchCols.isVisible('remark')" prop="remark" :label="t('inv.common.remark')" min-width="160" show-overflow-tooltip />
    </el-table>

    <!-- Tab 2: 序列号全链路追溯 -->
    <el-table v-else v-loading="serialTable.loading.value" :data="serialTable.list.value" height="100%" border stripe>
      <el-table-column v-if="serialCols.isVisible('serialNo')" prop="serialNo" :label="t('inv.trace.serialNoCol')" width="180" fixed="left" show-overflow-tooltip />
      <el-table-column v-if="serialCols.isVisible('item')" :label="t('inv.common.item')" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">
          {{ itemLabel(row.itemId, row.itemCode, row.itemName) }}
        </template>
      </el-table-column>
      <el-table-column v-if="serialCols.isVisible('warehouse')" :label="t('inv.trace.currentWarehouse')" min-width="140" show-overflow-tooltip>
        <template #default="{ row }">
          {{ whLabel(row.warehouseId, row.whName) }}
        </template>
      </el-table-column>
      <el-table-column v-if="serialCols.isVisible('status')" :label="t('inv.common.status')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(SERIAL_STATUS_OPTIONS, row.status).tagType" size="small">
            {{ metaOf(SERIAL_STATUS_OPTIONS, row.status).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="serialCols.isVisible('lastBill')" :label="t('inv.trace.lastBill')" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.lastBillNo">
            {{ metaOf(BILL_TYPE_OPTIONS, row.lastBillType).label }} · {{ row.lastBillNo }}
          </span>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="serialCols.isVisible('updatedAt')" :label="t('inv.common.updatedAt')" width="160" align="center">
        <template #default="{ row }">{{ formatDateTime(row.updatedAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('inv.common.actions')" width="115" fixed="right" align="center">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button
              v-perm="'inv:serial:list'"
              link
              type="primary"
              @click="openTrace(row.serialNo)"
            >
              {{ t('inv.trace.fullTraceAction') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>

    <!-- 序列号全链路时间线抽屉 -->
    <el-drawer v-model="traceDrawerVisible" :title="t('inv.trace.drawerTitle')" size="560px">
      <div v-loading="traceLoading" class="space-y-4">
        <template v-if="traceResp">
          <el-descriptions :column="2" border size="small">
            <el-descriptions-item :label="t('inv.common.serialNo')">
              <span class="font-semibold">{{ traceResp.serial.serialNo }}</span>
            </el-descriptions-item>
            <el-descriptions-item :label="t('inv.trace.currentStatus')">
              <el-tag
                :type="metaOf(SERIAL_STATUS_OPTIONS, traceResp.serial.status).tagType"
                size="small"
              >
                {{ metaOf(SERIAL_STATUS_OPTIONS, traceResp.serial.status).label }}
              </el-tag>
            </el-descriptions-item>
            <el-descriptions-item :label="t('inv.common.item')" :span="2">
              {{
                itemLabel(
                  traceResp.serial.itemId,
                  traceResp.serial.itemCode,
                  traceResp.serial.itemName,
                )
              }}
            </el-descriptions-item>
            <el-descriptions-item :label="t('inv.trace.currentWarehouse')" :span="2">
              {{ whLabel(traceResp.serial.warehouseId, traceResp.serial.whName) }}
            </el-descriptions-item>
          </el-descriptions>

          <div class="pt-2">
            <div class="mb-3 text-sm font-medium text-gray-700">{{ t('inv.trace.lifecycleTitle') }}</div>
            <el-timeline v-if="traceResp.traces?.length">
              <el-timeline-item
                v-for="tr in traceResp.traces"
                :key="tr.id"
                :timestamp="formatDateTime(tr.occurredAt)"
                placement="top"
                type="primary"
              >
                <el-card shadow="never" class="!border-gray-200">
                  <div class="flex items-center justify-between text-sm">
                    <span class="font-medium">{{ metaOf(SERIAL_ACTION_OPTIONS, tr.action).label }}</span>
                    <el-tag size="small" type="info">
                      {{ metaOf(BILL_TYPE_OPTIONS, tr.billType).label }}
                    </el-tag>
                  </div>
                  <div class="mt-1 text-xs text-gray-500">
                    {{ t('inv.trace.traceItemMeta', { billNo: tr.billNo, warehouse: whLabel(tr.warehouseId, tr.whName) }) }}
                  </div>
                </el-card>
              </el-timeline-item>
            </el-timeline>
            <el-empty v-else :description="t('inv.trace.emptyTraces')" :image-size="60" />
          </div>
        </template>
        <el-empty v-else-if="!traceLoading" :description="t('inv.trace.serialNotFound')" :image-size="60" />
      </div>
    </el-drawer>
    </template>
  </ListPageLayout>
</template>

<style scoped>
.inv-trace-tabs :deep(.el-tabs__header) {
  margin-bottom: 0;
}
</style>
