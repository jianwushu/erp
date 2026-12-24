<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  PRICE_SCOPE_OPTIONS,
  PRICE_TYPE_OPTIONS,
  deletePriceChange,
  formatDate,
  formatDateTime,
  listPriceChanges,
  listPriceLists,
  metaOf,
  submitPriceChange,
  type PurPriceChange,
  type PurPriceList,
} from '@/modules/scm/pur/api'
import {
  DocTraceDrawer,
  ListPageLayout,
  useColumnConfig,
  useRowActionColWidth,
  type ColumnDef,
  buildUnifiedStatusOptions,
  unifiedStatusMeta,
} from '@/erp-kit'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()

const loading = ref(false)
const rows = ref<PurPriceChange[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

const PRICE_CHANGE_STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions(
    { done: t('pur.priceChange.statusDone') },
    ['draft', 'pending', 'rejected', 'done', 'voided'],
  ),
)

const query = reactive({
  priceListId: '',
  priceListBillNo: '',
  scope: '',
  status: '',
})

const traceVisible = ref(false)
const traceBillId = ref('')
const traceBillNo = ref('')

function openTrace(row: PurPriceChange) {
  traceBillId.value = row.id
  traceBillNo.value = row.billNo
  traceVisible.value = true
}

const approvedPriceLists = ref<PurPriceList[]>([])

async function loadMaster() {
  if (!hasPerm('pur:price_list:list')) {
    approvedPriceLists.value = []
    return
  }
  const plRes = await listPriceLists({ docStatus: 'approved', pageSize: 200 }).catch(() => ({ list: [] }))
  approvedPriceLists.value = (plRes.list || []).filter((p) => !p.closed)
}

