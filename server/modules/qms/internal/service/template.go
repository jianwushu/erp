package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"base-admin/modules/qms/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"gorm.io/gorm"
)

type TemplateQuery struct {
	ItemCode string
	Page     int
	PageSize int
}

type SaveTemplateReq struct {
	ItemCode string                    `json:"itemCode"`
	Items    []model.IQCInspectionItem `json:"items"`
}

func (s *Service) ListTemplates(ctx context.Context, q TemplateQuery) ([]model.IQCTemplateView, int64, error) {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 || q.PageSize > 200 {
		q.PageSize = 20
	}
	db := pgdb.DB(ctx).Model(&model.QmsIqcInspectionTemplate{})
	if code := strings.TrimSpace(q.ItemCode); code != "" {
		db = db.Where("item_code ILIKE ?", "%"+code+"%")
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.QmsIqcInspectionTemplate
	if err := db.Order("updated_at DESC, item_code ASC").
		Offset((q.Page - 1) * q.PageSize).
		Limit(q.PageSize).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]model.IQCTemplateView, 0, len(rows))
	for _, r := range rows {
		items := r.Items
		if items == nil {
			items = []model.IQCInspectionItem{}
		}
		v := model.IQCTemplateView{
			ID:        r.ID,
			ItemCode:  r.ItemCode,
			Items:     items,
			UpdateEmp: r.UpdateEmp,
			UpdatedAt: r.UpdatedAt,
		}
		if info, err := s.mdm.GetItemByCode(ctx, r.ItemCode); err == nil && info != nil {
			v.ItemName = info.ItemName
		}
		out = append(out, v)
	}
	return out, total, nil
}

