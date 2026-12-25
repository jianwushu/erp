package service

import (
	"context"
	"errors"
	"strings"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/mdm/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ============================================================================
// 物料分类（mdm_category）
// ============================================================================

type SaveCategoryReq struct {
	CatCode  string     `json:"catCode" binding:"required"`
	CatName  string     `json:"catName" binding:"required"`
	ParentID *uuid.UUID `json:"parentId"`
	Sort     int        `json:"sort"`
	Status   string     `json:"status"`
	Remark   string     `json:"remark"`
}

func (s *Service) ListCategories(ctx context.Context, keyword string, flat bool) ([]*model.Category, error) {
	q := pgdb.DB(ctx).Model(&model.Category{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("cat_code ILIKE ? OR cat_name ILIKE ?", like, like)
		flat = true
	}
	var list []model.Category
	if err := q.Order("sort ASC, cat_code ASC, created_at ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	if flat {
		out := make([]*model.Category, len(list))
		for i := range list {
			c := list[i]
			out[i] = &c
		}
		return out, nil
	}
	return buildCategoryTree(list), nil
}

func buildCategoryTree(list []model.Category) []*model.Category {
	nodes := make(map[uuid.UUID]*model.Category, len(list))
	for i := range list {
		c := list[i]
		c.Children = nil
		nodes[c.ID] = &c
	}
	var roots []*model.Category
	for i := range list {
		n := nodes[list[i].ID]
		if n.ParentID != nil {
			if p, ok := nodes[*n.ParentID]; ok {
				p.Children = append(p.Children, n)
				continue
			}
		}
		roots = append(roots, n)
	}
	return roots
}

func (s *Service) CreateCategory(ctx context.Context, req SaveCategoryReq) (*model.Category, error) {
	ancestors := model.UUIDArray{}
	if req.ParentID != nil && *req.ParentID != uuid.Nil {
		var parent model.Category
		if err := pgdb.DB(ctx).Where("id = ?", *req.ParentID).First(&parent).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, httpx.BadRequestKey("mdm.err.categoryNotFound")
			}
			return nil, err
		}
		ancestors = append(append(model.UUIDArray{}, parent.Ancestors...), parent.ID)
	} else {
		req.ParentID = nil
	}

	cat := &model.Category{
		CatCode:   strings.TrimSpace(req.CatCode),
		CatName:   strings.TrimSpace(req.CatName),
		ParentID:  req.ParentID,
		Ancestors: ancestors,
		Sort:      req.Sort,
		Status:    NormalizeStatus(req.Status),
		Remark:    strings.TrimSpace(req.Remark),
	}
	if err := pgdb.DB(ctx).Create(cat).Error; err != nil {
		return nil, err
	}
	return cat, nil
}

