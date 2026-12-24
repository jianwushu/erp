import { defineModule } from '@/kernel/module'
import { registerModuleLocales } from '@/kernel/i18n'
import inv from './inv'
import pur from './pur'
import sal from './sal'
import mfg from './mfg'

const domains = [inv, pur, sal, mfg]

/**
 * ERP 供应链模块（SCM）前端统一入口：
 * 聚合库存（inv）、采购（pur）、销售（sal）、生产（mfg）四个子域的视图与语言包，
 * 视图 key 与 sys_menu.component 保持一致，菜单归属统一为 module='scm'。
 */
export default defineModule({
  name: 'scm',
  backend: 'scm',
  views: Object.assign({}, ...domains.map((d) => d.views)),
  setup() {
    // 注册 SCM 公共组件语言包
    registerModuleLocales('scm', import.meta.glob('./locales/*.ts') as any)
    // 保留各子域既有语言命名空间（inv.* / pur.* / sal.* / mfg.*），确保菜单 i18n_key 无需变更
    for (const d of domains) {
      registerModuleLocales(d.name, d.locales)
    }
  },
})
