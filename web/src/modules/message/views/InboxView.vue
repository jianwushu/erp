<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { formatDateTime } from '@/utils/time'
import {
  deleteInbox,
  listInbox,
  markAllInboxRead,
  markInboxRead,
  type InboxMessage,
} from '../api'

const { t } = useI18n()
const router = useRouter()
const categoryDict = useDict('msg_category')
const levelDict = useDict('msg_level')

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listInbox,
  { category: '', level: '', isRead: '' },
)

const detailVisible = ref(false)
const detailRow = ref<InboxMessage | null>(null)

async function openDetail(row: InboxMessage) {
  detailRow.value = row
  detailVisible.value = true
  if (!row.isRead) {
    await markInboxRead(row.id)
    row.isRead = true
  }
}

async function onJump(row: InboxMessage) {
  if (!row.isRead) {
    await markInboxRead(row.id)
    row.isRead = true
  }
  detailVisible.value = false
  if (row.actionUrl) {
    router.push(row.actionUrl)
  }
}

async function onMarkRead(row: InboxMessage) {
  await markInboxRead(row.id)
  row.isRead = true
  ElMessage.success(t('message.inbox.markedRead'))
}

async function onMarkAllRead() {
  await markAllInboxRead()
  ElMessage.success(t('message.inbox.markedAllRead'))
  await load()
}

async function onDelete(row: InboxMessage) {
  try {
    await ElMessageBox.confirm(
      t('message.inbox.deleteConfirm', { title: row.title }),
      t('common.confirmTitle'),
      { type: 'warning' },
    )
  } catch {
    return
  }
  await deleteInbox(row.id)
  ElMessage.success(t('common.deleted'))
  await load()
}

onMounted(load)
</script>

<template>
  <el-card shadow="never">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
      <el-form inline @submit.prevent="search">
        <el-form-item :label="t('message.inbox.category')">
          <el-select v-model="query.category" :placeholder="t('common.all')" clearable style="width: 130px">
            <el-option v-for="d in categoryDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('message.inbox.level')">
          <el-select v-model="query.level" :placeholder="t('common.all')" clearable style="width: 120px">
            <el-option v-for="d in levelDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('message.inbox.readStatus')">
          <el-select v-model="query.isRead" :placeholder="t('common.all')" clearable style="width: 110px">
            <el-option :label="t('message.inbox.unread')" value="false" />
            <el-option :label="t('message.inbox.read')" value="true" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>

      <el-button type="primary" plain @click="onMarkAllRead">
        {{ t('message.inbox.markAllRead') }}
      </el-button>
    </div>

    <el-table :data="list" v-loading="loading" border stripe>
      <el-table-column :label="t('message.inbox.readStatus')" width="84">
        <template #default="{ row }">
          <el-tag size="small" :type="row.isRead ? 'info' : 'danger'">
            {{ row.isRead ? t('message.inbox.read') : t('message.inbox.unread') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('message.inbox.category')" width="110">
        <template #default="{ row }">
          <DictTag code="msg_category" :value="row.category" />
        </template>
      </el-table-column>
      <el-table-column :label="t('message.inbox.level')" width="96">
        <template #default="{ row }">
          <DictTag code="msg_level" :value="row.level" />
        </template>
      </el-table-column>
      <el-table-column :label="t('message.inbox.title')" min-width="220">
        <template #default="{ row }">
          <el-link
            type="primary"
            underline="never"
            :class="{ 'font-semibold': !row.isRead }"
            @click="openDetail(row)"
          >
            {{ row.title }}
          </el-link>
        </template>
      </el-table-column>
      <el-table-column :label="t('message.inbox.content')" min-width="240" show-overflow-tooltip>
        <template #default="{ row }">{{ row.content || '-' }}</template>
      </el-table-column>
      <el-table-column :label="t('common.createdAt')" width="175">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="210" fixed="right">
        <template #default="{ row }">
          <el-button v-if="row.actionUrl" link type="primary" @click="onJump(row)">
            {{ t('message.inbox.jump') }}
          </el-button>
          <el-button v-if="!row.isRead" link type="primary" @click="onMarkRead(row)">
            {{ t('message.inbox.markRead') }}
          </el-button>
          <el-button link type="danger" @click="onDelete(row)">
            {{ t('common.delete') }}
          </el-button>
        </template>
      </el-table-column>
    </el-table>

    <div class="flex justify-end mt-4">
      <el-pagination
        v-model:current-page="page"
        v-model:page-size="pageSize"
        :total="total"
        layout="total, prev, pager, next"
        @change="load"
      />
    </div>
  </el-card>

  <el-dialog v-model="detailVisible" :title="t('message.inbox.detail')" width="560px" append-to-body>
    <template v-if="detailRow">
      <h3 class="text-base font-semibold text-slate-800">{{ detailRow.title }}</h3>
      <div class="flex items-center gap-2 mt-2">
        <DictTag code="msg_category" :value="detailRow.category" />
        <DictTag code="msg_level" :value="detailRow.level" />
        <span class="text-xs text-slate-400">{{ formatDateTime(detailRow.createdAt) }}</span>
      </div>
      <div class="mt-3 text-sm text-slate-700 leading-6 whitespace-pre-wrap">
        {{ detailRow.content || t('message.inbox.noContent') }}
      </div>
    </template>
    <template #footer>
      <el-button v-if="detailRow?.actionUrl" type="primary" @click="onJump(detailRow)">
        {{ t('message.inbox.jump') }}
      </el-button>
      <el-button @click="detailVisible = false">{{ t('common.cancel') }}</el-button>
    </template>
  </el-dialog>
</template>
