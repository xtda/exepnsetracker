# Repostería Business Tracker — Implementation Plan

## 1. Product summary

Build a small, responsive bilingual Spanish/English web application that replaces the current Excel workbook used to manage a Colombian bakery. The application should make daily order and expense entry faster while preserving the workbook's useful costing chain:

`ingredients + production resources → recipes → product cost → order profitability → monthly dashboard`

The first release is a single-business, owner-operated application. It is a modular Go monolith, deployed as one process with one SQLite database and server-rendered HTML enhanced with HTMX.

### Primary users

- The bakery owner, who manages products, pricing, orders, customers, and expenses.
- Optionally, one or two trusted staff members using the same business account in a later release.

### Product outcomes

- Enter a new order in under one minute.
- Immediately know what each order is worth, what it costs, and whether it is still in progress or completed and paid.
- Record a business expense in under thirty seconds.
- See reliable monthly sales, cost, expense, profit, and margin figures.
- Change ingredient prices without rewriting the profitability history of old orders.
- See how ingredient prices increased or decreased over time and which product costs were affected.
- Allocate packaging, water, power, and other production costs without double-counting their cash expenses.
- Preserve effective-dated product cost and selling-price history and use the correct historical version for each order.
- Cost intermediate preparations such as creams, fillings, jams, and prepared cake components that feed other recipes.
- Migrate an existing supported workbook through a review-first, one-time import while keeping normal operation fully database-native.

## 2. MVP scope

### Included

1. Dashboard with monthly KPIs and a 12-month performance view.
2. Reusable customers plus orders with existing-or-inline-new customer selection, an unlimited add/remove product-row control, quantities, delivery information, and notes.
3. A two-state order workflow: new orders start in progress; completing an order also marks its payment paid without recording payment amounts.
4. Expense records and configurable expense categories.
5. Ingredients with effective-dated package-price history, units, suppliers, and price-change reporting.
6. Multi-level recipes containing purchased ingredients or intermediate preparations, with cycle prevention and measurable batch output.
7. Effective-dated production resources for packaging, water, power, and other overhead, allocated by unit, batch, production time, or equipment time.
8. Sellable products and non-sellable preparations with an implicit single unit, resource usage, markup, price, and computed margin.
9. Effective-dated product cost/price versions plus historical price and component-level cost snapshots on order items.
10. Separate product-profitability and cash-movement reporting.
11. Per-user Spanish/English interface preference and COP amounts.
12. Authentication for one owner account.
13. CSV exports and restorable SQLite backups.
14. Review-first `.xlsx` import for the supplied simplified and history-enabled workbook layouts.
15. Confirmed permanent deletion for orders and unused customer/catalog records, with dependency guards protecting recipes and historical costs.

### Explicitly deferred

- Inventory quantities, stock movements, and purchasing forecasts.
- Electronic invoicing or DIAN integrations.
- Tax filing and formal accounting reports.
- WhatsApp, email, or SMS automation.
- Customer portal or online storefront.
- Calendar synchronization.
- Multiple businesses or SaaS tenancy.
- Complex permissions and staff roles.
- Native mobile applications.
- Offline-first browser synchronization.
- Ongoing workbook synchronization, formula round-tripping, or a runtime dependency after an import is committed.

These features should not influence the MVP schema beyond using durable identifiers and clean domain boundaries.

## 3. Technical decisions

| Area | Decision | Reason |
| --- | --- | --- |
| Language | Go | Simple deployment, strong standard library, good fit for server-rendered CRUD. |
| HTTP router | Chi | Lightweight, idiomatic `net/http` routing and middleware. |
| Database access | Bun ORM | SQL-oriented queries, relations where useful, SQLite now and PostgreSQL escape hatch later. |
| Database | SQLite in WAL mode | Appropriate for a single business and small number of concurrent users. |
| Templates | templ | Typed, composable Go-generated HTML components. |
| Browser interactions | HTMX 2.x | Forms and page fragments without a client-side application state layer. |
| Charts | Chart.js island | Small, isolated JavaScript requirement for responsive charts. |
| Styling | Repository-owned CSS | Avoid a frontend build tool during the MVP; use CSS custom properties and components. |
| Migrations | Goose with embedded SQL migrations | Versioned, reviewable schema changes included in the binary. |
| IDs | SQLite integer primary keys internally | Simple and efficient. Public IDs are unnecessary for the private MVP. |
| Money | Integer COP values | Avoid floating-point errors. Field names use `_cop`, not `_cents`. |
| Percentages | Integer basis points | Exact storage; `3980` represents `39.80%`. |
| Dates | UTC timestamps plus business date fields | Audit timestamps remain unambiguous; delivery and accounting dates retain local meaning. |
| Cost reporting | Separate standard product cost from actual cash expenses | Prevent ingredient, packaging, and utility costs from being subtracted twice. |

### SQLite runtime settings

Apply these settings when opening each database connection:

```sql
PRAGMA foreign_keys = ON;
PRAGMA journal_mode = WAL;
PRAGMA busy_timeout = 5000;
PRAGMA synchronous = NORMAL;
```

Limit the connection pool to a small number of connections and serialize transactions that update several related financial records.

## 4. Business definitions

These definitions must be written once in the domain layer and used consistently by the UI, reports, exports, and tests.

### Order states

- `in_progress` — En proceso; this is the automatic state for every new order and its payment is pending.
- `completed` — Completado; completing the order also marks payment paid and records `completed_at`.

Legacy quote and confirmed rows migrate to `in_progress`. Existing/imported cancelled orders remain readable for historical accuracy, but the active workflow does not create new cancellations. The application does not collect payment amounts, methods, deposits, refunds, or balance adjustments.

### Money and rounding

- Persist all COP amounts as integers.
- Round calculated unit and batch costs to the nearest COP at a clearly defined boundary.
- Use unrounded rational/decimal intermediates during cost calculations where practical, then round the final stored snapshot.
- Display amounts as `COP 814.000` in Spanish locale.
- Reject negative money amounts.

### Product costing

```text
ingredient_unit_cost
  = effective_ingredient_package_cost / effective_package_quantity

recipe_batch_cost
  = sum(recipe_item_quantity × ingredient_unit_cost)

production_resource_cost_per_batch
  = sum(resource_usage_quantity × effective_resource_rate)

product_batch_cost
  = recipe_batch_cost
    + production_resource_cost_per_batch

cost_per_sale_unit
  = product_batch_cost for newly created products

cost_per_output_unit
  = product_batch_cost for newly created preparations

suggested_price_per_sale_unit
  = cost_per_sale_unit × (1 + target_markup)

unit_profit
  = actual_sale_price_per_unit - cost_per_sale_unit

margin
  = unit_profit / actual_sale_price_per_unit
```

For products that are not sold directly, suggested price, profit, and margin are null. Newly created products use one implicit sale unit and newly created preparations use one implicit output unit, so users do not configure batch yields or output units. Imported legacy products retain their prior yield values internally so existing preparation relationships, published versions, and order history continue to reconcile; these compatibility values are not editable in the interface.

Recipes may contain either purchased ingredients or other preparation products. The costing service resolves preparation cost recursively using the effective product-cost version for the costing date. It must reject direct or indirect recipe cycles and report a readable dependency path. Sellable products may use preparations; preparation products do not require a selling price.

Markup and margin are not interchangeable. The UI must label each one correctly.

Ingredient pricing is effective-dated. For a cost preview or a new order, the costing service selects the most recent non-superseded ingredient price whose `effective_from` is on or before the costing date. Every order item then stores the resulting unit-cost snapshot. Adding a later ingredient price changes current product previews and future orders, but never recalculates an existing order.

