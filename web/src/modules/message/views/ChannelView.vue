<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
import { formatDateTime } from '@/utils/time'
import {
  createChannel,
  deleteChannel,
  listChannels,
  testChannel,
  updateChannel,
  type ChannelConfig,
} from '../api'

const { t } = useI18n()
const channelTypeDict = useDict('msg_channel_type')
const levelDict = useDict('msg_level')
const categoryDict = useDict('msg_category')

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listChannels,
  { keyword: '', channelType: '' },
)

const listColumnDefs: ColumnDef[] = [
  { key: 'name', label: t('message.channel.name'), locked: true },
  { key: 'channelType', label: t('message.channel.channelType') },
  { key: 'minLevel', label: t('message.channel.minLevel') },
  { key: 'categories', label: t('message.channel.categories') },
  { key: 'status', label: t('common.status') },
  { key: 'createdAt', label: t('common.createdAt') },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('message.channel.list', listColumnDefs)

const dialogVisible = ref(false)
const editingId = ref('')
const saving = ref(false)
const testingId = ref('')

const form = reactive({
  name: '',
  channelType: 'wecom',
  webhookUrl: '',
  secret: '',
  smtpHost: '',
  smtpPort: 587,
  smtpUser: '',
  smtpPass: '',
  smtpFrom: '',
  minLevel: 'warn',
  categories: [] as string[],
  status: 1,
  remark: '',
})

function openDialog(row?: ChannelConfig) {
  editingId.value = row?.id || ''
  Object.assign(form, {
    name: row?.name || '',
    channelType: row?.channelType || 'wecom',
    webhookUrl: row?.webhookUrl || '',
    secret: '',
    smtpHost: row?.smtpHost || '',
    smtpPort: row?.smtpPort || 587,
    smtpUser: row?.smtpUser || '',
    smtpPass: '',
    smtpFrom: row?.smtpFrom || '',
    minLevel: row?.minLevel || 'warn',
    categories: row?.categories ? [...row.categories] : [],
    status: row?.status ?? 1,
    remark: row?.remark || '',
  })
  dialogVisible.value = true
}

async function submit() {
  saving.value = true
  try {
    if (editingId.value) {
      await updateChannel(editingId.value, form)
      ElMessage.success(t('message.channel.updated'))
    } else {
      await createChannel(form)
      ElMessage.success(t('message.channel.created'))
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function onTest(row: ChannelConfig) {
  testingId.value = row.id
  try {
    await testChannel(row.id)
    ElMessage.success(t('message.channel.testSuccess'))
  } finally {
    testingId.value = ''
  }
}

async function onDelete(row: ChannelConfig) {
  try {
    await ElMessageBox.confirm(
      t('message.channel.deleteConfirm', { name: row.name }),
      t('common.confirmTitle'),
      { type: 'warning' },
    )
  } catch {
    return
  }
  await deleteChannel(row.id)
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
        <el-form-item :label="t('message.channel.name')">
          <el-input v-model="query.keyword" :placeholder="t('message.channel.namePlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('message.channel.channelType')">
          <el-select v-model="query.channelType" :placeholder="t('common.all')" clearable style="width: 140px">
            <el-option v-for="d in channelTypeDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'message:channel:manage'" type="primary" :icon="Plus" @click="openDialog()">
        {{ t('message.channel.add') }}
      </el-button>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isColVisible('name')" prop="name" :label="t('message.channel.name')" min-width="180" show-overflow-tooltip />
      <el-table-column v-if="isColVisible('channelType')" :label="t('message.channel.channelType')" width="120">
        <template #default="{ row }">
          <DictTag code="msg_channel_type" :value="row.channelType" />
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('minLevel')" :label="t('message.channel.minLevel')" width="120">
        <template #default="{ row }">
          <DictTag code="msg_level" :value="row.minLevel" />
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('categories')" :label="t('message.channel.categories')" min-width="200">
        <template #default="{ row }">
          <span v-if="!row.categories || row.categories.length === 0" class="text-xs text-slate-400">
            {{ t('message.channel.allCategories') }}
          </span>
          <div v-else class="flex flex-wrap gap-1">
            <DictTag v-for="cat in row.categories" :key="cat" code="msg_category" :value="cat" />
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('status')" :label="t('common.status')" width="96">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">
            {{ row.status === 1 ? t('message.channel.enabled') : t('message.channel.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('createdAt')" :label="t('common.createdAt')" width="175">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="210" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button
              v-perm="'message:channel:manage'"
              link
              type="success"
              :loading="testingId === row.id"
              @click="onTest(row)"
            >
              {{ t('message.channel.sendTest') }}
            </el-button>
            <el-button v-perm="'message:channel:manage'" link type="primary" @click="openDialog(row)">
              {{ t('common.edit') }}
            </el-button>
            <el-button v-perm="'message:channel:manage'" link type="danger" @click="onDelete(row)">
              {{ t('common.delete') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog
        v-model="dialogVisible"
        :title="editingId ? t('message.channel.edit') : t('message.channel.add')"
        width="580px"
      >
        <el-form :model="form" label-width="110px">
          <el-form-item :label="t('message.channel.name')" required>
            <el-input v-model="form.name" />
          </el-form-item>
          <el-form-item :label="t('message.channel.channelType')" required>
            <el-select v-model="form.channelType" class="w-full">
              <el-option v-for="d in channelTypeDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
            </el-select>
          </el-form-item>

          <template v-if="form.channelType !== 'smtp'">
            <el-form-item :label="t('message.channel.webhookUrl')" required>
              <el-input v-model="form.webhookUrl" placeholder="https://..." />
            </el-form-item>
            <el-form-item v-if="form.channelType === 'dingtalk'" :label="t('message.channel.secret')">
              <el-input
                v-model="form.secret"
                type="password"
                show-password
                :placeholder="t('message.channel.secretPlaceholder')"
              />
            </el-form-item>
          </template>

          <template v-else>
            <el-form-item :label="t('message.channel.smtpHost')" required>
              <el-input v-model="form.smtpHost" placeholder="smtp.example.com" />
            </el-form-item>
            <el-form-item :label="t('message.channel.smtpPort')">
              <el-input-number v-model="form.smtpPort" :min="1" :max="65535" />
            </el-form-item>
            <el-form-item :label="t('message.channel.smtpUser')">
              <el-input v-model="form.smtpUser" />
            </el-form-item>
            <el-form-item :label="t('message.channel.smtpPass')">
              <el-input
                v-model="form.smtpPass"
                type="password"
                show-password
                :placeholder="t('message.channel.smtpPassPlaceholder')"
              />
            </el-form-item>
            <el-form-item :label="t('message.channel.smtpFrom')">
              <el-input v-model="form.smtpFrom" />
            </el-form-item>
          </template>

          <el-form-item :label="t('message.channel.minLevel')">
            <el-select v-model="form.minLevel" class="w-full">
              <el-option v-for="d in levelDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('message.channel.categories')">
            <el-select
              v-model="form.categories"
              multiple
              clearable
              class="w-full"
              :placeholder="t('message.channel.categoriesPlaceholder')"
            >
              <el-option v-for="d in categoryDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('common.status')">
            <el-radio-group v-model="form.status">
              <el-radio :value="1">{{ t('message.channel.enabled') }}</el-radio>
              <el-radio :value="0">{{ t('message.channel.disabled') }}</el-radio>
            </el-radio-group>
          </el-form-item>
          <el-form-item :label="t('message.channel.remark')">
            <el-input v-model="form.remark" type="textarea" :rows="2" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="dialogVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
