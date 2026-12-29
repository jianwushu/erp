package service

import (
	"context"
	"errors"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/mdm/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// PartnerContactResp 联系人响应 DTO（phone/email 接入 S3 脱敏）。
type PartnerContactResp struct {
	ID          uuid.UUID `json:"id"`
	PartnerType string    `json:"partnerType"`
	PartnerID   uuid.UUID `json:"partnerId"`
	Name        string    `json:"name"`
	Title       string    `json:"title"`
	Phone       string    `json:"phone" mask:"erp:field:partner_contact" sens:"S3"`
	Email       string    `json:"email" mask:"erp:field:partner_contact" sens:"S3"`
	IsDefault   bool      `json:"isDefault"`
	Remark      string    `json:"remark"`
}

// PartnerAddressResp 收发货地址响应 DTO（phone 接入 S3 脱敏）。
type PartnerAddressResp struct {
	ID          uuid.UUID `json:"id"`
	PartnerType string    `json:"partnerType"`
	PartnerID   uuid.UUID `json:"partnerId"`
	Label       string    `json:"label"`
	Address     string    `json:"address" mask:"erp:field:partner_contact" sens:"S3"`
	Receiver    string    `json:"receiver" mask:"erp:field:partner_contact" sens:"S3"`
	Phone       string    `json:"phone" mask:"erp:field:partner_contact" sens:"S3"`
	IsDefault   bool      `json:"isDefault"`
}

// SupplierResp 供应商响应 DTO（taxNo/bankName/bankAccount 接入 S3 脱敏）。
type SupplierResp struct {
	ID               uuid.UUID            `json:"id"`
	SupplierCode     string               `json:"supplierCode"`
	SupplierName     string               `json:"supplierName"`
	ShortName        string               `json:"shortName"`
	Category         string               `json:"category"`
	Grade            string               `json:"grade"`
	CreditScore      decimal.Decimal      `json:"creditScore"`
	Status           string               `json:"status"`
	TaxNo            string               `json:"taxNo" mask:"erp:field:partner_contact" sens:"S3"`
	BankName         string               `json:"bankName" mask:"erp:field:partner_contact" sens:"S3"`
	BankAccount      string               `json:"bankAccount" mask:"erp:field:partner_contact" sens:"S3"`
	DefaultTaxRateID *uuid.UUID           `json:"defaultTaxRateId,omitempty"`
	CurrencyCode     string               `json:"currencyCode"`
	PaymentTermID    *uuid.UUID           `json:"paymentTermId,omitempty"`
	OwnerID          *uuid.UUID           `json:"ownerId,omitempty"`
	DeptID           *uuid.UUID           `json:"deptId,omitempty"`
	Remark           string               `json:"remark"`
	CreatedAt        time.Time            `json:"createdAt"`
	UpdatedAt        time.Time            `json:"updatedAt"`
	Contacts         []PartnerContactResp `json:"contacts,omitempty"`
	Addresses        []PartnerAddressResp `json:"addresses,omitempty"`
}

// CustomerResp 客户响应 DTO（creditLimit 标 S2，taxNo/bankName/bankAccount 标 S3）。
type CustomerResp struct {
	ID               uuid.UUID            `json:"id"`
	CustomerCode     string               `json:"customerCode"`
	CustomerName     string               `json:"customerName"`
	ShortName        string               `json:"shortName"`
	Category         string               `json:"category"`
	Grade            string               `json:"grade"`
	CreditScore      decimal.Decimal      `json:"creditScore"`
	Status           string               `json:"status"`
	CreditLimit      *decimal.Decimal     `json:"creditLimit,omitempty" sens:"S2"`
	CreditDays       int                  `json:"creditDays"`
	PriceLevel       string               `json:"priceLevel"`
	TaxNo            string               `json:"taxNo" mask:"erp:field:partner_contact" sens:"S3"`
	BankName         string               `json:"bankName" mask:"erp:field:partner_contact" sens:"S3"`
	BankAccount      string               `json:"bankAccount" mask:"erp:field:partner_contact" sens:"S3"`
	DefaultTaxRateID *uuid.UUID           `json:"defaultTaxRateId,omitempty"`
	CurrencyCode     string               `json:"currencyCode"`
	PaymentTermID    *uuid.UUID           `json:"paymentTermId,omitempty"`
	SalesmanID       *uuid.UUID           `json:"salesmanId,omitempty"`
	DeptID           *uuid.UUID           `json:"deptId,omitempty"`
	Remark           string               `json:"remark"`
	CreatedAt        time.Time            `json:"createdAt"`
	UpdatedAt        time.Time            `json:"updatedAt"`
	Contacts         []PartnerContactResp `json:"contacts,omitempty"`
	Addresses        []PartnerAddressResp `json:"addresses,omitempty"`
}

type SavePartnerContactReq struct {
	Name      string `json:"name" binding:"required"`
	Title     string `json:"title"`
	Phone     string `json:"phone"`
	Email     string `json:"email"`
	IsDefault bool   `json:"isDefault"`
	Remark    string `json:"remark"`
}

type SavePartnerAddressReq struct {
	Label     string `json:"label"`
	Address   string `json:"address" binding:"required"`
	Receiver  string `json:"receiver"`
	Phone     string `json:"phone"`
	IsDefault bool   `json:"isDefault"`
}

type SaveSupplierReq struct {
	SupplierCode     string                  `json:"supplierCode" binding:"required"`
	SupplierName     string                  `json:"supplierName" binding:"required"`
	ShortName        string                  `json:"shortName"`
	Category         string                  `json:"category"`
	Grade            string                  `json:"grade"`
	CreditScore      *decimal.Decimal        `json:"creditScore"`
	Status           string                  `json:"status"`
	TaxNo            string                  `json:"taxNo"`
	BankName         string                  `json:"bankName"`
	BankAccount      string                  `json:"bankAccount"`
	DefaultTaxRateID *uuid.UUID              `json:"defaultTaxRateId"`
	CurrencyCode     string                  `json:"currencyCode"`
	PaymentTermID    *uuid.UUID              `json:"paymentTermId"`
	OwnerID          *uuid.UUID              `json:"ownerId"`
	DeptID           *uuid.UUID              `json:"deptId"`
	Remark           string                  `json:"remark"`
	Contacts         []SavePartnerContactReq `json:"contacts"`
	Addresses        []SavePartnerAddressReq `json:"addresses"`
}

type SaveCustomerReq struct {
	CustomerCode     string                  `json:"customerCode" binding:"required"`
	CustomerName     string                  `json:"customerName" binding:"required"`
	ShortName        string                  `json:"shortName"`
	Category         string                  `json:"category"`
	Grade            string                  `json:"grade"`
	CreditScore      *decimal.Decimal        `json:"creditScore"`
	Status           string                  `json:"status"`
	CreditLimit      decimal.Decimal         `json:"creditLimit"`
	CreditDays       int                     `json:"creditDays"`
	PriceLevel       string                  `json:"priceLevel"`
	TaxNo            string                  `json:"taxNo"`
	BankName         string                  `json:"bankName"`
	BankAccount      string                  `json:"bankAccount"`
	DefaultTaxRateID *uuid.UUID              `json:"defaultTaxRateId"`
	CurrencyCode     string                  `json:"currencyCode"`
	PaymentTermID    *uuid.UUID              `json:"paymentTermId"`
	SalesmanID       *uuid.UUID              `json:"salesmanId"`
	DeptID           *uuid.UUID              `json:"deptId"`
	Remark           string                  `json:"remark"`
	Contacts         []SavePartnerContactReq `json:"contacts"`
	Addresses        []SavePartnerAddressReq `json:"addresses"`
}

type PartnerListQuery struct {
	httpx.PageQuery
	Keyword  string `form:"keyword"`
	Status   string `form:"status"`
	Grade    string `form:"grade"`
	Category string `form:"category"`
}

func DefaultPartnerGrade(g string) string {
	g = strings.ToUpper(strings.TrimSpace(g))
	if g == "" {
		return "B"
	}
	return g
}

func DefaultCurrencyCode(c string) string {
	c = strings.ToUpper(strings.TrimSpace(c))
	if c == "" {
		return "CNY"
	}
	return c
}

func defaultCreditScore(score *decimal.Decimal) decimal.Decimal {
	if score == nil {
		return decimal.NewFromInt(80)
	}
	return *score
}

func toSupplierResp(s model.Supplier, contacts []model.PartnerContact, addresses []model.PartnerAddress) SupplierResp {
	resp := SupplierResp{
		ID:               s.ID,
		SupplierCode:     s.SupplierCode,
		SupplierName:     s.SupplierName,
		ShortName:        s.ShortName,
		Category:         s.Category,
		Grade:            s.Grade,
		CreditScore:      s.CreditScore,
		Status:           s.Status,
		TaxNo:            s.TaxNo,
		BankName:         s.BankName,
		BankAccount:      s.BankAccount,
		DefaultTaxRateID: s.DefaultTaxRateID,
		CurrencyCode:     s.CurrencyCode,
		PaymentTermID:    s.PaymentTermID,
		OwnerID:          s.OwnerID,
		DeptID:           s.DeptID,
		Remark:           s.Remark,
		CreatedAt:        s.CreatedAt,
		UpdatedAt:        s.UpdatedAt,
	}
	if len(contacts) > 0 {
		resp.Contacts = make([]PartnerContactResp, len(contacts))
		for i, c := range contacts {
			resp.Contacts[i] = PartnerContactResp{
				ID:          c.ID,
				PartnerType: c.PartnerType,
				PartnerID:   c.PartnerID,
				Name:        c.Name,
				Title:       c.Title,
				Phone:       c.Phone,
				Email:       c.Email,
				IsDefault:   c.IsDefault,
				Remark:      c.Remark,
			}
		}
	}
	if len(addresses) > 0 {
		resp.Addresses = make([]PartnerAddressResp, len(addresses))
		for i, a := range addresses {
			resp.Addresses[i] = PartnerAddressResp{
				ID:          a.ID,
				PartnerType: a.PartnerType,
				PartnerID:   a.PartnerID,
				Label:       a.Label,
				Address:     a.Address,
				Receiver:    a.Receiver,
				Phone:       a.Phone,
				IsDefault:   a.IsDefault,
			}
		}
	}
	return resp
}

func toCustomerResp(c model.Customer, contacts []model.PartnerContact, addresses []model.PartnerAddress) CustomerResp {
	resp := CustomerResp{
		ID:               c.ID,
		CustomerCode:     c.CustomerCode,
		CustomerName:     c.CustomerName,
		ShortName:        c.ShortName,
		Category:         c.Category,
		Grade:            c.Grade,
		CreditScore:      c.CreditScore,
		Status:           c.Status,
		CreditLimit:      decPtr(c.CreditLimit),
		CreditDays:       c.CreditDays,
		PriceLevel:       c.PriceLevel,
		TaxNo:            c.TaxNo,
		BankName:         c.BankName,
		BankAccount:      c.BankAccount,
		DefaultTaxRateID: c.DefaultTaxRateID,
		CurrencyCode:     c.CurrencyCode,
		PaymentTermID:    c.PaymentTermID,
		SalesmanID:       c.SalesmanID,
		DeptID:           c.DeptID,
		Remark:           c.Remark,
		CreatedAt:        c.CreatedAt,
		UpdatedAt:        c.UpdatedAt,
	}
	if len(contacts) > 0 {
		resp.Contacts = make([]PartnerContactResp, len(contacts))
		for i, ct := range contacts {
			resp.Contacts[i] = PartnerContactResp{
				ID:          ct.ID,
				PartnerType: ct.PartnerType,
				PartnerID:   ct.PartnerID,
				Name:        ct.Name,
				Title:       ct.Title,
				Phone:       ct.Phone,
				Email:       ct.Email,
				IsDefault:   ct.IsDefault,
				Remark:      ct.Remark,
			}
		}
	}
	if len(addresses) > 0 {
		resp.Addresses = make([]PartnerAddressResp, len(addresses))
		for i, a := range addresses {
			resp.Addresses[i] = PartnerAddressResp{
				ID:          a.ID,
				PartnerType: a.PartnerType,
				PartnerID:   a.PartnerID,
				Label:       a.Label,
				Address:     a.Address,
				Receiver:    a.Receiver,
				Phone:       a.Phone,
				IsDefault:   a.IsDefault,
			}
		}
	}
	return resp
}

func (s *Service) replacePartnerChildren(txCtx context.Context, partnerType string, partnerID uuid.UUID, contacts []SavePartnerContactReq, addresses []SavePartnerAddressReq) error {
	// nil 表示调用方未携带子表（如无联系权限或局部更新），跳过替换以防止误清空
	if contacts != nil {
		if err := pgdb.DB(txCtx).Where("partner_type = ? AND partner_id = ?", partnerType, partnerID).Delete(&model.PartnerContact{}).Error; err != nil {
			return err
		}
		if len(contacts) > 0 {
			rows := make([]model.PartnerContact, len(contacts))
			for i, c := range contacts {
				rows[i] = model.PartnerContact{
					ID:          pgdb.NewID(),
					PartnerType: partnerType,
					PartnerID:   partnerID,
					Name:        strings.TrimSpace(c.Name),
					Title:       strings.TrimSpace(c.Title),
					Phone:       strings.TrimSpace(c.Phone),
					Email:       strings.TrimSpace(c.Email),
					IsDefault:   c.IsDefault,
					Remark:      strings.TrimSpace(c.Remark),
				}
			}
			if err := pgdb.DB(txCtx).Create(&rows).Error; err != nil {
				return err
			}
		}
	}

	if addresses != nil {
		if err := pgdb.DB(txCtx).Where("partner_type = ? AND partner_id = ?", partnerType, partnerID).Delete(&model.PartnerAddress{}).Error; err != nil {
			return err
		}
		if len(addresses) > 0 {
			rows := make([]model.PartnerAddress, len(addresses))
			for i, a := range addresses {
				rows[i] = model.PartnerAddress{
					ID:          pgdb.NewID(),
					PartnerType: partnerType,
					PartnerID:   partnerID,
					Label:       strings.TrimSpace(a.Label),
					Address:     strings.TrimSpace(a.Address),
					Receiver:    strings.TrimSpace(a.Receiver),
					Phone:       strings.TrimSpace(a.Phone),
					IsDefault:   a.IsDefault,
				}
			}
			if err := pgdb.DB(txCtx).Create(&rows).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// ============================================================================
// 供应商（mdm_supplier）
// ============================================================================

// ListActiveSuppliers 返回启用中的供应商精简选项（供业务模块聚合下拉选项，不含联系人/银行/税号等敏感字段）。
func (s *Service) ListActiveSuppliers(ctx context.Context) ([]mdmapi.SupplierOption, error) {
	var rows []model.Supplier
	if err := pgdb.DB(ctx).Model(&model.Supplier{}).
		Select("id, supplier_code, supplier_name, short_name, currency_code").
		Where("status = ?", mdmapi.PartnerStatusActive).
		Order("supplier_code ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]mdmapi.SupplierOption, 0, len(rows))
	for _, r := range rows {
		out = append(out, mdmapi.SupplierOption{
			ID:           r.ID,
			SupplierCode: r.SupplierCode,
			SupplierName: r.SupplierName,
			ShortName:    r.ShortName,
			CurrencyCode: r.CurrencyCode,
		})
	}
	return out, nil
}

// ListActiveCustomers 返回启用中的客户精简选项（供销售模块聚合下拉选项，不含联系人/银行/税号等敏感字段）。
func (s *Service) ListActiveCustomers(ctx context.Context) ([]mdmapi.CustomerOption, error) {
	var rows []model.Customer
	if err := pgdb.DB(ctx).Model(&model.Customer{}).
		Select("id, customer_code, customer_name, short_name, currency_code, price_level, payment_term_id").
		Where("status = ?", mdmapi.PartnerStatusActive).
		Order("customer_code ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]mdmapi.CustomerOption, 0, len(rows))
	for _, r := range rows {
		out = append(out, mdmapi.CustomerOption{
			ID:            r.ID,
			CustomerCode:  r.CustomerCode,
			CustomerName:  r.CustomerName,
			ShortName:     r.ShortName,
			CurrencyCode:  r.CurrencyCode,
			PriceLevel:    r.PriceLevel,
			PaymentTermID: r.PaymentTermID,
		})
	}
	return out, nil
}

// PageActiveCustomers 分页检索启用中的客户精简选项（支持关键词搜索 + 增量下拉加载）。
func (s *Service) PageActiveCustomers(ctx context.Context, keyword string, page, pageSize int) ([]mdmapi.CustomerOption, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	} else if pageSize > 100 {
		pageSize = 100
	}
	db := pgdb.DB(ctx).Model(&model.Customer{}).Where("status = ?", mdmapi.PartnerStatusActive)
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("customer_code ILIKE ? OR customer_name ILIKE ? OR short_name ILIKE ?", like, like, like)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return make([]mdmapi.CustomerOption, 0), 0, nil
	}
	var rows []model.Customer
	if err := db.Select("id, customer_code, customer_name, short_name, currency_code, price_level, payment_term_id").
		Order("customer_code ASC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]mdmapi.CustomerOption, 0, len(rows))
	for _, r := range rows {
		out = append(out, mdmapi.CustomerOption{
			ID:            r.ID,
			CustomerCode:  r.CustomerCode,
			CustomerName:  r.CustomerName,
			ShortName:     r.ShortName,
			CurrencyCode:  r.CurrencyCode,
			PriceLevel:    r.PriceLevel,
			PaymentTermID: r.PaymentTermID,
		})
	}
	return out, total, nil
}

// GetPaymentTerm 按 ID 查询单个结算条件精简信息（供业务单据详情回填名称，避免全量查询）。
func (s *Service) GetPaymentTerm(ctx context.Context, id uuid.UUID) (*mdmapi.PaymentTermOption, error) {
	if id == uuid.Nil {
		return nil, nil
	}
	var r model.PaymentTerm
	if err := pgdb.DB(ctx).Model(&model.PaymentTerm{}).
		Select("id, term_code, term_name, credit_days").
		Where("id = ?", id).
		Take(&r).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &mdmapi.PaymentTermOption{
		ID:         r.ID,
		TermCode:   r.TermCode,
		TermName:   r.TermName,
		CreditDays: r.CreditDays,
	}, nil
}

// ListActivePaymentTerms 返回启用中的结算条件精简选项（供业务模块聚合下拉选项）。
func (s *Service) ListActivePaymentTerms(ctx context.Context) ([]mdmapi.PaymentTermOption, error) {
	var rows []model.PaymentTerm
	if err := pgdb.DB(ctx).Model(&model.PaymentTerm{}).
		Select("id, term_code, term_name, credit_days").
		Where("status = ?", mdmapi.PartnerStatusActive).
		Order("term_code ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]mdmapi.PaymentTermOption, 0, len(rows))
	for _, r := range rows {
		out = append(out, mdmapi.PaymentTermOption{
			ID:         r.ID,
			TermCode:   r.TermCode,
			TermName:   r.TermName,
			CreditDays: r.CreditDays,
		})
	}
	return out, nil
}

func (s *Service) ListSuppliers(ctx context.Context, q PartnerListQuery) (httpx.PageResult[SupplierResp], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&model.Supplier{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("supplier_code ILIKE ? OR supplier_name ILIKE ? OR short_name ILIKE ?", like, like, like)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		db = db.Where("status = ?", st)
	}
	if g := strings.TrimSpace(q.Grade); g != "" {
		db = db.Where("grade = ?", strings.ToUpper(g))
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		db = db.Where("category = ?", cat)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[SupplierResp]{}, err
	}
	var list []model.Supplier
	if err := db.Order("created_at DESC, supplier_code ASC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[SupplierResp]{}, err
	}

	res := make([]SupplierResp, len(list))
	for i, item := range list {
		res[i] = toSupplierResp(item, nil, nil)
	}
	mask.Apply(ctx, res)
	return httpx.PageResult[SupplierResp]{List: res, Total: total}, nil
}

func (s *Service) GetSupplierDetail(ctx context.Context, id uuid.UUID) (*SupplierResp, error) {
	var sup model.Supplier
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&sup).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.supplierNotFound")
		}
		return nil, err
	}
	var contacts []model.PartnerContact
	if err := pgdb.DB(ctx).Where("partner_type = ? AND partner_id = ?", mdmapi.PartnerTypeSupplier, id).
		Order("is_default DESC, created_at ASC").Find(&contacts).Error; err != nil {
		return nil, err
	}
	var addresses []model.PartnerAddress
	if err := pgdb.DB(ctx).Where("partner_type = ? AND partner_id = ?", mdmapi.PartnerTypeSupplier, id).
		Order("is_default DESC, created_at ASC").Find(&addresses).Error; err != nil {
		return nil, err
	}
	resp := toSupplierResp(sup, contacts, addresses)
	mask.Apply(ctx, &resp)
	return &resp, nil
}

func (s *Service) CreateSupplier(ctx context.Context, req SaveSupplierReq) (*SupplierResp, error) {
	ownerID := req.OwnerID
	deptID := req.DeptID
	if sc, ok := authz.FromCtx(ctx); ok && sc != nil {
		if ownerID == nil {
			uid := sc.UserID
			ownerID = &uid
		}
		if deptID == nil && sc.DeptID != nil {
			deptID = sc.DeptID
		}
	}

	var id uuid.UUID
	err := s.InTx(ctx, func(txCtx context.Context) error {
		sup := &model.Supplier{
			SupplierCode:     strings.TrimSpace(req.SupplierCode),
			SupplierName:     strings.TrimSpace(req.SupplierName),
			ShortName:        strings.TrimSpace(req.ShortName),
			Category:         strings.TrimSpace(req.Category),
			Grade:            DefaultPartnerGrade(req.Grade),
			CreditScore:      defaultCreditScore(req.CreditScore),
			Status:           NormalizeStatus(req.Status),
			TaxNo:            strings.TrimSpace(req.TaxNo),
			BankName:         strings.TrimSpace(req.BankName),
			BankAccount:      strings.TrimSpace(req.BankAccount),
			DefaultTaxRateID: req.DefaultTaxRateID,
			CurrencyCode:     DefaultCurrencyCode(req.CurrencyCode),
			PaymentTermID:    req.PaymentTermID,
			OwnerID:          ownerID,
			DeptID:           deptID,
			Remark:           strings.TrimSpace(req.Remark),
		}
		if err := pgdb.DB(txCtx).Create(sup).Error; err != nil {
			return err
		}
		id = sup.ID
		return s.replacePartnerChildren(txCtx, mdmapi.PartnerTypeSupplier, id, req.Contacts, req.Addresses)
	})
	if err != nil {
		return nil, err
	}
	return s.GetSupplierDetail(ctx, id)
}

func (s *Service) UpdateSupplier(ctx context.Context, id uuid.UUID, req SaveSupplierReq) (*SupplierResp, error) {
	err := s.InTx(ctx, func(txCtx context.Context) error {
		var old model.Supplier
		if err := pgdb.DB(txCtx).Where("id = ?", id).First(&old).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("mdm.err.supplierNotFound")
			}
			return err
		}
		if old.Status == "active" && NormalizeStatus(req.Status) != "active" {
			if err := s.guardDeactivate(txCtx, mdmapi.RefEntitySupplier, id, "供应商"); err != nil {
				return err
			}
		}
		creditScore := old.CreditScore
		if req.CreditScore != nil {
			creditScore = *req.CreditScore
		}
		updates := map[string]any{
			"supplier_code":       strings.TrimSpace(req.SupplierCode),
			"supplier_name":       strings.TrimSpace(req.SupplierName),
			"short_name":          strings.TrimSpace(req.ShortName),
			"category":            strings.TrimSpace(req.Category),
			"grade":               DefaultPartnerGrade(req.Grade),
			"credit_score":        creditScore,
			"status":              NormalizeStatus(req.Status),
			"tax_no":              strings.TrimSpace(req.TaxNo),
			"bank_name":           strings.TrimSpace(req.BankName),
			"bank_account":        strings.TrimSpace(req.BankAccount),
			"default_tax_rate_id": req.DefaultTaxRateID,
			"currency_code":       DefaultCurrencyCode(req.CurrencyCode),
			"payment_term_id":     req.PaymentTermID,
			"owner_id":            req.OwnerID,
			"dept_id":             req.DeptID,
			"remark":              strings.TrimSpace(req.Remark),
		}
		if err := pgdb.DB(txCtx).Model(&model.Supplier{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			return err
		}
		return s.replacePartnerChildren(txCtx, mdmapi.PartnerTypeSupplier, id, req.Contacts, req.Addresses)
	})
	if err != nil {
		return nil, err
	}
	return s.GetSupplierDetail(ctx, id)
}

func (s *Service) DeleteSupplier(ctx context.Context, id uuid.UUID) error {
	if err := s.guardDelete(ctx, mdmapi.RefEntitySupplier, id, "供应商"); err != nil {
		return err
	}
	res := pgdb.DB(ctx).Where("id = ?", id).Delete(&model.Supplier{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("mdm.err.supplierNotFound")
	}
	return nil
}

// ============================================================================
// 客户（mdm_customer）
// ============================================================================

func (s *Service) ListCustomers(ctx context.Context, q PartnerListQuery) (httpx.PageResult[CustomerResp], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&model.Customer{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("customer_code ILIKE ? OR customer_name ILIKE ? OR short_name ILIKE ?", like, like, like)
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		db = db.Where("status = ?", st)
	}
	if g := strings.TrimSpace(q.Grade); g != "" {
		db = db.Where("grade = ?", strings.ToUpper(g))
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		db = db.Where("category = ?", cat)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[CustomerResp]{}, err
	}
	var list []model.Customer
	if err := db.Order("created_at DESC, customer_code ASC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[CustomerResp]{}, err
	}

	res := make([]CustomerResp, len(list))
	for i, item := range list {
		res[i] = toCustomerResp(item, nil, nil)
	}
	mask.Apply(ctx, res)
	return httpx.PageResult[CustomerResp]{List: res, Total: total}, nil
}

func (s *Service) GetCustomerDetail(ctx context.Context, id uuid.UUID) (*CustomerResp, error) {
	var cust model.Customer
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&cust).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.customerNotFound")
		}
		return nil, err
	}
	var contacts []model.PartnerContact
	if err := pgdb.DB(ctx).Where("partner_type = ? AND partner_id = ?", mdmapi.PartnerTypeCustomer, id).
		Order("is_default DESC, created_at ASC").Find(&contacts).Error; err != nil {
		return nil, err
	}
	var addresses []model.PartnerAddress
	if err := pgdb.DB(ctx).Where("partner_type = ? AND partner_id = ?", mdmapi.PartnerTypeCustomer, id).
		Order("is_default DESC, created_at ASC").Find(&addresses).Error; err != nil {
		return nil, err
	}
	resp := toCustomerResp(cust, contacts, addresses)
	mask.Apply(ctx, &resp)
	return &resp, nil
}

