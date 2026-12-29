<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { request } from '@/kernel/http'
import { resetDynamicRoutes } from '@/kernel/router'
import { useAuthStore } from '@/kernel/stores/auth'
import { useAppearanceStore } from '@/kernel/stores/appearance'
import { currentLocale, LOCALE_LABELS, setLocale, supportedLocales } from '@/kernel/i18n'
import AppLogo from '@/kernel/components/AppLogo.vue'
import { stripAppBase } from '@/utils/base'

const { t } = useI18n()
const router = useRouter()
const route = useRoute()
const auth = useAuthStore()
const appearance = useAppearanceStore()

const loading = ref(false)
const captchaEnabled = ref(true)
const captchaImage = ref('')
const form = reactive({
  username: '',
  password: '',
  captchaId: '',
  captchaCode: '',
})

async function loadCaptcha() {
  try {
    const res = await request<{ enabled: boolean; captchaId?: string; image?: string }>({
      url: '/system/auth/captcha',
      method: 'GET',
      params: { entry: 'platform' },
    })
    captchaEnabled.value = !!res?.enabled
    form.captchaId = res?.captchaId || ''
    captchaImage.value = res?.image || ''
    form.captchaCode = ''
  } catch {
    captchaImage.value = ''
  }
}

async function onSubmit() {
  if (!form.username.trim() || !form.password) return
  loading.value = true
  try {
    await auth.loginByEntry('platform', {
      username: form.username.trim(),
      password: form.password,
      captchaId: form.captchaId,
      captchaCode: form.captchaCode,
    })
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

onMounted(() => {
  void loadCaptcha()
  void appearance.fetchSiteConfig({ entry: 'platform' })
})
</script>

<template>
  <div class="min-h-screen flex items-center justify-center bg-gradient-to-br from-slate-950 via-indigo-950 to-slate-900 p-4">
    <div class="w-full max-w-md bg-white rounded-xl shadow-2xl p-8 relative border border-slate-200/80">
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
        <div class="flex justify-center mb-3">
          <AppLogo :size="44" />
        </div>
        <span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium bg-indigo-50 text-indigo-700 border border-indigo-200 mb-3">
          {{ t('tenant.platformLogin.badge') }}
        </span>
        <h1 class="text-2xl font-bold text-slate-800">{{ appearance.title }}</h1>
        <p class="text-sm text-slate-500 mt-1">{{ t('tenant.platformLogin.subtitle') }}</p>
      </div>

      <el-form :model="form" label-position="top" @submit.prevent="onSubmit">
        <el-form-item :label="t('login.username')">
          <el-input
            v-model="form.username"
            autocomplete="username"
            :placeholder="t('login.usernamePlaceholder')"
            size="large"
          />
        </el-form-item>

        <el-form-item :label="t('login.password')">
          <el-input
            v-model="form.password"
            type="password"
            show-password
            autocomplete="current-password"
            :placeholder="t('login.passwordPlaceholder')"
            size="large"
          />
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
          {{ t('tenant.platformLogin.submit') }}
        </el-button>
      </el-form>
    </div>
  </div>
</template>
