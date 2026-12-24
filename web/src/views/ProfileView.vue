<script setup lang="ts">
import { reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { request } from '@/kernel/http'
import { useAuthStore } from '@/kernel/stores/auth'
import { useDict } from '@/kernel/composables/useDict'
import { resolveDictLabel } from '@/kernel/i18n'
import { appPath } from '@/utils/base'

const { t } = useI18n()
const auth = useAuthStore()
const genderOptions = useDict('sys_user_gender')

const savingProfile = ref(false)
const profile = reactive({
  nickname: auth.user?.nickname || '',
  email: auth.user?.email || '',
  phone: auth.user?.phone || '',
  gender: auth.user?.gender || 'unknown',
})

const savingPwd = ref(false)
const pwdForm = reactive({
  oldPassword: '',
  newPassword: '',
  confirmPassword: '',
})

async function saveProfile() {
  savingProfile.value = true
  try {
    await request({ url: '/system/profile', method: 'PUT', data: profile })
    await auth.fetchMe()
    ElMessage.success(t('profile.profileUpdated'))
  } finally {
    savingProfile.value = false
  }
}

async function savePassword() {
  if (!pwdForm.oldPassword || !pwdForm.newPassword) {
    ElMessage.warning(t('profile.passwordRequired'))
    return
  }
  if (pwdForm.newPassword !== pwdForm.confirmPassword) {
    ElMessage.warning(t('profile.passwordMismatch'))
    return
  }
  savingPwd.value = true
  try {
    await request({
      url: '/system/profile/password',
      method: 'PUT',
      data: { oldPassword: pwdForm.oldPassword, newPassword: pwdForm.newPassword },
    })
    ElMessage.success(t('profile.passwordChanged'))
    const loginPath = auth.getLoginPath()
    auth.clearSession()
    window.location.href = appPath(loginPath)
  } finally {
    savingPwd.value = false
  }
}
</script>

<template>
  <div class="grid grid-cols-1 lg:grid-cols-2 gap-4">
    <el-card shadow="never" :header="t('profile.basicInfo')">
      <el-form :model="profile" label-width="110px">
        <el-form-item :label="t('profile.username')">
          <el-input :model-value="auth.user?.username" disabled />
        </el-form-item>
        <el-form-item :label="t('profile.nickname')">
          <el-input v-model="profile.nickname" />
        </el-form-item>
        <el-form-item :label="t('profile.email')">
          <el-input v-model="profile.email" />
        </el-form-item>
        <el-form-item :label="t('profile.phone')">
          <el-input v-model="profile.phone" />
        </el-form-item>
        <el-form-item :label="t('profile.gender')">
          <el-select v-model="profile.gender" class="w-full">
            <el-option v-for="d in genderOptions" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="savingProfile" @click="saveProfile">{{ t('profile.saveProfile') }}</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never" :header="t('profile.changePassword')">
      <el-form :model="pwdForm" label-width="130px">
        <el-form-item :label="t('profile.oldPassword')">
          <el-input v-model="pwdForm.oldPassword" type="password" show-password />
        </el-form-item>
        <el-form-item :label="t('profile.newPassword')">
          <el-input v-model="pwdForm.newPassword" type="password" show-password />
        </el-form-item>
        <el-form-item :label="t('profile.confirmPassword')">
          <el-input v-model="pwdForm.confirmPassword" type="password" show-password />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="savingPwd" @click="savePassword">{{ t('profile.updatePassword') }}</el-button>
        </el-form-item>
      </el-form>
    </el-card>
  </div>
</template>