func (s *Service) CreateCustomer(ctx context.Context, req SaveCustomerReq) (*CustomerResp, error) {
	salesmanID := req.SalesmanID
	deptID := req.DeptID
	if sc, ok := authz.FromCtx(ctx); ok && sc != nil {
		if salesmanID == nil {
			uid := sc.UserID
			salesmanID = &uid
		}
		if deptID == nil && sc.DeptID != nil {
			deptID = sc.DeptID
		}
	}

	var id uuid.UUID
	err := s.InTx(ctx, func(txCtx context.Context) error {
		cust := &model.Customer{
			CustomerCode:     strings.TrimSpace(req.CustomerCode),
			CustomerName:     strings.TrimSpace(req.CustomerName),
			ShortName:        strings.TrimSpace(req.ShortName),
			Category:         strings.TrimSpace(req.Category),
			Grade:            DefaultPartnerGrade(req.Grade),
			CreditScore:      defaultCreditScore(req.CreditScore),
			Status:           NormalizeStatus(req.Status),
			CreditLimit:      req.CreditLimit,
			CreditDays:       req.CreditDays,
			PriceLevel:       strings.TrimSpace(req.PriceLevel),
			TaxNo:            strings.TrimSpace(req.TaxNo),
			BankName:         strings.TrimSpace(req.BankName),
			BankAccount:      strings.TrimSpace(req.BankAccount),
			DefaultTaxRateID: req.DefaultTaxRateID,
			CurrencyCode:     DefaultCurrencyCode(req.CurrencyCode),
			PaymentTermID:    req.PaymentTermID,
			SalesmanID:       salesmanID,
			DeptID:           deptID,
			Remark:           strings.TrimSpace(req.Remark),
		}
		if err := pgdb.DB(txCtx).Create(cust).Error; err != nil {
			return err
		}
		id = cust.ID
		return s.replacePartnerChildren(txCtx, mdmapi.PartnerTypeCustomer, id, req.Contacts, req.Addresses)
	})
	if err != nil {
		return nil, err
	}
	return s.GetCustomerDetail(ctx, id)
}

