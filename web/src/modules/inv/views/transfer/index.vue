<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { DocAuditInfo, toRfc3339Date, useFieldPerm } from '@/erp-kit'
import {
  listItems,
  listWarehouses,
  unwrapList,
  type MdmItem,
  type MdmWarehouse,
} from '@/modules/mdm/api'
import {
  auditTransfer,
  createTransfer,
  deleteTransfer,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatQty,
  getTransfer,
  listTransfers,
  metaOf,
  receiveTransfer,
  toNumber,
  TRANSFER_EXEC_OPTIONS,
  TRANSFER_MODE_OPTIONS,
  unauditTransfer,
  updateTransfer,
  type InvTransferDoc,
  type InvTransferLine,
} from '../../api'

const { canViewInvCost } = useFieldPerm()

const warehouses = ref<MdmWarehouse[]>([])
const items = ref<MdmItem[]>([])

const whMap = computed(() => {
  const m = new Map<string, string>()
  for (const w of warehouses.value) m.set(w.id, w.whName)
  return m
})

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  InvTransferDoc,
  {
    fromWarehouseId: string
    toWarehouseId: string
    transferMode: string
    billNo: string
    docStatus: string
  }
>(listTransfers, {
  fromWarehouseId: '',
  toWarehouseId: '',
  transferMode: '',
  billNo: '',
  docStatus: '',
})

const drawerVisible = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const readonlyMode = ref(false)
const currentDetail = ref<InvTransferDoc | null>(null)

const todayStr = () => new Date().toISOString().slice(0, 10)

const form = reactive({
  id: '',
  billNo: '',
  transferMode: 'one_step' as 'one_step' | 'two_step',
  fromWarehouseId: '',
  toWarehouseId: '',
  bizDate: todayStr(),
  remark: '',
  items: [] as InvTransferLine[],
})

function emptyLine(): InvTransferLine {
  return { itemId: '', batchNo: '', qty: '1', remark: '' }
}

function openCreate() {
  isEdit.value = false
  readonlyMode.value = false
  currentDetail.value = null
  Object.assign(form, {
    id: '',
    billNo: '',
    transferMode: 'one_step',
    fromWarehouseId: warehouses.value[0]?.id || '',
    toWarehouseId: warehouses.value[1]?.id || '',
    bizDate: todayStr(),
    remark: '',
    items: [emptyLine()],
  })
  drawerVisible.value = true
}

async function openDetail(row: InvTransferDoc, readonly: boolean) {
  isEdit.value = true
  readonlyMode.value = readonly
  const detail = await getTransfer(row.id)
  currentDetail.value = detail
  const rawLines = detail.items || detail.lines || []
  Object.assign(form, {
    id: detail.id,
    billNo: detail.billNo,
    transferMode: detail.transferMode === 'two_step' ? 'two_step' : 'one_step',
    fromWarehouseId: detail.fromWhId || detail.fromWarehouseId || '',
    toWarehouseId: detail.toWhId || detail.toWarehouseId || '',
    bizDate: formatDate(detail.billDate || detail.bizDate) === '-' ? todayStr() : formatDate(detail.billDate || detail.bizDate),
    remark: detail.remark || '',
    items: rawLines.map((l) => ({ ...l, qty: String(l.qty ?? '0') })),
  })
  if (!form.items.length && !readonly) form.items.push(emptyLine())
  drawerVisible.value = true
}

async function handleSave() {
  if (!form.fromWarehouseId || !form.toWarehouseId) {
    ElMessage.warning('请选择调出仓库与调入仓库')
    return
  }
  if (form.fromWarehouseId === form.toWarehouseId) {
    ElMessage.warning('调出仓库与调入仓库不能相同')
    return
  }
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning('请至少录入一条有效调拨明细')
    return
  }
  saving.value = true
  try {
    const payload = {
      transferMode: form.transferMode,
      fromWhId: form.fromWarehouseId,
      toWhId: form.toWarehouseId,
      billDate: toRfc3339Date(form.bizDate) || toRfc3339Date(todayStr())!,
      remark: form.remark,
      items: validItems.map((l) => ({
        itemId: l.itemId,
        batchNo: l.batchNo || '',
        qty: String(l.qty),
        remark: l.remark || '',
      })),
    }
    if (isEdit.value) {
      await updateTransfer(form.id, payload)
      ElMessage.success('调拨单已更新')
    } else {
      await createTransfer(payload)
      ElMessage.success('调拨单已创建')
    }
    drawerVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: InvTransferDoc) {
  const tip =
    row.transferMode === 'two_step'
      ? `确认审核两步调拨单「${row.billNo}」？将从调出仓出库并转入在途。`
      : `确认审核一步调拨单「${row.billNo}」？将同事务完成调出与调入。`
  await ElMessageBox.confirm(tip, '审核确认', { type: 'warning' })
  await auditTransfer(row.id)
  ElMessage.success('审核过账成功')
  await load()
}

