import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'system',
  backend: 'core',
  locales: import.meta.glob('./locales/**/*.ts') as any,
  views: {
    'system/user': () => import('./views/user/index.vue'),
    'system/role': () => import('./views/role/index.vue'),
    'system/menu': () => import('./views/menu/index.vue'),
    'system/dept': () => import('./views/dept/index.vue'),
    'system/dict': () => import('./views/dict/index.vue'),
    'system/config': () => import('./views/config/index.vue'),
    'system/online': () => import('./views/online/index.vue'),
    'system/log': () => import('./views/log/index.vue'),
    // 通知公告（原 notice 模块并入 core）
    'notice/index': () => import('./views/notice/index.vue'),
  },
  slots: {
    'dashboard:cards': () => import('./components/LatestNoticeCard.vue'),
  },
})
