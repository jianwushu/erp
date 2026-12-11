package coderule

import (
	"context"
	"fmt"
	"time"

	"github.com/erp-base/appkit/cache"
	"github.com/erp-base/appkit/pgdb"
	"github.com/erp-base/appkit/tenant"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ruleRow struct {
	ID            string `gorm:"column:id"`
	Prefix        string `gorm:"column:prefix"`
	DateFormat    string `gorm:"column:date_format"`
	SeqLength     int    `gorm:"column:seq_length"`
	Separator     string `gorm:"column:separator"`
	CurrentBucket string `gorm:"column:current_bucket"`
	CurrentSeq    int64  `gorm:"column:current_seq"`
}

func (ruleRow) TableName() string { return "sys_code_rule" }

// Generator 租户级单据编号生成器：优先使用 Redis 原子递增，未启用 Redis 时自动走 PG 行锁兜底。
type Generator struct {
	tx    *pgdb.TxManager
	cache *cache.Client
}

func NewGenerator(tx *pgdb.TxManager, c *cache.Client) *Generator {
	return &Generator{tx: tx, cache: c}
}

func (g *Generator) Next(ctx context.Context, ruleCode string) (string, error) {
	tid, err := tenant.MustTenantID(ctx)
	if err != nil {
		return "", err
	}
	db, err := g.tx.WriteDB(ctx)
	if err != nil {
		return "", err
	}

	var rule ruleRow
	err = db.Table("sys_code_rule").
		Where("tenant_id = ? AND rule_code = ? AND deleted_at IS NULL", tid, ruleCode).
		First(&rule).Error
	if err != nil {
		// 未配置规则时兜底默认格式
		rule = ruleRow{Prefix: ruleCode, DateFormat: "YYYYMMDD", SeqLength: 4, Separator: "-"}
	}

	bucket := formatBucket(rule.DateFormat, time.Now())
	var seq int64

	if g.cache != nil && g.cache.Enabled() {
		redisKey := fmt.Sprintf("%s:%s", ruleCode, bucket)
		ttl := 48 * time.Hour
		if rule.DateFormat == "YYYYMM" {
			ttl = 35 * 24 * time.Hour
		} else if rule.DateFormat == "NONE" {
			ttl = 0
		}
		if v, rerr := g.cache.IncrWithTTL(ctx, "coderule", redisKey, ttl); rerr == nil {
			seq = v
		}
	}

	if seq == 0 {
		// PG 行锁兜底递增
		err = db.Transaction(func(tx *gorm.DB) error {
			var locked ruleRow
			qErr := tx.Table("sys_code_rule").
				Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("tenant_id = ? AND rule_code = ? AND deleted_at IS NULL", tid, ruleCode).
				First(&locked).Error
			if qErr != nil {
				seq = time.Now().UnixNano() % 10000
				return nil
			}
			if locked.CurrentBucket == bucket {
				seq = locked.CurrentSeq + 1
			} else {
				seq = 1
			}
			return tx.Table("sys_code_rule").
				Where("id = ?", locked.ID).
				Updates(map[string]any{"current_bucket": bucket, "current_seq": seq}).Error
		})
		if err != nil {
			return "", err
		}
	}

	seqFmt := fmt.Sprintf("%%0%dd", max(rule.SeqLength, 1))
	seqStr := fmt.Sprintf(seqFmt, seq)
	if bucket == "" {
		return fmt.Sprintf("%s%s%s", rule.Prefix, rule.Separator, seqStr), nil
	}
	return fmt.Sprintf("%s%s%s%s%s", rule.Prefix, rule.Separator, bucket, rule.Separator, seqStr), nil
}

func formatBucket(dateFmt string, now time.Time) string {
	switch dateFmt {
	case "YYYYMMDD":
		return now.Format("20060102")
	case "YYYYMM":
		return now.Format("200601")
	case "NONE", "":
		return ""
	default:
		return now.Format("20060102")
	}
}
