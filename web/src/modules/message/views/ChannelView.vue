<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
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
  <el-card shadow="never">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
      <el-form inline @submit.prevent="search">
        <el-form-item :label="t('message.channel.name')">
          <el-input v-model="query.keyword" :placeholder="t('message.channel.namePlaceholder')" clearable />
        </el-form-item>
        <el-form-item :label="t('message.channel.channelType')">
          <el-select v-model="query.channelType" :placeholder="t('common.all')" clearable style="width: 140px">
            <el-option v-for="d in channelTypeDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>

      <el-button v-perm="'message:channel:manage'" type="primary" @click="openDialog()">
        {{ t('message.channel.add') }}
      </el-button>
    </div>

    <el-table :data="list" v-loading="loading" border stripe>
      <el-table-column prop="name" :label="t('message.channel.name')" min-width="160" />
      <el-table-column :label="t('message.channel.channelType')" width="120">
        <template #default="{ row }">
          <DictTag code="msg_channel_type" :value="row.channelType" />
        </template>
      </el-table-column>
      <el-table-column :label="t('message.channel.minLevel')" width="120">
        <template #default="{ row }">
          <DictTag code="msg_level" :value="row.minLevel" />
        </template>
      </el-table-column>
      <el-table-column :label="t('message.channel.categories')" min-width="180">
        <template #default="{ row }">
          <span v-if="!row.categories || row.categories.length === 0" class="text-xs text-slate-400">
            {{ t('message.channel.allCategories') }}
          </span>
          <div v-else class="flex flex-wrap gap-1">
            <DictTag v-for="cat in row.categories" :key="cat" code="msg_category" :value="cat" />
          </div>
        </template>
      </el-table-column>
      <el-table-column :label="t('common.status')" width="96">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">
            {{ row.status === 1 ? t('message.channel.enabled') : t('message.channel.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('common.createdAt')" width="175">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="220" fixed="right">
        <template #default="{ row }">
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
