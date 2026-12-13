import { defineModule } from '@/kernel/module'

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
})
