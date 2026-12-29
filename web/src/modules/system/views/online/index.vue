<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/kit'
import { formatDateTime } from '@/utils/time'
import { forceLogout, listOnline, type OnlineSession } from '../../api/online'

const { t } = useI18n()
const loading = ref(false)
const list = ref<OnlineSession[]>([])
const username = ref('')

const listColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'username', label: t('system.online.username'), locked: true },
  { key: 'nickname', label: t('system.online.nickname') },
  { key: 'deptName', label: t('system.online.dept') },
  { key: 'ip', label: t('system.online.loginIp') },
  { key: 'loginAt', label: t('system.online.loginAt') },
  { key: 'userAgent', label: t('system.online.client') },
]))

const {
  visibleKeys: listVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('system.online.list', listColumnDefs)

async function load() {
  loading.value = true
  try {
    list.value = (await listOnline({ username: username.value })) || []
  } finally {
    loading.value = false
  }
}

function reset() {
  username.value = ''
  load()
}

async function onForce(row: OnlineSession) {
  try {
    await ElMessageBox.confirm(t('system.online.forceConfirm', { name: row.username }), t('system.online.forceTitle'), { type: 'warning' })
  } catch {
    return
  }
  await forceLogout(row.sessionId)
  ElMessage.success(t('system.online.forced'))
  await load()
}

onMounted(load)
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    :loading="loading"
    :columns="listColumnDefs"
    @refresh="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="load">
        <el-form-item :label="t('system.online.username')">
          <el-input v-model="username" :placeholder="t('system.online.usernamePlaceholder')" clearable style="width: 220px" @keyup.enter="load" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isColVisible('username')" prop="username" :label="t('system.online.username')" min-width="140" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('nickname')" prop="nickname" :label="t('system.online.nickname')" min-width="140" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('deptName')" prop="deptName" :label="t('system.online.dept')" min-width="140" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('ip')" prop="ip" :label="t('system.online.loginIp')" width="140" sortable />
      <el-table-column v-if="isColVisible('loginAt')" prop="loginAt" :label="t('system.online.loginAt')" width="180" sortable>
        <template #default="{ row }">{{ formatDateTime(row.loginAt) }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('userAgent')" prop="userAgent" :label="t('system.online.client')" min-width="220" show-overflow-tooltip sortable />
      <el-table-column :label="t('common.actions')" width="120" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-perm="'system:online:forceLogout'" link type="danger" @click="onForce(row)">{{ t('system.online.forceLogout') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>
  </ListPageLayout>
</template>
