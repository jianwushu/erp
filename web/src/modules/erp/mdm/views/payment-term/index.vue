<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
import {
  createPaymentTerm,
  deletePaymentTerm,
  listPaymentTerms,
  unwrapList,
  updatePaymentTerm,
  type MdmPaymentTerm,
  type PaymentStage,
} from '@/modules/erp/mdm/api'

const { t } = useI18n()

const loading = ref(false)
const keyword = ref('')
const rows = ref<MdmPaymentTerm[]>([])

const dialogVisible = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const form = reactive({
  id: '',
  termCode: '',
  termName: '',
  creditDays: 30,
  stages: [] as PaymentStage[],
  remark: '',
})

const filtered = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return rows.value
  return rows.value.filter(
    (r) => r.termCode.toLowerCase().includes(kw) || r.termName.toLowerCase().includes(kw),
  )
})

const stageRatioSum = computed(() =>
  form.stages.reduce((acc, s) => acc + (Number(s.ratio) || 0), 0),
)

async function load() {
  loading.value = true
  try {
    rows.value = unwrapList(await listPaymentTerms())
  } finally {
    loading.value = false
  }
}

function openCreate() {
  isEdit.value = false
  Object.assign(form, {
    id: '',
    termCode: '',
    termName: '',
    creditDays: 30,
    stages: [],
    remark: '',
  })
  dialogVisible.value = true
}

function openEdit(row: MdmPaymentTerm) {
  isEdit.value = true
  Object.assign(form, {
    id: row.id,
    termCode: row.termCode,
    termName: row.termName,
    creditDays: row.creditDays ?? 0,
    stages: (row.stages || []).map((s) => ({ ...s })),
    remark: row.remark || '',
  })
  dialogVisible.value = true
}

function addStage() {
  const remain = Math.max(0, 100 - stageRatioSum.value)
  form.stages.push({
    name: t('mdm.paymentTerm.stageLabel', { n: form.stages.length + 1 }),
    ratio: remain,
    days: 0,
    remark: '',
  })
}

function removeStage(idx: number) {
  form.stages.splice(idx, 1)
}

