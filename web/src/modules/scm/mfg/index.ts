import type { LocaleGlobLoaders } from '@/kernel/i18n'
import type { ViewLoader } from '@/kernel/module'

export default {
  name: 'mfg',
  locales: import.meta.glob('./locales/*.ts') as LocaleGlobLoaders,
  views: {
    'mfg/order/index': () => import('./views/order/index.vue'),
    'mfg/order/edit/index': () => import('./views/order/edit/index.vue'),
    'mfg/order-change/index': () => import('./views/order-change/index.vue'),
    'mfg/order-change/edit/index': () => import('./views/order-change/edit/index.vue'),
    'mfg/pick/index': () => import('./views/pick/index.vue'),
    'mfg/pick/edit/index': () => import('./views/pick/edit/index.vue'),
    'mfg/return/index': () => import('./views/return/index.vue'),
    'mfg/return/edit/index': () => import('./views/return/edit/index.vue'),
    'mfg/receipt/index': () => import('./views/receipt/index.vue'),
    'mfg/receipt/edit/index': () => import('./views/receipt/edit/index.vue'),
    'mfg/mes-push/index': () => import('./views/mes-push/index.vue'),
  } satisfies Record<string, ViewLoader>,
}
