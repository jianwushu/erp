<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { request } from '@/kernel/http'
import { resetDynamicRoutes } from '@/kernel/router'
import { useAuthStore } from '@/kernel/stores/auth'
import { currentLocale, LOCALE_LABELS, setLocale, supportedLocales } from '@/kernel/i18n'
import SlotMount from '@/kernel/components/SlotMount.vue'
import { overrides } from '@/overrides'
import { stripAppBase } from '@/utils/base'

const { t } = useI18n()
const router = useRouter()
const route = useRoute()
const auth = useAuthStore()

const loading = ref(false)
const captchaEnabled = ref(true)
const captchaImage = ref('')
const form = reactive({
  username: 'demo_admin',
  password: 'Admin@123',
  captchaId: '',
  captchaCode: '',
  extra: {} as Record<string, any>,
})

async function loadCaptcha() {
  try {
    const tenantCode = String(form.extra?.tenantCode || '').trim()
    const res = await request<{ enabled: boolean; captchaId?: string; image?: string }>({
      url: '/system/auth/captcha',
      method: 'GET',
      params: tenantCode ? { tenantCode } : undefined,
    })
    captchaEnabled.value = !!res?.enabled
    form.captchaId = res?.captchaId || ''
    captchaImage.value = res?.image || ''
    form.captchaCode = ''
  } catch {
    // 瞬时失败保留验证码区域并允许点击重试，不直接隐藏
    captchaImage.value = ''
  }
}

// 租户选择变化后按租户配置刷新验证码开关
watch(
  () => form.extra?.tenantCode,
  () => {
    void loadCaptcha()
  },
)

async function onSubmit() {
  if (!form.username || !form.password) return
  loading.value = true
  try {
    await auth.login({ ...form })
    const rawRedirect = typeof route.query.redirect === 'string' ? route.query.redirect : ''
    const normalized = rawRedirect ? stripAppBase(rawRedirect) : ''
    const redirect = normalized.startsWith('/') && !normalized.startsWith('//') ? normalized : '/dashboard'
    resetDynamicRoutes()
    router.replace(redirect)
  } catch {
    if (captchaEnabled.value) {
      await loadCaptcha()
    }
  } finally {
    loading.value = false
  }
}

onMounted(loadCaptcha)
</script>

<template>
  <div class="min-h-screen flex items-center justify-center bg-gradient-to-br from-slate-900 via-slate-800 to-slate-900 p-4">
    <div class="w-full max-w-md bg-white rounded-xl shadow-2xl p-8 relative">
      <div v-if="supportedLocales.length > 1" class="absolute top-4 right-4">
        <el-dropdown @command="setLocale">
          <el-button text size="small">{{ LOCALE_LABELS[currentLocale] || currentLocale }}</el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-for="loc in supportedLocales" :key="loc" :command="loc" :disabled="loc === currentLocale">
                {{ LOCALE_LABELS[loc] || loc }}
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </div>

      <div class="text-center mb-6">
        <h1 class="text-2xl font-bold text-slate-800">{{ overrides.title }}</h1>
        <p v-if="overrides.subtitle" class="text-sm text-slate-500 mt-1">{{ overrides.subtitle }}</p>
      </div>

      <el-form :model="form" label-position="top" @submit.prevent="onSubmit">
        <SlotMount name="login:form-prepend" :payload="{ extra: form.extra }" />

        <el-form-item :label="t('login.username')">
          <el-input v-model="form.username" :placeholder="t('login.usernamePlaceholder')" size="large" />
        </el-form-item>

        <el-form-item :label="t('login.password')">
          <el-input v-model="form.password" type="password" show-password :placeholder="t('login.passwordPlaceholder')" size="large" />
        </el-form-item>

        <el-form-item v-if="captchaEnabled" :label="t('login.captcha')">
          <div class="flex items-center gap-3 w-full">
            <el-input v-model="form.captchaCode" :placeholder="t('login.captchaPlaceholder')" size="large" class="flex-1" />
            <img
              v-if="captchaImage"
              :src="captchaImage"
              alt="captcha"
              class="h-10 rounded cursor-pointer border border-slate-200"
              :title="t('login.captchaRefresh')"
              @click="loadCaptcha"
            />
            <span
              v-else
              class="h-10 px-3 flex items-center rounded cursor-pointer border border-slate-200 text-xs text-slate-500 select-none"
              @click="loadCaptcha"
            >
              {{ t('login.captchaRefresh') }}
            </span>
          </div>
        </el-form-item>

        <el-button type="primary" native-type="submit" :loading="loading" size="large" class="w-full mt-2">
          {{ t('login.submit') }}
        </el-button>
      </el-form>
    </div>
  </div>
</template>
