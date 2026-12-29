-- ============================================================================
-- ERP 演示租户种子数据 03：演示制造基础资料（分类/仓库库位/10物料/3供应商/2客户/3 BOM + 替代料）
-- 租户 ID: 00000000-0000-7000-8000-000000000099
-- 说明：通用计量单位/税率/币种/结算条件已收口到 modules/erp/mdm/sql/seed.sql，
--       由 erp_seed_tenant_common 自动补齐；本文件仅预置演示租户专属物料/伙伴/仓库/BOM，
--       不预置业务单据与库存流水，便于从零验证采购/销售/库存/生产全流程与替代料切换。
-- ============================================================================

-- 确保演示租户共有基础预设（单位/税率/币种/结算条件）已就绪（幂等）
SELECT erp_seed_tenant_common('00000000-0000-7000-8000-000000000099');

-- 1. 物料分类（4 个，演示制造分类）
INSERT INTO mdm_category (id, tenant_id, cat_code, cat_name, parent_id, ancestors, sort, status)
VALUES
  ('00000099-0000-7000-8000-000300010001', '00000000-0000-7000-8000-000000000099', 'CAT-FG',       '产成品',     NULL, '{}'::uuid[], 1, 'active'),
  ('00000099-0000-7000-8000-000300010002', '00000000-0000-7000-8000-000000000099', 'CAT-SEMI',     '半成品',     NULL, '{}'::uuid[], 2, 'active'),
  ('00000099-0000-7000-8000-000300010003', '00000000-0000-7000-8000-000000000099', 'CAT-RAW-ELEC', '电子元器件', NULL, '{}'::uuid[], 3, 'active'),
  ('00000099-0000-7000-8000-000300010004', '00000000-0000-7000-8000-000000000099', 'CAT-RAW-MECH', '结构件包材', NULL, '{}'::uuid[], 4, 'active')
ON CONFLICT (id) DO NOTHING;

-- 2. 3 个仓库（原料仓 / 成品仓 / 不良品仓）
INSERT INTO mdm_warehouse (id, tenant_id, wh_code, wh_name, wh_type, manager_id, address, allow_negative, enable_location, status, remark)
VALUES
  ('00000099-0000-7000-8000-000300060001', '00000000-0000-7000-8000-000000000099', 'WH-RAW', '原料仓',   'normal', '00000099-0000-7000-8000-000100020001', '苏州工业园区星辰智造园 A栋1层', false, true,  'active', '原材料与半成品主仓'),
  ('00000099-0000-7000-8000-000300060002', '00000000-0000-7000-8000-000000000099', 'WH-FG',  '成品仓',   'normal', '00000099-0000-7000-8000-000100020006', '苏州工业园区星辰智造园 B栋1层', false, true,  'active', '产成品发货主仓（孙强专属授权仓）'),
  ('00000099-0000-7000-8000-000300060003', '00000000-0000-7000-8000-000000000099', 'WH-DEF', '不良品仓', 'defect', '00000099-0000-7000-8000-000100020001', '苏州工业园区星辰智造园 C栋隔离区', false, false, 'active', '退货不良品与报废隔离仓')
ON CONFLICT (id) DO NOTHING;

