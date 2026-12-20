<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  DocFormDrawer,
  DocTraceDrawer,
  ListPageLayout,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  type ColumnDef,
} from '@/erp-kit'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  createPriceChange,
  deletePriceChange,
  formatDate,
  formatPrice,
  formatQty,
  getPriceChange,
  getPriceList,
  listPriceChanges,
  listPriceLists,
  submitPriceChange,
  todayStr,
  updatePriceChange,
  type SalPriceChange,
  type SalPriceList,
} from '../../api'

const STATUS_OPTIONS = buildUnifiedStatusOptions({ done: '已生效' }, ['draft', 'pending', 'rejected', 'done'])
const route = useRoute()
const router = useRouter()
const { canViewSalPrice } = useFieldPerm()

const activePriceLists = ref<SalPriceList[]>([])
const mdmItems = ref<MdmItem[]>([])
const itemMap = computed(() => new Map(mdmItems.value.map((it) => [it.id, it])))

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalPriceChange>(listPriceChanges, { priceListBillNo: '', status: '' })

async function loadRefs() {
  const [plRes, itemRes] = await Promise.all([
    listPriceLists({ status: 'approved', page: 1, pageSize: 200 }),
    listItems({ page: 1, pageSize: 500 }),
  ])
  activePriceLists.value = (plRes.list || []).filter((p) => !p.closed)
  mdmItems.value = unwrapList<MdmItem>(itemRes)
}

interface ChangeLineForm {
  changeType: 'modify' | 'add' | 'cancel'
  priceListItemId?: string
  itemId: string
  itemCode?: string
  itemName?: string
  unitId: string
  unitName?: string
  minQty: string
  oldPrice: string
  newPrice: string
  oldPriceWithTax: string
  newPriceWithTax: string
  oldFloorPrice: string
  newFloorPrice: string
  oldFloorPriceWithTax: string
  newFloorPriceWithTax: string
  oldTaxRate: string
  newTaxRate: string
  newClosed: boolean
  remark: string
}

const drawerVisible = ref(false)
const drawerLoading = ref(false)
const drawerMode = ref<'create' | 'edit' | 'view'>('create')
const saving = ref(false)
const editingId = ref('')
const currentDetail = ref<SalPriceChange | null>(null)
const selectedPriceList = ref<SalPriceList | null>(null)

const form = reactive({
  priceListId: '',
  billDate: todayStr(),
  changeReason: '',
  remark: '',
  items: [] as ChangeLineForm[],
})

async function handleSelectPriceList(plId: string) {
  if (!plId) {
    selectedPriceList.value = null
    form.items = []
    return
  }
  const pl = await getPriceList(plId)
  selectedPriceList.value = pl
  form.items = (pl.items || [])
    .filter((it) => !it.closed)
    .map((it) => ({
      changeType: 'modify' as const,
      priceListItemId: it.id,
      itemId: it.itemId,
      itemCode: it.itemCode,
      itemName: it.itemName,
      unitId: it.unitId,
      unitName: it.unitName,
      minQty: String(it.minQty || '1'),
      oldPrice: String(it.price ?? '0'),
      newPrice: String(it.price ?? '0'),
      oldPriceWithTax: String(it.priceWithTax ?? '0'),
      newPriceWithTax: String(it.priceWithTax ?? '0'),
      oldFloorPrice: String(it.floorPrice ?? '0'),
      newFloorPrice: String(it.floorPrice ?? '0'),
      oldFloorPriceWithTax: String(it.floorPriceWithTax ?? '0'),
      newFloorPriceWithTax: String(it.floorPriceWithTax ?? '0'),
      oldTaxRate: String(it.taxRate ?? '13'),
      newTaxRate: String(it.taxRate ?? '13'),
      newClosed: false,
      remark: '',
    }))
}

async function openCreate(prefillPriceListId = '') {
  drawerMode.value = 'create'
  editingId.value = ''
  currentDetail.value = null
  selectedPriceList.value = null
  Object.assign(form, {
    priceListId: prefillPriceListId,
    billDate: todayStr(),
    changeReason: '',
    remark: '',
    items: [],
  })
  drawerVisible.value = true
  if (prefillPriceListId) {
    await handleSelectPriceList(prefillPriceListId)
  }
}

