<template>
  <div class="p-4 space-y-4">
    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
        <div class="flex flex-wrap items-center gap-2">
          <el-input v-model="query.keyword" placeholder="需求单号 / 来源单号 / 跟踪号" clearable style="width: 220px" @keyup.enter="load" />
          <el-select v-model="query.demandType" placeholder="需求来源" clearable style="width: 140px" @change="load">
            <el-option label="销售订单" value="sal_order" />
            <el-option label="销售计划" value="sal_forecast" />
            <el-option label="商机预测" value="sal_opportunity" />
            <el-option label="安全库存" value="safety_stock" />
            <el-option label="手工需求" value="manual" />
          </el-select>
          <el-select v-model="query.planStrategy" placeholder="计划策略" clearable style="width: 130px" @change="load">
            <el-option label="按单(MTO)" value="mto" />
            <el-option label="按库存(MTS)" value="mts" />
          </el-select>
          <el-button type="primary" @click="load">查询</el-button>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <el-button v-perm="'plan:demand:sync'" type="success" :loading="syncing" @click="handleSync">
            同步销售需求（自动预测冲减）
          </el-button>
          <el-button v-perm="'plan:demand:add'" type="primary" @click="openCreate">新增手工需求</el-button>
          <el-button v-perm="'plan:demand:edit'" @click="handleReleaseTrack">MTO跟踪号调剂</el-button>
        </div>
      </div>

      <el-table :data="list" v-loading="loading" border stripe>
        <el-table-column prop="billNo" label="需求单号" width="160" />
        <el-table-column prop="demandType" label="来源类型" width="110">
          <template #default="{ row }">
            <el-tag size="small">{{ demandTypeLabel(row.demandType) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="sourceBillNo" label="来源单号" width="150" />
        <el-table-column label="物料" min-width="180">
          <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column prop="qty" label="毛需求" width="100" align="right" />
        <el-table-column prop="consumedQty" label="已冲减" width="95" align="right" />
        <el-table-column prop="netQty" label="净需求" width="100" align="right">
          <template #default="{ row }">
            <span class="font-semibold text-blue-600">{{ row.netQty }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="requiredDate" label="需求日期" width="115">
          <template #default="{ row }">{{ (row.requiredDate || '').slice(0, 10) }}</template>
        </el-table-column>
        <el-table-column prop="planStrategy" label="策略" width="90">
          <template #default="{ row }">
            <el-tag :type="row.planStrategy === 'mto' ? 'warning' : 'info'" size="small">
              {{ row.planStrategy === 'mto' ? 'MTO' : 'MTS' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="planTrackNo" label="MTO跟踪号" width="150" />
        <el-table-column prop="priority" label="优先级" width="75" align="center" />
        <el-table-column label="操作" width="100" fixed="right">
          <template #default="{ row }">
            <el-button v-perm="'plan:demand:remove'" link type="danger" size="small" @click="handleDelete(row.id)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="flex justify-end mt-3">
        <el-pagination
          v-model:current-page="query.page"
          v-model:page-size="query.pageSize"
          :total="total"
          layout="total, prev, pager, next"
          @current-change="load"
        />
      </div>
    </el-card>

    <el-dialog v-model="dialogVisible" title="新增需求" width="520px">
      <el-form :model="form" label-width="100px">
        <el-form-item label="物料" required>
          <el-select v-model="form.itemId" filterable placeholder="选择物料" style="width: 100%">
            <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} - ${it.itemName}`" :value="it.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="需求数量" required>
          <el-input-number v-model="form.qty" :min="0.001" :precision="2" style="width: 100%" />
        </el-form-item>
        <el-form-item label="需求日期" required>
          <el-date-picker v-model="form.requiredDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </el-form-item>
        <el-form-item label="计划策略">
          <el-radio-group v-model="form.planStrategy">
            <el-radio value="mts">按库存(MTS)</el-radio>
            <el-radio value="mto">按单(MTO)</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="form.planStrategy === 'mto'" label="跟踪号">
          <el-input v-model="form.planTrackNo" placeholder="例如 TRK-SO202612120001" />
        </el-form-item>
        <el-form-item label="优先级">
          <el-input-number v-model="form.priority" :min="1" :max="9" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="handleSave">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  createDemand,
  deleteDemand,
  listDemands,
  releaseTrackNo,
  searchItems,
  syncSalesDemands,
  type DemandView,
} from '../../api'

const loading = ref(false)
const syncing = ref(false)
const saving = ref(false)
const list = ref<DemandView[]>([])
const total = ref(0)
const items = ref<any[]>([])
const query = reactive({ keyword: '', demandType: '', planStrategy: '', page: 1, pageSize: 20 })

const dialogVisible = ref(false)
const form = reactive({
  itemId: '',
  qty: 10,
  requiredDate: new Date(Date.now() + 7 * 86400000).toISOString().slice(0, 10),
  planStrategy: 'mts',
  planTrackNo: '',
  priority: 5,
  remark: '',
})

const demandTypeLabel = (t: string) =>
  ({ sal_order: '销售订单', sal_forecast: '销售计划', sal_opportunity: '商机预测', safety_stock: '安全库存', manual: '手工需求' }[t] || t)

const load = async () => {
  loading.value = true
  try {
    const res = await listDemands(query)
    list.value = res.list || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

const handleSync = async () => {
  syncing.value = true
  try {
    const res = await syncSalesDemands('')
    ElMessage.success(`同步完成：拉取 ${res.syncedCount} 条需求，完成 ${res.consumedCount} 条预测冲减`)
    await load()
  } finally {
    syncing.value = false
  }
}

const openCreate = async () => {
  if (items.value.length === 0) {
    const res = await searchItems('')
    items.value = res.list || []
  }
  dialogVisible.value = true
}

const handleSave = async () => {
  if (!form.itemId) return ElMessage.warning('请选择物料')
  saving.value = true
  try {
    await createDemand({
      demandType: 'manual',
      itemId: form.itemId,
      qty: String(form.qty),
      requiredDate: new Date(form.requiredDate).toISOString(),
      planStrategy: form.planStrategy,
      planTrackNo: form.planTrackNo,
      priority: form.priority,
      remark: form.remark,
    })
    ElMessage.success('需求已创建')
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

const handleDelete = async (id: string) => {
  await ElMessageBox.confirm('确认删除该需求？', '提示', { type: 'warning' })
  await deleteDemand(id)
  ElMessage.success('已删除')
  await load()
}

const handleReleaseTrack = async () => {
  const { value } = await ElMessageBox.prompt('请输入要释放为公共 MTS 的 MTO 跟踪号', 'MTO 跟踪号调剂', {
    inputPlaceholder: '如 TRK-SO202612120001',
  })
  if (!value) return
  const res = await releaseTrackNo(value)
  ElMessage.success(`已调剂释放 ${res.affected} 条需求/计划订单`)
  await load()
}

onMounted(load)
</script>
