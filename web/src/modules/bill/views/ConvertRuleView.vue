<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Search, Refresh, Plus } from '@element-plus/icons-vue'
import { ListPageLayout, useColumnConfig } from '@/erp-kit'
import {
  listBillTypes,
  listConvertRules,
  upsertConvertRule,
  type BillConvertRule,
  type BillTypeMeta,
} from '../api'

const loading = ref(false)
const rows = ref<BillConvertRule[]>([])
const billTypes = ref<BillTypeMeta[]>([])
const filterSrc = ref('')
const filterTgt = ref('')

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('bill.convert_rule.list', [
  { key: 'ruleCode', label: '规则编码', locked: true },
  { key: 'name', label: '规则名称' },
  { key: 'srcType', label: '上游单据' },
  { key: 'tgtType', label: '下游单据' },
  { key: 'enabled', label: '启用' },
  { key: 'mergePolicy', label: '合单策略' },
  { key: 'splitPolicy', label: '分单策略' },
  { key: 'overTolerance', label: '超额容差(%)' },
  { key: 'remark', label: '备注' },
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

function openCreate() {
  Object.assign(form, {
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
  dialogVisible.value = true
}

function openEdit(row: BillConvertRule) {
  Object.assign(form, { ...row, overTolerance: Number(row.overTolerance || 0) })
  dialogVisible.value = true
}

async function save() {
  saving.value = true
  try {
    await upsertConvertRule({
      ...form,
      overTolerance: Number(form.overTolerance || 0),
    })
    ElMessage.success('转换规则已保存')
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

onMounted(async () => {
  billTypes.value = await listBillTypes()
  await load()
})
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
        <el-form-item label="上游单据">
          <el-select
            v-model="filterSrc"
            clearable
            filterable
            placeholder="上游单据类型"
            style="width: 200px"
            @change="load"
          >
            <el-option v-for="t in billTypes" :key="t.Code" :label="`${t.Name} (${t.Code})`" :value="t.Code" />
          </el-select>
        </el-form-item>
        <el-form-item label="下游单据">
          <el-select
            v-model="filterTgt"
            clearable
            filterable
            placeholder="下游单据类型"
            style="width: 200px"
            @change="load"
          >
            <el-option v-for="t in billTypes" :key="t.Code" :label="`${t.Name} (${t.Code})`" :value="t.Code" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">查询</el-button>
          <el-button :icon="Refresh" @click="handleReset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'bill:convert_rule:edit'" type="primary" :icon="Plus" @click="openCreate">
        新增转换规则
      </el-button>
    </template>

    <el-table v-loading="loading" :data="rows" border stripe height="100%">
      <el-table-column prop="ruleCode" label="规则编码" min-width="180" show-overflow-tooltip />
      <el-table-column
        v-if="isVisible('name')"
        prop="name"
        label="规则名称"
        min-width="160"
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isVisible('srcType')"
        prop="srcType"
        label="上游单据"
        min-width="140"
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isVisible('tgtType')"
        prop="tgtType"
        label="下游单据"
        min-width="140"
        show-overflow-tooltip
      />
      <el-table-column v-if="isVisible('enabled')" label="启用" width="85" align="center">
        <template #default="{ row }">
          <el-tag :type="row.enabled ? 'success' : 'info'" size="small">
            {{ row.enabled ? '启用' : '停用' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('mergePolicy')" prop="mergePolicy" label="合单策略" width="120" />
      <el-table-column v-if="isVisible('splitPolicy')" prop="splitPolicy" label="分单策略" width="120" />
      <el-table-column v-if="isVisible('overTolerance')" label="超额容差(%)" width="115" align="right">
        <template #default="{ row }">{{ row.overTolerance }}%</template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('remark')"
        prop="remark"
        label="备注"
        min-width="180"
        show-overflow-tooltip
      />
      <el-table-column label="操作" width="90" fixed="right" align="center">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button v-perm="'bill:convert_rule:edit'" link type="primary" @click="openEdit(row)">
              编辑
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" title="单据转换规则 (BOTP)" width="560px">
        <el-form :model="form" label-width="120px">
          <el-form-item label="规则编码">
            <el-input v-model="form.ruleCode" :disabled="form.version > 0" placeholder="如 pur_po_to_receipt" />
          </el-form-item>
          <el-form-item label="规则名称">
            <el-input v-model="form.name" />
          </el-form-item>
          <el-form-item label="上游单据">
            <el-select v-model="form.srcType" filterable style="width: 100%">
              <el-option v-for="t in billTypes" :key="t.Code" :label="`${t.Name} (${t.Code})`" :value="t.Code" />
            </el-select>
          </el-form-item>
          <el-form-item label="下游单据">
            <el-select v-model="form.tgtType" filterable style="width: 100%">
              <el-option v-for="t in billTypes" :key="t.Code" :label="`${t.Name} (${t.Code})`" :value="t.Code" />
            </el-select>
          </el-form-item>
          <el-form-item label="合单策略">
            <el-select v-model="form.mergePolicy" style="width: 100%">
              <el-option label="一对一 (none)" value="none" />
              <el-option label="按伙伴合单 (by_partner)" value="by_partner" />
              <el-option label="按仓库合单 (by_warehouse)" value="by_warehouse" />
              <el-option label="手工 (manual)" value="manual" />
            </el-select>
          </el-form-item>
          <el-form-item label="分单策略">
            <el-select v-model="form.splitPolicy" style="width: 100%">
              <el-option label="不分单 (none)" value="none" />
              <el-option label="按供应商分单 (by_supplier)" value="by_supplier" />
              <el-option label="按仓库分单 (by_warehouse)" value="by_warehouse" />
              <el-option label="按物料属性分单 (by_item_type)" value="by_item_type" />
            </el-select>
          </el-form-item>
          <el-form-item label="超额容差(%)">
            <el-input-number v-model="form.overTolerance as number" :min="0" :max="100" :precision="2" />
          </el-form-item>
          <el-form-item label="需上游已审核">
            <el-switch v-model="form.requireSrcApproved" />
          </el-form-item>
          <el-form-item label="启用规则">
            <el-switch v-model="form.enabled" />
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
