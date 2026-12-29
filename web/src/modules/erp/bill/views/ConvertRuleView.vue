<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Search, Refresh } from '@element-plus/icons-vue'
import { FieldLabel, ListPageLayout, PageTour, sortNumeric, useColumnConfig, usePageTour } from '@/erp-kit'
import {
  listBillTypes,
  listConvertRules,
  upsertConvertRule,
  type BillConvertRule,
  type BillTypeMeta,
} from '@/modules/erp/bill/api'

const { t } = useI18n()

const loading = ref(false)
const rows = ref<BillConvertRule[]>([])
const billTypes = ref<BillTypeMeta[]>([])
const filterSrc = ref('')
const searchRef = ref<HTMLElement | null>(null)

const convertRuleTour = usePageTour({
  key: 'erp.bill.convertRule',
  version: 1,
  autoStart: false,
  steps: () => [
    {
      target: () => searchRef.value,
      title: t('bill.convertRule.tourSearchTitle'),
      description: t('bill.convertRule.tourSearchDesc'),
      placement: 'bottom',
    },
    {
      title: t('bill.convertRule.tourRuleTitle'),
      description: t('bill.convertRule.tourRuleDesc'),
    },
  ],
})
const filterTgt = ref('')

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('bill.convert_rule.list', [
  { key: 'ruleCode', get label() { return t('bill.convertRule.ruleCode') }, locked: true },
  { key: 'name', get label() { return t('bill.convertRule.ruleName') } },
  { key: 'srcType', get label() { return t('bill.convertRule.srcType') } },
  { key: 'tgtType', get label() { return t('bill.convertRule.tgtType') } },
  { key: 'enabled', get label() { return t('bill.common.enabled') } },
  { key: 'overTolerance', get label() { return t('bill.convertRule.overTolerance') } },
  { key: 'remark', get label() { return t('bill.common.remark') } },
])

const dialogVisible = ref(false)
const saving = ref(false)
const form = reactive<BillConvertRule>({
  ruleCode: '',
  name: '',
  srcType: '',
  tgtType: '',
  enabled: true,
  mergePolicy: 'none',
  splitPolicy: 'none',
  overTolerance: 0,
  requireSrcApproved: true,
  fieldMapping: {},
  remark: '',
  version: 0,
})

const billTypeLabelMap = computed(() => {
  const map = new Map<string, string>()
  for (const bt of billTypes.value) {
    map.set(bt.Code, `${bt.Name} (${bt.Code})`)
  }
  return map
})

interface RuleCap {
  canDisable: boolean
  allowTolerance: boolean
}

const RULE_CAPS: Record<string, RuleCap> = {
  pur_req_to_po: { canDisable: true, allowTolerance: false },
  pur_po_to_receive: { canDisable: true, allowTolerance: true },
  pur_receive_to_receipt: { canDisable: true, allowTolerance: true },
  pur_po_to_receipt: { canDisable: true, allowTolerance: true },
}

const DEFAULT_CAP: RuleCap = { canDisable: true, allowTolerance: false }

function getRuleCap(ruleCode: string): RuleCap {
  return RULE_CAPS[ruleCode] ?? DEFAULT_CAP
}

const currentCap = computed(() => getRuleCap(form.ruleCode))

function formatBillType(code: string) {
  return billTypeLabelMap.value.get(code) ?? code
}

function formatTolerance(row: BillConvertRule) {
  if (!getRuleCap(row.ruleCode).allowTolerance) return '-'
  return `${row.overTolerance}%`
}

async function load() {
  loading.value = true
  try {
    rows.value = await listConvertRules({
      srcType: filterSrc.value || undefined,
      tgtType: filterTgt.value || undefined,
    })
  } finally {
    loading.value = false
  }
}

function handleReset() {
  filterSrc.value = ''
  filterTgt.value = ''
  load()
}

function openEdit(row: BillConvertRule) {
  Object.assign(form, {
    ...row,
    overTolerance: Number(row.overTolerance || 0),
    requireSrcApproved: true,
  })
  dialogVisible.value = true
}