func (s *Service) UpdateCustomer(ctx context.Context, id uuid.UUID, req SaveCustomerReq) (*CustomerResp, error) {
	err := s.InTx(ctx, func(txCtx context.Context) error {
		var old model.Customer
		if err := pgdb.DB(txCtx).Where("id = ?", id).First(&old).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("mdm.err.customerNotFound")
			}
			return err
		}
		if old.Status == "active" && NormalizeStatus(req.Status) != "active" {
			if err := s.guardDeactivate(txCtx, mdmapi.RefEntityCustomer, id, "客户"); err != nil {
				return err
			}
		}
		creditScore := old.CreditScore
		if req.CreditScore != nil {
			creditScore = *req.CreditScore
		}
		updates := map[string]any{
			"customer_code":       strings.TrimSpace(req.CustomerCode),
			"customer_name":       strings.TrimSpace(req.CustomerName),
			"short_name":          strings.TrimSpace(req.ShortName),
			"category":            strings.TrimSpace(req.Category),
			"grade":               DefaultPartnerGrade(req.Grade),
			"credit_score":        creditScore,
			"status":              NormalizeStatus(req.Status),
			"credit_limit":        req.CreditLimit,
			"credit_days":         req.CreditDays,
			"price_level":         strings.TrimSpace(req.PriceLevel),
			"tax_no":              strings.TrimSpace(req.TaxNo),
			"bank_name":           strings.TrimSpace(req.BankName),
			"bank_account":        strings.TrimSpace(req.BankAccount),
			"default_tax_rate_id": req.DefaultTaxRateID,
			"currency_code":       DefaultCurrencyCode(req.CurrencyCode),
			"payment_term_id":     req.PaymentTermID,
			"salesman_id":         req.SalesmanID,
			"dept_id":             req.DeptID,
			"remark":              strings.TrimSpace(req.Remark),
		}
		if err := pgdb.DB(txCtx).Model(&model.Customer{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			return err
		}
		return s.replacePartnerChildren(txCtx, mdmapi.PartnerTypeCustomer, id, req.Contacts, req.Addresses)
	})
	if err != nil {
		return nil, err
	}
	return s.GetCustomerDetail(ctx, id)
}

