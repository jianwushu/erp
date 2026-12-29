import type { LocaleGlobLoaders } from '@/kernel/i18n'
import type { ViewLoader } from '@/kernel/module'

export default {
  name: 'sal',
  locales: import.meta.glob('./locales/*.ts') as LocaleGlobLoaders,
  views: {
    'sal/price-list/index': () => import('./views/price-list/index.vue'),
    'sal/price-list/edit/index': () => import('./views/price-list/edit/index.vue'),
    'sal/price-change/index': () => import('./views/price-change/index.vue'),
    'sal/price-change/edit/index': () => import('./views/price-change/edit/index.vue'),
    'sal/quotation/index': () => import('./views/quotation/index.vue'),
    'sal/quotation/edit/index': () => import('./views/quotation/edit/index.vue'),
    'sal/order/index': () => import('./views/order/index.vue'),
    'sal/order/edit/index': () => import('./views/order/edit/index.vue'),
    'sal/order-change/index': () => import('./views/order-change/index.vue'),
    'sal/order-change/edit/index': () => import('./views/order-change/edit/index.vue'),
    'sal/outbound/index': () => import('./views/outbound/index.vue'),
    'sal/outbound/edit/index': () => import('./views/outbound/edit/index.vue'),
    'sal/shipment/index': () => import('./views/shipment/index.vue'),
    'sal/shipment/edit/index': () => import('./views/shipment/edit/index.vue'),
    'sal/return/index': () => import('./views/return/index.vue'),
    'sal/return/edit/index': () => import('./views/return/edit/index.vue'),
    'sal/analytics/index': () => import('./views/analytics/index.vue'),
  } satisfies Record<string, ViewLoader>,
}
