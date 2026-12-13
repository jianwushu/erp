import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'notice',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'notice/index': () => import('./views/NoticeView.vue'),
  },
  slots: {
    'dashboard:cards': () => import('./components/LatestNoticeCard.vue'),
  },
})
