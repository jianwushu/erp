import type { LocaleGlobLoaders } from '@/kernel/i18n'
import type { ViewLoader } from '@/kernel/module'

export default {
  name: 'bill',
  locales: import.meta.glob('./locales/*.ts') as LocaleGlobLoaders,
  views: {
    'bill/code-rule/index': () => import('./views/CodeRuleView.vue'),
    'bill/convert-rule/index': () => import('./views/ConvertRuleView.vue'),
    'bill/param/index': () => import('./views/ParamView.vue'),
    'bill/dashboard/index': () => import('./views/DashboardView.vue'),
    'bill/reconcile/index': () => import('./views/ReconcileView.vue'),
    'bill/ai-drafts/index': () => import('./views/AiDraftsView.vue'),
    'bill/voucher/index': () => import('./views/VoucherView.vue'),
  } satisfies Record<string, ViewLoader>,
}
