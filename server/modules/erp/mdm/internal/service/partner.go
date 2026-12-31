package service

import (
	"context"
	"errors"
	"strings"

	mdmapi "base-admin/modules/erp/mdm/api"
	"base-admin/modules/erp/mdm/internal/types"
	"base-admin/modules/erp/mdm/model"
	"base-admin/pkg/appkit/authz"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/erpkit/mask"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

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

func toSupplierResp(s model.Supplier, contacts []model.PartnerContact, addresses []model.PartnerAddress) types.SupplierResp {
	resp := types.SupplierResp{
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
		resp.Contacts = make([]types.PartnerContactResp, len(contacts))
		for i, c := range contacts {
			resp.Contacts[i] = types.PartnerContactResp{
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
		resp.Addresses = make([]types.PartnerAddressResp, len(addresses))
		for i, a := range addresses {
			resp.Addresses[i] = types.PartnerAddressResp{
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

func toCustomerResp(c model.Customer, contacts []model.PartnerContact, addresses []model.PartnerAddress) types.CustomerResp {
	resp := types.CustomerResp{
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
		resp.Contacts = make([]types.PartnerContactResp, len(contacts))
		for i, ct := range contacts {
			resp.Contacts[i] = types.PartnerContactResp{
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
		resp.Addresses = make([]types.PartnerAddressResp, len(addresses))
		for i, a := range addresses {
			resp.Addresses[i] = types.PartnerAddressResp{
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

func (s *Service) replacePartnerChildren(txCtx context.Context, partnerType string, partnerID uuid.UUID, contacts []types.SavePartnerContactReq, addresses []types.SavePartnerAddressReq) error {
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

// PageActiveSuppliers 分页检索启用中的供应商精简选项（支持关键词搜索 + 增量下拉加载）。
func (s *Service) PageActiveSuppliers(ctx context.Context, keyword string, page, pageSize int) ([]mdmapi.SupplierOption, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	} else if pageSize > 100 {
		pageSize = 100
	}
	db := pgdb.DB(ctx).Model(&model.Supplier{}).Where("status = ?", mdmapi.PartnerStatusActive)
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("supplier_code ILIKE ? OR supplier_name ILIKE ? OR short_name ILIKE ?", like, like, like)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return make([]mdmapi.SupplierOption, 0), 0, nil
	}
	var rows []model.Supplier
	if err := db.Select("id, supplier_code, supplier_name, short_name, currency_code").
		Order("supplier_code ASC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&rows).Error; err != nil {
		return nil, 0, err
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
	return out, total, nil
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

func (s *Service) ListSuppliers(ctx context.Context, q types.PartnerListQuery) (httpx.PageResult[types.SupplierResp], error) {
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
		return httpx.PageResult[types.SupplierResp]{}, err
	}
	var list []model.Supplier
	if err := db.Order("created_at DESC, supplier_code ASC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[types.SupplierResp]{}, err
	}

	res := make([]types.SupplierResp, len(list))
	for i, item := range list {
		res[i] = toSupplierResp(item, nil, nil)
	}
	mask.Apply(ctx, res)
	return httpx.PageResult[types.SupplierResp]{List: res, Total: total}, nil
}

func (s *Service) GetSupplierDetail(ctx context.Context, id uuid.UUID) (*types.SupplierResp, error) {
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

func (s *Service) CreateSupplier(ctx context.Context, req types.SaveSupplierReq) (*types.SupplierResp, error) {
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

func (s *Service) UpdateSupplier(ctx context.Context, id uuid.UUID, req types.SaveSupplierReq) (*types.SupplierResp, error) {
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

func (s *Service) ListCustomers(ctx context.Context, q types.PartnerListQuery) (httpx.PageResult[types.CustomerResp], error) {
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
		return httpx.PageResult[types.CustomerResp]{}, err
	}
	var list []model.Customer
	if err := db.Order("created_at DESC, customer_code ASC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[types.CustomerResp]{}, err
	}

	res := make([]types.CustomerResp, len(list))
	for i, item := range list {
		res[i] = toCustomerResp(item, nil, nil)
	}
	mask.Apply(ctx, res)
	return httpx.PageResult[types.CustomerResp]{List: res, Total: total}, nil
}

func (s *Service) GetCustomerDetail(ctx context.Context, id uuid.UUID) (*types.CustomerResp, error) {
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

func (s *Service) CreateCustomer(ctx context.Context, req types.SaveCustomerReq) (*types.CustomerResp, error) {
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

func (s *Service) UpdateCustomer(ctx context.Context, id uuid.UUID, req types.SaveCustomerReq) (*types.CustomerResp, error) {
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
		TaxNo:            sup.TaxNo,
		BankName:         sup.BankName,
		BankAccount:      sup.BankAccount,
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
		TaxNo:            cust.TaxNo,
		BankName:         cust.BankName,
		BankAccount:      cust.BankAccount,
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

// GetPartnerDeliveryInfo 查询供应商/客户默认收发货联系人、电话与地址（优先取默认地址，缺失项回退默认联系人）。
// 电话遵循 erp:field:partner_contact 脱敏；MCP 通道按 S3 拦截敏感字段。
func (s *Service) GetPartnerDeliveryInfo(ctx context.Context, partnerType string, id uuid.UUID) (*mdmapi.PartnerDeliveryInfo, error) {
	pt := strings.TrimSpace(partnerType)
	if pt != mdmapi.PartnerTypeCustomer && pt != mdmapi.PartnerTypeSupplier {
		return nil, httpx.BadRequestKey("mdm.err.invalidPartnerType")
	}
	info := &mdmapi.PartnerDeliveryInfo{}
	if id == uuid.Nil {
		return info, nil
	}

	var addr model.PartnerAddress
	if err := pgdb.DB(ctx).
		Where("partner_type = ? AND partner_id = ?", pt, id).
		Order("is_default DESC, created_at ASC").
		First(&addr).Error; err == nil {
		info.ShippingAddress = strings.TrimSpace(addr.Address)
		info.ReceiverName = strings.TrimSpace(addr.Receiver)
		info.ReceiverPhone = strings.TrimSpace(addr.Phone)
	}

	if info.ReceiverName == "" || info.ReceiverPhone == "" {
		var contact model.PartnerContact
		if err := pgdb.DB(ctx).
			Where("partner_type = ? AND partner_id = ?", pt, id).
			Order("is_default DESC, created_at ASC").
			First(&contact).Error; err == nil {
			if info.ReceiverName == "" {
				info.ReceiverName = strings.TrimSpace(contact.Name)
			}
			if info.ReceiverPhone == "" {
				info.ReceiverPhone = strings.TrimSpace(contact.Phone)
			}
		}
	}

	if info.ReceiverPhone != "" && !mask.HasFieldPerm(ctx, mask.PermPartnerContact, mask.S3) {
		if mask.IsMCP(ctx) {
			info.ReceiverPhone = ""
		} else {
			info.ReceiverPhone = "***"
		}
	}
	if info.ShippingAddress != "" && mask.IsMCP(ctx) {
		info.ShippingAddress = ""
	}
	return info, nil
}

