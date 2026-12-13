<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { formatDateTime } from '@/utils/time'
import { forceLogout, listOnline, type OnlineSession } from '../../api/online'

const { t } = useI18n()
const loading = ref(false)
const list = ref<OnlineSession[]>([])
const username = ref('')

async function load() {
  loading.value = true
  try {
    list.value = (await listOnline({ username: username.value })) || []
  } finally {
    loading.value = false
  }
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
  <el-card shadow="never">
    <div class="flex items-center gap-2 mb-4">
      <el-input v-model="username" :placeholder="t('system.online.usernamePlaceholder')" clearable style="width: 220px" @keyup.enter="load" />
      <el-button type="primary" @click="load">{{ t('common.refresh') }}</el-button>
    </div>

    <el-table :data="list" v-loading="loading" border stripe>
      <el-table-column prop="username" :label="t('system.online.username')" width="140" />
      <el-table-column prop="nickname" :label="t('system.online.nickname')" width="140" />
      <el-table-column prop="deptName" :label="t('system.online.dept')" width="140" />
      <el-table-column prop="ip" :label="t('system.online.loginIp')" width="140" />
      <el-table-column :label="t('system.online.loginAt')" width="180">
        <template #default="{ row }">{{ formatDateTime(row.loginAt) }}</template>
      </el-table-column>
      <el-table-column prop="userAgent" :label="t('system.online.client')" show-overflow-tooltip />
      <el-table-column :label="t('common.actions')" width="120" fixed="right">
        <template #default="{ row }">
          <el-button v-perm="'system:online:forceLogout'" link type="danger" @click="onForce(row)">{{ t('system.online.forceLogout') }}</el-button>
        </template>
      </el-table-column>
    </el-table>
  </el-card>
</template>
