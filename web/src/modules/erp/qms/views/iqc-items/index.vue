<template>
  <div class="qms-iqc-items-page">
    <el-card shadow="never">
      <el-form inline class="search-form" @submit.prevent="search">
        <el-form-item :label="t('qms.iqcItems.itemCode')">
          <el-input v-model="query.itemCode" :placeholder="t('qms.iqcItems.itemCodeSearchPlaceholder')" clearable @keyup.enter="search" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">{{ t('qms.common.search') }}</el-button>
          <el-button @click="resetQuery">{{ t('qms.common.reset') }}</el-button>
        </el-form-item>
      </el-form>

      <div class="toolbar-row mb-12">
        <div class="toolbar-left">
          <el-button v-perm="'qms:iqc_template:save'" type="primary" @click="openCreate">{{ t('qms.iqcItems.addItemTemplate') }}</el-button>
          <el-button v-perm="'qms:iqc_template:import'" type="success" plain @click="importOpen = true">{{ t('qms.iqcItems.excelImport') }}</el-button>
          <el-button v-perm="'qms:iqc_template:import'" @click="downloadIqcTemplateFile">{{ t('qms.iqcItems.downloadTemplate') }}</el-button>
        </div>
      </div>

      <el-table v-loading="loading" :data="templates" border stripe row-key="itemCode">
        <el-table-column type="expand">
          <template #default="{ row }">
            <el-table :data="row.items" border size="small" class="item-preview">
              <el-table-column type="index" :label="t('qms.iqcItems.seq')" width="70" />
              <el-table-column prop="category" :label="t('qms.iqcItems.category')" width="110" sortable>
                <template #default="{ row: item }">{{ categoryLabel(item.category) }}</template>
              </el-table-column>
              <el-table-column prop="itemName" :label="t('qms.iqcItems.itemName')" min-width="150" sortable />
              <el-table-column prop="standard" :label="t('qms.iqcItems.standard')" min-width="240" />
              <el-table-column prop="lowerLimit" :label="t('qms.iqcItems.lowerLimit')" min-width="95" sortable :sort-method="sortNumeric('lowerLimit')" />
              <el-table-column prop="upperLimit" :label="t('qms.iqcItems.upperLimit')" min-width="95" sortable :sort-method="sortNumeric('upperLimit')" />
              <el-table-column prop="fixedValue" :label="t('qms.iqcItems.fixedValue')" min-width="95" sortable />
              <el-table-column prop="method" :label="t('qms.iqcItems.method')" min-width="140" sortable />
              <el-table-column prop="tool" :label="t('qms.iqcItems.tool')" min-width="120" sortable />
              <el-table-column prop="suggestedSampleSize" :label="t('qms.iqcItems.suggestedSampleSize')" min-width="130" sortable :sort-method="sortNumeric('suggestedSampleSize')" />
            </el-table>
          </template>
        </el-table-column>
        <el-table-column prop="itemCode" :label="t('qms.iqcItems.itemCode')" min-width="180" sortable show-overflow-tooltip />
        <el-table-column prop="itemName" :label="t('qms.iqcItems.materialName')" min-width="180" sortable show-overflow-tooltip />
        <el-table-column
          :label="t('qms.iqcItems.itemCount')"
          width="100"
          align="center"
          sortable
          :sort-method="(a: IqcInspectionTemplate, b: IqcInspectionTemplate) => (a.items?.length ?? 0) - (b.items?.length ?? 0)"
        >
          <template #default="{ row }">{{ row.items.length }}</template>
        </el-table-column>
        <el-table-column prop="updateEmp" :label="t('qms.iqcItems.updatedBy')" width="130" sortable />
        <el-table-column prop="updatedAt" :label="t('qms.iqcItems.updatedAt')" width="180" sortable>
          <template #default="{ row }">{{ formatDateTime(row.updatedAt) }}</template>
        </el-table-column>
        <el-table-column :label="t('qms.common.actions')" width="150" fixed="right" align="center">
          <template #default="{ row }">
            <el-button v-perm="'qms:iqc_template:save'" link type="primary" @click="openEdit(row)">{{ t('qms.iqcItems.maintain') }}</el-button>
            <el-button v-perm="'qms:iqc_template:remove'" link type="danger" @click="removeTemplate(row)">{{ t('qms.common.delete') }}</el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-bar">
        <el-pagination
          v-model:current-page="page.page"
          v-model:page-size="page.pageSize"
          :page-sizes="[10, 20, 50, 100]"
          :total="total"
          layout="total, sizes, prev, pager, next"
          @current-change="loadTemplates"
          @size-change="search"
        />
      </div>
    </el-card>

    <!-- Excel 导入弹窗 -->
    <el-dialog v-model="importOpen" :title="t('qms.iqcItems.importDialogTitle')" width="520px" destroy-on-close>
      <el-alert
        type="info"
        :closable="false"
        class="mb-12"
        :title="t('qms.iqcItems.importAlert')"
      />
      <el-form label-width="100px">
        <el-form-item :label="t('qms.iqcItems.selectFile')">
          <input ref="importFileInput" type="file" accept=".xlsx" @change="onImportFileChange" />
        </el-form-item>
        <el-form-item :label="t('qms.iqcItems.overwritePolicy')">
          <el-checkbox v-model="importUpdateSupport">{{ t('qms.iqcItems.overwriteCheckbox') }}</el-checkbox>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="downloadIqcTemplateFile">{{ t('qms.iqcItems.downloadTemplate') }}</el-button>
        <el-button @click="importOpen = false">{{ t('qms.common.cancel') }}</el-button>
        <el-button type="primary" :loading="importing" @click="submitImport">{{ t('qms.iqcItems.startImport') }}</el-button>
      </template>
    </el-dialog>

    <!-- 新增/维护检验项弹窗 -->
    <el-dialog
      v-model="visible"
      :title="editing ? t('qms.iqcItems.editDialogTitle') : t('qms.iqcItems.createDialogTitle')"
      width="min(1400px, 95vw)"
      destroy-on-close
      :close-on-click-modal="false"
    >
      <el-form label-width="115px" @submit.prevent>
        <el-form-item :label="t('qms.iqcItems.itemCode')" required>
          <RemoteSelect
            v-if="!editing"
            v-model="form.itemCode"
            :fetcher="pageIqcItems"
            value-key="itemCode"
            :label-formatter="formatItemOption"
            :placeholder="t('qms.iqcItems.itemCodeSelectPlaceholder')"
            clearable
            style="width: 360px"
            @change="onSelectItemCode"
          />
          <el-input v-else v-model="form.itemCode" disabled style="width: 360px" />
        </el-form-item>
        <el-form-item v-if="form.itemName" :label="t('qms.iqcItems.materialName')">{{ form.itemName }}</el-form-item>
      </el-form>

      <div class="toolbar-row mb-8">
        <span style="font-weight: 600">{{ t('qms.iqcItems.detailsTitle') }}</span>
        <el-button type="primary" plain @click="addItem">{{ t('qms.iqcItems.addItem') }}</el-button>
      </div>

      <el-table :data="pagedFormItems" border>
        <el-table-column type="index" :label="t('qms.iqcItems.seq')" width="65" :index="formItemIndex" />
        <el-table-column :label="t('qms.iqcItems.category')" width="125">
          <template #default="{ row }">
            <el-select v-model="row.category" :placeholder="t('qms.iqcItems.selectCategory')" clearable>
              <el-option v-for="cat in categoryOptions" :key="cat.value" :label="cat.label" :value="cat.value" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column :label="t('qms.iqcItems.itemName')" min-width="150">
          <template #default="{ row }"><el-input v-model="row.itemName" :placeholder="t('qms.iqcItems.itemNamePlaceholder')" /></template>
        </el-table-column>
        <el-table-column :label="t('qms.iqcItems.standard')" min-width="230">
          <template #default="{ row }">
            <el-input v-model="row.standard" type="textarea" :autosize="{ minRows: 1, maxRows: 4 }" :placeholder="t('qms.iqcItems.standardPlaceholder')" />
          </template>
        </el-table-column>
        <el-table-column :label="t('qms.iqcItems.lowerLimit')" min-width="105">
          <template #default="{ row }"><el-input v-model="row.lowerLimit" :placeholder="t('qms.iqcItems.lowerLimitPlaceholder')" /></template>
        </el-table-column>
        <el-table-column :label="t('qms.iqcItems.upperLimit')" min-width="105">
          <template #default="{ row }"><el-input v-model="row.upperLimit" :placeholder="t('qms.iqcItems.upperLimitPlaceholder')" /></template>
        </el-table-column>
        <el-table-column :label="t('qms.iqcItems.fixedValue')" min-width="105">
          <template #default="{ row }"><el-input v-model="row.fixedValue" :placeholder="t('qms.iqcItems.fixedValuePlaceholder')" /></template>
        </el-table-column>
        <el-table-column :label="t('qms.iqcItems.method')" min-width="140">
          <template #default="{ row }"><el-input v-model="row.method" /></template>
        </el-table-column>
        <el-table-column :label="t('qms.iqcItems.tool')" min-width="120">
          <template #default="{ row }"><el-input v-model="row.tool" /></template>
        </el-table-column>
        <el-table-column :label="t('qms.iqcItems.suggestedSampleSize')" min-width="140">
          <template #default="{ row }"><el-input v-model="row.suggestedSampleSize" :placeholder="t('qms.iqcItems.suggestedSamplePlaceholder')" /></template>
        </el-table-column>
        <el-table-column :label="t('qms.common.actions')" width="165" align="center">
          <template #default="{ row }">
            <el-button link type="primary" :disabled="form.items.indexOf(row) === 0" @click="moveItem(row, -1)">{{ t('qms.iqcItems.moveUp') }}</el-button>
            <el-button link type="primary" :disabled="form.items.indexOf(row) === form.items.length - 1" @click="moveItem(row, 1)">{{ t('qms.iqcItems.moveDown') }}</el-button>
            <el-button link type="danger" @click="removeFormItem(row)">{{ t('qms.common.delete') }}</el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-bar">
        <el-pagination
          v-model:current-page="itemsPage.page"
          v-model:page-size="itemsPage.pageSize"
          :page-sizes="[10, 20, 50, 100]"
          :total="form.items.length"
          layout="total, sizes, prev, pager, next"
          @size-change="itemsPage.page = 1"
        />
      </div>

      <template #footer>
        <el-button @click="visible = false">{{ t('qms.common.cancel') }}</el-button>
        <el-button type="primary" :loading="saving" @click="save">{{ t('qms.common.save') }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { currentLocale } from '@/kernel/i18n'
import { RemoteSelect, sortNumeric } from '@/erp-kit'
import {
  deleteIqcTemplate,
  downloadIqcTemplateFile,
  getIqcTemplateByCode,
  importIqcTemplates,
  listIqcTemplates,
  pageIqcItems,
  saveIqcTemplate,
  type IqcInspectionTemplate,
  type IqcItemOption,
} from '@/modules/erp/qms/api'

const { t } = useI18n()

const categoryOptions = computed(() => [
  { value: '来料', label: t('qms.iqcItems.catIncoming') },
  { value: '外观', label: t('qms.iqcItems.catAppearance') },
  { value: '尺寸', label: t('qms.iqcItems.catDimension') },
  { value: '功能', label: t('qms.iqcItems.catFunction') },
])

function categoryLabel(cat?: string) {
  if (!cat) return '-'
  return categoryOptions.value.find((c) => c.value === cat)?.label || cat
}
const query = reactive({ itemCode: '' })
const page = reactive({ page: 1, pageSize: 10 })
const templates = ref<IqcInspectionTemplate[]>([])
const total = ref(0)
const loading = ref(false)
const saving = ref(false)
const visible = ref(false)
const editing = ref(false)

// Import dialog
const importOpen = ref(false)
const importing = ref(false)
const importUpdateSupport = ref(true)
const importFile = ref<File | null>(null)
const importFileInput = ref<HTMLInputElement | null>(null)

const form = reactive<IqcInspectionTemplate>({ itemCode: '', itemName: '', items: [] })
const itemsPage = reactive({ page: 1, pageSize: 10 })
const pagedFormItems = computed(() => {
  const start = (itemsPage.page - 1) * itemsPage.pageSize
  return form.items.slice(start, start + itemsPage.pageSize)
})

function formatDateTime(v?: string) {
  if (!v) return '-'
  const d = new Date(v)
  if (Number.isNaN(d.getTime())) return v
  return d.toLocaleString(currentLocale.value, { hour12: false })
}

async function loadTemplates() {
  loading.value = true
  try {
    const res = await listIqcTemplates({ ...query, ...page })
    templates.value = res.list || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

function formatItemOption(item: IqcItemOption) {
  return `${item.itemCode} - ${item.itemName}`
}

function search() {
  page.page = 1
  loadTemplates()
}

function resetQuery() {
  query.itemCode = ''
  search()
}

function onSelectItemCode(_code: string, item?: IqcItemOption) {
  form.itemName = item?.itemName || ''
}

function addItem() {
  form.items.push({
    category: '来料',
    itemName: '',
    standard: '',
    lowerLimit: '',
    upperLimit: '',
    fixedValue: '',
    method: '',
    tool: '',
    suggestedSampleSize: '',
    severity: 'MAJOR',
  })
  itemsPage.page = Math.ceil(form.items.length / itemsPage.pageSize)
}

function formItemIndex(index: number) {
  return (itemsPage.page - 1) * itemsPage.pageSize + index + 1
}

function moveItem(item: IqcInspectionTemplate['items'][number], offset: number) {
  const index = form.items.indexOf(item)
  const target = index + offset
  if (index < 0 || target < 0 || target >= form.items.length) return
  form.items.splice(index, 1)
  form.items.splice(target, 0, item)
}

function removeFormItem(item: IqcInspectionTemplate['items'][number]) {
  const index = form.items.indexOf(item)
  if (index >= 0) form.items.splice(index, 1)
  const maxPage = Math.max(1, Math.ceil(form.items.length / itemsPage.pageSize))
  if (itemsPage.page > maxPage) itemsPage.page = maxPage
}

function openCreate() {
  editing.value = false
  Object.assign(form, { itemCode: '', itemName: '', items: [] })
  addItem()
  visible.value = true
}

function openEdit(row: IqcInspectionTemplate) {
  editing.value = true
  itemsPage.page = 1
  Object.assign(form, {
    itemCode: row.itemCode,
    itemName: row.itemName || '',
    items: row.items.map((item) => ({ ...item })),
  })
  visible.value = true
}

async function save() {
  form.itemCode = form.itemCode.trim()
  if (!form.itemCode || !form.items.length) {
    ElMessage.warning(t('qms.iqcItems.msgItemCodeRequired'))
    return
  }
  const names = new Set<string>()
  for (const item of form.items) {
    item.itemName = item.itemName.trim()
    item.standard = item.standard.trim()
    if (!item.itemName || !item.standard) {
      ElMessage.warning(t('qms.iqcItems.msgNameStandardRequired'))
      return
    }
    const key = `${item.category || ''}\u0000${item.itemName}`
    if (names.has(key)) {
      ElMessage.warning(t('qms.iqcItems.msgDuplicateItem', { name: item.itemName }))
      return
    }
    names.add(key)
  }
  saving.value = true
  try {
    if (!editing.value) {
      const existing = await getIqcTemplateByCode(form.itemCode)
      if (existing) {
        ElMessage.warning(t('qms.iqcItems.msgExistingLoaded'))
        openEdit(existing)
        return
      }
    }
    await saveIqcTemplate({
      itemCode: form.itemCode,
      items: form.items.map((item) => ({ ...item })),
    })
    ElMessage.success(t('qms.iqcItems.msgSaved'))
    visible.value = false
    await loadTemplates()
  } finally {
    saving.value = false
  }
}

async function removeTemplate(row: IqcInspectionTemplate) {
  try {
    await ElMessageBox.confirm(t('qms.iqcItems.msgDeleteConfirm', { itemCode: row.itemCode }), t('qms.common.deleteConfirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  await deleteIqcTemplate(row.itemCode)
  ElMessage.success(t('qms.common.deleted'))
  if (templates.value.length === 1 && page.page > 1) page.page--
  await loadTemplates()
}

function onImportFileChange(e: Event) {
  const input = e.target as HTMLInputElement
  importFile.value = input.files?.[0] || null
}

async function submitImport() {
  if (!importFile.value) {
    ElMessage.warning(t('qms.iqcItems.msgSelectXlsx'))
    return
  }
  importing.value = true
  try {
    const res = await importIqcTemplates(importFile.value, importUpdateSupport.value)
    ElMessage.success(res?.message || t('qms.iqcItems.msgImportSuccess'))
    importOpen.value = false
    importFile.value = null
    if (importFileInput.value) importFileInput.value.value = ''
    search()
  } finally {
    importing.value = false
  }
}

onMounted(async () => {
  await loadTemplates()
})
</script>

<style scoped>
.qms-iqc-items-page {
  padding: 4px;
}
.mb-8 {
  margin-bottom: 8px;
}
.mb-12 {
  margin-bottom: 12px;
}
.toolbar-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.toolbar-left {
  display: flex;
  align-items: center;
  gap: 8px;
}
.pagination-bar {
  display: flex;
  justify-content: flex-end;
  margin-top: 12px;
}
.item-preview {
  margin: 12px 24px;
  width: calc(100% - 48px);
}
</style>
