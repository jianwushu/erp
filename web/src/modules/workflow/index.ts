import { defineModule } from '@/kernel/module'
import { router } from '@/kernel/router'

export default defineModule({
  name: 'workflow',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'workflow/todo': () => import('./views/TodoView.vue'),
    'workflow/done': () => import('./views/DoneView.vue'),
    'workflow/mine': () => import('./views/MineView.vue'),
    'workflow/cc': () => import('./views/CCView.vue'),
    'workflow/delegates': () => import('./views/DelegateView.vue'),
    'workflow/instances': () => import('./views/InstanceListView.vue'),
    'workflow/definitions': () => import('./views/DefinitionView.vue'),
    'workflow/definition-design': () => import('./views/DefinitionEditView.vue'),
  },
  slots: {
    'dashboard:cards': () => import('./components/PendingTodoCard.vue'),
  },
  setup() {
    if (!router.hasRoute('WorkflowDefinitionDesign')) {
      router.addRoute('Root', {
        path: 'workflow/definitions/design',
        name: 'WorkflowDefinitionDesign',
        component: () => import('./views/DefinitionEditView.vue'),
        meta: {
          title: '流程设计',
          i18nKey: 'workflow.menu.definitionDesign',
          icon: 'EditPen',
          componentKey: 'workflow/definition-design',
          parentPath: '/workflow/definitions',
          activeMenu: '/workflow/definitions',
          hidden: true,
        },
      })
    }
  },
})
