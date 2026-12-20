package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	purapi "base-admin/modules/scm/pur/api"
	"base-admin/modules/scm/pur/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/billtype"
	"base-admin/pkg/erpkit/docstate"
	"base-admin/pkg/erpkit/mask"
	"base-admin/pkg/erpkit/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ============================================================================
// 采购发运管理（pur_shipment）：关联多张采购订单（M:N，支持单 PO 多运单号与多 PO 合发）、
// 承运商/运单号、预计到货日、运费承担、发运与到货签收回执。
// ============================================================================

type ShipmentFilter struct {
	Keyword    string
	SupplierID *uuid.UUID
	OrderID    *uuid.UUID
	ShipStatus string
	Status     string
	Page       int
	PageSize   int
}

type SaveShipmentReq struct {
	SupplierID        uuid.UUID       `json:"supplierId"`
	WarehouseID       *uuid.UUID      `json:"warehouseId,omitempty"`
	OrderIDs          []uuid.UUID     `json:"orderIds"`
	ReceiptIDs        []uuid.UUID     `json:"receiptIds"`
	Carrier           string          `json:"carrier"`
	TrackingNo        string          `json:"trackingNo"`
	ExpectedArrivalAt *time.Time      `json:"expectedArrivalAt,omitempty"`
	SenderName        string          `json:"senderName"`
	SenderPhone       string          `json:"senderPhone"`
	ShippingAddress   string          `json:"shippingAddress"`
	FreightAmount     decimal.Decimal `json:"freightAmount"`
	FreightPayer      string          `json:"freightPayer"`
	Remark            string          `json:"remark"`
}

type DispatchShipmentReq struct {
	Carrier           string     `json:"carrier"`
	TrackingNo        string     `json:"trackingNo"`
	ExpectedArrivalAt *time.Time `json:"expectedArrivalAt,omitempty"`
}

type ShipmentDTO struct {
	ID                uuid.UUID        `json:"id"`
	ShipmentNo        string           `json:"shipmentNo"`
	SupplierID        uuid.UUID        `json:"supplierId"`
	SupplierName      string           `json:"supplierName,omitempty"`
	WarehouseID       *uuid.UUID       `json:"warehouseId,omitempty"`
	OrderIDs          []uuid.UUID      `json:"orderIds"`
	OrderNos          string           `json:"orderNos"`
	ReceiptIDs        []uuid.UUID      `json:"receiptIds"`
	ReceiptNos        string           `json:"receiptNos"`
	Carrier           string           `json:"carrier"`
	TrackingNo        string           `json:"trackingNo"`
	ShipStatus        string           `json:"shipStatus"`
	Status            string           `json:"status"`
	StatusLabel       string           `json:"statusLabel"`
	StatusTag         string           `json:"statusTag"`
	ShippedAt         *time.Time       `json:"shippedAt,omitempty"`
	ExpectedArrivalAt *time.Time       `json:"expectedArrivalAt,omitempty"`
	DeliveredAt       *time.Time       `json:"deliveredAt,omitempty"`
	SenderName        string           `json:"senderName"`
	SenderPhone       *string          `json:"senderPhone,omitempty" mask:"erp:field:partner_contact" sens:"S3"`
	ShippingAddress   string           `json:"shippingAddress" sens:"S3"`
	FreightAmount     *decimal.Decimal `json:"freightAmount,omitempty" mask:"erp:field:pur_price" sens:"S2"`
	FreightPayer      string           `json:"freightPayer"`
	ReceiptNote       string           `json:"receiptNote"`
	Remark            string           `json:"remark"`
	CreatedAt         time.Time        `json:"createdAt"`
}

func (s *Service) ListShipments(ctx context.Context, f ShipmentFilter) ([]ShipmentDTO, int64, error) {
	page, size := NormalizePage(f.Page, f.PageSize)
	q := pgdb.DB(ctx).Model(&model.PurShipment{})
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("shipment_no ILIKE ? OR tracking_no ILIKE ? OR carrier ILIKE ? OR order_nos ILIKE ?", like, like, like, like)
	}
	if f.SupplierID != nil && *f.SupplierID != uuid.Nil {
		q = q.Where("supplier_id = ?", *f.SupplierID)
	}
	if f.OrderID != nil && *f.OrderID != uuid.Nil {
		q = q.Where("order_ids ILIKE ?", "%"+f.OrderID.String()+"%")
	}
	if st := strings.TrimSpace(f.ShipStatus); st != "" {
		q = q.Where("ship_status = ?", st)
	}
	if st := strings.TrimSpace(f.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.PurShipment, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		q = q.Where(cond)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PurShipment
	if err := q.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]ShipmentDTO, 0, len(rows))
	for i := range rows {
		dto := s.toShipmentDTO(ctx, &rows[i])
		mask.Apply(ctx, &dto)
		out = append(out, dto)
	}
	return out, total, nil
}