Every ingredient price change must also expose both absolute and percentage movement:

```text
package_cost_change_cop
  = new_package_cost - previous_package_cost

package_cost_change_percent
  = package_cost_change_cop / previous_package_cost

unit_cost_change
  = new_unit_cost - previous_unit_cost
```

When no previous price exists, label the row as the baseline rather than reporting a change. When the previous cost is zero, report the absolute change but display percentage change as unavailable to avoid division by zero. If the package quantity changes, comparisons should emphasize normalized unit cost rather than package price. Product-impact analysis recalculates the current recipe once with the previous effective ingredient price and once with the new price, holding all other ingredient prices constant.

### Production resources and overhead allocation

Production resources cover costs that are not recipe ingredients:

- **Direct packaging:** cake boxes, bases, cupcake liners, labels, and bags. Allocate by unit or batch.
- **Variable production overhead:** oven electricity/gas, water, and indirect consumables. Allocate by actual usage drivers such as oven minutes, production minutes, or batches.
- **Fixed production overhead:** equipment depreciation, maintenance, and the production-related share of facilities. Allocate using normal capacity, not an unusually quiet month's production.
- **Order-specific costs:** delivery or special outsourced work. Link to an order instead of spreading across unrelated products.
- **Operating expenses:** advertising, accounting, general software, and other costs not required to produce the product. Do not include these in product production cost.

Each production resource has an allocation basis and effective-dated rate. Examples:

```text
electricity_rate_per_oven_minute
  = production_share_of_electricity_cost / normal_oven_minutes

water_rate_per_batch
  = production_share_of_water_cost / normal_batches

packaging_rate_per_unit
  = package_purchase_cost / usable_package_units
```

For a home-based business, `production_share_of_cost` may apply an explicit business-use percentage. The UI must label this as a management estimate, retain the supporting period and notes, and require confirmation before creating a new rate. Recording an expense never changes a production-resource rate automatically.

