package service

import (
	"bufio"
	"context"
	"encoding/csv"
	"io"
	"path/filepath"
	"strings"
	"time"

	invapi "base-admin/modules/scm/inv/api"
	"base-admin/modules/scm/inv/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	serialChunkSize      = 2000
	serialMaxLen         = 80
	serialPreviewLimit   = 3
	serialValidateMaxErr = 50
)

// SerialPoolListResp 序列号池分页查询结果。
type SerialPoolListResp struct {
	PoolID    uuid.UUID `json:"poolId"`
	List      []string  `json:"list"`
	Total     int64     `json:"total"`     // 过滤后的命中总数
	PoolTotal int64     `json:"poolTotal"` // 池内全部序列号总数
	Preview   []string  `json:"preview"`
	Page      int       `json:"page"`
	PageSize  int       `json:"pageSize"`
}

// SerialPoolMutateResp 序列号池写入/导入/挑号统计结果。
type SerialPoolMutateResp struct {
	PoolID     uuid.UUID `json:"poolId"`
	Added      int       `json:"added"`
	Duplicates int       `json:"duplicates"`
	Invalid    int       `json:"invalid"`
	Total      int64     `json:"total"`
	Preview    []string  `json:"preview"`
}

// InStockSerialOption 在库序列号精简只读选项（供出库弹窗分页选号）。
type InStockSerialOption struct {
	SerialNo   string    `json:"serialNo"`
	BatchID    uuid.UUID `json:"batchId"`
	LocationID uuid.UUID `json:"locationId"`
	CreatedAt  time.Time `json:"createdAt"`
}

// InStockSerialQuery 在库序列号分页搜索条件。
type InStockSerialQuery struct {
	WarehouseID   *uuid.UUID
	ItemID        *uuid.UUID
	Keyword       string
	ExcludePoolID *uuid.UUID
	Page          int
	PageSize      int
}

// PickInStockSerialReq 出库挑号入参。
type PickInStockSerialReq struct {
	WarehouseID uuid.UUID `json:"warehouseId"`
	ItemID      uuid.UUID `json:"itemId"`
	Keyword     string    `json:"keyword"`
	Count       int       `json:"count"`     // >0 时按 FIFO 自动挑选前 N 个未入池的在库序列号
	SerialNos   []string  `json:"serialNos"` // 显式勾选的序列号
}

// ValidateSerialPoolReq 序列号池预校验入参。
type ValidateSerialPoolReq struct {
	Direction   string    `json:"direction"` // in | out
	WarehouseID uuid.UUID `json:"warehouseId"`
	ItemID      uuid.UUID `json:"itemId"`
}

// SerialValidationIssue 单条序列号预校验异常。
type SerialValidationIssue struct {
	SerialNo string `json:"serialNo"`
	Reason   string `json:"reason"`
}

// ValidateSerialPoolResp 序列号池预校验结果。
type ValidateSerialPoolResp struct {
	Valid      bool                    `json:"valid"`
	Total      int64                   `json:"total"`
	ErrorCount int                     `json:"errorCount"`
	Errors     []SerialValidationIssue `json:"errors"`
}

// GetSerialPoolSummaries 批量查询多个序列号池的总数与前 3 条样本预览（供各业务单据详情使用）。
func (s *Service) GetSerialPoolSummaries(ctx context.Context, poolIDs []uuid.UUID) (map[uuid.UUID]invapi.SerialPoolSummary, error) {
	out := make(map[uuid.UUID]invapi.SerialPoolSummary, len(poolIDs))
	if len(poolIDs) == 0 {
		return out, nil
	}
	uniq := make([]uuid.UUID, 0, len(poolIDs))
	seen := make(map[uuid.UUID]struct{}, len(poolIDs))
	for _, id := range poolIDs {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return out, nil
	}

	db := pgdb.DB(ctx)

	type countRow struct {
		PoolID uuid.UUID `gorm:"column:pool_id"`
		Cnt    int       `gorm:"column:cnt"`
	}
	var counts []countRow
	if err := db.Model(&model.InvBillSerial{}).
		Select("pool_id, COUNT(*) AS cnt").
		Where("pool_id IN ?", uniq).
		Group("pool_id").
		Scan(&counts).Error; err != nil {
		return nil, httpx.Internal("统计序列号池数量失败", err)
	}
	for _, c := range counts {
		out[c.PoolID] = invapi.SerialPoolSummary{
			PoolID: c.PoolID,
			Count:  c.Cnt,
		}
	}

	type previewRow struct {
		PoolID   uuid.UUID `gorm:"column:pool_id"`
		SerialNo string    `gorm:"column:serial_no"`
	}
	var previews []previewRow
	if err := db.Raw(`
		SELECT pool_id, serial_no
		FROM (
			SELECT pool_id, serial_no,
			       ROW_NUMBER() OVER (PARTITION BY pool_id ORDER BY seq_no ASC, id ASC) AS rn
			FROM inv_bill_serial
			WHERE pool_id IN ?
		) t
		WHERE rn <= ?
		ORDER BY pool_id, rn ASC
	`, uniq, serialPreviewLimit).Scan(&previews).Error; err != nil {
		return nil, httpx.Internal("查询序列号池预览失败", err)
	}
	for _, p := range previews {
		sum := out[p.PoolID]
		sum.PoolID = p.PoolID
		sum.Preview = append(sum.Preview, p.SerialNo)
		out[p.PoolID] = sum
	}
	return out, nil
}