func (s *Service) GetShipment(ctx context.Context, id uuid.UUID) (*ShipmentDTO, error) {
	var row model.PurShipment
	if err := pgdb.DB(ctx).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("采购发运记录不存在")
		}
		return nil, err
	}
	dto := s.toShipmentDTO(ctx, &row)
	mask.Apply(ctx, &dto)
	return &dto, nil
}

func (s *Service) CreateShipment(ctx context.Context, req SaveShipmentReq) (*ShipmentDTO, error) {
	if req.SupplierID == uuid.Nil {
		return nil, httpx.BadRequest("供应商不能为空")
	}
	payer := normalizeFreightPayer(req.FreightPayer)
	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		no, err := s.nextCode(txCtx, billtype.PurShipment, "PSH")
		if err != nil {
			return err
		}
		orderIDsJSON, orderNos := s.resolvePurOrderRefs(txCtx, req.OrderIDs)
		receiptIDsJSON, receiptNos := s.resolvePurReceiptRefs(txCtx, req.ReceiptIDs)
		hdr := model.PurShipment{
			ShipmentNo:        no,
			SupplierID:        req.SupplierID,
			WarehouseID:       req.WarehouseID,
			OrderIDs:          orderIDsJSON,
			OrderNos:          orderNos,
			ReceiptIDs:        receiptIDsJSON,
			ReceiptNos:        receiptNos,
			Carrier:           strings.TrimSpace(req.Carrier),
			TrackingNo:        strings.TrimSpace(req.TrackingNo),
			ShipStatus:        purapi.ShipStatusPending,
			ExpectedArrivalAt: req.ExpectedArrivalAt,
			SenderName:        strings.TrimSpace(req.SenderName),
			SenderPhone:       strings.TrimSpace(req.SenderPhone),
			ShippingAddress:   strings.TrimSpace(req.ShippingAddress),
			FreightAmount:     money.RoundAmount(req.FreightAmount),
			FreightPayer:      payer,
			Remark:            strings.TrimSpace(req.Remark),
		}
		if err := pgdb.DB(txCtx).Create(&hdr).Error; err != nil {
			return err
		}
		if err := s.syncPurShipmentLinks(txCtx, hdr.ID, hdr.ShipStatus, req.OrderIDs, req.ReceiptIDs); err != nil {
			return err
		}
		if s.bill != nil {
			_ = s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType: billtype.PurShipment,
				BillID:   hdr.ID,
				BillNo:   hdr.ShipmentNo,
				Action:   docstate.ActionSave,
				ToStatus: hdr.ShipStatus,
				Comment:  "创建采购发运记录",
			})
		}
		createdID = hdr.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetShipment(ctx, createdID)
}

func (s *Service) UpdateShipment(ctx context.Context, id uuid.UUID, req SaveShipmentReq) (*ShipmentDTO, error) {
	if req.SupplierID == uuid.Nil {
		return nil, httpx.BadRequest("供应商不能为空")
	}
	payer := normalizeFreightPayer(req.FreightPayer)
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.PurShipment
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("采购发运记录不存在")
			}
			return err
		}
		if hdr.ShipStatus == purapi.ShipStatusShipped || hdr.ShipStatus == purapi.ShipStatusDelivered || hdr.ShipStatus == "cancelled" {
			return httpx.BadRequest("已发货、已签收或已取消的发运记录不可修改")
		}
		orderIDsJSON, orderNos := s.resolvePurOrderRefs(txCtx, req.OrderIDs)
		receiptIDsJSON, receiptNos := s.resolvePurReceiptRefs(txCtx, req.ReceiptIDs)
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"supplier_id":         req.SupplierID,
			"warehouse_id":        req.WarehouseID,
			"order_ids":           orderIDsJSON,
			"order_nos":           orderNos,
			"receipt_ids":         receiptIDsJSON,
			"receipt_nos":         receiptNos,
			"carrier":             strings.TrimSpace(req.Carrier),
			"tracking_no":         strings.TrimSpace(req.TrackingNo),
			"expected_arrival_at": req.ExpectedArrivalAt,
			"sender_name":         strings.TrimSpace(req.SenderName),
			"sender_phone":        strings.TrimSpace(req.SenderPhone),
			"shipping_address":    strings.TrimSpace(req.ShippingAddress),
			"freight_amount":      money.RoundAmount(req.FreightAmount),
			"freight_payer":       payer,
			"remark":              strings.TrimSpace(req.Remark),
			"version":             hdr.Version + 1,
		}).Error; err != nil {
			return err
		}
		return s.syncPurShipmentLinks(txCtx, hdr.ID, hdr.ShipStatus, req.OrderIDs, req.ReceiptIDs)
	})
	if err != nil {
		return nil, err
	}
	return s.GetShipment(ctx, id)
}

