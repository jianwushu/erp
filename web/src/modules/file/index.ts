import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'file',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'file/objects': () => import('./views/FileListView.vue'),
  },
})