// ListSerialPool 分页查询序列号池内容。
func (s *Service) ListSerialPool(ctx context.Context, poolID uuid.UUID, keyword string, page, pageSize int) (*SerialPoolListResp, error) {
	if poolID == uuid.Nil {
		return nil, httpx.BadRequest("poolId 不能为空")
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 500 {
		pageSize = 500
	}

	db := pgdb.DB(ctx)
	var poolTotal int64
	if err := db.Model(&model.InvBillSerial{}).Where("pool_id = ?", poolID).Count(&poolTotal).Error; err != nil {
		return nil, httpx.Internal("统计序列号池总数失败", err)
	}

	q := db.Model(&model.InvBillSerial{}).Where("pool_id = ?", poolID)
	kw := strings.TrimSpace(keyword)
	if kw != "" {
		q = q.Where("serial_no ILIKE ?", "%"+kw+"%")
	}

	var total int64
	if kw == "" {
		total = poolTotal
	} else if err := q.Count(&total).Error; err != nil {
		return nil, httpx.Internal("统计筛选序列号数量失败", err)
	}

	var rows []model.InvBillSerial
	if total > 0 {
		if err := q.Select("serial_no").
			Order("seq_no ASC, id ASC").
			Offset((page - 1) * pageSize).
			Limit(pageSize).
			Find(&rows).Error; err != nil {
			return nil, httpx.Internal("分页查询序列号池失败", err)
		}
	}

	list := make([]string, 0, len(rows))
	for _, r := range rows {
		list = append(list, r.SerialNo)
	}

	preview, err := s.getPoolPreview(db, poolID)
	if err != nil {
		return nil, err
	}

	return &SerialPoolListResp{
		PoolID:    poolID,
		List:      list,
		Total:     total,
		PoolTotal: poolTotal,
		Preview:   preview,
		Page:      page,
		PageSize:  pageSize,
	}, nil
}

// AppendSerialPool 批量追加序列号到指定池（自动清洗、去重、分块写入，支持 10w+ 级输入）。
func (s *Service) AppendSerialPool(ctx context.Context, poolID uuid.UUID, rawSerials []string) (*SerialPoolMutateResp, error) {
	if poolID == uuid.Nil {
		return nil, httpx.BadRequest("poolId 不能为空")
	}
	cleaned, inputDups, invalid := normalizeSerialInputs(rawSerials)
	return s.insertSerialsIntoPool(ctx, poolID, cleaned, inputDups, invalid)
}

// ImportSerialPool 从上传文件（.xlsx / .csv / .txt）流式解析并分批导入序列号池。
func (s *Service) ImportSerialPool(ctx context.Context, poolID uuid.UUID, filename string, r io.Reader) (*SerialPoolMutateResp, error) {
	if poolID == uuid.Nil {
		return nil, httpx.BadRequest("poolId 不能为空")
	}
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	var raw []string
	var err error
	switch ext {
	case ".xlsx":
		raw, err = parseSerialsFromXLSX(r)
	case ".csv":
		raw, err = parseSerialsFromCSV(r)
	case ".txt", "":
		raw, err = parseSerialsFromText(r)
	default:
		return nil, httpx.BadRequest("仅支持 .xlsx / .csv / .txt 文件导入")
	}
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, httpx.BadRequest("未在文件中解析到有效序列号")
	}
	cleaned, inputDups, invalid := normalizeSerialInputs(raw)
	return s.insertSerialsIntoPool(ctx, poolID, cleaned, inputDups, invalid)
}

