-- print 打印模块种子数据（菜单、按钮权限与业务字典，幂等可重复执行）
-- UUID 段使用 00000000-0000-7000-8000-000000000aXX

INSERT INTO sys_menu (id, parent_id, module, menu_type, name, i18n_key, path, component, perms, icon, sort, visible, status)
VALUES
  -- 一级目录：打印中心
  ('00000000-0000-7000-8000-000000000a00', NULL, 'print', 'D', '打印中心', 'print.menu.root', '/print', '', '', 'Printer', 85, true, 1),

  -- 1. 打印模板管理
  ('00000000-0000-7000-8000-000000000a01', '00000000-0000-7000-8000-000000000a00', 'print', 'M', '打印模板', 'print.menu.templates', 'templates', 'print/templates', 'print:template:list', 'Document', 1, true, 1),
  ('00000000-0000-7000-8000-000000000a11', '00000000-0000-7000-8000-000000000a01', 'print', 'B', '新增模板', '', '', '', 'print:template:add', '', 1, true, 1),
  ('00000000-0000-7000-8000-000000000a12', '00000000-0000-7000-8000-000000000a01', 'print', 'B', '编辑与设计模板', '', '', '', 'print:template:edit', '', 2, true, 1),
  ('00000000-0000-7000-8000-000000000a13', '00000000-0000-7000-8000-000000000a01', 'print', 'B', '删除模板', '', '', '', 'print:template:remove', '', 3, true, 1),
  ('00000000-0000-7000-8000-000000000a14', '00000000-0000-7000-8000-000000000a01', 'print', 'B', '导入导出模板', '', '', '', 'print:template:io', '', 4, true, 1),

  -- 2. 打印日志
  ('00000000-0000-7000-8000-000000000a02', '00000000-0000-7000-8000-000000000a00', 'print', 'M', '打印日志', 'print.menu.logs', 'logs', 'print/logs', 'print:log:list', 'Tickets', 2, true, 1),

  -- 3. 隐藏路由：可视化模板设计器
  ('00000000-0000-7000-8000-000000000a03', '00000000-0000-7000-8000-000000000a00', 'print', 'M', '模板设计器', 'print.menu.designer', 'templates/design', 'print/designer', '', 'EditPen', 0, false, 1)
ON CONFLICT (id) DO NOTHING;

-- 业务字典
INSERT INTO sys_dict_type (id, name, code, status, remark)
VALUES
  ('00000000-0000-7000-8000-000000000a30', '打印模板类型', 'print_template_type', 1, '普通单据 / 套打 / 热敏标签'),
  ('00000000-0000-7000-8000-000000000a31', '打印输出方式', 'print_mode',          1, '浏览器打印 / 静默客户端 / 导出PDF'),
  ('00000000-0000-7000-8000-000000000a32', '打印纸张方向', 'print_orientation',   1, '纵向 / 横向')
ON CONFLICT DO NOTHING;

INSERT INTO sys_dict_data (id, dict_code, label, label_i18n, value, tag_type, sort, status)
VALUES
  ('00000000-0000-7000-8000-000000000a40', 'print_template_type', '普通单据', '{"en-US":"Document"}'::jsonb,  'doc',     'primary', 1, 1),
  ('00000000-0000-7000-8000-000000000a41', 'print_template_type', '套打模板', '{"en-US":"Overlay"}'::jsonb,   'overlay', 'warning', 2, 1),
  ('00000000-0000-7000-8000-000000000a42', 'print_template_type', '热敏标签', '{"en-US":"Label"}'::jsonb,     'label',   'success', 3, 1),

  ('00000000-0000-7000-8000-000000000a50', 'print_mode', '浏览器打印', '{"en-US":"Browser"}'::jsonb,        'browser', 'primary', 1, 1),
  ('00000000-0000-7000-8000-000000000a51', 'print_mode', '静默客户端', '{"en-US":"Silent Client"}'::jsonb,  'client',  'success', 2, 1),
  ('00000000-0000-7000-8000-000000000a52', 'print_mode', '导出 PDF',   '{"en-US":"Export PDF"}'::jsonb,     'pdf',     'info',    3, 1),

  ('00000000-0000-7000-8000-000000000a60', 'print_orientation', '纵向', '{"en-US":"Portrait"}'::jsonb,  'portrait',  'info', 1, 1),
  ('00000000-0000-7000-8000-000000000a61', 'print_orientation', '横向', '{"en-US":"Landscape"}'::jsonb, 'landscape', 'info', 2, 1)
