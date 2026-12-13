import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'bill',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'bill/code-rule/index': () => import('./views/CodeRuleView.vue'),
    'bill/convert-rule/index': () => import('./views/ConvertRuleView.vue'),
    'bill/biz-flow/index': () => import('./views/BizFlowView.vue'),
    'bill/param/index': () => import('./views/ParamView.vue'),
    'bill/period/index': () => import('./views/PeriodView.vue'),
    'bill/outbox/index': () => import('./views/OutboxView.vue'),
    'bill/dashboard/index': () => import('./views/DashboardView.vue'),
    'bill/reconcile/index': () => import('./views/ReconcileView.vue'),
    'bill/ai-drafts/index': () => import('./views/AiDraftsView.vue'),
  },
})