func (s *Service) DeleteShipment(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.PurShipment
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("采购发运记录不存在")
			}
			return err
		}
		if hdr.ShipStatus == purapi.ShipStatusShipped || hdr.ShipStatus == purapi.ShipStatusDelivered {
			return httpx.BadRequest("已发运或已签收的物流记录需保留历史，禁止删除")
		}
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.PurShipment, id); err != nil {
				return err
			}
		}
		return pgdb.DB(txCtx).Delete(&hdr).Error
	})
}

func (s *Service) DispatchShipment(ctx context.Context, id uuid.UUID, req DispatchShipmentReq) (*ShipmentDTO, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.PurShipment
		if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("采购发运记录不存在")
			}
			return err
		}
		if hdr.ShipStatus != purapi.ShipStatusPending {
			return httpx.BadRequest("仅待发运状态的记录可执行确认发运")
		}
		now := time.Now()
		updates := map[string]any{
			"ship_status": purapi.ShipStatusShipped,
			"shipped_at":  &now,
			"version":     gorm.Expr("version + 1"),
		}
		if c := strings.TrimSpace(req.Carrier); c != "" {
			updates["carrier"] = c
		}
		if t := strings.TrimSpace(req.TrackingNo); t != "" {
			updates["tracking_no"] = t
		}
		if req.ExpectedArrivalAt != nil {
			updates["expected_arrival_at"] = req.ExpectedArrivalAt
		}
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(updates).Error; err != nil {
			return err
		}
		if s.bill != nil {
			_ = s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:   billtype.PurShipment,
				BillID:     hdr.ID,
				BillNo:     hdr.ShipmentNo,
				Action:     "dispatch",
				FromStatus: hdr.ShipStatus,
				ToStatus:   purapi.ShipStatusShipped,
				Comment:    "确认供应商发运",
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetShipment(ctx, id)
}

func (s *Service) DeliverShipment(ctx context.Context, id uuid.UUID, receiptNote string) (*ShipmentDTO, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.PurShipment
		if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("采购发运记录不存在")
			}
			return err
		}
		if hdr.ShipStatus != purapi.ShipStatusPending && hdr.ShipStatus != purapi.ShipStatusShipped {
			return httpx.BadRequest("当前状态不允许确认签收")
		}
		now := time.Now()
		updates := map[string]any{
			"ship_status":  purapi.ShipStatusDelivered,
			"delivered_at": &now,
			"receipt_note": strings.TrimSpace(receiptNote),
			"version":      gorm.Expr("version + 1"),
		}
		if hdr.ShippedAt == nil {
			updates["shipped_at"] = &now
		}
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(updates).Error; err != nil {
			return err
		}
		if s.bill != nil {
			_ = s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:   billtype.PurShipment,
				BillID:     hdr.ID,
				BillNo:     hdr.ShipmentNo,
				Action:     "deliver",
				FromStatus: hdr.ShipStatus,
				ToStatus:   purapi.ShipStatusDelivered,
				Comment:    strings.TrimSpace(receiptNote),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetShipment(ctx, id)
}

func normalizeFreightPayer(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case purapi.FreightPayerBuyer:
		return purapi.FreightPayerBuyer
	default:
		return purapi.FreightPayerSupplier
	}
}

func (s *Service) resolvePurOrderRefs(ctx context.Context, ids []uuid.UUID) (string, string) {
	if len(ids) == 0 {
		return "[]", ""
	}
	b, _ := json.Marshal(ids)
	var rows []model.PurOrder
	_ = pgdb.DB(ctx).Select("bill_no").Where("id IN ?", ids).Find(&rows).Error
	nos := make([]string, 0, len(rows))
	for _, o := range rows {
		nos = append(nos, o.BillNo)
	}
	return string(b), strings.Join(nos, ", ")
}

