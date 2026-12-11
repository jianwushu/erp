package scm

import (
	"github.com/erp-base/appkit/approval"
	"github.com/erp-base/appkit/authz"
	"github.com/erp-base/appkit/coderule"
	"github.com/erp-base/appkit/event"
	"github.com/erp-base/appkit/httpx"
	"github.com/erp-base/appkit/pgdb"
	"github.com/erp-base/appkit/tenant"
	"github.com/erp-base/erp-server/internal/modules/scm/inventory"
	"github.com/erp-base/erp-server/internal/modules/scm/master"
	"github.com/erp-base/erp-server/internal/modules/scm/production"
	"github.com/erp-base/erp-server/internal/modules/scm/purchase"
	"github.com/erp-base/erp-server/internal/modules/scm/report"
	"github.com/erp-base/erp-server/internal/modules/scm/sales"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Module 粗粒度供应链一体化模块（内部按 master/inventory/purchase/sales/production 分包，共享同事务与主数据）。
type Module struct {
	tx          *pgdb.TxManager
	authzReg    *authz.Registry
	masterSvc   *master.Service
	invCore     *inventory.Core
	invOps      *inventory.OpsService
	purchaseSvc *purchase.Service
	salesSvc    *sales.Service
	prodSvc     *production.Service
	reportSvc   *report.Service
}

func NewModule(
	tx *pgdb.TxManager,
	codeGen *coderule.Generator,
	gw approval.Gateway,
	evBus *event.Bus,
	authzReg *authz.Registry,
) *Module {
	mSvc := master.NewService(tx)
	invCore := inventory.NewCore(tx, mSvc, evBus)
	invOps := inventory.NewOpsService(tx, invCore, codeGen)
	purSvc := purchase.NewService(tx, codeGen, mSvc, invCore, gw, evBus)
	salSvc := sales.NewService(tx, codeGen, mSvc, invCore, gw, evBus)
	prodSvc := production.NewService(tx, codeGen, mSvc, invCore, evBus)
	rptSvc := report.NewService(tx)
	return &Module{
		tx:          tx,
		authzReg:    authzReg,
		masterSvc:   mSvc,
		invCore:     invCore,
		invOps:      invOps,
		purchaseSvc: purSvc,
		salesSvc:    salSvc,
		prodSvc:     prodSvc,
		reportSvc:   rptSvc,
	}
}

func (m *Module) Name() string { return "scm" }

func (m *Module) OptionDeps() []authz.OptionDep {
	return []authz.OptionDep{
		{OptionPerm: "scm:item:list", GrantedByAny: []string{"scm:po:list", "scm:po:add", "scm:so:list", "scm:so:add", "scm:inv:stock", "scm:inv:ops", "scm:mfg:list"}},
		{OptionPerm: "scm:partner:list", GrantedByAny: []string{"scm:po:list", "scm:po:add", "scm:so:list", "scm:so:add"}},
		{OptionPerm: "scm:warehouse:list", GrantedByAny: []string{"scm:po:list", "scm:po:add", "scm:so:list", "scm:so:add", "scm:inv:stock", "scm:inv:ops", "scm:mfg:list", "sys:rbac:manage"}},
	}
}

func (m *Module) RegisterRoutes(_ *gin.RouterGroup, authed *gin.RouterGroup) {
	perm := func(p string) gin.HandlerFunc { return httpx.RequirePerm(m.authzReg, p) }
	anyPerm := func(ps ...string) gin.HandlerFunc { return httpx.RequireAnyPerm(m.authzReg, ps...) }

	g := authed.Group("/scm")

	// 1. 驾驶舱与看板汇总（任意已登录用户可见自身概览）
	g.GET("/dashboard", m.dashboard)

	// 2. 基础资料中心 (master)
	mg := g.Group("/master")
	mg.GET("/units", anyPerm("scm:item:list", "scm:item:add", "scm:po:add", "scm:so:add"), m.listUnits)
	mg.POST("/units", perm("scm:item:add"), m.createUnit)
	mg.GET("/items", perm("scm:item:list"), m.listItems)
	mg.POST("/items", perm("scm:item:add"), m.createItem)
	mg.PUT("/items/:id", perm("scm:item:add"), m.updateItem)
	mg.GET("/suppliers", perm("scm:partner:list"), m.listSuppliers)
	mg.POST("/suppliers", perm("scm:partner:list"), m.createSupplier)
	mg.GET("/customers", perm("scm:partner:list"), m.listCustomers)
	mg.POST("/customers", perm("scm:partner:list"), m.createCustomer)
	mg.GET("/warehouses", perm("scm:warehouse:list"), m.listWarehouses)
	mg.POST("/warehouses", perm("scm:warehouse:list"), m.createWarehouse)

	// 3. 库存业务核心与库内作业 (inventory)
	ig := g.Group("/inv")
	ig.GET("/stocks", perm("scm:inv:stock"), m.listStocks)
	ig.GET("/ledgers", perm("scm:inv:ledger"), m.listLedgers)
	ig.GET("/trace", perm("scm:inv:ops"), m.traceInventory)
	ig.POST("/quick-in", perm("scm:inv:ops"), m.quickStockIn)
	ig.GET("/other-io", perm("scm:inv:ops"), m.listOtherIO)
	ig.POST("/other-io", perm("scm:inv:ops"), m.createOtherIO)
	ig.GET("/transfers", perm("scm:inv:ops"), m.listTransfers)
	ig.POST("/transfers", perm("scm:inv:ops"), m.createTransfer)
	ig.POST("/transfers/:id/ship", perm("scm:inv:ops"), m.shipTransfer)
	ig.POST("/transfers/:id/receive", perm("scm:inv:ops"), m.receiveTransfer)
	ig.GET("/stocktakes", perm("scm:inv:ops"), m.listStocktakes)
	ig.POST("/stocktakes", perm("scm:inv:ops"), m.createStocktake)
	ig.GET("/stocktakes/:id", perm("scm:inv:ops"), m.getStocktake)
	ig.POST("/stocktakes/:id/post", perm("scm:inv:ops"), m.postStocktake)

	// 4. 采购管理 (purchase)
	pg := g.Group("/pur")
	pg.GET("/orders", perm("scm:po:list"), m.listPurOrders)
	pg.POST("/orders", perm("scm:po:add"), m.createPurOrder)
	pg.GET("/orders/:id", perm("scm:po:list"), m.getPurOrder)
	pg.POST("/orders/:id/submit", perm("scm:po:add"), m.submitPurOrder)
	pg.POST("/orders/:id/decide", perm("scm:po:approve"), m.decidePurOrder)
	pg.GET("/receipts", anyPerm("scm:po:list", "scm:grn:post"), m.listPurReceipts)
	pg.POST("/receipts", perm("scm:grn:post"), m.createPurReceipt)
	pg.POST("/receipts/:id/post", perm("scm:grn:post"), m.postPurReceipt)
	pg.GET("/returns", anyPerm("scm:po:list", "scm:grn:post"), m.listPurReturns)
	pg.POST("/returns", perm("scm:grn:post"), m.createPurReturn)

	// 5. 销售与发货 (sales)
	sg := g.Group("/sal")
	sg.GET("/orders", perm("scm:so:list"), m.listSalOrders)
	sg.POST("/orders", perm("scm:so:add"), m.createSalOrder)
	sg.GET("/orders/:id", perm("scm:so:list"), m.getSalOrder)
	sg.POST("/orders/:id/submit", perm("scm:so:add"), m.submitSalOrder)
	sg.POST("/orders/:id/decide", perm("scm:so:approve"), m.decideSalOrder)
	sg.POST("/orders/:id/close", perm("scm:so:approve"), m.closeSalOrder)
	sg.GET("/deliveries", anyPerm("scm:so:list", "scm:dn:post", "scm:shipment:list"), m.listSalDeliveries)
	sg.POST("/deliveries", perm("scm:dn:post"), m.createSalDelivery)
	sg.POST("/deliveries/:id/post", perm("scm:dn:post"), m.postSalDelivery)
	sg.GET("/shipments", perm("scm:shipment:list"), m.listShipments)
	sg.POST("/shipments", perm("scm:shipment:list"), m.createShipment)
	sg.POST("/shipments/:id/sign", perm("scm:shipment:list"), m.signShipment)
	sg.GET("/returns", anyPerm("scm:so:list", "scm:shipment:list"), m.listSalReturns)
	sg.POST("/returns", perm("scm:dn:post"), m.createSalReturn)

	// 6. BOM 与轻量生产 (production)
	fg := g.Group("/mfg")
	fg.GET("/boms", perm("scm:mfg:list"), m.listBOMs)
	fg.POST("/boms", perm("scm:mfg:list"), m.createBOM)
	fg.GET("/orders", perm("scm:mfg:list"), m.listMfgOrders)
	fg.POST("/orders", perm("scm:mfg:list"), m.createMfgOrder)
	fg.POST("/orders/:id/issue", perm("scm:mfg:list"), m.issueMfgMaterials)
	fg.POST("/orders/:id/complete", perm("scm:mfg:list"), m.completeMfgOrder)

	// 7. 供应链报表与预警 (report)
	rg := g.Group("/rpt")
	rg.GET("/stock-io", perm("scm:report:view"), m.reportStockIO)
	rg.GET("/alerts", perm("scm:report:view"), m.reportAlerts)
}

// ==================== 驾驶舱汇总 ====================

func (m *Module) dashboard(c *gin.Context) {
	ctx := c.Request.Context()
	db, err := m.tx.ReadDB(ctx)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		httpx.Fail(c, err)
		return
	}

	var itemCount, pendingPO, pendingSO, lowStockCount int64
	_ = db.Table("scm_item").Where("tenant_id = ? AND deleted_at IS NULL", tid).Count(&itemCount).Error
	_ = db.Table("pur_order").Where("tenant_id = ? AND status IN ? AND deleted_at IS NULL", tid, []string{"pending", "approved", "partial_received"}).Count(&pendingPO).Error
	_ = db.Table("sal_order").Where("tenant_id = ? AND status IN ? AND deleted_at IS NULL", tid, []string{"pending", "approved", "partial_shipped"}).Count(&pendingSO).Error
	_ = db.Table("scm_item i").
		Joins("LEFT JOIN (SELECT item_id, SUM(on_hand_qty) AS total_qty FROM inv_stock WHERE tenant_id = ? GROUP BY item_id) s ON s.item_id = i.id", tid).
		Where("i.tenant_id = ? AND i.deleted_at IS NULL AND i.min_stock > 0 AND COALESCE(s.total_qty, 0) < i.min_stock", tid).
		Count(&lowStockCount).Error

	httpx.OK(c, gin.H{
		"itemCount":     itemCount,
		"pendingPO":     pendingPO,
		"pendingSO":     pendingSO,
		"lowStockCount": lowStockCount,
	})
}

