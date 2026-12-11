import { createRouter, createWebHistory } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useAuthStore } from '@/stores/auth'
import { api } from '@/api'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      name: 'Login',
      component: () => import('@/views/LoginView.vue'),
      meta: { public: true, title: '登录' }
    },
    {
      path: '/',
      component: () => import('@/layout/MainLayout.vue'),
      redirect: '/dashboard',
      children: [
        { path: 'dashboard', component: () => import('@/views/DashboardView.vue'), meta: { title: '供应链驾驶舱' } },
        { path: 'scm/master/items', component: () => import('@/views/master/ItemsView.vue'), meta: { title: '物料 / SKU 档案', perm: 'scm:item:list' } },
        { path: 'scm/master/partners', component: () => import('@/views/master/PartnersView.vue'), meta: { title: '供应商与客户', perm: 'scm:partner:list' } },
        { path: 'scm/master/warehouses', component: () => import('@/views/master/WarehousesView.vue'), meta: { title: '仓库与库位', perm: 'scm:warehouse:list' } },
        { path: 'scm/pur/orders', component: () => import('@/views/purchase/PurchaseOrdersView.vue'), meta: { title: '采购订单与收货', perm: 'scm:po:list' } },
        { path: 'scm/sal/orders', component: () => import('@/views/sales/SalesOrdersView.vue'), meta: { title: '销售订单与出库', perm: 'scm:so:list' } },
        { path: 'scm/sal/shipments', component: () => import('@/views/sales/ShipmentsView.vue'), meta: { title: '发货物流与退货', perm: 'scm:shipment:list' } },
        { path: 'scm/inv/stocks', component: () => import('@/views/inventory/StocksView.vue'), meta: { title: '实时库存（四维）', perm: 'scm:inv:stock' } },
        { path: 'scm/inv/ops', component: () => import('@/views/inventory/InvOpsView.vue'), meta: { title: '调拨 / 盘点 / 追溯', perm: 'scm:inv:ops' } },
        { path: 'scm/inv/ledgers', component: () => import('@/views/inventory/LedgersView.vue'), meta: { title: '不可变库存流水', perm: 'scm:inv:ledger' } },
        { path: 'scm/mfg', component: () => import('@/views/production/ProductionView.vue'), meta: { title: 'BOM 与轻量生产', perm: 'scm:mfg:list' } },
        { path: 'scm/reports', component: () => import('@/views/report/ReportsView.vue'), meta: { title: '收发存报表与预警', perm: 'scm:report:view' } },
        { path: 'sys/rbac', component: () => import('@/views/sys/RbacView.vue'), meta: { title: '权限管理（用户/角色/菜单/部门）', perm: 'sys:rbac:manage' } },
        { path: 'sys/tenants', component: () => import('@/views/sys/TenantsView.vue'), meta: { title: '多租户运营管理', perm: 'plat:tenant:manage' } },
        { path: 'sys/settings', component: () => import('@/views/sys/SystemView.vue'), meta: { title: '单据编码规则', perm: 'sys:coderule:list' } }
      ]
    }
  ]
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  if (to.meta.public) {
    return true
  }
  if (!auth.token) {
    return '/login'
  }
  // 首次加载或刷新页面时先同步后端最新权限与菜单，再放行路由
  if (!auth.profileLoaded) {
    try {
      const me = await api.me()
      if (me) {
        auth.setProfile(me.permissions || [], me.fieldPerms, me.menus || [])
      }
    } catch {
      auth.logout()
      return '/login'
    }
  }
  const requiredPerm = to.meta.perm as string | undefined
  if (requiredPerm && !auth.hasPerm(requiredPerm)) {
    ElMessage.warning('无权访问该页面，请联系管理员分配对应角色权限')
    return '/dashboard'
  }
  return true
})

export default router
