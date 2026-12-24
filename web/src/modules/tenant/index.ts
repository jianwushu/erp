import { defineModule } from '@/kernel/module'
import { PLATFORM_LOGIN_PATH } from '@/kernel/http'
import { router } from '@/kernel/router'

export default defineModule({
  name: 'tenant',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'tenant/list': () => import('./views/TenantListView.vue'),
    'tenant/package': () => import('./views/TenantPackageView.vue'),
  },
  slots: {
    'login:form-prepend': () => import('./components/TenantLoginInput.vue'),
  },
  setup() {
    if (!router.hasRoute('TenantPlatformLogin')) {
      router.addRoute({
        path: PLATFORM_LOGIN_PATH,
        name: 'TenantPlatformLogin',
        component: () => import('./views/PlatformLoginView.vue'),
        meta: { public: true, title: '平台管理登录', i18nKey: 'tenant.platformLogin.title' },
      })
    }
  },
})