func (s *Service) resolvePurReceiptRefs(ctx context.Context, ids []uuid.UUID) (string, string) {
	if len(ids) == 0 {
		return "[]", ""
	}
	b, _ := json.Marshal(ids)
	var rows []model.PurReceipt
	_ = pgdb.DB(ctx).Select("bill_no").Where("id IN ?", ids).Find(&rows).Error
	nos := make([]string, 0, len(rows))
	for _, r := range rows {
		nos = append(nos, r.BillNo)
	}
	return string(b), strings.Join(nos, ", ")
}

// syncPurShipmentLinks 将采购发运单与关联的采购订单（及可选入库单）写入 bill_link（TraceOnly=true），纳入全链路追溯图谱。
func (s *Service) syncPurShipmentLinks(txCtx context.Context, shipmentID uuid.UUID, status string, orderIDs, receiptIDs []uuid.UUID) error {
	if s.bill == nil {
		return nil
	}
	if err := s.bill.UnlinkTarget(txCtx, billtype.PurShipment, shipmentID); err != nil {
		return err
	}
	links := make([]billapi.LinkInput, 0, len(orderIDs)+len(receiptIDs))
	seenOrder := make(map[uuid.UUID]struct{}, len(orderIDs))
	for _, oid := range orderIDs {
		if oid == uuid.Nil {
			continue
		}
		if _, dup := seenOrder[oid]; dup {
			continue
		}
		seenOrder[oid] = struct{}{}
		links = append(links, billapi.LinkInput{
			SrcType:   billtype.PurOrder,
			SrcID:     oid,
			SrcLineID: oid,
			TgtLineID: shipmentID,
			Qty:       decimal.NewFromInt(1),
			RuleCode:  "pur_order_to_shipment",
			TraceOnly: true,
		})
	}
	seenReceipt := make(map[uuid.UUID]struct{}, len(receiptIDs))
	for _, rid := range receiptIDs {
		if rid == uuid.Nil {
			continue
		}
		if _, dup := seenReceipt[rid]; dup {
			continue
		}
		seenReceipt[rid] = struct{}{}
		links = append(links, billapi.LinkInput{
			SrcType:   billtype.PurReceipt,
			SrcID:     rid,
			SrcLineID: rid,
			TgtLineID: shipmentID,
			Qty:       decimal.NewFromInt(1),
			RuleCode:  "pur_receipt_to_shipment",
			TraceOnly: true,
		})
	}
	if len(links) == 0 {
		return nil
	}
	return s.bill.Link(txCtx, billtype.PurShipment, shipmentID, status, links)
}

func (s *Service) toShipmentDTO(ctx context.Context, r *model.PurShipment) ShipmentDTO {
	var oids []uuid.UUID
	_ = json.Unmarshal([]byte(r.OrderIDs), &oids)
	if oids == nil {
		oids = []uuid.UUID{}
	}
	var rids []uuid.UUID
	_ = json.Unmarshal([]byte(r.ReceiptIDs), &rids)
	if rids == nil {
		rids = []uuid.UUID{}
	}
	proj := docstate.Project(billtype.PurShipment, docstate.Facts{ShipStatus: r.ShipStatus})
	var phonePtr *string
	if r.SenderPhone != "" {
		p := r.SenderPhone
		phonePtr = &p
	}
	freight := r.FreightAmount
	dto := ShipmentDTO{
		ID:                r.ID,
		ShipmentNo:        r.ShipmentNo,
		SupplierID:        r.SupplierID,
		WarehouseID:       r.WarehouseID,
		OrderIDs:          oids,
		OrderNos:          r.OrderNos,
		ReceiptIDs:        rids,
		ReceiptNos:        r.ReceiptNos,
		Carrier:           r.Carrier,
		TrackingNo:        r.TrackingNo,
		ShipStatus:        r.ShipStatus,
		Status:            string(proj.Status),
		StatusLabel:       proj.Label,
		StatusTag:         proj.Tag,
		ShippedAt:         r.ShippedAt,
		ExpectedArrivalAt: r.ExpectedArrivalAt,
		DeliveredAt:       r.DeliveredAt,
		SenderName:        r.SenderName,
		SenderPhone:       phonePtr,
		ShippingAddress:   r.ShippingAddress,
		FreightAmount:     &freight,
		FreightPayer:      r.FreightPayer,
		ReceiptNote:       r.ReceiptNote,
		Remark:            r.Remark,
		CreatedAt:         r.CreatedAt,
	}
	if s.mdm != nil {
		if sup, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeSupplier, r.SupplierID); err == nil && sup != nil {
			dto.SupplierName = sup.Name
		}
	}
	return dto
}
