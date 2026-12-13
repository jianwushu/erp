import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'impexp',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'impexp/jobs': () => import('./views/JobCenterView.vue'),
  },
})