ON CONFLICT DO NOTHING;

-- 预置打印模板：客户对账单（标准版），与 sql/presets/sal_reconciliation_statement.json 一致（幂等可重复执行）
INSERT INTO print_template (
  id, code, name, biz_type, template_type, engine,
  paper_width_mm, paper_height_mm, orientation,
  bg_opacity, offset_x_mm, offset_y_mm, label_config, schema_json,
  is_default, is_system, status, version, remark
)
SELECT
  '00000000-0000-7000-8000-000000000a81'::uuid,
  'sal_reconciliation_statement',
  '客户对账单（标准版）',
  'sal.statement',
  'doc',
  'hiprint',
  210.00,
  297.00,
  'portrait',
  45,
  0.00,
  0.00,
  '{"cols":1,"gapXMm":2,"gapYMm":2,"marginLeftMm":0,"marginTopMm":0}'::jsonb,
  $tpl_sal_stmt${
    "panels": [
      {
        "index": 0,
        "name": 1,
        "width": 210,
        "height": 297,
        "paperHeader": 0,
        "paperFooter": 842,
        "paperNumberDisabled": true,
        "paperNumberContinue": true,
        "watermarkOptions": { "content": "" },
        "printElements": [
          { "options": { "left": 23, "top": 24, "height": 22, "width": 549, "field": "senderCompany", "title": "供方公司", "testData": "紫辰微科技（苏州）有限公司", "hideTitle": true, "fontSize": 14, "fontWeight": "700", "color": "#000000", "textAlign": "center", "lineHeight": 22 }, "printElementType": { "title": "公司名称", "type": "text" } },
          { "options": { "left": 23, "top": 52, "height": 20, "width": 549, "title": "对账单", "fontSize": 12, "fontWeight": "700", "color": "#000000", "textAlign": "center", "lineHeight": 20 }, "printElementType": { "title": "单据标题", "type": "text" } },
          { "options": { "left": 23, "top": 76, "height": 75, "width": 549, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "基本信息外框", "type": "rect" } },
          { "options": { "left": 23, "top": 91, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "基本信息横线1", "type": "hline" } },
          { "options": { "left": 23, "top": 106, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "基本信息横线2", "type": "hline" } },
          { "options": { "left": 23, "top": 121, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "基本信息横线3", "type": "hline" } },
          { "options": { "left": 23, "top": 136, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "基本信息横线4", "type": "hline" } },
          { "options": { "left": 85, "top": 76, "width": 9, "height": 75, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "基本信息竖线1", "type": "vline" } },
          { "options": { "left": 303, "top": 76, "width": 9, "height": 75, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "基本信息竖线2", "type": "vline" } },
          { "options": { "left": 361, "top": 76, "width": 9, "height": 75, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "基本信息竖线3", "type": "vline" } },
          { "options": { "left": 27, "top": 76, "height": 15, "width": 56, "title": "对账单编号", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "标签-对账单编号", "type": "text" } },
          { "options": { "left": 89, "top": 76, "height": 15, "width": 210, "field": "statementNo", "title": "对账单编号", "testData": "DZ20261215-0003", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "对账单编号", "type": "text" } },
          { "options": { "left": 307, "top": 76, "height": 15, "width": 52, "title": "对账期间", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "标签-对账期间", "type": "text" } },
          { "options": { "left": 365, "top": 76, "height": 15, "width": 203, "field": "statementPeriod", "title": "对账期间", "testData": "2026-12", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "对账期间", "type": "text" } },
          { "options": { "left": 27, "top": 91, "height": 15, "width": 56, "title": "供方（乙方）", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "标签-供方", "type": "text" } },
          { "options": { "left": 89, "top": 91, "height": 15, "width": 210, "field": "senderCompany", "title": "供方（乙方）", "testData": "紫辰微科技（苏州）有限公司", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "供方（乙方）", "type": "text" } },
          { "options": { "left": 307, "top": 91, "height": 15, "width": 52, "title": "需方（甲方）", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "标签-需方", "type": "text" } },
          { "options": { "left": 365, "top": 91, "height": 15, "width": 203, "field": "customerName", "title": "需方（甲方）", "testData": "开物创新", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "需方（甲方）", "type": "text" } },
          { "options": { "left": 27, "top": 106, "height": 15, "width": 56, "title": "结算币种", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "标签-结算币种", "type": "text" } },
          { "options": { "left": 89, "top": 106, "height": 15, "width": 210, "field": "currencyLabel", "title": "结算币种", "testData": "人民币 CNY", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "结算币种", "type": "text" } },
          { "options": { "left": 307, "top": 106, "height": 15, "width": 52, "title": "价格口径", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "标签-价格口径", "type": "text" } },
          { "options": { "left": 365, "top": 106, "height": 15, "width": 203, "field": "priceBasisLabel", "title": "价格口径", "testData": "含税价", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "价格口径", "type": "text" } },
          { "options": { "left": 27, "top": 121, "height": 15, "width": 56, "title": "税率", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "标签-税率", "type": "text" } },
          { "options": { "left": 89, "top": 121, "height": 15, "width": 210, "field": "taxRateLabel", "title": "税率", "testData": "13%", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "税率", "type": "text" } },
          { "options": { "left": 307, "top": 121, "height": 15, "width": 52, "title": "账期", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "标签-账期", "type": "text" } },
          { "options": { "left": 365, "top": 121, "height": 15, "width": 203, "field": "paymentTermName", "title": "账期", "testData": "", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "账期", "type": "text" } },
          { "options": { "left": 27, "top": 136, "height": 15, "width": 56, "title": "对账截止日", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "标签-对账截止日", "type": "text" } },
          { "options": { "left": 89, "top": 136, "height": 15, "width": 210, "field": "cutoffDate", "title": "对账截止日", "testData": "", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "对账截止日", "type": "text" } },
          { "options": { "left": 307, "top": 136, "height": 15, "width": 52, "title": "制单日期", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "标签-制单日期", "type": "text" } },
          { "options": { "left": 365, "top": 136, "height": 15, "width": 203, "field": "billDate", "title": "制单日期", "testData": "2026-12-15", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "制单日期", "type": "text" } },
          { "options": { "left": 23, "top": 155, "height": 14, "width": 200, "title": "一、本期交易明细", "fontSize": 8.5, "color": "#000000", "lineHeight": 14 }, "printElementType": { "title": "节标题-交易明细", "type": "text" } },
          { "options": { "left": 23, "top": 171, "height": 180, "width": 549, "field": "items", "tableHeaderRepeat": "page", "tableBorder": "border", "tableHeaderCellBorder": "border", "tableBodyCellBorder": "border", "tableHeaderBackground": "#ffffff", "tableHeaderFontSize": 8.5, "tableHeaderFontWeight": "400", "tableHeaderRowHeight": 20, "tableBodyRowHeight": 16, "fontSize": 8, "columns": [[ { "title": "序号", "field": "lineNo", "width": 48, "align": "center", "halign": "center", "checked": true }, { "title": "订单号码", "field": "orderBillNo", "width": 78, "align": "center", "halign": "center", "checked": true }, { "title": "物料名称", "field": "itemName", "width": 112, "align": "left", "halign": "center", "checked": true }, { "title": "数量", "field": "qty", "width": 52, "align": "right", "halign": "center", "checked": true }, { "title": "含税单价(元)", "field": "priceWithTax", "width": 62, "align": "right", "halign": "center", "checked": true }, { "title": "含税金额(元)", "field": "amountWithTax", "width": 62, "align": "right", "halign": "center", "checked": true }, { "title": "送货单号", "field": "deliveryBillNo", "width": 68, "align": "center", "halign": "center", "checked": true }, { "title": "备注", "field": "remark", "width": 67, "align": "left", "halign": "center", "checked": true } ]] }, "printElementType": { "title": "本期交易明细", "type": "table" } },
          { "options": { "left": 23, "top": 351, "height": 16, "width": 549, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "合计行外框", "type": "rect" } },
          { "options": { "left": 261, "top": 351, "width": 9, "height": 16, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "合计行竖线1", "type": "vline" } },
          { "options": { "left": 313, "top": 351, "width": 9, "height": 16, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "合计行竖线2", "type": "vline" } },
          { "options": { "left": 375, "top": 351, "width": 9, "height": 16, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "合计行竖线3", "type": "vline" } },
          { "options": { "left": 437, "top": 351, "width": 9, "height": 16, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "合计行竖线4", "type": "vline" } },
          { "options": { "left": 505, "top": 351, "width": 9, "height": 16, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "合计行竖线5", "type": "vline" } },
          { "options": { "left": 27, "top": 351, "height": 16, "width": 230, "title": "本期合计（人民币元）", "fontSize": 8.5, "lineHeight": 16, "color": "#000000" }, "printElementType": { "title": "标签-本期合计", "type": "text" } },
          { "options": { "left": 263, "top": 351, "height": 16, "width": 46, "field": "totalQty", "title": "本期合计数量", "testData": "0.00", "hideTitle": true, "fontSize": 8.5, "textAlign": "right", "lineHeight": 16, "color": "#000000" }, "printElementType": { "title": "本期合计数量", "type": "text" } },
          { "options": { "left": 377, "top": 351, "height": 16, "width": 56, "field": "totalAmountWithTax", "title": "本期合计含税金额", "testData": "0.00", "hideTitle": true, "fontSize": 8.5, "textAlign": "right", "lineHeight": 16, "color": "#000000" }, "printElementType": { "title": "本期合计含税金额", "type": "text" } },
          { "options": { "left": 23, "top": 373, "height": 14, "width": 200, "title": "二、本期对账汇总", "fontSize": 8.5, "lineHeight": 14, "color": "#000000" }, "printElementType": { "title": "节标题-对账汇总", "type": "text" } },
          { "options": { "left": 23, "top": 389, "height": 105, "width": 549, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "对账汇总外框", "type": "rect" } },
          { "options": { "left": 23, "top": 404, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "汇总横线1", "type": "hline" } },
          { "options": { "left": 23, "top": 419, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "汇总横线2", "type": "hline" } },
          { "options": { "left": 23, "top": 434, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "汇总横线3", "type": "hline" } },
          { "options": { "left": 23, "top": 449, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "汇总横线4", "type": "hline" } },
          { "options": { "left": 23, "top": 464, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "汇总横线5", "type": "hline" } },
          { "options": { "left": 23, "top": 479, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "汇总横线6", "type": "hline" } },
          { "options": { "left": 249, "top": 389, "width": 9, "height": 105, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "汇总竖线1", "type": "vline" } },
          { "options": { "left": 419, "top": 389, "width": 9, "height": 105, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "汇总竖线2", "type": "vline" } },
          { "options": { "left": 27, "top": 389, "height": 15, "width": 218, "title": "项目", "fontSize": 8.5, "textAlign": "center", "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "表头-项目", "type": "text" } },
          { "options": { "left": 253, "top": 389, "height": 15, "width": 162, "title": "金额（元）", "fontSize": 8.5, "textAlign": "center", "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "表头-金额", "type": "text" } },
          { "options": { "left": 423, "top": 389, "height": 15, "width": 145, "title": "备注（选填）", "fontSize": 8.5, "textAlign": "center", "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "表头-备注", "type": "text" } },
          { "options": { "left": 27, "top": 404, "height": 15, "width": 218, "title": "本期发货含税金额", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "行-本期发货含税金额", "type": "text" } },
          { "options": { "left": 253, "top": 404, "height": 15, "width": 162, "field": "shipmentAmountWithTax", "title": "本期发货含税金额", "testData": "0.00", "hideTitle": true, "fontSize": 8.5, "textAlign": "right", "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "本期发货含税金额", "type": "text" } },
          { "options": { "left": 27, "top": 419, "height": 15, "width": 218, "title": "本期退货/折让（减项）", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "行-本期退货折让", "type": "text" } },
          { "options": { "left": 253, "top": 419, "height": 15, "width": 162, "field": "returnAmountWithTax", "title": "本期退货/折让（减项）", "testData": "", "hideTitle": true, "fontSize": 8.5, "textAlign": "right", "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "本期退货折让", "type": "text" } },
          { "options": { "left": 27, "top": 434, "height": 15, "width": 218, "title": "本期对账确认金额", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "行-本期对账确认金额", "type": "text" } },
          { "options": { "left": 253, "top": 434, "height": 15, "width": 162, "field": "confirmAmountWithTax", "title": "本期对账确认金额", "testData": "0.00", "hideTitle": true, "fontSize": 8.5, "textAlign": "right", "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "本期对账确认金额", "type": "text" } },
          { "options": { "left": 27, "top": 449, "height": 15, "width": 218, "title": "本期已开票金额", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "行-本期已开票金额", "type": "text" } },
          { "options": { "left": 253, "top": 449, "height": 15, "width": 162, "field": "invoicedAmount", "title": "本期已开票金额", "testData": "", "hideTitle": true, "fontSize": 8.5, "textAlign": "right", "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "本期已开票金额", "type": "text" } },
          { "options": { "left": 27, "top": 464, "height": 15, "width": 218, "title": "本期已收款金额", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "行-本期已收款金额", "type": "text" } },
          { "options": { "left": 253, "top": 464, "height": 15, "width": 162, "field": "receivedAmount", "title": "本期已收款金额", "testData": "", "hideTitle": true, "fontSize": 8.5, "textAlign": "right", "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "本期已收款金额", "type": "text" } },
          { "options": { "left": 27, "top": 479, "height": 15, "width": 218, "title": "本期尚需支付金额", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "行-本期尚需支付金额", "type": "text" } },
          { "options": { "left": 253, "top": 479, "height": 15, "width": 162, "field": "payableAmount", "title": "本期尚需支付金额", "testData": "0.00", "hideTitle": true, "fontSize": 8.5, "textAlign": "right", "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "本期尚需支付金额", "type": "text" } },
          { "options": { "left": 423, "top": 404, "height": 15, "width": 145, "field": "summaryRemarkShipment", "title": "汇总备注-本期发货", "testData": "", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "汇总备注-本期发货", "type": "text" } },
          { "options": { "left": 423, "top": 419, "height": 15, "width": 145, "field": "summaryRemarkReturn", "title": "汇总备注-本期退货折让", "testData": "", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "汇总备注-本期退货折让", "type": "text" } },
          { "options": { "left": 423, "top": 434, "height": 15, "width": 145, "field": "summaryRemarkConfirm", "title": "汇总备注-对账确认", "testData": "", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "汇总备注-对账确认", "type": "text" } },
          { "options": { "left": 423, "top": 449, "height": 15, "width": 145, "field": "summaryRemarkInvoiced", "title": "汇总备注-已开票", "testData": "", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "汇总备注-已开票", "type": "text" } },
          { "options": { "left": 423, "top": 464, "height": 15, "width": 145, "field": "summaryRemarkReceived", "title": "汇总备注-已收款", "testData": "", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "汇总备注-已收款", "type": "text" } },
          { "options": { "left": 423, "top": 479, "height": 15, "width": 145, "field": "summaryRemarkPayable", "title": "汇总备注-尚需支付", "testData": "", "hideTitle": true, "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "汇总备注-尚需支付", "type": "text" } },
          { "options": { "left": 23, "top": 500, "height": 14, "width": 200, "title": "三、差异说明与对账结论", "fontSize": 8.5, "lineHeight": 14, "color": "#000000" }, "printElementType": { "title": "节标题-差异与结论", "type": "text" } },
          { "options": { "left": 23, "top": 516, "height": 62, "width": 549, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "差异结论外框", "type": "rect" } },
          { "options": { "left": 23, "top": 537, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "差异横线1", "type": "hline" } },
          { "options": { "left": 23, "top": 558, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "差异横线2", "type": "hline" } },
          { "options": { "left": 163, "top": 516, "width": 9, "height": 62, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "差异竖线", "type": "vline" } },
          { "options": { "left": 27, "top": 516, "height": 21, "width": 132, "title": "供方差异说明", "fontSize": 8.5, "lineHeight": 21, "color": "#000000" }, "printElementType": { "title": "标签-供方差异说明", "type": "text" } },
          { "options": { "left": 27, "top": 537, "height": 21, "width": 132, "title": "需方异议内容", "fontSize": 8.5, "lineHeight": 21, "color": "#000000" }, "printElementType": { "title": "标签-需方异议内容", "type": "text" } },
          { "options": { "left": 27, "top": 558, "height": 20, "width": 132, "title": "对账结论", "fontSize": 8.5, "lineHeight": 20, "color": "#000000" }, "printElementType": { "title": "标签-对账结论", "type": "text" } },
          { "options": { "left": 167, "top": 558, "height": 20, "width": 401, "title": "□ 双方无异议     □ 部分确认（附明细）     □ 有异议待核     □ 需方确认金额：________ 元", "fontSize": 8.5, "lineHeight": 20, "color": "#000000" }, "printElementType": { "title": "对账结论勾选", "type": "text" } },
          { "options": { "left": 23, "top": 584, "height": 14, "width": 200, "title": "四、双方确认（盖章后生效）", "fontSize": 8.5, "lineHeight": 14, "color": "#000000" }, "printElementType": { "title": "节标题-双方确认", "type": "text" } },
          { "options": { "left": 23, "top": 600, "height": 82, "width": 549, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "双方确认外框", "type": "rect" } },
          { "options": { "left": 23, "top": 615, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "确认横线1", "type": "hline" } },
          { "options": { "left": 23, "top": 630, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "确认横线2", "type": "hline" } },
          { "options": { "left": 23, "top": 645, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "确认横线3", "type": "hline" } },
          { "options": { "left": 23, "top": 660, "width": 549, "height": 9, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "确认横线4", "type": "hline" } },
          { "options": { "left": 303, "top": 600, "width": 9, "height": 60, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "确认中竖线", "type": "vline" } },
          { "options": { "left": 163, "top": 615, "width": 9, "height": 45, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "确认左竖线", "type": "vline" } },
          { "options": { "left": 419, "top": 615, "width": 9, "height": 45, "borderWidth": "0.75", "borderColor": "#000000" }, "printElementType": { "title": "确认右竖线", "type": "vline" } },
          { "options": { "left": 27, "top": 600, "height": 15, "width": 272, "title": "供方确认（乙方）", "fontSize": 8.5, "textAlign": "center", "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "表头-供方确认", "type": "text" } },
          { "options": { "left": 307, "top": 600, "height": 15, "width": 261, "title": "需方确认（甲方）", "fontSize": 8.5, "textAlign": "center", "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "表头-需方确认", "type": "text" } },
          { "options": { "left": 27, "top": 615, "height": 15, "width": 132, "title": "经办人签字", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "供方-经办人签字", "type": "text" } },
          { "options": { "left": 307, "top": 615, "height": 15, "width": 108, "title": "经办人签字", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "需方-经办人签字", "type": "text" } },
          { "options": { "left": 27, "top": 630, "height": 15, "width": 132, "title": "财务审核", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "供方-财务审核", "type": "text" } },
          { "options": { "left": 307, "top": 630, "height": 15, "width": 108, "title": "财务审核", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "需方-财务审核", "type": "text" } },
          { "options": { "left": 27, "top": 645, "height": 15, "width": 132, "title": "盖章 / 日期", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "供方-盖章日期", "type": "text" } },
          { "options": { "left": 307, "top": 645, "height": 15, "width": 108, "title": "盖章 / 日期", "fontSize": 8.5, "lineHeight": 15, "color": "#000000" }, "printElementType": { "title": "需方-盖章日期", "type": "text" } },
          { "options": { "left": 27, "top": 661, "height": 20, "width": 541, "title": "对账条款：本对账单经需方盖章回传后作为双方结算与付款依据；如有异议，请于收到之日起 5 个工作日内书面提出并附明细，逾期未提出视为确认。", "fontSize": 8, "lineHeight": 20, "color": "#000000" }, "printElementType": { "title": "对账条款", "type": "text" } }
        ]
      }
    ]
  }$tpl_sal_stmt$::jsonb,
  NOT EXISTS (SELECT 1 FROM print_template WHERE biz_type = 'sal.statement' AND is_default = TRUE AND deleted_at IS NULL),
  FALSE,
  1,
  1,
  '按《DZ20261215-0003_开物创新.pdf》1:1 生成的 A4 纵向客户对账单模板，含公司抬头、对账基本信息表、本期交易明细与合计、本期对账汇总、差异说明与对账结论、双方确认及对账条款'
WHERE NOT EXISTS (
  SELECT 1 FROM print_template WHERE code = 'sal_reconciliation_statement' AND deleted_at IS NULL
)
ON CONFLICT (id) DO NOTHING;
