package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	mdmapi "base-admin/modules/mdm/api"
	"base-admin/modules/mdm/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ============================================================================
// 物料分类（mdm_category）
// ============================================================================

const (
	CategoryResetDay      = "day"
	CategoryResetMonth    = "month"
	CategoryResetYear     = "year"
	CategoryResetNever    = "never"
	GlobalSeqCategoryCode = "ALL"
)

type SaveCategoryReq struct {
	CatCode      string     `json:"catCode" binding:"required"`
	CatName      string     `json:"catName" binding:"required"`
	ParentID     *uuid.UUID `json:"parentId"`
	DateFmt      string     `json:"dateFmt"`
	SeqLen       int16      `json:"seqLen"`
	ResetPolicy  string     `json:"resetPolicy"`
	AllowGap     bool       `json:"allowGap"`
	UseGlobalSeq bool       `json:"useGlobalSeq"`
	Sort         int        `json:"sort"`
	Status       string     `json:"status"`
	Remark       string     `json:"remark"`
}

func formatCategoryDatePattern(pattern string, now time.Time) string {
	switch strings.TrimSpace(pattern) {
	case "", "none":
		return ""
	case "yyyyMMdd":
		return now.Format("20060102")
	case "yyyyMM":
		return now.Format("200601")
	case "yyyy":
		return now.Format("2006")
	default:
		r := strings.NewReplacer(
			"yyyy", now.Format("2006"),
			"MM", now.Format("01"),
			"dd", now.Format("02"),
		)
		return r.Replace(pattern)
	}
}

func computeCategoryScopeKey(resetPolicy string, now time.Time) string {
	switch strings.TrimSpace(resetPolicy) {
	case CategoryResetDay:
		return now.Format("20060102")
	case CategoryResetMonth:
		return now.Format("200601")
	case CategoryResetYear:
		return now.Format("2006")
	case CategoryResetNever:
		return "ALL"
	default:
		return "ALL"
	}
}

// FormatCategoryItemCode 根据物料分类编码规则（前缀=分类编码）生成物料编码样例或正式编码。
func FormatCategoryItemCode(prefix, dateFmt string, seqLen int16, seq int64, now time.Time) string {
	if seqLen <= 0 {
		seqLen = 4
	}
	if seqLen > 10 {
		seqLen = 10
	}
	datePart := formatCategoryDatePattern(dateFmt, now)
	return fmt.Sprintf("%s%s%0*d", strings.TrimSpace(prefix), datePart, int(seqLen), seq)
}

func normalizeCategoryCodeRule(dateFmt string, seqLen int16, resetPolicy string) (string, int16, string, error) {
	df := strings.TrimSpace(dateFmt)
	if df == "none" {
		df = ""
	}
	switch df {
	case "", "yyyyMMdd", "yyyyMM", "yyyy":
	default:
		return "", 0, "", httpx.BadRequest("日期段仅支持 yyyyMMdd / yyyyMM / yyyy / 无日期段")
	}
	if seqLen == 0 {
		seqLen = 4
	}
	if seqLen < 2 || seqLen > 10 {
		return "", 0, "", httpx.BadRequest("流水号位数必须在 2~10 之间")
	}
	rp := strings.TrimSpace(resetPolicy)
	if rp == "" {
		rp = CategoryResetNever
	}
	switch rp {
	case CategoryResetDay, CategoryResetMonth, CategoryResetYear, CategoryResetNever:
	default:
		return "", 0, "", httpx.BadRequest("重置策略仅支持 day/month/year/never")
	}
	return df, seqLen, rp, nil
}

// composeCategoryCodePrefix 拼接「祖先编码链 + 当前分类编码」作为完整编号前缀（上级编码 + 下级编码）。
func composeCategoryCodePrefix(cat model.Category, codeByID map[uuid.UUID]string) string {
	var b strings.Builder
	for _, aid := range cat.Ancestors {
		if c := strings.TrimSpace(codeByID[aid]); c != "" {
			b.WriteString(c)
		}
	}
	b.WriteString(strings.TrimSpace(cat.CatCode))
	return b.String()
}