func lockSerialPool(txCtx context.Context, poolID uuid.UUID) error {
	return pgdb.DB(txCtx).Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "inv_serial_pool:"+poolID.String()).Error
}

func (s *Service) insertSerialsIntoPool(ctx context.Context, poolID uuid.UUID, cleaned []string, inputDups, invalid int) (*SerialPoolMutateResp, error) {
	var totalBefore, totalAfter int64
	var preview []string

	err := s.tx.InTx(ctx, func(txCtx context.Context) error {
		if err := lockSerialPool(txCtx, poolID); err != nil {
			return httpx.Internal("锁定序列号池失败", err)
		}
		db := pgdb.DB(txCtx)
		var maxSeq int
		if err := db.Model(&model.InvBillSerial{}).
			Select("COALESCE(MAX(seq_no), 0)").
			Where("pool_id = ?", poolID).
			Scan(&maxSeq).Error; err != nil {
			return httpx.Internal("查询序列号池最大序号失败", err)
		}
		if err := db.Model(&model.InvBillSerial{}).Where("pool_id = ?", poolID).Count(&totalBefore).Error; err != nil {
			return httpx.Internal("统计序列号池失败", err)
		}

		now := time.Now()
		seq := maxSeq
		for start := 0; start < len(cleaned); start += serialChunkSize {
			end := start + serialChunkSize
			if end > len(cleaned) {
				end = len(cleaned)
			}
			batch := make([]model.InvBillSerial, 0, end-start)
			for _, sn := range cleaned[start:end] {
				seq++
				batch = append(batch, model.InvBillSerial{
					ID:        pgdb.NewID(),
					PoolID:    poolID,
					SeqNo:     seq,
					SerialNo:  sn,
					CreatedAt: now,
				})
			}
			if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&batch).Error; err != nil {
				return httpx.Internal("批量写入序列号池失败", err)
			}
		}

		if err := db.Model(&model.InvBillSerial{}).Where("pool_id = ?", poolID).Count(&totalAfter).Error; err != nil {
			return httpx.Internal("统计序列号池失败", err)
		}
		var pErr error
		preview, pErr = s.getPoolPreview(db, poolID)
		return pErr
	})
	if err != nil {
		return nil, err
	}

	added := int(totalAfter - totalBefore)
	dbDups := len(cleaned) - added
	if dbDups < 0 {
		dbDups = 0
	}
	return &SerialPoolMutateResp{
		PoolID:     poolID,
		Added:      added,
		Duplicates: inputDups + dbDups,
		Invalid:    invalid,
		Total:      totalAfter,
		Preview:    preview,
	}, nil
}

// ListInStockSerialOptions 分页查询当前仓库+物料在库序列号精简列表（供出库弹窗选号）。
func (s *Service) ListInStockSerialOptions(ctx context.Context, q InStockSerialQuery) ([]InStockSerialOption, int64, error) {
	page, pageSize := NormalizePage(q.Page, q.PageSize)
	db := pgdb.DB(ctx).Model(&model.InvSerial{}).Where("status = ?", invapi.SerialStatusInStock)
	if s.mdm != nil {
		var err error
		db, err = s.mdm.ApplyWarehouseScope(ctx, db, "warehouse_id")
		if err != nil {
			return nil, 0, err
		}
	}
	if q.WarehouseID != nil {
		db = db.Where("warehouse_id = ?", *q.WarehouseID)
	}
	if q.ItemID != nil {
		db = db.Where("item_id = ?", *q.ItemID)
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		db = db.Where("serial_no ILIKE ?", "%"+kw+"%")
	}
	if q.ExcludePoolID != nil && *q.ExcludePoolID != uuid.Nil {
		db = db.Where("NOT EXISTS (SELECT 1 FROM inv_bill_serial bs WHERE bs.pool_id = ? AND bs.serial_no = inv_serial.serial_no)", *q.ExcludePoolID)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, httpx.Internal("统计在库序列号失败", err)
	}
	var rows []InStockSerialOption
	if total > 0 {
		if err := db.Select("serial_no, batch_id, location_id, created_at").
			Order("created_at ASC, id ASC").
			Offset((page - 1) * pageSize).
			Limit(pageSize).
			Scan(&rows).Error; err != nil {
			return nil, 0, httpx.Internal("查询在库序列号失败", err)
		}
	}
	return rows, total, nil
}

