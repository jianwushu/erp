package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	billapi "base-admin/modules/bill/api"
	mdmapi "base-admin/modules/mdm/api"
	salapi "base-admin/modules/scm/sal/api"
	"base-admin/modules/scm/sal/model"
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
// 发运管理（sal_shipment）：关联多张出库单、承运商/运单号、发运与签收回执
// ============================================================================

type ShipmentFilter struct {
	Keyword    string
	CustomerID *uuid.UUID
	OutboundID *uuid.UUID
	ShipStatus string
	Status     string
	Page       int
	PageSize   int
}

type SaveShipmentReq struct {
	CustomerID      uuid.UUID       `json:"customerId"`
	OutboundIDs     []uuid.UUID     `json:"outboundIds"`
	Carrier         string          `json:"carrier"`
	TrackingNo      string          `json:"trackingNo"`
	ReceiverName    string          `json:"receiverName"`
	ReceiverPhone   string          `json:"receiverPhone"`
	ShippingAddress string          `json:"shippingAddress"`
	FreightAmount   decimal.Decimal `json:"freightAmount"`
	Remark          string          `json:"remark"`
}

type ShipmentDTO struct {
	ID              uuid.UUID       `json:"id"`
	ShipmentNo      string          `json:"shipmentNo"`
	CustomerID      uuid.UUID       `json:"customerId"`
	CustomerName    string          `json:"customerName,omitempty"`
	OutboundIDs     []uuid.UUID     `json:"outboundIds"`
	OutboundNos     string          `json:"outboundNos"`
	Carrier         string          `json:"carrier"`
	TrackingNo      string          `json:"trackingNo"`
	ShipStatus      string          `json:"shipStatus"`
	Status          string          `json:"status"`
	StatusLabel     string          `json:"statusLabel"`
	StatusTag       string          `json:"statusTag"`
	ShippedAt       *time.Time      `json:"shippedAt,omitempty"`
	DeliveredAt     *time.Time      `json:"deliveredAt,omitempty"`
	ReceiverName    string          `json:"receiverName"`
	ReceiverPhone   *string          `json:"receiverPhone,omitempty" mask:"erp:field:partner_contact" sens:"S3"`
	ShippingAddress string           `json:"shippingAddress" sens:"S3"`
	FreightAmount   *decimal.Decimal `json:"freightAmount,omitempty" mask:"erp:field:sal_price" sens:"S2"`
	ReceiptNote     string           `json:"receiptNote"`
	Remark          string          `json:"remark"`
	CreatedAt       time.Time       `json:"createdAt"`
}

func (s *Service) ListShipments(ctx context.Context, f ShipmentFilter) ([]ShipmentDTO, int64, error) {
	page, size := NormalizePage(f.Page, f.PageSize)
	q := pgdb.DB(ctx).Model(&model.SalShipment{})
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		q = q.Where("shipment_no ILIKE ? OR tracking_no ILIKE ? OR carrier ILIKE ?", "%"+kw+"%", "%"+kw+"%", "%"+kw+"%")
	}
	if f.CustomerID != nil && *f.CustomerID != uuid.Nil {
		q = q.Where("customer_id = ?", *f.CustomerID)
	}
	if f.OutboundID != nil && *f.OutboundID != uuid.Nil {
		q = q.Where("outbound_ids ILIKE ?", "%"+f.OutboundID.String()+"%")
	}
	if st := strings.TrimSpace(f.ShipStatus); st != "" {
		q = q.Where("ship_status = ?", st)
	}
	if st := strings.TrimSpace(f.Status); st != "" {
		cond, err := docstate.FilterCond(billtype.SalShipment, docstate.Status(st))
		if err != nil {
			return nil, 0, httpx.BadRequest(err.Error())
		}
		q = q.Where(cond)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.SalShipment
	if err := q.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]ShipmentDTO, 0, len(rows))
	for _, r := range rows {
		dto := s.toShipmentDTO(ctx, &r)
		mask.Apply(ctx, &dto)
		out = append(out, dto)
	}
	return out, total, nil
}

func (s *Service) GetShipment(ctx context.Context, id uuid.UUID) (*ShipmentDTO, error) {
	var row model.SalShipment
	if err := pgdb.DB(ctx).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFound("发运记录不存在")
		}
		return nil, err
	}
	dto := s.toShipmentDTO(ctx, &row)
	mask.Apply(ctx, &dto)
	return &dto, nil
}

