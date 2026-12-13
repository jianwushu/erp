package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"base-admin/pkg/appkit/config"
	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	demoTenantID = "00000000-0000-7000-8000-000000000099"
)

var moduleOrder = []string{
	"core",
	"tenant",
	"notice",
	"mcp",
	"workflow",
	"scheduler",
	"message",
	"file",
	"impexp",
	"bill",
	"mdm",
	"inv",
	"pur",
	"sal",
	"mfg",
	"plan",
	"fin",
}

var demoSQLFiles = []string{
	"scripts/demo_seed/sql/01_tenant_org_rbac.sql",
	"scripts/demo_seed/sql/02_bill_wf_config.sql",
	"scripts/demo_seed/sql/03_mdm_master_bom.sql",
	"scripts/demo_seed/sql/04_inv_stock_count.sql",
	"scripts/demo_seed/sql/05_pur_full_cycle.sql",
	"scripts/demo_seed/sql/06_sal_full_cycle.sql",
	"scripts/demo_seed/sql/07_plan_mrp_kitting.sql",
	"scripts/demo_seed/sql/08_mfg_order_shortage.sql",
	"scripts/demo_seed/sql/09_fin_ap_ar_voucher_ai.sql",
}

func main() {
	cfgPath := flag.String("config", "config/config.yaml", "配置文件路径")
	mode := flag.String("mode", "init", "执行模式: init | demo-seed | demo-cleanup | cleanup-biz | reconcile | gen-assets")
	filePath := flag.String("file", "", "直接执行单个 SQL 文件")
	flag.Parse()

	if *mode == "gen-assets" {
		if err := ensureDemoAssets(); err != nil {
			fatalf("生成演示图片失败: %v", err)
		}
		fmt.Println("演示图片已生成到 scripts/demo_seed/assets/")
		return
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fatalf("加载配置失败: %v", err)
	}
	dsn := cfg.Database.DSN
	if strings.TrimSpace(dsn) == "" {
		fatalf("配置中 database.dsn 为空")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if err := ensureSearchPathSchema(ctx, dsn); err != nil {
		fatalf("初始化 schema 失败: %v", err)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		fatalf("连接数据库失败: %v", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		fatalf("数据库 Ping 失败: %v", err)
	}

	if *filePath != "" {
		if err := execSQLFile(ctx, db, *filePath); err != nil {
			fatalf("执行 %s 失败: %v", *filePath, err)
		}
		fmt.Printf("OK: %s\n", *filePath)
		return
	}

	switch *mode {
	case "init":
		if err := runInit(ctx, db); err != nil {
			fatalf("初始化失败: %v", err)
		}
	case "demo-seed":
		if err := runDemoSeed(ctx, db); err != nil {
			fatalf("导入演示数据失败: %v", err)
		}
	case "demo-cleanup":
		if err := runDemoCleanup(ctx, db); err != nil {
			fatalf("清理演示数据失败: %v", err)
		}
	case "cleanup-biz":
		if err := runCleanupBiz(ctx, db); err != nil {
			fatalf("清理业务数据失败: %v", err)
		}
	case "reconcile":
		if err := runReconcile(ctx, db); err != nil {
			fatalf("对账校验失败: %v", err)
		}
	default:
		fatalf("未知 mode: %s（可选: init | demo-seed | demo-cleanup | cleanup-biz | reconcile | gen-assets）", *mode)
	}
}

func ensureSearchPathSchema(ctx context.Context, dsn string) error {
	u, err := url.Parse(dsn)
	if err != nil {
		return nil
	}
	q := u.Query()
	sp := strings.TrimSpace(q.Get("search_path"))
	if sp == "" || sp == "public" {
		return nil
	}
	// 取第一个 schema 名（若为逗号分隔）
	schemaName := strings.TrimSpace(strings.Split(sp, ",")[0])
	if schemaName == "" || schemaName == "public" {
		return nil
	}
	// 先不带 search_path 连接，确保 schema 存在
	q.Del("search_path")
	u.RawQuery = q.Encode()
	baseDB, err := sql.Open("pgx", u.String())
	if err != nil {
		return err
	}
	defer baseDB.Close()
	if err := baseDB.PingContext(ctx); err != nil {
		return err
	}
	_, err = baseDB.ExecContext(ctx, fmt.Sprintf(`CREATE SCHEMA IF NOT EXISTS "%s"`, strings.ReplaceAll(schemaName, `"`, `""`)))
	if err != nil {
		return err
	}
	fmt.Printf("Schema %q 已就绪\n", schemaName)
	return nil
}

func runInit(ctx context.Context, db *sql.DB) error {
	fmt.Println("==> [1/3] 执行全部模块 schema.sql ...")
	for _, mod := range moduleOrder {
		p := filepath.Join("modules", mod, "sql", "schema.sql")
		if _, err := os.Stat(p); os.IsNotExist(err) {
			continue
		}
		if err := execSQLFile(ctx, db, p); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		fmt.Printf("  ✓ %s\n", p)
	}

	fmt.Println("==> [2/3] 执行全部模块 tenant.sql ...")
	for _, mod := range moduleOrder {
		p := filepath.Join("modules", mod, "sql", "tenant.sql")
		if _, err := os.Stat(p); os.IsNotExist(err) {
			continue
		}
		if err := execSQLFile(ctx, db, p); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		fmt.Printf("  ✓ %s\n", p)
	}

	fmt.Println("==> [3/3] 执行全部模块 seed.sql ...")
	for _, mod := range moduleOrder {
		p := filepath.Join("modules", mod, "sql", "seed.sql")
		if _, err := os.Stat(p); os.IsNotExist(err) {
			continue
		}
		if err := execSQLFile(ctx, db, p); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		fmt.Printf("  ✓ %s\n", p)
	}

	fmt.Println("✓ 数据库表结构、多租户隔离与基础种子初始化完成！")
	return nil
}

func runDemoSeed(ctx context.Context, db *sql.DB) error {
	if err := ensureDemoAssets(); err != nil {
		return err
	}
	if err := copyDemoAssets(); err != nil {
		return err
	}
	for _, p := range demoSQLFiles {
		if err := execSQLFile(ctx, db, p); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		fmt.Printf("  ✓ %s\n", p)
	}
	fmt.Println("✓ 演示租户 9 份种子数据与演示图片导入完成！")
	return nil
}

func runDemoCleanup(ctx context.Context, db *sql.DB) error {
	p := "scripts/demo_seed/cleanup_demo_tenant.sql"
	if err := execSQLFile(ctx, db, p); err != nil {
		return err
	}
	demoDir := filepath.Join("data", "files", demoTenantID)
	if err := os.RemoveAll(demoDir); err != nil {
		return fmt.Errorf("删除演示附件目录 %s 失败: %w", demoDir, err)
	}
	fmt.Printf("  ✓ 已清理演示租户数据并移除目录 %s\n", demoDir)
	return nil
}

func runCleanupBiz(ctx context.Context, db *sql.DB) error {
	p := "scripts/demo_seed/cleanup_biz_data.sql"
	if err := execSQLFile(ctx, db, p); err != nil {
		return err
	}
	// 同步清理不在 file_object 中的孤立上传文件（保留 mdm_item/mdm_bom 演示图片）
	keep := make(map[string]bool)
	rows, err := db.QueryContext(ctx, `SELECT storage_key, thumb_key FROM file_object WHERE deleted_at IS NULL`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var sk, tk string
		if err := rows.Scan(&sk, &tk); err == nil {
			if sk != "" {
				keep[filepath.Clean(filepath.Join("data", "files", filepath.FromSlash(sk)))] = true
			}
			if tk != "" {
				keep[filepath.Clean(filepath.Join("data", "files", filepath.FromSlash(tk)))] = true
			}
		}
	}
	rows.Close()

	filesRoot := filepath.Join("data", "files")
	if _, err := os.Stat(filesRoot); err == nil {
		_ = filepath.Walk(filesRoot, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil || info == nil || info.IsDir() {
				return nil
			}
			if !keep[filepath.Clean(path)] {
				_ = os.Remove(path)
			}
			return nil
		})
	}
	fmt.Println("✓ 已保留系统底座、配置与 MDM 基础资料，清空所有业务单据、库存账实与日志！")
	return nil
}

func execSQLFile(ctx context.Context, db *sql.DB, path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	sqlText := strings.TrimPrefix(string(raw), "\uFEFF")
	if strings.TrimSpace(sqlText) == "" {
		return nil
	}
	_, err = db.ExecContext(ctx, sqlText)
	return err
}

func runReconcile(ctx context.Context, db *sql.DB) error {
	type checkItem struct {
		code  string
		name  string
		query string
	}
	checks := []checkItem{
		{
			code: "I1",
			name: "库存账实一致 (inv_stock vs inv_ledger)",
			query: `
WITH s AS (
  SELECT warehouse_id, location_id, item_id, batch_id, stock_status, on_hand_qty
  FROM inv_stock WHERE tenant_id = $1
),
l AS (
  SELECT warehouse_id, location_id, item_id, batch_id, stock_status,
         COALESCE(SUM(CASE WHEN direction = 'in' THEN qty ELSE -qty END), 0) AS net_qty
  FROM inv_ledger WHERE tenant_id = $1
  GROUP BY warehouse_id, location_id, item_id, batch_id, stock_status
)
SELECT COUNT(*) FROM (
  SELECT COALESCE(s.on_hand_qty, 0) AS a, COALESCE(l.net_qty, 0) AS e
  FROM s FULL OUTER JOIN l
    ON s.warehouse_id = l.warehouse_id AND s.location_id = l.location_id
   AND s.item_id = l.item_id AND s.batch_id = l.batch_id AND s.stock_status = l.stock_status
) t WHERE a <> e`,
		},
		{
			code: "I2",
			name: "预留账实一致 (inv_stock.reserved_qty vs inv_reserve)",
			query: `
WITH s AS (
  SELECT warehouse_id, location_id, item_id, batch_id, stock_status, reserved_qty
  FROM inv_stock WHERE tenant_id = $1 AND reserved_qty <> 0
),
r AS (
  SELECT warehouse_id, location_id, item_id, batch_id, stock_status,
         COALESCE(SUM(qty - consumed_qty - released_qty), 0) AS open_qty
  FROM inv_reserve
  WHERE tenant_id = $1 AND reserve_type = 'hard' AND status IN ('active', 'partial')
  GROUP BY warehouse_id, location_id, item_id, batch_id, stock_status
  HAVING COALESCE(SUM(qty - consumed_qty - released_qty), 0) <> 0
)
SELECT COUNT(*) FROM (
  SELECT COALESCE(s.reserved_qty, 0) AS a, COALESCE(r.open_qty, 0) AS e
  FROM s FULL OUTER JOIN r
    ON s.warehouse_id = r.warehouse_id AND s.location_id = r.location_id
   AND s.item_id = r.item_id AND s.batch_id = r.batch_id AND s.stock_status = r.stock_status
) t WHERE a <> e`,
		},
		{
			code: "I3",
			name: "存货成本一致 (inv_cost vs inv_ledger)",
			query: `
WITH c AS (
  SELECT scope_id, item_id, qty, amount FROM inv_cost WHERE tenant_id = $1
),
l AS (
  SELECT cost_scope_id AS scope_id, item_id,
         COALESCE(SUM(CASE WHEN direction = 'in' THEN qty ELSE -qty END), 0) AS net_qty,
         COALESCE(SUM(CASE WHEN direction = 'in' THEN amount ELSE -amount END), 0) AS net_amt
  FROM inv_ledger WHERE tenant_id = $1
  GROUP BY cost_scope_id, item_id
)
SELECT COUNT(*) FROM (
  SELECT COALESCE(c.qty, 0) AS aq, COALESCE(l.net_qty, 0) AS eq,
         COALESCE(c.amount, 0) AS aa, COALESCE(l.net_amt, 0) AS ea
  FROM c FULL OUTER JOIN l ON c.scope_id = l.scope_id AND c.item_id = l.item_id
) t WHERE aq <> eq OR aa <> ea`,
		},
		{
			code: "I4_PUR",
			name: "采购单据上下游反写一致 (PR/PO vs bill_link)",
			query: `
WITH agg AS (
  SELECT src_type, src_line_id,
         COALESCE(SUM(CASE WHEN tgt_status <> 'voided' THEN qty ELSE 0 END), 0) AS lq,
         COALESCE(SUM(CASE WHEN tgt_status = 'approved' THEN qty ELSE 0 END), 0) AS eq
  FROM bill_link WHERE tenant_id = $1 AND src_type IN ('pur_requisition', 'pur_order')
  GROUP BY src_type, src_line_id
),
lines AS (
  SELECT 'pur_requisition' AS src_type, id, linked_qty, executed_qty FROM pur_requisition_item WHERE tenant_id = $1
  UNION ALL
  SELECT 'pur_order' AS src_type, id, linked_qty, executed_qty FROM pur_order_item WHERE tenant_id = $1
)
SELECT COUNT(*) FROM lines ln
LEFT JOIN agg a ON a.src_type = ln.src_type AND a.src_line_id = ln.id
WHERE ln.linked_qty <> COALESCE(a.lq, 0) OR ln.executed_qty <> COALESCE(a.eq, 0)`,
		},
		{
			code: "I4_SAL",
			name: "销售单据上下游反写一致 (SQ/SO vs bill_link)",
			query: `
WITH agg AS (
  SELECT src_type, src_line_id,
         COALESCE(SUM(CASE WHEN tgt_status <> 'voided' THEN qty ELSE 0 END), 0) AS lq,
         COALESCE(SUM(CASE WHEN tgt_status = 'approved' THEN qty ELSE 0 END), 0) AS eq
  FROM bill_link WHERE tenant_id = $1 AND src_type IN ('sal_quotation', 'sal_order')
  GROUP BY src_type, src_line_id
),
lines AS (
  SELECT 'sal_quotation' AS src_type, id, linked_qty, executed_qty FROM sal_quotation_item WHERE tenant_id = $1
  UNION ALL
  SELECT 'sal_order' AS src_type, id, linked_qty, executed_qty FROM sal_order_item WHERE tenant_id = $1
)
SELECT COUNT(*) FROM lines ln
LEFT JOIN agg a ON a.src_type = ln.src_type AND a.src_line_id = ln.id
WHERE ln.linked_qty <> COALESCE(a.lq, 0) OR ln.executed_qty <> COALESCE(a.eq, 0)`,
		},
		{
			code: "I8_ALL",
			name: "全模块库存单据与有效流水一致 (inv/pur/sal/mfg)",
			query: `
WITH active_ldg AS (
  SELECT DISTINCT l.bill_type, l.bill_id
  FROM inv_ledger l
  WHERE l.tenant_id = $1 AND l.reversal_of IS NULL
    AND NOT EXISTS (
      SELECT 1 FROM inv_ledger r WHERE r.tenant_id = $1 AND r.reversal_of = l.id
    )
),
docs AS (
  SELECT 'inv_init' AS bt, id, doc_status FROM inv_init WHERE tenant_id = $1 AND deleted_at IS NULL
  UNION ALL SELECT 'inv_other_in', id, doc_status FROM inv_other_in WHERE tenant_id = $1 AND deleted_at IS NULL
  UNION ALL SELECT 'inv_other_out', id, doc_status FROM inv_other_out WHERE tenant_id = $1 AND deleted_at IS NULL
  UNION ALL SELECT 'inv_transfer', id, doc_status FROM inv_transfer WHERE tenant_id = $1 AND deleted_at IS NULL
  UNION ALL SELECT 'inv_count_diff', id, doc_status FROM inv_count_diff WHERE tenant_id = $1 AND deleted_at IS NULL
  UNION ALL SELECT 'pur_receipt', id, doc_status FROM pur_receipt WHERE tenant_id = $1 AND deleted_at IS NULL
  UNION ALL SELECT 'pur_return', id, doc_status FROM pur_return WHERE tenant_id = $1 AND deleted_at IS NULL
  UNION ALL SELECT 'sal_outbound', id, doc_status FROM sal_outbound WHERE tenant_id = $1 AND deleted_at IS NULL
  UNION ALL SELECT 'sal_return', id, doc_status FROM sal_return WHERE tenant_id = $1 AND deleted_at IS NULL
  UNION ALL SELECT 'mfg_pick', id, doc_status FROM mfg_pick WHERE tenant_id = $1 AND deleted_at IS NULL
  UNION ALL SELECT 'mfg_return', id, doc_status FROM mfg_return WHERE tenant_id = $1 AND deleted_at IS NULL
  UNION ALL SELECT 'mfg_receipt', id, doc_status FROM mfg_receipt WHERE tenant_id = $1 AND deleted_at IS NULL
)
SELECT COUNT(*) FROM docs d
LEFT JOIN active_ldg a ON a.bill_type = d.bt AND a.bill_id = d.id
WHERE (d.doc_status = 'approved' AND a.bill_id IS NULL)
   OR (d.doc_status IN ('draft', 'rejected', 'voided') AND a.bill_id IS NOT NULL)`,
		},
		{
			code: "I10",
			name: "应收应付余额与核销流水一致 (fin_ap/fin_ar vs fin_settle)",
			query: `
WITH st AS (
  SELECT direction, target_bill_id, COALESCE(SUM(settle_amount), 0) AS ssum
  FROM fin_settle WHERE tenant_id = $1 AND is_reversed = false
  GROUP BY direction, target_bill_id
),
bills AS (
  SELECT 'ap' AS dir, id, amount_with_tax, settled_amount, balance_amount FROM fin_ap WHERE tenant_id = $1 AND deleted_at IS NULL
  UNION ALL
  SELECT 'ar' AS dir, id, amount_with_tax, settled_amount, balance_amount FROM fin_ar WHERE tenant_id = $1 AND deleted_at IS NULL
)
SELECT COUNT(*) FROM bills b
LEFT JOIN st ON st.direction = b.dir AND st.target_bill_id = b.id
WHERE b.settled_amount <> COALESCE(st.ssum, 0)
   OR b.balance_amount <> (b.amount_with_tax - COALESCE(st.ssum, 0))`,
		},
		{
			code: "VCH_BAL",
			name: "业务凭证借贷平衡检查 (fin_voucher vs fin_voucher_item)",
			query: `
WITH vi AS (
  SELECT voucher_id, COALESCE(SUM(debit_amount), 0) AS td, COALESCE(SUM(credit_amount), 0) AS tc
  FROM fin_voucher_item WHERE tenant_id = $1
  GROUP BY voucher_id
)
SELECT COUNT(*) FROM fin_voucher v
LEFT JOIN vi ON vi.voucher_id = v.id
WHERE v.tenant_id = $1 AND v.deleted_at IS NULL
  AND (v.total_debit <> v.total_credit OR v.total_debit <> COALESCE(vi.td, 0) OR v.total_credit <> COALESCE(vi.tc, 0))`,
		},
	}

	totalDiffs := 0
	for _, c := range checks {
		var diff int
		if err := db.QueryRowContext(ctx, c.query, demoTenantID).Scan(&diff); err != nil {
			return fmt.Errorf("[%s] 查询失败: %w", c.code, err)
		}
		status := "PASS"
		if diff > 0 {
			status = "FAIL"
			totalDiffs += diff
		}
		fmt.Printf("  [%s] %-8s %-48s diff=%d\n", status, c.code, c.name, diff)
	}
	if totalDiffs > 0 {
		return fmt.Errorf("对账发现 %d 项差异", totalDiffs)
	}
	fmt.Println("✓ 演示租户全部不变式对账通过（0 差异）！")
	return nil
}

func ensureDemoAssets() error {
	assetsDir := filepath.Join("scripts", "demo_seed", "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		return err
	}
	specs := []struct {
		name   string
		bg     color.RGBA
		accent color.RGBA
	}{
		{"fg_x1_controller.png", color.RGBA{26, 54, 93, 255}, color.RGBA{56, 178, 172, 255}},
		{"fg_g2_gateway.png", color.RGBA{34, 49, 63, 255}, color.RGBA{237, 137, 54, 255}},
		{"bom_x1_v1_std.png", color.RGBA{30, 64, 175, 255}, color.RGBA{147, 197, 253, 255}},
		{"bom_x1_v2_pro.png", color.RGBA{88, 28, 135, 255}, color.RGBA{216, 180, 254, 255}},
		{"bom_x1_v1_exp.png", color.RGBA{6, 95, 70, 255}, color.RGBA{110, 231, 183, 255}},
	}
	for _, sp := range specs {
		dst := filepath.Join(assetsDir, sp.name)
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		if err := writeSchematicPNG(dst, sp.bg, sp.accent); err != nil {
			return err
		}
	}
	return nil
}

func writeSchematicPNG(path string, bg, accent color.RGBA) error {
	const w, h = 480, 320
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	grid := color.RGBA{
		R: uint8(minInt(255, int(bg.R)+18)),
		G: uint8(minInt(255, int(bg.G)+18)),
		B: uint8(minInt(255, int(bg.B)+18)),
		A: 255,
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x%24 == 0 || y%24 == 0 {
				img.SetRGBA(x, y, grid)
			} else {
				img.SetRGBA(x, y, bg)
			}
		}
	}
	// 绘制简洁工业设备/装配框图轮廓
	drawRectBorder(img, 64, 48, 416, 272, accent, 4)
	drawRectBorder(img, 96, 84, 240, 236, accent, 3)
	drawRectBorder(img, 264, 84, 384, 152, accent, 3)
	drawRectBorder(img, 264, 172, 384, 236, accent, 3)

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func drawRectBorder(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA, thick int) {
	for t := 0; t < thick; t++ {
		for x := x0 + t; x <= x1-t; x++ {
			img.SetRGBA(x, y0+t, c)
			img.SetRGBA(x, y1-t, c)
		}
		for y := y0 + t; y <= y1-t; y++ {
			img.SetRGBA(x0+t, y, c)
			img.SetRGBA(x1-t, y, c)
		}
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func copyDemoAssets() error {
	srcDir := filepath.Join("scripts", "demo_seed", "assets")
	dstDir := filepath.Join("data", "files", demoTenantID, "demo")
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if err := copyFile(filepath.Join(srcDir, e.Name()), filepath.Join(dstDir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
