import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'message',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'message/inbox': () => import('./views/InboxView.vue'),
    'message/channels': () => import('./views/ChannelView.vue'),
  },
  slots: {
    'header:right': () => import('./components/MessageBell.vue'),
  },
})
