package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	invapi "base-admin/modules/scm/inv/api"
	"base-admin/modules/scm/inv/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"
)

type batchItemKey struct {
	itemID  uuid.UUID
	batchNo string
}

// checkDuplicateBatchLinesInDoc 仅做单据内同物料重复批次号校验（纯内存，便于单测）。
func checkDuplicateBatchLinesInDoc(lines []invapi.BatchCheckLine) ([]invapi.BatchCheckLine, error) {
	seen := make(map[batchItemKey]int, len(lines))
	valid := make([]invapi.BatchCheckLine, 0, len(lines))
	for i, ln := range lines {
		bno := strings.TrimSpace(ln.BatchNo)
		if bno == "" || ln.ItemID == uuid.Nil {
			continue
		}
		lineNo := ln.LineNo
		if lineNo <= 0 {
			lineNo = i + 1
		}
		key := batchItemKey{itemID: ln.ItemID, batchNo: bno}
		if prevLine, dup := seen[key]; dup {
			return nil, httpx.BadRequest(fmt.Sprintf("第 %d 行与第 %d 行物料批次号「%s」重复，请修改", lineNo, prevLine, bno))
		}
		seen[key] = lineNo
		valid = append(valid, invapi.BatchCheckLine{
			LineNo:  lineNo,
			ItemID:  ln.ItemID,
			BatchNo: bno,
		})
	}
	return valid, nil
}

// CheckDuplicateInboundBatches 校验入库单明细中的批次号唯一性：
// 1. 同单据内同一物料的批次号不能重复；
// 2. 不能与系统中已存在的同物料批次档案重复（若某批次仅由 excludeBillType/excludeBillID 产生且已全部冲销，则允许该单据反审核后重新沿用）。
func (s *Service) CheckDuplicateInboundBatches(ctx context.Context, excludeBillType string, excludeBillID uuid.UUID, lines []invapi.BatchCheckLine) error {
	valid, err := checkDuplicateBatchLinesInDoc(lines)
	if err != nil || len(valid) == 0 {
		return err
	}

	db := pgdb.DB(ctx)
	itemIDSet := make(map[uuid.UUID]struct{}, len(valid))
	itemIDs := make([]uuid.UUID, 0, len(valid))
	batchNoSet := make(map[string]struct{}, len(valid))
	batchNos := make([]string, 0, len(valid))
	for _, ln := range valid {
		if _, ok := itemIDSet[ln.ItemID]; !ok {
			itemIDSet[ln.ItemID] = struct{}{}
			itemIDs = append(itemIDs, ln.ItemID)
		}
		if _, ok := batchNoSet[ln.BatchNo]; !ok {
			batchNoSet[ln.BatchNo] = struct{}{}
			batchNos = append(batchNos, ln.BatchNo)
		}
	}

	var existing []model.InvBatch
	if err := db.Select("id", "item_id", "batch_no").
		Where("item_id IN ? AND batch_no IN ?", itemIDs, batchNos).
		Find(&existing).Error; err != nil {
		return httpx.Internal("校验入库批次号唯一性失败", err)
	}
	if len(existing) == 0 {
		return nil
	}

	existingByKey := make(map[batchItemKey]uuid.UUID, len(existing))
	for _, b := range existing {
		existingByKey[batchItemKey{itemID: b.ItemID, batchNo: b.BatchNo}] = b.ID
	}

	var matched []struct {
		line    invapi.BatchCheckLine
		batchID uuid.UUID
	}
	for _, ln := range valid {
		if bid, ok := existingByKey[batchItemKey{itemID: ln.ItemID, batchNo: ln.BatchNo}]; ok {
			matched = append(matched, struct {
				line    invapi.BatchCheckLine
				batchID uuid.UUID
			}{line: ln, batchID: bid})
		}
	}
	if len(matched) == 0 {
		return nil
	}

	// 新建单据（excludeBillID 为空）：只要 inv_batch 中已存在即视为重复。
	if excludeBillID == uuid.Nil || strings.TrimSpace(excludeBillType) == "" {
		m := matched[0]
		return httpx.Conflict(fmt.Sprintf("第 %d 行物料批次号「%s」已存在，入库批次号不可重复", m.line.LineNo, m.line.BatchNo))
	}

	// 编辑/再审核单据：若批次仅由当前单据产生且已全部冲销（无其他单据流水、无未冲销流水），允许反审核后继续沿用。
	for _, m := range matched {
		var otherCnt int64
		if err := db.Model(&model.InvLedger{}).
			Where("batch_id = ? AND NOT (bill_type = ? AND bill_id = ?)", m.batchID, excludeBillType, excludeBillID).
			Count(&otherCnt).Error; err != nil {
			return httpx.Internal("校验批次历史流水失败", err)
		}
		if otherCnt > 0 {
			return httpx.Conflict(fmt.Sprintf("第 %d 行物料批次号「%s」已存在，入库批次号不可重复", m.line.LineNo, m.line.BatchNo))
		}

		// 检查本单据是否存在未冲销的正向流水；若无任何流水（可能是期初/手工建档的孤立批次），同样拦截。
		var selfTotalCnt int64
		if err := db.Model(&model.InvLedger{}).
			Where("batch_id = ? AND bill_type = ? AND bill_id = ? AND reversal_of IS NULL", m.batchID, excludeBillType, excludeBillID).
			Count(&selfTotalCnt).Error; err != nil {
			return httpx.Internal("校验本单批次流水失败", err)
		}
		if selfTotalCnt == 0 {
			return httpx.Conflict(fmt.Sprintf("第 %d 行物料批次号「%s」已存在，入库批次号不可重复", m.line.LineNo, m.line.BatchNo))
		}

		var activeCnt int64
		if err := db.Raw(`
			SELECT COUNT(*)
			FROM inv_ledger l
			WHERE l.batch_id = ?
			  AND l.bill_type = ?
			  AND l.bill_id = ?
			  AND l.reversal_of IS NULL
			  AND NOT EXISTS (SELECT 1 FROM inv_ledger r WHERE r.reversal_of = l.id)
		`, m.batchID, excludeBillType, excludeBillID).Scan(&activeCnt).Error; err != nil {
			return httpx.Internal("校验本单活跃批次流水失败", err)
		}
		if activeCnt > 0 {
			return httpx.Conflict(fmt.Sprintf("第 %d 行物料批次号「%s」已存在，入库批次号不可重复", m.line.LineNo, m.line.BatchNo))
		}
	}

	return nil
}
