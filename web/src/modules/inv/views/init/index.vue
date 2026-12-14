<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { DocAuditInfo, ImpExpDialog, toRfc3339Date, useFieldPerm } from '@/erp-kit'
import {
  listItems,
  listWarehouses,
  unwrapList,
  type MdmItem,
  type MdmWarehouse,
} from '@/modules/mdm/api'
import {
  auditInitDoc,
  createInitDoc,
  deleteInitDoc,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatQty,
  getInitDoc,
  listInitDocs,
  metaOf,
  toNumber,
  unauditInitDoc,
  updateInitDoc,
  type InvInitDoc,
  type InvInitLine,
} from '../../api'

const { canViewInvCost } = useFieldPerm()

const warehouses = ref<MdmWarehouse[]>([])
const items = ref<MdmItem[]>([])
const importVisible = ref(false)

const whMap = computed(() => {
  const m = new Map<string, string>()
  for (const w of warehouses.value) m.set(w.id, w.whName)
  return m
})

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  InvInitDoc,
  { warehouseId: string; billNo: string; docStatus: string }
>(listInitDocs, {
  warehouseId: '',
  billNo: '',
  docStatus: '',
})

const drawerVisible = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const readonlyMode = ref(false)
const currentDetail = ref<InvInitDoc | null>(null)

const todayStr = () => new Date().toISOString().slice(0, 10)

const form = reactive({
  id: '',
  billNo: '',
  warehouseId: '',
  bizDate: todayStr(),
  remark: '',
  items: [] as InvInitLine[],
})

function emptyLine(): InvInitLine {
  return {
    itemId: '',
    batchNo: '',
    prodDate: null,
    expiryDate: null,
    qty: '1',
    unitCost: '0',
    remark: '',
  }
}

function resetForm() {
  Object.assign(form, {
    id: '',
    billNo: '',
    warehouseId: warehouses.value[0]?.id || '',
    bizDate: todayStr(),
    remark: '',
    items: [emptyLine()],
  })
}

function openCreate() {
  isEdit.value = false
  readonlyMode.value = false
  currentDetail.value = null
  resetForm()
  drawerVisible.value = true
}

async function openDetail(row: InvInitDoc, readonly: boolean) {
  isEdit.value = true
  readonlyMode.value = readonly
  const detail = await getInitDoc(row.id)
  currentDetail.value = detail
  const rawLines = detail.items || detail.lines || []
  Object.assign(form, {
    id: detail.id,
    billNo: detail.billNo,
    warehouseId: detail.warehouseId,
    bizDate: formatDate(detail.billDate || detail.bizDate) === '-' ? todayStr() : formatDate(detail.billDate || detail.bizDate),
    remark: detail.remark || '',
    items: rawLines.map((l) => ({
      ...l,
      qty: String(l.qty ?? '0'),
      unitCost: String(l.unitCost ?? '0'),
      prodDate: l.prodDate ? formatDate(l.prodDate) : null,
      expiryDate: l.expiryDate ? formatDate(l.expiryDate) : null,
    })),
  })
  if (!form.items.length && !readonly) form.items.push(emptyLine())
  drawerVisible.value = true
}

function addLine() {
  form.items.push(emptyLine())
}

function removeLine(idx: number) {
  form.items.splice(idx, 1)
}

async function handleSave() {
  if (!form.warehouseId) {
    ElMessage.warning('请选择入库仓库')
    return
  }
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning('请至少录入一条有效的物料与数量明细')
    return
  }
  saving.value = true
  try {
    const payload = {
      warehouseId: form.warehouseId,
      billDate: toRfc3339Date(form.bizDate) || toRfc3339Date(todayStr())!,
      remark: form.remark,
      items: validItems.map((l) => ({
        itemId: l.itemId,
        batchNo: l.batchNo || '',
        prodDate: toRfc3339Date(l.prodDate),
        expiryDate: toRfc3339Date(l.expiryDate),
        qty: String(l.qty),
        unitCost: String(l.unitCost || '0'),
        remark: l.remark || '',
      })),
    }
    if (isEdit.value) {
      await updateInitDoc(form.id, payload)
      ElMessage.success('期初库存单已更新')
    } else {
      await createInitDoc(payload)
      ElMessage.success('期初库存单已创建')
    }
    drawerVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: InvInitDoc) {
  await ElMessageBox.confirm(`确认审核期初库存单「${row.billNo}」并过账入库？`, '审核确认', {
    type: 'warning',
  })
  await auditInitDoc(row.id)
  ElMessage.success('审核过账成功')
  await load()
}

