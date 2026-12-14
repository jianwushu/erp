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
  auditOtherInDoc,
  createOtherInDoc,
  deleteOtherInDoc,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatQty,
  getOtherInDoc,
  listOtherInDocs,
  metaOf,
  OTHER_IN_REASON_OPTIONS,
  toNumber,
  unauditOtherInDoc,
  updateOtherInDoc,
  type InvOtherInDoc,
  type InvOtherInLine,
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
  InvOtherInDoc,
  { warehouseId: string; billNo: string; reasonCode: string; docStatus: string }
>(listOtherInDocs, {
  warehouseId: '',
  billNo: '',
  reasonCode: '',
  docStatus: '',
})

const drawerVisible = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const readonlyMode = ref(false)
const currentDetail = ref<InvOtherInDoc | null>(null)

const todayStr = () => new Date().toISOString().slice(0, 10)

const form = reactive({
  id: '',
  billNo: '',
  warehouseId: '',
  bizDate: todayStr(),
  reasonCode: 'sample',
  remark: '',
  items: [] as InvOtherInLine[],
})

function emptyLine(): InvOtherInLine {
  return { itemId: '', batchNo: '', qty: '1', unitCost: '0', remark: '' }
}

function openCreate() {
  isEdit.value = false
  readonlyMode.value = false
  currentDetail.value = null
  Object.assign(form, {
    id: '',
    billNo: '',
    warehouseId: warehouses.value[0]?.id || '',
    bizDate: todayStr(),
    reasonCode: 'sample',
    remark: '',
    items: [emptyLine()],
  })
  drawerVisible.value = true
}

async function openDetail(row: InvOtherInDoc, readonly: boolean) {
  isEdit.value = true
  readonlyMode.value = readonly
  const detail = await getOtherInDoc(row.id)
  currentDetail.value = detail
  const rawLines = detail.items || detail.lines || []
  Object.assign(form, {
    id: detail.id,
    billNo: detail.billNo,
    warehouseId: detail.warehouseId,
    bizDate: formatDate(detail.billDate || detail.bizDate) === '-' ? todayStr() : formatDate(detail.billDate || detail.bizDate),
    reasonCode: detail.reasonCode || 'other',
    remark: detail.remark || '',
    items: rawLines.map((l) => ({
      ...l,
      qty: String(l.qty ?? '0'),
      unitCost: String(l.unitCost ?? '0'),
    })),
  })
  if (!form.items.length && !readonly) form.items.push(emptyLine())
  drawerVisible.value = true
}

async function handleSave() {
  if (!form.warehouseId) {
    ElMessage.warning('请选择入库仓库')
    return
  }
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning('请至少录入一条有效明细')
    return
  }
  saving.value = true
  try {
    const payload = {
      warehouseId: form.warehouseId,
      billDate: toRfc3339Date(form.bizDate) || toRfc3339Date(todayStr())!,
      reasonCode: form.reasonCode,
      remark: form.remark,
      items: validItems.map((l) => ({
        itemId: l.itemId,
        batchNo: l.batchNo || '',
        qty: String(l.qty),
        unitCost: String(l.unitCost || '0'),
        remark: l.remark || '',
      })),
    }
    if (isEdit.value) {
      await updateOtherInDoc(form.id, payload)
      ElMessage.success('其他入库单已更新')
    } else {
      await createOtherInDoc(payload)
      ElMessage.success('其他入库单已创建')
    }
    drawerVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: InvOtherInDoc) {
  await ElMessageBox.confirm(`确认审核其他入库单「${row.billNo}」？`, '审核确认', {
    type: 'warning',
  })
  await auditOtherInDoc(row.id)
  ElMessage.success('审核过账成功')
  await load()
}

async function handleUnaudit(row: InvOtherInDoc) {
  await ElMessageBox.confirm(`确认反审核其他入库单「${row.billNo}」？`, '反审核确认', {
    type: 'warning',
  })
  await unauditOtherInDoc(row.id)
  ElMessage.success('反审核成功')
  await load()
}

