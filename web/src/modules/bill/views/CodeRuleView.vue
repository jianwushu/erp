<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Search, Refresh } from '@element-plus/icons-vue'
import { ListPageLayout, useColumnConfig } from '@/erp-kit'
import {
  listCodeRules,
  previewCodeRule,
  upsertCodeRule,
  type BillCodeRule,
} from '../api'

const loading = ref(false)
const keyword = ref('')
const rows = ref<BillCodeRule[]>([])

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('bill.code_rule.list', [
  { key: 'billType', label: '单据类型', locked: true },
  { key: 'name', label: '单据名称' },
  { key: 'prefix', label: '前缀' },
  { key: 'dateFmt', label: '日期段' },
  { key: 'seqLen', label: '流水位数' },
  { key: 'resetPolicy', label: '重置策略' },
  { key: 'allowGap', label: '允许跳号' },
  { key: 'remark', label: '备注' },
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
    ElMessage.success('编码规则已保存')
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
    @reset-columns="resetColumns"
    @refresh="load"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="load">
        <el-form-item label="关键词">
          <el-input
            v-model="keyword"
            placeholder="搜索单据类型 / 名称 / 前缀"
            clearable
            style="width: 260px"
            @clear="load"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">查询</el-button>
          <el-button :icon="Refresh" @click="handleReset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <el-table v-loading="loading" :data="rows" border stripe height="100%">
      <el-table-column prop="billType" label="单据类型" min-width="170" show-overflow-tooltip />
      <el-table-column
        v-if="isVisible('name')"
        prop="name"
        label="单据名称"
        min-width="150"
        show-overflow-tooltip
      />
      <el-table-column v-if="isVisible('prefix')" prop="prefix" label="前缀" width="100" />
      <el-table-column v-if="isVisible('dateFmt')" prop="dateFmt" label="日期段" width="120" />
      <el-table-column v-if="isVisible('seqLen')" prop="seqLen" label="流水位数" width="95" align="center" />
      <el-table-column
        v-if="isVisible('resetPolicy')"
        prop="resetPolicy"
        label="重置策略"
        width="110"
        align="center"
      />
      <el-table-column v-if="isVisible('allowGap')" label="允许跳号" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="row.allowGap ? 'warning' : 'success'" size="small">
            {{ row.allowGap ? '是' : '否' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('remark')"
        prop="remark"
        label="备注"
        min-width="200"
        show-overflow-tooltip
      />
      <el-table-column label="操作" width="90" fixed="right" align="center">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button v-perm="'bill:code_rule:edit'" link type="primary" @click="openEdit(row)">
              编辑
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" title="编辑编码规则" width="520px">
        <el-form :model="form" label-width="100px">
          <el-form-item label="单据类型">
            <el-input v-model="form.billType" disabled />
          </el-form-item>
          <el-form-item label="单据名称">
            <el-input v-model="form.name" />
          </el-form-item>
          <el-form-item label="编号前缀">
            <el-input v-model="form.prefix" @input="refreshPreview" />
          </el-form-item>
          <el-form-item label="日期格式">
            <el-select v-model="form.dateFmt" style="width: 100%" @change="refreshPreview">
              <el-option label="yyyyMMdd（按日）" value="yyyyMMdd" />
              <el-option label="yyyyMM（按月）" value="yyyyMM" />
              <el-option label="yyyy（按年）" value="yyyy" />
              <el-option label="无日期段" value="" />
            </el-select>
          </el-form-item>
          <el-form-item label="流水位数">
            <el-input-number v-model="form.seqLen" :min="2" :max="10" @change="refreshPreview" />
          </el-form-item>
          <el-form-item label="重置策略">
            <el-select v-model="form.resetPolicy" style="width: 100%">
              <el-option label="按日重置 (day)" value="day" />
              <el-option label="按月重置 (month)" value="month" />
              <el-option label="按年重置 (year)" value="year" />
              <el-option label="永不重置 (never)" value="never" />
            </el-select>
          </el-form-item>
          <el-form-item label="允许跳号">
            <el-switch v-model="form.allowGap" />
          </el-form-item>
          <el-form-item label="编号预览">
            <el-tag type="info">{{ samplePreview || '-' }}</el-tag>
          </el-form-item>
          <el-form-item label="备注">
            <el-input v-model="form.remark" type="textarea" :rows="2" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="dialogVisible = false">取消</el-button>
          <el-button type="primary" :loading="saving" @click="save">保存</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
