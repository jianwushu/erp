package scm

import (
	"strconv"
	"time"

	"github.com/erp-base/appkit/httpx"
	"github.com/erp-base/erp-server/internal/modules/scm/inventory"
	"github.com/erp-base/erp-server/internal/modules/scm/production"
	"github.com/erp-base/erp-server/internal/modules/scm/purchase"
	"github.com/erp-base/erp-server/internal/modules/scm/sales"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ==================== 库存作业（其他出入库 / 调拨 / 盘点 / 追溯） ====================

func (m *Module) traceInventory(c *gin.Context) {
	kw := c.Query("keyword")
	if kw == "" {
		httpx.OK(c, []inventory.Ledger{})
		return
	}
	list, err := m.invOps.TraceByKeyword(c.Request.Context(), kw)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (m *Module) listOtherIO(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.invOps.ListOtherIO(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) createOtherIO(c *gin.Context) {
	var req inventory.CreateOtherIOReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("其他出入库参数无效"))
		return
	}
	res, err := m.invOps.CreateAndPostOtherIO(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) listTransfers(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.invOps.ListTransfers(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) createTransfer(c *gin.Context) {
	var req inventory.CreateTransferReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("调拨单参数无效"))
		return
	}
	res, err := m.invOps.CreateTransfer(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) shipTransfer(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效调拨单 ID"))
		return
	}
	if err := m.invOps.ShipTransfer(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) receiveTransfer(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效调拨单 ID"))
		return
	}
	if err := m.invOps.ReceiveTransfer(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) listStocktakes(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.invOps.ListStocktakes(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) createStocktake(c *gin.Context) {
	var req struct {
		WarehouseID uuid.UUID `json:"warehouseId" binding:"required"`
		BlindMode   bool      `json:"blindMode"`
		Remark      string    `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("盘点单参数无效"))
		return
	}
	res, err := m.invOps.CreateStocktake(c.Request.Context(), req.WarehouseID, req.BlindMode, req.Remark)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) getStocktake(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效盘点单 ID"))
		return
	}
	res, err := m.invOps.GetStocktake(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) postStocktake(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效盘点单 ID"))
		return
	}
	var req struct {
		Counts []inventory.StocktakeCountInput `json:"counts"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := m.invOps.PostStocktake(c.Request.Context(), id, req.Counts); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

// ==================== 采购退货 / 销售物流与退货 ====================

func (m *Module) listPurReturns(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.purchaseSvc.ListReturns(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) createPurReturn(c *gin.Context) {
	var req purchase.CreateReturnReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("采购退货参数无效"))
		return
	}
	res, err := m.purchaseSvc.CreateAndPostReturn(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) listShipments(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.salesSvc.ListShipments(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) createShipment(c *gin.Context) {
	var req sales.CreateShipmentReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("发货物流参数无效"))
		return
	}
	res, err := m.salesSvc.CreateShipment(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) signShipment(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效物流单 ID"))
		return
	}
	var req struct {
		SignedBy string `json:"signedBy"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := m.salesSvc.SignShipment(c.Request.Context(), id, req.SignedBy); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) listSalReturns(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.salesSvc.ListReturns(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) createSalReturn(c *gin.Context) {
	var req sales.CreateReturnReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("客户退货参数无效"))
		return
	}
	res, err := m.salesSvc.CreateAndPostReturn(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// ==================== BOM 与轻量生产 ====================

func (m *Module) listBOMs(c *gin.Context) {
	list, err := m.prodSvc.ListBOMs(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (m *Module) createBOM(c *gin.Context) {
	var req production.CreateBOMReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("BOM 参数无效"))
		return
	}
	res, err := m.prodSvc.CreateBOM(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) listMfgOrders(c *gin.Context) {
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := m.prodSvc.ListOrders(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) createMfgOrder(c *gin.Context) {
	var req struct {
		ItemID      uuid.UUID       `json:"itemId" binding:"required"`
		WarehouseID uuid.UUID       `json:"warehouseId" binding:"required"`
		BOMID       *uuid.UUID      `json:"bomId"`
		PlanQty     decimal.Decimal `json:"planQty" binding:"required"`
		Remark      string          `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("生产工单参数无效"))
		return
	}
	res, err := m.prodSvc.CreateOrder(c.Request.Context(), req.ItemID, req.WarehouseID, req.BOMID, req.PlanQty, req.Remark)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (m *Module) issueMfgMaterials(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效工单 ID"))
		return
	}
	if err := m.prodSvc.IssueMaterials(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) completeMfgOrder(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效工单 ID"))
		return
	}
	var req struct {
		Qty     decimal.Decimal `json:"qty" binding:"required"`
		BatchNo string          `json:"batchNo"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("完工入库参数无效"))
		return
	}
	if err := m.prodSvc.CompleteReceipt(c.Request.Context(), id, req.Qty, req.BatchNo); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

// ==================== 供应链报表与预警 ====================

func (m *Module) reportStockIO(c *gin.Context) {
	now := time.Now().UTC()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := now
	if raw := c.Query("startDate"); raw != "" {
		if t, err := time.Parse("2006-01-02", raw); err == nil {
			start = t
		}
	}
	if raw := c.Query("endDate"); raw != "" {
		if t, err := time.Parse("2006-01-02", raw); err == nil {
			end = t
		}
	}
	rows, err := m.reportSvc.StockIOSummary(c.Request.Context(), start, end)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rows)
}

func (m *Module) reportAlerts(c *gin.Context) {
	days := 30
	if raw := c.Query("days"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			days = n
		}
	}
	low, exp, err := m.reportSvc.Alerts(c.Request.Context(), days)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"lowStock": low, "nearExpiry": exp})
}
