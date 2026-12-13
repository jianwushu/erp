import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'sal',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'sal/opportunity/index': () => import('./views/opportunity/index.vue'),
    'sal/forecast/index': () => import('./views/forecast/index.vue'),
    'sal/price-list/index': () => import('./views/price-list/index.vue'),
    'sal/quotation/index': () => import('./views/quotation/index.vue'),
    'sal/order/index': () => import('./views/order/index.vue'),
    'sal/outbound/index': () => import('./views/outbound/index.vue'),
    'sal/shipment/index': () => import('./views/shipment/index.vue'),
    'sal/return/index': () => import('./views/return/index.vue'),
  },
})
