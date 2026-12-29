import { createApp } from 'vue'
import { createPinia } from 'pinia'
import ElementPlus from 'element-plus'
import * as ElementPlusIconsVue from '@element-plus/icons-vue'
import 'element-plus/dist/index.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import './style.css'

import App from './App.vue'
import { router } from './kernel/router'
import { registerPermDirective } from './kernel/directives/perm'
import { activateModules } from './kernel/module'
import { i18n, initI18nCapabilities, registerModuleLocales } from './kernel/i18n'
import { useAuthStore } from './kernel/stores/auth'
import { useAppearanceStore } from './kernel/stores/appearance'
import { overrides } from './overrides'

async function bootstrap() {
  const app = createApp(App)
  const pinia = createPinia()
  app.use(pinia)
  app.use(i18n)
  app.use(ElementPlus)

  for (const [key, comp] of Object.entries(ElementPlusIconsVue)) {
    app.component(key, comp)
  }
  registerPermDirective(app)

  const appearance = useAppearanceStore(pinia)
  appearance.init()
  void appearance.fetchSiteConfig()

  const auth = useAuthStore(pinia)
  let i18nCfg: { defaultLocale?: string; supportedLocales?: string[] } | undefined
  try {
    const cap = await auth.fetchCapabilities()
    i18nCfg = cap.i18n
    activateModules(app, cap.modules, cap.config, overrides.views)
  } catch {
    activateModules(app, ['core'], {}, overrides.views)
  }

  registerModuleLocales('erpKit', import.meta.glob('./erp-kit/locales/*.ts') as any)
  await initI18nCapabilities(i18nCfg)

  app.use(router)
  app.mount('#app')
}

bootstrap()
