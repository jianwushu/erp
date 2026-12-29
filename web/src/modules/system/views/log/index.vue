<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useTable } from '@/kernel/composables/useTable'
import { ListPageLayout, sortNumeric, useColumnConfig, type ColumnDef } from '@/kit'
import { formatDateTimeMs } from '@/utils/time'
import { listLoginLogs, listOperLogs } from '../../api/log'

const { t } = useI18n()
const tab = ref<'login' | 'oper'>('oper')

const loginTbl = useTable(listLoginLogs, { username: '' })
const operTbl = useTable(listOperLogs, { keyword: '' })

const operColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'title', label: t('system.log.module'), locked: true },
  { key: 'opType', label: t('system.log.type') },
  { key: 'username', label: t('system.log.operator') },
  { key: 'method', label: t('system.log.method') },
  { key: 'path', label: t('system.log.path') },
  { key: 'ip', label: t('system.log.ip') },
  { key: 'costMs', label: t('system.log.costMs') },
  { key: 'status', label: t('system.log.result') },
  { key: 'createdAt', label: t('system.log.time') },
]))

const loginColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'username', label: t('system.log.username'), locked: true },
  { key: 'ip', label: t('system.log.loginIp') },
  { key: 'status', label: t('system.log.result') },
  { key: 'msg', label: t('system.log.message') },
  { key: 'userAgent', label: t('system.log.client') },
  { key: 'loginAt', label: t('system.log.loginAt') },
]))

const {
  visibleKeys: operVisibleKeys,
  isVisible: isOperColVisible,
  resetColumns: resetOperColumns,
} = useColumnConfig('system.oper_log.list', operColumnDefs)

const {
  visibleKeys: loginVisibleKeys,
  isVisible: isLoginColVisible,
  resetColumns: resetLoginColumns,
} = useColumnConfig('system.login_log.list', loginColumnDefs)

const activeColumns = computed(() => (tab.value === 'oper' ? operColumnDefs.value : loginColumnDefs.value))
const activeVisibleKeys = computed({
  get: () => (tab.value === 'oper' ? operVisibleKeys.value : loginVisibleKeys.value),
  set: (val: string[]) => {
    if (tab.value === 'oper') operVisibleKeys.value = val
    else loginVisibleKeys.value = val
  },
})
const activeLoading = computed(() => (tab.value === 'oper' ? operTbl.loading.value : loginTbl.loading.value))
const activeTotal = computed(() => (tab.value === 'oper' ? operTbl.total.value : loginTbl.total.value))
const activePage = computed({
  get: () => (tab.value === 'oper' ? operTbl.page.value : loginTbl.page.value),
  set: (val: number) => {
    if (tab.value === 'oper') operTbl.page.value = val
    else loginTbl.page.value = val
  },
})
const activePageSize = computed({
  get: () => (tab.value === 'oper' ? operTbl.pageSize.value : loginTbl.pageSize.value),
  set: (val: number) => {
    if (tab.value === 'oper') operTbl.pageSize.value = val
    else loginTbl.pageSize.value = val
  },
})

function onRefresh() {
  if (tab.value === 'oper') operTbl.load()
  else loginTbl.load()
}

function onResetColumns() {
  if (tab.value === 'oper') resetOperColumns()
  else resetLoginColumns()
}

onMounted(() => {
  operTbl.load()
  loginTbl.load()
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="activeVisibleKeys"
    v-model:page="activePage"
    v-model:page-size="activePageSize"
    :loading="activeLoading"
    :columns="activeColumns"
    :total="activeTotal"
    @refresh="onRefresh"
    @page-change="onRefresh"
    @reset-columns="onResetColumns"
  >
    <template #search>
      <el-form v-if="tab === 'oper'" :inline="true" @submit.prevent="operTbl.search()">
        <el-form-item :label="t('system.log.module')">
          <el-input v-model="operTbl.query.keyword" :placeholder="t('system.log.operKeywordPlaceholder')" clearable style="width: 240px" @keyup.enter="operTbl.search()" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="operTbl.reset()">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
      <el-form v-else :inline="true" @submit.prevent="loginTbl.search()">
        <el-form-item :label="t('system.log.username')">
          <el-input v-model="loginTbl.query.username" :placeholder="t('system.log.usernamePlaceholder')" clearable style="width: 220px" @keyup.enter="loginTbl.search()" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="loginTbl.reset()">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #header>
      <el-tabs v-model="tab" class="log-tabs">
        <el-tab-pane :label="t('system.log.operLog')" name="oper" />
        <el-tab-pane :label="t('system.log.loginLog')" name="login" />
      </el-tabs>
    </template>

    <el-table v-if="tab === 'oper'" key="oper" :data="operTbl.list.value" v-loading="operTbl.loading.value" height="100%" border stripe>
      <el-table-column v-if="isOperColVisible('title')" prop="title" :label="t('system.log.module')" min-width="160" show-overflow-tooltip sortable />
      <el-table-column v-if="isOperColVisible('opType')" prop="opType" :label="t('system.log.type')" width="100" sortable>
        <template #default="{ row }"><DictTag code="sys_oper_type" :value="row.opType" /></template>
      </el-table-column>
      <el-table-column v-if="isOperColVisible('username')" prop="username" :label="t('system.log.operator')" width="120" show-overflow-tooltip sortable />
      <el-table-column v-if="isOperColVisible('method')" prop="method" :label="t('system.log.method')" width="85" sortable />
      <el-table-column v-if="isOperColVisible('path')" prop="path" :label="t('system.log.path')" min-width="200" show-overflow-tooltip sortable />
      <el-table-column v-if="isOperColVisible('ip')" prop="ip" :label="t('system.log.ip')" width="130" sortable />
      <el-table-column v-if="isOperColVisible('costMs')" prop="costMs" :label="t('system.log.costMs')" width="100" sortable :sort-method="sortNumeric('costMs')" />
      <el-table-column v-if="isOperColVisible('status')" prop="status" :label="t('system.log.result')" width="90" sortable>
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'danger'">{{ row.status === 1 ? t('common.success') : t('common.failed') }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isOperColVisible('createdAt')" prop="createdAt" :label="t('system.log.time')" width="190" sortable>
        <template #default="{ row }">{{ formatDateTimeMs(row.createdAt) }}</template>
      </el-table-column>
    </el-table>

    <el-table v-else key="login" :data="loginTbl.list.value" v-loading="loginTbl.loading.value" height="100%" border stripe>
      <el-table-column v-if="isLoginColVisible('username')" prop="username" :label="t('system.log.username')" min-width="140" show-overflow-tooltip sortable />
      <el-table-column v-if="isLoginColVisible('ip')" prop="ip" :label="t('system.log.loginIp')" width="140" sortable />
      <el-table-column v-if="isLoginColVisible('status')" prop="status" :label="t('system.log.result')" width="90" sortable>
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'danger'">{{ row.status === 1 ? t('common.success') : t('common.failed') }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isLoginColVisible('msg')" prop="msg" :label="t('system.log.message')" min-width="200" show-overflow-tooltip />
      <el-table-column v-if="isLoginColVisible('userAgent')" prop="userAgent" :label="t('system.log.client')" min-width="220" show-overflow-tooltip sortable />
      <el-table-column v-if="isLoginColVisible('loginAt')" prop="loginAt" :label="t('system.log.loginAt')" width="190" sortable>
        <template #default="{ row }">{{ formatDateTimeMs(row.loginAt) }}</template>
      </el-table-column>
    </el-table>
  </ListPageLayout>
</template>

<style scoped>
.log-tabs :deep(.el-tabs__header) {
  margin-bottom: 0;
}
</style>
