import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'scheduler',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'scheduler/jobs': () => import('./views/JobListView.vue'),
    'scheduler/logs': () => import('./views/RunLogView.vue'),
  },
})
