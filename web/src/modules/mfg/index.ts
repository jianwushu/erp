import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'mfg',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'mfg/order/index': () => import('./views/order/index.vue'),
    'mfg/order-change/index': () => import('./views/order-change/index.vue'),
    'mfg/pick/index': () => import('./views/pick/index.vue'),
    'mfg/return/index': () => import('./views/return/index.vue'),
    'mfg/receipt/index': () => import('./views/receipt/index.vue'),
  },
})
