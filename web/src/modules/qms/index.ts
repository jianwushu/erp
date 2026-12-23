import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'qms',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'qms/iqc/index': () => import('./views/iqc/index.vue'),
    'qms/iqc-items/index': () => import('./views/iqc-items/index.vue'),
  },
})
