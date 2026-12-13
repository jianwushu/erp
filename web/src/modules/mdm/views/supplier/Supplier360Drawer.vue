<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useFieldPerm } from '@/erp-kit'
import { getSupplier, type MdmSupplier } from '../../api'
import {
  auditSupplierEval,
  createSupplierEval,
  createSupplierIncident,
  deleteSupplierEval,
  deleteSupplierIncident,
  getSupplier360,
  getSupplierPriceHistory,
  getSupplierScore,
  listOrders,
  listPriceLists,
  listSupplierEvals,
  listSupplierIncidents,
  recalcSupplierScore,
  updateSupplierIncident,
  type PurOrder,
  type PurPriceList,
  type Supplier360Summary,
  type SupplierEvalRecord,
  type SupplierIncidentRecord,
  type SupplierPriceHistoryResp,
  type SupplierScoreResp,
} from '@/modules/pur/api'

const props = defineProps<{
  modelValue: boolean
  supplierId: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'updated'): void
}>()

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
})

const { canViewPurPrice, canViewPartnerContact } = useFieldPerm()

const activeTab = ref('basic')
const loading = ref(false)
const recalcing = ref(false)

const detail = ref<MdmSupplier | null>(null)
const summary = ref<Supplier360Summary | null>(null)
const scoreResp = ref<SupplierScoreResp>({ latest: null, history: [] })
const priceResp = ref<SupplierPriceHistoryResp>({
  items: [],
  stats: { recordCount: 0 },
})
const selectedItemId = ref('')
const evals = ref<SupplierEvalRecord[]>([])
const incidents = ref<SupplierIncidentRecord[]>([])
const priceLists = ref<PurPriceList[]>([])
const orders = ref<PurOrder[]>([])

// 考评单弹窗
const evalDialogVisible = ref(false)
const evalForm = reactive({
  evalMode: 'order' as 'order' | 'periodic',
  evalPeriod: '',
  starRating: 5,
  responseScore: 85,
  cooperationScore: 85,
  serviceScore: 85,
  paymentTermScore: 85,
  tags: '',
  comment: '',
  autoAudit: true,
})

// 异常事件弹窗
const incidentDialogVisible = ref(false)
const incidentForm = reactive({
  incidentType: 'quality',
  severity: 'medium',
  title: '',
  description: '',
  deductScore: 5,
  sourceBillNo: '',
})

const distinctItems = computed(() => {
  const m = new Map<string, { id: string; label: string }>()
  for (const r of priceResp.value.items) {
    if (!m.has(r.itemId)) {
      m.set(r.itemId, { id: r.itemId, label: `${r.itemCode} ${r.itemName}` })
    }
  }
  return Array.from(m.values())
})

// 折线图数据（按日期升序）
const chartPoints = computed(() => {
  const src = selectedItemId.value
    ? priceResp.value.items.filter((i) => i.itemId === selectedItemId.value)
    : priceResp.value.items
  const list = [...src]
    .filter((i) => i.price != null && i.priceWithTax != null)
    .reverse()
  if (list.length === 0) return { width: 640, height: 180, exclPath: '', inclPath: '', dots: [] as any[] }
  const prices = list.flatMap((i) => [Number(i.price || 0), Number(i.priceWithTax || 0)])
  const minV = Math.min(...prices)
  const maxV = Math.max(...prices)
  const span = maxV - minV || 1
  const padX = 36
  const padY = 20
  const w = 640
  const h = 180
  const plotW = w - padX * 2
  const plotH = h - padY * 2
  const stepX = list.length > 1 ? plotW / (list.length - 1) : 0
  const toY = (v: number) => padY + plotH - ((v - minV) / span) * plotH

  const dots = list.map((it, idx) => {
    const x = list.length === 1 ? w / 2 : padX + idx * stepX
    const yExcl = toY(Number(it.price || 0))
    const yIncl = toY(Number(it.priceWithTax || 0))
    return {
      x,
      yExcl,
      yIncl,
      date: it.date,
      billNo: it.billNo,
      price: it.price,
      priceWithTax: it.priceWithTax,
    }
  })
  const exclPath = dots.map((d, i) => `${i === 0 ? 'M' : 'L'}${d.x.toFixed(1)},${d.yExcl.toFixed(1)}`).join(' ')
  const inclPath = dots.map((d, i) => `${i === 0 ? 'M' : 'L'}${d.x.toFixed(1)},${d.yIncl.toFixed(1)}`).join(' ')
  return { width: w, height: h, exclPath, inclPath, dots, minV, maxV }
})