// ==================== 基础资料 Handlers ====================

func (m *Module) listUnits(c *gin.Context) {
	list, err := m.masterSvc.ListUnits(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (m *Module) createUnit(c *gin.Context) {
	var req master.Unit
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("单位参数无效"))
		return
	}
	if err := m.masterSvc.CreateUnit(c.Request.Context(), &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, req)
}

func (m *Module) listItems(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.masterSvc.ListItems(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) createItem(c *gin.Context) {
	var req master.Item
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("物料参数无效"))
		return
	}
	if err := m.masterSvc.CreateItem(c.Request.Context(), &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, req)
}

func (m *Module) updateItem(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效物料 ID"))
		return
	}
	var patch map[string]any
	if err := c.ShouldBindJSON(&patch); err != nil {
		httpx.Fail(c, httpx.BadRequest("参数无效"))
		return
	}
	delete(patch, "id")
	delete(patch, "tenant_id")
	if err := m.masterSvc.UpdateItem(c.Request.Context(), id, patch); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) listSuppliers(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.masterSvc.ListSuppliers(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) createSupplier(c *gin.Context) {
	var req master.Supplier
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("供应商参数无效"))
		return
	}
	if err := m.masterSvc.CreateSupplier(c.Request.Context(), &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, req)
}

func (m *Module) listCustomers(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.masterSvc.ListCustomers(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) createCustomer(c *gin.Context) {
	var req master.Customer
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("客户参数无效"))
		return
	}
	if err := m.masterSvc.CreateCustomer(c.Request.Context(), &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, req)
}

