-- sal 销售模块生命周期升级脚本（存量库人工执行，可重复执行）
-- 对齐 pur 方案：单据接入 bill 审批生命周期（提交/直审/反审核 + bill_doc_log），价目表移除反审核并支持手动截止。
ALTER TABLE sal_price_list    ADD COLUMN IF NOT EXISTS closed         BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE sal_price_list    ADD COLUMN IF NOT EXISTS closed_by      UUID;
ALTER TABLE sal_price_list    ADD COLUMN IF NOT EXISTS closed_at      TIMESTAMPTZ;
ALTER TABLE sal_price_list    ADD COLUMN IF NOT EXISTS close_reason   TEXT NOT NULL DEFAULT '';
ALTER TABLE sal_price_list    ADD COLUMN IF NOT EXISTS wf_instance_id UUID;
ALTER TABLE sal_quotation     ADD COLUMN IF NOT EXISTS wf_instance_id UUID;
ALTER TABLE sal_order         ADD COLUMN IF NOT EXISTS wf_instance_id UUID;
ALTER TABLE sal_order_change  ADD COLUMN IF NOT EXISTS wf_instance_id UUID;
ALTER TABLE sal_outbound      ADD COLUMN IF NOT EXISTS wf_instance_id UUID;
ALTER TABLE sal_return        ADD COLUMN IF NOT EXISTS wf_instance_id UUID;