-- 3. 库位（3 个）
INSERT INTO mdm_location (id, tenant_id, warehouse_id, loc_code, loc_name, zone, status)
VALUES
  ('00000099-0000-7000-8000-000300070001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300060001', 'RAW-A01', '电子料防潮区 A01', 'A区', 'active'),
  ('00000099-0000-7000-8000-000300070002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300060001', 'RAW-B01', '结构件货架 B01',   'B区', 'active'),
  ('00000099-0000-7000-8000-000300070003', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300060002', 'FG-A01',  '成品整机区 A01',   'A区', 'active')
ON CONFLICT (id) DO NOTHING;

-- 4. 演示图片文件对象（对应 server/scripts/demo_seed/assets/*.png 复制到 ./data/files/00000000-0000-7000-8000-000000000099/demo/）
INSERT INTO file_object (id, tenant_id, biz_type, biz_id, tag, orig_name, storage_key, mime_type, size_bytes, width, height, thumb_key, is_temp, created_by)
VALUES
  ('00000099-0000-7000-8000-000300090001', '00000000-0000-7000-8000-000000000099', 'mdm_item', '00000099-0000-7000-8000-000300080001', 'cover',    'fg_x1_controller.png', '00000000-0000-7000-8000-000000000099/demo/fg_x1_controller.png', 'image/png', 4096, 480, 320, '00000000-0000-7000-8000-000000000099/demo/fg_x1_controller.png', false, '00000099-0000-7000-8000-000100020001'),
  ('00000099-0000-7000-8000-000300090003', '00000000-0000-7000-8000-000000000099', 'mdm_bom',  '00000099-0000-7000-8000-000300120001', 'assembly', 'bom_x1_v1_std.png',    '00000000-0000-7000-8000-000000000099/demo/bom_x1_v1_std.png',    'image/png', 4096, 480, 320, '00000000-0000-7000-8000-000000000099/demo/bom_x1_v1_std.png',    false, '00000099-0000-7000-8000-000100020001'),
  ('00000099-0000-7000-8000-000300090004', '00000000-0000-7000-8000-000000000099', 'mdm_bom',  '00000099-0000-7000-8000-000300120002', 'assembly', 'bom_x1_v2_pro.png',    '00000000-0000-7000-8000-000000000099/demo/bom_x1_v2_pro.png',    'image/png', 4096, 480, 320, '00000000-0000-7000-8000-000000000099/demo/bom_x1_v2_pro.png',    false, '00000099-0000-7000-8000-000100020001')
ON CONFLICT (id) DO NOTHING;

-- 5. 10 种精简物料（1 产成品 + 1 半成品 + 8 原材料，含 4 种替代料，覆盖序列号/批次/效期/普通/多单位场景）
INSERT INTO mdm_item (id, tenant_id, item_code, item_name, spec, model, category_id, item_type, supply_type, base_unit_id, track_mode, enable_expiry, shelf_life_days, safety_stock, min_stock, max_stock, lead_time_days, ref_pur_price, ref_sal_price, std_cost, std_labor_cost, std_overhead_cost, default_tax_rate_id, default_wh_id, cover_file_id, status)
VALUES
  -- 1 产成品（序列号跟踪）
  (
    '00000099-0000-7000-8000-000300080001', '00000000-0000-7000-8000-000000000099', 'FG-X1', '智能控制器 X1', '24V DC / 16路DI/DO / Modbus', 'XC-X1',
    '00000099-0000-7000-8000-000300010001', 'finished', 'make',
    (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'SET' AND deleted_at IS NULL LIMIT 1),
    'serial', false, 0, 10, 5, 200, 5, 0, 1200, 680, 80, 45,
    (SELECT id FROM mdm_tax_rate WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND tax_code = 'VAT13' AND deleted_at IS NULL LIMIT 1),
    '00000099-0000-7000-8000-000300060002', '00000099-0000-7000-8000-000300090001', 'active'
  ),
  -- 1 半成品（批次跟踪，支持多级 BOM 展开）
  (
    '00000099-0000-7000-8000-000300080003', '00000000-0000-7000-8000-000000000099', 'SEMI-PCBA-X1', 'X1 主控板 PCBA', 'SMT 贴片成品 6层沉金', 'PCBA-X1',
    '00000099-0000-7000-8000-000300010002', 'semi', 'make',
    (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1),
    'batch', false, 0, 15, 10, 300, 3, 0, 0, 260, 35, 20,
    (SELECT id FROM mdm_tax_rate WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND tax_code = 'VAT13' AND deleted_at IS NULL LIMIT 1),
    '00000099-0000-7000-8000-000300060001', NULL, 'active'
  ),
  -- 8 原材料（4 主料 + 4 替代料）
  (
    '00000099-0000-7000-8000-000300080006', '00000000-0000-7000-8000-000000000099', 'RAW-MCU-01', 'ARM 主控芯片 STM32H7', 'STM32H743IIT6 480MHz', 'H743',
    '00000099-0000-7000-8000-000300010003', 'raw', 'buy',
    (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1),
    'batch', true, 365, 50, 30, 500, 10, 85, 0, 85, 0, 0,
    (SELECT id FROM mdm_tax_rate WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND tax_code = 'VAT13' AND deleted_at IS NULL LIMIT 1),
    '00000099-0000-7000-8000-000300060001', NULL, 'active'
  ),
  (
    '00000099-0000-7000-8000-000300080017', '00000000-0000-7000-8000-000000000099', 'RAW-MCU-02', '替代主控芯片 GD32H7', 'GD32H759IMK6 兼容替代', 'GD32H7',
    '00000099-0000-7000-8000-000300010003', 'raw', 'buy',
    (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1),
    'batch', false, 0, 30, 20, 500, 6, 78, 0, 78, 0, 0,
    (SELECT id FROM mdm_tax_rate WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND tax_code = 'VAT13' AND deleted_at IS NULL LIMIT 1),
    '00000099-0000-7000-8000-000300060001', NULL, 'active'
  ),
  (
    '00000099-0000-7000-8000-000300080008', '00000000-0000-7000-8000-000000000099', 'RAW-PCB-01', 'X1 6层沉金 PCB 空板', 'FR4 TG170 2oz沉金', 'PCB-X1-6L',
    '00000099-0000-7000-8000-000300010003', 'raw', 'buy',
    (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1),
    'none', false, 0, 40, 20, 400, 7, 42, 0, 42, 0, 0,
    (SELECT id FROM mdm_tax_rate WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND tax_code = 'VAT13' AND deleted_at IS NULL LIMIT 1),
    '00000099-0000-7000-8000-000300060001', NULL, 'active'
  ),
  (
    '00000099-0000-7000-8000-000300080009', '00000000-0000-7000-8000-000000000099', 'RAW-CAP-01', '高温固态电容包', '105℃ 长寿命贴片组合', 'CAP-KIT',
    '00000099-0000-7000-8000-000300010003', 'raw', 'buy',
    (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1),
    'none', false, 0, 100, 50, 1000, 5, 12, 0, 12, 0, 0,
    (SELECT id FROM mdm_tax_rate WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND tax_code = 'VAT13' AND deleted_at IS NULL LIMIT 1),
    '00000099-0000-7000-8000-000300060001', NULL, 'active'
  ),
  (
    '00000099-0000-7000-8000-000300080018', '00000000-0000-7000-8000-000000000099', 'RAW-CAP-02', '替代电解电容包', '105℃ 常规贴片组合(2:1替代)', 'CAP-ALT',
    '00000099-0000-7000-8000-000300010003', 'raw', 'buy',
    (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1),
    'none', false, 0, 80, 40, 1000, 4, 5, 0, 5, 0, 0,
    (SELECT id FROM mdm_tax_rate WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND tax_code = 'VAT13' AND deleted_at IS NULL LIMIT 1),
    '00000099-0000-7000-8000-000300060001', NULL, 'active'
  ),
  (
    '00000099-0000-7000-8000-000300080011', '00000000-0000-7000-8000-000000000099', 'RAW-ALU-01', 'CNC 铝合金外壳组件', '6061-T6 阳极氧化导轨壳', 'ALU-X1',
    '00000099-0000-7000-8000-000300010004', 'raw', 'buy',
    (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1),
    'none', false, 0, 30, 20, 400, 6, 65, 0, 65, 0, 0,
    (SELECT id FROM mdm_tax_rate WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND tax_code = 'VAT13' AND deleted_at IS NULL LIMIT 1),
    '00000099-0000-7000-8000-000300060001', NULL, 'active'
  ),
  (
    '00000099-0000-7000-8000-000300080019', '00000000-0000-7000-8000-000000000099', 'RAW-ALU-02', '阻燃 ABS 外壳组件', 'UL94-V0 导轨安装替代壳', 'ABS-X1',
    '00000099-0000-7000-8000-000300010004', 'raw', 'buy',
    (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1),
    'none', false, 0, 30, 20, 400, 4, 38, 0, 38, 0, 0,
    (SELECT id FROM mdm_tax_rate WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND tax_code = 'VAT13' AND deleted_at IS NULL LIMIT 1),
    '00000099-0000-7000-8000-000300060001', NULL, 'active'
  ),
  -- 替代料（优先级2候选，与 RAW-CAP-02 同为电容包替代，演示同一缺料行多候选按优先级排序）
  (
    '00000099-0000-7000-8000-000300080020', '00000000-0000-7000-8000-000000000099', 'RAW-CAP-03', '经济型电解电容包', '105℃ 经济型贴片组合(3:1替代)', 'CAP-ECO',
    '00000099-0000-7000-8000-000300010003', 'raw', 'buy',
    (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1),
    'none', false, 0, 80, 40, 1000, 4, 4, 0, 4, 0, 0,
    (SELECT id FROM mdm_tax_rate WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND tax_code = 'VAT13' AND deleted_at IS NULL LIMIT 1),
    '00000099-0000-7000-8000-000300060001', NULL, 'active'
  )
ON CONFLICT (id) DO NOTHING;

-- 多单位换算（RAW-CAP-01: 1 BOX = 10 PCS）
INSERT INTO mdm_item_uom (id, tenant_id, item_id, unit_id, conversion_rate, is_pur_default, is_sal_default)
VALUES (
  '00000099-0000-7000-8000-000300081001',
  '00000000-0000-7000-8000-000000000099',
  '00000099-0000-7000-8000-000300080009',
  (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'BOX' AND deleted_at IS NULL LIMIT 1),
  10.000000,
  true,
  false
)
ON CONFLICT (id) DO NOTHING;

-- 物料主图关联
INSERT INTO mdm_item_image (id, tenant_id, item_id, file_id, is_cover, sort)
VALUES
  ('00000099-0000-7000-8000-000300091001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300080001', '00000099-0000-7000-8000-000300090001', true, 1)
ON CONFLICT (id) DO NOTHING;

-- 6. 3 家供应商（覆盖 A/B/C 等级）
INSERT INTO mdm_supplier (id, tenant_id, supplier_code, supplier_name, short_name, category, grade, credit_score, status, tax_no, bank_name, bank_account, default_tax_rate_id, currency_code, payment_term_id, owner_id, dept_id)
VALUES
  (
    '00000099-0000-7000-8000-000300100001', '00000000-0000-7000-8000-000000000099', 'SUP-001', '华芯微电子科技有限公司', '华芯微电子', '芯片半导体', 'A', 93.50, 'active', '91320594MA1X00011A', '招商银行苏州分行', '51290010010001',
    (SELECT id FROM mdm_tax_rate WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND tax_code = 'VAT13' AND deleted_at IS NULL LIMIT 1),
    'CNY',
    (SELECT id FROM mdm_payment_term WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND term_code = 'NET30' AND deleted_at IS NULL LIMIT 1),
    '00000099-0000-7000-8000-000100020002', '00000099-0000-7000-8000-000100000002'
  ),
  (
    '00000099-0000-7000-8000-000300100002', '00000000-0000-7000-8000-000000000099', 'SUP-002', '捷迅精密制造有限公司', '捷迅精密', '结构件加工', 'B', 82.00, 'active', '91320594MA1X00022B', '工商银行苏州分行', '51290010010002',
    (SELECT id FROM mdm_tax_rate WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND tax_code = 'VAT13' AND deleted_at IS NULL LIMIT 1),
    'CNY',
    (SELECT id FROM mdm_payment_term WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND term_code = 'NET30' AND deleted_at IS NULL LIMIT 1),
    '00000099-0000-7000-8000-000100020002', '00000099-0000-7000-8000-000100000002'
  ),
  (
    '00000099-0000-7000-8000-000300100003', '00000000-0000-7000-8000-000000000099', 'SUP-003', '宏达电路板制造有限公司', '宏达电路', 'PCB 制造', 'C', 75.00, 'active', '91320594MA1X00033C', '建设银行苏州分行', '51290010010003',
    (SELECT id FROM mdm_tax_rate WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND tax_code = 'VAT13' AND deleted_at IS NULL LIMIT 1),
    'CNY',
    (SELECT id FROM mdm_payment_term WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND term_code = 'PRE30' AND deleted_at IS NULL LIMIT 1),
    '00000099-0000-7000-8000-000100020002', '00000099-0000-7000-8000-000100000002'
  )
ON CONFLICT (id) DO NOTHING;

-- 7. 2 家客户（大客户 + 信用额度较紧的客户）
INSERT INTO mdm_customer (id, tenant_id, customer_code, customer_name, short_name, category, grade, credit_score, status, credit_limit, credit_days, price_level, tax_no, bank_name, bank_account, default_tax_rate_id, currency_code, payment_term_id, salesman_id, dept_id)
VALUES
  (
    '00000099-0000-7000-8000-000300110001', '00000000-0000-7000-8000-000000000099', 'CUS-001', '智联自动化集团有限公司', '智联自动化', '战略大客户', 'A', 94.00, 'active', 500000.00, 30, 'VIP', '91310000MA2C00011A', '浦发银行上海分行', '62250010010001',
    (SELECT id FROM mdm_tax_rate WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND tax_code = 'VAT13' AND deleted_at IS NULL LIMIT 1),
    'CNY',
    (SELECT id FROM mdm_payment_term WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND term_code = 'NET30' AND deleted_at IS NULL LIMIT 1),
    '00000099-0000-7000-8000-000100020004', '00000099-0000-7000-8000-000100000003'
  ),
  (
    '00000099-0000-7000-8000-000300110002', '00000000-0000-7000-8000-000000000099', 'CUS-002', '蓝海能源科技有限公司', '蓝海能源', '新能源', 'B', 78.00, 'active', 80000.00, 15, 'STD', '91330100MA2C00033C', '中信银行杭州分行', '62250010010003',
    (SELECT id FROM mdm_tax_rate WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND tax_code = 'VAT13' AND deleted_at IS NULL LIMIT 1),
    'CNY',
    (SELECT id FROM mdm_payment_term WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND term_code = 'PRE30' AND deleted_at IS NULL LIMIT 1),
    '00000099-0000-7000-8000-000100020004', '00000099-0000-7000-8000-000100000003'
  )
ON CONFLICT (id) DO NOTHING;

-- 伙伴联系人与收发货地址（受 erp:field:partner_contact 脱敏保护）
INSERT INTO mdm_partner_contact (id, tenant_id, partner_type, partner_id, name, title, phone, email, is_default)
VALUES
  ('00000099-0000-7000-8000-000300111001', '00000000-0000-7000-8000-000000000099', 'supplier', '00000099-0000-7000-8000-000300100001', '林志强', '大客户总监', '13912340001', 'lin@huaxin.cn',   true),
  ('00000099-0000-7000-8000-000300111002', '00000000-0000-7000-8000-000000000099', 'supplier', '00000099-0000-7000-8000-000300100002', '马晓峰', '销售经理',   '13912340002', 'ma@jiexun.cn',    true),
  ('00000099-0000-7000-8000-000300111003', '00000000-0000-7000-8000-000000000099', 'customer', '00000099-0000-7000-8000-000300110001', '黄伟',   '供应链总监', '13987650001', 'huang@zhilian.cn',true),
  ('00000099-0000-7000-8000-000300111004', '00000000-0000-7000-8000-000000000099', 'customer', '00000099-0000-7000-8000-000300110002', '许晴',   '采购经理',   '13987650003', 'xu@lanhai.cn',    true)
ON CONFLICT (id) DO NOTHING;

INSERT INTO mdm_partner_address (id, tenant_id, partner_type, partner_id, label, address, receiver, phone, is_default)
VALUES
  ('00000099-0000-7000-8000-000300112001', '00000000-0000-7000-8000-000000000099', 'customer', '00000099-0000-7000-8000-000300110001', '上海总仓',     '上海市浦东新区张江高科技园区科苑路88号', '黄伟', '13987650001', true),
  ('00000099-0000-7000-8000-000300112002', '00000000-0000-7000-8000-000000000099', 'customer', '00000099-0000-7000-8000-000300110002', '杭州研发中心', '杭州市滨江区物联网街258号',             '许晴', '13987650003', true)
ON CONFLICT (id) DO NOTHING;

-- 8. 3 套 BOM（智能控制器 X1 标准版 + 工程版支持版本对比 + PCBA 二层半成品 BOM，全部配备替代料）
INSERT INTO mdm_bom (id, tenant_id, bom_code, parent_item_id, bom_name, bom_type, version, is_default, base_qty, effective_from, doc_status, cover_file_id, remark, created_by)
VALUES
  ('00000099-0000-7000-8000-000300120001', '00000000-0000-7000-8000-000000000099', 'BOM-X1-V1',   '00000099-0000-7000-8000-000300080001', '智能控制器 X1 标准版 BOM', 'standard',    'V1.0', true,  1, '2026-01-01 00:00:00+08', 'approved', '00000099-0000-7000-8000-000300090003', '国内标准量产配置（默认版本，含外壳与电容包替代料）', '00000099-0000-7000-8000-000100020007'),
  ('00000099-0000-7000-8000-000300120002', '00000000-0000-7000-8000-000000000099', 'BOM-X1-V2',   '00000099-0000-7000-8000-000300080001', '智能控制器 X1 降本工程 BOM','engineering', 'V2.0', false, 1, '2026-06-01 00:00:00+08', 'approved', '00000099-0000-7000-8000-000300090004', '改用阻燃 ABS 外壳并增加电容冗余，用于多 BOM 版本对比', '00000099-0000-7000-8000-000100020007'),
  ('00000099-0000-7000-8000-000300120005', '00000000-0000-7000-8000-000000000099', 'BOM-PCBA-X1', '00000099-0000-7000-8000-000300080003', 'X1 主控板 PCBA BOM',       'standard',    'V1.0', true,  1, '2026-01-01 00:00:00+08', 'approved', NULL, '二层半成品 BOM，含主控芯片与电容包替代料', '00000099-0000-7000-8000-000100020007')
ON CONFLICT (id) DO NOTHING;

-- BOM 图片（多 BOM 卡片并排展示）
INSERT INTO mdm_bom_image (id, tenant_id, bom_id, file_id, tag, caption, version, is_cover, sort)
VALUES
  ('00000099-0000-7000-8000-000300121001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120001', '00000099-0000-7000-8000-000300090003', 'assembly', 'X1 标准版装配总图 V1.0', 'V1.0', true, 1),
  ('00000099-0000-7000-8000-000300121002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120002', '00000099-0000-7000-8000-000300090004', 'assembly', 'X1 降本工程版装配图 V2.0', 'V2.0', true, 1)
ON CONFLICT (id) DO NOTHING;

-- BOM 子件明细
INSERT INTO mdm_bom_item (id, tenant_id, bom_id, line_no, child_item_id, unit_id, qty, scrap_rate, position_no, is_key, issue_wh_id, child_bom_id)
VALUES
  -- BOM-X1-V1 标准版
  ('00000099-0000-7000-8000-000300130001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120001', 1, '00000099-0000-7000-8000-000300080003', (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1), 1, 0, 'U1',    true,  '00000099-0000-7000-8000-000300060001', '00000099-0000-7000-8000-000300120005'),
  ('00000099-0000-7000-8000-000300130002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120001', 2, '00000099-0000-7000-8000-000300080011', (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1), 1, 0, 'H1',    true,  '00000099-0000-7000-8000-000300060001', NULL),
  ('00000099-0000-7000-8000-000300130003', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120001', 3, '00000099-0000-7000-8000-000300080009', (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1), 1, 0, 'C-EXT', false, '00000099-0000-7000-8000-000300060001', NULL),
  -- BOM-X1-V2 降本工程版（差异：外壳改为 ABS、电容增至 2 包）
  ('00000099-0000-7000-8000-000300130011', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120002', 1, '00000099-0000-7000-8000-000300080003', (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1), 1, 0, 'U1',    true,  '00000099-0000-7000-8000-000300060001', '00000099-0000-7000-8000-000300120005'),
  ('00000099-0000-7000-8000-000300130012', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120002', 2, '00000099-0000-7000-8000-000300080019', (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1), 1, 0, 'H1',    true,  '00000099-0000-7000-8000-000300060001', NULL),
  ('00000099-0000-7000-8000-000300130013', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120002', 3, '00000099-0000-7000-8000-000300080009', (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1), 2, 0, 'C-EXT', false, '00000099-0000-7000-8000-000300060001', NULL),
  -- BOM-PCBA-X1 二层半成品 BOM
  ('00000099-0000-7000-8000-000300130041', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120005', 1, '00000099-0000-7000-8000-000300080006', (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1), 1, 0, 'IC1',   true,  '00000099-0000-7000-8000-000300060001', NULL),
  ('00000099-0000-7000-8000-000300130042', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120005', 2, '00000099-0000-7000-8000-000300080008', (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1), 1, 0, 'PCB',   true,  '00000099-0000-7000-8000-000300060001', NULL),
  ('00000099-0000-7000-8000-000300130043', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120005', 3, '00000099-0000-7000-8000-000300080009', (SELECT id FROM mdm_unit WHERE tenant_id = '00000000-0000-7000-8000-000000000099' AND unit_code = 'PCS' AND deleted_at IS NULL LIMIT 1), 2, 0, 'C1-C2', false, '00000099-0000-7000-8000-000300060001', NULL)
ON CONFLICT (id) DO NOTHING;

-- 9. BOM 替代料明细（覆盖产成品 BOM、工程版 BOM 与半成品 BOM，含 1:1 / 2:1 / 3:1 换算比例与同料位多优先级候选）
INSERT INTO mdm_bom_substitute (id, tenant_id, bom_id, bom_item_id, sub_item_id, conversion_rate, priority, remark)
VALUES
  -- BOM-X1-V1：RAW-ALU-02 替代 RAW-ALU-01（1:1）
  ('00000099-0000-7000-8000-000300140001', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120001', '00000099-0000-7000-8000-000300130002', '00000099-0000-7000-8000-000300080019', 1.000000, 1, '铝合金外壳缺料时可用阻燃 ABS 外壳 1:1 替代'),
  -- BOM-X1-V1：RAW-CAP-02 替代 RAW-CAP-01（2:1 非等比换算）
  ('00000099-0000-7000-8000-000300140002', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120001', '00000099-0000-7000-8000-000300130003', '00000099-0000-7000-8000-000300080018', 2.000000, 1, '电解电容包按 2:1 比例替代固态电容包'),
  -- BOM-X1-V2：RAW-ALU-01 可反向替代 RAW-ALU-02（1:1）
  ('00000099-0000-7000-8000-000300140003', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120002', '00000099-0000-7000-8000-000300130012', '00000099-0000-7000-8000-000300080011', 1.000000, 1, '可升级回铝合金外壳组件'),
  -- BOM-PCBA-X1：RAW-MCU-02 替代 RAW-MCU-01（1:1 国产兼容芯片）
  ('00000099-0000-7000-8000-000300140004', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120005', '00000099-0000-7000-8000-000300130041', '00000099-0000-7000-8000-000300080017', 1.000000, 1, '国产 GD32H7 主控芯片 1:1 兼容替代'),
  -- BOM-PCBA-X1：RAW-CAP-02 替代 RAW-CAP-01（2:1）
  ('00000099-0000-7000-8000-000300140005', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120005', '00000099-0000-7000-8000-000300130043', '00000099-0000-7000-8000-000300080018', 2.000000, 1, '电解电容包按 2:1 比例替代固态电容包'),
  -- BOM-X1-V1：电容行第二替代候选（优先级2），演示同一缺料行多候选按优先级排序；优先级1为 RAW-CAP-02
  ('00000099-0000-7000-8000-000300140006', '00000000-0000-7000-8000-000000000099', '00000099-0000-7000-8000-000300120001', '00000099-0000-7000-8000-000300130003', '00000099-0000-7000-8000-000300080020', 3.000000, 2, '电解电容包用尽时的经济型备选，3:1 比例，优先级2')
ON CONFLICT (id) DO NOTHING;
