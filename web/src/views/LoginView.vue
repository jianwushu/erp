<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { request } from '@/kernel/http'
import { resetDynamicRoutes } from '@/kernel/router'
import { useAuthStore } from '@/kernel/stores/auth'
import { useAppearanceStore } from '@/kernel/stores/appearance'
import { currentLocale, LOCALE_LABELS, setLocale, supportedLocales } from '@/kernel/i18n'
import AppLogo from '@/kernel/components/AppLogo.vue'
import SlotMount from '@/kernel/components/SlotMount.vue'
import { stripAppBase } from '@/utils/base'

const { t } = useI18n()
const router = useRouter()
const route = useRoute()
const auth = useAuthStore()
const appearance = useAppearanceStore()

const loading = ref(false)
const captchaEnabled = ref(false)
const captchaImage = ref('')
let captchaSeq = 0
const form = reactive({
  username: 'demo_admin',
  password: 'Admin@123',
  captchaId: '',
  captchaCode: '',
  extra: {} as Record<string, any>,
})

async function loadCaptcha() {
  const seq = ++captchaSeq
  try {
    const tenantCode = String(form.extra?.tenantCode || '').trim()
    const res = await request<{ enabled: boolean; captchaId?: string; image?: string }>({
      url: '/system/auth/captcha',
      method: 'GET',
      params: tenantCode ? { tenantCode } : undefined,
    })
    if (seq !== captchaSeq) return
    captchaEnabled.value = !!res?.enabled
    form.captchaId = res?.captchaId || ''
    captchaImage.value = res?.image || ''
    form.captchaCode = ''
  } catch {
    if (seq !== captchaSeq) return
    // 瞬时失败保留已有状态，不误闪验证码
    captchaImage.value = ''
  }
}

// 租户选择变化后按租户配置刷新验证码开关与站点品牌配置
watch(
  () => form.extra?.tenantCode,
  (code) => {
    void loadCaptcha()
    const tenantCode = String(code || '').trim()
    if (tenantCode) {
      void appearance.fetchSiteConfig({ tenantCode })
    }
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

onMounted(() => {
  // 多租户下拉模式由 TenantLoginInput 异步选定租户后通过 watch(tenantCode) 触发一次请求，
  // 避免租户列表未返回前抢跑请求平台级 /captcha 导致免验证码租户闪现验证码。
  const tenantCfg = auth.capabilities.config?.tenant
  const isTenantSelect = Boolean(tenantCfg && tenantCfg.loginMode !== 'domain')
  if (!isTenantSelect || String(form.extra?.tenantCode || '').trim()) {
    void loadCaptcha()
  }
})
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
        <div class="flex justify-center mb-3">
          <AppLogo :size="44" />
        </div>
        <h1 class="text-2xl font-bold text-slate-800">{{ appearance.title }}</h1>
        <p v-if="appearance.subtitle" class="text-sm text-slate-500 mt-1">{{ appearance.subtitle }}</p>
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