func (s *Service) UpdateCategory(ctx context.Context, id uuid.UUID, req SaveCategoryReq) (*model.Category, error) {
	if req.ParentID != nil && *req.ParentID == uuid.Nil {
		req.ParentID = nil
	}
	if req.ParentID != nil && *req.ParentID == id {
		return nil, httpx.BadRequestKey("mdm.err.categoryParentSelf")
	}

	var updated model.Category
	err := s.InTx(ctx, func(txCtx context.Context) error {
		var old model.Category
		if err := pgdb.DB(txCtx).Where("id = ?", id).First(&old).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("mdm.err.categoryNotFound")
			}
			return err
		}

		newAncestors := model.UUIDArray{}
		if req.ParentID != nil {
			var parent model.Category
			if err := pgdb.DB(txCtx).Where("id = ?", *req.ParentID).First(&parent).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return httpx.BadRequestKey("mdm.err.categoryNotFound")
				}
				return err
			}
			for _, a := range parent.Ancestors {
				if a == id {
					return httpx.BadRequestKey("mdm.err.categoryParentDescendant")
				}
			}
			newAncestors = append(append(model.UUIDArray{}, parent.Ancestors...), parent.ID)
		}

		if err := pgdb.DB(txCtx).Model(&model.Category{}).Where("id = ?", id).Updates(map[string]any{
			"cat_code":  strings.TrimSpace(req.CatCode),
			"cat_name":  strings.TrimSpace(req.CatName),
			"parent_id": req.ParentID,
			"ancestors": newAncestors,
			"sort":      req.Sort,
			"status":    NormalizeStatus(req.Status),
			"remark":    strings.TrimSpace(req.Remark),
		}).Error; err != nil {
			return err
		}

		// 若父节点发生变化，级联重写所有子孙节点的 ancestors
		if !sameUUIDPtr(old.ParentID, req.ParentID) {
			var children []model.Category
			if err := pgdb.DB(txCtx).Where("ancestors @> ARRAY[?::uuid]", id).Find(&children).Error; err != nil {
				return err
			}
			for _, child := range children {
				nextAnc := rebuildDescendantAncestors(id, newAncestors, child.Ancestors)
				if err := pgdb.DB(txCtx).Model(&model.Category{}).Where("id = ?", child.ID).Update("ancestors", nextAnc).Error; err != nil {
					return err
				}
			}
		}

		return pgdb.DB(txCtx).Where("id = ?", id).First(&updated).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// rebuildDescendantAncestors 当节点 nodeID 的祖先路径变更为 newNodeAncestors 时，重算子孙节点的 ancestors。
func rebuildDescendantAncestors(nodeID uuid.UUID, newNodeAncestors, childAncestors model.UUIDArray) model.UUIDArray {
	idx := -1
	for i, a := range childAncestors {
		if a == nodeID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return childAncestors
	}
	out := make(model.UUIDArray, 0, len(newNodeAncestors)+len(childAncestors)-idx)
	out = append(out, newNodeAncestors...)
	out = append(out, childAncestors[idx:]...)
	return out
}

func (s *Service) DeleteCategory(ctx context.Context, id uuid.UUID) error {
	var childCnt int64
	if err := pgdb.DB(ctx).Model(&model.Category{}).Where("parent_id = ?", id).Count(&childCnt).Error; err != nil {
		return err
	}
	if childCnt > 0 {
		return httpx.BadRequestKey("mdm.err.categoryHasChildren")
	}
	var itemCnt int64
	if err := pgdb.DB(ctx).Model(&model.Item{}).Where("category_id = ?", id).Count(&itemCnt).Error; err != nil {
		return err
	}
	if itemCnt > 0 {
		return httpx.BadRequestKey("mdm.err.categoryInUse")
	}
	res := pgdb.DB(ctx).Where("id = ?", id).Delete(&model.Category{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("mdm.err.categoryNotFound")
	}
	return nil
}

// ============================================================================
// 计量单位（mdm_unit）
// ============================================================================

type SaveUnitReq struct {
	UnitCode  string `json:"unitCode" binding:"required"`
	UnitName  string `json:"unitName" binding:"required"`
	Precision int16  `json:"precision"`
	Status    string `json:"status"`
	Remark    string `json:"remark"`
}

func (s *Service) ListUnits(ctx context.Context, keyword, status string) ([]model.Unit, error) {
	q := pgdb.DB(ctx).Model(&model.Unit{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("unit_code ILIKE ? OR unit_name ILIKE ?", like, like)
	}
	if st := strings.TrimSpace(status); st != "" {
		q = q.Where("status = ?", st)
	}
	var list []model.Unit
	if err := q.Order("unit_code ASC, created_at ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) CreateUnit(ctx context.Context, req SaveUnitReq) (*model.Unit, error) {
	if req.Precision < 0 || req.Precision > 6 {
		return nil, httpx.BadRequest("计量单位小数精度必须在 0~6 之间")
	}
	u := &model.Unit{
		UnitCode:  strings.TrimSpace(req.UnitCode),
		UnitName:  strings.TrimSpace(req.UnitName),
		Precision: req.Precision,
		Status:    NormalizeStatus(req.Status),
		Remark:    strings.TrimSpace(req.Remark),
	}
	if err := pgdb.DB(ctx).Create(u).Error; err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Service) UpdateUnit(ctx context.Context, id uuid.UUID, req SaveUnitReq) (*model.Unit, error) {
	if req.Precision < 0 || req.Precision > 6 {
		return nil, httpx.BadRequest("计量单位小数精度必须在 0~6 之间")
	}
	var u model.Unit
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.unitNotFound")
		}
		return nil, err
	}
	if err := pgdb.DB(ctx).Model(&model.Unit{}).Where("id = ?", id).Updates(map[string]any{
		"unit_code": strings.TrimSpace(req.UnitCode),
		"unit_name": strings.TrimSpace(req.UnitName),
		"precision": req.Precision,
		"status":    NormalizeStatus(req.Status),
		"remark":    strings.TrimSpace(req.Remark),
	}).Error; err != nil {
		return nil, err
	}
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Service) DeleteUnit(ctx context.Context, id uuid.UUID) error {
	var cnt int64
	if err := pgdb.DB(ctx).Model(&model.Item{}).Where("base_unit_id = ?", id).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return httpx.BadRequestKey("mdm.err.unitInUse")
	}
	if err := pgdb.DB(ctx).Model(&model.ItemUom{}).Where("unit_id = ?", id).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return httpx.BadRequestKey("mdm.err.unitInUse")
	}
	if err := pgdb.DB(ctx).Model(&model.BomItem{}).Where("unit_id = ?", id).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return httpx.BadRequestKey("mdm.err.unitInUse")
	}
	res := pgdb.DB(ctx).Where("id = ?", id).Delete(&model.Unit{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("mdm.err.unitNotFound")
	}
	return nil
}