function gradeTagType(grade?: string) {
  if (grade === 'A') return 'success'
  if (grade === 'B') return 'primary'
  if (grade === 'C') return 'warning'
  return 'danger'
}

function sourceTypeLabel(t: string) {
  if (t === 'pur_quote') return '报价单'
  if (t === 'pur_price_list') return '价目表'
  if (t === 'pur_order') return '采购订单'
  return t
}

async function loadAll() {
  if (!props.supplierId) return
  loading.value = true
  try {
    const [sup, sum, sc, ph, ev, inc, pls, ords] = await Promise.all([
      getSupplier(props.supplierId),
      getSupplier360(props.supplierId).catch(() => null),
      getSupplierScore(props.supplierId).catch(() => ({ latest: null, history: [] })),
      getSupplierPriceHistory(props.supplierId).catch(() => ({ items: [], stats: { recordCount: 0 } })),
      listSupplierEvals({ supplierId: props.supplierId, pageSize: 50 }).catch(() => ({ list: [], total: 0 })),
      listSupplierIncidents({ supplierId: props.supplierId, pageSize: 50 }).catch(() => ({ list: [], total: 0 })),
      listPriceLists({ supplierId: props.supplierId, docStatus: 'approved', pageSize: 50 }).catch(() => ({ list: [], total: 0 })),
      listOrders({ supplierId: props.supplierId, pageSize: 20 }).catch(() => ({ list: [], total: 0 })),
    ])
    detail.value = sup
    summary.value = sum
    scoreResp.value = sc
    priceResp.value = ph
    evals.value = ev.list || []
    incidents.value = inc.list || []
    priceLists.value = pls.list || []
    orders.value = ords.list || []
    selectedItemId.value = ''
  } finally {
    loading.value = false
  }
}

async function handleRecalcScore() {
  if (!props.supplierId) return
  recalcing.value = true
  try {
    await recalcSupplierScore(props.supplierId)
    ElMessage.success('信誉度评分已重算并同步主档')
    await loadAll()
    emit('updated')
  } finally {
    recalcing.value = false
  }
}

async function submitEval() {
  if (!props.supplierId) return
  await createSupplierEval({
    supplierId: props.supplierId,
    evalMode: evalForm.evalMode,
    evalPeriod: evalForm.evalPeriod,
    starRating: evalForm.starRating,
    responseScore: evalForm.responseScore,
    cooperationScore: evalForm.cooperationScore,
    serviceScore: evalForm.serviceScore,
    paymentTermScore: evalForm.paymentTermScore,
    tags: evalForm.tags,
    comment: evalForm.comment,
    autoAudit: evalForm.evalMode === 'order' ? evalForm.autoAudit : false,
  })
  ElMessage.success('考评单已创建')
  evalDialogVisible.value = false
  await loadAll()
  emit('updated')
}

async function handleAuditEval(row: SupplierEvalRecord) {
  await auditSupplierEval(row.id)
  ElMessage.success('已审核并重算信誉分')
  await loadAll()
  emit('updated')
}

async function handleDeleteEval(row: SupplierEvalRecord) {
  await ElMessageBox.confirm(`确认删除考评单 ${row.billNo}？`, '提示', { type: 'warning' })
  await deleteSupplierEval(row.id)
  ElMessage.success('已删除')
  await loadAll()
}

async function submitIncident() {
  if (!incidentForm.title.trim()) {
    ElMessage.warning('请填写事件标题')
    return
  }
  await createSupplierIncident({
    supplierId: props.supplierId,
    incidentType: incidentForm.incidentType,
    severity: incidentForm.severity,
    title: incidentForm.title.trim(),
    description: incidentForm.description.trim(),
    deductScore: incidentForm.deductScore,
    sourceBillNo: incidentForm.sourceBillNo.trim(),
  })
  ElMessage.success('异常事件已登记并更新信誉扣分')
  incidentDialogVisible.value = false
  Object.assign(incidentForm, { title: '', description: '', deductScore: 5, sourceBillNo: '' })
  await loadAll()
  emit('updated')
}