async function load() {
  loading.value = true
  try {
    const res = await listPriceChanges({
      priceListId: query.priceListId || undefined,
      priceListBillNo: query.priceListBillNo || undefined,
      scope: query.scope || undefined,
      status: query.status || undefined,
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
  query.priceListId = ''
  query.priceListBillNo = ''
  query.scope = ''
  query.status = ''
  page.value = 1
  load()
}

function openCreate(preselectPriceListId = '') {
  void router.push({
    path: '/pur/price-change/edit',
    query: preselectPriceListId ? { priceListId: preselectPriceListId } : undefined,
  })
}

function openDetail(row: PurPriceChange, editAfterLoad = false) {
  void router.push({
    path: '/pur/price-change/edit',
    query: editAfterLoad ? { id: row.id } : { id: row.id, mode: 'view' },
  })
}

async function handleSubmit(row: PurPriceChange) {
  await ElMessageBox.confirm(t('pur.priceChange.submitConfirm', { billNo: row.billNo }), t('pur.common.messages.submitConfirmTitle'), {
    type: 'info',
  })
  await submitPriceChange(row.id)
  ElMessage.success(t('pur.priceList.submittedSuccess'))
  await load()
}

async function handleDelete(row: PurPriceChange) {
  await ElMessageBox.confirm(t('pur.priceChange.deleteConfirm', { billNo: row.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deletePriceChange(row.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  await load()
}

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', get label() { return t('pur.priceChange.colBillNo') }, locked: true },
  { key: 'priceList', get label() { return t('pur.priceChange.colPriceList') } },
  { key: 'scopeSupplier', get label() { return t('pur.priceChange.colScopeSupplier') } },
  { key: 'priceType', get label() { return t('pur.priceList.colPriceType') } },
  { key: 'billDate', get label() { return t('pur.priceChange.colBillDate') } },
  { key: 'changeReason', get label() { return t('pur.priceChange.colChangeReason') } },
  { key: 'itemCount', get label() { return t('pur.priceList.colItemCount') } },
  { key: 'docStatus', get label() { return t('pur.common.fields.status') } },
  { key: 'approvedAt', get label() { return t('pur.priceChange.colEffectiveTime') } },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.price_change.list', listColumnDefs)

type RowActionKey = 'edit' | 'submit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurPriceChange): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  const editable = row.docStatus === 'draft' || row.docStatus === 'rejected'
  if (editable && hasPerm('pur:price_change:edit')) {
    candidates.push({ key: 'edit', label: t('pur.common.actions.edit'), type: 'primary' })
  }
  if (editable && hasPerm('pur:price_change:submit')) {
    candidates.push({ key: 'submit', label: t('pur.common.actions.submit'), type: 'primary' })
  }
  candidates.push({ key: 'trace', label: t('pur.priceList.actTrace'), type: 'info' })
  if (editable && hasPerm('pur:price_change:remove')) {
    candidates.push({ key: 'delete', label: t('pur.common.actions.delete'), type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit']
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

function rowActionsOf(row: PurPriceChange) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurPriceChange, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetail(row, true)
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: PurPriceChange, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

let mountedDone = false
onMounted(async () => {
  if (typeof route.query.priceListId === 'string' && route.query.priceListId) {
    void router.replace({ path: '/pur/price-change/edit', query: { priceListId: route.query.priceListId } })
    return
  }
  if (typeof route.query.id === 'string' && route.query.id) {
    void router.replace({ path: '/pur/price-change/edit', query: { id: route.query.id, mode: 'view' } })
    return
  }
  if (typeof route.query.billNo === 'string' && route.query.billNo) {
    query.priceListBillNo = route.query.billNo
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
        <el-form-item :label="t('pur.priceChange.mainPriceListLabel')">
          <el-select
            v-model="query.priceListId"
            filterable
            clearable
            :placeholder="t('pur.priceChange.allMainPriceListsPlaceholder')"
            style="width: 220px"
            @change="load"
          >
            <el-option
              v-for="pl in approvedPriceLists"
              :key="pl.id"
              :label="`${pl.billNo} ${pl.name || pl.supplierName || ''}`"
              :value="pl.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.priceChange.billNoFilterLabel')">
          <el-input
            v-model="query.priceListBillNo"
            clearable
            :placeholder="t('pur.priceChange.billNoFilterPlaceholder')"
            style="width: 210px"
            @keyup.enter="load"
            @clear="load"
          />
        </el-form-item>
        <el-form-item :label="t('pur.priceList.scopeLabel')">
          <el-select v-model="query.scope" clearable :placeholder="t('pur.priceList.allPlaceholder')" style="width: 135px" @change="load">
            <el-option
              v-for="opt in PRICE_SCOPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.status')">
          <el-select v-model="query.status" clearable :placeholder="t('pur.priceList.allPlaceholder')" style="width: 115px" @change="load">
            <el-option
              v-for="opt in PRICE_CHANGE_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="load">{{ t('pur.common.actions.search') }}</el-button>
          <el-button :icon="Refresh" @click="resetQuery">{{ t('pur.common.actions.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:price_change:add'" type="primary" :icon="Plus" @click="openCreate()">
        {{ t('pur.priceChange.createBtn') }}
      </el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('pur.priceChange.colBillNo')" width="185" fixed="left">
        <template #default="{ row }">
          <div class="flex items-center gap-1">
            <el-link type="primary" underline="never" @click="openDetail(row)">{{ row.billNo }}</el-link>
            <el-tag size="small" type="warning" effect="plain">{{ t('pur.priceList.changeSeqBadge', { seq: row.changeSeq }) }}</el-tag>
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('priceList')" :label="t('pur.priceChange.colPriceList')" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">
          <div>
            <el-link
              type="primary"
              underline="never"
              @click="router.push({ path: '/pur/price-list/edit', query: { id: row.priceListId, mode: 'view' } })"
            >
              {{ row.priceListBillNo }}
            </el-link>
          </div>
          <div v-if="row.priceListName" class="text-xs text-gray-400">{{ row.priceListName }}</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('scopeSupplier')" :label="t('pur.priceChange.colScopeSupplier')" min-width="190" show-overflow-tooltip>
        <template #default="{ row }">
          <div class="flex items-center gap-1.5">
            <el-tag :type="row.scope === 'general' ? 'success' : 'primary'" size="small" effect="plain">
              {{ metaOf(PRICE_SCOPE_OPTIONS, row.scope).label }}
            </el-tag>
            <span v-if="row.scope === 'general'" class="text-emerald-700">{{ t('pur.priceList.allSuppliersGeneral') }}</span>
            <span v-else>{{ row.supplierName || '-' }}</span>
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('priceType')" :label="t('pur.priceList.colPriceType')" width="85" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(PRICE_TYPE_OPTIONS, row.priceType).tagType" size="small">
            {{ metaOf(PRICE_TYPE_OPTIONS, row.priceType).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" :label="t('pur.priceChange.colBillDate')" width="105" align="center">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeReason')" prop="changeReason" :label="t('pur.priceChange.colChangeReason')" min-width="180" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('itemCount')" prop="itemCount" :label="t('pur.priceList.colItemCount')" width="65" align="center" />
      <el-table-column v-if="isListColVisible('docStatus')" :label="t('pur.common.fields.status')" width="90" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('approvedAt')" :label="t('pur.priceChange.colEffectiveTime')" width="155">
        <template #default="{ row }">{{ formatDateTime(row.approvedAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('pur.common.fields.operation')" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row)">{{ t('pur.priceList.actDetail') }}</el-button>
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
                {{ t('pur.common.actions.more') }}<el-icon class="el-icon--right"><ArrowDown /></el-icon>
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
      <DocTraceDrawer
        v-model="traceVisible"
        bill-type="pur_price_change"
        :bill-id="traceBillId"
        :bill-no="traceBillNo"
      />
    </template>
  </ListPageLayout>
</template>
