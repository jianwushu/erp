import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'fin',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'fin/ap/index': () => import('./views/ap/index.vue'),
    'fin/ar/index': () => import('./views/ar/index.vue'),
    'fin/payment/index': () => import('./views/payment/index.vue'),
    'fin/collection/index': () => import('./views/collection/index.vue'),
    'fin/statement/index': () => import('./views/statement/index.vue'),
    'fin/voucher/index': () => import('./views/voucher/index.vue'),
    'fin/voucher-tpl/index': () => import('./views/voucher-tpl/index.vue'),
  },
})
