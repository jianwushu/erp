<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { AuditColumns, ListPageLayout, useColumnConfig, type ColumnDef } from '@/kit'
import { formatDateTime } from '@/utils/time'
import { createNotice, deleteNotice, listNotices, updateNotice, type NoticeItem } from '@/modules/system/api/notice'

const { t } = useI18n()
const typeDict = useDict('notice_type')
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listNotices,
  { keyword: '', type: '' },
)

const listColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'title', label: t('system.notice.title'), locked: true },
  { key: 'type', label: t('system.notice.type') },
  { key: 'status', label: t('common.status') },
  { key: 'createdBy', label: t('common.createdBy'), defaultVisible: false },
  { key: 'createdAt', label: t('common.createdAt'), defaultVisible: false },
  { key: 'updatedBy', label: t('common.updatedBy'), defaultVisible: false },
  { key: 'updatedAt', label: t('common.updatedAt'), defaultVisible: false },
]))

const {
  visibleKeys: listVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('notice.notice.list', listColumnDefs)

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
      ElMessage.success(t('system.notice.updated'))
    } else {
      await createNotice(form)
      ElMessage.success(t('system.notice.created'))
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function onDelete(row: NoticeItem) {
  try {
    await ElMessageBox.confirm(t('system.notice.deleteConfirm', { title: row.title }), t('common.confirmTitle'), { type: 'warning' })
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
      <el-form :inline="true" @submit.prevent="search">
        <el-form-item :label="t('system.notice.title')">
          <el-input v-model="query.keyword" :placeholder="t('system.notice.titlePlaceholder')" clearable style="width: 220px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('system.notice.type')">
          <el-select v-model="query.type" :placeholder="t('common.all')" clearable style="width: 130px">
            <el-option v-for="d in typeDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'notice:add'" type="primary" :icon="Plus" @click="openDialog()">{{ t('system.notice.publish') }}</el-button>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isColVisible('title')" prop="title" :label="t('system.notice.title')" min-width="240" show-overflow-tooltip sortable>
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetail(row)">{{ row.title }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('type')" prop="type" :label="t('system.notice.type')" min-width="120" sortable>
        <template #default="{ row }"><DictTag code="notice_type" :value="row.type" /></template>
      </el-table-column>
      <el-table-column v-if="isColVisible('status')" prop="status" :label="t('common.status')" width="100" sortable>
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">{{ row.status === 1 ? t('system.notice.published') : t('system.notice.draft') }}</el-tag>
        </template>
      </el-table-column>
      <AuditColumns :is-visible="isColVisible" />
      <el-table-column :label="t('common.actions')" width="180" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button link type="primary" @click="openDetail(row)">{{ t('system.notice.view') }}</el-button>
            <el-button v-perm="'notice:edit'" link type="primary" @click="openDialog(row)">{{ t('common.edit') }}</el-button>
            <el-button v-perm="'notice:remove'" link type="danger" @click="onDelete(row)">{{ t('common.delete') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="editingId ? t('system.notice.editNotice') : t('system.notice.publish')" width="560px">
        <el-form :model="form" label-width="96px">
          <el-form-item :label="t('system.notice.title')" required><el-input v-model="form.title" /></el-form-item>
          <el-form-item :label="t('system.notice.type')">
            <el-select v-model="form.type" class="w-full">
              <el-option v-for="d in typeDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('system.notice.content')"><el-input v-model="form.content" type="textarea" :rows="5" /></el-form-item>
          <el-form-item :label="t('common.status')">
            <el-radio-group v-model="form.status">
              <el-radio :value="1">{{ t('system.notice.publishAction') }}</el-radio>
              <el-radio :value="0">{{ t('system.notice.draft') }}</el-radio>
            </el-radio-group>
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="dialogVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
        </template>
      </el-dialog>

      <el-dialog v-model="detailVisible" :title="t('system.notice.detail')" width="600px" append-to-body>
        <template v-if="detailRow">
          <h3 class="text-base font-semibold text-slate-800">{{ detailRow.title }}</h3>
          <div class="flex items-center gap-2 mt-2">
            <DictTag code="notice_type" :value="detailRow.type" />
            <el-tag size="small" :type="detailRow.status === 1 ? 'success' : 'info'">
              {{ detailRow.status === 1 ? t('system.notice.published') : t('system.notice.draft') }}
            </el-tag>
            <span class="text-xs text-slate-400">{{ formatDateTime(detailRow.createdAt) }}</span>
          </div>
          <div class="mt-3 text-sm text-slate-700 leading-6 whitespace-pre-wrap">{{ detailRow.content || t('system.notice.noContent') }}</div>
        </template>
        <template #footer>
          <el-button @click="detailVisible = false">{{ t('system.notice.close') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