async function handleUnaudit(row: InvInitDoc) {
  await ElMessageBox.confirm(`确认反审核期初库存单「${row.billNo}」？将自动生成红冲流水。`, '反审核确认', {
    type: 'warning',
  })
  await unauditInitDoc(row.id)
  ElMessage.success('反审核成功')
  await load()
}

async function handleDelete(row: InvInitDoc) {
  await ElMessageBox.confirm(`确认删除草稿单据「${row.billNo}」？`, '删除确认', {
    type: 'warning',
  })
  await deleteInitDoc(row.id)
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
        <el-form-item label="单据编号">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="单号关键字"
            style="width: 160px"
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
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          <el-button v-perm="'inv:init:add'" type="primary" @click="openCreate">
            新增期初库存单
          </el-button>
          <el-button v-perm="'inv:init:import'" @click="importVisible = true">
            Excel 批量导入
          </el-button>
        </div>
        <el-button size="small" @click="load">刷新</el-button>
      </div>

      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column prop="billNo" label="单据编号" width="170" />
        <el-table-column label="仓库" width="150" show-overflow-tooltip>
          <template #default="{ row }">
            {{ row.whName || whMap.get(row.warehouseId) || row.warehouseId }}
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
        <el-table-column label="总数量" width="105" align="right">
          <template #default="{ row }">
            <span class="tabular-nums font-medium">{{ formatQty(row.totalQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" label="期初总金额" width="125" align="right">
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
              v-perm="'inv:init:edit'"
              link
              type="primary"
              size="small"
              @click="openDetail(row, false)"
            >
              编辑
            </el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'pending'"
              v-perm="'inv:init:audit'"
              link
              type="success"
              size="small"
              @click="handleAudit(row)"
            >
              审核
            </el-button>
            <el-button
              v-if="row.docStatus === 'approved'"
              v-perm="'inv:init:unaudit'"
              link
              type="warning"
              size="small"
              @click="handleUnaudit(row)"
            >
              反审核
            </el-button>
            <el-button
              v-if="row.docStatus === 'draft'"
              v-perm="'inv:init:remove'"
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

    <!-- 新增/编辑/查看抽屉 -->
    <el-drawer
      v-model="drawerVisible"
      :title="readonlyMode ? `期初库存单详情 ${form.billNo}` : isEdit ? `编辑期初库存单 ${form.billNo}` : '新增期初库存单'"
      size="860px"
    >
      <el-form :model="form" label-width="90px" :disabled="readonlyMode" class="space-y-2">
        <div class="grid grid-cols-1 gap-x-4 sm:grid-cols-2">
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
          <span class="text-sm font-medium text-gray-700">期初明细</span>
          <el-button v-if="!readonlyMode" type="primary" link size="small" @click="addLine">
            + 添加明细行
          </el-button>
        </div>
        <el-table :data="form.items" border size="small">
          <el-table-column label="物料" min-width="200">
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
          <el-table-column label="期初数量" width="110">
            <template #default="{ row }">
              <el-input v-model="row.qty" :disabled="readonlyMode" size="small" />
            </template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" label="期初单价" width="110">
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
          <el-table-column v-if="!readonlyMode" label="操作" width="65" align="center">
            <template #default="{ $index }">
              <el-button link type="danger" size="small" @click="removeLine($index)">删</el-button>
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

    <ImpExpDialog
      v-model="importVisible"
      provider-key="inv.init"
      title="期初库存单导入"
      @imported="load"
    />
  </div>
</template>
