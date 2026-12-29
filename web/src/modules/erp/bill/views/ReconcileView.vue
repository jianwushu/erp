<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Search, Refresh, VideoPlay, CircleCheck, WarningFilled } from '@element-plus/icons-vue'
import { ListPageLayout, useColumnConfig } from '@/erp-kit'
import { formatDateTime } from '@/utils/time'
import { getReconcileLog, listReconcileLogs, runReconcile, type ReconcileReport } from '@/modules/erp/bill/api'

const { t } = useI18n()

const loading = ref(false)
const running = ref(false)
const detailLoading = ref(false)
const logs = ref<ReconcileReport[]>([])
const total = ref(0)
const selected = ref<ReconcileReport | null>(null)
const detailVisible = ref(false)
const detailCache = new Map<string, ReconcileReport>()

const query = reactive({
  status: '',
  triggerType: '',
  page: 1,
  pageSize: 20,
})

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('bill.reconcile.list', [
  { key: 'runNo', get label() { return t('bill.reconcile.runNo') }, locked: true },
  { key: 'triggerType', get label() { return t('bill.reconcile.triggerType') } },
  { key: 'status', get label() { return t('bill.common.status') } },
  { key: 'passedChecks', get label() { return t('bill.reconcile.passedChecks') } },
  { key: 'diffCount', get label() { return t('bill.reconcile.diffCount') } },
  { key: 'durationMs', get label() { return t('bill.reconcile.durationMs') } },
  { key: 'startedAt', get label() { return t('bill.reconcile.startedAt') } },
])

const triggerLabels = computed<Record<string, string>>(() => ({
  scheduled: t('bill.reconcile.triggerScheduledFull'),
  manual: t('bill.reconcile.triggerManual'),
  period_close: t('bill.reconcile.triggerPeriodClose'),
}))

async function loadList() {
  loading.value = true
  try {
    const res = await listReconcileLogs({
      status: query.status || undefined,
      triggerType: query.triggerType || undefined,
      page: query.page,
      pageSize: query.pageSize,
    })
    logs.value = res.list || []
    total.value = res.total || 0
    if (logs.value.length > 0 && (!selected.value || !logs.value.some((r) => r.id === selected.value?.id))) {
      selected.value = logs.value[0]
    }
  } catch (e: any) {
    ElMessage.error(e?.message || t('bill.reconcile.loadFailed'))
  } finally {
    loading.value = false
  }
}

function handleSearch() {
  query.page = 1
  loadList()
}

function handleReset() {
  query.status = ''
  query.triggerType = ''
  query.page = 1
  loadList()
}

async function openDetail(row: ReconcileReport) {
  selected.value = detailCache.get(row.id) || row
  detailVisible.value = true
  if (selected.value.items) {
    return
  }
  detailLoading.value = true
  try {
    const full = await getReconcileLog(row.id)
    detailCache.set(row.id, full)
    if (selected.value?.id === row.id) {
      selected.value = full
    }
  } catch (e: any) {
    ElMessage.error(e?.message || t('bill.reconcile.loadFailed'))
  } finally {
    detailLoading.value = false
  }
}

async function handleRun() {
  running.value = true
  try {
    const rep = await runReconcile()
    detailCache.set(rep.id, rep)
    selected.value = rep
    detailVisible.value = true
    if (rep.status === 'passed') {
      ElMessage.success(t('bill.reconcile.runPassedMsg', { runNo: rep.runNo, passed: rep.passedChecks, total: rep.totalChecks }))
    } else {
      ElMessage.warning(t('bill.reconcile.runFailedMsg', { runNo: rep.runNo, diff: rep.diffCount }))
    }
    query.page = 1
    await loadList()
  } catch (e: any) {
    ElMessage.error(e?.message || t('bill.reconcile.runFailedErr'))
  } finally {
    running.value = false
  }
}

onMounted(loadList)
</script>