async function save() {
  if (!form.termCode.trim() || !form.termName.trim()) {
    ElMessage.warning(t('mdm.paymentTerm.requiredMsg'))
    return
  }
  if (form.stages.length > 0 && Math.abs(stageRatioSum.value - 100) > 0.001) {
    ElMessage.warning(t('mdm.paymentTerm.ratioSumError', { sum: stageRatioSum.value }))
    return
  }
  saving.value = true
  try {
    const payload = {
      termCode: form.termCode.trim(),
      termName: form.termName.trim(),
      creditDays: Number(form.creditDays) || 0,
      stages: form.stages.map((s) => ({
        name: s.name.trim(),
        ratio: String(Number(s.ratio) || 0),
        days: Number(s.days) || 0,
        remark: (s.remark || '').trim(),
      })),
      remark: form.remark.trim(),
    }
    if (isEdit.value) {
      await updatePaymentTerm(form.id, payload)
      ElMessage.success(t('mdm.paymentTerm.updated'))
    } else {
      await createPaymentTerm(payload)
      ElMessage.success(t('mdm.paymentTerm.created'))
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleDelete(row: MdmPaymentTerm) {
  await ElMessageBox.confirm(t('mdm.paymentTerm.deleteConfirm', { name: row.termName }), t('mdm.common.deleteConfirmTitle'), {
    type: 'warning',
  })
  await deletePaymentTerm(row.id)
  ElMessage.success(t('mdm.common.deleted'))
  await load()
}

function formatStages(stages?: PaymentStage[]) {
  if (!stages?.length) return t('mdm.paymentTerm.oneTime')
  return stages.map((s) => t('mdm.paymentTerm.stageSummary', { name: s.name, ratio: s.ratio, days: s.days })).join(' / ')
}

const listColumnDefs: ColumnDef[] = [
  { key: 'termCode', get label() { return t('mdm.common.code') }, locked: true },
  { key: 'termName', get label() { return t('mdm.common.name') } },
  { key: 'creditDays', get label() { return t('mdm.paymentTerm.creditDaysCol') } },
  { key: 'stages', get label() { return t('mdm.paymentTerm.stagesCol') } },
  { key: 'remark', get label() { return t('mdm.common.remark') } },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mdm.payment_term.list', listColumnDefs)

function resetSearch() {
  keyword.value = ''
}

onMounted(load)
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    :loading="loading"
    :columns="listColumnDefs"
    @refresh="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="load">
        <el-form-item :label="t('mdm.common.keyword')">
          <el-input
            v-model="keyword"
            :placeholder="t('mdm.paymentTerm.keywordPlaceholder')"
            clearable
            style="width: 220px"
            @keyup.enter="load"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="load">{{ t('mdm.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="resetSearch">{{ t('mdm.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mdm:payment_term:add'" type="primary" :icon="Plus" @click="openCreate">
        {{ t('mdm.paymentTerm.add') }}
      </el-button>
    </template>

    <el-table v-loading="loading" :data="filtered" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('termCode')" prop="termCode" :label="t('mdm.common.code')" width="140" sortable />
      <el-table-column
        v-if="isListColVisible('termName')"
        prop="termName"
        :label="t('mdm.common.name')"
        min-width="180"
        sortable
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isListColVisible('creditDays')"
        prop="creditDays"
        :label="t('mdm.paymentTerm.creditDaysCol')"
        width="110"
        align="center"
        sortable
      />
      <el-table-column
        v-if="isListColVisible('stages')"
        :label="t('mdm.paymentTerm.stagesCol')"
        min-width="260"
        show-overflow-tooltip
      >
        <template #default="{ row }">
          <span class="text-xs text-gray-600">{{ formatStages(row.stages) }}</span>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isListColVisible('remark')"
        prop="remark"
        :label="t('mdm.common.remark')"
        min-width="160"
        show-overflow-tooltip
      />
      <el-table-column :label="t('mdm.common.actions')" width="120" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-perm="'mdm:payment_term:edit'" link type="primary" @click="openEdit(row)">
              {{ t('mdm.common.edit') }}
            </el-button>
            <el-button
              v-perm="'mdm:payment_term:remove'"
              link
              type="danger"
              @click="handleDelete(row)"
            >
              {{ t('mdm.common.delete') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog
        v-model="dialogVisible"
        :title="isEdit ? t('mdm.paymentTerm.editTitle') : t('mdm.paymentTerm.createTitle')"
        width="680px"
      >
      <el-form label-width="90px" size="small">
        <div class="grid grid-cols-2 gap-3">
          <el-form-item :label="t('mdm.common.code')" required>
            <el-input v-model="form.termCode" :disabled="isEdit" :placeholder="t('mdm.paymentTerm.codePlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('mdm.common.name')" required>
            <el-input v-model="form.termName" :placeholder="t('mdm.paymentTerm.namePlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('mdm.paymentTerm.creditDaysField')">
            <el-input-number v-model="form.creditDays" :min="0" :max="3650" />
          </el-form-item>
          <el-form-item :label="t('mdm.common.remark')">
            <el-input v-model="form.remark" />
          </el-form-item>
        </div>

        <div class="mt-2">
          <div class="mb-2 flex items-center justify-between">
            <span class="text-xs font-medium text-gray-700">
              {{ t('mdm.paymentTerm.stageConfigTitle', { sum: stageRatioSum }) }}
            </span>
            <el-button type="primary" link size="small" @click="addStage">{{ t('mdm.paymentTerm.addStage') }}</el-button>
          </div>
          <el-table :data="form.stages" border size="small" :empty-text="t('mdm.paymentTerm.stageEmpty')">
            <el-table-column :label="t('mdm.paymentTerm.stageName')" min-width="130">
              <template #default="{ row }">
                <el-input v-model="row.name" size="small" :placeholder="t('mdm.paymentTerm.stageNamePlaceholder')" />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.paymentTerm.ratio')" width="110">
              <template #default="{ row }">
                <el-input-number
                  v-model="row.ratio"
                  :min="0"
                  :max="100"
                  :precision="2"
                  :controls="false"
                  size="small"
                  style="width: 100%"
                />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.paymentTerm.creditDaysField')" width="110">
              <template #default="{ row }">
                <el-input-number
                  v-model="row.days"
                  :min="0"
                  :max="3650"
                  :controls="false"
                  size="small"
                  style="width: 100%"
                />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.common.remark')" min-width="130">
              <template #default="{ row }">
                <el-input v-model="row.remark" size="small" :placeholder="t('mdm.paymentTerm.triggerPlaceholder')" />
              </template>
            </el-table-column>
            <el-table-column :label="t('mdm.common.actions')" width="70" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="removeStage($index)">{{ t('mdm.common.shortDelete') }}</el-button>
              </template>
            </el-table-column>
          </el-table>
        </div>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">{{ t('mdm.common.cancel') }}</el-button>
        <el-button type="primary" :loading="saving" @click="save">{{ t('mdm.common.save') }}</el-button>
      </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