async function openDetail(row: SalPriceChange, mode: 'view' | 'edit' = 'view') {
  drawerMode.value = mode
  editingId.value = row.id
  drawerVisible.value = true
  drawerLoading.value = true
  try {
    const detail = await getPriceChange(row.id)
    currentDetail.value = detail
    Object.assign(form, {
      priceListId: detail.priceListId,
      billDate: formatDate(detail.billDate),
      changeReason: detail.changeReason || '',
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        changeType: (it.changeType as 'modify' | 'add' | 'cancel') || 'modify',
        priceListItemId: it.priceListItemId || undefined,
        itemId: it.itemId,
        itemCode: it.itemCode,
        itemName: it.itemName,
        unitId: it.unitId,
        unitName: it.unitName,
        minQty: String(it.minQty || '1'),
        oldPrice: String(it.oldPrice ?? '0'),
        newPrice: String(it.newPrice ?? '0'),
        oldPriceWithTax: String(it.oldPriceWithTax ?? '0'),
        newPriceWithTax: String(it.newPriceWithTax ?? '0'),
        oldFloorPrice: String(it.oldFloorPrice ?? '0'),
        newFloorPrice: String(it.newFloorPrice ?? '0'),
        oldFloorPriceWithTax: String(it.oldFloorPriceWithTax ?? '0'),
        newFloorPriceWithTax: String(it.newFloorPriceWithTax ?? '0'),
        oldTaxRate: String(it.oldTaxRate ?? '13'),
        newTaxRate: String(it.newTaxRate ?? '13'),
        newClosed: Boolean(it.newClosed),
        remark: it.remark || '',
      })),
    })
  } finally {
    drawerLoading.value = false
  }
}

function addNewItemLine() {
  form.items.push({
    changeType: 'add',
    itemId: '',
    unitId: '',
    minQty: '1',
    oldPrice: '0',
    newPrice: '0',
    oldPriceWithTax: '0',
    newPriceWithTax: '0',
    oldFloorPrice: '0',
    newFloorPrice: '0',
    oldFloorPriceWithTax: '0',
    newFloorPriceWithTax: '0',
    oldTaxRate: '13',
    newTaxRate: '13',
    newClosed: false,
    remark: '',
  })
}

function handleNewLineItemChange(line: ChangeLineForm) {
  const info = itemMap.value.get(line.itemId)
  if (info) {
    line.unitId = info.baseUnitId || ''
    line.unitName = info.baseUnitName || ''
  }
}

