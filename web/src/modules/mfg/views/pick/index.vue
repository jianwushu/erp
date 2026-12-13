<template>
  <div class="p-4 space-y-4">
    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
        <div class="flex flex-wrap items-center gap-2">
          <el-input v-model="query.billNo" placeholder="领料单号 / 生产单号" clearable style="width: 200px" @keyup.enter="load" />
          <el-select v-model="query.docStatus" placeholder="单据状态" clearable style="width: 120px" @change="load">
            <el-option label="草稿" value="draft" />
            <el-option label="已审核" value="approved" />
          </el-select>
          <el-button type="primary" @click="load">查询</el-button>
        </div>
        <el-button v-perm="'mfg:pick:add'" type="primary" @click="openCreate">新建生产领料单</el-button>
      </div>

      <el-table :data="list" v-loading="loading" border stripe>
        <el-table-column prop="billNo" label="领料单号" width="160" />
        <el-table-column prop="orderBillNo" label="生产单号" width="160" />
        <el-table-column prop="pickType" label="领料类型" width="100">
          <template #default="{ row }">
            <el-tag :type="row.isOverPick ? 'danger' : 'primary'" size="small">
              {{ row.isOverPick ? '超领' : row.pickType === 'kit' ? '配套领料' : '按行领料' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="totalQty" label="领料总量" width="100" align="right" />
        <el-table-column prop="totalCostAmount" label="材料成本金额" width="120" align="right" />
        <el-table-column prop="docStatus" label="状态" width="95">
          <template #default="{ row }">
            <el-tag :type="row.docStatus === 'approved' ? 'success' : 'info'" size="small">{{ row.docStatus }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="overReason" label="超领原因/备注" min-width="160">
          <template #default="{ row }">{{ row.overReason || row.remark }}</template>
        </el-table-column>
        <el-table-column label="操作" width="400" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openDetail(row.id)">详情/追溯</el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'"
              v-perm="'mfg:pick:edit'"
              link
              type="primary"
              size="small"
              @click="openEdit(row.id)"
            >
              编辑
            </el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'mfg:pick:audit'" link type="success" size="small" @click="handleAudit(row.id)">
              审核过账
            </el-button>
            <el-button v-if="row.docStatus === 'approved'" v-perm="'mfg:return:add'" link type="warning" size="small" @click="handlePushReturn(row.id)">
              下推退料
            </el-button>
            <el-button v-if="row.docStatus === 'approved'" v-perm="'mfg:receipt:add'" link type="success" size="small" @click="handlePushReceipt(row.id)">
              下推入库
            </el-button>
            <el-button v-if="row.docStatus === 'approved'" v-perm="'mfg:pick:unaudit'" link type="warning" size="small" @click="handleUnaudit(row.id)">
              反审核冲销
            </el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'mfg:pick:remove'" link type="danger" size="small" @click="handleDelete(row.id)">
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" :title="editingId ? `编辑生产领料单 ${editingBillNo}（支持拆行多批次与序列号选择）` : '新建生产领料单（支持配套算料与超领）'" width="1080px">
      <el-form :model="form" label-width="100px">
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="生产订单" required>
              <el-select v-model="form.orderId" filterable :disabled="!!editingId" style="width: 100%" placeholder="选择已下达生产订单" @change="loadKitSuggest">
                <el-option v-for="o in orders" :key="o.id" :label="`${o.billNo} - ${o.itemName} (${o.planQty})`" :value="o.id" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="配套套数">
              <div class="flex items-center gap-2 w-full">
                <el-input-number v-model="form.kitQty" :min="1" style="flex: 1" />
                <el-button v-if="!editingId" size="small" type="primary" plain @click="loadKitSuggest">按套数算料</el-button>
              </div>
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="默认发料仓">
              <el-select v-model="form.warehouseId" style="width: 100%" placeholder="选择发料仓库" @change="applyDefaultWh">
                <el-option v-for="w in warehouses" :key="w.id" :label="`${w.whCode} ${w.whName}`" :value="w.id" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="超领原因">
              <el-input v-model="form.overReason" placeholder="若存在超领明细请填写原因" />
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>

      <el-table :data="form.items" border size="small">
        <el-table-column label="子件物料" min-width="170">
          <template #default="{ row }">
            <div>{{ row.itemCode }} {{ row.itemName }}</div>
            <div v-if="row.trackMode === 'batch'" class="text-xs text-orange-600">批次管理（可拆行多批）</div>
            <div v-else-if="row.trackMode === 'serial'" class="text-xs text-blue-600">序列号管理</div>
          </template>
        </el-table-column>
        <el-table-column v-if="!editingId" prop="requiredQty" label="应领" width="70" align="right" />
        <el-table-column v-if="!editingId" prop="issuedQty" label="已领" width="70" align="right" />
        <el-table-column label="本次领料量" width="125">
          <template #default="{ row }"><el-input-number v-model="row.qty" size="small" :min="0" style="width: 105px" /></template>
        </el-table-column>
        <el-table-column label="发料仓库" width="145">
          <template #default="{ row }">
            <el-select v-model="row.warehouseId" size="small" style="width: 100%" @change="ensureItemOptions(row.warehouseId, row.itemId)">
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="批次号（下拉/输入）" width="220">
          <template #default="{ row }">
            <el-select
              v-model="row.batchNo"
              size="small"
              filterable
              allow-create
              default-first-option
              clearable
              placeholder="选择或输入批次"
              style="width: 100%"
              @focus="ensureItemOptions(row.warehouseId, row.itemId)"
            >
              <el-option
                v-for="b in getBatchOptions(row.warehouseId, row.itemId)"
                :key="b.batchNo"
                :label="b.label"
                :value="b.batchNo"
              />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="序列号（多选/扫码）" width="210">
          <template #default="{ row }">
            <el-select
              v-if="row.trackMode === 'serial' || (row.serialList && row.serialList.length)"
              v-model="row.serialList"
              size="small"
              multiple
              filterable
              allow-create
              collapse-tags
              collapse-tags-tooltip
              placeholder="选择在库序列号"
              style="width: 100%"
              @focus="ensureItemOptions(row.warehouseId, row.itemId)"
            >
              <el-option
                v-for="sn in getSerialOptions(row.warehouseId, row.itemId)"
                :key="sn"
                :label="sn"
                :value="sn"
              />
            </el-select>
            <span v-else class="text-xs text-gray-400">非序列号管理</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="110" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="primary" size="small" @click="splitRow($index)">+拆行</el-button>
            <el-button v-if="form.items.length > 1" link type="danger" size="small" @click="removeRow($index)">删</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="text-xs text-gray-500 mt-2">
        提示：若单一批次库存不足，可点行右侧「+拆行」把同一物料拆成多行并分别选择不同批次与数量。
      </div>

      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="handleSave">{{ editingId ? '保存修改' : '保存领料草稿' }}</el-button>
      </template>
    </el-dialog>

    <DocDetailDrawer v-model="detailVisible" kind="pick" :id="detailId" />
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  auditMfgPick,
  createMfgPick,
  deleteMfgPick,
  getMfgPick,
  listInvBatchesForPick,
  listInvSerialsForPick,
  listInvStocksForPick,
  listMfgOrders,
  listMfgPicks,
  listWarehousesSimple,
  pushReceiptFromPick,
  pushReturnFromPick,
  suggestKitPick,
  unauditMfgPick,
  updateMfgPick,
  type MfgOrderView,
  type MfgPickView,
} from '../../api'
import DocDetailDrawer from '../../components/DocDetailDrawer.vue'

interface BatchOpt {
  batchNo: string
  label: string
}

const loading = ref(false)
const saving = ref(false)
const detailVisible = ref(false)
const detailId = ref('')
const list = ref<MfgPickView[]>([])
const query = reactive({ billNo: '', docStatus: '', page: 1, pageSize: 20 })

const dialogVisible = ref(false)
const editingId = ref('')
const editingBillNo = ref('')
const orders = ref<MfgOrderView[]>([])
const warehouses = ref<Array<{ id: string; whCode: string; whName: string }>>([])
const batchOptionsMap = reactive<Record<string, BatchOpt[]>>({})
const serialOptionsMap = reactive<Record<string, string[]>>({})
const loadingOptKeys = new Set<string>()

const form = reactive({
  orderId: '',
  pickType: 'kit',
  kitQty: 1,
  warehouseId: '',
  overReason: '',
  remark: '',
  items: [] as any[],
})

const optKey = (warehouseId: string, itemId: string) => `${warehouseId || ''}:${itemId || ''}`

const getBatchOptions = (warehouseId: string, itemId: string): BatchOpt[] =>
  batchOptionsMap[optKey(warehouseId, itemId)] || []

const getSerialOptions = (warehouseId: string, itemId: string): string[] =>
  serialOptionsMap[optKey(warehouseId, itemId)] || []

const ensureItemOptions = async (warehouseId: string, itemId: string, force = false) => {
  if (!warehouseId || !itemId) return
  const key = optKey(warehouseId, itemId)
  if (!force && (batchOptionsMap[key] || loadingOptKeys.has(key))) return
  loadingOptKeys.add(key)
  try {
    const [stockRes, batchRes, serialRes] = await Promise.all([
      listInvStocksForPick({ warehouseId, itemId, stockStatus: 'normal', onlyNonZero: true, pageSize: 100 }).catch(() => ({ list: [] })),
      listInvBatchesForPick({ itemId, status: 'normal', pageSize: 100 }).catch(() => ({ list: [] })),
      listInvSerialsForPick({ warehouseId, itemId, status: 'in_stock', pageSize: 200 }).catch(() => ({ list: [] })),
    ])
    const byBatch = new Map<string, { onHand: number; avail: number; exp?: string }>()
    for (const s of stockRes.list || []) {
      const bno = (s.batchNo || '').trim()
      if (!bno || Number(s.onHandQty || 0) <= 0) continue
      const prev = byBatch.get(bno) || { onHand: 0, avail: 0, exp: s.expiryDate }
      prev.onHand += Number(s.onHandQty || 0)
      prev.avail += Math.max(0, Number(s.availableQty || 0))
      if (!prev.exp && s.expiryDate) prev.exp = s.expiryDate
      byBatch.set(bno, prev)
    }
    const opts: BatchOpt[] = []
    for (const [bno, info] of byBatch.entries()) {
      const expTxt = info.exp ? ` · 效期${info.exp.slice(0, 10)}` : ''
      opts.push({ batchNo: bno, label: `${bno}（现存 ${info.onHand} / 可用 ${info.avail}${expTxt}）` })
    }
    for (const b of batchRes.list || []) {
      const bno = (b.batchNo || '').trim()
      if (!bno || byBatch.has(bno)) continue
      const expTxt = b.expiryDate ? ` · 效期${b.expiryDate.slice(0, 10)}` : ''
      opts.push({ batchNo: bno, label: `${bno}（档案${expTxt}）` })
    }
    batchOptionsMap[key] = opts
    serialOptionsMap[key] = (serialRes.list || []).map((s) => s.serialNo).filter(Boolean)
  } finally {
    loadingOptKeys.delete(key)
  }
}

const preloadAllRowOptions = async () => {
  await Promise.all(form.items.map((it) => ensureItemOptions(it.warehouseId, it.itemId, true)))
}

const load = async () => {
  loading.value = true
  try {
    const res = await listMfgPicks(query)
    list.value = res.list || []
  } finally {
    loading.value = false
  }
}

const openCreate = async () => {
  const [oRes, wRes] = await Promise.all([
    listMfgOrders({ page: 1, pageSize: 100 }),
    listWarehousesSimple(),
  ])
  orders.value = (oRes.list || []).filter((o) => o.docStatus === 'approved' && !o.closed && o.mfgStatus !== 'planned')
  warehouses.value = wRes || []
  editingId.value = ''
  editingBillNo.value = ''
  form.orderId = ''
  form.pickType = 'kit'
  form.kitQty = 1
  form.warehouseId = ''
  form.overReason = ''
  form.remark = ''
  form.items = []
  dialogVisible.value = true
}

const openEdit = async (id: string) => {
  const [pick, oRes, wRes] = await Promise.all([
    getMfgPick(id),
    listMfgOrders({ page: 1, pageSize: 100 }),
    listWarehousesSimple(),
  ])
  orders.value = oRes.list || []
  warehouses.value = wRes || []
  editingId.value = pick.id
  editingBillNo.value = pick.billNo
  form.orderId = pick.orderId
  form.pickType = pick.pickType || 'kit'
  form.kitQty = Number(pick.kitQty || 1)
  form.warehouseId = pick.warehouseId || ''
  form.overReason = pick.overReason || ''
  form.remark = pick.remark || ''
  form.items = (pick.items || []).map((it) => ({
    orderBomId: it.orderBomId,
    itemId: it.itemId,
    itemCode: it.itemCode,
    itemName: it.itemName,
    trackMode: it.trackMode || '',
    unitId: it.unitId,
    qty: Number(it.qty || 0),
    warehouseId: it.warehouseId,
    locationId: it.locationId,
    batchNo: it.batchNo || '',
    serialList: (it.serialNos || '')
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean),
    remark: it.remark || '',
  }))
  dialogVisible.value = true
  await preloadAllRowOptions()
}

const loadKitSuggest = async () => {
  if (!form.orderId) return
  const rows = await suggestKitPick(form.orderId, String(form.kitQty || 1))
  const defaultWh = form.warehouseId || warehouses.value[0]?.id || ''
  form.items = (rows || []).map((r) => ({
    orderBomId: r.orderBomId,
    itemId: r.itemId,
    itemCode: r.itemCode,
    itemName: r.itemName,
    trackMode: r.trackMode || '',
    unitId: r.unitId,
    requiredQty: r.requiredQty,
    issuedQty: r.issuedQty,
    qty: Number(r.suggestQty || 0),
    warehouseId: r.warehouseId || defaultWh,
    batchNo: '',
    serialList: [] as string[],
  }))
  await preloadAllRowOptions()
}

const splitRow = (index: number) => {
  const src = form.items[index]
  if (!src) return
  form.items.splice(index + 1, 0, {
    ...src,
    qty: 0,
    batchNo: '',
    serialList: [],
    locationId: undefined,
  })
}

const removeRow = (index: number) => {
  if (form.items.length <= 1) return
  form.items.splice(index, 1)
}

const applyDefaultWh = () => {
  if (!form.warehouseId) return
  for (const it of form.items) {
    if (!it.warehouseId) {
      it.warehouseId = form.warehouseId
      ensureItemOptions(it.warehouseId, it.itemId)
    }
  }
}

const handleSave = async () => {
  const validItems = form.items.filter((i) => Number(i.qty) > 0)
  if (!form.orderId || !validItems.length) return ElMessage.warning('请选择生产订单并填写领料数量')
  const payload = {
    billDate: new Date().toISOString(),
    orderId: form.orderId,
    warehouseId: form.warehouseId || undefined,
    pickType: form.pickType || 'kit',
    kitQty: String(form.kitQty || 1),
    overReason: form.overReason,
    remark: form.remark,
    items: validItems.map((i) => ({
      orderBomId: i.orderBomId,
      itemId: i.itemId,
      unitId: i.unitId,
      qty: String(i.qty),
      warehouseId: i.warehouseId,
      locationId: i.locationId,
      batchNo: (i.batchNo || '').trim(),
      serialNos: Array.isArray(i.serialList) ? i.serialList.join(',') : '',
      remark: i.remark || '',
    })),
  }
  saving.value = true
  try {
    if (editingId.value) {
      await updateMfgPick(editingId.value, payload)
      ElMessage.success('领料单修改已保存')
    } else {
      await createMfgPick(payload)
      ElMessage.success('领料草稿已创建')
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

const handleAudit = async (id: string) => {
  await auditMfgPick(id)
  ElMessage.success('领料过账成功，已核销预扣并累加材料成本')
  await load()
}

const openDetail = (id: string) => {
  detailId.value = id
  detailVisible.value = true
}

const handlePushReturn = async (id: string) => {
  const res = await pushReturnFromPick(id)
  ElMessage.success(`已下推生产退料单 ${res.billNo}（草稿），请在「生产退料」中核对过账`)
  await load()
}

const handlePushReceipt = async (id: string) => {
  const res = await pushReceiptFromPick(id)
  ElMessage.success(`已下推完工入库单 ${res.billNo}（草稿），请在「生产入库」中核对过账`)
  await load()
}

const handleUnaudit = async (id: string) => {
  await ElMessageBox.confirm('确认反审核并红字冲销该生产领料单？', '提示', { type: 'warning' })
  await unauditMfgPick(id)
  ElMessage.success('已反审核冲销')
  await load()
}

const handleDelete = async (id: string) => {
  await ElMessageBox.confirm('确认删除该领料草稿？', '提示', { type: 'warning' })
  await deleteMfgPick(id)
  ElMessage.success('已删除')
  await load()
}

onMounted(load)
</script>
