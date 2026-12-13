<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { toRfc3339Date } from '@/erp-kit'
import {
  listItems,
  listSuppliers,
  unwrapList,
  type MdmItem,
  type MdmSupplier,
} from '@/modules/mdm/api'
import {
  addDaysStr,
  closeRfq,
  createRfq,
  deleteRfq,
  formatDate,
  formatDateTime,
  formatQty,
  getRfq,
  gradeTagType,
  listRfqs,
  metaOf,
  RFQ_STATUS_OPTIONS,
  sendRfq,
  todayStr,
  toNumber,
  updateRfq,
  type PurRfq,
  type PurRfqItem,
} from '../../api'

const route = useRoute()
const router = useRouter()

const items = ref<MdmItem[]>([])
const suppliers = ref<MdmSupplier[]>([])

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const supplierMap = computed(() => {
  const m = new Map<string, MdmSupplier>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  PurRfq,
  { billNo: string; keyword: string; status: string }
>(listRfqs, {
  billNo: '',
  keyword: '',
  status: '',
})

const drawerVisible = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const readonlyMode = ref(false)

interface EditableRfqLine extends PurRfqItem {
  qty: string
}

const form = reactive({
  id: '',
  billNo: '',
  title: '',
  bizDate: todayStr(),
  deadlineDate: addDaysStr(7),
  supplierIds: [] as string[],
  remark: '',
  items: [] as EditableRfqLine[],
})

const selectedSupplierDetails = computed(() =>
  form.supplierIds
    .map((id) => supplierMap.value.get(id))
    .filter((s): s is MdmSupplier => Boolean(s)),
)

function emptyLine(): EditableRfqLine {
  return {
    itemId: '',
    itemCode: '',
    itemName: '',
    spec: '',
    unitName: '',
    qty: '1',
    requiredDate: addDaysStr(14),
    remark: '',
  }
}

function onItemChange(line: EditableRfqLine) {
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.itemCode = it.itemCode
  line.itemName = it.itemName
  line.spec = it.spec
  line.unitName = it.baseUnitName || ''
}

function addLine() {
  form.items.push(emptyLine())
}

function removeLine(idx: number) {
  form.items.splice(idx, 1)
}

function openCreate() {
  isEdit.value = false
  readonlyMode.value = false
  Object.assign(form, {
    id: '',
    billNo: '',
    title: '',
    bizDate: todayStr(),
    deadlineDate: addDaysStr(7),
    supplierIds: [],
    remark: '',
    items: [emptyLine()],
  })
  drawerVisible.value = true
}

async function openDetail(row: PurRfq, readonly: boolean) {
  isEdit.value = true
  readonlyMode.value = readonly
  const detail = await getRfq(row.id)
  const rawLines = detail.items || detail.lines || []
  const supIds =
    detail.supplierIds && detail.supplierIds.length
      ? detail.supplierIds
      : (detail.suppliers || []).map((s) => s.supplierId)
  Object.assign(form, {
    id: detail.id,
    billNo: detail.billNo,
    title: detail.title || '',
    bizDate:
      formatDate(detail.billDate || detail.bizDate) === '-'
        ? todayStr()
        : formatDate(detail.billDate || detail.bizDate),
    deadlineDate:
      detail.deadline || detail.deadlineDate
        ? formatDate(detail.deadline || detail.deadlineDate)
        : '',
    supplierIds: supIds,
    remark: detail.remark || '',
    items: rawLines.map((l) => {
      const it = itemMap.value.get(l.itemId)
      return {
        ...l,
        itemCode: l.itemCode || it?.itemCode || '',
        itemName: l.itemName || it?.itemName || '',
        spec: l.spec || it?.spec || '',
        unitName: l.unitName || it?.baseUnitName || '',
        qty: String(l.qty ?? '1'),
        requiredDate: l.requiredDate ? formatDate(l.requiredDate) : null,
        remark: l.remark || '',
      }
    }),
  })
  if (!form.items.length && !readonly) form.items.push(emptyLine())
  drawerVisible.value = true
}

async function handleSave() {
  if (!form.title.trim()) {
    ElMessage.warning('请输入询价标题')
    return
  }
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning('请至少录入一条有效的询价物料')
    return
  }
  if (!form.supplierIds.length) {
    ElMessage.warning('请至少选择一家候选供应商')
    return
  }

  saving.value = true
  try {
    const payload = {
      title: form.title.trim(),
      billDate: toRfc3339Date(form.bizDate) || toRfc3339Date(todayStr())!,
      deadline: toRfc3339Date(form.deadlineDate),
      supplierIds: form.supplierIds,
      suppliers: form.supplierIds.map((supplierId) => ({ supplierId })),
      remark: form.remark,
      items: validItems.map((l, idx) => ({
        lineNo: idx + 1,
        itemId: l.itemId,
        unitId: l.unitId || itemMap.value.get(l.itemId)?.baseUnitId || undefined,
        qty: String(l.qty),
        requiredDate: toRfc3339Date(l.requiredDate),
        remark: l.remark || '',
      })),
    }
    if (isEdit.value) {
      await updateRfq(form.id, payload)
      ElMessage.success('询价单已更新')
    } else {
      await createRfq(payload)
      ElMessage.success('询价单已创建')
    }
    drawerVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleSend(row: PurRfq) {
  const supCnt = row.supplierCount ?? row.suppliers?.length ?? 0
  const tip =
    supCnt > 0 && supCnt < 3
      ? `当前仅邀请了 ${supCnt} 家供应商（建议 ≥3 家），确认发出询价单「${row.billNo}」？`
      : `确认发出询价单「${row.billNo}」？发出后可开始录入供应商报价。`
  await ElMessageBox.confirm(tip, '发出询价确认', { type: 'warning' })
  await sendRfq(row.id)
  ElMessage.success('已发出询价')
  await load()
}

async function handleClose(row: PurRfq) {
  await ElMessageBox.confirm(`确认截止/关闭询价单「${row.billNo}」？截止后不再接收新报价。`, '截止确认', {
    type: 'warning',
  })
  await closeRfq(row.id)
  ElMessage.success('询价单已截止')
  await load()
}

async function handleDelete(row: PurRfq) {
  await ElMessageBox.confirm(`确认删除草稿询价单「${row.billNo}」？`, '删除确认', {
    type: 'warning',
  })
  await deleteRfq(row.id)
  ElMessage.success('已删除')
  await load()
}

function goQuote(row: PurRfq) {
  router.push({ path: '/pur/quote', query: { rfqId: row.id } })
}

function goCompare(row: PurRfq) {
  router.push({ path: '/pur/compare', query: { rfqId: row.id } })
}

async function loadOptions() {
  const [itemRes, supRes] = await Promise.all([
    listItems({ page: 1, pageSize: 200 }),
    listSuppliers({ page: 1, pageSize: 200 }),
  ])
  items.value = unwrapList(itemRes)
  suppliers.value = unwrapList(supRes)
}

onMounted(async () => {
  await loadOptions()
  await load()
  const qRfqId = typeof route.query.rfqId === 'string' ? route.query.rfqId : ''
  if (qRfqId) {
    const matched = list.value.find((r) => r.id === qRfqId)
    if (matched) {
      await openDetail(matched, (matched.rfqStatus || matched.status) !== 'draft')
    }
  }
})
</script>

<template>
  <div class="p-4 space-y-3">
    <el-card shadow="never">
      <el-form :inline="true" :model="query" class="flex flex-wrap items-center gap-y-2">
        <el-form-item label="询价单号">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="RFQ 单号"
            style="width: 160px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="关键词">
          <el-input
            v-model="query.keyword"
            clearable
            placeholder="标题/备注"
            style="width: 170px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部状态" style="width: 120px">
            <el-option
              v-for="opt in RFQ_STATUS_OPTIONS"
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
        <el-button v-perm="'pur:rfq:add'" type="primary" @click="openCreate">
          新建询价单
        </el-button>
        <el-text type="info" size="small">
          货比三家建议每张询价单邀请 ≥ 3 家候选供应商，收到报价后可直接进入「比价定标」矩阵
        </el-text>
      </div>

      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column prop="billNo" label="询价单号" min-width="155" fixed="left" />
        <el-table-column prop="title" label="询价标题" min-width="200" show-overflow-tooltip />
        <el-table-column label="询价日期" width="105" align="center">
          <template #default="{ row }">{{ formatDate(row.billDate || row.bizDate) }}</template>
        </el-table-column>
        <el-table-column label="报价截止日" width="105" align="center">
          <template #default="{ row }">{{ formatDate(row.deadline || row.deadlineDate) }}</template>
        </el-table-column>
        <el-table-column label="物料行" width="75" align="center">
          <template #default="{ row }">{{ row.itemCount ?? row.items?.length ?? '-' }}</template>
        </el-table-column>
        <el-table-column label="候选供应商" width="115" align="center">
          <template #default="{ row }">
            <span>{{ row.supplierCount ?? row.suppliers?.length ?? 0 }} 家</span>
            <el-tag
              v-if="(row.supplierCount ?? row.suppliers?.length ?? 0) < 3"
              type="warning"
              size="small"
              class="ml-1"
            >
              &lt;3
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="已收报价" width="120" align="center">
          <template #default="{ row }">
            <el-tag
              :type="(row.confirmedQuoteCount ?? row.quotedCount ?? 0) >= 3 ? 'success' : (row.quotedCount ?? 0) > 0 ? 'primary' : 'info'"
              size="small"
            >
              {{ row.quotedCount ?? 0 }} 份
            </el-tag>
            <span
              v-if="(row.quotedCount ?? 0) > (row.confirmedQuoteCount ?? row.quotedCount ?? 0)"
              class="ml-1 text-[11px] text-amber-600"
              :title="`其中 ${row.confirmedQuoteCount ?? 0} 份已确认生效，${(row.quotedCount ?? 0) - (row.confirmedQuoteCount ?? 0)} 份仍为草稿（需在供应商报价页点击确认生效后方可参与比价）`"
            >
              ({{ row.confirmedQuoteCount ?? 0 }}确认)
            </span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="95" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(RFQ_STATUS_OPTIONS, row.rfqStatus || row.status).tagType" size="small">
              {{ metaOf(RFQ_STATUS_OPTIONS, row.rfqStatus || row.status).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="发出时间" width="155">
          <template #default="{ row }">{{ formatDateTime(row.sentAt) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="330" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openDetail(row, true)">
              查看
            </el-button>
            <el-button
              v-if="(row.rfqStatus || row.status) === 'draft'"
              v-perm="'pur:rfq:edit'"
              link
              type="primary"
              size="small"
              @click="openDetail(row, false)"
            >
              编辑
            </el-button>
            <el-button
              v-if="(row.rfqStatus || row.status) === 'draft'"
              v-perm="'pur:rfq:send'"
              link
              type="success"
              size="small"
              @click="handleSend(row)"
            >
              发出询价
            </el-button>
            <el-button
              v-if="(row.rfqStatus || row.status) !== 'draft'"
              link
              type="primary"
              size="small"
              @click="goQuote(row)"
            >
              去录报价
            </el-button>
            <el-button
              v-if="(row.rfqStatus || row.status) !== 'draft'"
              link
              type="success"
              size="small"
              @click="goCompare(row)"
            >
              去货比三家
            </el-button>
            <el-button
              v-if="(row.rfqStatus || row.status) === 'sent' || (row.rfqStatus || row.status) === 'quoted'"
              v-perm="'pur:rfq:close'"
              link
              type="warning"
              size="small"
              @click="handleClose(row)"
            >
              截止
            </el-button>
            <el-button
              v-if="(row.rfqStatus || row.status) === 'draft'"
              v-perm="'pur:rfq:remove'"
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
          @change="load"
        />
      </div>
    </el-card>

    <el-drawer
      v-model="drawerVisible"
      :title="
        readonlyMode
          ? `询价单详情 - ${form.billNo}`
          : isEdit
            ? `编辑询价单 - ${form.billNo}`
            : '新建询价单'
      "
      size="78%"
      destroy-on-close
    >
      <el-form :model="form" label-width="100px" :disabled="readonlyMode">
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="询价标题" required>
              <el-input v-model="form.title" placeholder="例如：2026年Q4核心元器件比价询价" />
            </el-form-item>
          </el-col>
          <el-col :span="6">
            <el-form-item label="询价日期" required>
              <el-date-picker
                v-model="form.bizDate"
                type="date"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
          <el-col :span="6">
            <el-form-item label="报价截止日">
              <el-date-picker
                v-model="form.deadlineDate"
                type="date"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
        </el-row>

        <el-form-item label="候选供应商" required>
          <el-select
            v-model="form.supplierIds"
            multiple
            filterable
            placeholder="请选择候选供应商（建议 ≥ 3 家）"
            style="width: 100%"
          >
            <el-option
              v-for="s in suppliers"
              :key="s.id"
              :label="`${s.supplierCode} ${s.supplierName} (${s.grade || '-'}级 / 信用分 ${s.creditScore ?? '-'})`"
              :value="s.id"
            />
          </el-select>
          <el-alert
            v-if="form.supplierIds.length < 3"
            type="warning"
            :closable="false"
            show-icon
            :title="`已选 ${form.supplierIds.length} 家候选供应商 —— 为满足货比三家合规要求，建议至少选择 3 家候选供应商。`"
            class="mt-2"
          />
          <div v-if="selectedSupplierDetails.length" class="mt-2 flex flex-wrap gap-2">
            <el-tag
              v-for="s in selectedSupplierDetails"
              :key="s.id"
              :type="gradeTagType(s.grade)"
              effect="plain"
              size="small"
            >
              {{ s.supplierCode }} {{ s.supplierName }} · {{ s.grade || '-' }}级
            </el-tag>
          </div>
        </el-form-item>

        <el-form-item label="备注">
          <el-input v-model="form.remark" placeholder="交货要求、包装及验收说明" />
        </el-form-item>
      </el-form>

      <div class="mb-2 mt-2 flex items-center justify-between">
        <span class="font-medium text-sm">询价物料明细</span>
        <el-button v-if="!readonlyMode" type="primary" plain size="small" @click="addLine">
          + 新增物料行
        </el-button>
      </div>

      <el-table :data="form.items" border size="small">
        <el-table-column type="index" label="#" width="48" align="center" />
        <el-table-column label="物料" min-width="240">
          <template #default="{ row }">
            <el-select
              v-if="!readonlyMode"
              v-model="row.itemId"
              filterable
              placeholder="选择物料"
              style="width: 100%"
              @change="onItemChange(row)"
            >
              <el-option
                v-for="it in items"
                :key="it.id"
                :label="`${it.itemCode} ${it.itemName}${it.spec ? ' (' + it.spec + ')' : ''}`"
                :value="it.id"
              />
            </el-select>
            <span v-else>{{ row.itemCode }} {{ row.itemName }} {{ row.spec }}</span>
          </template>
        </el-table-column>
        <el-table-column label="规格" min-width="120" show-overflow-tooltip>
          <template #default="{ row }">
            {{ row.spec || itemMap.get(row.itemId)?.spec || '-' }}
          </template>
        </el-table-column>
        <el-table-column label="单位" width="70" align="center">
          <template #default="{ row }">
            {{ row.unitName || itemMap.get(row.itemId)?.baseUnitName || '-' }}
          </template>
        </el-table-column>
        <el-table-column label="询价数量" width="120" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonlyMode" v-model="row.qty" size="small" />
            <span v-else>{{ formatQty(row.qty) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="期望交期" width="145">
          <template #default="{ row }">
            <el-date-picker
              v-if="!readonlyMode"
              v-model="row.requiredDate"
              type="date"
              value-format="YYYY-MM-DD"
              size="small"
              style="width: 126px"
            />
            <span v-else>{{ formatDate(row.requiredDate) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="备注" min-width="130">
          <template #default="{ row }">
            <el-input v-if="!readonlyMode" v-model="row.remark" size="small" />
            <span v-else>{{ row.remark || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!readonlyMode" label="操作" width="65" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button
              link
              type="danger"
              size="small"
              :disabled="form.items.length <= 1"
              @click="removeLine($index)"
            >
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer>
        <div class="flex justify-end gap-2">
          <el-button @click="drawerVisible = false">取消</el-button>
          <el-button v-if="!readonlyMode" type="primary" :loading="saving" @click="handleSave">
            保存
          </el-button>
        </div>
      </template>
    </el-drawer>
  </div>
</template>