func (s *Service) CreateShipment(ctx context.Context, req SaveShipmentReq) (*ShipmentDTO, error) {
	if req.CustomerID == uuid.Nil {
		return nil, httpx.BadRequest("客户不能为空")
	}
	var createdID uuid.UUID
	err := s.inTx(ctx, func(txCtx context.Context) error {
		no, err := s.nextCode(txCtx, "sal_shipment", "SHP")
		if err != nil {
			return err
		}
		idsJSON, nos, err := s.validateAndResolveOutboundRefs(txCtx, req.CustomerID, req.OutboundIDs)
		if err != nil {
			return err
		}
		hdr := model.SalShipment{
			ShipmentNo:      no,
			CustomerID:      req.CustomerID,
			OutboundIDs:     idsJSON,
			OutboundNos:     nos,
			Carrier:         strings.TrimSpace(req.Carrier),
			TrackingNo:      strings.TrimSpace(req.TrackingNo),
			ShipStatus:      salapi.ShipStatusPending,
			ReceiverName:    strings.TrimSpace(req.ReceiverName),
			ReceiverPhone:   strings.TrimSpace(req.ReceiverPhone),
			ShippingAddress: strings.TrimSpace(req.ShippingAddress),
			FreightAmount:   money.RoundAmount(req.FreightAmount),
			Remark:          strings.TrimSpace(req.Remark),
		}
		if err := pgdb.DB(txCtx).Create(&hdr).Error; err != nil {
			return err
		}
		if err := s.syncShipmentLinks(txCtx, hdr.ID, hdr.ShipStatus, req.OutboundIDs); err != nil {
			return err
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
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalShipment
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("发运记录不存在")
			}
			return err
		}
		if hdr.ShipStatus == salapi.ShipStatusShipped || hdr.ShipStatus == salapi.ShipStatusDelivered || hdr.ShipStatus == "cancelled" {
			return httpx.BadRequest("已发货、已签收或已取消的发运记录不可修改")
		}
		idsJSON, nos, err := s.validateAndResolveOutboundRefs(txCtx, req.CustomerID, req.OutboundIDs)
		if err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"customer_id":      req.CustomerID,
			"outbound_ids":     idsJSON,
			"outbound_nos":     nos,
			"carrier":          strings.TrimSpace(req.Carrier),
			"tracking_no":      strings.TrimSpace(req.TrackingNo),
			"receiver_name":    strings.TrimSpace(req.ReceiverName),
			"receiver_phone":   strings.TrimSpace(req.ReceiverPhone),
			"shipping_address": strings.TrimSpace(req.ShippingAddress),
			"freight_amount":   money.RoundAmount(req.FreightAmount),
			"remark":           strings.TrimSpace(req.Remark),
			"version":          hdr.Version + 1,
		}).Error; err != nil {
			return err
		}
		return s.syncShipmentLinks(txCtx, hdr.ID, hdr.ShipStatus, req.OutboundIDs)
	})
	if err != nil {
		return nil, err
	}
	return s.GetShipment(ctx, id)
}

func (s *Service) DeleteShipment(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalShipment
		if err := pgdb.DB(txCtx).First(&hdr, "id = ?", id).Error; err != nil {
			return err
		}
		if hdr.ShipStatus == salapi.ShipStatusShipped || hdr.ShipStatus == salapi.ShipStatusDelivered {
			return httpx.BadRequest("已发货或已签收的物流记录需保留历史，禁止删除")
		}
		if s.bill != nil {
			if err := s.bill.UnlinkTarget(txCtx, billtype.SalShipment, id); err != nil {
				return err
			}
		}
		return pgdb.DB(txCtx).Delete(&hdr).Error
	})
}