func (s *Service) DeleteCustomer(ctx context.Context, id uuid.UUID) error {
	if err := s.guardDelete(ctx, mdmapi.RefEntityCustomer, id, "客户"); err != nil {
		return err
	}
	res := pgdb.DB(ctx).Where("id = ?", id).Delete(&model.Customer{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("mdm.err.customerNotFound")
	}
	return nil
}

// ============================================================================
// 对外 api.Service 伙伴查询实现
// ============================================================================

func (s *Service) GetPartner(ctx context.Context, partnerType string, id uuid.UUID) (*mdmapi.PartnerInfo, error) {
	switch strings.TrimSpace(partnerType) {
	case mdmapi.PartnerTypeSupplier:
		var sup model.Supplier
		if err := pgdb.DB(ctx).Where("id = ?", id).First(&sup).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, httpx.NotFoundKey("mdm.err.supplierNotFound")
			}
			return nil, err
		}
		info := supplierPartnerInfo(sup)
		return &info, nil
	case mdmapi.PartnerTypeCustomer:
		var cust model.Customer
		if err := pgdb.DB(ctx).Where("id = ?", id).First(&cust).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, httpx.NotFoundKey("mdm.err.customerNotFound")
			}
			return nil, err
		}
		info := customerPartnerInfo(cust)
		return &info, nil
	default:
		return nil, httpx.BadRequestKey("mdm.err.invalidPartnerType")
	}
}

