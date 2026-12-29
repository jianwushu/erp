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
    // 兜底挂载隐藏子页面路由，即使旧库未补跑隐藏菜单 SQL 或角色未单独勾选隐藏菜单也可正常打开
    if (!router.hasRoute('WorkflowInstanceDetail')) {
      router.addRoute('Root', {
        path: 'workflow/instances/detail',
        name: 'WorkflowInstanceDetail',
        component: () => import('./views/InstanceDetailView.vue'),
        meta: {
          title: '审批单详情',
          titleKey: 'workflow.menu.instanceDetail',
          activeMenu: '/workflow/center',
          parentPath: '/workflow/center',
        },
      })
    }
    if (!router.hasRoute('WorkflowApplyCreate')) {
      router.addRoute('Root', {
        path: 'workflow/apply/create',
        name: 'WorkflowApplyCreate',
        component: () => import('./views/ApplyCreateView.vue'),
        meta: {
          title: '填写申请',
          titleKey: 'workflow.menu.applyCreate',
          activeMenu: '/workflow/apply',
          parentPath: '/workflow/apply',
        },
      })
    }
    if (!router.hasRoute('WorkflowDefinitionDesign')) {
      router.addRoute('Root', {
        path: 'workflow/definitions/design',
        name: 'WorkflowDefinitionDesign',
        component: () => import('./views/DefinitionDesignView.vue'),
        meta: {
          title: '流程设计',
          titleKey: 'workflow.menu.design',
          activeMenu: '/workflow/definitions',
          parentPath: '/workflow/definitions',
        },
      })
    }
  },
})
