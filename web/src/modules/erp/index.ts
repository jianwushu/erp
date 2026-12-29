import { defineModule } from '@/kernel/module'
import { registerModuleLocales } from '@/kernel/i18n'
import bill from './bill'
import mdm from './mdm'
import inv from './inv'
import pur from './pur'
import sal from './sal'
import mfg from './mfg'
import qms from './qms'

const domains = [bill, mdm, inv, pur, sal, mfg, qms]

/**
 * ERP 业务大模块前端统一入口：
 * 聚合单据中台（bill）、主数据（mdm）、库存（inv）、采购（pur）、销售（sal）、生产（mfg）与质量（qms）七个子域，
 * 视图 key 与 sys_menu.component 保持一致，菜单归属统一为 module='erp'。
 */
export default defineModule({
  name: 'erp',
  backend: 'erp',
  views: Object.assign({}, ...domains.map((d) => d.views)),
  setup() {
    // 保留原 SCM 公共组件语言命名空间（scm.*）
    registerModuleLocales('scm', import.meta.glob('./locales/*.ts') as any)
    // 保留各子域既有语言命名空间（bill.* / mdm.* / inv.* / pur.* / sal.* / mfg.* / qms.*），确保菜单 i18n_key 无需变更
    for (const d of domains) {
      registerModuleLocales(d.name, d.locales)
    }
  },
})
