# E2E Audit Checklist & Reusable Templates

Reference templates and high-yield bug probes distilled from real multi-department
ERP/SaaS automated audits.

---

## 1. 5-Layer Permission & SoD Matrix Template

Map every test account before writing test cases:

| Account | Department / Role | L1 Menu | L3 DataScope | L4 Resource Scope | L5 Field Masking | SoD Restrictions |
|---|---|---|---|---|---|---|
| `staff` | Baseline Employee | Minimal | Self only | None | All masked | Zero-403 baseline |
| `<exec_role>` | Operational Specialist | Module CRUD | Self / Dept | All / Assigned | Business price only (no cost/margin) | Cannot approve or post stock |
| `<mgr_role>` | Department Manager | Module + Approve + Analytics | Dept & below / All | All | Full prices, cost, margin | Cannot create/post warehouse docs |
| `<ops_role>` | Fulfillment / Warehouse | Stock & Shipping | All / Assigned | Specific warehouses | **All prices/costs masked** | Cannot approve commercial orders |
| `admin` | Tenant Admin | Full | All | All | Full | **Governance & fallback countersign only** |

---

## 2. High-Yield Bug Probes (Check Every Project!)

These defect patterns recur across enterprise web apps and are rarely caught by unit tests:

### Data Integrity & Security
- **Masked-Role Round-Trip Zeroing (P0)**: Role A (with price visibility) creates Order -> Role B (L5 price-masked) pushes Receipt/Outbound, saves, and posts -> Check as Role A whether unit price / net spend / revenue / gross margin got overwritten to `0.00`.
- **L4 Resource Scope Leak on Secondary Views (P0)**: Role restricted to Warehouse X passes on main Stock list, but check secondary views (Batch/Expiry Ledger, Serial Trace, Reports, Exports) for leaked Warehouse Y records.
- **Cross-Module Dropdown 403s**: Business form opened by a role lacking Master Data `*:list` permission triggers global `403` toast and empty dropdowns. Verify forms use aggregated read-only options endpoints.
- **Mandatory Conditional Validation**: Items with special tracking flags (`enable_expiry`, `enable_batch`, `enable_serial`) — try submitting with empty expiry date / batch / serial count mismatch.
- **Direct URL Unauthorized Access**: Manually navigate to a forbidden route (e.g., `/inv/opening` as a restricted keeper). Check for blank white screen or leftover invalid tab in the top tab bar.

### Workflow & State Machine
- **Withdraw vs. Reject State Confusion**: Withdrawing a pending approval should return to `draft` (editable), NOT `rejected`.
- **Create-Mode Direct Submit**: On a brand-new form, click "Submit for Approval" directly without clicking "Save Draft" first.
- **Ghost / Dead Workflow Branches**: Compare workflow gateway expressions against actual backend `FormData` variable names.
- **Async User/Dept Resolution in Approval Drawer**: Ensure detail/form viewers react to async schema changes (e.g., `FormDataView` watching schema updates rather than resolving only in `onMounted`), otherwise user/dept UUIDs render as `-` or raw UUIDs.
- **Guard Button Visibility**: When an action (e.g., Unaudit) is blocked by downstream documents, prefer disabled button + Tooltip explaining `blockedReason` over silent hiding.

### Frontend UX & Visual Polish
- **Risky Default Selections**: Check whether warehouse/category/type dropdowns accidentally default to a hazardous option (e.g., "Defective Warehouse" or wrong material warehouse).
- **Raw UUIDs & English Enums**: Inspect source-doc pills, table cells, approval drawers, and deactivated definitions for raw UUIDs (`019...`) or untranslated snake_case/UPPER_CASE codes.
- **Numeric & Sign Formatting**: Check calculated prices/averages for 6-decimal float sprawl (`884.955752` -> cap at 2–4 decimals) and negative return/deduction rows for double minus signs (`-¥-281.88`).
- **1440px Mainstream Viewport Clipping**: Inspect dense tables at `~1440px` width to verify right-fixed action columns do not overlap adjacent numeric/status columns.
- **Dialog / Drawer Overflow**: Check wide input grids (e.g., 10-sample QC tables), narrow form labels (wrapping Chinese labels), and 2-column drawers with date pickers.
- **Logout Race & Captcha Flash**: Click Logout while requests are in-flight -> watch for transient `401` toasts, Vue unmount errors, or brief captcha flash before tenant config loads.
- **`keep-alive` Stale Tabs**: Post a child document in Tab B, switch back to already-open Parent Document in Tab A, and verify whether quantities/statuses refresh.

---

## 3. Report & Backlog Structure Template

### Test Report (`docs/<name>-测试报告-YYYYMMDD.md`)
1. **Executive Summary & Multi-Dimension Scorecard** (Data Invariants, Workflows, SoD/Masking, Permissions, UX).
2. **Pre-Test Code/Config Cleanup Log** (`G-01 .. G-0N`).
3. **Batch Execution Ledger** (Batch, Scope, Roles, Real Document Nos, Status).
4. **Prioritized Findings Table** (P0 / P1 / P2 with Role, Path, Evidence, Root Cause, Fix).
5. **Regression Verification Matrix** (Issue ID, Verification Role, Concrete Evidence, PASS/FAIL).

### Backlog & Decision Doc (`plan/<name>-待确认与后续优化清单.md`)
1. **Decision Needed (Business Sign-Off)**: Concrete evidence + Option A (Recommended) vs. Option B.
2. **Deferred P1 / P2 Backlog**: Scoped, actionable items with explicit flags when touching protected core/base directories.
