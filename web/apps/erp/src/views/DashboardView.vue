<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useTour } from '@erp/admin-kit'
import { api } from '@/api'
import { ERP_TOUR_SCENARIOS } from '@/tours/scenarios'

const router = useRouter()
const { startScenario } = useTour(router)

const stats = ref({
  itemCount: 0,
  pendingPO: 0,
  pendingSO: 0,
  lowStockCount: 0
})

onMounted(async () => {
  try {
    stats.value = await api.dashboard()
  } catch {
    // 后端未启动时保持 0 展示
  }
})
</script>

<template>
  <div class="space-y-4">
    <!-- 顶部渐变横幅 -->
    <div class="rounded-xl bg-gradient-to-r from-blue-600 to-indigo-600 text-white p-5 flex flex-wrap items-center justify-between gap-4">
      <div>
        <h2 class="text-lg font-bold">欢迎使用轻量供应链 ERP</h2>
        <p class="text-xs text-blue-100 mt-1">核心原则：业务单据描述业务，库存核心统一记录实际物料变化。</p>
      </div>
      <div class="flex gap-2">
        <el-button type="default" @click="startScenario(ERP_TOUR_SCENARIOS[1])">演示：采购入库流程</el-button>
        <el-button type="default" @click="startScenario(ERP_TOUR_SCENARIOS[2])">演示：销售锁库发货</el-button>
      </div>
    </div>

    <!-- 4 张核心 KPI 卡片 -->
    <div data-tour="dashboard-kpis" class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <div class="erp-card cursor-pointer hover:border-blue-400 transition" @click="router.push('/scm/master/items')">
        <div class="text-xs text-slate-500">在用物料 / SKU 数</div>
        <div class="text-2xl font-bold text-slate-800 mt-2">{{ stats.itemCount }}</div>
      </div>
      <div class="erp-card cursor-pointer hover:border-blue-400 transition" @click="router.push('/scm/pur/orders')">
        <div class="text-xs text-slate-500">进行中采购订单</div>
        <div class="text-2xl font-bold text-blue-600 mt-2">{{ stats.pendingPO }}</div>
      </div>
      <div class="erp-card cursor-pointer hover:border-blue-400 transition" @click="router.push('/scm/sal/orders')">
        <div class="text-xs text-slate-500">进行中销售订单</div>
        <div class="text-2xl font-bold text-emerald-600 mt-2">{{ stats.pendingSO }}</div>
      </div>
      <div class="erp-card cursor-pointer hover:border-red-400 transition" @click="router.push('/scm/inv/stocks')">
        <div class="text-xs text-slate-500">低库存预警物料</div>
        <div class="text-2xl font-bold text-red-500 mt-2">{{ stats.lowStockCount }}</div>
      </div>
    </div>

    <!-- 业务快捷流转卡片 -->
    <div class="erp-card">
      <div class="font-medium text-slate-700 mb-3">高频业务快捷入口</div>
      <div class="flex flex-wrap gap-3">
        <el-button type="primary" plain @click="router.push('/scm/master/items')">+ 新建物料</el-button>
        <el-button type="primary" plain @click="router.push('/scm/pur/orders')">+ 采购订单 / 收货入库</el-button>
        <el-button type="success" plain @click="router.push('/scm/sal/orders')">+ 销售订单 / 锁库出库</el-button>
        <el-button type="warning" plain @click="router.push('/scm/inv/stocks')">实时库存 & 期初入库</el-button>
        <el-button plain @click="router.push('/scm/inv/ledgers')">查看库存流水台账</el-button>
      </div>
    </div>
  </div>
</template>