func (s *Service) GetTemplateByItemCode(ctx context.Context, itemCode string) (*model.IQCTemplateView, error) {
	code := strings.TrimSpace(itemCode)
	if code == "" {
		return nil, nil
	}
	var entity model.QmsIqcInspectionTemplate
	err := pgdb.DB(ctx).Where("item_code = ?", code).First(&entity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	items := entity.Items
	if items == nil {
		items = []model.IQCInspectionItem{}
	}
	v := &model.IQCTemplateView{
		ID:        entity.ID,
		ItemCode:  entity.ItemCode,
		Items:     items,
		UpdateEmp: entity.UpdateEmp,
		UpdatedAt: entity.UpdatedAt,
	}
	if info, err := s.mdm.GetItemByCode(ctx, entity.ItemCode); err == nil && info != nil {
		v.ItemName = info.ItemName
	}
	return v, nil
}

func ValidateIQCTemplate(itemCode string, items []model.IQCInspectionItem) (string, error) {
	code := strings.TrimSpace(itemCode)
	if code == "" || utf8.RuneCountInString(code) > 128 {
		return "", httpx.BadRequestKey("qms.iqc.itemCodeRequired")
	}
	if len(items) == 0 {
		return "", httpx.BadRequestKey("qms.iqc.templateItemsRequired")
	}
	names := make(map[string]bool)
	for i := range items {
		it := &items[i]
		it.ItemName = strings.TrimSpace(it.ItemName)
		it.Standard = strings.TrimSpace(it.Standard)
		it.Category = strings.TrimSpace(it.Category)
		it.Method = strings.TrimSpace(it.Method)
		it.Tool = strings.TrimSpace(it.Tool)
		it.SuggestedSampleSize = strings.TrimSpace(it.SuggestedSampleSize)
		it.LowerLimit = strings.TrimSpace(it.LowerLimit)
		it.UpperLimit = strings.TrimSpace(it.UpperLimit)
		it.FixedValue = strings.TrimSpace(it.FixedValue)
		switch it.Category {
		case "", "来料", "外观", "尺寸", "功能":
		default:
			return "", httpx.BadRequest(fmt.Sprintf("第 %d 行的类别应为来料、外观、尺寸或功能", i+1))
		}
		it.Severity = strings.ToUpper(strings.TrimSpace(it.Severity))
		if it.ItemName == "" || it.Standard == "" {
			return "", httpx.BadRequest(fmt.Sprintf("第 %d 行的检验项目和检验要求不能为空", i+1))
		}
		key := it.Category + "\x00" + it.ItemName
		if names[key] {
			return "", httpx.BadRequest("检验项目重复，请检查 " + it.ItemName)
		}
		names[key] = true
		if it.Severity == "" {
			it.Severity = "MAJOR"
		}
		switch it.Severity {
		case "CRITICAL", "MAJOR", "MINOR":
		default:
			return "", httpx.BadRequest(fmt.Sprintf("第 %d 行的缺陷等级无效", i+1))
		}
	}
	return code, nil
}

func (s *Service) SaveTemplate(ctx context.Context, req SaveTemplateReq) (*model.IQCTemplateView, error) {
	code, err := ValidateIQCTemplate(req.ItemCode, req.Items)
	if err != nil {
		return nil, err
	}
	itemInfo, err := s.mdm.GetItemByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if itemInfo == nil {
		return nil, httpx.BadRequestKey("qms.iqc.itemCodeNotFound")
	}
	oper := currentOper(ctx)
	db := pgdb.DB(ctx)

	var existing model.QmsIqcInspectionTemplate
	err = db.Where("item_code = ?", code).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		entity := model.QmsIqcInspectionTemplate{
			ItemCode:  code,
			Items:     req.Items,
			UpdateEmp: oper,
		}
		if err := db.Create(&entity).Error; err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else {
		existing.Items = req.Items
		existing.UpdateEmp = oper
		if err := db.Save(&existing).Error; err != nil {
			return nil, err
		}
	}
	return s.GetTemplateByItemCode(ctx, code)
}

func (s *Service) DeleteTemplate(ctx context.Context, itemCode string) error {
	code := strings.TrimSpace(itemCode)
	if code == "" {
		return httpx.BadRequestKey("qms.iqc.itemCodeRequired")
	}
	return pgdb.DB(ctx).Where("item_code = ?", code).Delete(&model.QmsIqcInspectionTemplate{}).Error
}

// ParseIQCTemplateRows 解析 Excel 导入的 IQC 检验项行并按物料编码分组校验。
func ParseIQCTemplateRows(rows []map[string]string) ([]SaveTemplateReq, error) {
	if len(rows) == 0 {
		return nil, httpx.BadRequest("Excel 中没有可导入的检验项")
	}
	for _, header := range []string{"物料类型IPN", "类别（来料、外观、尺寸、功能）", "检验项目", "检验要求（尺寸实测，mm）", "检验方法", "工具", "建议抽样数目"} {
		if _, ok := rows[0][header]; !ok {
			return nil, httpx.BadRequest("缺少表头 " + header + "，请使用导入模板")
		}
	}
	list := make([]SaveTemplateReq, 0)
	indices := make(map[string]int)
	for i, row := range rows {
		ipn := strings.TrimSpace(row["物料类型IPN"])
		if ipn == "" {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d 条数据的物料编码（IPN）不能为空", i+1))
		}
		index, ok := indices[ipn]
		if !ok {
			index = len(list)
			indices[ipn] = index
			list = append(list, SaveTemplateReq{ItemCode: ipn})
		}
		category := strings.TrimSpace(row["类别（来料、外观、尺寸、功能）"])
		if category == "" {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d 条数据的类别不能为空", i+1))
		}
		list[index].Items = append(list[index].Items, model.IQCInspectionItem{
			Category:            category,
			ItemName:            row["检验项目"],
			Standard:            row["检验要求（尺寸实测，mm）"],
			LowerLimit:          row["下限"],
			UpperLimit:          row["上限"],
			FixedValue:          row["固定值"],
			Method:              row["检验方法"],
			Tool:                row["工具"],
			SuggestedSampleSize: row["建议抽样数目"],
			Severity:            "MAJOR",
		})
	}
	for i := range list {
		code, err := ValidateIQCTemplate(list[i].ItemCode, list[i].Items)
		if err != nil {
			return nil, httpx.BadRequest(fmt.Sprintf("物料 %s 校验失败，%s", list[i].ItemCode, err.Error()))
		}
		list[i].ItemCode = code
	}
	return list, nil
}

func (s *Service) ImportTemplates(ctx context.Context, rows []map[string]string, updateSupport bool) (string, error) {
	list, err := ParseIQCTemplateRows(rows)
	if err != nil {
		return "", err
	}
	for _, tpl := range list {
		info, err := s.mdm.GetItemByCode(ctx, tpl.ItemCode)
		if err != nil {
			return "", err
		}
		if info == nil {
			return "", httpx.BadRequest(fmt.Sprintf("物料编码 %s 不存在，请先在基础资料维护物料", tpl.ItemCode))
		}
	}

	oper := currentOper(ctx)
	saved, skipped := 0, 0
	if err := s.tx.InTx(ctx, func(txCtx context.Context) error {
		txDB := pgdb.DB(txCtx)
		for _, tpl := range list {
			var existing model.QmsIqcInspectionTemplate
			err := txDB.Where("item_code = ?", tpl.ItemCode).First(&existing).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				entity := model.QmsIqcInspectionTemplate{
					ItemCode:  tpl.ItemCode,
					Items:     tpl.Items,
					UpdateEmp: oper,
				}
				if err := txDB.Create(&entity).Error; err != nil {
					return err
				}
				saved++
			} else if err != nil {
				return err
			} else if !updateSupport {
				skipped++
			} else {
				existing.Items = tpl.Items
				existing.UpdateEmp = oper
				if err := txDB.Save(&existing).Error; err != nil {
					return err
				}
				saved++
			}
		}
		return nil
	}); err != nil {
		return "", err
	}
	return fmt.Sprintf("导入完成，已保存 %d 个物料的检验项配置，跳过 %d 个已有物料。", saved, skipped), nil
}
