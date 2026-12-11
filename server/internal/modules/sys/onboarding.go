package sys

import (
	"context"
	"fmt"

	"github.com/erp-base/appkit/httpx"
	"github.com/erp-base/appkit/pgdb"
	"github.com/erp-base/appkit/tenant"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// InitTenantSeed 为新建租户一键初始化默认根部门、租户超管（admin/admin123）、标准角色、常用单位、默认仓库与单据编码规则。
func (s *Service) InitTenantSeed(ctx context.Context, tenantID uuid.UUID, adminPassword string) error {
	if adminPassword == "" {
		adminPassword = "admin123"
	}
	tInfo, err := s.ResolveByID(ctx, tenantID)
	if err != nil {
		return httpx.BadRequest("目标租户不存在")
	}
	hashBytes, err := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	tCtx := tenant.WithTenant(ctx, tInfo)
	return s.tx.InTx(tCtx, func(txCtx context.Context) error {
		db, err := s.tx.WriteDB(txCtx)
		if err != nil {
			return err
		}

		// 1. 根部门
		deptID := pgdb.NewUUIDv7()
		if err := db.Exec(`
			INSERT INTO sys_dept (id, tenant_id, dept_code, dept_name, tree_path, sort, status, created_by, updated_by)
			VALUES (?, ?, 'ROOT', '总部', ?, 1, 1, 'platform', 'platform')
			ON CONFLICT DO NOTHING
		`, deptID, tenantID, fmt.Sprintf("/%s/", deptID.String())).Error; err != nil {
			return err
		}

		// 2. 租户超管账号
		userID := pgdb.NewUUIDv7()
		if err := db.Exec(`
			INSERT INTO sys_user (id, tenant_id, dept_id, username, password_hash, nickname, is_tenant_admin, status, created_by, updated_by)
			VALUES (?, ?, ?, 'admin', ?, '租户管理员', TRUE, 1, 'platform', 'platform')
			ON CONFLICT DO NOTHING
		`, userID, tenantID, deptID, string(hashBytes)).Error; err != nil {
			return err
		}

		// 3. 标准角色
		if err := seedRoles(db, tenantID); err != nil {
			return err
		}

		// 4. 默认单位
		units := []struct{ code, name string; prec int }{
			{"PCS", "个", 0}, {"BOX", "箱", 0}, {"SET", "套", 0}, {"KG", "千克", 4}, {"M", "米", 2},
		}
		for _, u := range units {
			if err := db.Exec(`
				INSERT INTO scm_unit (tenant_id, unit_code, unit_name, precision, status, created_by, updated_by)
				VALUES (?, ?, ?, ?, 1, 'platform', 'platform') ON CONFLICT DO NOTHING
			`, tenantID, u.code, u.name, u.prec).Error; err != nil {
				return err
			}
		}

		// 5. 默认仓库
		if err := db.Exec(`
			INSERT INTO scm_warehouse (tenant_id, wh_code, wh_name, wh_type, allow_negative, enable_location, is_default, status, created_by, updated_by)
			VALUES
				(?, 'WH-MAIN',   '默认主仓库', 'normal', FALSE, FALSE, TRUE,  1, 'platform', 'platform'),
				(?, 'WH-DEFECT', '残次品仓库', 'defect', FALSE, FALSE, FALSE, 1, 'platform', 'platform')
			ON CONFLICT DO NOTHING
		`, tenantID, tenantID).Error; err != nil {
			return err
		}

		// 6. 单据编号规则
		rules := []struct{ code, name string }{
			{"PR", "采购申请单"}, {"PO", "采购订单"}, {"GRN", "采购收货单"}, {"PRET", "采购退货单"},
			{"SO", "销售订单"}, {"DN", "销售出库单"}, {"SHIP", "发货物流记录"}, {"SRET", "客户退货单"},
			{"IO", "其他出入库单"}, {"TR", "库存调拨单"}, {"ST", "库存盘点单"},
			{"MO", "生产工单"}, {"MI", "生产领料单"}, {"MR", "生产退料单"}, {"MFGR", "完工入库单"},
		}
		for _, r := range rules {
			if err := db.Exec(`
				INSERT INTO sys_code_rule (tenant_id, rule_code, rule_name, prefix, date_format, seq_length, separator, created_by, updated_by)
				VALUES (?, ?, ?, ?, 'YYYYMMDD', 4, '-', 'platform', 'platform') ON CONFLICT DO NOTHING
			`, tenantID, r.code, r.name, r.code).Error; err != nil {
				return err
			}
		}

		// 7. 标准 ERP 菜单与按钮/字段权限树
		_, err = s.InitDefaultMenus(txCtx)
		return err
	})
}

func seedRoles(db *gorm.DB, tid uuid.UUID) error {
	return db.Exec(`
		INSERT INTO sys_role (tenant_id, role_code, role_name, data_scope, ext_scopes, sort, status, created_by, updated_by) VALUES
			(?, 'tenant_admin', '租户管理员', 1, '{"warehouseScope":"all"}'::jsonb, 1, 1, 'platform', 'platform'),
			(?, 'buyer',        '采购专员',   2, '{"warehouseScope":"all"}'::jsonb, 2, 1, 'platform', 'platform'),
			(?, 'salesperson',  '销售专员',   2, '{"warehouseScope":"all"}'::jsonb, 3, 1, 'platform', 'platform'),
			(?, 'warehouse',    '仓库管理员', 1, '{"warehouseScope":"custom"}'::jsonb, 4, 1, 'platform', 'platform'),
			(?, 'scm_manager',  '供应链经理', 3, '{"warehouseScope":"all"}'::jsonb, 5, 1, 'platform', 'platform')
		ON CONFLICT DO NOTHING
	`, tid, tid, tid, tid, tid).Error
}