async function handleReceive(row: InvTransferDoc) {
  await ElMessageBox.confirm(`确认接收在途调拨单「${row.billNo}」并入调入仓库？`, '调入确认', {
    type: 'warning',
  })
  await receiveTransfer(row.id)
  ElMessage.success('调入确认成功')
  await load()
}

async function handleUnaudit(row: InvTransferDoc) {
  await ElMessageBox.confirm(`确认反审核调拨单「${row.billNo}」？`, '反审核确认', {
    type: 'warning',
  })
  await unauditTransfer(row.id)
  ElMessage.success('反审核成功')
  await load()
}

async function handleDelete(row: InvTransferDoc) {
  await ElMessageBox.confirm(`确认删除调拨单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteTransfer(row.id)
  ElMessage.success('已删除')
  await load()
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
  await load()
})
</script>

<template>
  <div class="p-4 space-y-3">
    <el-card shadow="never">
      <el-form :inline="true" :model="query" class="flex flex-wrap items-center gap-y-2">
        <el-form-item label="调出仓">
          <el-select
            v-model="query.fromWarehouseId"
            clearable
            filterable
            placeholder="全部"
            style="width: 155px"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="调入仓">
          <el-select
            v-model="query.toWarehouseId"
            clearable
            filterable
            placeholder="全部"
            style="width: 155px"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="调拨模式">
          <el-select v-model="query.transferMode" clearable placeholder="全部" style="width: 135px">
            <el-option
              v-for="opt in TRANSFER_MODE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="单号">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="单号关键字"
            style="width: 145px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.docStatus" clearable placeholder="全部" style="width: 115px">
            <el-option
              v-for="opt in DOC_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <div class="mb-3 flex items-center justify-between">
        <el-button v-perm="'inv:transfer:add'" type="primary" @click="openCreate">
          新增库存调拨单
        </el-button>
        <el-button size="small" @click="load">刷新</el-button>
      </div>

      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column prop="billNo" label="单据编号" width="165" />
        <el-table-column label="调拨模式" width="120" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(TRANSFER_MODE_OPTIONS, row.transferMode).tagType" size="small">
              {{ metaOf(TRANSFER_MODE_OPTIONS, row.transferMode).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="调出仓 → 调入仓" min-width="210" show-overflow-tooltip>
          <template #default="{ row }">
            <span>{{ row.fromWhName || whMap.get(row.fromWhId || row.fromWarehouseId || '') || row.fromWhId || row.fromWarehouseId }}</span>
            <span class="mx-1.5 text-gray-400">→</span>
            <span class="font-medium">{{ row.toWhName || whMap.get(row.toWhId || row.toWarehouseId || '') || row.toWhId || row.toWarehouseId }}</span>
          </template>
        </el-table-column>
        <el-table-column label="业务日期" width="110" align="center">
          <template #default="{ row }">{{ formatDate(row.billDate || row.bizDate) }}</template>
        </el-table-column>
        <el-table-column label="单据状态" width="90" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="在途/接收" width="95" align="center">
          <template #default="{ row }">
            <el-tag
              v-if="row.inStatus || row.execStatus"
              :type="metaOf(TRANSFER_EXEC_OPTIONS, row.inStatus || row.execStatus).tagType"
              size="small"
            >
              {{ metaOf(TRANSFER_EXEC_OPTIONS, row.inStatus || row.execStatus).label }}
            </el-tag>
            <span v-else class="text-gray-400">-</span>
          </template>
        </el-table-column>
        <el-table-column label="总数量" width="95" align="right">
          <template #default="{ row }">
            <span class="tabular-nums font-medium">{{ formatQty(row.totalQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" label="调拨金额" width="115" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatMoney(row.totalAmount) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="250" fixed="right" align="center">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openDetail(row, true)">
              查看
            </el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              v-perm="'inv:transfer:edit'"
              link
              type="primary"
              size="small"
              @click="openDetail(row, false)"
            >
              编辑
            </el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'pending'"
              v-perm="'inv:transfer:audit'"
              link
              type="success"
              size="small"
              @click="handleAudit(row)"
            >
              审核
            </el-button>
            <el-button
              v-if="
                row.transferMode === 'two_step' &&
                row.docStatus === 'approved' &&
                (row.inStatus || row.execStatus) !== 'received' &&
                (row.inStatus || row.execStatus) !== 'done'
              "
              v-perm="'inv:transfer:receive'"
              link
              type="primary"
              size="small"
              @click="handleReceive(row)"
            >
              调入确认
            </el-button>
            <el-button
              v-if="row.docStatus === 'approved'"
              v-perm="'inv:transfer:unaudit'"
              link
              type="warning"
              size="small"
              @click="handleUnaudit(row)"
            >
              反审核
            </el-button>
            <el-button
              v-if="row.docStatus === 'draft'"
              v-perm="'inv:transfer:remove'"
              link
              type="danger"
              size="small"
              @click="handleDelete(row)"
            >
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="mt-3 flex justify-end">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[20, 50, 100]"
          layout="total, sizes, prev, pager, next"
          @current-change="load"
          @size-change="search"
        />
      </div>
    </el-card>

    <el-drawer
      v-model="drawerVisible"
      :title="readonlyMode ? `调拨单详情 ${form.billNo}` : isEdit ? `编辑调拨单 ${form.billNo}` : '新增库存调拨单'"
      size="820px"
    >
      <el-form :model="form" label-width="90px" :disabled="readonlyMode" class="space-y-2">
        <el-form-item label="调拨模式" required>
          <el-radio-group v-model="form.transferMode">
            <el-radio-button value="one_step">一步调拨（审核即双边过账）</el-radio-button>
            <el-radio-button value="two_step">两步在途调拨（先调出在途，再调入确认）</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <div class="grid grid-cols-1 gap-x-4 sm:grid-cols-3">
          <el-form-item label="调出仓库" required>
            <el-select v-model="form.fromWarehouseId" filterable placeholder="选择调出仓" class="w-full">
              <el-option
                v-for="w in warehouses"
                :key="w.id"
                :label="`${w.whCode} ${w.whName}`"
                :value="w.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="调入仓库" required>
            <el-select v-model="form.toWarehouseId" filterable placeholder="选择调入仓" class="w-full">
              <el-option
                v-for="w in warehouses"
                :key="w.id"
                :label="`${w.whCode} ${w.whName}`"
                :value="w.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="业务日期" required>
            <el-date-picker
              v-model="form.bizDate"
              type="date"
              value-format="YYYY-MM-DD"
              class="!w-full"
            />
          </el-form-item>
        </div>
        <el-form-item label="备注">
          <el-input v-model="form.remark" placeholder="可选备注" />
        </el-form-item>
      </el-form>

      <div class="mt-4 space-y-2">
        <div class="flex items-center justify-between">
          <span class="text-sm font-medium text-gray-700">调拨明细</span>
          <el-button
            v-if="!readonlyMode"
            type="primary"
            link
            size="small"
            @click="form.items.push(emptyLine())"
          >
            + 添加明细行
          </el-button>
        </div>
        <el-table :data="form.items" border size="small">
          <el-table-column label="物料" min-width="220">
            <template #default="{ row }">
              <el-select
                v-model="row.itemId"
                filterable
                :disabled="readonlyMode"
                placeholder="选择物料"
                size="small"
                class="w-full"
              >
                <el-option
                  v-for="it in items"
                  :key="it.id"
                  :label="`${it.itemCode} ${it.itemName}`"
                  :value="it.id"
                />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column label="批次号" width="130">
            <template #default="{ row }">
              <el-input v-model="row.batchNo" :disabled="readonlyMode" size="small" placeholder="可选" />
            </template>
          </el-table-column>
          <el-table-column label="调拨数量" width="110">
            <template #default="{ row }">
              <el-input v-model="row.qty" :disabled="readonlyMode" size="small" />
            </template>
          </el-table-column>
          <el-table-column label="备注" min-width="130">
            <template #default="{ row }">
              <el-input v-model="row.remark" :disabled="readonlyMode" size="small" />
            </template>
          </el-table-column>
          <el-table-column v-if="!readonlyMode" label="操作" width="60" align="center">
            <template #default="{ $index }">
              <el-button link type="danger" size="small" @click="form.items.splice($index, 1)">
                删
              </el-button>
            </template>
          </el-table-column>
        </el-table>
      </div>

      <DocAuditInfo v-if="readonlyMode && currentDetail" :doc="currentDetail" />

      <template #footer>
        <el-button @click="drawerVisible = false">关闭</el-button>
        <el-button v-if="!readonlyMode" type="primary" :loading="saving" @click="handleSave">
          保存草稿
        </el-button>
      </template>
    </el-drawer>
  </div>
</template>
