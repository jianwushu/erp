import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'mdm',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'mdm/item/index': () => import('./views/item/index.vue'),
    'mdm/category/index': () => import('./views/category/index.vue'),
    'mdm/unit/index': () => import('./views/unit/index.vue'),
    'mdm/supplier/index': () => import('./views/supplier/index.vue'),
    'mdm/customer/index': () => import('./views/customer/index.vue'),
    'mdm/warehouse/index': () => import('./views/warehouse/index.vue'),
    'mdm/finance/index': () => import('./views/finance/index.vue'),
    'mdm/payment-term/index': () => import('./views/payment-term/index.vue'),
    'mdm/wh-perm/index': () => import('./views/wh-perm/index.vue'),
    'mdm/bom/index': () => import('./views/bom/index.vue'),
  },
})
