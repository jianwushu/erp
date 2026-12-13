<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import {
  listItems,
  listWarehouses,
  unwrapList,
  type MdmItem,
  type MdmWarehouse,
} from '@/modules/mdm/api'
import {
  BATCH_STATUS_OPTIONS,
  BILL_TYPE_OPTIONS,
  formatDate,
  formatDateTime,
  getSerialTrace,
  listBatches,
  listSerials,
  metaOf,
  SERIAL_STATUS_OPTIONS,
  type InvBatch,
  type InvSerial,
  type SerialTraceResp,
} from '../../api'

const activeTab = ref<'batch' | 'serial'>('batch')
const warehouses = ref<MdmWarehouse[]>([])
const items = ref<MdmItem[]>([])

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const whMap = computed(() => {
  const m = new Map<string, MdmWarehouse>()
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
    ElMessage.warning('请输入要追溯的序列号')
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
  await Promise.all([batchTable.load(), serialTable.load()])
})
</script>

<template>
  <div class="p-4">
    <el-card shadow="never">
      <el-tabs v-model="activeTab">
        <!-- Tab 1: 批次效期台账 -->
        <el-tab-pane label="批次效期台账" name="batch">
          <el-form :inline="true" :model="batchTable.query" class="mb-3 flex flex-wrap gap-y-2">
            <el-form-item label="物料">
              <el-select
                v-model="batchTable.query.itemId"
                clearable
                filterable
                placeholder="全部物料"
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
            <el-form-item label="批次号">
              <el-input
                v-model="batchTable.query.batchNo"
                clearable
                placeholder="输入批号关键字"
                style="width: 170px"
                @keyup.enter="batchTable.search"
              />
            </el-form-item>
            <el-form-item label="状态">
              <el-select
                v-model="batchTable.query.status"
                clearable
                placeholder="全部状态"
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
              <el-button type="primary" @click="batchTable.search">查询</el-button>
              <el-button @click="batchTable.reset">重置</el-button>
            </el-form-item>
          </el-form>

          <el-table v-loading="batchTable.loading.value" :data="batchTable.list.value" border stripe size="small">
            <el-table-column prop="batchNo" label="批次号" width="160" />
            <el-table-column label="物料" min-width="200" show-overflow-tooltip>
              <template #default="{ row }">
                {{ itemLabel(row.itemId, row.itemCode, row.itemName) }}
              </template>
            </el-table-column>
            <el-table-column label="生产日期" width="120" align="center">
              <template #default="{ row }">{{ formatDate(row.prodDate) }}</template>
            </el-table-column>
            <el-table-column label="到期日期" width="120" align="center">
              <template #default="{ row }">{{ formatDate(row.expiryDate) }}</template>
            </el-table-column>
            <el-table-column label="效期状态" width="130" align="center">
              <template #default="{ row }">
                <template v-if="expiryDaysLeft(row.expiryDate) === null">
                  <span class="text-gray-400">无期限</span>
                </template>
                <el-tag
                  v-else-if="expiryDaysLeft(row.expiryDate)! < 0"
                  type="danger"
                  size="small"
                >
                  已过期 {{ Math.abs(expiryDaysLeft(row.expiryDate)!) }} 天
                </el-tag>
                <el-tag
                  v-else-if="expiryDaysLeft(row.expiryDate)! <= 30"
                  type="warning"
                  size="small"
                >
                  剩 {{ expiryDaysLeft(row.expiryDate) }} 天
                </el-tag>
                <el-tag v-else type="success" size="small">
                  剩 {{ expiryDaysLeft(row.expiryDate) }} 天
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="状态" width="95" align="center">
              <template #default="{ row }">
                <el-tag :type="metaOf(BATCH_STATUS_OPTIONS, row.status).tagType" size="small">
                  {{ metaOf(BATCH_STATUS_OPTIONS, row.status).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="remark" label="备注" min-width="150" show-overflow-tooltip />
          </el-table>

          <div class="mt-3 flex justify-end">
            <el-pagination
              v-model:current-page="batchTable.page.value"
              v-model:page-size="batchTable.pageSize.value"
              :total="batchTable.total.value"
              :page-sizes="[20, 50, 100]"
              layout="total, sizes, prev, pager, next"
              @current-change="batchTable.load"
              @size-change="batchTable.search"
            />
          </div>
        </el-tab-pane>

        <!-- Tab 2: 序列号全链路追溯 -->
        <el-tab-pane label="序列号全链路追溯" name="serial">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2 rounded bg-blue-50/70 p-3">
            <div class="text-xs text-blue-800">输入完整序列号（SN）可一键查询入库 → 调拨 → 领料 → 出库全生命周期轨迹</div>
            <div class="flex items-center gap-2">
              <el-input
                v-model="quickSerialNo"
                clearable
                size="small"
                placeholder="输入完整序列号"
                style="width: 220px"
                @keyup.enter="openTrace(quickSerialNo)"
              />
              <el-button type="primary" size="small" @click="openTrace(quickSerialNo)">
                一键追溯
              </el-button>
            </div>
          </div>

          <el-form :inline="true" :model="serialTable.query" class="mb-3 flex flex-wrap gap-y-2">
            <el-form-item label="仓库">
              <el-select
                v-model="serialTable.query.warehouseId"
                clearable
                filterable
                placeholder="全部仓库"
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
            <el-form-item label="物料">
              <el-select
                v-model="serialTable.query.itemId"
                clearable
                filterable
                placeholder="全部物料"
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
            <el-form-item label="序列号">
              <el-input
                v-model="serialTable.query.serialNo"
                clearable
                placeholder="序列号关键字"
                style="width: 160px"
                @keyup.enter="serialTable.search"
              />
            </el-form-item>
            <el-form-item label="状态">
              <el-select
                v-model="serialTable.query.status"
                clearable
                placeholder="全部状态"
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
              <el-button type="primary" @click="serialTable.search">查询</el-button>
              <el-button @click="serialTable.reset">重置</el-button>
            </el-form-item>
          </el-form>

          <el-table v-loading="serialTable.loading.value" :data="serialTable.list.value" border stripe size="small">
            <el-table-column prop="serialNo" label="序列号 (SN)" width="180" />
            <el-table-column label="物料" min-width="190" show-overflow-tooltip>
              <template #default="{ row }">
                {{ itemLabel(row.itemId, row.itemCode, row.itemName) }}
              </template>
            </el-table-column>
            <el-table-column label="当前仓库" width="140" show-overflow-tooltip>
              <template #default="{ row }">
                {{ whLabel(row.warehouseId, row.whName) }}
              </template>
            </el-table-column>
            <el-table-column label="状态" width="95" align="center">
              <template #default="{ row }">
                <el-tag :type="metaOf(SERIAL_STATUS_OPTIONS, row.status).tagType" size="small">
                  {{ metaOf(SERIAL_STATUS_OPTIONS, row.status).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="最近单据" min-width="180" show-overflow-tooltip>
              <template #default="{ row }">
                <span v-if="row.lastBillNo">
                  {{ metaOf(BILL_TYPE_OPTIONS, row.lastBillType).label }} · {{ row.lastBillNo }}
                </span>
                <span v-else class="text-gray-400">-</span>
              </template>
            </el-table-column>
            <el-table-column label="更新时间" width="155" align="center">
              <template #default="{ row }">{{ formatDateTime(row.updatedAt) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="110" fixed="right" align="center">
              <template #default="{ row }">
                <el-button
                  v-perm="'inv:serial:list'"
                  link
                  type="primary"
                  size="small"
                  @click="openTrace(row.serialNo)"
                >
                  全链路追溯
                </el-button>
              </template>
            </el-table-column>
          </el-table>

          <div class="mt-3 flex justify-end">
            <el-pagination
              v-model:current-page="serialTable.page.value"
              v-model:page-size="serialTable.pageSize.value"
              :total="serialTable.total.value"
              :page-sizes="[20, 50, 100]"
              layout="total, sizes, prev, pager, next"
              @current-change="serialTable.load"
              @size-change="serialTable.search"
            />
          </div>
        </el-tab-pane>
      </el-tabs>
    </el-card>

    <!-- 序列号全链路时间线抽屉 -->
    <el-drawer v-model="traceDrawerVisible" title="序列号全链路追溯" size="560px">
      <div v-loading="traceLoading" class="space-y-4">
        <template v-if="traceResp">
          <el-descriptions :column="2" border size="small">
            <el-descriptions-item label="序列号">
              <span class="font-semibold">{{ traceResp.serial.serialNo }}</span>
            </el-descriptions-item>
            <el-descriptions-item label="当前状态">
              <el-tag
                :type="metaOf(SERIAL_STATUS_OPTIONS, traceResp.serial.status).tagType"
                size="small"
              >
                {{ metaOf(SERIAL_STATUS_OPTIONS, traceResp.serial.status).label }}
              </el-tag>
            </el-descriptions-item>
            <el-descriptions-item label="物料" :span="2">
              {{
                itemLabel(
                  traceResp.serial.itemId,
                  traceResp.serial.itemCode,
                  traceResp.serial.itemName,
                )
              }}
            </el-descriptions-item>
            <el-descriptions-item label="当前仓库" :span="2">
              {{ whLabel(traceResp.serial.warehouseId, traceResp.serial.whName) }}
            </el-descriptions-item>
          </el-descriptions>

          <div class="pt-2">
            <div class="mb-3 text-sm font-medium text-gray-700">生命周期轨迹</div>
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
                    <span class="font-medium">{{ tr.action }}</span>
                    <el-tag size="small" type="info">
                      {{ metaOf(BILL_TYPE_OPTIONS, tr.billType).label }}
                    </el-tag>
                  </div>
                  <div class="mt-1 text-xs text-gray-500">
                    单号：{{ tr.billNo }} · 仓库：{{ whLabel(tr.warehouseId, tr.whName) }}
                  </div>
                </el-card>
              </el-timeline-item>
            </el-timeline>
            <el-empty v-else description="暂无追踪流水记录" :image-size="60" />
          </div>
        </template>
        <el-empty v-else-if="!traceLoading" description="未找到该序列号" :image-size="60" />
      </div>
    </el-drawer>
  </div>
</template>
