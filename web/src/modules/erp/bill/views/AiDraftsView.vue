<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Search, Refresh, Check, Delete, Link } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { ListPageLayout, PageTour, useActionColWidth, useColumnConfig, usePageTour, type ActionLabelInput } from '@/erp-kit'
import { formatDateTime } from '@/utils/time'
import { confirmAIDraft, listAIDrafts, voidAIDraft, type BillAIDraft } from '@/modules/erp/bill/api'

const { t } = useI18n()
const router = useRouter()

const loading = ref(false)
const rows = ref<BillAIDraft[]>([])
const total = ref(0)

const query = reactive({
  status: 'pending',
  billType: '',
  keyword: '',
  page: 1,
  pageSize: 20,
})

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('bill.ai_drafts.list', [
  { key: 'billNo', get label() { return t('bill.aiDrafts.billNo') }, locked: true },
  { key: 'billType', get label() { return t('bill.aiDrafts.billType') } },
  { key: 'title', get label() { return t('bill.aiDrafts.title') } },
  { key: 'promptSummary', get label() { return t('bill.aiDrafts.promptSummary') } },
  { key: 'toolName', get label() { return t('bill.aiDrafts.toolName') } },
  { key: 'tokenName', get label() { return t('bill.aiDrafts.tokenName') } },
  { key: 'status', get label() { return t('bill.common.status') } },
  { key: 'createdAt', get label() { return t('bill.aiDrafts.createdAt') } },
])

const actionColWidth = useActionColWidth(rows, (row) => {
  const labels: ActionLabelInput[] = []
  if (row.confirmUrl) labels.push({ label: t('bill.aiDrafts.goToBill'), iconWidth: 20 })
  if (row.status === 'pending' && hasPerm('bill:ai_draft:confirm')) {
    labels.push({ label: t('bill.aiDrafts.confirmAction'), iconWidth: 20 }, { label: t('bill.aiDrafts.voidAction'), iconWidth: 20 })
  }
  return labels
})

const billTypeLabels = computed<Record<string, string>>(() => ({
  pur_requisition: t('bill.aiDrafts.typePurRequisition'),
  pur_order: t('bill.aiDrafts.typePurOrder'),
  sal_order: t('bill.aiDrafts.typeSalOrder'),
  mfg_order: t('bill.aiDrafts.typeMfgOrder'),
}))

const statusMap = computed<Record<string, { label: string; type: 'warning' | 'success' | 'info' }>>(() => ({
  pending: { label: t('bill.aiDrafts.statusPending'), type: 'warning' },
  confirmed: { label: t('bill.aiDrafts.statusConfirmed'), type: 'success' },
  voided: { label: t('bill.aiDrafts.statusVoided'), type: 'info' },
}))

async function load() {
  loading.value = true
  try {
    const res = await listAIDrafts({
      status: query.status || undefined,
      billType: query.billType || undefined,
      keyword: query.keyword || undefined,
      page: query.page,
      pageSize: query.pageSize,
    })
    rows.value = res.list || []
    total.value = res.total || 0
  } catch (e: any) {
    ElMessage.error(e?.message || t('bill.aiDrafts.loadFailed'))
  } finally {
    loading.value = false
  }
}

function handleTabChange() {
  query.page = 1
  load()
}

function handleReset() {
  query.status = 'pending'
  query.billType = ''
  query.keyword = ''
  query.page = 1
  load()
}

async function handleConfirm(row: BillAIDraft) {
  try {
    const { value } = await ElMessageBox.prompt(
      t('bill.aiDrafts.confirmPromptMessage', { toolName: row.toolName, billNo: row.billNo }),
      t('bill.aiDrafts.confirmPromptTitle'),
      {
        inputPlaceholder: t('bill.aiDrafts.confirmInputPlaceholder'),
        confirmButtonText: t('bill.aiDrafts.confirmBtnText'),
        cancelButtonText: t('bill.common.cancel'),
      },
    )
    await confirmAIDraft(row.id, value || '')
    ElMessage.success(t('bill.aiDrafts.confirmSuccess', { billNo: row.billNo }))
    await load()
  } catch (e: any) {
    if (e !== 'cancel' && e !== 'close') {
      ElMessage.error(e?.message || t('bill.aiDrafts.confirmFailed'))
    }
  }
}

async function handleVoid(row: BillAIDraft) {
  try {
    const { value } = await ElMessageBox.prompt(
      t('bill.aiDrafts.voidPromptMessage', { billNo: row.billNo }),
      t('bill.aiDrafts.voidPromptTitle'),
      {
        inputPlaceholder: t('bill.aiDrafts.voidInputPlaceholder'),
        confirmButtonText: t('bill.aiDrafts.voidBtnText'),
        cancelButtonText: t('bill.common.cancel'),
        type: 'warning',
      },
    )
    await voidAIDraft(row.id, value || '')
    ElMessage.success(t('bill.aiDrafts.voidSuccess', { billNo: row.billNo }))
    await load()
  } catch (e: any) {
    if (e !== 'cancel' && e !== 'close') {
      ElMessage.error(e?.message || t('bill.aiDrafts.voidFailed'))
    }
  }
}