// PickInStockSerials 出库挑号：支持显式勾选或按 FIFO 自动挑选前 N 个未入池的在库序列号。
func (s *Service) PickInStockSerials(ctx context.Context, poolID uuid.UUID, req PickInStockSerialReq) (*SerialPoolMutateResp, error) {
	if poolID == uuid.Nil {
		return nil, httpx.BadRequest("poolId 不能为空")
	}
	if s.mdm != nil && req.WarehouseID != uuid.Nil {
		allowed, err := s.mdm.AllowsWarehouse(ctx, req.WarehouseID)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, httpx.Forbidden("当前用户无权操作指定仓库")
		}
	}
	if len(req.SerialNos) > 0 {
		return s.AppendSerialPool(ctx, poolID, req.SerialNos)
	}
	if req.WarehouseID == uuid.Nil || req.ItemID == uuid.Nil {
		return nil, httpx.BadRequest("自动挑号必须指定仓库与物料")
	}
	if req.Count <= 0 {
		return nil, httpx.BadRequest("挑号数量必须大于 0")
	}

	db := pgdb.DB(ctx).Model(&model.InvSerial{}).
		Select("serial_no").
		Where("warehouse_id = ? AND item_id = ? AND status = ?", req.WarehouseID, req.ItemID, invapi.SerialStatusInStock).
		Where("NOT EXISTS (SELECT 1 FROM inv_bill_serial bs WHERE bs.pool_id = ? AND bs.serial_no = inv_serial.serial_no)", poolID)
	if kw := strings.TrimSpace(req.Keyword); kw != "" {
		db = db.Where("serial_no ILIKE ?", "%"+kw+"%")
	}

	var picked []string
	if err := db.Order("created_at ASC, id ASC").Limit(req.Count).Pluck("serial_no", &picked).Error; err != nil {
		return nil, httpx.Internal("自动挑选在库序列号失败", err)
	}
	return s.insertSerialsIntoPool(ctx, poolID, picked, 0, 0)
}

// ValidateSerialPool 过账前预校验序列号池（分块集合查询，支持 10w+ 规模）。
func (s *Service) ValidateSerialPool(ctx context.Context, poolID uuid.UUID, req ValidateSerialPoolReq) (*ValidateSerialPoolResp, error) {
	if poolID == uuid.Nil {
		return nil, httpx.BadRequest("poolId 不能为空")
	}
	dir := strings.TrimSpace(req.Direction)
	if dir != invapi.DirectionIn && dir != invapi.DirectionOut {
		return nil, httpx.BadRequest("direction 必须为 in 或 out")
	}

	db := pgdb.DB(ctx)
	sns, err := loadPoolSerialNos(db, poolID)
	if err != nil {
		return nil, err
	}

	resp := &ValidateSerialPoolResp{
		Valid:  true,
		Total:  int64(len(sns)),
		Errors: make([]SerialValidationIssue, 0),
	}
	if len(sns) == 0 {
		return resp, nil
	}

	addIssue := func(sn, reason string) {
		resp.Valid = false
		resp.ErrorCount++
		if len(resp.Errors) < serialValidateMaxErr {
			resp.Errors = append(resp.Errors, SerialValidationIssue{SerialNo: sn, Reason: reason})
		}
	}

	for start := 0; start < len(sns); start += serialChunkSize {
		end := start + serialChunkSize
		if end > len(sns) {
			end = len(sns)
		}
		chunk := sns[start:end]

		var existing []model.InvSerial
		if err := db.Where("serial_no IN ?", chunk).Find(&existing).Error; err != nil {
			return nil, httpx.Internal("预校验查询序列号档案失败", err)
		}
		byNo := make(map[string]model.InvSerial, len(existing))
		for _, ser := range existing {
			byNo[ser.SerialNo] = ser
		}

		if dir == invapi.DirectionIn {
			var diffItemIDs []uuid.UUID
			diffItemSerials := make([]model.InvSerial, 0)
			for _, sn := range chunk {
				ser, ok := byNo[sn]
				if !ok {
					continue
				}
				if ser.Status == invapi.SerialStatusInStock {
					addIssue(sn, "已在库，禁止重复入库")
					continue
				}
				if req.ItemID != uuid.Nil && ser.ItemID != req.ItemID {
					diffItemIDs = append(diffItemIDs, ser.ID)
					diffItemSerials = append(diffItemSerials, ser)
				}
			}
			if len(diffItemIDs) > 0 {
				boundMap, bErr := s.batchCheckSerialBound(db, diffItemIDs)
				if bErr != nil {
					return nil, bErr
				}
				for _, ser := range diffItemSerials {
					if boundMap[ser.ID] {
						addIssue(ser.SerialNo, "归属物料不一致")
					}
				}
			}
		} else {
			for _, sn := range chunk {
				ser, ok := byNo[sn]
				if !ok {
					addIssue(sn, "序列号不存在")
					continue
				}
				if ser.Status != invapi.SerialStatusInStock {
					addIssue(sn, "当前不在库，禁止出库")
					continue
				}
				if (req.WarehouseID != uuid.Nil && ser.WarehouseID != req.WarehouseID) ||
					(req.ItemID != uuid.Nil && ser.ItemID != req.ItemID) {
					addIssue(sn, "所在仓库或物料不匹配")
				}
			}
		}
	}
	return resp, nil
}

