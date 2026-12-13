<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { formatDateTime } from '@/utils/time'
import { createNotice, deleteNotice, listNotices, updateNotice, type NoticeItem } from '../api'

const { t } = useI18n()
const typeDict = useDict('notice_type')
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listNotices,
  { keyword: '', type: '' },
)

const dialogVisible = ref(false)
const detailVisible = ref(false)
const detailRow = ref<NoticeItem | null>(null)
const editingId = ref('')
const saving = ref(false)
const form = reactive({ title: '', type: 'notice', content: '', status: 1, version: 1 })

function openDialog(row?: NoticeItem) {
  editingId.value = row?.id || ''
  Object.assign(form, {
    title: row?.title || '',
    type: row?.type || 'notice',
    content: row?.content || '',
    status: row?.status ?? 1,
    version: row?.version ?? 1,
  })
  dialogVisible.value = true
}

function openDetail(row: NoticeItem) {
  detailRow.value = row
  detailVisible.value = true
}

async function submit() {
  saving.value = true
  try {
    if (editingId.value) {
      await updateNotice(editingId.value, form)
      ElMessage.success(t('notice.updated'))
    } else {
      await createNotice(form)
      ElMessage.success(t('notice.created'))
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function onDelete(row: NoticeItem) {
  try {
    await ElMessageBox.confirm(t('notice.deleteConfirm', { title: row.title }), t('common.confirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  await deleteNotice(row.id)
  ElMessage.success(t('common.deleted'))
  await load()
}

onMounted(load)
</script>

<template>
  <el-card shadow="never">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
      <el-form inline @submit.prevent="search">
        <el-form-item :label="t('notice.title')">
          <el-input v-model="query.keyword" :placeholder="t('notice.titlePlaceholder')" clearable />
        </el-form-item>
        <el-form-item :label="t('notice.type')">
          <el-select v-model="query.type" :placeholder="t('common.all')" clearable style="width: 130px">
            <el-option v-for="d in typeDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
      <el-button v-perm="'notice:add'" type="primary" @click="openDialog()">{{ t('notice.publish') }}</el-button>
    </div>

    <el-table :data="list" v-loading="loading" border stripe>
      <el-table-column :label="t('notice.title')" min-width="220">
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetail(row)">{{ row.title }}</el-link>
        </template>
      </el-table-column>
      <el-table-column :label="t('notice.type')" width="110">
        <template #default="{ row }"><DictTag code="notice_type" :value="row.type" /></template>
      </el-table-column>
      <el-table-column :label="t('common.status')" width="100">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">{{ row.status === 1 ? t('notice.published') : t('notice.draft') }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('common.createdAt')" width="180">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="200" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="openDetail(row)">{{ t('notice.view') }}</el-button>
          <el-button v-perm="'notice:edit'" link type="primary" @click="openDialog(row)">{{ t('common.edit') }}</el-button>
          <el-button v-perm="'notice:remove'" link type="danger" @click="onDelete(row)">{{ t('common.delete') }}</el-button>
        </template>
      </el-table-column>
    </el-table>

    <div class="flex justify-end mt-4">
      <el-pagination v-model:current-page="page" v-model:page-size="pageSize" :total="total" layout="total, prev, pager, next" @change="load" />
    </div>
  </el-card>

  <el-dialog v-model="dialogVisible" :title="editingId ? t('notice.editNotice') : t('notice.publish')" width="560px">
    <el-form :model="form" label-width="96px">
      <el-form-item :label="t('notice.title')" required><el-input v-model="form.title" /></el-form-item>
      <el-form-item :label="t('notice.type')">
        <el-select v-model="form.type" class="w-full">
          <el-option v-for="d in typeDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('notice.content')"><el-input v-model="form.content" type="textarea" :rows="5" /></el-form-item>
      <el-form-item :label="t('common.status')">
        <el-radio-group v-model="form.status">
          <el-radio :value="1">{{ t('notice.publishAction') }}</el-radio>
          <el-radio :value="0">{{ t('notice.draft') }}</el-radio>
        </el-radio-group>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="dialogVisible = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>

  <el-dialog v-model="detailVisible" :title="t('notice.detail')" width="600px" append-to-body>
    <template v-if="detailRow">
      <h3 class="text-base font-semibold text-slate-800">{{ detailRow.title }}</h3>
      <div class="flex items-center gap-2 mt-2">
        <DictTag code="notice_type" :value="detailRow.type" />
        <el-tag size="small" :type="detailRow.status === 1 ? 'success' : 'info'">
          {{ detailRow.status === 1 ? t('notice.published') : t('notice.draft') }}
        </el-tag>
        <span class="text-xs text-slate-400">{{ formatDateTime(detailRow.createdAt) }}</span>
      </div>
      <div class="mt-3 text-sm text-slate-700 leading-6 whitespace-pre-wrap">{{ detailRow.content || t('notice.noContent') }}</div>
    </template>
    <template #footer>
      <el-button @click="detailVisible = false">{{ t('notice.close') }}</el-button>
    </template>
  </el-dialog>
</template>
