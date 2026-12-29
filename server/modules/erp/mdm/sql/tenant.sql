-- mdm 基础资料模块租户隔离补丁（注册 tenant 模块时人工执行）
SELECT tenant_enable('mdm_category');
SELECT tenant_enable('mdm_category_code_seq');
SELECT tenant_enable('mdm_unit');
SELECT tenant_enable('mdm_tax_rate');
SELECT tenant_enable('mdm_currency');
SELECT tenant_enable('mdm_payment_term');
SELECT tenant_enable('mdm_item');
SELECT tenant_enable('mdm_item_uom');
SELECT tenant_enable('mdm_item_image');
SELECT tenant_enable('mdm_supplier');
SELECT tenant_enable('mdm_customer');
SELECT tenant_enable('mdm_partner_contact');
SELECT tenant_enable('mdm_partner_address');
SELECT tenant_enable('mdm_warehouse');
SELECT tenant_enable('mdm_location');
SELECT tenant_enable('mdm_role_ext');
SELECT tenant_enable('mdm_role_warehouse');
SELECT tenant_enable('mdm_bom');
SELECT tenant_enable('mdm_bom_item');
SELECT tenant_enable('mdm_bom_substitute');
SELECT tenant_enable('mdm_bom_image');

-- 唯一索引改造为租户内唯一
DROP INDEX IF EXISTS uk_mdm_category_code;
CREATE UNIQUE INDEX uk_mdm_category_code
    ON mdm_category (tenant_id, COALESCE(parent_id, '00000000-0000-0000-0000-000000000000'::uuid), cat_code)
    WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_mdm_category_code_seq_cat_scope;
CREATE UNIQUE INDEX uk_mdm_category_code_seq_cat_scope
    ON mdm_category_code_seq (tenant_id, category_id, scope_key);

DROP INDEX IF EXISTS uk_mdm_unit_code;
CREATE UNIQUE INDEX uk_mdm_unit_code
    ON mdm_unit (tenant_id, unit_code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_mdm_tax_rate_code;
CREATE UNIQUE INDEX uk_mdm_tax_rate_code
    ON mdm_tax_rate (tenant_id, tax_code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_mdm_currency_code;
CREATE UNIQUE INDEX uk_mdm_currency_code
    ON mdm_currency (tenant_id, currency_code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_mdm_payment_term_code;
CREATE UNIQUE INDEX uk_mdm_payment_term_code
    ON mdm_payment_term (tenant_id, term_code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_mdm_item_code;
CREATE UNIQUE INDEX uk_mdm_item_code
    ON mdm_item (tenant_id, item_code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_mdm_item_uom_item_unit;
CREATE UNIQUE INDEX uk_mdm_item_uom_item_unit
    ON mdm_item_uom (tenant_id, item_id, unit_id);

DROP INDEX IF EXISTS uk_mdm_supplier_code;
CREATE UNIQUE INDEX uk_mdm_supplier_code
    ON mdm_supplier (tenant_id, supplier_code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_mdm_customer_code;
CREATE UNIQUE INDEX uk_mdm_customer_code
    ON mdm_customer (tenant_id, customer_code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_mdm_warehouse_code;
CREATE UNIQUE INDEX uk_mdm_warehouse_code
    ON mdm_warehouse (tenant_id, wh_code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_mdm_location_wh_code;
CREATE UNIQUE INDEX uk_mdm_location_wh_code
    ON mdm_location (tenant_id, warehouse_id, loc_code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_mdm_role_ext_role;
CREATE UNIQUE INDEX uk_mdm_role_ext_role
    ON mdm_role_ext (tenant_id, role_id);

DROP INDEX IF EXISTS uk_mdm_role_warehouse_pair;
CREATE UNIQUE INDEX uk_mdm_role_warehouse_pair
    ON mdm_role_warehouse (tenant_id, role_id, warehouse_id);

DROP INDEX IF EXISTS uk_mdm_bom_code;
CREATE UNIQUE INDEX uk_mdm_bom_code
    ON mdm_bom (tenant_id, bom_code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS uk_mdm_bom_default_parent;
CREATE UNIQUE INDEX uk_mdm_bom_default_parent
    ON mdm_bom (tenant_id, parent_item_id)
    WHERE is_default AND doc_status = 'approved' AND deleted_at IS NULL;

DROP INDEX IF EXISTS uk_mdm_bom_substitute_item_sub;
CREATE UNIQUE INDEX uk_mdm_bom_substitute_item_sub
    ON mdm_bom_substitute (tenant_id, bom_item_id, sub_item_id);
