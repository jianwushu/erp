import { onActivated, watch } from 'vue'
import { useRoute, type Router } from 'vue-router'

export const BILL_TYPE_ROUTE_MAP: Record<string, string> = {
  pur_requisition: '/pur/requisition',
  pur_order: '/pur/order',
  pur_order_change: '/pur/order-change',
  pur_receive: '/pur/receive',
  pur_receipt: '/pur/receipt',
  pur_return: '/pur/return',
  sal_quotation: '/sal/quotation',
  sal_order: '/sal/order',
  sal_order_change: '/sal/order-change',
  sal_outbound: '/sal/outbound',
  sal_return: '/sal/return',
  mfg_order: '/mfg/order',
  mfg_order_change: '/mfg/order-change',
  mfg_pick: '/mfg/pick',
  mfg_return: '/mfg/return',
  mfg_receipt: '/mfg/receipt',
}

/** 跳转到对应单据列表页并自动按单号筛选。 */
export function navigateToBill(router: Router, billType: string, billNo?: string): boolean {
  const path = BILL_TYPE_ROUTE_MAP[billType]
  if (!path) return false
  router.push({ path, query: billNo ? { billNo } : undefined })
  return true
}

/** 同步 URL ?billNo=... 到查询表单，兼容 <keep-alive> 页签重复跳转且避免跨页签串扰。 */
export function useBillNoQuery(query: { billNo?: string } & Record<string, any>, onReload: () => unknown) {
  const route = useRoute()
  const ownPath = route.path

  const apply = (val: unknown, reload: boolean) => {
    if (route.path !== ownPath) return
    const next = typeof val === 'string' ? val.trim() : ''
    if (!next || query.billNo === next) return
    query.billNo = next
    if (reload) onReload()
  }

  apply(route.query.billNo, false)

  watch(
    () => route.query.billNo,
    (val) => apply(val, true),
  )

  onActivated(() => {
    apply(route.query.billNo, true)
  })
}
