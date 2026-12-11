<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '@/api'

const tab = ref<'shipments' | 'sal_returns' | 'pur_returns'>('shipments')
const shipments = ref<any[]>([])
const deliveries = ref<any[]>([])
const salReturns = ref<any[]>([])
const purReturns = ref<any[]>([])

const shipDrawer = ref(false)
const shipForm = reactive({ deliveryId: '', carrierName: '顺丰速运', trackingNo: '', packageCount: 1, remark: '' })

async function loadAll() {
  const [sh, dl, sr, pr] = await Promise.all([
    api.listShipments(),
    api.listSalDeliveries(),
    api.listSalReturns(),
    api.listPurReturns()
  ])
  shipments.value = sh?.list || []
  deliveries.value = dl?.list || []
  salReturns.value = sr?.list || []
  purReturns.value = pr?.list || []
}

async function submitShipment() {
  await api.createShipment(shipForm)
  ElMessage.success('发货物流记录已登记')
  shipDrawer.value = false
  loadAll()
}

async function handleSign(row: any) {
  const { value } = await ElMessageBox.prompt('请输入签收人姓名', `确认签收 · ${row.shipmentNo}`, { inputValue: '客户本人' })
  await api.signShipment(row.id, value)
  ElMessage.success('已标记客户签收')
  loadAll()
}

onMounted(loadAll)
</script>

<template>
  <div class="erp-card">
    <div class="flex items-center justify-between mb-3">
      <el-radio-group v-model="tab">
        <el-radio-button value="shipments">发货物流记录</el-radio-button>
        <el-radio-button value="sal_returns">客户退货单</el-radio-button>
        <el-radio-button value="pur_returns">采购退货单</el-radio-button>
      </el-radio-group>
      <el-button v-if="tab === 'shipments'" type="primary" @click="shipDrawer = true">+ 登记物流发运</el-button>
    </div>

    <el-table v-if="tab === 'shipments'" :data="shipments" border stripe>
      <el-table-column prop="shipmentNo" label="发运单号" width="170" />
      <el-table-column prop="deliveryNo" label="关联出库单" width="170" />
      <el-table-column prop="carrierName" label="承运商" width="120" />
      <el-table-column prop="trackingNo" label="运单号" width="160" />
      <el-table-column prop="packageCount" label="包裹数" width="80" align="center" />
      <el-table-column prop="status" label="状态" width="100">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 'signed' ? 'success' : 'primary'">{{ row.status === 'signed' ? '已签收' : '已发运' }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="signedBy" label="签收人" width="100" />
      <el-table-column label="操作" width="120">
        <template #default="{ row }">
          <el-button v-if="row.status !== 'signed'" link type="success" @click="handleSign(row)">确认签收</el-button>
        </template>
      </el-table-column>
    </el-table>

    <el-table v-if="tab === 'sal_returns'" :data="salReturns" border stripe>
      <el-table-column prop="returnNo" label="客户退货单号" width="180" />
      <el-table-column prop="returnDate" label="退货日期" width="120" />
      <el-table-column prop="amountInclTax" label="退款总额" width="120" align="right" />
      <el-table-column prop="returnReason" label="退货原因" min-width="200" />
      <el-table-column prop="status" label="状态" width="100" />
    </el-table>

    <el-table v-if="tab === 'pur_returns'" :data="purReturns" border stripe>
      <el-table-column prop="returnNo" label="采购退货单号" width="180" />
      <el-table-column prop="returnDate" label="退货日期" width="120" />
      <el-table-column prop="amountInclTax" label="退货总额" width="120" align="right" />
      <el-table-column prop="returnReason" label="退货原因" min-width="200" />
      <el-table-column prop="status" label="状态" width="100" />
    </el-table>

    <el-drawer v-model="shipDrawer" title="登记发货物流" size="420px">
      <el-form :model="shipForm" label-width="90px">
        <el-form-item label="销售出库单" required>
          <el-select v-model="shipForm.deliveryId" filterable class="w-full">
            <el-option v-for="d in deliveries" :key="d.id" :label="`${d.deliveryNo} (${d.sourceOrderNo})`" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="物流公司" required><el-input v-model="shipForm.carrierName" /></el-form-item>
        <el-form-item label="运单号" required><el-input v-model="shipForm.trackingNo" /></el-form-item>
        <el-form-item label="包裹数"><el-input-number v-model="shipForm.packageCount" :min="1" /></el-form-item>
        <el-form-item label="备注"><el-input v-model="shipForm.remark" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="shipDrawer = false">取消</el-button>
        <el-button type="primary" @click="submitShipment">保存</el-button>
      </template>
    </el-drawer>
  </div>
</template>
