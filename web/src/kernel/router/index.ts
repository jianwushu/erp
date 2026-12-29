import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { DEFAULT_LOGIN_ENTRY, getAccessToken, resolveLoginPath } from '../http'
import { resolveView } from '../module'
import { useAuthStore, type MenuNode } from '../stores/auth'
import { overrides } from '@/overrides'
import { APP_BASE } from '@/utils/base'

const LayoutComponent = overrides.layout || (() => import('@/layout/MainLayout.vue'))
const LoginComponent = overrides.loginView || (() => import('@/views/LoginView.vue'))
const DashboardComponent = overrides.dashboardView || (() => import('@/views/DashboardView.vue'))

const staticRoutes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'Login',
    component: LoginComponent,
    meta: { public: true, loginEntry: DEFAULT_LOGIN_ENTRY, title: '登录', i18nKey: 'login.title' },
  },
  {
    path: '/',
    name: 'Root',
    component: LayoutComponent,
    redirect: '/dashboard',
    children: [
      {
        path: 'dashboard',
        name: 'Dashboard',
        component: DashboardComponent,
        meta: { title: '首页', i18nKey: 'layout.dashboard' },
      },
      {
        path: 'profile',
        name: 'Profile',
        component: () => import('@/views/ProfileView.vue'),
        meta: { title: '个人中心', i18nKey: 'layout.profile' },
      },
    ],
  },
  {
    path: '/:pathMatch(.*)*',
    name: 'NotFound',
    component: () => import('@/views/NotFoundView.vue'),
    meta: { title: '页面不存在', i18nKey: 'layout.notFound' },
  },
]

export const router = createRouter({
  history: createWebHistory(APP_BASE),
  routes: staticRoutes,
})

let dynamicMounted = false
const dynamicRouteNames: string[] = []

function mountMenuRoutes(menus: MenuNode[], parentPath = '') {
  for (const m of menus) {
    const fullPath = m.path.startsWith('/')
      ? m.path
      : `${parentPath.replace(/\/$/, '')}/${m.path.replace(/^\//, '')}`

    if (m.menuType === 'M' && m.component) {
      const loader = resolveView(m.component)
      if (!loader && import.meta.env.DEV) {
        console.warn(`[base-admin] 菜单 "${m.name}" 对应的视图 component="${m.component}" 未在任何前端模块中注册`)
      }
      const routeName = `menu_${m.id}`
      router.addRoute('Root', {
        path: fullPath.replace(/^\//, ''),
        name: routeName,
        component: loader || (() => import('@/views/PlaceholderView.vue')),
        meta: { title: m.name, i18nKey: m.i18nKey, icon: m.icon, componentKey: m.component },
      })
      dynamicRouteNames.push(routeName)
    }
    if (m.children?.length) {
      mountMenuRoutes(m.children, fullPath)
    }
  }
}

export function resetDynamicRoutes() {
  for (const name of dynamicRouteNames) {
    if (router.hasRoute(name)) {
      router.removeRoute(name)
    }
  }
  dynamicRouteNames.length = 0
  dynamicMounted = false
}

router.beforeEach(async (to) => {
  const token = getAccessToken()
  if (to.meta.public) {
    // 登录入口（默认 /login 及模块注册的 meta.loginEntry）：已登录且入口一致时直接进首页；跨入口访问放行以允许切换登录
    const entry = to.meta.loginEntry as string | undefined
    if (token && entry) {
      const auth = useAuthStore()
      if (!auth.loaded) {
        try {
          await auth.fetchMe()
        } catch {
          auth.clearSession()
          resetDynamicRoutes()
          return true
        }
      }
      if (auth.loginEntry === entry) return '/dashboard'
    }
    return true
  }
  if (!token) {
    return { path: resolveLoginPath(), query: { redirect: to.fullPath } }
  }

  const auth = useAuthStore()
  if (!auth.loaded) {
    try {
      await auth.fetchMe()
    } catch {
      const loginPath = resolveLoginPath()
      auth.clearSession()
      resetDynamicRoutes()
      return { path: loginPath, query: { redirect: to.fullPath } }
    }
  }
  if (!dynamicMounted) {
    mountMenuRoutes(auth.menus)
    dynamicMounted = true
    return { path: to.path, query: to.query, hash: to.hash, replace: true }
  }
  return true
})