// RemoveSerialPoolItems 删除池中指定序列号或清空整个池。
func (s *Service) RemoveSerialPoolItems(ctx context.Context, poolID uuid.UUID, serialNos []string, clearAll bool) (*SerialPoolMutateResp, error) {
	if poolID == uuid.Nil {
		return nil, httpx.BadRequest("poolId 不能为空")
	}
	var total int64
	var preview []string
	if err := s.tx.InTx(ctx, func(txCtx context.Context) error {
		if err := lockSerialPool(txCtx, poolID); err != nil {
			return httpx.Internal("锁定序列号池失败", err)
		}
		db := pgdb.DB(txCtx)
		if clearAll {
			if err := db.Where("pool_id = ?", poolID).Delete(&model.InvBillSerial{}).Error; err != nil {
				return httpx.Internal("清空序列号池失败", err)
			}
		} else if len(serialNos) > 0 {
			for start := 0; start < len(serialNos); start += serialChunkSize {
				end := start + serialChunkSize
				if end > len(serialNos) {
					end = len(serialNos)
				}
				if err := db.Where("pool_id = ? AND serial_no IN ?", poolID, serialNos[start:end]).
					Delete(&model.InvBillSerial{}).Error; err != nil {
					return httpx.Internal("删除序列号失败", err)
				}
			}
		}
		if err := db.Model(&model.InvBillSerial{}).Where("pool_id = ?", poolID).Count(&total).Error; err != nil {
			return httpx.Internal("统计序列号池失败", err)
		}
		var err error
		preview, err = s.getPoolPreview(db, poolID)
		return err
	}); err != nil {
		return nil, err
	}
	return &SerialPoolMutateResp{
		PoolID:  poolID,
		Total:   total,
		Preview: preview,
	}, nil
}

// ExportSerialPoolCSV 流式导出序列号池为 CSV（带 UTF-8 BOM，低内存支持 10w+ 行）。
func (s *Service) ExportSerialPoolCSV(ctx context.Context, poolID uuid.UUID, w io.Writer) error {
	if poolID == uuid.Nil {
		return httpx.BadRequest("poolId 不能为空")
	}
	// 写入 UTF-8 BOM，确保 Excel 直接双击打开不乱码
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"序列号"}); err != nil {
		return err
	}

	db := pgdb.DB(ctx)
	lastSeq := 0
	for {
		var rows []model.InvBillSerial
		if err := db.Select("seq_no, serial_no").
			Where("pool_id = ? AND seq_no > ?", poolID, lastSeq).
			Order("seq_no ASC, id ASC").
			Limit(serialChunkSize).
			Find(&rows).Error; err != nil {
			return httpx.Internal("导出序列号失败", err)
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			if err := cw.Write([]string{r.SerialNo}); err != nil {
				return err
			}
			lastSeq = r.SeqNo
		}
		cw.Flush()
		if err := cw.Error(); err != nil {
			return err
		}
		if len(rows) < serialChunkSize {
			break
		}
	}
	cw.Flush()
	return cw.Error()
}

func (s *Service) getPoolPreview(db *gorm.DB, poolID uuid.UUID) ([]string, error) {
	var preview []string
	if err := db.Model(&model.InvBillSerial{}).
		Where("pool_id = ?", poolID).
		Order("seq_no ASC, id ASC").
		Limit(serialPreviewLimit).
		Pluck("serial_no", &preview).Error; err != nil {
		return nil, httpx.Internal("查询序列号预览失败", err)
	}
	return preview, nil
}