async function save() {
  saving.value = true
  try {
    const cap = currentCap.value
    await upsertConvertRule({
      ...form,
      enabled: cap.canDisable ? form.enabled : true,
      mergePolicy: 'none',
      splitPolicy: 'none',
      overTolerance: cap.allowTolerance ? Number(form.overTolerance || 0) : 0,
      requireSrcApproved: true,
    })
    ElMessage.success(t('bill.convertRule.savedMsg'))
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

onMounted(async () => {
  await Promise.all([
    listBillTypes().then((res) => {
      billTypes.value = res || []
    }),
    load(),
  ])
})
</script>

<template>
  <ListPageLayout
    :loading="loading"
    :columns="columns"
    v-model:visible-keys="visibleKeys"
    show-tour
    @reset-columns="resetColumns"
    @refresh="load"
    @start-tour="convertRuleTour.start()"
  >
    <template #search>
      <div ref="searchRef">
      <el-form :inline="true" @submit.prevent="load">
        <el-form-item :label="t('bill.convertRule.srcType')">
          <el-select
            v-model="filterSrc"
            clearable
            filterable
            :placeholder="t('bill.convertRule.srcPlaceholder')"
            style="width: 200px"
            @change="load"
          >
            <el-option v-for="bt in billTypes" :key="bt.Code" :label="`${bt.Name} (${bt.Code})`" :value="bt.Code" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('bill.convertRule.tgtType')">
          <el-select
            v-model="filterTgt"
            clearable
            filterable
            :placeholder="t('bill.convertRule.tgtPlaceholder')"
            style="width: 200px"
            @change="load"
          >
            <el-option v-for="bt in billTypes" :key="bt.Code" :label="`${bt.Name} (${bt.Code})`" :value="bt.Code" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('bill.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="handleReset">{{ t('bill.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
      </div>
    </template>

    <el-table v-loading="loading" :data="rows" border stripe height="100%">
      <el-table-column prop="ruleCode" :label="t('bill.convertRule.ruleCode')" min-width="180" sortable show-overflow-tooltip />
      <el-table-column
        v-if="isVisible('name')"
        prop="name"
        :label="t('bill.convertRule.ruleName')"
        min-width="160"
        sortable
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isVisible('srcType')"
        prop="srcType"
        :label="t('bill.convertRule.srcType')"
        min-width="185"
        sortable
        show-overflow-tooltip
      >
        <template #default="{ row }">{{ formatBillType(row.srcType) }}</template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('tgtType')"
        prop="tgtType"
        :label="t('bill.convertRule.tgtType')"
        min-width="185"
        sortable
        show-overflow-tooltip
      >
        <template #default="{ row }">{{ formatBillType(row.tgtType) }}</template>
      </el-table-column>
      <el-table-column v-if="isVisible('enabled')" prop="enabled" :label="t('bill.common.enabled')" width="85" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="row.enabled ? 'success' : 'info'" size="small">
            {{ row.enabled ? t('bill.common.enabled') : t('bill.common.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('overTolerance')" prop="overTolerance" :label="t('bill.convertRule.overTolerance')" width="115" align="right" sortable :sort-method="sortNumeric('overTolerance')">
        <template #default="{ row }">{{ formatTolerance(row) }}</template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('remark')"
        prop="remark"
        :label="t('bill.common.remark')"
        min-width="180"
        show-overflow-tooltip
      />
      <el-table-column :label="t('bill.common.actions')" width="90" fixed="right" align="center">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-perm="'bill:convert_rule:edit'" link type="primary" @click="openEdit(row)">
              {{ t('bill.common.edit') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="t('bill.convertRule.dialogTitle')" width="560px">
        <el-form :model="form" label-width="120px">
          <el-form-item :label="t('bill.convertRule.ruleCode')">
            <el-input v-model="form.ruleCode" :disabled="form.version > 0" :placeholder="t('bill.convertRule.ruleCodePlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('bill.convertRule.ruleName')">
            <el-input v-model="form.name" />
          </el-form-item>
          <el-form-item :label="t('bill.convertRule.srcType')">
            <el-select v-model="form.srcType" disabled filterable style="width: 100%">
              <el-option v-for="bt in billTypes" :key="bt.Code" :label="`${bt.Name} (${bt.Code})`" :value="bt.Code" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('bill.convertRule.tgtType')">
            <el-select v-model="form.tgtType" disabled filterable style="width: 100%">
              <el-option v-for="bt in billTypes" :key="bt.Code" :label="`${bt.Name} (${bt.Code})`" :value="bt.Code" />
            </el-select>
          </el-form-item>
          <el-form-item>
            <template #label>
              <FieldLabel :label="t('bill.convertRule.overTolerance')" :hint="t('bill.convertRule.overToleranceHint')" />
            </template>
            <el-input-number
              v-model="form.overTolerance as number"
              :disabled="!currentCap.allowTolerance"
              :min="0"
              :max="100"
              :precision="2"
            />
          </el-form-item>
          <el-form-item>
            <template #label>
              <FieldLabel :label="t('bill.convertRule.enableRule')" :hint="t('bill.convertRule.enableRuleHint')" />
            </template>
            <el-switch v-model="form.enabled" :disabled="!currentCap.canDisable" />
          </el-form-item>
          <el-form-item :label="t('bill.common.remark')">
            <el-input v-model="form.remark" type="textarea" :rows="2" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="dialogVisible = false">{{ t('bill.common.cancel') }}</el-button>
          <el-button type="primary" :loading="saving" @click="save">{{ t('bill.common.save') }}</el-button>
        </template>
      </el-dialog>

      <PageTour
        v-model="convertRuleTour.open.value"
        :steps="convertRuleTour.resolvedSteps.value"
        @finish="convertRuleTour.handleFinish"
        @close="convertRuleTour.handleClose"
      />
    </template>
  </ListPageLayout>
</template>