const statusTabsRef = ref<HTMLElement | null>(null)
const aiDraftsTour = usePageTour({
  key: 'erp.bill.aiDrafts',
  version: 1,
  autoStart: false,
  steps: () => [
    {
      target: () => statusTabsRef.value,
      title: t('bill.aiDrafts.tourStatusTitle'),
      description: t('bill.aiDrafts.tourStatusDesc'),
      placement: 'bottom-start',
    },
    {
      title: t('bill.aiDrafts.tourWorkflowTitle'),
      description: t('bill.aiDrafts.tourWorkflowDesc'),
    },
  ],
})

onMounted(load)
</script>

<template>
  <ListPageLayout
    :loading="loading"
    :columns="columns"
    v-model:visible-keys="visibleKeys"
    v-model:page="query.page"
    v-model:page-size="query.pageSize"
    :total="total"
    show-tour
    @reset-columns="resetColumns"
    @refresh="load"
    @page-change="load"
    @start-tour="aiDraftsTour.start()"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="handleTabChange">
        <el-form-item :label="t('bill.aiDrafts.billType')">
          <el-select
            v-model="query.billType"
            :placeholder="t('bill.aiDrafts.allBillTypes')"
            clearable
            style="width: 150px"
            @change="handleTabChange"
          >
            <el-option v-for="(label, key) in billTypeLabels" :key="key" :label="label" :value="key" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('bill.common.keyword')">
          <el-input
            v-model="query.keyword"
            :placeholder="t('bill.aiDrafts.keywordPlaceholder')"
            clearable
            style="width: 240px"
            @clear="handleTabChange"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('bill.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="handleReset">{{ t('bill.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <div ref="statusTabsRef">
      <el-radio-group v-model="query.status" @change="handleTabChange">
        <el-radio-button value="pending">{{ t('bill.aiDrafts.tabPending') }}</el-radio-button>
        <el-radio-button value="confirmed">{{ t('bill.aiDrafts.tabConfirmed') }}</el-radio-button>
        <el-radio-button value="voided">{{ t('bill.aiDrafts.tabVoided') }}</el-radio-button>
        <el-radio-button value="">{{ t('bill.common.all') }}</el-radio-button>
      </el-radio-group>
      </div>
    </template>

    <el-table v-loading="loading" :data="rows" border stripe height="100%">
      <el-table-column prop="billNo" :label="t('bill.aiDrafts.billNo')" min-width="175" sortable show-overflow-tooltip />
      <el-table-column v-if="isVisible('billType')" prop="billType" :label="t('bill.aiDrafts.billType')" width="120" sortable>
        <template #default="{ row }">
          <el-tag size="small" effect="plain">{{ billTypeLabels[row.billType] || row.billType }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('title')"
        prop="title"
        :label="t('bill.aiDrafts.title')"
        min-width="200"
        sortable
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isVisible('promptSummary')"
        prop="promptSummary"
        :label="t('bill.aiDrafts.promptSummary')"
        min-width="180"
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isVisible('toolName')"
        prop="toolName"
        :label="t('bill.aiDrafts.toolName')"
        min-width="180"
        sortable
        show-overflow-tooltip
      >
        <template #default="{ row }">
          <code class="text-xs">{{ row.toolName }}</code>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('tokenName')"
        prop="tokenName"
        :label="t('bill.aiDrafts.tokenName')"
        width="120"
        sortable
        show-overflow-tooltip
      />
      <el-table-column v-if="isVisible('status')" prop="status" :label="t('bill.common.status')" width="110" align="center" sortable>
        <template #default="{ row }">
          <el-tag size="small" :type="statusMap[row.status]?.type || 'info'">
            {{ statusMap[row.status]?.label || row.status }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('createdAt')" prop="createdAt" :label="t('bill.aiDrafts.createdAt')" width="165" sortable>
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('bill.common.actions')" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-if="row.confirmUrl" link type="primary" :icon="Link" @click="router.push(row.confirmUrl)">
              {{ t('bill.aiDrafts.goToBill') }}
            </el-button>
            <el-button
              v-if="row.status === 'pending'"
              v-perm="'bill:ai_draft:confirm'"
              link
              type="success"
              :icon="Check"
              @click="handleConfirm(row)"
            >
              {{ t('bill.aiDrafts.confirmAction') }}
            </el-button>
            <el-button
              v-if="row.status === 'pending'"
              v-perm="'bill:ai_draft:confirm'"
              link
              type="danger"
              :icon="Delete"
              @click="handleVoid(row)"
            >
              {{ t('bill.aiDrafts.voidAction') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <PageTour
        v-model="aiDraftsTour.open.value"
        :steps="aiDraftsTour.resolvedSteps.value"
        @finish="aiDraftsTour.handleFinish"
        @close="aiDraftsTour.handleClose"
      />
    </template>
  </ListPageLayout>
</template>
