<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useTable } from '@/kernel/composables/useTable'
import { formatDateTimeMs } from '@/utils/time'
import { listLoginLogs, listOperLogs } from '../../api/log'

const { t } = useI18n()
const tab = ref<'login' | 'oper'>('oper')

const loginTbl = useTable(listLoginLogs, { username: '' })
const operTbl = useTable(listOperLogs, { keyword: '' })

onMounted(() => {
  operTbl.load()
  loginTbl.load()
})
</script>

<template>
  <el-card shadow="never">
    <el-tabs v-model="tab">
      <el-tab-pane :label="t('system.log.operLog')" name="oper">
        <div class="flex gap-2 mb-3">
          <el-input v-model="operTbl.query.keyword" :placeholder="t('system.log.operKeywordPlaceholder')" clearable style="width: 240px" @keyup.enter="operTbl.search()" />
          <el-button type="primary" @click="operTbl.search()">{{ t('common.search') }}</el-button>
        </div>
        <el-table :data="operTbl.list.value" v-loading="operTbl.loading.value" border stripe>
          <el-table-column prop="title" :label="t('system.log.module')" width="160" />
          <el-table-column :label="t('system.log.type')" width="100">
            <template #default="{ row }"><DictTag code="sys_oper_type" :value="row.opType" /></template>
          </el-table-column>
          <el-table-column prop="username" :label="t('system.log.operator')" width="120" />
          <el-table-column prop="method" :label="t('system.log.method')" width="85" />
          <el-table-column prop="path" :label="t('system.log.path')" min-width="180" />
          <el-table-column prop="ip" :label="t('system.log.ip')" width="130" />
          <el-table-column prop="costMs" :label="t('system.log.costMs')" width="100" />
          <el-table-column :label="t('system.log.result')" width="90">
            <template #default="{ row }">
              <el-tag size="small" :type="row.status === 1 ? 'success' : 'danger'">{{ row.status === 1 ? t('common.success') : t('common.failed') }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('system.log.time')" width="190">
            <template #default="{ row }">{{ formatDateTimeMs(row.createdAt) }}</template>
          </el-table-column>
        </el-table>
        <div class="flex justify-end mt-3">
          <el-pagination v-model:current-page="operTbl.page.value" v-model:page-size="operTbl.pageSize.value" :total="operTbl.total.value" layout="total, prev, pager, next" @change="operTbl.load()" />
        </div>
      </el-tab-pane>

      <el-tab-pane :label="t('system.log.loginLog')" name="login">
        <div class="flex gap-2 mb-3">
          <el-input v-model="loginTbl.query.username" :placeholder="t('system.log.usernamePlaceholder')" clearable style="width: 220px" @keyup.enter="loginTbl.search()" />
          <el-button type="primary" @click="loginTbl.search()">{{ t('common.search') }}</el-button>
        </div>
        <el-table :data="loginTbl.list.value" v-loading="loginTbl.loading.value" border stripe>
          <el-table-column prop="username" :label="t('system.log.username')" width="140" />
          <el-table-column prop="ip" :label="t('system.log.loginIp')" width="140" />
          <el-table-column :label="t('system.log.result')" width="90">
            <template #default="{ row }">
              <el-tag size="small" :type="row.status === 1 ? 'success' : 'danger'">{{ row.status === 1 ? t('common.success') : t('common.failed') }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="msg" :label="t('system.log.message')" width="220" />
          <el-table-column prop="userAgent" :label="t('system.log.client')" show-overflow-tooltip />
          <el-table-column :label="t('system.log.loginAt')" width="190">
            <template #default="{ row }">{{ formatDateTimeMs(row.loginAt) }}</template>
          </el-table-column>
        </el-table>
        <div class="flex justify-end mt-3">
          <el-pagination v-model:current-page="loginTbl.page.value" v-model:page-size="loginTbl.pageSize.value" :total="loginTbl.total.value" layout="total, prev, pager, next" @change="loginTbl.load()" />
        </div>
      </el-tab-pane>
    </el-tabs>
  </el-card>
</template>
