import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'mcp',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'mcp/tokens': () => import('./views/TokensView.vue'),
  },
})
