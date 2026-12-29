import { defineModule } from '@/kernel/module'
import { registerLoginEntry } from '@/kernel/http'
import { router } from '@/kernel/router'

/** 平台管理专属登录入口：仅启用 tenant 模块时注册，未启用时前端只有普通 /login。 */
const PLATFORM_ENTRY = 'platform'
const PLATFORM_LOGIN_PATH = '/platform/auth/login'

export default defineModule({
  name: 'tenant',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'tenant/list': () => import('./views/TenantListView.vue'),
    'tenant/package': () => import('./views/TenantPackageView.vue'),
  },
  slots: {
    'login:form-prepend': () => import('./components/TenantLoginInput.vue'),
    'header:right': () => import('./components/TenantPackageBadge.vue'),
    'dashboard:cards': () => import('./components/TenantPackageCard.vue'),
  },
  setup() {
    registerLoginEntry(PLATFORM_ENTRY, {
      path: PLATFORM_LOGIN_PATH,
      loginUrl: '/tenant/platform/auth/login',
      bypassUrls: ['/tenant/platform/auth/login'],
    })
    if (!router.hasRoute('TenantPlatformLogin')) {
      router.addRoute({
        path: PLATFORM_LOGIN_PATH,
        name: 'TenantPlatformLogin',
        component: () => import('./views/PlatformLoginView.vue'),
        meta: {
          public: true,
          loginEntry: PLATFORM_ENTRY,
          title: '平台管理登录',
          i18nKey: 'tenant.platformLogin.title',
        },
      })
    }
  },
})
