<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Search, Refresh } from '@element-plus/icons-vue'
import { FieldLabel, ListPageLayout, PageTour, useColumnConfig, usePageTour } from '@/erp-kit'
import {
  listCodeRules,
  previewCodeRule,
  upsertCodeRule,
  type BillCodeRule,
} from '@/modules/erp/bill/api'

const { t } = useI18n()

const loading = ref(false)
const keyword = ref('')
const rows = ref<BillCodeRule[]>([])
const searchRef = ref<HTMLElement | null>(null)

const codeRuleTour = usePageTour({
  key: 'erp.bill.codeRule',
  version: 1,
  autoStart: false,
  steps: () => [
    {
      target: () => searchRef.value,
      title: t('bill.codeRule.tourSearchTitle'),
      description: t('bill.codeRule.tourSearchDesc'),
      placement: 'bottom',
    },
    {
      title: t('bill.codeRule.tourEditTitle'),
      description: t('bill.codeRule.tourEditDesc'),
    },
  ],
})

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('bill.code_rule.list', [
  { key: 'billType', get label() { return t('bill.codeRule.billType') }, locked: true },
  { key: 'name', get label() { return t('bill.codeRule.billName') } },
  { key: 'prefix', get label() { return t('bill.codeRule.prefix') } },
  { key: 'dateFmt', get label() { return t('bill.codeRule.dateFmt') } },
  { key: 'seqLen', get label() { return t('bill.codeRule.seqLen') } },
  { key: 'resetPolicy', get label() { return t('bill.codeRule.resetPolicy') } },
  { key: 'allowGap', get label() { return t('bill.codeRule.allowGap') } },
  { key: 'remark', get label() { return t('bill.common.remark') } },
])

const dialogVisible = ref(false)
const saving = ref(false)
const samplePreview = ref('')
const form = reactive<BillCodeRule>({
  billType: '',
  name: '',
  prefix: '',
  dateFmt: 'yyyyMMdd',
  seqLen: 4,
  resetPolicy: 'day',
  allowGap: false,
  remark: '',
  version: 0,
})

async function load() {
  loading.value = true
  try {
    rows.value = await listCodeRules(keyword.value)
  } finally {
    loading.value = false
  }
}

function handleReset() {
  keyword.value = ''
  load()
}

async function refreshPreview() {
  if (!form.prefix) {
    samplePreview.value = ''
    return
  }
  const res = await previewCodeRule({
    prefix: form.prefix,
    dateFmt: form.dateFmt,
    seqLen: form.seqLen,
  })
  samplePreview.value = res.sample
}

function openEdit(row: BillCodeRule) {
  Object.assign(form, row)
  dialogVisible.value = true
  refreshPreview()
}