func (m *Module) listWarehouses(c *gin.Context) {
	list, err := m.masterSvc.ListWarehouses(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (m *Module) createWarehouse(c *gin.Context) {
	var req master.Warehouse
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("仓库参数无效"))
		return
	}
	if err := m.masterSvc.CreateWarehouse(c.Request.Context(), &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, req)
}

// ==================== 库存核心 Handlers ====================

func (m *Module) listStocks(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	var whID *uuid.UUID
	if raw := c.Query("warehouseId"); raw != "" {
		if parsed, err := uuid.Parse(raw); err == nil {
			whID = &parsed
		}
	}
	res, err := m.invCore.QueryStocks(c.Request.Context(), q, whID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) listLedgers(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.invCore.QueryLedgers(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) quickStockIn(c *gin.Context) {
	var req struct {
		WarehouseID uuid.UUID       `json:"warehouseId" binding:"required"`
		ItemID      uuid.UUID       `json:"itemId" binding:"required"`
		BatchNo     string          `json:"batchNo"`
		Qty         decimal.Decimal `json:"qty" binding:"required"`
		UnitCost    decimal.Decimal `json:"unitCost"`
		Remark      string          `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("期初入库参数无效"))
		return
	}
	bizID := pgdb.NewUUIDv7()
	res, err := m.invCore.PostStockIn(c.Request.Context(), inventory.PostMovementCmd{
		BizType: "other_in",
		BizID:   bizID,
		BizNo:   "IO-INIT-" + bizID.String()[:8],
		Lines: []inventory.MovementLine{{
			BizItemID:   pgdb.NewUUIDv7(),
			WarehouseID: req.WarehouseID,
			ItemID:      req.ItemID,
			BatchNo:     req.BatchNo,
			BaseQty:     req.Qty,
			UnitCost:    req.UnitCost,
			Remark:      req.Remark,
		}},
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ==================== 采购 Handlers ====================

func (m *Module) listPurOrders(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.purchaseSvc.ListOrders(c.Request.Context(), q, c.Query("status"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) createPurOrder(c *gin.Context) {
	var req purchase.CreateOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("采购订单参数无效"))
		return
	}
	res, err := m.purchaseSvc.CreateOrder(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) getPurOrder(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效订单 ID"))
		return
	}
	res, err := m.purchaseSvc.GetOrder(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) submitPurOrder(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效订单 ID"))
		return
	}
	if err := m.purchaseSvc.SubmitOrder(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) decidePurOrder(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效订单 ID"))
		return
	}
	var req struct {
		Decision string `json:"decision" binding:"required"` // approved / rejected / withdrawn
		Comment  string `json:"comment"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("审核参数无效"))
		return
	}
	if err := m.purchaseSvc.DecideOrder(c.Request.Context(), id, req.Decision, req.Comment); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) listPurReceipts(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.purchaseSvc.ListReceipts(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) createPurReceipt(c *gin.Context) {
	var req purchase.CreateReceiptReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("收货单参数无效"))
		return
	}
	res, err := m.purchaseSvc.CreateReceipt(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) postPurReceipt(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效收货单 ID"))
		return
	}
	if err := m.purchaseSvc.PostReceipt(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

// ==================== 销售 Handlers ====================

func (m *Module) listSalOrders(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.salesSvc.ListOrders(c.Request.Context(), q, c.Query("status"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) createSalOrder(c *gin.Context) {
	var req sales.CreateOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("销售订单参数无效"))
		return
	}
	res, err := m.salesSvc.CreateOrder(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) getSalOrder(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效订单 ID"))
		return
	}
	res, err := m.salesSvc.GetOrder(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) submitSalOrder(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效订单 ID"))
		return
	}
	if err := m.salesSvc.SubmitOrder(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) decideSalOrder(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效订单 ID"))
		return
	}
	var req struct {
		Decision string `json:"decision" binding:"required"`
		Comment  string `json:"comment"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("审核参数无效"))
		return
	}
	if err := m.salesSvc.DecideOrder(c.Request.Context(), id, req.Decision, req.Comment); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) closeSalOrder(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效订单 ID"))
		return
	}
	if err := m.salesSvc.CloseOrder(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) listSalDeliveries(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.salesSvc.ListDeliveries(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) createSalDelivery(c *gin.Context) {
	var req sales.CreateDeliveryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("出库单参数无效"))
		return
	}
	res, err := m.salesSvc.CreateDelivery(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) postSalDelivery(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效出库单 ID"))
		return
	}
	if err := m.salesSvc.PostDelivery(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
