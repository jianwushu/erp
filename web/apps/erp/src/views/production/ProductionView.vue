<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '@/api'

const tab = ref<'orders' | 'boms'>('orders')
const boms = ref<any[]>([])
const orders = ref<any[]>([])
const items = ref<any[]>([])
const warehouses = ref<any[]>([])

const bomDrawer = ref(false)
const bomForm = reactive({
  bomCode: '',
  parentItemId: '',
  version: 'V1.0',
  baseQty: '1',
  items: [{ childItemId: '', unitId: '', qty: '1', scrapRate: '0' }]
})

const moDrawer = ref(false)
const moForm = reactive({ itemId: '', warehouseId: '', planQty: '10', remark: '' })

const selectedProductHasBOM = computed(() => {
  if (!moForm.itemId) return true
  return boms.value.some((b) => b.parentItemId === moForm.itemId && b.status === 1)
})

function hasPendingIssue(row: any) {
  if (row.status === 'completed') return false
  const lines = row.bomLines || []
  if (lines.length === 0) return true
  return lines.some((l: any) => Number(l.requiredQty) > Number(l.issuedQty || 0))
}

function issueStatusText(row: any) {
  const lines = row.bomLines || []
  if (lines.length === 0) {
    const hasBom = boms.value.some((b) => b.parentItemId === row.itemId && b.status === 1)
    return hasBom ? '待按 BOM 展开领料' : '未配置 BOM'
  }
  const allIssued = lines.every((l: any) => Number(l.issuedQty || 0) >= Number(l.requiredQty))
  return allIssued ? `已领齐 (${lines.length}项)` : `待领料 (${lines.length}项)`
}

function orderStatusLabel(status: string) {
  if (status === 'released') return '已下达'
  if (status === 'in_progress') return '生产中'
  if (status === 'completed') return '已完工'
  return status
}

async function loadAll() {
  const [bs, os, its, whs] = await Promise.all([
    api.listBOMs(),
    api.listMfgOrders(),
    api.listItems({ page: 1, pageSize: 100 }),
    api.listWarehouses()
  ])
  boms.value = bs || []
  orders.value = os?.list || []
  items.value = its?.list || []
  warehouses.value = whs || []
}

function itemLabel(id: string) {
  const f = items.value.find((i) => i.id === id)
  return f ? `${f.itemCode} - ${f.itemName}` : id
}

async function submitBOM() {
  for (const row of bomForm.items) {
    const f = items.value.find((i) => i.id === row.childItemId)
    if (f) row.unitId = f.baseUnitId
  }
  await api.createBOM(bomForm)
  ElMessage.success('BOM 创建成功')
  bomDrawer.value = false
  loadAll()
}

async function submitMO() {
  const res = await api.createMfgOrder(moForm)
  if (res?.bomLines?.length > 0) {
    ElMessage.success('生产工单已下达并按 BOM 展开用料')
  } else {
    ElMessage.warning('生产工单已下达，但该产成品暂未配置 BOM，请先配置 BOM 再领料')
  }
  moDrawer.value = false
  loadAll()
}

async function handleIssue(row: any) {
  await ElMessageBox.confirm(`确认按工单 ${row.orderNo} 未领用料一键领料出库？`, '生产领料')
  await api.issueMfgMaterials(row.id)
  ElMessage.success('生产领料已过账，材料成本已归集至工单')
  loadAll()
}

async function handleComplete(row: any) {
  const { value } = await ElMessageBox.prompt('请输入本次完工入库数量', `完工入库 · ${row.orderNo}`, {
    inputValue: String(Number(row.planQty) - Number(row.completedQty || 0))
  })
  await api.completeMfgOrder(row.id, value)
  ElMessage.success('完工入库已过账，产成品实时库存已增加')
  loadAll()
}

onMounted(loadAll)
</script>