func loadPoolSerialNos(db *gorm.DB, poolID uuid.UUID) ([]string, error) {
	var out []string
	lastSeq := 0
	for {
		var rows []model.InvBillSerial
		if err := db.Select("seq_no, serial_no").
			Where("pool_id = ? AND seq_no > ?", poolID, lastSeq).
			Order("seq_no ASC, id ASC").
			Limit(serialChunkSize).
			Find(&rows).Error; err != nil {
			return nil, httpx.Internal("读取单据序列号池失败", err)
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			out = append(out, r.SerialNo)
			lastSeq = r.SeqNo
		}
		if len(rows) < serialChunkSize {
			break
		}
	}
	return out, nil
}

func normalizeSerialInputs(raw []string) (cleaned []string, dups int, invalid int) {
	if len(raw) == 0 {
		return nil, 0, 0
	}
	cleaned = make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, line := range raw {
		// 支持单条字符串里粘贴逗号/分号/制表符/换行分隔的多条序列号
		parts := splitSerialTokens(line)
		for _, p := range parts {
			sn := strings.TrimSpace(p)
			if sn == "" {
				continue
			}
			if len(sn) > serialMaxLen {
				invalid++
				continue
			}
			if _, ok := seen[sn]; ok {
				dups++
				continue
			}
			seen[sn] = struct{}{}
			cleaned = append(cleaned, sn)
		}
	}
	return cleaned, dups, invalid
}

func splitSerialTokens(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == '，' || r == ';' || r == '；' || r == '\t'
	})
}

func isSerialHeaderCell(v string) bool {
	low := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(v, "\uFEFF")))
	switch low {
	case "序列号", "sn", "serial", "serial_no", "serialno", "条码", "imei", "mac":
		return true
	default:
		return false
	}
}

func parseSerialsFromXLSX(r io.Reader) ([]string, error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, httpx.BadRequest("无法解析 Excel 文件，请确认格式为 .xlsx")
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, httpx.BadRequest("Excel 文件不包含工作表")
	}
	rows, err := f.Rows(sheets[0])
	if err != nil {
		return nil, httpx.BadRequest("读取 Excel 工作表失败")
	}
	defer rows.Close()

	var out []string
	rowIdx := 0
	for rows.Next() {
		cols, rErr := rows.Columns()
		if rErr != nil {
			return nil, httpx.BadRequest("读取 Excel 行失败")
		}
		rowIdx++
		if len(cols) == 0 {
			continue
		}
		cell := strings.TrimSpace(cols[0])
		if cell == "" {
			continue
		}
		if rowIdx == 1 && isSerialHeaderCell(cell) {
			continue
		}
		out = append(out, cell)
	}
	return out, nil
}

func parseSerialsFromCSV(r io.Reader) ([]string, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	var out []string
	rowIdx := 0
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, httpx.BadRequest("解析 CSV 文件失败")
		}
		rowIdx++
		if len(rec) == 0 {
			continue
		}
		cell := strings.TrimSpace(strings.TrimPrefix(rec[0], "\uFEFF"))
		if cell == "" {
			continue
		}
		if rowIdx == 1 && isSerialHeaderCell(cell) {
			continue
		}
		out = append(out, cell)
	}
	return out, nil
}

func parseSerialsFromText(r io.Reader) ([]string, error) {
	scanner := bufio.NewScanner(r)
	// 允许单行最长 1MB（防止逗号拼接的一整行超 64KB 截断）
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	var out []string
	lineIdx := 0
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\uFEFF"))
		if line == "" {
			continue
		}
		lineIdx++
		if lineIdx == 1 && isSerialHeaderCell(line) {
			continue
		}
		out = append(out, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, httpx.BadRequest("读取文本文件失败")
	}
	return out, nil
}

func uuidPtrVal(p *uuid.UUID) uuid.UUID {
	if p == nil {
		return uuid.Nil
	}
	return *p
}

func resolveLineSerialInput(poolID *uuid.UUID, serialNos []string) (model.StringList, *uuid.UUID, int) {
	if poolID != nil && *poolID != uuid.Nil {
		pid := *poolID
		return nil, &pid, 0
	}
	if len(serialNos) > 0 {
		return model.StringList(serialNos), nil, len(serialNos)
	}
	return nil, nil, 0
}

func previewOfSlice(sns []string) []string {
	if len(sns) == 0 {
		return nil
	}
	if len(sns) <= serialPreviewLimit {
		return sns
	}
	return sns[:serialPreviewLimit]
}
