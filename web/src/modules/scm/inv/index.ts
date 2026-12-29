import type { LocaleGlobLoaders } from '@/kernel/i18n'
import type { ViewLoader } from '@/kernel/module'

export default {
  name: 'inv',
  locales: import.meta.glob('./locales/*.ts') as LocaleGlobLoaders,
  views: {
    'inv/stock/index': () => import('./views/stock/index.vue'),
    'inv/ledger/index': () => import('./views/ledger/index.vue'),
    'inv/trace/index': () => import('./views/trace/index.vue'),
    'inv/init/index': () => import('./views/init/index.vue'),
    'inv/init/edit/index': () => import('./views/init/edit/index.vue'),
    'inv/other-in/index': () => import('./views/other-in/index.vue'),
    'inv/other-in/edit/index': () => import('./views/other-in/edit/index.vue'),
    'inv/other-out/index': () => import('./views/other-out/index.vue'),
    'inv/other-out/edit/index': () => import('./views/other-out/edit/index.vue'),
    'inv/requisition/index': () => import('./views/requisition/index.vue'),
    'inv/requisition/edit/index': () => import('./views/requisition/edit/index.vue'),
    'inv/transfer/index': () => import('./views/transfer/index.vue'),
    'inv/transfer/edit/index': () => import('./views/transfer/edit/index.vue'),
    'inv/count/index': () => import('./views/count/index.vue'),
    'inv/summary/index': () => import('./views/summary/index.vue'),
    'inv/alert/index': () => import('./views/alert/index.vue'),
  } satisfies Record<string, ViewLoader>,
}
