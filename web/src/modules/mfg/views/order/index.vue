<template>
  <div class="p-4 space-y-4">
    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
        <div class="flex flex-wrap items-center gap-2">
          <el-input v-model="query.billNo" placeholder="工单编号" clearable style="width: 170px" @keyup.enter="load" />
          <el-select v-model="query.mfgStatus" placeholder="生产状态" clearable style="width: 130px" @change="load">
            <el-option label="计划中" value="planned" />
            <el-option label="已下达" value="released" />
            <el-option label="已开工" value="started" />
            <el-option label="已完工" value="finished" />
            <el-option label="已结案" value="closed" />
          </el-select>
          <el-input v-model="query.planTrackNo" placeholder="MTO 跟踪号" clearable style="width: 160px" @keyup.enter="load" />
          <el-button type="primary" @click="load">查询</el-button>
        </div>
        <el-button v-perm="'mfg:order:add'" type="primary" @click="openCreate">新建生产订单</el-button>
      </div>

      <el-table :data="list" v-loading="loading" border stripe>
        <el-table-column prop="billNo" label="生产单号" width="160" />
        <el-table-column label="产成品" min-width="180">
          <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column prop="bomVersion" label="BOM版本" width="90" />
        <el-table-column prop="planQty" label="计划量" width="95" align="right" />
        <el-table-column prop="completedQty" label="已完工" width="90" align="right" />
        <el-table-column label="齐套率" width="140">
          <template #default="{ row }">
            <el-progress :percentage="Number(row.kittingRate || 0)" :status="Number(row.kittingRate) >= 100 ? 'success' : 'warning'" />
          </template>
        </el-table-column>
        <el-table-column prop="shortageCount" label="缺料项" width="80" align="center">
          <template #default="{ row }">
            <el-tag :type="row.shortageCount > 0 ? 'danger' : 'success'" size="small">{{ row.shortageCount }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="docStatus" label="审批状态" width="95">
          <template #default="{ row }">
            <el-tag :type="row.docStatus === 'approved' ? 'success' : 'info'" size="small">{{ row.docStatus }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="mfgStatus" label="生产状态" width="95">
          <template #default="{ row }">
            <el-tag :type="mfgStatusTag(row.mfgStatus)" size="small">{{ mfgStatusLabel(row.mfgStatus) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="planTrackNo" label="MTO跟踪号" width="140" />
        <el-table-column label="操作" width="340" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openDetail(row.id)">详情</el-button>
            <el-button v-if="row.docStatus === 'draft'" v-perm="'mfg:order:audit'" link type="success" size="small" @click="handleAudit(row.id)">
              审核
            </el-button>
            <el-button
              v-if="row.docStatus === 'approved' && row.mfgStatus === 'planned'"
              v-perm="'mfg:order:release'"
              link
              type="warning"
              size="small"
              @click="handleRelease(row.id)"
            >
              下达预扣
            </el-button>
            <el-button
              v-if="row.mfgStatus === 'released' && row.shortageCount > 0"
              v-perm="'mfg:order:reserve'"
              link
              type="primary"
              size="small"
              @click="handleReReserve(row.id)"
            >
              再预扣
            </el-button>
            <el-button
              v-if="row.mfgStatus === 'released' && row.shortageCount > 0"
              v-perm="'mfg:order:substitute'"
              link
              type="warning"
              size="small"
              @click="openSubstitutes(row.id)"
            >
              替代料
            </el-button>
            <el-button
              v-if="row.shortageCount > 0 && !row.closed && row.mfgStatus !== 'finished'"
              link
              type="primary"
              size="small"
              @click="openShortage(row.id)"
            >
              补料
            </el-button>
            <el-button
              v-if="row.docStatus === 'approved' && !row.closed && row.mfgStatus !== 'planned'"
              v-perm="'mfg:pick:add'"
              link
              type="primary"
              size="small"
              @click="handlePushPick(row.id)"
            >
              下推领料
            </el-button>
            <el-button
              v-if="row.docStatus === 'approved' && !row.closed"
              v-perm="'mfg:order:close'"
              link
              type="danger"
              size="small"
              @click="handleClose(row.id)"
            >
              结案
            </el-button>
            <el-button
              v-if="(row.docStatus === 'draft' || row.docStatus === 'rejected') && !row.closed"
              v-perm="'mfg:order:remove'"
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

    <!-- 新建生产订单 + 实时任务成本与齐套预览 -->
    <el-dialog v-model="createVisible" title="新建生产订单（实时齐套与成本预览）" width="760px">
      <el-row :gutter="16">
        <el-col :span="13">
          <el-form :model="form" label-width="100px">
            <el-form-item label="产成品" required>
              <el-select v-model="form.itemId" filterable style="width: 100%" placeholder="选择成品" @change="triggerPreview">
                <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} - ${it.itemName}`" :value="it.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="计划产量" required>
              <el-input-number v-model="form.planQty" :min="1" style="width: 100%" @change="triggerPreview" />
            </el-form-item>
            <el-form-item label="计划开工日">
              <el-date-picker v-model="form.planStartDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
            <el-form-item label="计划完工日">
              <el-date-picker v-model="form.planEndDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" @change="triggerPreview" />
            </el-form-item>
            <el-form-item label="MTO跟踪号">
              <el-input v-model="form.planTrackNo" placeholder="可选，如 TRK-SO202612120001" />
            </el-form-item>
            <el-form-item label="备注">
              <el-input v-model="form.remark" type="textarea" :rows="2" />
            </el-form-item>
          </el-form>
        </el-col>
        <el-col :span="11">
          <el-card shadow="never" class="bg-gray-50" v-loading="previewLoading">
            <div class="font-semibold text-sm mb-2">生产任务实时预览</div>
            <div v-if="preview" class="space-y-2 text-xs">
              <div>BOM 版本：<b>{{ preview.bomCode || '无' }} {{ preview.bomVersion }}</b></div>
              <div>齐套率：<b class="text-blue-600">{{ preview.kittingRate }}%</b>（最大可开工 <b>{{ preview.maxBuildableQty }}</b> 套）</div>
              <div>原料成本（未税 / 含税）：<b>¥{{ preview.materialCostExclTax ?? '—' }}</b> / <b>¥{{ preview.materialCostInclTax ?? '—' }}</b></div>
              <div>人工 + 制费：¥{{ preview.estLaborCost ?? '—' }} + ¥{{ preview.estOverheadCost ?? '—' }}</div>
              <div>预计单位成本：<b class="text-orange-600">¥{{ preview.estUnitCost ?? '—' }}</b></div>
              <div>预计可交货日：<b>{{ preview.estDeliveryDate }}</b>（采购{{ preview.maxPurLeadDays }}天 + 生产{{ preview.prodLeadDays }}天）</div>
              <el-alert v-for="(al, i) in preview.alerts" :key="i" :type="al.level === 'error' ? 'error' : 'warning'" :title="al.message" :closable="false" />
            </div>
            <div v-else class="text-gray-400 text-xs">选择产成品与计划产量后自动测算 BOM 齐套与成本</div>
          </el-card>
        </el-col>
      </el-row>
      <template #footer>
        <el-button @click="createVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="handleCreate">创建草稿</el-button>
      </template>
    </el-dialog>

    <!-- 详情抽屉：BOM 用料预扣进度 + 缺料记录 -->
    <el-drawer v-model="detailVisible" title="生产订单详情与用料预扣进度" size="78%">
      <div v-if="detail" class="space-y-4">
        <el-descriptions :column="4" border size="small">
          <el-descriptions-item label="工单号">{{ detail.billNo }}</el-descriptions-item>
          <el-descriptions-item label="成品">{{ detail.itemCode }} {{ detail.itemName }}</el-descriptions-item>
          <el-descriptions-item label="BOM 版本">{{ detail.bomVersion || '—' }}</el-descriptions-item>
          <el-descriptions-item label="齐套率">{{ detail.kittingRate }}%</el-descriptions-item>
          <el-descriptions-item label="预计材料成本">¥{{ detail.estMaterialCost ?? '—' }}</el-descriptions-item>
          <el-descriptions-item label="预计总成本">¥{{ detail.estTotalCost ?? '—' }}</el-descriptions-item>
          <el-descriptions-item label="预计单位成本">¥{{ detail.estUnitCost ?? '—' }}</el-descriptions-item>
          <el-descriptions-item label="MTO 跟踪号">{{ detail.planTrackNo || 'MTS公共' }}</el-descriptions-item>
        </el-descriptions>

        <div class="font-semibold text-sm">工单用料明细（BOM 预扣、缺口与补料方式）</div>
        <el-table :data="detail.boms" border stripe size="small">
          <el-table-column prop="lineNo" label="#" width="50" />
          <el-table-column label="子件物料" min-width="190">
            <template #default="{ row }">
              {{ row.itemCode }} {{ row.itemName }}
              <el-tag v-if="row.isSubstituted" size="small" type="warning" class="ml-1">已替代</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="补货方式" width="90" align="center">
            <template #default="{ row }">
              <el-tag size="small" :type="row.supplyType === 'make' ? 'warning' : row.supplyType === 'outsource' ? 'info' : 'success'">
                {{ supplyTypeLabel(row.supplyType) }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="requiredQty" label="应领量" width="85" align="right" />
          <el-table-column label="实际可用 / 现存" width="135" align="right">
            <template #default="{ row }">
              <span :class="Number(row.availableQty || 0) >= Number(row.requiredQty || 0) ? 'text-green-600 font-semibold' : 'text-orange-600 font-semibold'">
                {{ row.availableQty ?? 0 }}
              </span>
              <span class="text-gray-400"> / {{ row.onHandQty ?? 0 }}</span>
            </template>
          </el-table-column>
          <el-table-column label="在途预计入" width="100" align="right">
            <template #default="{ row }">
              <span :class="Number(row.inTransitQty || 0) > 0 ? 'text-blue-600 font-semibold' : 'text-gray-400'">
                {{ row.inTransitQty ?? 0 }}
              </span>
            </template>
          </el-table-column>
          <el-table-column prop="reservedQty" label="已预扣" width="85" align="right">
            <template #default="{ row }"><span class="text-green-600 font-semibold">{{ row.reservedQty }}</span></template>
          </el-table-column>
          <el-table-column prop="shortageQty" label="缺口量" width="85" align="right">
            <template #default="{ row }">
              <span :class="Number(row.shortageQty) > 0 ? 'text-red-600 font-semibold' : ''">{{ row.shortageQty }}</span>
            </template>
          </el-table-column>
          <el-table-column prop="issuedQty" label="已领料" width="85" align="right" />
          <el-table-column label="关联单据" min-width="220">
            <template #default="{ row }">
              <template v-if="row.relatedDocs && row.relatedDocs.length">
                <el-tag
                  v-for="doc in row.relatedDocs"
                  :key="doc.docType + doc.docId"
                  size="small"
                  class="mr-1"
                  :type="doc.active ? docTagType(doc) : 'info'"
                >
                  {{ docTypeLabel(doc.docType) }} {{ doc.billNo }}
                  <span v-if="!doc.active">（{{ docStatusLabel(doc.docStatus) }}）</span>
                </el-tag>
              </template>
              <span v-else class="text-xs text-gray-400">未发起补料</span>
            </template>
          </el-table-column>
        </el-table>
        <div class="text-xs text-gray-500">
          实际可用 = 仓库当前自由可用现货（不含在途）；在途预计入 = 采购/在制预计入库，审单前可据此判断是否需要补采或排产。缺口量 = 应领量 − 已预扣，只有「再预扣」扣到库存或领料后才会减少；关联采购申请/下级生产订单只是安排补料（采购申请为草稿，到货才算补齐）；关联单据被删除或作废后可在「补料」中再次发起。
        </div>
      </div>
    </el-drawer>

    <!-- 缺料补料处理：外购走采购申请、自制走下级生产订单 -->
    <el-dialog v-model="shortageVisible" title="缺料补料处理（按用料行）" width="980px">
      <div class="text-xs text-gray-500 mb-2">
        缺口量只有「再预扣」扣到库存或领料后才会减少；这里只是安排补料：外购/委外生成采购申请草稿（尚未到货，不算补齐），自制生成下级生产订单草稿。关联单据被删除或作废后，可在此再次发起。
      </div>
      <el-table :data="shortageLines" border stripe size="small" empty-text="该工单当前无缺料">
        <el-table-column prop="lineNo" label="#" width="50" />
        <el-table-column label="子件物料" min-width="190">
          <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column label="补货方式" width="90" align="center">
          <template #default="{ row }">
            <el-tag size="small" :type="row.supplyType === 'make' ? 'warning' : row.supplyType === 'outsource' ? 'info' : 'success'">
              {{ supplyTypeLabel(row.supplyType) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="shortageQty" label="缺口量" width="85" align="right" />
        <el-table-column label="关联单据" min-width="240">
          <template #default="{ row }">
            <template v-if="row.relatedDocs && row.relatedDocs.length">
              <el-tag
                v-for="doc in row.relatedDocs"
                :key="doc.docType + doc.docId"
                size="small"
                class="mr-1"
                :type="doc.active ? docTagType(doc) : 'info'"
              >
                {{ docTypeLabel(doc.docType) }} {{ doc.billNo }}
                <span v-if="!doc.active">（{{ docStatusLabel(doc.docStatus) }}）</span>
              </el-tag>
            </template>
            <span v-else class="text-xs text-gray-400">未发起补料</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="120" align="center">
          <template #default="{ row }">
            <el-button
              v-if="canLinePurchase(row)"
              v-perm="'mfg:shortage:trigger'"
              type="primary"
              size="small"
              :loading="pendingBomId === row.id"
              @click="handleLinePurchase(row)"
            >
              采购补料
            </el-button>
            <el-button
              v-else-if="canLineMake(row)"
              v-perm="'mfg:shortage:sub-mo'"
              type="warning"
              size="small"
              :loading="pendingBomId === row.id"
              @click="handleLineMake(row)"
            >
              下达生产
            </el-button>
            <span v-else class="text-xs text-gray-400">已安排</span>
          </template>
        </el-table-column>
      </el-table>
      <template #footer>
        <el-button @click="shortageVisible = false">关闭</el-button>
      </template>
    </el-dialog>

    <!-- 替代料一键替换弹窗 -->
    <el-dialog v-model="subVisible" title="缺料替代料方案（一键替换并预扣）" width="700px">
      <el-table :data="substitutes" border stripe size="small">
        <el-table-column label="缺料主件" min-width="140">
          <template #default="{ row }">{{ row.mainItemCode }} {{ row.mainItemName }} (缺 {{ row.shortageQty }})</template>
        </el-table-column>
        <el-table-column label="推荐替代料" min-width="150">
          <template #default="{ row }">{{ row.subItemCode }} {{ row.subItemName }}</template>
        </el-table-column>
        <el-table-column prop="conversionRate" label="换算比" width="75" align="right" />
        <el-table-column prop="subRequiredQty" label="需替代量" width="90" align="right" />
        <el-table-column prop="subAvailable" label="替代料可用" width="95" align="right" />
        <el-table-column label="操作" width="100" align="center">
          <template #default="{ row }">
            <el-button type="primary" size="small" @click="handleApplySub(row)">一键替换</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  applyMfgSubstitute,
  auditMfgOrder,
  closeMfgOrder,
  createMfgOrder,
  deleteMfgOrder,
  getMfgOrder,
  listMfgOrders,
  listMfgSubstitutes,
  previewMfgOrder,
  releaseMfgOrder,
  reReserveMfgOrder,
  createSubOrderFromShortage,
  pushPickFromOrder,
  triggerShortagePr,
  type MfgOrderBomView,
  type MfgOrderDetailResp,
  type MfgOrderView,
  type MfgPreviewResp,
  type SubstituteCandidate,
} from '../../api'
import { searchItems } from '@/modules/plan/api'

const loading = ref(false)
const saving = ref(false)
const list = ref<MfgOrderView[]>([])
const total = ref(0)
const items = ref<any[]>([])
const query = reactive({ billNo: '', mfgStatus: '', planTrackNo: '', page: 1, pageSize: 20 })

const createVisible = ref(false)
const previewLoading = ref(false)
const preview = ref<MfgPreviewResp | null>(null)
const form = reactive({
  itemId: '',
  planQty: 10,
  planStartDate: new Date().toISOString().slice(0, 10),
  planEndDate: new Date(Date.now() + 7 * 86400000).toISOString().slice(0, 10),
  planTrackNo: '',
  remark: '',
})

const detailVisible = ref(false)
const detail = ref<MfgOrderDetailResp | null>(null)
const pendingBomId = ref('')

const shortageVisible = ref(false)
const shortageLines = computed(() => (detail.value?.boms || []).filter((b) => Number(b.shortageQty) > 0))

const shortageActionable = computed(() => {
  const d = detail.value
  return !!d && !d.closed && (d.mfgStatus === 'released' || d.mfgStatus === 'started')
})

const pendingOf = (row: MfgOrderBomView) => Number(row.pendingQty || 0)

const canLinePurchase = (row: MfgOrderBomView) =>
  shortageActionable.value && row.supplyType !== 'make' && pendingOf(row) > 0

const canLineMake = (row: MfgOrderBomView) =>
  shortageActionable.value && row.supplyType === 'make' && pendingOf(row) > 0

const supplyTypeLabel = (t: string) => ({ make: '自制', buy: '外购', outsource: '委外' }[t] || '外购')

const docTypeLabel = (t: string) => (t === 'mfg_order' ? '生产订单' : '采购申请')
const docStatusLabel = (s: string) =>
  ({ draft: '草稿', pending: '审批中', approved: '已审核', rejected: '已驳回', voided: '已作废', deleted: '已删除' }[s] || s)
const docTagType = (doc: { docType: string; docStatus: string }): any =>
  doc.docStatus === 'approved' ? (doc.docType === 'mfg_order' ? 'warning' : 'success') : 'info'

const openShortage = async (id: string) => {
  detail.value = await getMfgOrder(id)
  shortageVisible.value = true
}

const subVisible = ref(false)
const subOrderId = ref('')
const substitutes = ref<SubstituteCandidate[]>([])

const mfgStatusLabel = (s: string) =>
  ({ planned: '计划中', released: '已下达', started: '已开工', finished: '已完工', closed: '已结案' }[s] || s)

const mfgStatusTag = (s: string) =>
  ({ planned: 'info', released: 'primary', started: 'warning', finished: 'success', closed: 'info' }[s] || 'info') as any

const load = async () => {
  loading.value = true
  try {
    const res = await listMfgOrders(query)
    list.value = res.list || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

const openCreate = async () => {
  if (!items.value.length) {
    const res = await searchItems('')
    items.value = res.list || []
  }
  preview.value = null
  createVisible.value = true
}

const triggerPreview = async () => {
  if (!form.itemId || form.planQty <= 0) return
  previewLoading.value = true
  try {
    preview.value = await previewMfgOrder({
      itemId: form.itemId,
      planQty: String(form.planQty),
      planEndDate: form.planEndDate ? new Date(form.planEndDate).toISOString() : undefined,
    })
  } finally {
    previewLoading.value = false
  }
}

const handleCreate = async () => {
  if (!form.itemId) return ElMessage.warning('请选择产成品')
  saving.value = true
  try {
    await createMfgOrder({
      billDate: new Date().toISOString(),
      itemId: form.itemId,
      planQty: String(form.planQty),
      planStartDate: form.planStartDate ? new Date(form.planStartDate).toISOString() : undefined,
      planEndDate: form.planEndDate ? new Date(form.planEndDate).toISOString() : undefined,
      planTrackNo: form.planTrackNo,
      remark: form.remark,
    })
    ElMessage.success('生产订单已创建')
    createVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

const openDetail = async (id: string) => {
  detail.value = await getMfgOrder(id)
  detailVisible.value = true
}

const handleAudit = async (id: string) => {
  await auditMfgOrder(id)
  ElMessage.success('审核完成')
  await load()
}

const handleRelease = async (id: string) => {
  const res = await releaseMfgOrder(id)
  const shortageTip = res.shortageCount > 0 ? `，缺料 ${res.shortageCount} 项已记录，可在详情中人工触发补采` : ''
  ElMessage.success(`下达完成（齐套率 ${res.kittingRate}%）${shortageTip}`)
  await load()
}

const handleLinePurchase = async (row: MfgOrderBomView) => {
  if (!detail.value) return
  pendingBomId.value = row.id
  try {
    const res = await triggerShortagePr(detail.value.id, [row.id])
    ElMessage.success(res.generatedPrNo ? `已生成采购申请 ${res.generatedPrNo}` : '当前无新增缺口，已发送缺料提醒')
    detail.value = await getMfgOrder(detail.value.id)
    await load()
  } finally {
    pendingBomId.value = ''
  }
}

const handleLineMake = async (row: MfgOrderBomView) => {
  if (!detail.value) return
  pendingBomId.value = row.id
  try {
    const res = await createSubOrderFromShortage(detail.value.id, row.id)
    ElMessage.success(`已生成下级生产订单 ${res.billNo}`)
    detail.value = await getMfgOrder(detail.value.id)
    await load()
  } finally {
    pendingBomId.value = ''
  }
}

const handleReReserve = async (id: string) => {
  const res = await reReserveMfgOrder(id)
  ElMessage.success(`缺料再预扣完成，最新齐套率 ${res.kittingRate}%`)
  await load()
}

const handlePushPick = async (id: string) => {
  const res = await pushPickFromOrder(id)
  ElMessage.success(`已下推生产领料单 ${res.billNo}（草稿），请在「生产领料」中核对过账`)
  await load()
}

const openSubstitutes = async (id: string) => {
  subOrderId.value = id
  substitutes.value = (await listMfgSubstitutes(id)) || []
  if (!substitutes.value.length) {
    ElMessage.info('当前缺料行暂未配置可用替代料')
    return
  }
  subVisible.value = true
}

const handleApplySub = async (row: SubstituteCandidate) => {
  await applyMfgSubstitute(subOrderId.value, { orderBomId: row.orderBomId, subItemId: row.subItemId })
  ElMessage.success(`已替换为替代料 ${row.subItemCode} 并重新预扣`)
  subVisible.value = false
  await load()
}

const handleClose = async (id: string) => {
  await ElMessageBox.confirm('确认结案关闭该生产订单、释放剩余库存预扣并自动核算结案成本尾差？', '结案核算确认', { type: 'warning' })
  await closeMfgOrder(id, { reason: '手工结案核算' })
  ElMessage.success('已结案并生成工单成本差异记录')
  await load()
}

const handleDelete = async (row: MfgOrderView) => {
  await ElMessageBox.confirm(`确认删除生产订单草稿 ${row.billNo}？`, '删除确认', { type: 'warning' })
  await deleteMfgOrder(row.id)
  ElMessage.success('已删除')
  await load()
}

onMounted(load)
</script>