func (s *Service) DispatchShipment(ctx context.Context, id uuid.UUID) (*ShipmentDTO, error) {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var hdr model.SalShipment
		if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("发运记录不存在")
			}
			return err
		}
		if hdr.ShipStatus != salapi.ShipStatusPending {
			return httpx.BadRequest("仅待发运状态的记录可执行确认发运")
		}
		now := time.Now()
		if err := pgdb.DB(txCtx).Model(&hdr).Updates(map[string]any{
			"ship_status": salapi.ShipStatusShipped,
			"shipped_at":  &now,
			"version":     gorm.Expr("version + 1"),
		}).Error; err != nil {
			return err
		}
		if s.bill != nil {
			return s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:   billtype.SalShipment,
				BillID:     hdr.ID,
				BillNo:     hdr.ShipmentNo,
				Action:     "dispatch",
				FromStatus: hdr.ShipStatus,
				ToStatus:   salapi.ShipStatusShipped,
				Comment:    "确认发运",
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
		var hdr model.SalShipment
		if err := pgdb.DB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&hdr, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFound("发运记录不存在")
			}
			return err
		}
		if hdr.ShipStatus != salapi.ShipStatusPending && hdr.ShipStatus != salapi.ShipStatusShipped {
			return httpx.BadRequest("当前状态不允许确认签收")
		}
		now := time.Now()
		updates := map[string]any{
			"ship_status":  salapi.ShipStatusDelivered,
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
			return s.bill.LogAction(txCtx, billapi.DocLogInput{
				BillType:   billtype.SalShipment,
				BillID:     hdr.ID,
				BillNo:     hdr.ShipmentNo,
				Action:     "deliver",
				FromStatus: hdr.ShipStatus,
				ToStatus:   salapi.ShipStatusDelivered,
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

func (s *Service) validateAndResolveOutboundRefs(ctx context.Context, customerID uuid.UUID, ids []uuid.UUID) (string, string, error) {
	cleanIDs := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		cleanIDs = append(cleanIDs, id)
	}
	if len(cleanIDs) == 0 {
		return "[]", "", nil
	}
	var obs []model.SalOutbound
	if err := pgdb.DB(ctx).Where("id IN ?", cleanIDs).Find(&obs).Error; err != nil {
		return "", "", err
	}
	if len(obs) != len(cleanIDs) {
		return "", "", httpx.BadRequest("部分关联的销售出库单不存在")
	}
	nos := make([]string, 0, len(obs))
	for _, o := range obs {
		if o.DocStatus != docstate.Approved {
			return "", "", httpx.BadRequest("销售出库单 " + o.BillNo + " 未审核，禁止关联发运")
		}
		if customerID != uuid.Nil && o.CustomerID != customerID {
			return "", "", httpx.BadRequest("销售出库单 " + o.BillNo + " 与发运单客户不一致")
		}
		nos = append(nos, o.BillNo)
	}
	b, _ := json.Marshal(cleanIDs)
	return string(b), strings.Join(nos, ", "), nil
}

// syncShipmentLinks 将发运单与关联的销售出库单写入 bill_link（TraceOnly=true），纳入全链路追溯图谱。
func (s *Service) syncShipmentLinks(txCtx context.Context, shipmentID uuid.UUID, status string, outboundIDs []uuid.UUID) error {
	if s.bill == nil {
		return nil
	}
	if err := s.bill.UnlinkTarget(txCtx, billtype.SalShipment, shipmentID); err != nil {
		return err
	}
	if len(outboundIDs) == 0 {
		return nil
	}
	links := make([]billapi.LinkInput, 0, len(outboundIDs))
	seen := make(map[uuid.UUID]struct{}, len(outboundIDs))
	for _, oid := range outboundIDs {
		if oid == uuid.Nil {
			continue
		}
		if _, dup := seen[oid]; dup {
			continue
		}
		seen[oid] = struct{}{}
		links = append(links, billapi.LinkInput{
			SrcType:   billtype.SalOutbound,
			SrcID:     oid,
			SrcLineID: oid,
			TgtLineID: shipmentID,
			Qty:       decimal.NewFromInt(1),
			RuleCode:  "sal_outbound_to_shipment",
			TraceOnly: true,
		})
	}
	if len(links) == 0 {
		return nil
	}
	return s.bill.Link(txCtx, billtype.SalShipment, shipmentID, status, links)
}

func (s *Service) toShipmentDTO(ctx context.Context, hdr *model.SalShipment) ShipmentDTO {
	var ids []uuid.UUID
	_ = json.Unmarshal([]byte(hdr.OutboundIDs), &ids)
	if ids == nil {
		ids = []uuid.UUID{}
	}
	var phone *string
	if hdr.ReceiverPhone != "" {
		p := hdr.ReceiverPhone
		phone = &p
	}
	proj := docstate.Project(billtype.SalShipment, docstate.Facts{ShipStatus: hdr.ShipStatus})
	freight := hdr.FreightAmount
	dto := ShipmentDTO{
		ID:              hdr.ID,
		ShipmentNo:      hdr.ShipmentNo,
		CustomerID:      hdr.CustomerID,
		OutboundIDs:     ids,
		OutboundNos:     hdr.OutboundNos,
		Carrier:         hdr.Carrier,
		TrackingNo:      hdr.TrackingNo,
		ShipStatus:      hdr.ShipStatus,
		Status:          string(proj.Status),
		StatusLabel:     proj.Label,
		StatusTag:       proj.Tag,
		ShippedAt:       hdr.ShippedAt,
		DeliveredAt:     hdr.DeliveredAt,
		ReceiverName:    hdr.ReceiverName,
		ReceiverPhone:   phone,
		ShippingAddress: hdr.ShippingAddress,
		FreightAmount:   &freight,
		ReceiptNote:     hdr.ReceiptNote,
		Remark:          hdr.Remark,
		CreatedAt:       hdr.CreatedAt,
	}
	if s.mdm != nil {
		if c, err := s.mdm.GetPartner(ctx, mdmapi.PartnerTypeCustomer, hdr.CustomerID); err == nil && c != nil {
			dto.CustomerName = c.Name
		}
	}
	mask.Apply(ctx, &dto)
	return dto
}