// GetPartners 批量查询供应商/客户摘要（空入参或去重后为空时直接返回空 map，单次 IN 查询）。
func (s *Service) GetPartners(ctx context.Context, partnerType string, ids []uuid.UUID) (map[uuid.UUID]mdmapi.PartnerInfo, error) {
	out := make(map[uuid.UUID]mdmapi.PartnerInfo, len(ids))
	idList := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		idList = append(idList, id)
	}
	if len(idList) == 0 {
		return out, nil
	}
	switch strings.TrimSpace(partnerType) {
	case mdmapi.PartnerTypeSupplier:
		var list []model.Supplier
		if err := pgdb.DB(ctx).Where("id IN ?", idList).Find(&list).Error; err != nil {
			return nil, err
		}
		for _, sup := range list {
			out[sup.ID] = supplierPartnerInfo(sup)
		}
		return out, nil
	case mdmapi.PartnerTypeCustomer:
		var list []model.Customer
		if err := pgdb.DB(ctx).Where("id IN ?", idList).Find(&list).Error; err != nil {
			return nil, err
		}
		for _, cust := range list {
			out[cust.ID] = customerPartnerInfo(cust)
		}
		return out, nil
	default:
		return nil, httpx.BadRequestKey("mdm.err.invalidPartnerType")
	}
}