async function save() {
  saving.value = true
  try {
    await upsertCodeRule(form.billType, {
      name: form.name,
      prefix: form.prefix,
      dateFmt: form.dateFmt,
      seqLen: form.seqLen,
      resetPolicy: form.resetPolicy,
      allowGap: form.allowGap,
      remark: form.remark,
      version: form.version,
    })
    ElMessage.success(t('bill.codeRule.savedMsg'))
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<template>
  <ListPageLayout
    :loading="loading"
    :columns="columns"
    v-model:visible-keys="visibleKeys"
    show-tour
    @reset-columns="resetColumns"
    @refresh="load"
    @start-tour="codeRuleTour.start()"
  >
    <template #search>
      <div ref="searchRef">
      <el-form :inline="true" @submit.prevent="load">
        <el-form-item :label="t('bill.common.keyword')">
          <el-input
            v-model="keyword"
            :placeholder="t('bill.codeRule.keywordPlaceholder')"
            clearable
            style="width: 260px"
            @clear="load"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('bill.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="handleReset">{{ t('bill.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
      </div>
    </template>

    <el-table v-loading="loading" :data="rows" border stripe height="100%">
      <el-table-column prop="billType" :label="t('bill.codeRule.billType')" min-width="170" sortable show-overflow-tooltip />
      <el-table-column
        v-if="isVisible('name')"
        prop="name"
        :label="t('bill.codeRule.billName')"
        min-width="150"
        sortable
        show-overflow-tooltip
      />
      <el-table-column v-if="isVisible('prefix')" prop="prefix" :label="t('bill.codeRule.prefix')" width="100" sortable />
      <el-table-column v-if="isVisible('dateFmt')" prop="dateFmt" :label="t('bill.codeRule.dateFmt')" width="120" sortable />
      <el-table-column v-if="isVisible('seqLen')" prop="seqLen" :label="t('bill.codeRule.seqLen')" width="95" align="center" sortable />
      <el-table-column
        v-if="isVisible('resetPolicy')"
        prop="resetPolicy"
        :label="t('bill.codeRule.resetPolicy')"
        width="110"
        align="center"
        sortable
      />
      <el-table-column v-if="isVisible('allowGap')" prop="allowGap" :label="t('bill.codeRule.allowGap')" width="95" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="row.allowGap ? 'warning' : 'success'" size="small">
            {{ row.allowGap ? t('bill.common.yes') : t('bill.common.no') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('remark')"
        prop="remark"
        :label="t('bill.common.remark')"
        min-width="200"
        show-overflow-tooltip
      />
      <el-table-column :label="t('bill.common.actions')" width="90" fixed="right" align="center">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-perm="'bill:code_rule:edit'" link type="primary" @click="openEdit(row)">
              {{ t('bill.common.edit') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="t('bill.codeRule.editDialogTitle')" width="520px">
        <el-form :model="form" label-width="100px">
          <el-form-item :label="t('bill.codeRule.billType')">
            <el-input v-model="form.billType" disabled />
          </el-form-item>
          <el-form-item :label="t('bill.codeRule.billName')">
            <el-input v-model="form.name" />
          </el-form-item>
          <el-form-item>
            <template #label>
              <FieldLabel :label="t('bill.codeRule.codePrefix')" :hint="t('bill.codeRule.prefixHint')" />
            </template>
            <el-input v-model="form.prefix" @input="refreshPreview" />
          </el-form-item>
          <el-form-item>
            <template #label>
              <FieldLabel :label="t('bill.codeRule.dateFormat')" :hint="t('bill.codeRule.dateFmtHint')" />
            </template>
            <el-select v-model="form.dateFmt" style="width: 100%" @change="refreshPreview">
              <el-option :label="t('bill.codeRule.dateFmtDay')" value="yyyyMMdd" />
              <el-option :label="t('bill.codeRule.dateFmtMonth')" value="yyyyMM" />
              <el-option :label="t('bill.codeRule.dateFmtYear')" value="yyyy" />
              <el-option :label="t('bill.codeRule.dateFmtNone')" value="" />
            </el-select>
          </el-form-item>
          <el-form-item>
            <template #label>
              <FieldLabel :label="t('bill.codeRule.seqLen')" :hint="t('bill.codeRule.seqLenHint')" />
            </template>
            <el-input-number v-model="form.seqLen" :min="2" :max="10" @change="refreshPreview" />
          </el-form-item>
          <el-form-item>
            <template #label>
              <FieldLabel :label="t('bill.codeRule.resetPolicy')" :hint="t('bill.codeRule.resetPolicyHint')" />
            </template>
            <el-select v-model="form.resetPolicy" style="width: 100%">
              <el-option :label="t('bill.codeRule.resetDay')" value="day" />
              <el-option :label="t('bill.codeRule.resetMonth')" value="month" />
              <el-option :label="t('bill.codeRule.resetYear')" value="year" />
              <el-option :label="t('bill.codeRule.resetNever')" value="never" />
            </el-select>
          </el-form-item>
          <el-form-item>
            <template #label>
              <FieldLabel :label="t('bill.codeRule.allowGap')" :hint="t('bill.codeRule.allowGapHint')" />
            </template>
            <el-switch v-model="form.allowGap" />
          </el-form-item>
          <el-form-item :label="t('bill.codeRule.preview')">
            <el-tag type="info">{{ samplePreview || '-' }}</el-tag>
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
        v-model="codeRuleTour.open.value"
        :steps="codeRuleTour.resolvedSteps.value"
        @finish="codeRuleTour.handleFinish"
        @close="codeRuleTour.handleClose"
      />
    </template>
  </ListPageLayout>
</template>
