import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'plan',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'plan/demand/index': () => import('./views/demand/index.vue'),
    'plan/mrp/index': () => import('./views/mrp/index.vue'),
    'plan/order/index': () => import('./views/order/index.vue'),
    'plan/kitting/index': () => import('./views/kitting/index.vue'),
  },
})