async function handleDelete(row: InvOtherInDoc) {
  await ElMessageBox.confirm(`确认删除单据「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteOtherInDoc(row.id)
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
        <el-form-item label="仓库">
          <el-select
            v-model="query.warehouseId"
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
        <el-form-item label="入库原因">
          <el-select v-model="query.reasonCode" clearable placeholder="全部原因" style="width: 140px">
            <el-option
              v-for="opt in OTHER_IN_REASON_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="单据编号">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="单号关键字"
            style="width: 150px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.docStatus" clearable placeholder="全部状态" style="width: 120px">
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
        <el-button v-perm="'inv:other_in:add'" type="primary" @click="openCreate">
          新增其他入库单
        </el-button>
        <el-button size="small" @click="load">刷新</el-button>
      </div>

      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column prop="billNo" label="单据编号" width="170" />
        <el-table-column label="入库仓库" width="150" show-overflow-tooltip>
          <template #default="{ row }">
            {{ row.whName || whMap.get(row.warehouseId) || row.warehouseId }}
          </template>
        </el-table-column>
        <el-table-column label="入库原因" width="120">
          <template #default="{ row }">
            {{ metaOf(OTHER_IN_REASON_OPTIONS, row.reasonCode).label }}
          </template>
        </el-table-column>
        <el-table-column label="业务日期" width="115" align="center">
          <template #default="{ row }">{{ formatDate(row.billDate || row.bizDate) }}</template>
        </el-table-column>
        <el-table-column label="状态" width="95" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="总数量" width="100" align="right">
          <template #default="{ row }">
            <span class="tabular-nums font-medium">{{ formatQty(row.totalQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" label="总金额" width="120" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatMoney(row.totalAmount) }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="150" show-overflow-tooltip />
        <el-table-column label="操作" width="210" fixed="right" align="center">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openDetail(row, true)">
              查看
            </el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              v-perm="'inv:other_in:edit'"
              link
              type="primary"
              size="small"
              @click="openDetail(row, false)"
            >
              编辑
            </el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'pending'"
              v-perm="'inv:other_in:audit'"
              link
              type="success"
              size="small"
              @click="handleAudit(row)"
            >
              审核
            </el-button>
            <el-button
              v-if="row.docStatus === 'approved'"
              v-perm="'inv:other_in:unaudit'"
              link
              type="warning"
              size="small"
              @click="handleUnaudit(row)"
            >
              反审核
            </el-button>
            <el-button
              v-if="row.docStatus === 'draft'"
              v-perm="'inv:other_in:remove'"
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
      :title="readonlyMode ? `其他入库单详情 ${form.billNo}` : isEdit ? `编辑其他入库单 ${form.billNo}` : '新增其他入库单'"
      size="860px"
    >
      <el-form :model="form" label-width="90px" :disabled="readonlyMode" class="space-y-2">
        <div class="grid grid-cols-1 gap-x-4 sm:grid-cols-3">
          <el-form-item label="入库仓库" required>
            <el-select v-model="form.warehouseId" filterable placeholder="选择仓库" class="w-full">
              <el-option
                v-for="w in warehouses"
                :key="w.id"
                :label="`${w.whCode} ${w.whName}`"
                :value="w.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="入库原因" required>
            <el-select v-model="form.reasonCode" class="w-full">
              <el-option
                v-for="opt in OTHER_IN_REASON_OPTIONS"
                :key="opt.value"
                :label="opt.label"
                :value="opt.value"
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
          <span class="text-sm font-medium text-gray-700">入库明细</span>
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
          <el-table-column label="物料" min-width="210">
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
          <el-table-column label="批次号" width="120">
            <template #default="{ row }">
              <el-input v-model="row.batchNo" :disabled="readonlyMode" size="small" placeholder="可选" />
            </template>
          </el-table-column>
          <el-table-column label="数量" width="105">
            <template #default="{ row }">
              <el-input v-model="row.qty" :disabled="readonlyMode" size="small" />
            </template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" label="入库单价" width="110">
            <template #default="{ row }">
              <el-input v-model="row.unitCost" :disabled="readonlyMode" size="small" />
            </template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" label="金额" width="110" align="right">
            <template #default="{ row }">
              <span class="tabular-nums">
                {{ formatMoney(toNumber(row.qty) * toNumber(row.unitCost)) }}
              </span>
            </template>
          </el-table-column>
          <el-table-column label="备注" min-width="110">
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