// fillCategoryCodePrefixes 批量计算并回填每个分类的完整编号前缀（上级编码 + 下级编码）。
func (s *Service) fillCategoryCodePrefixes(ctx context.Context, list []model.Category) error {
	if len(list) == 0 {
		return nil
	}
	codeByID := make(map[uuid.UUID]string, len(list))
	missing := make([]uuid.UUID, 0)
	missingSet := make(map[uuid.UUID]struct{})
	for _, c := range list {
		codeByID[c.ID] = c.CatCode
	}
	for _, c := range list {
		for _, aid := range c.Ancestors {
			if _, ok := codeByID[aid]; !ok {
				if _, seen := missingSet[aid]; !seen {
					missingSet[aid] = struct{}{}
					missing = append(missing, aid)
				}
			}
		}
	}
	if len(missing) > 0 {
		var ancRows []struct {
			ID      uuid.UUID
			CatCode string
		}
		if err := pgdb.DB(ctx).Model(&model.Category{}).
			Select("id, cat_code").
			Where("id IN ?", missing).
			Find(&ancRows).Error; err != nil {
			return err
		}
		for _, r := range ancRows {
			codeByID[r.ID] = r.CatCode
		}
	}
	for i := range list {
		list[i].CodePrefix = composeCategoryCodePrefix(list[i], codeByID)
	}
	return nil
}