Use the simplest rational driver that reflects consumption. Do not create false precision: water may reasonably be allocated per batch while oven power may use oven minutes. The costing model is informed by the production-overhead principles in [IAS 2 Inventories](https://www.ifrs.org/issued-standards/list-of-standards/ias-2-inventories/), but the application does not claim to produce formal accounting or tax statements.

### Product cost and selling-price history

Each product has append-only effective-dated versions containing its published standard unit cost and, for sellable products, selling price. A new version is proposed whenever an effective ingredient price, preparation cost, production-resource rate, recipe, markup, or selling price changes. Labor is configured as a production resource rather than product-level minutes and hourly rate.

Current product previews update immediately from effective inputs, but an affected product version must be published or automatically materialized transactionally before it is used for a new order. Orders select the latest non-superseded product version effective on the order date, then copy its sale-unit cost, price, and component breakdown into immutable order snapshots. Backdated orders therefore use the version that was effective on that date rather than today's cost or price.

### Order totals and profitability

```text
items_subtotal = sum(quantity × captured_unit_price)
order_total = items_subtotal + delivery_fee
product_cost = sum(quantity × captured_unit_cost)
estimated_production_margin = items_subtotal - product_cost
```

Payment state is derived only from order state: `in_progress = pending`, `completed = paid`.

Delivery is reported separately from product profitability. The order stores delivery revenue; an actual courier payment is recorded as an expense in the `Entregas` category. This prevents a quoted delivery fee from being mistaken for the actual delivery cost.

### Dashboard definitions

- **Ventas realizadas:** item subtotal plus delivery fee for completed, non-cancelled orders in the selected period.
- **Costo estándar de producción:** captured ingredients, direct labor, packaging, and allocated production overhead for completed order items in the selected period.
- **Margen de producción estimado:** product sales excluding delivery revenue, minus captured standard production cost. This is a pricing and product-performance measure, not formal accounting profit.
- **Ventas completadas:** complete order totals whose `completed_at` falls in the selected period.
- **Gastos pagados:** all non-voided business expenses whose `paid_on` date falls in the selected period, including ingredient and packaging purchases and utility bills.
- **Flujo neto del período:** completed order totals minus actual business expenses paid. This is a simplified operational cash proxy and must not subtract standard product costs again.
- **Vista compatible con el libro:** for continuity, reproduce the workbook's selected-month figures using all non-cancelled orders by order date: sales, historical estimated product cost, incurred expenses, pending balance, order count, average order value, and estimated margin.
- **Resultado ventas vs gastos:** non-cancelled order-date sales minus business expenses incurred in the period. This reproduces the updated workbook's `Resultado neto` formula, but must be relabeled as a simple operational comparison rather than cash flow or accounting profit; historical estimated product cost is displayed separately and is not subtracted in this figure.
- **Variación de costos de producción:** actual production-related cash expenses versus standard production costs allocated to completed orders, shown as a reconciliation aid rather than added to either headline result.
- **Pedidos en proceso:** total value of orders that have not yet been completed.
- **Valor promedio por pedido:** realized sales divided by completed order count.
- **Margen de producción %:** estimated production margin divided by product sales excluding delivery revenue.

The dashboard must present `Rentabilidad de productos`, `Movimiento de efectivo`, and the optional workbook-compatible `Ventas vs gastos` view as separate sections. It must never calculate `sales - standard product costs - all cash expenses`, because ingredient purchases, packaging purchases, and production utilities may already be represented in the standard cost snapshots. Without inventory consumption and accrual accounting, do not label any view `Ganancia neta` or `Utilidad contable`.

## 5. Data model

Every mutable business table includes `created_at` and `updated_at`. Important financial tables should not use hard deletes from the UI.

### `users`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | |
| `email` | TEXT UNIQUE | Normalized lowercase. |
| `name` | TEXT | Display name. |
| `password_hash` | TEXT | Argon2id hash. |
| `active` | BOOLEAN | |
| `last_login_at` | DATETIME NULL | |

### `sessions`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | TEXT PK | Random opaque token hash or identifier. |
| `user_id` | INTEGER FK | Cascade on user deletion only through administrative tooling. |
| `expires_at` | DATETIME | |
| `created_at` | DATETIME | |

### `settings`

Use one row for the MVP business.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | Always `1` initially. |
| `business_name` | TEXT | |
| `currency_code` | TEXT | Default `COP`. |
| `timezone` | TEXT | Default `America/Bogota`. |

### `ingredients`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | |
| `name` | TEXT UNIQUE | Case-insensitive uniqueness. |
| `category` | TEXT | Start as text; categories can be normalized later. |
| `canonical_unit` | TEXT | `g`, `ml`, or `unit`; recipe quantities use this unit. |
| `active` | BOOLEAN | Archived ingredients remain available to history. |

Current ingredient pricing is derived from the latest effective row in `ingredient_price_history`; it is not duplicated as mutable cost fields on `ingredients`.

### `ingredient_price_history`

Each row represents a price that became effective on a given business date. Rows are append-only through normal application workflows; a correction creates a replacement/correction record rather than rewriting history after the price has been used by an order.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | |
| `ingredient_id` | INTEGER FK | Restrict ingredient deletion. |
| `package_quantity` | DECIMAL/TEXT-backed decimal | Must be greater than zero. |
| `package_unit` | TEXT | May accept `kg`, `g`, `l`, `ml`, or `unit` when conversion to the canonical unit is defined. |
| `normalized_quantity` | DECIMAL/TEXT-backed decimal | Quantity expressed in the ingredient's canonical unit. |
| `package_cost_cop` | INTEGER | Must be greater than or equal to zero. |
| `normalized_unit_cost` | DECIMAL/TEXT-backed decimal | Derived package cost per canonical unit, stored with sufficient precision. |
| `supplier` | TEXT NULL | Supplier associated with this observed price. |
| `effective_from` | DATE | Business-local effective date. |
| `notes` | TEXT NULL | Optional reason/source, such as package-size change. |
| `supersedes_price_id` | INTEGER FK NULL | Links an explicit correction to the row it replaces. |
| `superseded_at` | DATETIME NULL | Lifecycle marker set only when an explicit correction replaces this row. |

Enforce one non-superseded row for each `ingredient_id` plus `effective_from`, using a partial unique index. A correction transaction marks the prior row as superseded and appends its replacement. If two prices are captured on the same date, require the user to correct or explicitly supersede the earlier entry rather than depending on insertion order.

Do not automatically convert between incompatible units. Supported conversions in the MVP are `kg ↔ g` and `l ↔ ml`; counts remain `unit`. A recipe ingredient always uses its ingredient's canonical unit.

### `production_resources`

Defines a non-ingredient production cost and how products consume it.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | |
| `name` | TEXT UNIQUE | Examples: cake box, oven power, production water. |
| `concept_code` | TEXT | Grouping such as `release_agent`, `power`, `water`, `gas`, `direct_labor`, `packaging`, `transport`, or `other`. |
| `cost_type` | TEXT | `direct_packaging`, `direct_labor`, `variable_overhead`, or `fixed_overhead`. |
| `allocation_basis` | TEXT | `unit`, `batch`, `production_minute`, or `equipment_minute`. |
| `equipment_name` | TEXT NULL | Required only when the basis is equipment time. |
| `active` | BOOLEAN | Archived resources remain available to snapshots/history. |

### `production_resource_rate_history`

Stores effective-dated standard rates. Rates are append-only through normal workflows and use the same explicit correction/superseding pattern as ingredient prices.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | |
| `production_resource_id` | INTEGER FK | |
| `rate_cop_per_basis_unit` | DECIMAL/TEXT-backed decimal | Standard COP rate for one allocation-basis unit. |
| `effective_from` | DATE | Business-local date. |
| `source_period_start` | DATE NULL | Period of bills/purchases supporting the estimate. |
| `source_period_end` | DATE NULL | |
| `source_cost_cop` | INTEGER NULL | Actual cost used to derive the rate. |
| `business_use_bps` | INTEGER | Defaults to `10000`; allows a documented business-use estimate. |
| `normal_capacity_quantity` | DECIMAL NULL | Normal batches/minutes/units used as the denominator. |
| `notes` | TEXT NULL | Assumption and evidence description. |
| `supersedes_rate_id` | INTEGER FK NULL | Explicit correction chain. |
| `superseded_at` | DATETIME NULL | Excluded from effective-rate lookup. |

When `source_cost_cop` and `normal_capacity_quantity` are supplied, the server derives `rate = source_cost × business_use_bps / 10000 / normal_capacity_quantity` rather than trusting a client-calculated value. Packaging rates may instead come from a package cost divided by usable units and should document that calculation in the rate record.

### `product_resource_usage`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | |
| `product_id` | INTEGER FK | Unique with `production_resource_id`. |
| `production_resource_id` | INTEGER FK | |
| `quantity_per_batch` | DECIMAL/TEXT-backed decimal | Allocation-basis quantity used for one product batch. For one package per sold unit, this equals the product's batch yield. |
| `rate_override_cop_per_basis_unit` | DECIMAL/TEXT-backed decimal NULL | Optional product-specific rate. When blank, costing uses the effective historical resource rate; when set, it changes this product's preview and future published versions only. |

### `products`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | |
| `name` | TEXT UNIQUE | |
| `product_type` | TEXT | `sellable` or `preparation`. |
| `sale_units_per_batch` | DECIMAL/TEXT-backed decimal NULL | Compatibility-only for imported/legacy products; new sellable products use `1`. Not user-editable. |
| `output_quantity_per_batch` | DECIMAL/TEXT-backed decimal NULL | Compatibility-only for imported/legacy preparations; new preparations use `1`. Not user-editable. |
| `output_unit` | TEXT NULL | Compatibility-only for imported/legacy preparations; new preparations use `unit`. Not user-editable. |
| `yield_is_provisional` | BOOLEAN | Legacy compatibility column; no longer used or displayed. |
| `labor_minutes_per_batch` | INTEGER | Legacy compatibility column; ignored by costing. |
| `hourly_rate_cop` | INTEGER | Legacy compatibility column; ignored by costing. |
| `target_markup_bps` | INTEGER | |
| `active` | BOOLEAN | |

Packaging, labor, and other non-ingredient production costs are expressed through `product_resource_usage`, not opaque editable totals on the product. There is no business-wide or product-level hourly-rate setting; direct labor is a production resource with an effective-dated rate. Current cost and selling price are derived from the latest active `product_cost_price_history` version; preparation products may have no selling price. Dynamic previews remain calculated by the costing service.

### `recipe_components`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | |
| `product_id` | INTEGER FK | Product whose batch recipe is being defined. |
| `ingredient_id` | INTEGER FK NULL | Purchased ingredient component. |
| `preparation_product_id` | INTEGER FK NULL | Intermediate preparation component. |
| `quantity_per_batch` | DECIMAL/TEXT-backed decimal | Quantity consumed for one product batch. |
| `unit` | TEXT | Must match the ingredient canonical unit or preparation output unit. |
| `unit_cost_override_cop` | DECIMAL/TEXT-backed decimal NULL | Optional purchased-ingredient unit cost for this product. Blank uses the ingredient price effective on the calculation date. It is not allowed on preparation components. |

Exactly one of `ingredient_id` or `preparation_product_id` must be present. Enforce uniqueness for each component within a product and reject self-reference or any dependency that would create a recipe cycle.

Product-specific overrides do not edit ingredient or production-rate history. The calculator still resolves the effective source history row for traceability, substitutes the override for that product's calculation, and freezes the resulting component amount and source ID when a version is published. Editing or clearing an override therefore affects only dynamic previews and future versions; existing product versions and order snapshots remain unchanged.

### `product_cost_price_history`

Append-only published versions corresponding to the updated workbook's `Historial de Productos` sheet.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | |
| `product_id` | INTEGER FK | |
| `effective_from` | DATE | Business-local effective date. |
| `sale_units_per_batch_snapshot` | DECIMAL/TEXT-backed decimal NULL | |
| `output_quantity_per_batch_snapshot` | DECIMAL/TEXT-backed decimal NULL | |
| `output_unit_snapshot` | TEXT NULL | |
| `batch_cost_cop` | INTEGER | Published standard batch cost. |
| `cost_per_sale_unit_cop` | INTEGER NULL | Historical order lookup value for sellable products. |
| `cost_per_output_unit_cop` | DECIMAL/TEXT-backed decimal NULL | Preparation consumption or analytical cost per g/ml/unit. |
| `sale_price_per_unit_cop` | INTEGER NULL | Null for non-sellable preparations. |
| `target_markup_bps_snapshot` | INTEGER NULL | |
| `notes` | TEXT NULL | Change reason/import note. |
| `supersedes_version_id` | INTEGER FK NULL | Explicit correction chain. |
| `superseded_at` | DATETIME NULL | Excluded from effective-version lookup. |

Enforce one non-superseded version per product and effective date. Publishing a version also stores its component breakdown transactionally.

### `product_cost_version_components`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | |
| `product_cost_price_history_id` | INTEGER FK | |
| `component_type` | TEXT | `ingredient`, `preparation`, `labor`, `production_resource`, or `rounding_adjustment`. |
| `component_name_snapshot` | TEXT | |
| `batch_amount_cop` | INTEGER | Cost contribution to the product batch. |
| `source_ingredient_price_id` | INTEGER FK NULL | |
| `source_preparation_version_id` | INTEGER FK NULL | |
| `source_resource_rate_id` | INTEGER FK NULL | |

### `customers`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | Stable identity reused by orders. |
| `name` | TEXT | Required display name. |
| `phone` | TEXT NULL | Current contact number. |
| `notes` | TEXT NULL | Customer-level operational notes. |
| `active` | BOOLEAN | Archived customers remain readable from historical orders but are omitted from new-order choices. |

Customer updates change the reusable current contact record only. They never rewrite the name or phone captured on an existing order.

### `orders`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | Human display number may be derived or stored separately later. |
| `customer_id` | INTEGER FK | Required reusable customer identity. Restrict delete. |
| `customer_name_snapshot` | TEXT | Customer name captured when the order is saved. |
| `customer_phone_snapshot` | TEXT NULL | Customer phone captured when the order is saved. |
| `ordered_on` | DATE | |
| `delivery_at` | DATETIME NULL | Local business time. |
| `status` | TEXT | Checked enum. |
| `completed_at` | DATETIME NULL | Set when the order is completed; also defines when its payment becomes paid. |
| `delivery_fee_cop` | INTEGER | Revenue charged to customer. |
| `notes` | TEXT NULL | |
| `cancelled_at` | DATETIME NULL | Legacy compatibility only; active workflow does not create cancelled orders. |

### `order_items`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | |
| `order_id` | INTEGER FK | |
| `product_id` | INTEGER FK | Restrict delete. |
| `product_name_snapshot` | TEXT | Keeps exports readable after product rename. |
| `quantity` | DECIMAL | Supports orders such as 12 cupcakes. |
| `unit_price_cop` | INTEGER | Captured at order creation and editable before completion. |
| `unit_cost_snapshot_cop` | INTEGER | Captured from costing service. Never recomputed for old orders. |
| `product_cost_price_history_id` | INTEGER FK | Published version selected using the order date. |

### `order_item_cost_components`

Stores the explainable breakdown behind `order_items.unit_cost_snapshot_cop`.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | |
| `order_item_id` | INTEGER FK | |
| `component_type` | TEXT | `ingredient`, `preparation`, `labor`, `production_resource`, or `rounding_adjustment`. |
| `component_name_snapshot` | TEXT | Human-readable historical label. |
| `amount_per_unit_cop` | INTEGER | Component cost allocated to one sold product unit. |
| `ingredient_price_history_id` | INTEGER FK NULL | Set for ingredient components. |
| `production_resource_rate_history_id` | INTEGER FK NULL | Set for production-resource components. |

The components for an order item must reconcile exactly to `unit_cost_snapshot_cop`; use a small explicit rounding-adjustment component when necessary. Historical rows are immutable after order completion.

### Legacy `payments`

The original table remains in existing databases so upgrades do not destructively erase old rows. The active application does not write, display, total, or export payment rows. Payment state is derived from `orders.status` and `orders.completed_at`.

### `expense_categories`

Seed from the workbook: Ingredientes, Empaque, Equipos, Reparaciones, Servicios públicos, Entregas, Publicidad, Comisiones de pago, Teléfono e internet, Software, Permisos y contabilidad, Mano de obra contratada, Desperdicios y reembolsos.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | |
| `name` | TEXT UNIQUE | |
| `cost_treatment` | TEXT | `material_purchase`, `production_overhead`, `order_specific`, or `operating`. |
| `active` | BOOLEAN | |
| `sort_order` | INTEGER | Stable dashboard ordering. |

Recommended initial treatments:

- `Ingredientes` and `Empaque` → `material_purchase`
- `Servicios públicos`, production equipment, and production repairs → `production_overhead`
- `Entregas` and order-specific outsourced work → `order_specific`
- `Publicidad`, payment commissions, phone/internet, software, permits/accounting, and general administration → `operating`
- Contract labor may be `production_overhead` or `order_specific` depending on how it is used; require an explicit choice rather than assuming.
- Waste/refunds should preserve a reason and may require separate reporting instead of being allocated to normal product cost.

### `expenses`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER PK | |
| `incurred_on` | DATE | Reporting/accrual date. |
| `paid_on` | DATE NULL | Cash-movement date; null means not yet paid. |
| `supplier` | TEXT NULL | |
| `expense_category_id` | INTEGER FK | |
| `description` | TEXT | |
| `subtotal_cop` | INTEGER | |
| `tax_cop` | INTEGER | Default zero. |
| `total_cop` | INTEGER | Calculated and persisted for audit clarity; must equal subtotal plus tax. |
| `business_use_bps` | INTEGER | Retained for historical/import compatibility; normal expense entry always stores `10000`. |
| `production_resource_id` | INTEGER FK NULL | Optional link to the resource whose rate may be reviewed. |
| `order_id` | INTEGER FK NULL | Optional link for order-specific delivery/outsourcing costs. |
| `voided_at` | DATETIME NULL | Voiding preserves history. |

`business_expense_cop = total_cop × business_use_bps / 10000` remains compatible with older/imported rows. New and edited expenses are treated as fully business-related, and the recording form does not expose business-use, production-resource, or order links. Unpaid expenses remain visible as obligations but do not reduce cash movement until paid.

## 6. Application structure

```text
cmd/
  server/
    main.go
internal/
  app/
    app.go
    config.go
    routes.go
  auth/
    handler.go
    service.go
    repository.go
    models.go
  dashboard/
    handler.go
    service.go
    repository.go
    viewmodels.go
  orders/
    handler.go
    service.go
    repository.go
    models.go
    validation.go
  expenses/
  catalog/
    products/
    ingredients/
    recipes/
  costing/
    calculator.go
    calculator_test.go
  productioncosts/
    handler.go
    service.go
    repository.go
    models.go
  export/
  database/
    database.go
    migrations/
  web/
    layouts/
    components/
    pages/
    static/
      app.css
      htmx.min.js
      chart.umd.min.js
  testutil/
```

### Layer responsibilities

- **Handlers:** parse HTTP input, call a service, choose a full page or fragment, and set response status/headers.
- **Services:** own transactions, business rules, cost snapshots, state transitions, and authorization decisions.
- **Repositories:** contain Bun/SQL persistence and reporting queries without business policy.
- **View models:** contain display-ready labels and numbers but no persistence behavior.
- **templ components:** render escaped HTML and remain free of database calls.

Avoid generic repository interfaces until tests or multiple implementations actually require them. Prefer concrete types and small service-level interfaces at dependency boundaries.

## 7. HTTP routes and screens

All GET routes render a complete HTML page when opened normally. For requests containing `HX-Request: true`, handlers may return the page's replaceable fragment. Responses that differ by this header must include `Vary: HX-Request`.

### Authentication

| Method | Route | Purpose |
| --- | --- | --- |
| GET | `/login` | Login page. |
| POST | `/login` | Create session. |
| POST | `/logout` | End session. |

### Dashboard

| Method | Route | Purpose |
| --- | --- | --- |
| GET | `/` | Redirect to dashboard. |
| GET | `/dashboard?month=2026-07` | Dashboard page or KPI/chart fragment. |

Dashboard sections:

- Selected month control.
- Product sales, estimated production margin, in-progress order value, completed sales, business expenses paid, and simplified business cash movement cards.
- Optional secondary metrics: completed order count and average order value.
- 12-month product-sales/standard-production-cost/production-margin chart.
- Separate 12-month collections/business-expenses/business-cash-movement chart.
- Optional workbook-compatible 12-month sales/incurred-expenses/`Ventas vs gastos` chart.
- Standard-cost versus actual-production-expense reconciliation.
- Expense category breakdown.
- Recent or upcoming orders requiring attention.

### Orders

| Method | Route | Purpose |
| --- | --- | --- |
| GET | `/orders` | Searchable/filterable order list. |
| GET | `/orders/new` | New order page or dialog fragment. |
| POST | `/orders` | Create order and items transactionally. |
| GET | `/orders/{id}` | Order detail, items, derived payment state, and totals. |
| GET | `/orders/{id}/edit` | Edit form. |
| POST | `/orders/{id}` | Update allowed order fields/items. |
| POST | `/orders/{id}/complete` | Complete the order and mark payment paid in one action. |
| POST | `/orders/{id}/delete` | Permanently delete the order, items, and audit link in one transaction. |
| GET | `/order-items/preview` | Recalculate an unsaved item/form preview. |

Order list filters: in-progress/completed status, delivery date, and customer/product search.

The order form loads active customers and lets the owner either select one or reveal inline fields to create a new customer in the same transaction.

### Customers

| Method | Route | Purpose |
| --- | --- | --- |
| GET | `/customers` | Searchable customer catalog. |
| GET | `/customers/new` | Standalone new-customer form. |
| POST | `/customers` | Create a customer. |
| GET | `/customers/{id}` | Customer detail and edit form. |
| POST | `/customers/{id}` | Update or archive a customer without changing order snapshots. |
| POST | `/customers/{id}/delete` | Delete a customer only when no orders reference it. |

### Payment state

Payment has no separate route or form. It is pending while the order is in progress and paid when the order is completed.

### Expenses

| Method | Route | Purpose |
| --- | --- | --- |
| GET | `/expenses` | Filterable expense list and period total. |
| GET | `/expenses/new` | Expense form page or dialog. |
| POST | `/expenses` | Create expense. |
| GET | `/expenses/{id}/edit` | Edit form. |
| POST | `/expenses/{id}` | Update expense. |
| POST | `/expenses/{id}/void` | Void expense. |

### Catalog and costing

| Method | Route | Purpose |
| --- | --- | --- |
| GET/POST | `/ingredients`, `/ingredients/{id}` | Ingredient list and edits. |
| POST | `/ingredients/{id}/delete` | Delete the ingredient and price history only when recipes and historical costs do not reference it. |
| GET | `/ingredients/{id}/prices` | Ingredient detail with price history, changes, and chart. |
| GET | `/ingredients/{id}/prices/new` | New effective price form page or fragment. |
| POST | `/ingredients/{id}/prices` | Append a new effective price. |
| POST | `/ingredient-prices/{id}/correct` | Explicitly supersede an erroneous price record. |
| GET | `/ingredients/price-changes?from=&to=` | Cross-ingredient price movement report. |
| GET/POST | `/production-resources`, `/production-resources/{id}` | Production resource list and edits. |
| POST | `/production-resources/{id}/delete` | Delete the resource and rate history only when products and historical costs do not reference it. |
| GET | `/production-resources/{id}/rates` | Effective rate history and supporting assumptions. |
| GET | `/production-resources/{id}/rates/new` | New rate calculator/form. |
| POST | `/production-resources/{id}/rates` | Append a confirmed effective rate. |
| POST | `/production-resource-rates/{id}/correct` | Explicitly supersede an erroneous rate. |
| GET/POST | `/products`, `/products/{id}` | Product list and edits. |
| GET/POST | `/products/{id}/recipe` | Recipe editor. |
| GET/POST | `/products/{id}/resources` | Product packaging/overhead usage editor. |
| GET | `/products/{id}/cost-preview` | Live costing breakdown fragment. |
| GET | `/products/{id}/history` | Effective cost/selling-price history and change chart. |
| POST | `/products/{id}/versions` | Publish a new effective cost/price version from current inputs. |
| POST | `/product-versions/{id}/correct` | Explicitly supersede an erroneous version. |
| GET | `/products/{id}/dependencies` | Preparation dependency tree and affected downstream products. |
| GET | `/reports/production-costs?from=&to=` | Standard-cost versus actual-production-expense reconciliation. |

### Settings, import, export, and backup

| Method | Route | Purpose |
| --- | --- | --- |
| GET/POST | `/settings` | Business name, currency, and timezone. |
| POST | `/language` | Persist the signed-in user's `es`/`en` interface preference and return to the current page. |
| GET/POST | `/settings/expense-categories` | Manage category availability/order. |
| GET | `/imports` | Upload entry point and audited import history. |
| POST | `/imports/preview` | Parse a supported `.xlsx`, validate it, and stage a review without changing operational data. |
| GET | `/imports/{id}` | Review detected counts, warnings, blocking errors, and source hash. |
| POST | `/imports/{id}/commit` | Atomically commit a reviewed import into an empty operational database. |
| GET | `/exports/orders.csv` | Download filtered order data. |
| GET | `/exports/expenses.csv` | Download filtered expense data. |
| POST | `/admin/backups` | Create an on-demand SQLite backup. |

Use POST for mutations rather than relying on browser support for PUT/PATCH/DELETE. HTMX can still express the interaction clearly.

## 8. HTMX interaction plan

### Core conventions

- Forms work as normal HTML forms before adding HTMX attributes.
- Validation errors return HTTP `422` with the form fragment and preserved input.
- Successful create operations generally use `HX-Redirect` to the detail page.
- Inline updates return the smallest complete component that owns the changed state.
- Use out-of-band swaps sparingly when one action must update both a table and a KPI badge.
- Disable submit buttons and display an indicator during mutations.
- Add CSRF tokens to every mutating request.
- Never inject untrusted raw HTML.

### Specific interactions

1. **Dashboard period selector:** `hx-get` refreshes the dashboard content and pushes the selected month into the URL.
2. **New order item:** server returns a row component containing product, quantity, price, and computed preview.
3. **Order item controls:** begin with one product row and let the owner add or remove as many rows as needed; the server discovers submitted indexes rather than enforcing a fixed row count.
4. **Product/quantity change:** debounced preview request returns recalculated row and order totals; the authoritative values are recalculated during submission.
5. **Record payment:** dialog posts payment, then replaces the balance/payment-history region.
6. **Status change:** action returns the order header and available next actions.
7. **Expense filters:** refresh list and totals without replacing the page shell.
8. **Recipe editing:** add/remove ingredient rows and refresh the complete costing summary.
9. **Ingredient price entry:** preview normalized unit cost, change from the previous price, and affected product costs before saving the new effective price.
10. **Ingredient history period:** refresh the price table, trend chart, and absolute/percentage comparison while retaining a shareable query-string period.
11. **Production-resource rate:** calculate the proposed rate from source cost, business-use percentage, and normal capacity, then preview affected product costs before confirmation.
12. **Product cost breakdown:** refresh ingredients, labor, packaging, and allocated overhead when recipe or resource usage changes. Additional-cost usage is edited as repeatable cost/quantity rows, matching the recipe ingredient interaction.
13. **Preparation selection:** adding a preparation component refreshes the dependency tree and blocks any direct or indirect cycle with an inline explanation.
14. **Publish product version:** show cost/price differences from the previous effective version and affected future orders before confirmation.
15. **Backdated order:** changing the order date refreshes the selected historical product version, unit cost, selling price, and visible version date before the order is saved.

The browser must never be trusted as the source of calculated cost, total, profit, or balance values.

## 9. UI system

### Navigation

- Resumen
- Pedidos
- Gastos
- Productos
- Recetas (or accessed within Productos if a shorter navigation is preferable)
- Ingredientes
- Costos de producción
- Configuración

### Design direction

- Warm cream background, cocoa-brown navigation, burnt-orange actions, muted green for positive results, and coral for warnings.
- Responsive desktop-first layout that remains fully usable on a phone.
- Use tables on desktop and stacked records/cards only when the viewport requires it.
- Keep `Nuevo pedido` and `Registrar gasto` visible as primary actions.
- Give product detail a readable cost stack: ingredients, labor, packaging, variable overhead, fixed overhead, total, price, and production margin.
- Distinguish sellable products from intermediate preparations and show preparation dependency trees without exposing spreadsheet-style duplicate rows.
- Show product cost/selling-price history with effective dates and clearly identify the version used by each order.
- Present profitability and cash movement in separate labeled dashboard sections; never imply they can be added or subtracted from each other.
- Use badges for order status; do not communicate status through color alone.
- Format dates and money server-side for `es-CO`.
- Meet keyboard navigation, focus visibility, label, error-message, and contrast requirements.

### Responsive behavior

- Sidebar collapses to a simple menu below tablet width.
- KPI cards wrap from four columns to two and then one/two compact columns.
- Order table retains the most important columns and moves secondary fields into a detail disclosure.
- Forms use one column on small screens, with touch-friendly controls.

## 10. Authentication and security

### MVP authentication

- Seed the first owner account through an explicit setup command or environment-backed bootstrap flow.
- Hash passwords using Argon2id with reviewed parameters.
- Store sessions server-side and send only an opaque session cookie.
- Cookie settings: `HttpOnly`, `Secure` in production, `SameSite=Lax`, and a bounded expiry.
- Rotate the session after login.
- Rate-limit login attempts.

### Application security

- CSRF protection on every mutation.
- templ's default escaping for all user-entered content.
- Request body size limits for all forms and future file attachments.
- Central validation of IDs, dates, enum values, quantities, and money.
- Security headers: CSP, `X-Content-Type-Options`, frame protection, and referrer policy.
- Structured logs that exclude passwords, cookies, and sensitive form values.
- Return generic internal error pages while logging correlation IDs.

## 11. Reference workbook mapping

The supplied workbooks remain read-only source material: the application may read a user-uploaded copy for a one-time migration, but it never modifies, synchronizes with, or depends on that file after commit. Day-to-day production data is entered through the application and stored natively in SQLite.

Reference-derived fixtures must remain optional and development-only. Tests may encode representative values and relationships from the workbook, but the application test suite must not require either workbook file to be present.

Import decisions:

- Use Spanish status labels, expense categories, ingredient units/categories, and production-cost concepts as initial seed values.
- Preserve the effective-date behavior demonstrated by ingredient and product history, while implementing it natively in SQLite.
- Model additional costs as standard product-cost resources, distinct from actual expenses.
- Preserve ambiguous preparation aliases as purchased-cost ingredient rows instead of silently guessing relationships. Imported preparation yields remain internal compatibility data rather than editable product settings.
- Validate product totals, margins, historical snapshots, and dashboard semantics with equivalent code fixtures.
- Use a staged upload → review → commit flow, a 10 MB request limit, SHA-256 duplicate protection, and one SQLite transaction.
- Create one reusable customer per normalized workbook customer name before inserting imported orders. Imported orders retain their source customer name as an immutable snapshot.
- Allow a full workbook import only while ingredients, products, production resources, customers, orders, and expenses are empty; owner accounts and seeded expense categories remain intact.
- Treat source formulas and dashboard totals only as reconciliation evidence. Import typed inputs and effective-dated historical values, then recalculate derived views in the application.
- Keep an audit record for the file hash and key created entities with their source sheet/row. Never run a background synchronization job.

### Updated workbook coverage matrix

| Workbook sheet | Application destination/behavior |
| --- | --- |
| `Panel` | Derived dashboard with separate product-margin, cash-movement, and workbook-compatible views. |
| `Pedidos` | Reusable customers plus orders, order items, selected historical product version, immutable customer/price/cost snapshots, derived pending/paid state, and notes. |
| `Gastos` | Actual expenses with category treatment and incurred/paid dates; imported values are normalized to full business use and no operational links are inferred. |
| `Productos` | Product/preparation identities, current cost/price reconciliation, markup, and margin. Legacy yield values are retained internally when needed for import reconciliation. |
| `Historial de Productos` | Effective-dated `product_cost_price_history` versions used by dated orders. |
| `Costeo de Recetas` | Purchased-ingredient and reviewed preparation-product recipe components. |
| `Costos Adicionales` | Product-specific batch resource rates/usages grouped as release agent, power, water, gas, labor, packaging, transport, or other. |
| `Ingredientes` | Ingredient identity/category/canonical-unit import and derived-current-price reconciliation. |
| `Historial de Precios` | Authoritative effective-dated ingredient price history. |
| `Listas` | Order states, expense categories, ingredient units/categories, business settings, months/years, and additional-cost concept seeds. |

The history-enabled workbook currently contains catalog, recipe, additional-cost, ingredient-history, and product-history examples but no populated order or expense transactions. The simplified workbook contains example orders and expenses. Automated fixtures remain self-contained; optional smoke tests can validate either local workbook without making the regular test suite depend on those files.

## 12. Reporting and exports

### Dashboard query strategy

Use dedicated SQL aggregation queries rather than loading records and aggregating them in Go. Report queries should accept an inclusive start and exclusive end date.

Create indexes for:

- `orders(ordered_on, status)`
- `orders(delivery_at, status)`
- `order_items(order_id)`
- `order_item_cost_components(order_item_id)`
- `orders(completed_at)` for completion-derived paid reporting
- `expenses(incurred_on, expense_category_id)`
- `expenses(paid_on)` for cash-movement reporting
- `expenses(production_resource_id, incurred_on)` where a production resource is linked
- `recipe_components(product_id, ingredient_id)` unique where `ingredient_id` is present
- `recipe_components(product_id, preparation_product_id)` unique where `preparation_product_id` is present
- `product_resource_usage(product_id, production_resource_id)` unique
- `ingredient_price_history(ingredient_id, effective_from DESC)` for effective-date lookup
- Partial unique index on active price rows: `(ingredient_id, effective_from) WHERE superseded_at IS NULL`
- `production_resource_rate_history(production_resource_id, effective_from DESC)` for effective-rate lookup
- Partial unique index on active resource rates: `(production_resource_id, effective_from) WHERE superseded_at IS NULL`
- `product_cost_price_history(product_id, effective_from DESC)` for historical order lookup
- Partial unique index on active product versions: `(product_id, effective_from) WHERE superseded_at IS NULL`
- `product_cost_version_components(product_cost_price_history_id)`

### CSV exports

- Match active filters where relevant.
- Use UTF-8 with Spanish column labels.
- Export raw typed values suitable for re-import or analysis.
- Include order lines separately; the order export contains the derived pending/paid state.
- Allow ingredient price history to be exported with package price, normalized unit cost, effective date, supplier, and change from the previous price.
- Export product standard-cost components and production-resource rate history separately so cost changes remain auditable.
- Export product cost/selling-price history and preparation dependencies.
- Export actual cash expenses independently from allocated standard production costs.

## 13. Backup and deployment

### Deployment model

- Build one Linux Go binary.
- Embed migrations, templates, HTMX, Chart.js, and CSS.
- Store the SQLite database and backups on persistent storage.
- Run behind a TLS-terminating reverse proxy or a platform providing HTTPS.
- Run exactly one application instance while using SQLite.

### Backup policy

- Use SQLite's backup API or `VACUUM INTO`; never copy an actively written database file blindly.
- Create a daily backup, retain at least 30 daily copies, and optionally retain monthly archives.
- Store at least one encrypted copy outside the application host.
- Provide `backup` and `restore --verify` administration commands.
- Test a restore before declaring deployment complete.

### Observability

- Structured request logs with request ID, status, duration, route pattern, and user ID.
- Startup logs for database path, schema version, and backup path without exposing secrets.
- `/health/live` checks the process.
- `/health/ready` checks database access and migration status.
- No external monitoring platform is required for local development; production should add uptime and backup-failure alerts.

## 14. Testing strategy

### Unit tests

- Ingredient unit-cost calculations and rounding.
- Effective-date selection at, before, and after ingredient price changes.
- Package-unit normalization and price-change percentages, including package-size changes.
- Product impact calculations comparing previous and new ingredient prices.
- Effective-date selection and corrections for production-resource rates.
- Per-unit, per-batch, per-production-minute, and per-equipment-minute allocations.
- Business-use percentages and normal-capacity rate calculations.
- Recursive preparation costing and direct/indirect recipe-cycle detection.
- Compatibility coverage for legacy imported `unit`, `g`, and `ml` preparation yields without exposing yield controls in current product forms.
- Product batch/unit cost, suggested price, profit, markup, and margin.
- Effective product-version selection for current and backdated orders.
- Exact reconciliation of order-item cost components to the captured unit cost.
- Separation of production margin from cash movement without double-counting expenses.
- Order total, in-progress/completed transition, and derived pending/paid state.
- Status transition rules.
- Dashboard date-period boundaries.
- Spanish/COP formatting.

### Repository tests

Run against a temporary SQLite database with real migrations:

- Constraints and foreign keys.
- Transaction rollback.
- Report totals with completed, pending, quote, and cancelled orders.
- Voided expenses and legacy-payment migration compatibility.
- Historical snapshot behavior after product/ingredient edits.
- Append-only ingredient price history, same-date conflicts, and explicit correction behavior.
- Production-resource rate history and product usage constraints.
- Product cost/price version history, same-date corrections, and component reconciliation.
- Preparation dependency constraints and recursive cost propagation.
- Dashboard queries that keep actual expenses and standard product costs in separate result sets.
- Cash-movement queries that include only expenses paid in the selected period while exposing unpaid obligations separately.

### HTTP tests

- Full page and HTMX fragment responses.
- Authentication and CSRF behavior.
- Validation response status and preserved input.
- Redirects and `HX-Redirect` behavior.
- Filter query strings and browser-history-compatible routes.

### End-to-end smoke tests

Automate only the highest-value flows initially:

1. Login.
2. Create ingredient, product, and recipe.
3. Create order and verify captured price/cost.
4. Complete an order and verify that payment state becomes paid without a payment form.
5. Complete order and verify dashboard change.
6. Record expense and verify dashboard change.
7. Change ingredient price and verify historical order cost remains unchanged.
8. Verify ingredient history shows the absolute/percentage change and affected product-cost difference.
9. Add packaging and power resources, verify their allocation in the product preview, and capture their component snapshots on a new order.
10. Create an intermediate preparation, consume it in a sellable recipe, and verify cost changes propagate without allowing a cycle.
11. Publish two effective product cost/price versions and verify orders on either side of the effective date capture the correct version.
12. Record the supporting packaging/utility expenses and verify the cash view changes without reducing product margin a second time.
13. Verify the workbook-compatible `Ventas vs gastos` result remains separate from production margin and cash movement.
14. Export orders and create/verify a backup.

## 15. Implementation milestones

Each milestone should end with a working vertical capability, migrations, tests, and a short manual validation note.

### Milestone 0 — Repository and engineering foundation

Deliverables:

- Go module and command entry point.
- Chi router and middleware stack.
- Environment configuration with validation.
- SQLite connection and required PRAGMAs.
- Embedded Goose migrations.
- templ generation and embedded static assets.
- Base page shell, responsive navigation, and error pages.
- Development commands via `Makefile` or `Taskfile`.
- Unit/integration test harness using temporary databases.

Acceptance criteria:

- A clean checkout can build and run with documented commands.
- Startup applies pending migrations safely.
- `/health/live` and `/health/ready` behave correctly.
- CI runs formatting, generation checks, static analysis, and tests.

### Milestone 1 — Catalog and deterministic costing

Deliverables:

- Ingredients CRUD and archive behavior.
- Append-only ingredient price history with effective dates, suppliers, and corrections.
- Ingredient price trend/detail view with absolute, percentage, and normalized unit-cost changes.
- Affected-product cost impact preview for each new ingredient price.
- Production-resource CRUD, effective-dated rate history, and explicit rate corrections.
- Product resource-usage editor for packaging, water, power, and other overhead.
- Rate calculator using source cost, business-use percentage, and normal capacity.
- Simplified sellable-product and preparation CRUD with one implicit unit and no yield or direct-labor controls.
- Multi-level recipe editor with preparation dependency tree and cycle prevention.
- Effective-dated product cost/selling-price history with publish and correction workflows.
- Costing service and live costing preview.
- Seeded default settings and expense categories.

Acceptance criteria:

- Workbook sample products can be recreated and produce reconciled costs within the documented rounding tolerance.
- Invalid or incompatible units cannot be added to a recipe.
- Appending a current effective ingredient price immediately changes current product cost previews.
- Backdated prices apply only where their effective date is appropriate and do not rewrite existing order snapshots.
- Package-size changes compare normalized unit cost instead of presenting misleading package-price changes.
- Ingredient history reports increases and decreases in COP and percentage terms and identifies affected product costs.
- Packaging and overhead rates support the documented allocation bases and effective dates.
- Product previews show an explainable ingredient and production-resource breakdown, including labor, packaging, variable overhead, and fixed overhead when configured as resources.
- Editing a current resource rate updates product previews but does not alter saved orders.
- Preparation cost changes propagate to downstream product previews and identify every affected product.
- Product versions preserve historical cost and selling price, and preparation products may omit selling price.
- Legacy imported output yields remain available internally for reconciliation and are not editable through current product forms.
- Archived catalog items remain readable.

### Milestone 2 — Orders vertical slice

Deliverables:

- Customer list, search, create, edit, and archive.
- Order list, filters, create, detail, and edit, with existing-or-inline-new customer selection.
- Multiple order items.
- Captured product-name, unit-price, unit-cost, and component-level cost snapshots.
- Automatic in-progress creation and one-step completion/payment.
- Responsive order form and server-authoritative previews.
- Historical product-version selection driven by order date.

Acceptance criteria:

- The owner can create an order with at least one product and see total and estimated production margin.
- Reloading the page produces the same totals without client-side state.
- Changing a product or ingredient later does not alter saved order cost snapshots.
- Changing a customer's current name or phone later does not alter the historical contact snapshot on an existing order.
- Every order-item component breakdown reconciles exactly to its saved unit cost.
- Backdated orders capture the cost and selling price version effective on their order date.
- Completing an order records the completion timestamp and changes its derived payment state to paid.

### Milestone 3 — Simple completion and payment state

Deliverables:

- New orders automatically enter the in-progress state.
- One completion action records `completed_at` and marks payment paid.
- Order lists and exports show pending/paid state without payment amounts.
- Dashboard completion totals are derived from order totals and completion dates.

Acceptance criteria:

- No payment amount, method, deposit, refund, or balance fields are exposed.
- Only an in-progress order can be completed.
- Completion is transactional and idempotent at the workflow boundary.

### Milestone 4 — Expenses

Deliverables:

- Expense list, period/category filters, create, edit, and void.
- Configurable expense categories with material-purchase, production-overhead, order-specific, or operating treatment.
- Streamlined recording fields only; expenses store full business use and do not link to production resources or orders.
- Explicit expense-to-resource-rate review flow with no automatic rate mutation.
- Period totals.

Acceptance criteria:

- Total always equals subtotal plus tax.
- Voided expenses do not affect reporting.
- Mixed home/business expenses use the confirmed business portion in cash reporting.
- Unpaid expenses do not reduce cash movement until a paid date is recorded.
- Saving a utility or packaging expense cannot silently change product costing.
- Workbook expense categories and sample rows can be represented without loss.

### Milestone 5 — Dashboard and reporting

Deliverables:

- Monthly KPI cards.
- 12-month performance chart.
- Expense category breakdown.
- Separate `Rentabilidad de productos` and `Movimiento de efectivo` sections.
- Production-cost reconciliation showing actual production-related expenses versus standard costs allocated to completed orders.
- Optional workbook-compatible `Ventas vs gastos` result and trend, clearly separated from product margin and cash movement.
- Recent/upcoming orders needing action.
- Clear separation of realized and expected values.

Acceptance criteria:

- KPI definitions match the documented business rules.
- Product margin subtracts standard production costs once; cash movement subtracts actual expenses once; no headline metric combines both deductions.
- Workbook-compatible sales-minus-incurred-expenses totals reconcile without being labeled cash flow or accounting profit.
- Representative totals reconcile to the imported workbook or have documented semantic differences.
- Month selection has a shareable URL and works with or without HTMX.
- Empty, zero-sales, negative-production-margin, and negative-cash-movement months render correctly.

### Milestone 6 — Exports and reference reconciliation

Deliverables:

- CSV order, payment, and expense exports.
- Product-version, cost-component, ingredient-history, and production-resource exports.
- Development fixtures covering the workbook-derived costing examples without a workbook runtime dependency.
- Reference reconciliation report produced by tests.

Acceptance criteria:

- CSV exports match active filters and preserve typed monetary/date values.
- Key sample totals, histories, and snapshots reconcile through native fixtures.
- The application runs and tests successfully when both workbook files are absent.
- No route, service, command, or scheduled job reads or writes an `.xlsx` file.

### Milestone 7 — Authentication and production hardening

Deliverables:

- Owner setup, login, logout, sessions, and expiry.
- CSRF protection and security headers.
- Login rate limiting.
- Production configuration and secret handling.
- Structured logs and friendly error handling.

Acceptance criteria:

- All business routes require authentication.
- Mutations fail without a valid CSRF token.
- Cookies have production security settings.
- Logs do not contain credentials or session tokens.

Authentication can be moved before Milestone 1 if the application will be exposed outside a private local environment during development.

### Milestone 8 — Backup, restore, and deployment

Deliverables:

- Backup and verified restore commands.
- Scheduled backup documentation.
- Container or service deployment definition.
- Persistent data-volume configuration.
- Deployment and recovery runbook.

Acceptance criteria:

- A production-like database can be backed up while the app is running.
- A fresh instance can restore the backup and pass reconciliation checks.
- Restarting/redeploying does not lose data.
- Health checks and backup failures are externally observable.

## 16. Recommended first vertical slice

After the foundation, implement one narrow path before building every CRUD screen:

1. Seed one purchased ingredient with an initial effective price, one intermediate preparation, one packaging resource, one power resource, and one sellable product through migrations/fixtures.
2. Configure the preparation recipe and consume that preparation in the sellable product without allowing a dependency cycle.
3. Configure packaging per unit and power per equipment minute for the sellable product.
4. Publish an effective product cost/selling-price version with a complete component breakdown.
5. Render the product's ingredient, preparation, and production-resource breakdown, including labor, packaging, overhead, total cost, sale price, and margin.
6. Create an order with one item and capture the selected version, price, total-cost, and component snapshots.
7. Complete the order.
8. Show the paid state on order detail without an amount or balance.
9. Complete the order.
10. Record a packaging or utility expense.
11. Show product margin, cash movement, and workbook-compatible sales-versus-expenses as separate minimal dashboard queries and verify that the expense is not deducted twice.

This slice tests the hardest architectural decisions early: recursive costing, legacy-yield compatibility, cycle prevention, version publication, historical order lookup, decimal costing, allocation drivers, effective rates, immutable component snapshots, transactions, HTMX forms, completion-derived payment state, non-duplicative reporting definitions, and SQLite behavior.

## 17. Suggested delivery cadence

For one developer, use milestones rather than calendar promises. A reasonable relative sizing is:

| Milestone | Relative size |
| --- | --- |
| 0. Foundation | Medium |
| 1. Catalog/costing | Large |
| 2. Orders | Large |
| 3. Simple completion and payment state | Small |
| 4. Expenses | Small–Medium |
| 5. Dashboard | Medium |
| 6. Exports/reference reconciliation | Medium |
| 7. Security | Medium |
| 8. Deployment/recovery | Medium |

Do not begin the dashboard as a visual-first feature. Build it after the underlying transactions and reporting definitions are stable.

## 18. Definition of done for every milestone

- Schema changes are represented by forward migrations.
- Business behavior is covered by focused tests.
- Full page and HTMX-enhanced paths both work.
- Forms have validation, accessible labels, error summaries, and preserved input.
- New data can be backed up and restored.
- No user-visible raw database or internal errors.
- Formatting, generated templ files, static analysis, and tests pass.
- Manual acceptance evidence is recorded in the milestone handoff.
- Documentation is updated when routes, commands, schema, or financial definitions change.

## 19. Resolved implementation decisions

The implementation uses these defaults; bakery-specific capacity and off-host-storage values remain owner configuration rather than code changes:

1. Whether confirmed/in-progress orders appear only as expected revenue or also in the primary sales KPI.
2. Whether a future release needs deposits or partial payments; the current release intentionally does not track them.
3. Whether delivery dates require a time or only a date.
4. Whether product prices can be overridden freely per order or require a reason when below cost.
5. The exact rounding policy for fractional ingredient and allocated-resource costs.
6. Whether recording an ingredient purchase expense should offer an explicit, user-confirmed shortcut to append a corresponding ingredient price-history record.
7. Which normal-capacity periods and allocation drivers best represent water, power, and fixed production overhead for this bakery.
8. The initial business-use percentages for utilities shared with the household.
9. The reviewed mappings between workbook preparation aliases and their source preparation products.
10. Whether product versions are auto-published for every effective cost-input change or queued for owner confirmation before future orders can use them.
11. Whether a future release should reintroduce measured preparation yields; the current interface intentionally uses one implicit unit while preserving imported legacy values internally.
12. Where encrypted off-host backups will be stored in production.

Resolved defaults: realized sales only in the primary KPI; derive payment state from in-progress/completed order state without amounts; allow optional delivery time; allow price overrides with a below-cost warning; round component and final values to COP; configure labor and other standard production costs separately from expense recording; support packaging per unit, water per batch, and oven power per equipment minute; derive fixed overhead from configured normal capacity; require business-use assumptions only on production-resource rates; use one implicit unit for newly created products and preparations while retaining imported legacy yield values internally; publish owner-confirmed sellable versions while materializing traceable preparation versions; and require the deployer to configure encrypted off-host backup storage before production use.

The native reference fixture uses reviewed preparation names and example assumptions only. Actual utility percentages, normal-capacity periods, and the encrypted off-host backup destination must be confirmed by the owner during deployment and can be changed without workbook integration.