async function resolveIncident(row: SupplierIncidentRecord) {
  await updateSupplierIncident(row.id, {
    supplierId: row.supplierId,
    title: row.title,
    deductScore: Number(row.deductScore),
    status: 'resolved',
    resolutionNote: '已跟进闭环处理',
  })
  ElMessage.success('已标记闭环')
  await loadAll()
}

async function handleDeleteIncident(row: SupplierIncidentRecord) {
  await ElMessageBox.confirm(`确认删除异常记录「${row.title}」？`, '提示', { type: 'warning' })
  await deleteSupplierIncident(row.id)
  ElMessage.success('已删除并重算评分')
  await loadAll()
  emit('updated')
}

watch(
  () => [props.modelValue, props.supplierId],
  ([open, id]) => {
    if (open && id) {
      activeTab.value = 'basic'
      loadAll()
    }
  },
)
</script>

<template>
  <el-drawer
    v-model="visible"
    :title="detail ? `供应商 360 视图 · ${detail.supplierCode} ${detail.supplierName}` : '供应商 360 视图'"
    size="980px"
    destroy-on-close
  >
    <div v-loading="loading">
      <!-- 顶部概览条 -->
      <div v-if="detail" class="mb-4 flex flex-wrap items-center justify-between gap-3 rounded bg-gray-50 p-3">
        <div class="flex items-center gap-3">
          <el-tag :type="gradeTagType(detail.grade) as any" size="large" effect="dark">
            {{ detail.grade || 'B' }} 级
          </el-tag>
          <div>
            <div class="text-base font-semibold">{{ detail.supplierName }}</div>
            <div class="text-xs text-gray-500">
              编码：{{ detail.supplierCode }} · 币种：{{ detail.currencyCode }} · 信誉分：
              <span class="font-bold text-blue-600">{{ detail.creditScore }}</span>
            </div>
          </div>
        </div>
        <div class="flex items-center gap-2">
          <el-button
            v-perm="'pur:supplier360:recalc'"
            size="small"
            type="primary"
            plain
            :loading="recalcing"
            @click="handleRecalcScore"
          >
            立即重算信誉分
          </el-button>
        </div>
      </div>

      <el-tabs v-model="activeTab">
        <!-- 1. 基本档案 -->
        <el-tab-pane label="基本档案" name="basic">
          <el-descriptions v-if="detail" :column="2" border size="small">
            <el-descriptions-item label="供应商编码">{{ detail.supplierCode }}</el-descriptions-item>
            <el-descriptions-item label="供应商名称">{{ detail.supplierName }}</el-descriptions-item>
            <el-descriptions-item label="简称">{{ detail.shortName || '-' }}</el-descriptions-item>
            <el-descriptions-item label="分类">{{ detail.category || '-' }}</el-descriptions-item>
            <el-descriptions-item label="默认币种">{{ detail.currencyCode }}</el-descriptions-item>
            <el-descriptions-item label="状态">{{ detail.status }}</el-descriptions-item>
            <el-descriptions-item v-if="canViewPartnerContact" label="税号">{{ detail.taxNo || '-' }}</el-descriptions-item>
            <el-descriptions-item v-if="canViewPartnerContact" label="开户行 / 账号">
              {{ [detail.bankName, detail.bankAccount].filter(Boolean).join(' / ') || '-' }}
            </el-descriptions-item>
            <el-descriptions-item label="备注" :span="2">{{ detail.remark || '-' }}</el-descriptions-item>
          </el-descriptions>

          <div v-if="detail && detail.contacts?.length" class="mt-4">
            <div class="mb-2 text-sm font-medium">联系人</div>
            <el-table :data="detail.contacts" border size="small">
              <el-table-column prop="name" label="姓名" width="120" />
              <el-table-column prop="title" label="职务" width="120" />
              <el-table-column v-if="canViewPartnerContact" prop="phone" label="电话" width="150" />
              <el-table-column v-if="canViewPartnerContact" prop="email" label="邮箱" />
            </el-table>
          </div>
        </el-tab-pane>

        <!-- 2. 信誉度与评价 -->
        <el-tab-pane label="信誉度与评价" name="score">
          <div v-if="scoreResp.latest" class="mb-4 grid grid-cols-5 gap-3">
            <el-card shadow="never" body-class="p-3 text-center">
              <div class="text-xs text-gray-500">综合信誉分</div>
              <div class="mt-1 text-2xl font-bold text-blue-600">{{ scoreResp.latest.totalScore }}</div>
              <el-tag :type="gradeTagType(scoreResp.latest.grade) as any" size="small" class="mt-1">
                {{ scoreResp.latest.grade }} 级
              </el-tag>
            </el-card>
            <el-card shadow="never" body-class="p-3">
              <div class="text-xs text-gray-500">交期准时率 (30%)</div>
              <div class="mt-1 text-lg font-semibold">{{ scoreResp.latest.onTimeRate }}%</div>
              <div class="text-xs text-gray-400">得分 {{ scoreResp.latest.onTimeScore }}</div>
            </el-card>
            <el-card shadow="never" body-class="p-3">
              <div class="text-xs text-gray-500">质量合格率 (25%)</div>
              <div class="mt-1 text-lg font-semibold">{{ scoreResp.latest.qualityRate }}%</div>
              <div class="text-xs text-gray-400">得分 {{ scoreResp.latest.qualityScore }}</div>
            </el-card>
            <el-card shadow="never" body-class="p-3">
              <div class="text-xs text-gray-500">价格竞争力 (15%)</div>
              <div class="mt-1 text-lg font-semibold">{{ scoreResp.latest.priceWinRate }}%</div>
              <div class="text-xs text-gray-400">得分 {{ scoreResp.latest.priceScore }}</div>
            </el-card>
            <el-card shadow="never" body-class="p-3">
              <div class="text-xs text-gray-500">人工考评 (30%) / 扣分</div>
              <div class="mt-1 text-lg font-semibold">{{ scoreResp.latest.evalRawAvg }}</div>
              <div class="text-xs text-red-500">异常扣分 -{{ scoreResp.latest.incidentDeduct }}</div>
            </el-card>
          </div>
          <el-empty v-else description="暂无月度评分快照，请点击右上角「立即重算信誉分」" :image-size="60" />

          <!-- 月度评分历史 -->
          <div v-if="scoreResp.history.length" class="mb-4">
            <div class="mb-2 text-sm font-medium">月度评分趋势</div>
            <el-table :data="scoreResp.history" border size="small">
              <el-table-column prop="periodMonth" label="月份" width="95" />
              <el-table-column prop="onTimeRate" label="准时率%" width="90" align="right" />
              <el-table-column prop="qualityRate" label="合格率%" width="90" align="right" />
              <el-table-column prop="priceWinRate" label="中标率%" width="90" align="right" />
              <el-table-column prop="evalRawAvg" label="考评均分" width="90" align="right" />
              <el-table-column prop="incidentDeduct" label="异常扣分" width="90" align="right" />
              <el-table-column prop="totalScore" label="总分" width="80" align="right" />
              <el-table-column prop="grade" label="等级" width="70" align="center" />
            </el-table>
          </div>

          <!-- 考评单 -->
          <div class="mb-4">
            <div class="mb-2 flex items-center justify-between">
              <span class="text-sm font-medium">供应商考评单</span>
              <el-button v-perm="'pur:supplier_eval:add'" size="small" type="primary" @click="evalDialogVisible = true">
                新增考评
              </el-button>
            </div>
            <el-table :data="evals" border size="small">
              <el-table-column prop="billNo" label="考评单号" width="145" />
              <el-table-column prop="billDate" label="日期" width="105" />
              <el-table-column label="模式" width="85">
                <template #default="{ row }">{{ row.evalMode === 'periodic' ? '周期考评' : '按单即评' }}</template>
              </el-table-column>
              <el-table-column label="星级" width="120">
                <template #default="{ row }">
                  <el-rate :model-value="row.starRating" disabled size="small" />
                </template>
              </el-table-column>
              <el-table-column prop="totalScore" label="得分" width="75" align="right" />
              <el-table-column prop="docStatus" label="状态" width="85" />
              <el-table-column prop="comment" label="评语" show-overflow-tooltip />
              <el-table-column label="操作" width="110" align="center">
                <template #default="{ row }">
                  <el-button
                    v-if="row.docStatus !== 'approved'"
                    v-perm="'pur:supplier_eval:audit'"
                    link
                    type="success"
                    @click="handleAuditEval(row)"
                  >
                    审核
                  </el-button>
                  <el-button
                    v-if="row.docStatus !== 'approved'"
                    v-perm="'pur:supplier_eval:remove'"
                    link
                    type="danger"
                    @click="handleDeleteEval(row)"
                  >
                    删除
                  </el-button>
                </template>
              </el-table-column>
            </el-table>
          </div>

          <!-- 异常事件 -->
          <div>
            <div class="mb-2 flex items-center justify-between">
              <span class="text-sm font-medium">异常事件记录</span>
              <el-button v-perm="'pur:supplier_incident:add'" size="small" type="danger" plain @click="incidentDialogVisible = true">
                登记异常
              </el-button>
            </div>
            <el-table :data="incidents" border size="small">
              <el-table-column prop="incidentDate" label="日期" width="105" />
              <el-table-column prop="incidentType" label="类型" width="85" />
              <el-table-column prop="severity" label="级别" width="80" />
              <el-table-column prop="title" label="标题" min-width="160" show-overflow-tooltip />
              <el-table-column prop="deductScore" label="扣分" width="70" align="right" />
              <el-table-column prop="status" label="状态" width="85" />
              <el-table-column label="操作" width="110" align="center">
                <template #default="{ row }">
                  <el-button
                    v-if="row.status === 'open'"
                    v-perm="'pur:supplier_incident:edit'"
                    link
                    type="primary"
                    @click="resolveIncident(row)"
                  >
                    闭环
                  </el-button>
                  <el-button
                    v-perm="'pur:supplier_incident:remove'"
                    link
                    type="danger"
                    @click="handleDeleteIncident(row)"
                  >
                    删除
                  </el-button>
                </template>
              </el-table-column>
            </el-table>
          </div>
        </el-tab-pane>

        <!-- 3. 历史报价与成交 -->
        <el-tab-pane label="历史报价与成交" name="prices">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <el-select
              v-model="selectedItemId"
              placeholder="按物料筛选并查看走势图"
              clearable
              size="small"
              style="width: 280px"
            >
              <el-option v-for="it in distinctItems" :key="it.id" :label="it.label" :value="it.id" />
            </el-select>
            <div v-if="canViewPurPrice && priceResp.stats.recordCount > 0" class="flex gap-4 text-xs text-gray-600">
              <span>最低含税价：<b>{{ priceResp.stats.minPriceWithTax ?? '-' }}</b></span>
              <span>最高含税价：<b>{{ priceResp.stats.maxPriceWithTax ?? '-' }}</b></span>
              <span>近90天均价：<b>{{ priceResp.stats.avg90dWithTax ?? '-' }}</b></span>
            </div>
          </div>

          <!-- SVG 双曲线价格走势图 -->
          <div v-if="canViewPurPrice && chartPoints.dots.length > 0" class="mb-3 rounded border p-2">
            <div class="mb-1 flex items-center justify-between text-xs text-gray-500">
              <span>价格走势（蓝线：含税单价 / 绿虚线：未税单价）</span>
              <span>区间：{{ chartPoints.minV?.toFixed(2) }} ~ {{ chartPoints.maxV?.toFixed(2) }}</span>
            </div>
            <svg :viewBox="`0 0 ${chartPoints.width} ${chartPoints.height}`" class="w-full" style="height: 170px">
              <path :d="chartPoints.inclPath" fill="none" stroke="#2563eb" stroke-width="2" />
              <path :d="chartPoints.exclPath" fill="none" stroke="#16a34a" stroke-width="1.5" stroke-dasharray="4 3" />
              <g v-for="(d, idx) in chartPoints.dots" :key="idx">
                <circle :cx="d.x" :cy="d.yIncl" r="3.5" fill="#2563eb">
                  <title>{{ d.date }} {{ d.billNo }} 含税: {{ d.priceWithTax }} / 未税: {{ d.price }}</title>
                </circle>
              </g>
            </svg>
          </div>

          <el-table
            :data="selectedItemId ? priceResp.items.filter((i) => i.itemId === selectedItemId) : priceResp.items"
            border
            size="small"
            max-height="360"
          >
            <el-table-column prop="date" label="日期" width="100" />
            <el-table-column label="来源" width="85">
              <template #default="{ row }">{{ sourceTypeLabel(row.sourceType) }}</template>
            </el-table-column>
            <el-table-column prop="billNo" label="单号" width="140" />
            <el-table-column prop="itemCode" label="物料编码" width="110" />
            <el-table-column prop="itemName" label="物料名称" min-width="140" show-overflow-tooltip />
            <el-table-column prop="qty" label="数量" width="80" align="right" />
            <el-table-column v-if="canViewPurPrice" prop="price" label="未税单价" width="95" align="right" />
            <el-table-column v-if="canViewPurPrice" prop="priceWithTax" label="含税单价" width="95" align="right" />
            <el-table-column v-if="canViewPurPrice" label="涨跌幅%" width="85" align="right">
              <template #default="{ row }">
                <span v-if="row.changePct != null" :class="Number(row.changePct) > 0 ? 'text-red-600' : 'text-green-600'">
                  {{ Number(row.changePct) > 0 ? '+' : '' }}{{ row.changePct }}%
                </span>
                <span v-else>-</span>
              </template>
            </el-table-column>
            <el-table-column label="中标" width="60" align="center">
              <template #default="{ row }">
                <el-tag v-if="row.isWinner" size="small" type="success">是</el-tag>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <!-- 4. 有效价目表 -->
        <el-tab-pane label="有效价目表" name="priceLists">
          <el-table :data="priceLists" border size="small">
            <el-table-column prop="billNo" label="价目表单号" width="150" />
            <el-table-column prop="currencyCode" label="币种" width="80" />
            <el-table-column prop="effectiveFrom" label="生效日期" width="115" />
            <el-table-column prop="effectiveTo" label="失效日期" width="115" />
            <el-table-column prop="docStatus" label="状态" width="90" />
            <el-table-column prop="remark" label="备注" show-overflow-tooltip />
          </el-table>
        </el-tab-pane>

        <!-- 5. 交易单据 -->
        <el-tab-pane label="交易单据" name="orders">
          <div v-if="summary" class="mb-3 grid grid-cols-4 gap-3">
            <el-card shadow="never" body-class="p-3">
              <div class="text-xs text-gray-500">累计采购订单 / 进行中</div>
              <div class="mt-1 text-lg font-semibold">{{ summary.orderCount }} / {{ summary.openOrderCount }}</div>
            </el-card>
            <el-card shadow="never" body-class="p-3">
              <div class="text-xs text-gray-500">累计下单含税额</div>
              <div class="mt-1 text-lg font-semibold">{{ canViewPurPrice ? (summary.totalOrderAmount ?? '0.00') : '***' }}</div>
            </el-card>
            <el-card shadow="never" body-class="p-3">
              <div class="text-xs text-gray-500">累计入库单 / 金额</div>
              <div class="mt-1 text-lg font-semibold">
                {{ summary.receiptCount }} / {{ canViewPurPrice ? (summary.totalReceiptAmount ?? '0.00') : '***' }}
              </div>
            </el-card>
            <el-card shadow="never" body-class="p-3">
              <div class="text-xs text-gray-500">累计退料单 / 金额</div>
              <div class="mt-1 text-lg font-semibold">
                {{ summary.returnCount }} / {{ canViewPurPrice ? (summary.totalReturnAmount ?? '0.00') : '***' }}
              </div>
            </el-card>
          </div>
          <el-table :data="orders" border size="small">
            <el-table-column prop="billNo" label="采购订单号" width="150" />
            <el-table-column prop="billDate" label="单据日期" width="110" />
            <el-table-column prop="docStatus" label="审批状态" width="90" />
            <el-table-column prop="execStatus" label="执行状态" width="90" />
            <el-table-column v-if="canViewPurPrice" prop="totalAmountWithTax" label="含税总额" width="120" align="right" />
            <el-table-column prop="remark" label="备注" show-overflow-tooltip />
          </el-table>
        </el-tab-pane>

        <!-- 6. 附件证照 -->
        <el-tab-pane label="附件证照" name="attachments">
          <el-alert
            title="营业执照、资质证书与年度框架合同可通过附件中心关联到当前供应商档案（bizType = mdm_supplier）。"
            type="info"
            :closable="false"
            show-icon
          />
        </el-tab-pane>
      </el-tabs>
    </div>

    <!-- 新增考评弹窗 -->
    <el-dialog v-model="evalDialogVisible" title="新增供应商考评" width="520px" append-to-body>
      <el-form label-width="100px" size="small">
        <el-form-item label="考评模式">
          <el-radio-group v-model="evalForm.evalMode">
            <el-radio value="order">按单即评</el-radio>
            <el-radio value="periodic">周期考评</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="evalForm.evalMode === 'periodic'" label="考评周期">
          <el-input v-model="evalForm.evalPeriod" placeholder="如 2026-Q4" />
        </el-form-item>
        <el-form-item label="综合星级">
          <el-rate v-model="evalForm.starRating" />
        </el-form-item>
        <template v-if="evalForm.evalMode === 'periodic'">
          <el-form-item label="响应速度分"><el-input-number v-model="evalForm.responseScore" :min="0" :max="100" /></el-form-item>
          <el-form-item label="配合度分"><el-input-number v-model="evalForm.cooperationScore" :min="0" :max="100" /></el-form-item>
          <el-form-item label="售后服务分"><el-input-number v-model="evalForm.serviceScore" :min="0" :max="100" /></el-form-item>
          <el-form-item label="账期支持分"><el-input-number v-model="evalForm.paymentTermScore" :min="0" :max="100" /></el-form-item>
        </template>
        <el-form-item label="标签">
          <el-input v-model="evalForm.tags" placeholder="如：交期稳定,包装规范" />
        </el-form-item>
        <el-form-item label="评语">
          <el-input v-model="evalForm.comment" type="textarea" :rows="3" />
        </el-form-item>
        <el-form-item v-if="evalForm.evalMode === 'order'" label="立即生效">
          <el-switch v-model="evalForm.autoAudit" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button size="small" @click="evalDialogVisible = false">取消</el-button>
        <el-button size="small" type="primary" @click="submitEval">提交</el-button>
      </template>
    </el-dialog>

    <!-- 登记异常弹窗 -->
    <el-dialog v-model="incidentDialogVisible" title="登记供应商异常事件" width="520px" append-to-body>
      <el-form label-width="90px" size="small">
        <el-form-item label="事件类型">
          <el-select v-model="incidentForm.incidentType" style="width: 100%">
            <el-option label="重大质量事故" value="quality" />
            <el-option label="严重交期违约" value="delay" />
            <el-option label="违约失信" value="breach" />
            <el-option label="其他" value="other" />
          </el-select>
        </el-form-item>
        <el-form-item label="严重程度">
          <el-select v-model="incidentForm.severity" style="width: 100%">
            <el-option label="低" value="low" />
            <el-option label="中" value="medium" />
            <el-option label="高" value="high" />
            <el-option label="严重" value="critical" />
          </el-select>
        </el-form-item>
        <el-form-item label="事件标题" required>
          <el-input v-model="incidentForm.title" />
        </el-form-item>
        <el-form-item label="直接扣分">
          <el-input-number v-model="incidentForm.deductScore" :min="0" :max="100" />
        </el-form-item>
        <el-form-item label="关联单号">
          <el-input v-model="incidentForm.sourceBillNo" placeholder="可选，如 GRN/PO 单号" />
        </el-form-item>
        <el-form-item label="详细说明">
          <el-input v-model="incidentForm.description" type="textarea" :rows="3" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button size="small" @click="incidentDialogVisible = false">取消</el-button>
        <el-button size="small" type="danger" @click="submitIncident">确认登记</el-button>
      </template>
    </el-dialog>
  </el-drawer>
</template>