func supplierPartnerInfo(sup model.Supplier) mdmapi.PartnerInfo {
	return mdmapi.PartnerInfo{
		PartnerType:      mdmapi.PartnerTypeSupplier,
		ID:               sup.ID,
		Code:             sup.SupplierCode,
		Name:             sup.SupplierName,
		ShortName:        sup.ShortName,
		Grade:            sup.Grade,
		CreditScore:      sup.CreditScore,
		Status:           sup.Status,
		DefaultTaxRateID: sup.DefaultTaxRateID,
		CurrencyCode:     sup.CurrencyCode,
		PaymentTermID:    sup.PaymentTermID,
		OwnerID:          sup.OwnerID,
		DeptID:           sup.DeptID,
	}
}

func customerPartnerInfo(cust model.Customer) mdmapi.PartnerInfo {
	return mdmapi.PartnerInfo{
		PartnerType:      mdmapi.PartnerTypeCustomer,
		ID:               cust.ID,
		Code:             cust.CustomerCode,
		Name:             cust.CustomerName,
		ShortName:        cust.ShortName,
		Grade:            cust.Grade,
		CreditScore:      cust.CreditScore,
		Status:           cust.Status,
		DefaultTaxRateID: cust.DefaultTaxRateID,
		CurrencyCode:     cust.CurrencyCode,
		PaymentTermID:    cust.PaymentTermID,
		CreditLimit:      cust.CreditLimit,
		CreditDays:       cust.CreditDays,
		PriceLevel:       cust.PriceLevel,
		OwnerID:          cust.SalesmanID,
		DeptID:           cust.DeptID,
	}
}

