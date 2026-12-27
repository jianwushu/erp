---
name: role-based-e2e-audit
description: >-
  Conduct deep, multi-role end-to-end automated browser testing and UX/permission
  audits for business web applications (ERP, SaaS, CRM, OA, admin systems).
  Use when the user asks to design E2E test cases, run automated browser tests
  across real department roles (not just admin), discover functional/permission/UX
  bugs, verify bug fixes via regression, or generate structured QA/backlog reports.
---

# Role-Based E2E Business Audit & Automated Testing

A battle-tested methodology for testing real-world multi-department web applications
beyond "happy-path smoke testing". Designed to uncover high-impact data integrity,
permission-isolation, segregation-of-duties (SoD), and UX defects before release.

## Core Principles

1. **No Admin for Daily Operations**: Never use `admin` to create routine business
   records. Map every workflow step to the real operational role (requester,
   specialist, manager, warehouse/fulfillment, minimal-privilege baseline). Reserve
   `admin` strictly for governance checks, fallback/threshold countersigning, and
   reconciliation/audit runs.
2. **Real Domain Causality**: Respect physical and accounting order (e.g., buy raw
   materials -> manufacture/process -> fulfill/sell -> reconcile). Reject unrealistic
   shortcuts.
3. **Zero-Delete Data Hygiene**: Never delete pre-existing seed/production-like data.
   Tag all newly created test records with a recognizable marker (e.g., `[AUTO-E2E]`)
   in remarks/titles for easy traceability.
4. **Probe for Bugs, Don't Just Click Through**: Actively test negative cases,
   boundary conditions, permission leaks, masked-field round-trips, and viewport
   layout at mainstream desktop widths (`1440px` / `1442px`).

---

## 5-Phase Execution Workflow

### Phase 1: Code-vs-Seed Pre-Audit (Before Opening Browser)

Before writing test cases or clicking UI, cross-check source code, routes, RBAC
seeds, workflow definitions, and module READMEs to surface "ghost" or drifted items:

1. **Roles & Permissions**: List all seeded non-admin roles and build a 5-layer
   access matrix (L1 Menu, L2 Action/API, L3 Row/DataScope, L4 Resource/Warehouse
   Scope, L5 Field Masking).
2. **Workflow & Config Drift**: Check workflow definitions and condition expressions
   against actual backend variables. Flag dead branches, unhooked ghost workflows,
   or asymmetric capabilities across sibling modules.
3. **Auth & Captcha Friction**: If testing locally and image captcha blocks
   automation, verify whether tenant/dev config supports disabling captcha for the
   test session rather than hardcoding bypasses.

### Phase 2: Author Structured Test Plan in Project `tests/`

Write the complete test plan to the workspace (e.g., `tests/E2E_自动化测试用例.md`)
**before** execution, organized into:

- **Baseline & Governance**: Minimal-privilege zero-403 sweep (`staff`), system
  config inspection, logout/session-switch hygiene.
- **End-to-End Business Batches**: Chained multi-role handoffs including abnormal
  workflow branches (draft edit, withdraw, reject & resubmit, delegate, self-approval
  prevention, threshold countersign).
- **Negative & Security Probes**: Unauthorized direct URL access, cross-scope
  ledger/trace queries, masked-role save/post round-trip, over-delivery/over-receipt
  tolerance blocks, frozen-stock/downstream-guard blocks.
- **UX & Visual Probes**: Default-selected form options, decimal precision, raw
  UUID/enum leaks, `keep-alive` cross-tab refresh, 1440px fixed-column clipping.

See [Checklist & Templates](./references/checklist-and-templates.md) for reusable
tables and high-yield bug probes.

### Phase 3: Batched Browser Execution

Run tests in logical batches (e.g., Baseline -> Upstream -> Midstream -> Downstream
-> Inventory/Ops -> Reconciliation), delegating live browser interaction to the
`browser` subagent with clear per-batch completion criteria:

- **Monitor Network & Console Continuously**: Record every unexpected `401`/`403`/`500`
  response, unhandled promise rejection (e.g., dialog cancel), and framework error
  (e.g., Vue `deactivate is not a function`).
- **Verify Masked-Field Persistence**: Whenever a field-masked role (e.g., warehouse
  staff without price visibility) edits, saves, or posts a document derived from an
  upstream priced document, switch back to a privileged manager role and inspect the
  saved prices, totals, and analytics reports to confirm **prices were NOT overwritten
  with `0.00`**.
- **Verify Cross-Tab & Post-Action Consistency**: Keep related list/detail tabs open
  while posting downstream documents, then switch back to verify whether data updates
  or goes stale.
- **Run System Invariants at the End**: Execute the application's reconciliation /
  integrity check (if available) after all batches complete and record the exact
  pass rate and diff count.

### Phase 4: Triage, Fix & Regression Verification

> **Scope Guardrail**: If the user only requested an audit, test run, or report,
> stop after triaging and delivering the findings (Phase 5) without modifying
> application code. Only proceed to code fixes and regression verification when
> the user explicitly asks to fix issues or approves the triage plan.

Classify every discovered issue into four buckets:

| Bucket | Criteria | Action |
|---|---|---|
| **P0 (Blocker)** | Data corruption, price zeroing, permission bypass (L3/L4), missing mandatory validation, broken core field mapping | Fix immediately before sign-off |
| **P1 (High)** | Broken workflow actions, misleading status/badges, risky default selections, missing expected controls, auth/route races | Fix in primary stabilization pass |
| **P2 (Polish)** | 1440px table column clipping, excessive decimals (6+ digits), raw enum/UUID labels, narrow dialog labels | Batch polish pass |
| **Decision Needed** | Ambiguous business rules (e.g., statistical口径, feature keep/drop, filter vs. warning) | Document options (A/B) and ask user; never guess |

After fixing code:
1. Run full backend build/vet/tests and frontend typecheck/build.
2. Re-run targeted browser regression **with the exact triggering role** for every
   fixed P0/P1 item, verifying both UI display and backend persisted values.

### Phase 5: Deliverables & Backlog Handoff

Produce two concise Markdown documents in the project:
1. **Test & Optimization Report** (`docs/<project>-多部门协作测试报告-YYYYMMDD.md`):
   Scorecard, batch execution ledger with real document numbers, P0/P1/P2 findings
   with root causes, and regression results.
2. **Decision & Backlog Checklist** (`plan/<project>-待确认与后续优化清单.md`):
   Unresolved business decisions (with recommended options) and deferred P1/P2
   backlog items so future sessions can resume cleanly.
