import type { LocaleGlobLoaders } from '@/kernel/i18n'
import type { ViewLoader } from '@/kernel/module'

export default {
  name: 'pur',
  locales: import.meta.glob('./locales/*.ts') as LocaleGlobLoaders,
  views: {
    'pur/price-list/index': () => import('./views/price-list/index.vue'),
    'pur/price-list/edit/index': () => import('./views/price-list/edit/index.vue'),
    'pur/price-change/index': () => import('./views/price-change/index.vue'),
    'pur/price-change/edit/index': () => import('./views/price-change/edit/index.vue'),
    'pur/requisition/index': () => import('./views/requisition/index.vue'),
    'pur/requisition/edit/index': () => import('./views/requisition/edit/index.vue'),
    'pur/rfq/index': () => import('./views/rfq/index.vue'),
    'pur/rfq/edit/index': () => import('./views/rfq/edit/index.vue'),
    'pur/quote/index': () => import('./views/quote/index.vue'),
    'pur/quote/edit/index': () => import('./views/quote/edit/index.vue'),
    'pur/order/index': () => import('./views/order/index.vue'),
    'pur/order/edit/index': () => import('./views/order/edit/index.vue'),
    'pur/order-change/index': () => import('./views/order-change/index.vue'),
    'pur/order-change/edit/index': () => import('./views/order-change/edit/index.vue'),
    'pur/receive/index': () => import('./views/receive/index.vue'),
    'pur/receive/edit/index': () => import('./views/receive/edit/index.vue'),
    'pur/receipt/index': () => import('./views/receipt/index.vue'),
    'pur/receipt/edit/index': () => import('./views/receipt/edit/index.vue'),
    'pur/shipment/index': () => import('./views/shipment/index.vue'),
    'pur/shipment/edit/index': () => import('./views/shipment/edit/index.vue'),
    'pur/return/index': () => import('./views/return/index.vue'),
    'pur/return/edit/index': () => import('./views/return/edit/index.vue'),
    'pur/analytics/index': () => import('./views/analytics/index.vue'),
  } satisfies Record<string, ViewLoader>,
}