// ============================================================================
// 税率（mdm_tax_rate）
// ============================================================================

type SaveTaxRateReq struct {
	TaxCode   string          `json:"taxCode" binding:"required"`
	TaxName   string          `json:"taxName" binding:"required"`
	Rate      decimal.Decimal `json:"rate"`
	IsDefault bool            `json:"isDefault"`
	Status    string          `json:"status"`
	Remark    string          `json:"remark"`
}

// ListActiveTaxRates 返回启用中的税率精简选项（供业务模块聚合下拉选项）。
func (s *Service) ListActiveTaxRates(ctx context.Context) ([]mdmapi.TaxRateInfo, error) {
	var rows []model.TaxRate
	if err := pgdb.DB(ctx).Model(&model.TaxRate{}).
		Select("id, tax_code, tax_name, rate, is_default").
		Where("status = ?", "active").
		Order("is_default DESC, rate ASC, tax_code ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]mdmapi.TaxRateInfo, 0, len(rows))
	for _, r := range rows {
		out = append(out, mdmapi.TaxRateInfo{
			ID:        r.ID,
			TaxCode:   r.TaxCode,
			TaxName:   r.TaxName,
			Rate:      r.Rate,
			IsDefault: r.IsDefault,
		})
	}
	return out, nil
}

func (s *Service) ListTaxRates(ctx context.Context, keyword, status string) ([]model.TaxRate, error) {
	q := pgdb.DB(ctx).Model(&model.TaxRate{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("tax_code ILIKE ? OR tax_name ILIKE ?", like, like)
	}
	if st := strings.TrimSpace(status); st != "" {
		q = q.Where("status = ?", st)
	}
	var list []model.TaxRate
	if err := q.Order("is_default DESC, rate ASC, tax_code ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) CreateTaxRate(ctx context.Context, req SaveTaxRateReq) (*model.TaxRate, error) {
	if req.Rate.IsNegative() || req.Rate.GreaterThan(decimal.NewFromInt(100)) {
		return nil, httpx.BadRequest("税率必须在 0~100 之间")
	}
	var out model.TaxRate
	err := s.InTx(ctx, func(txCtx context.Context) error {
		if req.IsDefault {
			if err := pgdb.DB(txCtx).Model(&model.TaxRate{}).Where("is_default = ?", true).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		out = model.TaxRate{
			TaxCode:   strings.TrimSpace(req.TaxCode),
			TaxName:   strings.TrimSpace(req.TaxName),
			Rate:      req.Rate,
			IsDefault: req.IsDefault,
			Status:    NormalizeStatus(req.Status),
			Remark:    strings.TrimSpace(req.Remark),
		}
		return pgdb.DB(txCtx).Create(&out).Error
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Service) UpdateTaxRate(ctx context.Context, id uuid.UUID, req SaveTaxRateReq) (*model.TaxRate, error) {
	if req.Rate.IsNegative() || req.Rate.GreaterThan(decimal.NewFromInt(100)) {
		return nil, httpx.BadRequest("税率必须在 0~100 之间")
	}
	var out model.TaxRate
	err := s.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Where("id = ?", id).First(&out).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("mdm.err.taxRateNotFound")
			}
			return err
		}
		if req.IsDefault {
			if err := pgdb.DB(txCtx).Model(&model.TaxRate{}).Where("id <> ? AND is_default = ?", id, true).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		if err := pgdb.DB(txCtx).Model(&model.TaxRate{}).Where("id = ?", id).Updates(map[string]any{
			"tax_code":   strings.TrimSpace(req.TaxCode),
			"tax_name":   strings.TrimSpace(req.TaxName),
			"rate":       req.Rate,
			"is_default": req.IsDefault,
			"status":     NormalizeStatus(req.Status),
			"remark":     strings.TrimSpace(req.Remark),
		}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Where("id = ?", id).First(&out).Error
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Service) DeleteTaxRate(ctx context.Context, id uuid.UUID) error {
	db := pgdb.DB(ctx)
	var cnt int64
	if err := db.Model(&model.Item{}).Where("default_tax_rate_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return httpx.BadRequest("该税率已被物料设为默认税率，禁止删除")
	}
	if err := db.Model(&model.Supplier{}).Where("default_tax_rate_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return httpx.BadRequest("该税率已被供应商设为默认税率，禁止删除")
	}
	if err := db.Model(&model.Customer{}).Where("default_tax_rate_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return httpx.BadRequest("该税率已被客户设为默认税率，禁止删除")
	}
	if err := s.guardDelete(ctx, mdmapi.RefEntityTaxRate, id, "税率"); err != nil {
		return err
	}
	res := db.Where("id = ?", id).Delete(&model.TaxRate{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("mdm.err.taxRateNotFound")
	}
	return nil
}

func (s *Service) GetTaxRate(ctx context.Context, id uuid.UUID) (*mdmapi.TaxRateInfo, error) {
	var tr model.TaxRate
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&tr).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.taxRateNotFound")
		}
		return nil, err
	}
	return &mdmapi.TaxRateInfo{
		ID:        tr.ID,
		TaxCode:   tr.TaxCode,
		TaxName:   tr.TaxName,
		Rate:      tr.Rate,
		IsDefault: tr.IsDefault,
	}, nil
}

// ============================================================================
// 币种（mdm_currency）
// ============================================================================

type SaveCurrencyReq struct {
	CurrencyCode string          `json:"currencyCode" binding:"required"`
	CurrencyName string          `json:"currencyName" binding:"required"`
	Symbol       string          `json:"symbol"`
	ExchangeRate decimal.Decimal `json:"exchangeRate"`
	IsBase       bool            `json:"isBase"`
	Status       string          `json:"status"`
	Remark       string          `json:"remark"`
}

// ListActiveCurrencies 返回启用中的币种精简选项（供业务模块聚合下拉选项）。
func (s *Service) ListActiveCurrencies(ctx context.Context) ([]mdmapi.CurrencyInfo, error) {
	var rows []model.Currency
	if err := pgdb.DB(ctx).Model(&model.Currency{}).
		Select("id, currency_code, currency_name, symbol, exchange_rate, is_base").
		Where("status = ?", "active").
		Order("is_base DESC, currency_code ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]mdmapi.CurrencyInfo, 0, len(rows))
	for _, r := range rows {
		out = append(out, mdmapi.CurrencyInfo{
			ID:           r.ID,
			CurrencyCode: r.CurrencyCode,
			CurrencyName: r.CurrencyName,
			Symbol:       r.Symbol,
			ExchangeRate: r.ExchangeRate,
			IsBase:       r.IsBase,
		})
	}
	return out, nil
}

func (s *Service) ListCurrencies(ctx context.Context, keyword, status string) ([]model.Currency, error) {
	q := pgdb.DB(ctx).Model(&model.Currency{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("currency_code ILIKE ? OR currency_name ILIKE ?", like, like)
	}
	if st := strings.TrimSpace(status); st != "" {
		q = q.Where("status = ?", st)
	}
	var list []model.Currency
	if err := q.Order("is_base DESC, currency_code ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) CreateCurrency(ctx context.Context, req SaveCurrencyReq) (*model.Currency, error) {
	rate := req.ExchangeRate
	if req.IsBase {
		rate = decimal.NewFromInt(1)
	}
	if !rate.GreaterThan(decimal.Zero) {
		return nil, httpx.BadRequest("汇率必须大于 0")
	}
	var out model.Currency
	err := s.InTx(ctx, func(txCtx context.Context) error {
		if req.IsBase {
			if err := pgdb.DB(txCtx).Model(&model.Currency{}).Where("is_base = ?", true).Update("is_base", false).Error; err != nil {
				return err
			}
		}
		out = model.Currency{
			CurrencyCode: strings.ToUpper(strings.TrimSpace(req.CurrencyCode)),
			CurrencyName: strings.TrimSpace(req.CurrencyName),
			Symbol:       strings.TrimSpace(req.Symbol),
			ExchangeRate: rate,
			IsBase:       req.IsBase,
			Status:       NormalizeStatus(req.Status),
			Remark:       strings.TrimSpace(req.Remark),
		}
		return pgdb.DB(txCtx).Create(&out).Error
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Service) UpdateCurrency(ctx context.Context, id uuid.UUID, req SaveCurrencyReq) (*model.Currency, error) {
	rate := req.ExchangeRate
	if req.IsBase {
		rate = decimal.NewFromInt(1)
	}
	if !rate.GreaterThan(decimal.Zero) {
		return nil, httpx.BadRequest("汇率必须大于 0")
	}
	var out model.Currency
	err := s.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Where("id = ?", id).First(&out).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.NotFoundKey("mdm.err.currencyNotFound")
			}
			return err
		}
		if req.IsBase {
			if err := pgdb.DB(txCtx).Model(&model.Currency{}).Where("id <> ? AND is_base = ?", id, true).Update("is_base", false).Error; err != nil {
				return err
			}
		}
		if err := pgdb.DB(txCtx).Model(&model.Currency{}).Where("id = ?", id).Updates(map[string]any{
			"currency_code": strings.ToUpper(strings.TrimSpace(req.CurrencyCode)),
			"currency_name": strings.TrimSpace(req.CurrencyName),
			"symbol":        strings.TrimSpace(req.Symbol),
			"exchange_rate": rate,
			"is_base":       req.IsBase,
			"status":        NormalizeStatus(req.Status),
			"remark":        strings.TrimSpace(req.Remark),
		}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Where("id = ?", id).First(&out).Error
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Service) DeleteCurrency(ctx context.Context, id uuid.UUID) error {
	var cur model.Currency
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&cur).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("mdm.err.currencyNotFound")
		}
		return err
	}
	if cur.IsBase {
		return httpx.BadRequest("本位币不允许删除")
	}
	res := pgdb.DB(ctx).Where("id = ?", id).Delete(&model.Currency{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("mdm.err.currencyNotFound")
	}
	return nil
}

func (s *Service) GetCurrency(ctx context.Context, code string) (*mdmapi.CurrencyInfo, error) {
	var cur model.Currency
	if err := pgdb.DB(ctx).Where("currency_code = ?", strings.ToUpper(strings.TrimSpace(code))).First(&cur).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.currencyNotFound")
		}
		return nil, err
	}
	return &mdmapi.CurrencyInfo{
		ID:           cur.ID,
		CurrencyCode: cur.CurrencyCode,
		CurrencyName: cur.CurrencyName,
		Symbol:       cur.Symbol,
		ExchangeRate: cur.ExchangeRate,
		IsBase:       cur.IsBase,
	}, nil
}

// ============================================================================
// 结算条件（mdm_payment_term）
// ============================================================================

type SavePaymentTermReq struct {
	TermCode   string                 `json:"termCode" binding:"required"`
	TermName   string                 `json:"termName" binding:"required"`
	CreditDays int                    `json:"creditDays"`
	Stages     model.PaymentStageList `json:"stages"`
	Status     string                 `json:"status"`
	Remark     string                 `json:"remark"`
}

func (s *Service) ListPaymentTerms(ctx context.Context, keyword, status string) ([]model.PaymentTerm, error) {
	q := pgdb.DB(ctx).Model(&model.PaymentTerm{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("term_code ILIKE ? OR term_name ILIKE ?", like, like)
	}
	if st := strings.TrimSpace(status); st != "" {
		q = q.Where("status = ?", st)
	}
	var list []model.PaymentTerm
	if err := q.Order("term_code ASC, created_at ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) CreatePaymentTerm(ctx context.Context, req SavePaymentTermReq) (*model.PaymentTerm, error) {
	if req.CreditDays < 0 {
		return nil, httpx.BadRequest("账期天数不能为负数")
	}
	stages := req.Stages
	if stages == nil {
		stages = model.PaymentStageList{}
	}
	pt := &model.PaymentTerm{
		TermCode:   strings.TrimSpace(req.TermCode),
		TermName:   strings.TrimSpace(req.TermName),
		CreditDays: req.CreditDays,
		Stages:     stages,
		Status:     NormalizeStatus(req.Status),
		Remark:     strings.TrimSpace(req.Remark),
	}
	if err := pgdb.DB(ctx).Create(pt).Error; err != nil {
		return nil, err
	}
	return pt, nil
}

func (s *Service) UpdatePaymentTerm(ctx context.Context, id uuid.UUID, req SavePaymentTermReq) (*model.PaymentTerm, error) {
	if req.CreditDays < 0 {
		return nil, httpx.BadRequest("账期天数不能为负数")
	}
	var pt model.PaymentTerm
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&pt).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("mdm.err.paymentTermNotFound")
		}
		return nil, err
	}
	stages := req.Stages
	if stages == nil {
		stages = model.PaymentStageList{}
	}
	if err := pgdb.DB(ctx).Model(&model.PaymentTerm{}).Where("id = ?", id).Updates(map[string]any{
		"term_code":   strings.TrimSpace(req.TermCode),
		"term_name":   strings.TrimSpace(req.TermName),
		"credit_days": req.CreditDays,
		"stages":      stages,
		"status":      NormalizeStatus(req.Status),
		"remark":      strings.TrimSpace(req.Remark),
	}).Error; err != nil {
		return nil, err
	}
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&pt).Error; err != nil {
		return nil, err
	}
	return &pt, nil
}

func (s *Service) DeletePaymentTerm(ctx context.Context, id uuid.UUID) error {
	db := pgdb.DB(ctx)
	var cnt int64
	if err := db.Model(&model.Supplier{}).Where("payment_term_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return httpx.BadRequest("该结算条件已被供应商引用，禁止删除")
	}
	if err := db.Model(&model.Customer{}).Where("payment_term_id = ?", id).Limit(1).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return httpx.BadRequest("该结算条件已被客户引用，禁止删除")
	}
	if err := s.guardDelete(ctx, mdmapi.RefEntityPaymentTerm, id, "结算条件"); err != nil {
		return err
	}
	res := db.Where("id = ?", id).Delete(&model.PaymentTerm{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("mdm.err.paymentTermNotFound")
	}
	return nil
}
