import { createHttpClient } from '@erp/admin-kit'
import { useAuthStore } from '@/stores/auth'
import router from '@/router'

export const http = createHttpClient({
  baseURL: '/api/v1',
  getToken: () => useAuthStore().token,
  onTokenRefresh: (newToken) => useAuthStore().updateToken(newToken),
  onUnauthorized: () => {
    useAuthStore().logout()
    if (router.currentRoute.value.path !== '/login') {
      router.push('/login')
    }
  }
})

export const api = {
  // 认证与系统
  login: (data: { tenantCode: string; username: string; password: string; isPlatform?: boolean }) =>
    http.post<any, any>('/auth/login', data),
  me: () => http.get<any, any>('/auth/me'),
  listUsers: (params?: any) => http.get<any, any>('/sys/users', { params }),
  createUser: (data: any) => http.post<any, any>('/sys/users', data),
  updateUser: (id: string, data: any) => http.put<any, any>(`/sys/users/${id}`, data),
  resetUserPassword: (id: string, password: string) => http.put<any, any>(`/sys/users/${id}/password`, { password }),
  deleteUser: (id: string) => http.delete<any, any>(`/sys/users/${id}`),

  listRoles: () => http.get<any, any>('/sys/roles'),
  createRole: (data: any) => http.post<any, any>('/sys/roles', data),
  updateRole: (id: string, data: any) => http.put<any, any>(`/sys/roles/${id}`, data),
  deleteRole: (id: string) => http.delete<any, any>(`/sys/roles/${id}`),

  listMenus: () => http.get<any, any>('/sys/menus'),
  createMenu: (data: any) => http.post<any, any>('/sys/menus', data),
  updateMenu: (id: string, data: any) => http.put<any, any>(`/sys/menus/${id}`, data),
  deleteMenu: (id: string) => http.delete<any, any>(`/sys/menus/${id}`),
  initDefaultMenus: () => http.post<any, any>('/sys/menus/init-defaults'),

  listDepts: () => http.get<any, any>('/sys/depts'),
  createDept: (data: any) => http.post<any, any>('/sys/depts', data),
  updateDept: (id: string, data: any) => http.put<any, any>(`/sys/depts/${id}`, data),
  deleteDept: (id: string) => http.delete<any, any>(`/sys/depts/${id}`),
  listCodeRules: () => http.get<any, any>('/sys/code-rules'),
  listTenants: () => http.get<any, any>('/plat/tenants'),
  createTenant: (data: any) => http.post<any, any>('/plat/tenants', data),
  initTenantSeed: (id: string, adminPassword = 'admin123') =>
    http.post<any, any>(`/plat/tenants/${id}/init`, { adminPassword }),

  // 报表与预警
  reportStockIO: (params?: any) => http.get<any, any>('/scm/rpt/stock-io', { params }),
  reportAlerts: (days = 30) => http.get<any, any>('/scm/rpt/alerts', { params: { days } }),

  // 驾驶舱
  dashboard: () => http.get<any, any>('/scm/dashboard'),

  // 基础资料
  listUnits: () => http.get<any, any>('/scm/master/units'),
  listItems: (params?: any) => http.get<any, any>('/scm/master/items', { params }),
  createItem: (data: any) => http.post<any, any>('/scm/master/items', data),
  updateItem: (id: string, data: any) => http.put<any, any>(`/scm/master/items/${id}`, data),
  listSuppliers: (params?: any) => http.get<any, any>('/scm/master/suppliers', { params }),
  createSupplier: (data: any) => http.post<any, any>('/scm/master/suppliers', data),
  listCustomers: (params?: any) => http.get<any, any>('/scm/master/customers', { params }),
  createCustomer: (data: any) => http.post<any, any>('/scm/master/customers', data),
  listWarehouses: () => http.get<any, any>('/scm/master/warehouses'),
  createWarehouse: (data: any) => http.post<any, any>('/scm/master/warehouses', data),

  // 库存核心与库内作业
  listStocks: (params?: any) => http.get<any, any>('/scm/inv/stocks', { params }),
  listLedgers: (params?: any) => http.get<any, any>('/scm/inv/ledgers', { params }),
  traceInventory: (keyword: string) => http.get<any, any>('/scm/inv/trace', { params: { keyword } }),
  quickStockIn: (data: any) => http.post<any, any>('/scm/inv/quick-in', data),
  listOtherIO: (params?: any) => http.get<any, any>('/scm/inv/other-io', { params }),
  createOtherIO: (data: any) => http.post<any, any>('/scm/inv/other-io', data),
  listTransfers: (params?: any) => http.get<any, any>('/scm/inv/transfers', { params }),
  createTransfer: (data: any) => http.post<any, any>('/scm/inv/transfers', data),
  shipTransfer: (id: string) => http.post<any, any>(`/scm/inv/transfers/${id}/ship`),
  receiveTransfer: (id: string) => http.post<any, any>(`/scm/inv/transfers/${id}/receive`),
  listStocktakes: (params?: any) => http.get<any, any>('/scm/inv/stocktakes', { params }),
  createStocktake: (data: any) => http.post<any, any>('/scm/inv/stocktakes', data),
  getStocktake: (id: string) => http.get<any, any>(`/scm/inv/stocktakes/${id}`),
  postStocktake: (id: string, counts: any[]) => http.post<any, any>(`/scm/inv/stocktakes/${id}/post`, { counts }),

  // 采购管理
  listPurOrders: (params?: any) => http.get<any, any>('/scm/pur/orders', { params }),
  getPurOrder: (id: string) => http.get<any, any>(`/scm/pur/orders/${id}`),
  createPurOrder: (data: any) => http.post<any, any>('/scm/pur/orders', data),
  submitPurOrder: (id: string) => http.post<any, any>(`/scm/pur/orders/${id}/submit`),
  decidePurOrder: (id: string, decision: string, comment = '') =>
    http.post<any, any>(`/scm/pur/orders/${id}/decide`, { decision, comment }),
  listPurReceipts: (params?: any) => http.get<any, any>('/scm/pur/receipts', { params }),
  createPurReceipt: (data: any) => http.post<any, any>('/scm/pur/receipts', data),
  postPurReceipt: (id: string) => http.post<any, any>(`/scm/pur/receipts/${id}/post`),
  listPurReturns: (params?: any) => http.get<any, any>('/scm/pur/returns', { params }),
  createPurReturn: (data: any) => http.post<any, any>('/scm/pur/returns', data),

  // 销售与发货
  listSalOrders: (params?: any) => http.get<any, any>('/scm/sal/orders', { params }),
  getSalOrder: (id: string) => http.get<any, any>(`/scm/sal/orders/${id}`),
  createSalOrder: (data: any) => http.post<any, any>('/scm/sal/orders', data),
  submitSalOrder: (id: string) => http.post<any, any>(`/scm/sal/orders/${id}/submit`),
  decideSalOrder: (id: string, decision: string, comment = '') =>
    http.post<any, any>(`/scm/sal/orders/${id}/decide`, { decision, comment }),
  closeSalOrder: (id: string) => http.post<any, any>(`/scm/sal/orders/${id}/close`),
  listSalDeliveries: (params?: any) => http.get<any, any>('/scm/sal/deliveries', { params }),
  createSalDelivery: (data: any) => http.post<any, any>('/scm/sal/deliveries', data),
  postSalDelivery: (id: string) => http.post<any, any>(`/scm/sal/deliveries/${id}/post`),
  listShipments: (params?: any) => http.get<any, any>('/scm/sal/shipments', { params }),
  createShipment: (data: any) => http.post<any, any>('/scm/sal/shipments', data),
  signShipment: (id: string, signedBy: string) => http.post<any, any>(`/scm/sal/shipments/${id}/sign`, { signedBy }),
  listSalReturns: (params?: any) => http.get<any, any>('/scm/sal/returns', { params }),
  createSalReturn: (data: any) => http.post<any, any>('/scm/sal/returns', data),

  // BOM 与轻量生产
  listBOMs: () => http.get<any, any>('/scm/mfg/boms'),
  createBOM: (data: any) => http.post<any, any>('/scm/mfg/boms', data),
  listMfgOrders: (params?: any) => http.get<any, any>('/scm/mfg/orders', { params }),
  createMfgOrder: (data: any) => http.post<any, any>('/scm/mfg/orders', data),
  issueMfgMaterials: (id: string) => http.post<any, any>(`/scm/mfg/orders/${id}/issue`),
  completeMfgOrder: (id: string, qty: string, batchNo = '') =>
    http.post<any, any>(`/scm/mfg/orders/${id}/complete`, { qty, batchNo })
}
