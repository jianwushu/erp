<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Download, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  PRICE_LIST_EFF_STATUS_OPTIONS,
  PRICE_SCOPE_OPTIONS,
  PRICE_TYPE_OPTIONS,
  closePriceList,
  deletePriceList,
  formatDate,
  listPriceLists,
  listPurOrgOptions,
  metaOf,
  submitPriceList,
  todayStr,
  type PurPriceList,
  type PurSupplierOption,
} from '../../api'
import {
  DocTraceDrawer,
  ListPageLayout,
  useColumnConfig,
  useRowActionColWidth,
  type ColumnDef,
  buildUnifiedStatusOptions,
  unifiedStatusMeta,
} from '@/erp-kit'
import { exportProvider } from '@/modules/platform/api'

const route = useRoute()
const router = useRouter()

const loading = ref(false)
const closing = ref(false)
const exporting = ref(false)
const rows = ref<PurPriceList[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

const PRICE_LIST_STATUS_OPTIONS = buildUnifiedStatusOptions(
  { approved: '已生效', closed: '已截止' },
  ['draft', 'pending', 'rejected', 'approved', 'closed', 'voided'],
)

const query = reactive({
  scope: '',
  priceType: '',
  supplierId: '',
  billNo: '',
  status: '',
  onlyEffective: false,
})

const suppliers = ref<PurSupplierOption[]>([])

// 手动截止弹窗
const closeVisible = ref(false)
const closeTarget = ref<PurPriceList | null>(null)
const closeForm = reactive({
  mode: 'immediate' as 'immediate' | 'date',
  effectiveTo: todayStr(),
  reason: '',
})

// 追溯
const traceVisible = ref(false)
const traceBillId = ref('')
const traceBillNo = ref('')

async function loadMaster() {
  const orgRes = await listPurOrgOptions().catch(() => ({ suppliers: [] }))
  suppliers.value = orgRes?.suppliers || []
}

async function load() {
  loading.value = true
  try {
    const res = await listPriceLists({
      scope: query.scope || undefined,
      priceType: query.priceType || undefined,
      supplierId: query.scope === 'general' ? undefined : query.supplierId || undefined,
      billNo: query.billNo || undefined,
      status: query.status || undefined,
      onlyEffective: query.onlyEffective || undefined,
      page: page.value,
      pageSize: pageSize.value,
    })
    rows.value = res.list || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

function resetQuery() {
  query.scope = ''
  query.priceType = ''
  query.supplierId = ''
  query.billNo = ''
  query.status = ''
  query.onlyEffective = false
  page.value = 1
  load()
}

function openCreate(defaultScope: 'supplier' | 'general' = 'supplier') {
  void router.push({
    path: '/pur/price-list/edit',
    query: defaultScope === 'general' ? { scope: 'general' } : undefined,
  })
}

function openDetail(row: PurPriceList, editAfterLoad = false) {
  void router.push({
    path: '/pur/price-list/edit',
    query: editAfterLoad ? { id: row.id } : { id: row.id, mode: 'view' },
  })
}

function openReplace(row: PurPriceList) {
  void router.push({
    path: '/pur/price-list/edit',
    query: { replaceFromId: row.id },
  })
}

function openTrace(row: PurPriceList) {
  traceBillId.value = row.id
  traceBillNo.value = row.billNo
  traceVisible.value = true
}

async function handleSubmit(row: PurPriceList) {
  await ElMessageBox.confirm(`确认提交价目表「${row.billNo}」进入审批流程吗？`, '提交审批', {
    type: 'info',
  })
  await submitPriceList(row.id)
  ElMessage.success('已提交审批')
  await load()
}

async function handleDelete(row: PurPriceList) {
  await ElMessageBox.confirm(`确认删除价目表「${row.billNo}」？删除后不可恢复。`, '删除确认', {
    type: 'warning',
  })
  await deletePriceList(row.id)
  ElMessage.success('已删除')
  await load()
}

function openCloseDialog(row: PurPriceList) {
  closeTarget.value = row
  closeForm.mode = 'immediate'
  closeForm.effectiveTo =
    row.effectiveTo && formatDate(row.effectiveTo) !== '-' ? formatDate(row.effectiveTo) : todayStr()
  closeForm.reason = ''
  closeVisible.value = true
}

async function confirmClose() {
  if (!closeTarget.value) return
  if (closeForm.mode === 'date' && !closeForm.effectiveTo) {
    ElMessage.warning('请选择截止日期')
    return
  }
  closing.value = true
  try {
    await closePriceList(closeTarget.value.id, {
      immediate: closeForm.mode === 'immediate',
      effectiveTo: closeForm.mode === 'date' ? `${closeForm.effectiveTo}T23:59:59Z` : null,
      reason: closeForm.reason.trim(),
    })
    ElMessage.success(closeForm.mode === 'immediate' ? '已立即截止停用' : '已更新截止日期')
    closeVisible.value = false
    await load()
  } finally {
    closing.value = false
  }
}

function goPriceChange(row: PurPriceList) {
  void router.push({ path: '/pur/price-change/edit', query: { priceListId: row.id } })
}

function canLaunchChangeOrReplace(row: PurPriceList): boolean {
  return row.docStatus === 'approved' && !row.closed
}

function sanitizeFilename(name: string): string {
  return name
    .replace(/[/\\:*?"<>|]/g, '_')
    .replace(/^[\s.]+|[\s.]+$/g, '')
}

async function handleExport(target?: PurPriceList) {
  exporting.value = true
  try {
    if (target?.id) {
      const baseName = sanitizeFilename(target.name?.trim() || target.billNo || '采购价目表')
      const res = await exportProvider('pur.price_list_item', { priceListId: target.id }, false, `${baseName}.xlsx`)
      if (res.async) {
        ElMessage.info('导出任务已提交，完成后可在「附件管理」下载')
      } else {
        ElMessage.success('导出成功')
      }
      return
    }
    const payload = {
      scope: query.scope || undefined,
      priceType: query.priceType || undefined,
      supplierId: query.scope === 'general' ? undefined : query.supplierId || undefined,
      billNo: query.billNo.trim() || undefined,
      status: query.status || undefined,
      onlyEffective: query.onlyEffective || undefined,
    }
    const res = await exportProvider('pur.price_list', payload, false, '采购价目表汇总.xlsx')
    if (res.async) {
      ElMessage.info('导出任务已提交，完成后可在「附件管理」下载')
    } else {
      ElMessage.success('导出成功')
    }
  } finally {
    exporting.value = false
  }
}

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', label: '价目表编号', locked: true },
  { key: 'nameScope', label: '名称 / 范围' },
  { key: 'supplier', label: '供应商' },
  { key: 'priceType', label: '价格类型' },
  { key: 'currencyTax', label: '币别 / 口径' },
  { key: 'effectiveRange', label: '有效期' },
  { key: 'docStatus', label: '审批状态' },
  { key: 'effectiveStatus', label: '时效状态' },
  { key: 'itemCount', label: '行数' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.price_list.list', listColumnDefs)

type RowActionKey = 'edit' | 'submit' | 'change' | 'replace' | 'close' | 'trace' | 'export' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurPriceList): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  const editable = row.docStatus === 'draft' || row.docStatus === 'rejected'
  if (editable && hasPerm('pur:price_list:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (editable && hasPerm('pur:price_list:submit')) {
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  if (canLaunchChangeOrReplace(row) && hasPerm('pur:price_change:add')) {
    candidates.push({ key: 'change', label: '发起调价', type: 'warning' })
  }
  if (row.docStatus === 'approved' && hasPerm('pur:price_list:add')) {
    candidates.push({ key: 'replace', label: '到期替换', type: 'success' })
  }
  if (canLaunchChangeOrReplace(row) && hasPerm('pur:price_list:close')) {
    candidates.push({ key: 'close', label: '截止', type: 'danger', danger: true })
  }
  if (hasPerm('pur:price_list:export')) {
    candidates.push({ key: 'export', label: '导出明细', type: 'primary' })
  }
  candidates.push({ key: 'trace', label: '单据追溯', type: 'info' })
  if (editable && hasPerm('pur:price_list:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'change', 'replace']
  const primaryIdx = candidates.findIndex((item) => primaryOrder.includes(item.key))
  const primary = primaryIdx >= 0 ? candidates.splice(primaryIdx, 1)[0] : null

  if (candidates.length === 1) {
    return { primary, inlineExtra: candidates[0], more: [] }
  }
  return { primary, inlineExtra: null, more: candidates }
}

const rowActionMap = computed(() => {
  const map = new Map<string, ReturnType<typeof getRowActionLayout>>()
  for (const r of rows.value) {
    map.set(r.id, getRowActionLayout(r))
  }
  return map
})

function rowActionsOf(row: PurPriceList) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurPriceList, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetail(row, true)
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'change':
      goPriceChange(row)
      break
    case 'replace':
      openReplace(row)
      break
    case 'close':
      openCloseDialog(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'export':
      void handleExport(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: PurPriceList, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

let mountedDone = false
onMounted(async () => {
  if (typeof route.query.id === 'string' && route.query.id) {
    void router.replace({ path: '/pur/price-list/edit', query: { id: route.query.id, mode: 'view' } })
    return
  }
  if (typeof route.query.billNo === 'string' && route.query.billNo) {
    query.billNo = route.query.billNo
  }
  await Promise.all([loadMaster(), load()])
  mountedDone = true
})

onActivated(() => {
  if (mountedDone) void load()
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="listColumnDefs"
    :total="total"
    @refresh="load"
    @page-change="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="load">
        <el-form-item label="价目范围">
          <el-select v-model="query.scope" clearable placeholder="全部" style="width: 135px" @change="load">
            <el-option
              v-for="opt in PRICE_SCOPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="价格类型">
          <el-select v-model="query.priceType" clearable placeholder="全部" style="width: 110px" @change="load">
            <el-option
              v-for="opt in PRICE_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="query.scope !== 'general'" label="供应商">
          <el-select
            v-model="query.supplierId"
            filterable
            clearable
            placeholder="全部供应商"
            style="width: 200px"
            @change="load"
          >
            <el-option
              v-for="s in suppliers"
              :key="s.id"
              :label="`${s.supplierCode} ${s.supplierName}`"
              :value="s.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="单号/名称">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="单号 / 价目表名称"
            style="width: 185px"
            @keyup.enter="load"
            @clear="load"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 115px" @change="load">
            <el-option
              v-for="opt in PRICE_LIST_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-checkbox v-model="query.onlyEffective" @change="load">仅看当前生效</el-checkbox>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="load">查询</el-button>
          <el-button :icon="Refresh" @click="resetQuery">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:price_list:add'" type="primary" :icon="Plus" @click="openCreate('supplier')">
        新增供应商价目表
      </el-button>
      <el-button v-perm="'pur:price_list:add'" type="success" plain :icon="Plus" @click="openCreate('general')">
        新增通用价目表
      </el-button>
      <el-button v-perm="'pur:price_list:export'" :icon="Download" :loading="exporting" @click="handleExport()">
        导出汇总
      </el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="价目表编号" width="180" fixed="left">
        <template #default="{ row }">
          <div class="flex items-center gap-1">
            <el-link type="primary" underline="never" @click="openDetail(row)">{{ row.billNo }}</el-link>
            <el-tag v-if="row.changed" size="small" type="warning" effect="plain">已调价</el-tag>
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('nameScope')" label="名称 / 范围" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">
          <div class="flex items-center gap-1.5">
            <el-tag :type="row.scope === 'general' ? 'success' : 'primary'" size="small" effect="plain">
              {{ metaOf(PRICE_SCOPE_OPTIONS, row.scope || 'supplier').label }}
            </el-tag>
            <el-tag v-if="row.isDefault" size="small" type="warning" effect="light">默认</el-tag>
            <span class="truncate font-medium">{{ row.name || (row.scope === 'general' ? '通用采购价目表' : row.supplierName) }}</span>
          </div>
          <div v-if="row.replacedFromBillNo" class="text-xs text-gray-400">
            替换自 {{ row.replacedFromBillNo }}
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplier')" label="供应商" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.scope === 'general'" class="text-emerald-700">全供应商通用</span>
          <span v-else>{{ row.supplierCode }} {{ row.supplierName }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('priceType')" label="价格类型" width="85" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(PRICE_TYPE_OPTIONS, row.priceType).tagType" size="small">
            {{ metaOf(PRICE_TYPE_OPTIONS, row.priceType).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('currencyTax')" label="币别 / 口径" width="105" align="center">
        <template #default="{ row }">
          <span>{{ row.currencyCode }}</span>
          <span class="mx-1 text-gray-300">/</span>
          <span>{{ row.taxIncluded ? '含税' : '未税' }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('effectiveRange')" label="有效期" min-width="195">
        <template #default="{ row }">
          <span class="tabular-nums">
            {{ formatDate(row.effectiveFrom) }} ~ {{ row.effectiveTo ? formatDate(row.effectiveTo) : '长期' }}
          </span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="状态" width="90" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('effectiveStatus')" label="时效状态" width="90" align="center">
        <template #default="{ row }">
          <el-tag
            v-if="row.docStatus === 'approved' && row.effectiveStatus"
            :type="metaOf(PRICE_LIST_EFF_STATUS_OPTIONS, row.effectiveStatus).tagType"
            size="small"
          >
            {{ metaOf(PRICE_LIST_EFF_STATUS_OPTIONS, row.effectiveStatus).label }}
          </el-tag>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('itemCount')" prop="itemCount" label="行数" width="65" align="center" />
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row)">详情</el-button>
            <el-button
              v-if="rowActionsOf(row).primary"
              link
              :type="rowActionsOf(row).primary!.type"
              @click="triggerRowAction(row, rowActionsOf(row).primary!.key)"
            >
              {{ rowActionsOf(row).primary!.label }}
            </el-button>
            <el-button
              v-if="rowActionsOf(row).inlineExtra"
              link
              :type="rowActionsOf(row).inlineExtra!.type"
              @click="triggerRowAction(row, rowActionsOf(row).inlineExtra!.key)"
            >
              {{ rowActionsOf(row).inlineExtra!.label }}
            </el-button>
            <el-dropdown
              v-if="rowActionsOf(row).more.length"
              trigger="click"
              @command="handleMoreCommand(row, $event)"
            >
              <el-button link type="primary">
                更多<el-icon class="el-icon--right"><ArrowDown /></el-icon>
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item
                    v-for="act in rowActionsOf(row).more"
                    :key="act.key"
                    :command="act.key"
                    :divided="act.divided"
                    :style="act.danger ? { color: 'var(--el-color-danger)' } : undefined"
                  >
                    {{ act.label }}
                  </el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <!-- 手动截止弹窗 -->
      <el-dialog v-model="closeVisible" title="手动截止采购价目表" width="480px" destroy-on-close>
        <el-form :model="closeForm" label-width="95px">
          <el-form-item label="目标价目表">
            <el-input :model-value="`${closeTarget?.billNo || ''} ${closeTarget?.name || ''}`" disabled />
          </el-form-item>
          <el-form-item label="截止方式" required>
            <el-radio-group v-model="closeForm.mode">
              <el-radio value="immediate">立即停用（closed=true）</el-radio>
              <el-radio value="date">设置失效日期（effectiveTo）</el-radio>
            </el-radio-group>
          </el-form-item>
          <el-form-item v-if="closeForm.mode === 'date'" label="失效日期" required>
            <el-date-picker
              v-model="closeForm.effectiveTo"
              type="date"
              value-format="YYYY-MM-DD"
              style="width: 100%"
            />
          </el-form-item>
          <el-form-item label="截止说明">
            <el-input
              v-model="closeForm.reason"
              type="textarea"
              :rows="2"
              placeholder="如：新期价目表 PPL-xxx 已启用 / 供应商调价替换"
            />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="closeVisible = false">取消</el-button>
          <el-button type="danger" :loading="closing" @click="confirmClose">确认截止</el-button>
        </template>
      </el-dialog>

      <DocTraceDrawer
        v-model="traceVisible"
        bill-type="pur_price_list"
        :bill-id="traceBillId"
        :bill-no="traceBillNo"
      />
    </template>
  </ListPageLayout>
</template>
