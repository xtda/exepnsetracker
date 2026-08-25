# Dulce Control

A small, self-hosted bilingual bakery operations app for customers, orders, sales, expenses, ingredient price history, recipes, and production costing. It uses Go, Chi, Bun, SQLite, templ, HTMX, and Chart.js. Supported spreadsheet files can be uploaded through a review-first initial import; the application never edits or synchronizes with them.

## Run locally

Requirements: Go 1.26 or newer.

```sh
cp .env.example .env
make generate
make test
make run
```

Environment variables from `.env` must be exported by your shell; the binary intentionally does not add another dotenv dependency. The defaults run at [http://localhost:8080](http://localhost:8080), create `data/dulce-control.db`, and apply embedded migrations on startup. Open `/setup` to create the first owner.

For a native development fixture with an intermediate ganache preparation, ingredient histories, packaging, oven power, and a published cake cost version, run `make seed` against an empty catalog. It is encoded in Go and does not access either workbook.

Useful commands:

```sh
make format
make vet
make build
make backup
go run ./cmd/admin verify --source backups/dulce-control-YYYYMMDD-HHMMSS.db
go run ./cmd/admin restore --source backups/dulce-control-YYYYMMDD-HHMMSS.db --destination data/restored.db --verify
```

## How historical costing works

- Ingredient prices and production-resource rates are append-only, effective-dated histories.
- Product previews dynamically calculate the cost at a selected date.
- Publishing a product version freezes its batch cost, unit cost, sale price, and component sources.
- Creating an order selects the version effective on the order date and copies the product name, price, cost, and component breakdown into immutable order-item snapshots.
- Customers are reusable records selected on new orders. Each order also freezes the customer's name and phone so later contact edits do not rewrite historical orders.
- Later ingredient or utility price changes affect current previews and future versions, never saved orders.
- A recipe ingredient or production resource can optionally override its historical unit cost/rate for one product—for example, a higher gas rate for a hotter bake. Blank fields use effective history; override changes affect only previews and future published versions.
- Product setup is intentionally small: name, type, and target markup. New products use one implicit unit; labor, packaging, utilities, and similar costs belong in configurable production costs.
- Explicit corrections supersede an erroneous history row while retaining the original for audit.

Actual expenses are recorded separately from allocated standard product costs. The dashboard therefore keeps product margin, cash movement, and the workbook-compatible sales-minus-incurred-expenses view distinct.

Orders use a two-step workflow: every new order starts `in_progress`, and completing it automatically marks its payment status as paid. There are no manual payment amounts, deposits, refunds, or payment-history forms.

Orders and customers can be permanently deleted from their detail pages. Ingredients and production costs can also be deleted when they are not referenced by recipes, published cost versions, or historical orders; otherwise the app explains which historical-safety rule blocks the deletion.

## Security and operations

All business routes require an owner session and CSRF token. Passwords use Argon2id, raw session tokens are never stored, login attempts are rate-limited, and responses include a restrictive CSP and other security headers. Set `COOKIE_SECURE=true` behind HTTPS.

See [docs/deployment.md](docs/deployment.md) for container/systemd deployment, daily backups, and a verified restore drill. SQLite requires exactly one application instance.

## Project layout

- `cmd/server`: HTTP application.
- `cmd/admin`: verified backup and restore commands.
- `internal/catalog` and `internal/costing`: business rules and deterministic costing.
- `internal/repository`: Bun repositories and reporting queries.
- `internal/database/migrations`: embedded Goose schema.
- `internal/web`: Chi handlers, templ pages, local HTMX/Chart.js, and CSS.
- `docs/implementation-plan.md`: full product and delivery plan.
