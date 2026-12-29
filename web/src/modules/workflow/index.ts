import { defineModule } from '@/kernel/module'
import { router } from '@/kernel/router'

export default defineModule({
  name: 'workflow',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'workflow/apply': () => import('./views/ApplyCatalogView.vue'),
    'workflow/apply-create': () => import('./views/ApplyCreateView.vue'),
    'workflow/center': () => import('./views/ApprovalCenterView.vue'),
    'workflow/instance-detail': () => import('./views/InstanceDetailView.vue'),
    'workflow/definitions': () => import('./views/DefinitionListView.vue'),
    'workflow/definition-design': () => import('./views/DefinitionDesignView.vue'),
    'workflow/monitor': () => import('./views/MonitorView.vue'),
  },
  slots: {
    'dashboard:cards': () => import('./components/PendingTodoCard.vue'),
  },
  setup() {
    // 兜底挂载审批详情子页面路由，即使旧库未补跑隐藏菜单 SQL 也可直接打开
    if (!router.hasRoute('WorkflowInstanceDetail')) {
      router.addRoute('Root', {
        path: 'workflow/instances/detail',
        name: 'WorkflowInstanceDetail',
        component: () => import('./views/InstanceDetailView.vue'),
        meta: {
          title: '审批单详情',
          activeMenu: '/workflow/center',
          parentPath: '/workflow/center',
        },
      })
    }
  },
})