async function handleSave() {
  if (!form.priceListId) {
    ElMessage.warning('请选择目标销售价目表')
    return
  }
  if (!form.items.length) {
    ElMessage.warning('至少保留一条变更明细')
    return
  }
  saving.value = true
  try {
    const payload = {
      priceListId: form.priceListId,
      billDate: `${form.billDate}T00:00:00Z`,
      changeReason: form.changeReason,
      remark: form.remark,
      items: form.items.map((l) => ({
        changeType: l.newClosed && l.priceListItemId ? 'cancel' : l.changeType,
        priceListItemId: l.priceListItemId || null,
        itemId: l.itemId,
        unitId: l.unitId,
        minQty: l.minQty || '1',
        newPrice: l.newPrice || '0',
        newPriceWithTax: l.newPriceWithTax || '0',
        newFloorPrice: l.newFloorPrice || '0',
        newFloorPriceWithTax: l.newFloorPriceWithTax || '0',
        newTaxRate: l.newTaxRate || '13',
        newClosed: l.changeType === 'cancel' ? true : l.newClosed,
        remark: l.remark,
      })),
    }
    if (drawerMode.value === 'create') {
      await createPriceChange(payload)
      ElMessage.success('销售价目变更单已创建')
    } else {
      await updatePriceChange(editingId.value, payload)
      ElMessage.success('销售价目变更单已更新')
    }
    drawerVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleSubmit(row: SalPriceChange) {
  await ElMessageBox.confirm(`确认提交销售价目变更单「${row.billNo}」审批？审批通过后将自动反写目标价目表，且不可反审核。`, '提交审批确认')
  await submitPriceChange(row.id)
  ElMessage.success('已提交审批')
  refresh()
  if (drawerVisible.value && currentDetail.value?.id === row.id) {
    await openDetail(row, 'view')
  }
}

async function handleDelete(row: SalPriceChange) {
  await ElMessageBox.confirm(`确认删除草稿价目变更单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deletePriceChange(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentDetail.value?.id === row.id) drawerVisible.value = false
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalPriceChange) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', label: '变更单号', locked: true },
  { key: 'priceListBillNo', label: '目标价目表' },
  { key: 'changeSeq', label: '变更次序' },
  { key: 'target', label: '适用对象' },
  { key: 'changeReason', label: '变更原因' },
  { key: 'status', label: '状态' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('sal.price_change.list', listColumnDefs)

onMounted(async () => {
  await loadRefs()
  refresh()
  const plId = typeof route.query.priceListId === 'string' ? route.query.priceListId : ''
  if (plId) {
    await openCreate(plId)
  }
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
    @refresh="refresh"
    @page-change="refresh"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item label="单号">
          <el-input v-model="query.priceListBillNo" placeholder="变更单号 / 价目表号" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 120px">
            <el-option v-for="o in STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'sal:price_change:add'" type="primary" :icon="Plus" @click="openCreate()">新建销售价目变更</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="变更单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('priceListBillNo')" prop="priceListBillNo" label="目标价目表" width="160">
        <template #default="{ row }">
          <el-link type="primary" @click="router.push({ path: '/sal/price-list', query: { billNo: row.priceListBillNo } })">{{ row.priceListBillNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeSeq')" prop="changeSeq" label="次序" width="80" align="center">
        <template #default="{ row }">第 {{ row.changeSeq }} 次</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('target')" label="适用对象" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.customerName">客户：{{ row.customerName }}</span>
          <el-tag v-else size="small" type="primary">等级：{{ row.priceLevel }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeReason')" prop="changeReason" label="变更原因" min-width="180" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('status')" label="状态" width="100" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="220" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="openDetail(row, 'view')">详情</el-button>
          <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:price_change:edit'" link type="primary" @click="openDetail(row, 'edit')">编辑</el-button>
          <el-button v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'" v-perm="'sal:price_change:submit'" link type="primary" @click="handleSubmit(row)">提交审批</el-button>
          <el-button link type="primary" @click="openTrace(row)">追溯</el-button>
          <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:price_change:remove'" link type="danger" @click="handleDelete(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <DocFormDrawer
        v-model="drawerVisible"
        title="销售价目变更单"
        :mode="drawerMode"
        :loading="drawerLoading"
        bill-type="sal_price_change"
        :bill-id="currentDetail?.id || ''"
        :bill-no="currentDetail?.billNo || ''"
        :doc-status="currentDetail?.docStatus || ''"
        :audit-doc="currentDetail"
        size="90%"
      >
        <template #toolbar>
          <template v-if="drawerMode !== 'view'">
            <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
          </template>
          <template v-else-if="currentDetail">
            <el-button v-if="currentDetail.docStatus === 'draft'" v-perm="'sal:price_change:edit'" size="small" type="primary" plain @click="drawerMode = 'edit'">编辑</el-button>
            <el-button v-if="currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected'" v-perm="'sal:price_change:submit'" size="small" type="primary" @click="handleSubmit(currentDetail)">提交审批</el-button>
            <el-button v-if="currentDetail.docStatus === 'draft'" v-perm="'sal:price_change:remove'" size="small" type="danger" plain @click="handleDelete(currentDetail)">删除</el-button>
          </template>
        </template>

        <template #header>
          <el-form :model="form" label-width="96px" size="small" :disabled="drawerMode === 'view'">
            <div class="grid grid-cols-1 gap-x-4 md:grid-cols-3">
              <el-form-item label="目标价目表" required>
                <el-select v-model="form.priceListId" filterable :disabled="drawerMode !== 'create'" style="width: 100%" @change="handleSelectPriceList">
                  <el-option v-for="pl in activePriceLists" :key="pl.id" :label="`${pl.billNo} · ${pl.name || pl.customerName || pl.priceLevel}`" :value="pl.id" />
                </el-select>
              </el-form-item>
              <el-form-item label="变更日期" required>
                <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
              </el-form-item>
              <el-form-item label="变更原因">
                <el-input v-model="form.changeReason" placeholder="例如：季度调价/调整底价" />
              </el-form-item>
              <el-form-item label="备注" class="md:col-span-3">
                <el-input v-model="form.remark" />
              </el-form-item>
            </div>
          </el-form>
        </template>

        <template #lines-toolbar>
          <el-button v-if="drawerMode !== 'view'" size="small" type="primary" plain :icon="Plus" @click="addNewItemLine">新增物料行</el-button>
        </template>

        <el-table :data="form.items" border size="small">
          <el-table-column type="index" label="#" width="44" align="center" />
          <el-table-column label="类型" width="85" align="center">
            <template #default="{ row }">
              <el-tag size="small" :type="row.changeType === 'add' ? 'success' : row.newClosed ? 'danger' : 'warning'">
                {{ row.changeType === 'add' ? '新增' : row.newClosed ? '停用' : '调价' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="物料" min-width="180">
            <template #default="{ row }">
              <el-select v-if="drawerMode !== 'view' && row.changeType === 'add'" v-model="row.itemId" filterable size="small" style="width: 100%" @change="handleNewLineItemChange(row)">
                <el-option v-for="it in mdmItems" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
              </el-select>
              <span v-else>{{ row.itemCode }} {{ row.itemName }}</span>
            </template>
          </el-table-column>
          <el-table-column label="起订量" width="90" align="right">
            <template #default="{ row }">
              <el-input v-if="drawerMode !== 'view'" v-model="row.minQty" size="small" />
              <span v-else>{{ formatQty(row.minQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" label="原含税价" width="105" align="right">
            <template #default="{ row }">{{ row.changeType === 'add' ? '-' : formatPrice(row.oldPriceWithTax) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" label="新含税价" width="115" align="right">
            <template #default="{ row }">
              <el-input v-if="drawerMode !== 'view'" v-model="row.newPriceWithTax" size="small" />
              <span v-else class="font-medium">{{ formatPrice(row.newPriceWithTax) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" label="原底价(含税)" width="105" align="right">
            <template #default="{ row }">{{ row.changeType === 'add' ? '-' : formatPrice(row.oldFloorPriceWithTax) }}</template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" label="新底价(含税)" width="115" align="right">
            <template #default="{ row }">
              <el-input v-if="drawerMode !== 'view'" v-model="row.newFloorPriceWithTax" size="small" />
              <span v-else>{{ formatPrice(row.newFloorPriceWithTax) }}</span>
            </template>
          </el-table-column>
          <el-table-column label="税率(%)" width="85" align="right">
            <template #default="{ row }">
              <el-input v-if="drawerMode !== 'view'" v-model="row.newTaxRate" size="small" />
              <span v-else>{{ row.newTaxRate }}%</span>
            </template>
          </el-table-column>
          <el-table-column label="停用" width="70" align="center">
            <template #default="{ row }">
              <el-checkbox v-if="drawerMode !== 'view' && row.changeType !== 'add'" v-model="row.newClosed" />
              <span v-else>{{ row.newClosed ? '是' : '否' }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="drawerMode !== 'view'" label="操作" width="70" align="center">
            <template #default="{ $index }">
              <el-button link type="danger" size="small" @click="form.items.splice($index, 1)">移除</el-button>
            </template>
          </el-table-column>
        </el-table>
      </DocFormDrawer>

      <DocTraceDrawer v-model="traceVisible" bill-type="sal_price_change" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
