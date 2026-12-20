import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'pur',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'pur/price-list/index': () => import('./views/price-list/index.vue'),
    'pur/price-change/index': () => import('./views/price-change/index.vue'),
    'pur/requisition/index': () => import('./views/requisition/index.vue'),
    'pur/rfq/index': () => import('./views/rfq/index.vue'),
    'pur/quote/index': () => import('./views/quote/index.vue'),
    'pur/order/index': () => import('./views/order/index.vue'),
    'pur/order-change/index': () => import('./views/order-change/index.vue'),
    'pur/receipt/index': () => import('./views/receipt/index.vue'),
    'pur/shipment/index': () => import('./views/shipment/index.vue'),
    'pur/return/index': () => import('./views/return/index.vue'),
    'pur/analytics/index': () => import('./views/analytics/index.vue'),
  },
})
