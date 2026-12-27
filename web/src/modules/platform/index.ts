import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'platform',
  locales: import.meta.glob('./locales/**/*.ts') as any,
  views: {
    'message/inbox': () => import('./views/message/InboxView.vue'),
    'message/channels': () => import('./views/message/ChannelView.vue'),
    'file/objects': () => import('./views/file/FileListView.vue'),
    'watermark/config': () => import('./views/watermark/ConfigView.vue'),
  },
  slots: {
    'header:right': () => import('./components/MessageBell.vue'),
    'layout:overlay': () => import('./components/WatermarkOverlay.vue'),
  },
})