<template>
  <ListPageLayout
    :loading="loading"
    :columns="columns"
    v-model:visible-keys="visibleKeys"
    v-model:page="query.page"
    v-model:page-size="query.pageSize"
    :total="total"
    @reset-columns="resetColumns"
    @refresh="loadList"
    @page-change="loadList"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="handleSearch">
        <el-form-item :label="t('bill.reconcile.reconcileStatus')">
          <el-select
            v-model="query.status"
            :placeholder="t('bill.reconcile.allStatus')"
            clearable
            style="width: 140px"
            @change="handleSearch"
          >
            <el-option :label="t('bill.reconcile.statusPassedOption')" value="passed" />
            <el-option :label="t('bill.reconcile.statusFailed')" value="failed" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('bill.reconcile.triggerType')">
          <el-select
            v-model="query.triggerType"
            :placeholder="t('bill.reconcile.allTriggers')"
            clearable
            style="width: 150px"
            @change="handleSearch"
          >
            <el-option :label="t('bill.reconcile.triggerScheduled')" value="scheduled" />
            <el-option :label="t('bill.reconcile.triggerManual')" value="manual" />
            <el-option :label="t('bill.reconcile.triggerPeriodClose')" value="period_close" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('bill.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="handleReset">{{ t('bill.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button
        v-perm="'bill:reconcile:run'"
        type="primary"
        :icon="VideoPlay"
        :loading="running"
        @click="handleRun"
      >
        {{ t('bill.reconcile.runNow') }}
      </el-button>
      <el-button v-if="selected" @click="openDetail(selected)">
        {{ t('bill.reconcile.viewLatestDetail', { runNo: selected.runNo }) }}
      </el-button>
    </template>

    <el-table
      v-loading="loading"
      :data="logs"
      border
      stripe
      highlight-current-row
      height="100%"
      @row-dblclick="openDetail"
    >
      <el-table-column prop="runNo" :label="t('bill.reconcile.runNo')" min-width="200" sortable show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetail(row)">{{ row.runNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('triggerType')"
        prop="triggerType"
        :label="t('bill.reconcile.triggerType')"
        min-width="140"
        sortable
        show-overflow-tooltip
      >
        <template #default="{ row }">{{ triggerLabels[row.triggerType] || row.triggerType }}</template>
      </el-table-column>
      <el-table-column v-if="isVisible('status')" prop="status" :label="t('bill.common.status')" width="110" align="center" sortable>
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 'passed' ? 'success' : 'danger'">
            {{ row.status === 'passed' ? t('bill.reconcile.statusPassed') : t('bill.reconcile.statusFailed') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('passedChecks')" prop="passedChecks" :label="t('bill.reconcile.passedChecks')" width="130" align="right" sortable>
        <template #default="{ row }">{{ row.passedChecks }} / {{ row.totalChecks }}</template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('diffCount')"
        prop="diffCount"
        :label="t('bill.reconcile.diffCount')"
        width="100"
        align="right"
        sortable
      />
      <el-table-column
        v-if="isVisible('durationMs')"
        prop="durationMs"
        :label="t('bill.reconcile.durationMs')"
        width="110"
        align="right"
        sortable
      />
      <el-table-column v-if="isVisible('startedAt')" prop="startedAt" :label="t('bill.reconcile.startedAt')" min-width="170" sortable>
        <template #default="{ row }">{{ formatDateTime(row.startedAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('bill.common.actions')" width="100" fixed="right" align="center">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button link type="primary" @click="openDetail(row)">{{ t('bill.reconcile.viewDetail') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-drawer
        v-model="detailVisible"
        :title="selected ? t('bill.reconcile.drawerTitleWithNo', { runNo: selected.runNo }) : t('bill.reconcile.drawerTitle')"
        size="780px"
        destroy-on-close
      >
        <template v-if="selected">
          <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
            <div class="flex items-center gap-2">
              <el-icon :size="20" :class="selected.status === 'passed' ? 'text-emerald-500' : 'text-red-500'">
                <CircleCheck v-if="selected.status === 'passed'" />
                <WarningFilled v-else />
              </el-icon>
              <span class="font-semibold">{{ t('bill.reconcile.batchLabel', { runNo: selected.runNo }) }}</span>
              <el-tag size="small" :type="selected.status === 'passed' ? 'success' : 'danger'">
                {{ selected.status === 'passed' ? t('bill.reconcile.zeroDiffPassed') : t('bill.reconcile.hasDiffCount', { count: selected.diffCount }) }}
              </el-tag>
              <el-tag size="small" type="info">{{ triggerLabels[selected.triggerType] || selected.triggerType }}</el-tag>
            </div>
            <div class="text-xs text-slate-500 tabular-nums">
              {{
                t('bill.reconcile.summaryLine', {
                  passed: selected.passedChecks,
                  total: selected.totalChecks,
                  duration: selected.durationMs,
                  time: formatDateTime(selected.startedAt),
                })
              }}
            </div>
          </div>

          <el-table v-loading="detailLoading" :data="selected.items || []" size="small" border row-key="code">
            <el-table-column type="expand">
              <template #default="{ row }">
                <div class="px-4 py-2 bg-slate-50">
                  <div v-if="row.error" class="text-xs text-red-600 mb-2">{{ t('bill.reconcile.execError', { error: row.error }) }}</div>
                  <el-table v-if="row.samples && row.samples.length > 0" :data="row.samples" size="small" border>
                    <el-table-column prop="key" :label="t('bill.reconcile.sampleKey')" min-width="200" />
                    <el-table-column prop="summary" :label="t('bill.reconcile.sampleSummary')" min-width="220" />
                    <el-table-column prop="expected" :label="t('bill.reconcile.sampleExpected')" width="160" />
                    <el-table-column prop="actual" :label="t('bill.reconcile.sampleActual')" width="160" />
                    <el-table-column prop="diff" :label="t('bill.reconcile.sampleDiff')" width="120" />
                  </el-table>
                  <div v-else class="text-xs text-slate-400">{{ t('bill.reconcile.noDiffSamples') }}</div>
                </div>
              </template>
            </el-table-column>
            <el-table-column prop="code" :label="t('bill.reconcile.colCode')" width="110" sortable />
            <el-table-column prop="module" :label="t('bill.reconcile.colModule')" width="90" sortable />
            <el-table-column prop="name" :label="t('bill.reconcile.colCheckItem')" min-width="260" sortable show-overflow-tooltip />
            <el-table-column prop="status" :label="t('bill.common.status')" width="100" align="center" sortable>
              <template #default="{ row }">
                <el-tag size="small" :type="row.status === 'passed' ? 'success' : 'danger'">
                  {{ row.status === 'passed' ? t('bill.reconcile.statusPassed') : t('bill.reconcile.statusAbnormal') }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="diffCount" :label="t('bill.reconcile.colDiffCount')" width="90" align="right" sortable />
          </el-table>
        </template>
      </el-drawer>
    </template>
  </ListPageLayout>
</template>
