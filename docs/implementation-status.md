# Implementation completion status

The implementation plan is complete for the self-hosted MVP. Both spreadsheet files remain untouched. A user can now upload either supported layout for a staged, one-time migration; the application never edits or synchronizes with the source file.

## Milestone completion

| Milestone | Status | Evidence |
| --- | --- | --- |
| 0. Foundation | Complete | Go/Chi/Bun/SQLite entry point, embedded Goose migration, templ shell, vendored HTMX/Chart.js, responsive CSS, `Makefile`, CI, live/ready health checks. |
| 1. Catalog and costing | Complete | Effective ingredient/rate histories and corrections, normalized price-change chart/report, impacted-product comparison, recursive preparations, cycle/unit validation, labor/resources, dependency display/export, product version publication and corrections. |
| 2. Orders and customers | Complete | Reusable customer catalog, existing-or-inline-new customer selection, filterable create/edit/detail/delete flow, unlimited add/remove product rows, effective-version lookup by order date, frozen customer/product/price/cost/component snapshots, below-cost warning, server preview route. |
| 3. Simple completion and payment state | Complete | New orders start in progress; one completion action marks the order completed and payment paid without amounts, deposits, refunds, balances, or payment history. |
| 4. Expenses | Complete | Period/category filtering, totals, streamlined create/edit/void fields, full-business-use defaults, paid/incurred dates, and configurable category order/availability; resource/order linking is intentionally absent from recording. |
| 5. Dashboard | Complete | Monthly KPIs, 12-month margin and cash charts, category totals, standard-versus-actual reconciliation, unpaid expenses, recent orders, separate workbook-compatible sales-minus-incurred-expenses result. |
| 6. Exports and reference reconciliation | Complete | UTF-8 CSVs for orders with derived payment state, lines, expenses, ingredient history/deltas, product versions/components, resource rates, and preparation dependencies; native Go reference fixture and reconciliation tests. |
| 7. Security | Complete | Owner setup/login/logout, Argon2id, hashed session tokens, expiry, login throttling, CSRF, secure-cookie option, CSP/security headers, structured request logging. |
| 8. Backup and deployment | Complete | Live `VACUUM INTO` backup with integrity verification and retention, verified restore command/test, Docker/Compose/Caddy/systemd/timer definitions, persistent volumes, recovery runbook. |
| 9. Workbook migration | Complete | 10 MB `.xlsx` upload limit, simplified/history layout detection, review counts and warnings, clean-database guard, SHA-256 duplicate protection, atomic commit, source-to-entity audit links, and import history UI. |
| 10. Bilingual interface | Complete | Per-user Spanish/English preference, persistent locale cookie, compact sidebar switch, translated navigation/forms/reports/import flow, localized dates/COP separators, and English login continuity. |
| 11. Form simplification | Complete | Lean expense entry, expandable order items with no fixed row count, and repeatable product additional-cost rows backed by configurable production resources. |
| 12. Customer catalog | Complete | Dedicated customer records with search/edit/archive screens, existing-or-new selection during order creation, migration/import deduplication, and immutable name/phone snapshots on historical orders. |
| 13. Controlled deletion | Complete | Confirmed deletion for orders, customers, ingredients, and production costs; atomic order cleanup; dependency guards protect recipes and historical cost snapshots. |
| 14. Two-state order workflow | Complete | Migration maps legacy open states to in progress, retains old cancellations read-only, records completion timestamps, removes manual payment UI/routes/export, and derives paid state from completion. |
| 15. Product-specific cost overrides | Complete | Optional ingredient unit-cost and production-resource rate overrides are stored per product, use historical catalog values when blank, flow into previews and future version snapshots, and never rewrite historical orders; the business-wide default hourly-rate setting is removed. |
| 16. Simplified product definition | Complete | Product create/edit now contains only name, type, markup, and active state. New products use one implicit unit; direct labor is modeled only through production costs. Legacy/imported yield columns remain internal compatibility data and historical versions/orders stay immutable. |

## Validation evidence

- `templ generate` succeeds and generated sources are current.
- `go test ./...` passes, including migrated SQLite repository, historical snapshots, corrections, preparation materialization, cash-date separation, HTTP authentication/CSRF/HTMX, formatting, and backup/restore tests.
- `go vet ./...` passes.
- `go build ./cmd/server ./cmd/admin ./cmd/seed` passes.
- A reference fixture was created without either workbook and produced a published cake unit cost with ingredient, preparation, labor, packaging, and oven-power components.
- A live ingredient change from COP 6.00/g to COP 7.50/g displayed `+1.50 (+25.0%)` and a downstream cake cost change of COP 94 (1.2%).
- Desktop and 390px browser checks passed; the mobile navigation opens and wide tables scroll inside their containers.
- A backup was created while the server was running, verified, restored to a fresh database path, and verified again.
- Both supplied workbook layouts passed parser and transactional commit smoke tests. The history-enabled workbook detected 44 ingredient prices, 12 products, 56 recipe lines, 11 production-cost resources, and 12 product versions; the simplified workbook also imported 8 orders and 10 expenses.

Owner deployment inputs still required are operational values, not unfinished software: production hostname/TLS, actual utility business-use percentages and capacities, and an encrypted off-host backup destination.