<template>
  <div class="erp-card">
    <div class="flex items-center justify-between mb-3">
      <el-radio-group v-model="tab">
        <el-radio-button value="orders">生产工单 (MO)</el-radio-button>
        <el-radio-button value="boms">BOM 物料清单</el-radio-button>
      </el-radio-group>
      <div>
        <el-button v-if="tab === 'orders'" type="primary" @click="moDrawer = true">+ 下达生产工单</el-button>
        <el-button v-if="tab === 'boms'" type="primary" @click="bomDrawer = true">+ 新建 BOM</el-button>
      </div>
    </div>

    <el-table v-if="tab === 'orders'" :data="orders" border stripe>
      <el-table-column type="expand">
        <template #default="{ row }">
          <div class="px-6 py-2">
            <div class="text-xs text-slate-500 mb-2">工单展开用料明细：</div>
            <el-table v-if="row.bomLines?.length" :data="row.bomLines" size="small" border>
              <el-table-column label="子件 / 原材料" min-width="200">
                <template #default="{ row: line }">{{ itemLabel(line.childItemId) }}</template>
              </el-table-column>
              <el-table-column prop="requiredQty" label="计划应领" width="120" align="right" />
              <el-table-column prop="issuedQty" label="已领数量" width="120" align="right" />
            </el-table>
            <el-alert v-else type="info" :closable="false" title="当前工单暂无展开用料；若已为该产成品配置 BOM，点击「一键领料」时将自动按最新默认 BOM 展开并领料。" />
          </div>
        </template>
      </el-table-column>
      <el-table-column prop="orderNo" label="工单号" width="180" />
      <el-table-column label="产成品" min-width="180">
        <template #default="{ row }">{{ itemLabel(row.itemId) }}</template>
      </el-table-column>
      <el-table-column prop="planQty" label="计划数量" width="100" align="right" />
      <el-table-column prop="completedQty" label="已完工" width="100" align="right" />
      <el-table-column label="领料进度" width="150">
        <template #default="{ row }">{{ issueStatusText(row) }}</template>
      </el-table-column>
      <el-table-column prop="actualMaterialCost" label="归集材料成本" width="120" align="right" />
      <el-table-column prop="status" label="状态" width="100">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 'completed' ? 'success' : row.status === 'in_progress' ? 'warning' : 'primary'">
            {{ orderStatusLabel(row.status) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="190">
        <template #default="{ row }">
          <el-button v-if="hasPendingIssue(row)" link type="warning" @click="handleIssue(row)">一键领料</el-button>
          <el-button v-if="row.status !== 'completed'" link type="success" @click="handleComplete(row)">完工入库</el-button>
        </template>
      </el-table-column>
    </el-table>

    <el-table v-else :data="boms" border stripe>
      <el-table-column prop="bomCode" label="BOM 编码" width="150" />
      <el-table-column label="产成品" min-width="200">
        <template #default="{ row }">{{ itemLabel(row.parentItemId) }}</template>
      </el-table-column>
      <el-table-column prop="version" label="版本" width="90" />
      <el-table-column prop="baseQty" label="基准产出" width="100" align="right" />
      <el-table-column label="子件数" width="90" align="center">
        <template #default="{ row }">{{ row.items?.length || 0 }}</template>
      </el-table-column>
    </el-table>

    <!-- 新建 BOM 抽屉 -->
    <el-drawer v-model="bomDrawer" title="新建 BOM 物料清单" size="640px">
      <el-form :model="bomForm" label-width="90px">
        <div class="grid grid-cols-2 gap-3">
          <el-form-item label="BOM 编码" required><el-input v-model="bomForm.bomCode" placeholder="如 BOM-001" /></el-form-item>
          <el-form-item label="版本号"><el-input v-model="bomForm.version" /></el-form-item>
        </div>
        <el-form-item label="产成品" required>
          <el-select v-model="bomForm.parentItemId" filterable class="w-full">
            <el-option v-for="i in items" :key="i.id" :label="`${i.itemCode} - ${i.itemName}`" :value="i.id" />
          </el-select>
        </el-form-item>
        <div class="flex justify-between items-center mb-2">
          <span class="font-medium text-sm">子件 / 原材料配比</span>
          <el-button type="primary" plain @click="bomForm.items.push({ childItemId: '', unitId: '', qty: '1', scrapRate: '0' })">+ 加子件</el-button>
        </div>
        <el-table :data="bomForm.items" border>
          <el-table-column label="原材料" min-width="180">
            <template #default="{ row }">
              <el-select v-model="row.childItemId" filterable class="w-full">
                <el-option v-for="i in items" :key="i.id" :label="`${i.itemCode} - ${i.itemName}`" :value="i.id" />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column label="单耗" width="90"><template #default="{ row }"><el-input v-model="row.qty" /></template></el-table-column>
          <el-table-column label="损耗(%)" width="90"><template #default="{ row }"><el-input v-model="row.scrapRate" /></template></el-table-column>
        </el-table>
      </el-form>
      <template #footer>
        <el-button @click="bomDrawer = false">取消</el-button>
        <el-button type="primary" @click="submitBOM">保存 BOM</el-button>
      </template>
    </el-drawer>

    <!-- 新建工单抽屉 -->
    <el-drawer v-model="moDrawer" title="下达生产工单" size="440px">
      <el-form :model="moForm" label-width="90px">
        <el-form-item label="产成品" required>
          <el-select v-model="moForm.itemId" filterable class="w-full">
            <el-option v-for="i in items" :key="i.id" :label="`${i.itemCode} - ${i.itemName}`" :value="i.id" />
          </el-select>
        </el-form-item>
        <el-alert
          v-if="!selectedProductHasBOM"
          type="warning"
          :closable="false"
          class="mb-3"
          title="该产成品尚未配置 BOM 物料清单，请先在「BOM 物料清单」中配置，否则无法领料。"
        />
        <el-form-item label="入库仓库" required>
          <el-select v-model="moForm.warehouseId" class="w-full">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="计划数量" required><el-input v-model="moForm.planQty" /></el-form-item>
        <el-form-item label="备注"><el-input v-model="moForm.remark" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="moDrawer = false">取消</el-button>
        <el-button type="primary" @click="submitMO">下达工单</el-button>
      </template>
    </el-drawer>
  </div>
</template>
