<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { api } from '@/api'
import { useAuthStore } from '@/stores/auth'

const router = useRouter()
const authStore = useAuthStore()
const loading = ref(false)

const form = reactive({
  tenantCode: authStore.tenantCode || 'demo',
  username: 'admin',
  password: 'admin123'
})

async function handleLogin() {
  if (!form.username || !form.password) {
    ElMessage.warning('请输入账号和密码')
    return
  }
  loading.value = true
  try {
    const res = await api.login(form)
    authStore.setSession(res)
    ElMessage.success('登录成功')
    router.push('/dashboard')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="min-h-screen flex items-center justify-center bg-gradient-to-br from-slate-900 via-blue-950 to-slate-900 p-4">
    <div class="w-full max-w-md bg-white rounded-xl shadow-2xl p-8">
      <div class="text-center mb-6">
        <div class="w-12 h-12 rounded-xl bg-blue-600 text-white font-bold text-xl flex items-center justify-center mx-auto mb-3">
          ERP
        </div>
        <h1 class="text-xl font-bold text-slate-800">通用型多租户供应链 ERP</h1>
        <p class="text-xs text-slate-400 mt-1">围绕真实物料流转 · PostgreSQL 18 驱动</p>
      </div>

      <el-form :model="form" label-position="top" size="default" @keyup.enter="handleLogin">
        <el-form-item label="企业编码（租户标识）">
          <el-input v-model="form.tenantCode" placeholder="默认演示租户: demo" />
        </el-form-item>
        <el-form-item label="登录账号">
          <el-input v-model="form.username" placeholder="默认: admin" />
        </el-form-item>
        <el-form-item label="登录密码">
          <el-input v-model="form.password" type="password" show-password placeholder="默认: admin123" />
        </el-form-item>
        <el-button type="primary" class="w-full mt-2" :loading="loading" @click="handleLogin">
          登录系统
        </el-button>
      </el-form>
    </div>
  </div>
</template>
