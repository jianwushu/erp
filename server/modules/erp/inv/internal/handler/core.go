package handler

import (
	"strconv"
	"strings"

	invtypes "base-admin/modules/erp/inv/internal/types"
	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) GetStockDetail(c *gin.Context) {
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil || itemID == nil {
		httpx.Fail(c, httpx.BadRequest("itemId 参数无效或缺失"))
		return
	}
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("ledgerLimit", "50"))
	resp, err := h.svc.GetStockDetail(c.Request.Context(), *itemID, whID, limit)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ListStocks(c *gin.Context) {
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	locID, err := parseOptionalUUID(c.Query("locationId"), "locationId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	batchID, err := parseOptionalUUID(c.Query("batchId"), "batchId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page, pageSize := parsePageParams(c)
	onlyNonZero := c.Query("onlyNonZero") == "true"
	includeDraft := c.Query("includeDraft") == "true"

	items, total, err := h.svc.ListStocks(c.Request.Context(), invtypes.StockQuery{
		WarehouseID:  whID,
		ItemID:       itemID,
		LocationID:   locID,
		BatchID:      batchID,
		StockStatus:  strings.TrimSpace(c.Query("stockStatus")),
		OnlyNonZero:  onlyNonZero,
		IncludeDraft: includeDraft,
		Page:         page,
		PageSize:     pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	writePaged(c, items, total, page, pageSize)
}

func (h *Handler) ListLedgers(c *gin.Context) {
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	locID, err := parseOptionalUUID(c.Query("locationId"), "locationId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	batchID, err := parseOptionalUUID(c.Query("batchId"), "batchId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	dateFrom, err := parseOptionalDate(c.Query("dateFrom"), "dateFrom")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	dateTo, err := parseOptionalDate(c.Query("dateTo"), "dateTo")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page, pageSize := parsePageParams(c)

	items, total, err := h.svc.ListLedgers(c.Request.Context(), invtypes.LedgerQuery{
		WarehouseID: whID,
		LocationID:  locID,
		ItemID:      itemID,
		BatchID:     batchID,
		BillType:    strings.TrimSpace(c.Query("billType")),
		BillNo:      strings.TrimSpace(c.Query("billNo")),
		Direction:   strings.TrimSpace(c.Query("direction")),
		DateFrom:    dateFrom,
		DateTo:      dateTo,
		Page:        page,
		PageSize:    pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	writePaged(c, items, total, page, pageSize)
}

func (h *Handler) ListReserves(c *gin.Context) {
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page, pageSize := parsePageParams(c)

	items, total, err := h.svc.ListReserves(c.Request.Context(), invtypes.ReserveQuery{
		WarehouseID: whID,
		ItemID:      itemID,
		BillType:    strings.TrimSpace(c.Query("billType")),
		BillNo:      strings.TrimSpace(c.Query("billNo")),
		Status:      strings.TrimSpace(c.Query("status")),
		PlanTrackNo: strings.TrimSpace(c.Query("planTrackNo")),
		Page:        page,
		PageSize:    pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	writePaged(c, items, total, page, pageSize)
}

func (h *Handler) ListBatches(c *gin.Context) {
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page, pageSize := parsePageParams(c)

	items, total, err := h.svc.ListBatches(c.Request.Context(), invtypes.BatchQuery{
		ItemID:   itemID,
		BatchNo:  strings.TrimSpace(c.Query("batchNo")),
		Status:   strings.TrimSpace(c.Query("status")),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	writePaged(c, items, total, page, pageSize)
}

func (h *Handler) ListSerials(c *gin.Context) {
	whID, err := parseOptionalUUID(c.Query("warehouseId"), "warehouseId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	itemID, err := parseOptionalUUID(c.Query("itemId"), "itemId")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page, pageSize := parsePageParams(c)

	items, total, err := h.svc.ListSerials(c.Request.Context(), invtypes.SerialQuery{
		WarehouseID: whID,
		ItemID:      itemID,
		SerialNo:    strings.TrimSpace(c.Query("serialNo")),
		Status:      strings.TrimSpace(c.Query("status")),
		Page:        page,
		PageSize:    pageSize,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	writePaged(c, items, total, page, pageSize)
}

func (h *Handler) GetSerialTrace(c *gin.Context) {
	resp, err := h.svc.GetSerialTrace(c.Request.Context(), c.Param("serialNo"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, resp)
}
