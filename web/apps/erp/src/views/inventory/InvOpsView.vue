<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '@/api'

const activeTab = ref<'transfer' | 'stocktake' | 'other_io' | 'trace'>('transfer')
const warehouses = ref<any[]>([])
const items = ref<any[]>([])

const transfers = ref<any[]>([])
const stocktakes = ref<any[]>([])
const otherIOs = ref<any[]>([])
const traceKeyword = ref('')
const traceRecords = ref<any[]>([])

// 调拨抽屉
const trDrawer = ref(false)
const trForm = reactive({
  mode: 'one_step',
  fromWhId: '',
  toWhId: '',
  remark: '',
  itemId: '',
  qty: '1'
})

// 盘点抽屉
const stDrawer = ref(false)
const stForm = reactive({ warehouseId: '', blindMode: false, remark: '' })
const countDrawer = ref(false)
const activeStocktake = ref<any>(null)

// 其他出入库抽屉
const ioDrawer = ref(false)
const ioForm = reactive({
  direction: 'in',
  reasonCode: 'init',
  warehouseId: '',
  itemId: '',
  qty: '1',
  unitCost: '0',
  remark: ''
})

async function loadAll() {
  const [whs, its, trs, sts, ios] = await Promise.all([
    api.listWarehouses(),
    api.listItems({ page: 1, pageSize: 100 }),
    api.listTransfers(),
    api.listStocktakes(),
    api.listOtherIO()
  ])
  warehouses.value = whs || []
  items.value = its?.list || []
  transfers.value = trs?.list || []
  stocktakes.value = sts?.list || []
  otherIOs.value = ios?.list || []
}

async function submitTransfer() {
  const item = items.value.find((i) => i.id === trForm.itemId)
  await api.createTransfer({
    mode: trForm.mode,
    fromWhId: trForm.fromWhId,
    toWhId: trForm.toWhId,
    remark: trForm.remark,
    items: [{ itemId: trForm.itemId, unitId: item?.baseUnitId, qty: trForm.qty }]
  })
  ElMessage.success('调拨单已创建')
  trDrawer.value = false
  loadAll()
}

async function shipTransfer(id: string) {
  await api.shipTransfer(id)
  ElMessage.success('调拨已发出')
  loadAll()
}

async function receiveTransfer(id: string) {
  await api.receiveTransfer(id)
  ElMessage.success('调拨已签收入库')
  loadAll()
}

async function submitStocktake() {
  await api.createStocktake(stForm)
  ElMessage.success('盘点任务已生成账面快照')
  stDrawer.value = false
  loadAll()
}

async function openCount(row: any) {
  activeStocktake.value = await api.getStocktake(row.id)
  countDrawer.value = true
}

async function postStocktake() {
  const counts = (activeStocktake.value?.items || []).map((it: any) => ({
    id: it.id,
    actualQty: String(it.actualQty)
  }))
  await api.postStocktake(activeStocktake.value.id, counts)
  ElMessage.success('盘点盈亏已过账调平实时库存')
  countDrawer.value = false
  loadAll()
}

async function submitOtherIO() {
  const item = items.value.find((i) => i.id === ioForm.itemId)
  await api.createOtherIO({
    direction: ioForm.direction,
    reasonCode: ioForm.reasonCode,
    warehouseId: ioForm.warehouseId,
    remark: ioForm.remark,
    items: [{ itemId: ioForm.itemId, unitId: item?.baseUnitId, qty: ioForm.qty, unitCost: ioForm.unitCost }]
  })
  ElMessage.success('其他出入库已过账')
  ioDrawer.value = false
  loadAll()
}

async function runTrace() {
  traceRecords.value = (await api.traceInventory(traceKeyword.value.trim())) || []
}

onMounted(loadAll)
</script>

