import { defineModule } from '@/kernel/module'
import { router } from '@/kernel/router'

export default defineModule({
  name: 'print',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'print/templates': () => import('./views/TemplateListView.vue'),
    'print/designer': () => import('./views/TemplateDesignerView.vue'),
    'print/logs': () => import('./views/PrintLogView.vue'),
  },
  setup() {
    if (!router.hasRoute('PrintTemplateDesigner')) {
      router.addRoute('Root', {
        path: 'print/templates/design',
        name: 'PrintTemplateDesigner',
        component: () => import('./views/TemplateDesignerView.vue'),
        meta: {
          title: '模板设计器',
          titleKey: 'print.menu.designer',
          activeMenu: '/print/templates',
          parentPath: '/print/templates',
        },
      })
    }
  },
})
