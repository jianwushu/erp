import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'inv',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'inv/stock/index': () => import('./views/stock/index.vue'),
    'inv/projection/index': () => import('./views/projection/index.vue'),
    'inv/ledger/index': () => import('./views/ledger/index.vue'),
    'inv/trace/index': () => import('./views/trace/index.vue'),
    'inv/init/index': () => import('./views/init/index.vue'),
    'inv/other-in/index': () => import('./views/other-in/index.vue'),
    'inv/other-out/index': () => import('./views/other-out/index.vue'),
    'inv/transfer/index': () => import('./views/transfer/index.vue'),
    'inv/count/index': () => import('./views/count/index.vue'),
    'inv/alert/index': () => import('./views/alert/index.vue'),
    'inv/summary/index': () => import('./views/summary/index.vue'),
  },
})
