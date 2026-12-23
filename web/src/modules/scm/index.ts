import { defineModule } from '@/kernel/module'
import { registerModuleLocales } from '@/kernel/i18n'

/**
 * ERP 供应链模块（SCM）前端统一入口：
 * 合并原采购（pur）、销售（sal）、库存（inv）、生产（mfg）四个前端模块，
 * 视图 key 与 sys_menu.component 保持一致，菜单归属统一为 module='scm'。
 */
export default defineModule({
  name: 'scm',
  backend: 'scm',
  views: {
    // 库存（inv）
    'inv/stock/index': () => import('./inv/views/stock/index.vue'),
    'inv/ledger/index': () => import('./inv/views/ledger/index.vue'),
    'inv/trace/index': () => import('./inv/views/trace/index.vue'),
    'inv/init/index': () => import('./inv/views/init/index.vue'),
    'inv/init/edit/index': () => import('./inv/views/init/edit/index.vue'),
    'inv/other-in/index': () => import('./inv/views/other-in/index.vue'),
    'inv/other-in/edit/index': () => import('./inv/views/other-in/edit/index.vue'),
    'inv/other-out/index': () => import('./inv/views/other-out/index.vue'),
    'inv/other-out/edit/index': () => import('./inv/views/other-out/edit/index.vue'),
    'inv/transfer/index': () => import('./inv/views/transfer/index.vue'),
    'inv/transfer/edit/index': () => import('./inv/views/transfer/edit/index.vue'),
    'inv/count/index': () => import('./inv/views/count/index.vue'),
    'inv/summary/index': () => import('./inv/views/summary/index.vue'),
    // 采购（pur）
    'pur/price-list/index': () => import('./pur/views/price-list/index.vue'),
    'pur/price-list/edit/index': () => import('./pur/views/price-list/edit/index.vue'),
    'pur/price-change/index': () => import('./pur/views/price-change/index.vue'),
    'pur/price-change/edit/index': () => import('./pur/views/price-change/edit/index.vue'),
    'pur/requisition/index': () => import('./pur/views/requisition/index.vue'),
    'pur/requisition/edit/index': () => import('./pur/views/requisition/edit/index.vue'),
    'pur/rfq/index': () => import('./pur/views/rfq/index.vue'),
    'pur/rfq/edit/index': () => import('./pur/views/rfq/edit/index.vue'),
    'pur/quote/index': () => import('./pur/views/quote/index.vue'),
    'pur/quote/edit/index': () => import('./pur/views/quote/edit/index.vue'),
    'pur/order/index': () => import('./pur/views/order/index.vue'),
    'pur/order/edit/index': () => import('./pur/views/order/edit/index.vue'),
    'pur/order-change/index': () => import('./pur/views/order-change/index.vue'),
    'pur/order-change/edit/index': () => import('./pur/views/order-change/edit/index.vue'),
    'pur/receive/index': () => import('./pur/views/receive/index.vue'),
    'pur/receive/edit/index': () => import('./pur/views/receive/edit/index.vue'),
    'pur/receipt/index': () => import('./pur/views/receipt/index.vue'),
    'pur/receipt/edit/index': () => import('./pur/views/receipt/edit/index.vue'),
    'pur/shipment/index': () => import('./pur/views/shipment/index.vue'),
    'pur/shipment/edit/index': () => import('./pur/views/shipment/edit/index.vue'),
    'pur/return/index': () => import('./pur/views/return/index.vue'),
    'pur/return/edit/index': () => import('./pur/views/return/edit/index.vue'),
    'pur/analytics/index': () => import('./pur/views/analytics/index.vue'),
    // 销售（sal）
    'sal/price-list/index': () => import('./sal/views/price-list/index.vue'),
    'sal/price-list/edit/index': () => import('./sal/views/price-list/edit/index.vue'),
    'sal/price-change/index': () => import('./sal/views/price-change/index.vue'),
    'sal/price-change/edit/index': () => import('./sal/views/price-change/edit/index.vue'),
    'sal/quotation/index': () => import('./sal/views/quotation/index.vue'),
    'sal/quotation/edit/index': () => import('./sal/views/quotation/edit/index.vue'),
    'sal/order/index': () => import('./sal/views/order/index.vue'),
    'sal/order/edit/index': () => import('./sal/views/order/edit/index.vue'),
    'sal/order-change/index': () => import('./sal/views/order-change/index.vue'),
    'sal/order-change/edit/index': () => import('./sal/views/order-change/edit/index.vue'),
    'sal/outbound/index': () => import('./sal/views/outbound/index.vue'),
    'sal/outbound/edit/index': () => import('./sal/views/outbound/edit/index.vue'),
    'sal/shipment/index': () => import('./sal/views/shipment/index.vue'),
    'sal/shipment/edit/index': () => import('./sal/views/shipment/edit/index.vue'),
    'sal/return/index': () => import('./sal/views/return/index.vue'),
    'sal/return/edit/index': () => import('./sal/views/return/edit/index.vue'),
    'sal/analytics/index': () => import('./sal/views/analytics/index.vue'),
    // 生产（mfg）
    'mfg/order/index': () => import('./mfg/views/order/index.vue'),
    'mfg/order/edit/index': () => import('./mfg/views/order/edit/index.vue'),
    'mfg/order-change/index': () => import('./mfg/views/order-change/index.vue'),
    'mfg/order-change/edit/index': () => import('./mfg/views/order-change/edit/index.vue'),
    'mfg/pick/index': () => import('./mfg/views/pick/index.vue'),
    'mfg/pick/edit/index': () => import('./mfg/views/pick/edit/index.vue'),
    'mfg/return/index': () => import('./mfg/views/return/index.vue'),
    'mfg/return/edit/index': () => import('./mfg/views/return/edit/index.vue'),
    'mfg/receipt/index': () => import('./mfg/views/receipt/index.vue'),
    'mfg/receipt/edit/index': () => import('./mfg/views/receipt/edit/index.vue'),
  },
  setup() {
    // 保留各业务域既有语言命名空间（pur.* / sal.* / inv.* / mfg.*），确保菜单 i18n_key 无需变更
    registerModuleLocales('inv', {
      './locales/zh-CN.ts': () => import('./inv/locales/zh-CN'),
      './locales/en-US.ts': () => import('./inv/locales/en-US'),
    })
    registerModuleLocales('pur', {
      './locales/zh-CN.ts': () => import('./pur/locales/zh-CN'),
      './locales/en-US.ts': () => import('./pur/locales/en-US'),
    })
    registerModuleLocales('sal', {
      './locales/zh-CN.ts': () => import('./sal/locales/zh-CN'),
      './locales/en-US.ts': () => import('./sal/locales/en-US'),
    })
    registerModuleLocales('mfg', {
      './locales/zh-CN.ts': () => import('./mfg/locales/zh-CN'),
      './locales/en-US.ts': () => import('./mfg/locales/en-US'),
    })
  },
})