<template>
  <div class="erp-card">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
      <el-radio-group v-model="activeTab">
        <el-radio-button value="transfer">库存调拨</el-radio-button>
        <el-radio-button value="stocktake">库存盘点</el-radio-button>
        <el-radio-button value="other_io">其他出入库</el-radio-button>
        <el-radio-button value="trace">批次与单据追溯</el-radio-button>
      </el-radio-group>

      <div>
        <el-button v-if="activeTab === 'transfer'" type="primary" @click="trDrawer = true">+ 新建调拨单</el-button>
        <el-button v-if="activeTab === 'stocktake'" type="primary" @click="stDrawer = true">+ 新建盘点单</el-button>
        <el-button v-if="activeTab === 'other_io'" type="primary" @click="ioDrawer = true">+ 新建其他出入库</el-button>
      </div>
    </div>

    <!-- 1. 库存调拨 -->
    <el-table v-if="activeTab === 'transfer'" :data="transfers" border stripe>
      <el-table-column prop="transferNo" label="调拨单号" width="180" />
      <el-table-column label="调拨模式" width="110">
        <template #default="{ row }">{{ row.mode === 'two_step' ? '两步在途' : '一步直调' }}</template>
      </el-table-column>
      <el-table-column prop="status" label="状态" width="110">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 'completed' ? 'success' : row.status === 'in_transit' ? 'warning' : 'info'">
            {{ row.status }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="remark" label="备注" min-width="180" />
      <el-table-column label="操作" width="180">
        <template #default="{ row }">
          <el-button v-if="row.status === 'draft'" link type="primary" @click="shipTransfer(row.id)">确认发出</el-button>
          <el-button v-if="row.status === 'in_transit'" link type="success" @click="receiveTransfer(row.id)">调入签收</el-button>
        </template>
      </el-table-column>
    </el-table>

    <!-- 2. 库存盘点 -->
    <el-table v-if="activeTab === 'stocktake'" :data="stocktakes" border stripe>
      <el-table-column prop="stocktakeNo" label="盘点单号" width="180" />
      <el-table-column label="盲盘" width="80" align="center">
        <template #default="{ row }">{{ row.blindMode ? '是' : '否' }}</template>
      </el-table-column>
      <el-table-column prop="diffTotalCost" label="盈亏金额" width="120" align="right" />
      <el-table-column prop="status" label="状态" width="110">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 'posted' ? 'success' : 'warning'">{{ row.status }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="150">
        <template #default="{ row }">
          <el-button link type="primary" @click="openCount(row)">{{ row.status === 'counting' ? '录入实盘与过账' : '查看明细' }}</el-button>
        </template>
      </el-table-column>
    </el-table>

    <!-- 3. 其他出入库 -->
    <el-table v-if="activeTab === 'other_io'" :data="otherIOs" border stripe>
      <el-table-column prop="ioNo" label="单号" width="180" />
      <el-table-column prop="direction" label="方向" width="80">
        <template #default="{ row }">
          <el-tag size="small" :type="row.direction === 'in' ? 'success' : 'warning'">{{ row.direction === 'in' ? '入库' : '出库' }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="reasonCode" label="业务原因" width="110" />
      <el-table-column prop="totalCost" label="成本总额" width="120" align="right" />
      <el-table-column prop="postedBy" label="过账人" width="100" />
      <el-table-column prop="remark" label="备注" min-width="180" />
    </el-table>

    <!-- 4. 批次/单据追溯 -->
    <div v-if="activeTab === 'trace'">
      <div class="flex gap-2 mb-4">
        <el-input v-model="traceKeyword" placeholder="输入批次号 / 来源单号 / 流水号回车追溯" class="!w-80" @keyup.enter="runTrace" />
        <el-button type="primary" @click="runTrace">立即追溯</el-button>
      </div>
      <el-timeline v-if="traceRecords.length > 0">
        <el-timeline-item
          v-for="rec in traceRecords"
          :key="rec.id"
          :timestamp="rec.postedAt"
          :type="rec.direction === 'in' ? 'success' : 'warning'"
        >
          <div class="text-sm font-medium">{{ rec.bizType }} · {{ rec.bizNo }}</div>
          <div class="text-xs text-slate-500 mt-1">
            变动: <b>{{ rec.changeQty }}</b> (前: {{ rec.beforeQty }} → 后: {{ rec.afterQty }}) · 操作人: {{ rec.postedBy }}
          </div>
        </el-timeline-item>
      </el-timeline>
      <el-empty v-else description="请输入批次号或单据号查询全生命周期流转记录" />
    </div>

    <!-- 调拨新建抽屉 -->
    <el-drawer v-model="trDrawer" title="新建库存调拨单" size="440px">
      <el-form :model="trForm" label-width="90px">
        <el-form-item label="调拨模式">
          <el-radio-group v-model="trForm.mode">
            <el-radio value="one_step">一步直调</el-radio>
            <el-radio value="two_step">两步在途</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="调出仓库" required>
          <el-select v-model="trForm.fromWhId" class="w-full">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="调入仓库" required>
          <el-select v-model="trForm.toWhId" class="w-full">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="物料" required>
          <el-select v-model="trForm.itemId" filterable class="w-full">
            <el-option v-for="i in items" :key="i.id" :label="`${i.itemCode} - ${i.itemName}`" :value="i.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="调拨数量" required><el-input v-model="trForm.qty" /></el-form-item>
        <el-form-item label="备注"><el-input v-model="trForm.remark" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="trDrawer = false">取消</el-button>
        <el-button type="primary" @click="submitTransfer">创建调拨单</el-button>
      </template>
    </el-drawer>

    <!-- 新建盘点抽屉 -->
    <el-drawer v-model="stDrawer" title="生成库存盘点任务" size="420px">
      <el-form :model="stForm" label-width="90px">
        <el-form-item label="盘点仓库" required>
          <el-select v-model="stForm.warehouseId" class="w-full">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="盲盘模式"><el-switch v-model="stForm.blindMode" /></el-form-item>
        <el-form-item label="备注"><el-input v-model="stForm.remark" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="stDrawer = false">取消</el-button>
        <el-button type="primary" @click="submitStocktake">生成账面快照</el-button>
      </template>
    </el-drawer>

    <!-- 实盘录入与过账抽屉 -->
    <el-drawer v-model="countDrawer" :title="`盘点单 ${activeStocktake?.stocktakeNo || ''}`" size="680px">
      <el-table v-if="activeStocktake" :data="activeStocktake.items || []" border>
        <el-table-column prop="itemId" label="物料 ID" min-width="180" show-overflow-tooltip />
        <el-table-column v-if="!activeStocktake.blindMode || activeStocktake.status === 'posted'" prop="bookQty" label="账面数" width="100" align="right" />
        <el-table-column label="实盘数" width="120">
          <template #default="{ row }">
            <el-input v-model="row.actualQty" :disabled="activeStocktake.status === 'posted'" />
          </template>
        </el-table-column>
        <el-table-column v-if="activeStocktake.status === 'posted'" prop="diffQty" label="差异" width="90" align="right" />
      </el-table>
      <template #footer>
        <el-button @click="countDrawer = false">关闭</el-button>
        <el-button v-if="activeStocktake?.status === 'counting'" type="primary" @click="postStocktake">确认过账调账</el-button>
      </template>
    </el-drawer>

    <!-- 其他出入库抽屉 -->
    <el-drawer v-model="ioDrawer" title="新建其他出入库并过账" size="440px">
      <el-form :model="ioForm" label-width="90px">
        <el-form-item label="方向">
          <el-radio-group v-model="ioForm.direction">
            <el-radio value="in">入库</el-radio>
            <el-radio value="out">出库</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="业务原因">
          <el-select v-model="ioForm.reasonCode" class="w-full">
            <el-option label="期初导入" value="init" />
            <el-option label="内部领用" value="consume" />
            <el-option label="报废处理" value="scrap" />
            <el-option label="样品/赠品" value="gift" />
          </el-select>
        </el-form-item>
        <el-form-item label="仓库" required>
          <el-select v-model="ioForm.warehouseId" class="w-full">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="物料" required>
          <el-select v-model="ioForm.itemId" filterable class="w-full">
            <el-option v-for="i in items" :key="i.id" :label="`${i.itemCode} - ${i.itemName}`" :value="i.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="数量" required><el-input v-model="ioForm.qty" /></el-form-item>
        <el-form-item v-if="ioForm.direction === 'in'" label="单位成本"><el-input v-model="ioForm.unitCost" /></el-form-item>
        <el-form-item label="备注"><el-input v-model="ioForm.remark" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="ioDrawer = false">取消</el-button>
        <el-button type="primary" @click="submitOtherIO">过账</el-button>
      </template>
    </el-drawer>
  </div>
</template>