// resolveCategoryCodePrefix 解析单个分类的完整编号前缀（上级编码 + 下级编码）。
func (s *Service) resolveCategoryCodePrefix(ctx context.Context, cat model.Category) (string, error) {
	if len(cat.Ancestors) == 0 {
		return strings.TrimSpace(cat.CatCode), nil
	}
	var ancRows []struct {
		ID      uuid.UUID
		CatCode string
	}
	if err := pgdb.DB(ctx).Model(&model.Category{}).
		Select("id, cat_code").
		Where("id IN ?", []uuid.UUID(cat.Ancestors)).
		Find(&ancRows).Error; err != nil {
		return "", err
	}
	codeByID := make(map[uuid.UUID]string, len(ancRows))
	for _, r := range ancRows {
		codeByID[r.ID] = r.CatCode
	}
	return composeCategoryCodePrefix(cat, codeByID), nil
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
	if err := s.fillCategoryCodePrefixes(ctx, list); err != nil {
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

// findAllCategoryInSlice 在分类列表中定位全局基准分类（编码为 ALL，优先顶级分类）。
func findAllCategoryInSlice(list []model.Category) *model.Category {
	var fallback *model.Category
	for i := range list {
		if strings.EqualFold(strings.TrimSpace(list[i].CatCode), GlobalSeqCategoryCode) {
			if list[i].ParentID == nil {
				c := list[i]
				return &c
			}
			if fallback == nil {
				c := list[i]
				fallback = &c
			}
		}
	}
	return fallback
}

// effectiveCategorySeqLen 计算分类实际生效的流水位数（开启全局流水号时取 ALL 分类的流水位数）。
func effectiveCategorySeqLen(cat model.Category, allCat *model.Category) int16 {
	if cat.UseGlobalSeq && allCat != nil && cat.ID != allCat.ID && allCat.SeqLen > 0 {
		return allCat.SeqLen
	}
	if cat.SeqLen <= 0 {
		return 4
	}
	return cat.SeqLen
}

// findGlobalSeqCategory 查询当前租户中编码为 ALL 的分类（优先顶级分类）。
func (s *Service) findGlobalSeqCategory(ctx context.Context) (*model.Category, error) {
	var list []model.Category
	if err := pgdb.DB(ctx).Model(&model.Category{}).
		Where("UPPER(cat_code) = ?", GlobalSeqCategoryCode).
		Order("created_at ASC").
		Find(&list).Error; err != nil {
		return nil, err
	}
	return findAllCategoryInSlice(list), nil
}

// findCategoryPreviewConflict 检查候选分类集合中是否存在编号预览重复，返回冲突预览与冲突双方分类名。
func findCategoryPreviewConflict(all []model.Category, watchIDs map[uuid.UUID]struct{}, now time.Time) (preview, conflictName string) {
	codeByID := make(map[uuid.UUID]string, len(all))
	for _, c := range all {
		codeByID[c.ID] = c.CatCode
	}
	allCat := findAllCategoryInSlice(all)
	seen := make(map[string]model.Category, len(all))
	for _, c := range all {
		seqLen := effectiveCategorySeqLen(c, allCat)
		p := FormatCategoryItemCode(composeCategoryCodePrefix(c, codeByID), c.DateFmt, seqLen, 1, now)
		if prev, exists := seen[p]; exists {
			_, curWatched := watchIDs[c.ID]
			_, prevWatched := watchIDs[prev.ID]
			if curWatched || prevWatched {
				if curWatched && !prevWatched {
					return p, prev.CatName
				}
				return p, c.CatName
			}
		} else {
			seen[p] = c
		}
	}
	return "", ""
}

// checkCategoryUniqueness 校验：
// 1. 同一上级分类（含顶级）下 cat_code 不可重复；
// 2. 生成的编号预览（上级编码+下级编码+日期段+流水）在全部分类中不可重复（编辑时含受影响子孙节点及引用 ALL 的全局流水分类）。
func (s *Service) checkCategoryUniqueness(
	ctx context.Context,
	targetID *uuid.UUID,
	parentID *uuid.UUID,
	catCode, catName string,
	newAncestors model.UUIDArray,
	dateFmt string,
	seqLen int16,
	useGlobalSeq bool,
	parentChanged bool,
) error {
	db := pgdb.DB(ctx)

	// 1. 校验同一上级分类下 cat_code 是否重复
	q := db.Model(&model.Category{}).Where("cat_code = ?", catCode)
	if parentID == nil {
		q = q.Where("parent_id IS NULL")
	} else {
		q = q.Where("parent_id = ?", *parentID)
	}
	if targetID != nil {
		q = q.Where("id <> ?", *targetID)
	}
	var dupCnt int64
	if err := q.Count(&dupCnt).Error; err != nil {
		return err
	}
	if dupCnt > 0 {
		return httpx.BadRequest("同一上级分类下已存在相同的分类编码: " + catCode)
	}

	// 2. 校验编号预览在全部分类中是否重复
	var all []model.Category
	if err := db.Select("id", "parent_id", "ancestors", "cat_code", "cat_name", "date_fmt", "seq_len", "use_global_seq").Find(&all).Error; err != nil {
		return err
	}
	watchIDs := make(map[uuid.UUID]struct{})
	if targetID == nil {
		virtID := uuid.New()
		watchIDs[virtID] = struct{}{}
		all = append(all, model.Category{
			BaseModel:    pgdb.BaseModel{ID: virtID},
			CatCode:      catCode,
			CatName:      catName,
			ParentID:     parentID,
			Ancestors:    newAncestors,
			DateFmt:      dateFmt,
			SeqLen:       seqLen,
			UseGlobalSeq: useGlobalSeq,
		})
	} else {
		watchIDs[*targetID] = struct{}{}
		isEditingAll := strings.EqualFold(catCode, GlobalSeqCategoryCode)
		for i := range all {
			if all[i].ID == *targetID {
				all[i].CatCode = catCode
				all[i].CatName = catName
				all[i].ParentID = parentID
				all[i].Ancestors = newAncestors
				all[i].DateFmt = dateFmt
				all[i].SeqLen = seqLen
				all[i].UseGlobalSeq = useGlobalSeq
				continue
			}
			if isEditingAll && all[i].UseGlobalSeq {
				watchIDs[all[i].ID] = struct{}{}
			}
			for _, aid := range all[i].Ancestors {
				if aid == *targetID {
					watchIDs[all[i].ID] = struct{}{}
					if parentChanged {
						all[i].Ancestors = rebuildDescendantAncestors(*targetID, newAncestors, all[i].Ancestors)
					}
					break
				}
			}
		}
	}
	if preview, conflictName := findCategoryPreviewConflict(all, watchIDs, time.Now()); preview != "" {
		return httpx.BadRequest(fmt.Sprintf("编号预览「%s」与分类「%s」重复，请调整分类编码、日期段或流水位数", preview, conflictName))
	}
	return nil
}

func (s *Service) CreateCategory(ctx context.Context, req SaveCategoryReq) (*model.Category, error) {
	dateFmt, seqLen, resetPolicy, err := normalizeCategoryCodeRule(req.DateFmt, req.SeqLen, req.ResetPolicy)
	if err != nil {
		return nil, err
	}
	catCode := strings.TrimSpace(req.CatCode)
	catName := strings.TrimSpace(req.CatName)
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

	allowGap := req.AllowGap
	if req.UseGlobalSeq {
		if req.ParentID == nil && strings.EqualFold(catCode, GlobalSeqCategoryCode) {
			return nil, httpx.BadRequest("ALL 分类本身作为全局流水号基准分类，无需开启「使用全局流水号」")
		}
		allCat, aErr := s.findGlobalSeqCategory(ctx)
		if aErr != nil {
			return nil, aErr
		}
		if allCat == nil {
			return nil, httpx.BadRequest("未找到编码为 ALL 的分类，请先维护 ALL 分类后再开启「使用全局流水号」")
		}
		seqLen = allCat.SeqLen
		resetPolicy = allCat.ResetPolicy
		allowGap = allCat.AllowGap
	}

	if err := s.checkCategoryUniqueness(ctx, nil, req.ParentID, catCode, catName, ancestors, dateFmt, seqLen, req.UseGlobalSeq, false); err != nil {
		return nil, err
	}

	sortVal := req.Sort
	if sortVal <= 0 {
		q := pgdb.DB(ctx).Model(&model.Category{}).Select("COALESCE(MAX(sort), 0)")
		if req.ParentID == nil {
			q = q.Where("parent_id IS NULL")
		} else {
			q = q.Where("parent_id = ?", *req.ParentID)
		}
		var maxSort int
		if err := q.Scan(&maxSort).Error; err != nil {
			return nil, err
		}
		sortVal = maxSort + 1
	}

	cat := &model.Category{
		CatCode:      catCode,
		CatName:      catName,
		ParentID:     req.ParentID,
		Ancestors:    ancestors,
		DateFmt:      dateFmt,
		SeqLen:       seqLen,
		ResetPolicy:  resetPolicy,
		AllowGap:     allowGap,
		UseGlobalSeq: req.UseGlobalSeq,
		Sort:         sortVal,
		Status:       NormalizeStatus(req.Status),
		Remark:       strings.TrimSpace(req.Remark),
	}
	if err := pgdb.DB(ctx).Create(cat).Error; err != nil {
		return nil, err
	}
	if prefix, pErr := s.resolveCategoryCodePrefix(ctx, *cat); pErr == nil {
		cat.CodePrefix = prefix
	}
	return cat, nil
}

func (s *Service) UpdateCategory(ctx context.Context, id uuid.UUID, req SaveCategoryReq) (*model.Category, error) {
	dateFmt, seqLen, resetPolicy, err := normalizeCategoryCodeRule(req.DateFmt, req.SeqLen, req.ResetPolicy)
	if err != nil {
		return nil, err
	}
	if req.ParentID != nil && *req.ParentID == uuid.Nil {
		req.ParentID = nil
	}
	if req.ParentID != nil && *req.ParentID == id {
		return nil, httpx.BadRequestKey("mdm.err.categoryParentSelf")
	}

	var updated model.Category
	err = s.InTx(ctx, func(txCtx context.Context) error {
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

		catCode := strings.TrimSpace(req.CatCode)
		catName := strings.TrimSpace(req.CatName)
		allowGap := req.AllowGap
		if req.UseGlobalSeq {
			if req.ParentID == nil && strings.EqualFold(catCode, GlobalSeqCategoryCode) {
				return httpx.BadRequest("ALL 分类本身作为全局流水号基准分类，无需开启「使用全局流水号」")
			}
			allCat, aErr := s.findGlobalSeqCategory(txCtx)
			if aErr != nil {
				return aErr
			}
			if allCat == nil || allCat.ID == id {
				return httpx.BadRequest("未找到编码为 ALL 的分类，请先维护 ALL 分类后再开启「使用全局流水号」")
			}
			seqLen = allCat.SeqLen
			resetPolicy = allCat.ResetPolicy
			allowGap = allCat.AllowGap
		}
		parentChanged := !sameUUIDPtr(old.ParentID, req.ParentID)
		if err := s.checkCategoryUniqueness(txCtx, &id, req.ParentID, catCode, catName, newAncestors, dateFmt, seqLen, req.UseGlobalSeq, parentChanged); err != nil {
			return err
		}

		if err := pgdb.DB(txCtx).Model(&model.Category{}).Where("id = ?", id).Updates(map[string]any{
			"cat_code":       catCode,
			"cat_name":       catName,
			"parent_id":      req.ParentID,
			"ancestors":      newAncestors,
			"date_fmt":       dateFmt,
			"seq_len":        seqLen,
			"reset_policy":   resetPolicy,
			"allow_gap":      allowGap,
			"use_global_seq": req.UseGlobalSeq,
			"sort":           req.Sort,
			"status":         NormalizeStatus(req.Status),
			"remark":         strings.TrimSpace(req.Remark),
		}).Error; err != nil {
			return err
		}

		// 若父节点发生变化，级联重写所有子孙节点的 ancestors
		if parentChanged {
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
	if prefix, pErr := s.resolveCategoryCodePrefix(ctx, updated); pErr == nil {
		updated.CodePrefix = prefix
	}
	return &updated, nil
}

// NextCategoryItemCode 按物料分类编码规则（前缀 = 上级编码 + 下级编码）并发安全生成下一个物料编码。
func (s *Service) NextCategoryItemCode(ctx context.Context, categoryID uuid.UUID) (string, error) {
	if categoryID == uuid.Nil {
		return "", httpx.BadRequestKey("mdm.err.categoryNotFound")
	}
	db := pgdb.DB(ctx)
	var cat model.Category
	if err := db.Where("id = ?", categoryID).First(&cat).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", httpx.BadRequestKey("mdm.err.categoryNotFound")
		}
		return "", err
	}
	dateFmt, seqLen, resetPolicy, err := normalizeCategoryCodeRule(cat.DateFmt, cat.SeqLen, cat.ResetPolicy)
	if err != nil {
		return "", err
	}
	seqCatID := cat.ID
	allowGap := cat.AllowGap
	if cat.UseGlobalSeq {
		allCat, aErr := s.findGlobalSeqCategory(ctx)
		if aErr != nil {
			return "", aErr
		}
		if allCat == nil {
			return "", httpx.BadRequest("未找到编码为 ALL 的分类，无法使用全局流水号生成编码")
		}
		_, allSeqLen, allResetPolicy, normErr := normalizeCategoryCodeRule(allCat.DateFmt, allCat.SeqLen, allCat.ResetPolicy)
		if normErr != nil {
			return "", normErr
		}
		seqCatID = allCat.ID
		seqLen = allSeqLen
		resetPolicy = allResetPolicy
		allowGap = allCat.AllowGap
	}
	fullPrefix, err := s.resolveCategoryCodePrefix(ctx, cat)
	if err != nil {
		return "", err
	}
	now := time.Now()
	scopeKey := computeCategoryScopeKey(resetPolicy, now)

	incSeq := func(execDB *gorm.DB) (int64, error) {
		seed := model.CategoryCodeSeq{
			ID:         pgdb.NewID(),
			CategoryID: seqCatID,
			ScopeKey:   scopeKey,
			Seq:        0,
			UpdatedAt:  now,
		}
		if err := execDB.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
			return 0, err
		}
		var updated model.CategoryCodeSeq
		if err := execDB.Model(&updated).
			Clauses(clause.Returning{Columns: []clause.Column{{Name: "seq"}}}).
			Where("category_id = ? AND scope_key = ?", seqCatID, scopeKey).
			Updates(map[string]any{
				"seq":        gorm.Expr("seq + 1"),
				"updated_at": gorm.Expr("now()"),
			}).Error; err != nil {
			return 0, err
		}
		if updated.Seq <= 0 {
			return 0, httpx.Internal("生成物料分类编码序列失败", nil)
		}
		return updated.Seq, nil
	}

	var seq int64
	if allowGap && s.tx != nil && s.ext != nil {
		gapCtx, release := s.ext.DBScope.Get().Enter(context.WithoutCancel(ctx))
		defer release()
		err = s.tx.InTx(gapCtx, func(txCtx context.Context) error {
			var innerErr error
			seq, innerErr = incSeq(pgdb.DB(txCtx))
			return innerErr
		})
	} else {
		seq, err = incSeq(db)
	}
	if err != nil {
		return "", err
	}
	return FormatCategoryItemCode(fullPrefix, dateFmt, seqLen, seq, now), nil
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
