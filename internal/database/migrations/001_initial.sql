-- +goose Up
PRAGMA foreign_keys = ON;

CREATE TABLE settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    business_name TEXT NOT NULL DEFAULT 'Dulce Control',
    currency_code TEXT NOT NULL DEFAULT 'COP',
    timezone TEXT NOT NULL DEFAULT 'America/Bogota',
    default_hourly_rate_cop INTEGER NOT NULL DEFAULT 15000 CHECK (default_hourly_rate_cop >= 0),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO settings (id) VALUES (1);

CREATE TABLE users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    email TEXT NOT NULL COLLATE NOCASE UNIQUE,
    name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    last_login_at TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE sessions (
    id TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    csrf_token TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_sessions_user_expires ON sessions(user_id, expires_at);

CREATE TABLE ingredients (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL COLLATE NOCASE UNIQUE,
    category TEXT NOT NULL,
    canonical_unit TEXT NOT NULL CHECK (canonical_unit IN ('g', 'ml', 'unit')),
    active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE ingredient_price_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    ingredient_id INTEGER NOT NULL REFERENCES ingredients(id) ON DELETE RESTRICT,
    package_quantity TEXT NOT NULL,
    package_unit TEXT NOT NULL CHECK (package_unit IN ('g', 'kg', 'ml', 'l', 'unit')),
    normalized_quantity TEXT NOT NULL,
    package_cost_cop INTEGER NOT NULL CHECK (package_cost_cop >= 0),
    normalized_unit_cost TEXT NOT NULL,
    supplier TEXT,
    effective_from TEXT NOT NULL,
    notes TEXT,
    supersedes_price_id INTEGER REFERENCES ingredient_price_history(id) ON DELETE RESTRICT,
    superseded_at TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_ingredient_price_effective ON ingredient_price_history(ingredient_id, effective_from DESC);
CREATE UNIQUE INDEX idx_ingredient_price_active_date ON ingredient_price_history(ingredient_id, effective_from) WHERE superseded_at IS NULL;

CREATE TABLE production_resources (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL COLLATE NOCASE UNIQUE,
    concept_code TEXT NOT NULL CHECK (concept_code IN ('release_agent', 'power', 'water', 'gas', 'direct_labor', 'packaging', 'transport', 'other')),
    cost_type TEXT NOT NULL CHECK (cost_type IN ('direct_packaging', 'direct_labor', 'variable_overhead', 'fixed_overhead')),
    allocation_basis TEXT NOT NULL CHECK (allocation_basis IN ('unit', 'batch', 'production_minute', 'equipment_minute')),
    equipment_name TEXT,
    active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE production_resource_rate_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    production_resource_id INTEGER NOT NULL REFERENCES production_resources(id) ON DELETE RESTRICT,
    rate_cop_per_basis_unit TEXT NOT NULL,
    effective_from TEXT NOT NULL,
    source_period_start TEXT,
    source_period_end TEXT,
    source_cost_cop INTEGER CHECK (source_cost_cop >= 0),
    business_use_bps INTEGER NOT NULL DEFAULT 10000 CHECK (business_use_bps BETWEEN 0 AND 10000),
    normal_capacity_quantity TEXT,
    notes TEXT,
    supersedes_rate_id INTEGER REFERENCES production_resource_rate_history(id) ON DELETE RESTRICT,
    superseded_at TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_resource_rate_effective ON production_resource_rate_history(production_resource_id, effective_from DESC);
CREATE UNIQUE INDEX idx_resource_rate_active_date ON production_resource_rate_history(production_resource_id, effective_from) WHERE superseded_at IS NULL;

CREATE TABLE products (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL COLLATE NOCASE UNIQUE,
    product_type TEXT NOT NULL CHECK (product_type IN ('sellable', 'preparation')),
    sale_units_per_batch TEXT,
    output_quantity_per_batch TEXT,
    output_unit TEXT CHECK (output_unit IN ('g', 'ml', 'unit')),
    yield_is_provisional INTEGER NOT NULL DEFAULT 0 CHECK (yield_is_provisional IN (0, 1)),
    labor_minutes_per_batch INTEGER NOT NULL DEFAULT 0 CHECK (labor_minutes_per_batch >= 0),
    hourly_rate_cop INTEGER NOT NULL DEFAULT 0 CHECK (hourly_rate_cop >= 0),
    target_markup_bps INTEGER CHECK (target_markup_bps >= 0),
    active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (product_type = 'preparation' OR CAST(sale_units_per_batch AS REAL) > 0),
    CHECK (output_quantity_per_batch IS NULL OR CAST(output_quantity_per_batch AS REAL) > 0),
    CHECK (output_quantity_per_batch IS NULL OR output_unit IS NOT NULL)
);

CREATE TABLE recipe_components (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    ingredient_id INTEGER REFERENCES ingredients(id) ON DELETE RESTRICT,
    preparation_product_id INTEGER REFERENCES products(id) ON DELETE RESTRICT,
    quantity_per_batch TEXT NOT NULL CHECK (CAST(quantity_per_batch AS REAL) > 0),
    unit TEXT NOT NULL CHECK (unit IN ('g', 'ml', 'unit')),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK ((ingredient_id IS NOT NULL) <> (preparation_product_id IS NOT NULL)),
    CHECK (preparation_product_id IS NULL OR preparation_product_id <> product_id)
);

CREATE UNIQUE INDEX idx_recipe_ingredient_unique ON recipe_components(product_id, ingredient_id) WHERE ingredient_id IS NOT NULL;
CREATE UNIQUE INDEX idx_recipe_preparation_unique ON recipe_components(product_id, preparation_product_id) WHERE preparation_product_id IS NOT NULL;

CREATE TABLE product_resource_usage (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    production_resource_id INTEGER NOT NULL REFERENCES production_resources(id) ON DELETE RESTRICT,
    quantity_per_batch TEXT NOT NULL CHECK (CAST(quantity_per_batch AS REAL) > 0),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(product_id, production_resource_id)
);

CREATE TABLE product_cost_price_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    effective_from TEXT NOT NULL,
    sale_units_per_batch_snapshot TEXT,
    output_quantity_per_batch_snapshot TEXT,
    output_unit_snapshot TEXT,
    batch_cost_cop INTEGER NOT NULL CHECK (batch_cost_cop >= 0),
    cost_per_sale_unit_cop INTEGER CHECK (cost_per_sale_unit_cop >= 0),
    cost_per_output_unit_cop TEXT,
    sale_price_per_unit_cop INTEGER CHECK (sale_price_per_unit_cop >= 0),
    target_markup_bps_snapshot INTEGER CHECK (target_markup_bps_snapshot >= 0),
    notes TEXT,
    supersedes_version_id INTEGER REFERENCES product_cost_price_history(id) ON DELETE RESTRICT,
    superseded_at TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_product_version_effective ON product_cost_price_history(product_id, effective_from DESC);
CREATE UNIQUE INDEX idx_product_version_active_date ON product_cost_price_history(product_id, effective_from) WHERE superseded_at IS NULL;

CREATE TABLE product_cost_version_components (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_cost_price_history_id INTEGER NOT NULL REFERENCES product_cost_price_history(id) ON DELETE CASCADE,
    component_type TEXT NOT NULL CHECK (component_type IN ('ingredient', 'preparation', 'labor', 'production_resource', 'rounding_adjustment')),
    component_name_snapshot TEXT NOT NULL,
    batch_amount_cop INTEGER NOT NULL,
    source_ingredient_price_id INTEGER REFERENCES ingredient_price_history(id) ON DELETE RESTRICT,
    source_preparation_version_id INTEGER REFERENCES product_cost_price_history(id) ON DELETE RESTRICT,
    source_resource_rate_id INTEGER REFERENCES production_resource_rate_history(id) ON DELETE RESTRICT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE orders (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    customer_name TEXT NOT NULL,
    customer_phone TEXT,
    ordered_on TEXT NOT NULL,
    delivery_at TEXT,
    status TEXT NOT NULL CHECK (status IN ('quote', 'confirmed', 'in_progress', 'completed', 'cancelled')),
    delivery_fee_cop INTEGER NOT NULL DEFAULT 0 CHECK (delivery_fee_cop >= 0),
    notes TEXT,
    cancelled_at TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_orders_ordered_status ON orders(ordered_on, status);
CREATE INDEX idx_orders_delivery_status ON orders(delivery_at, status);

CREATE TABLE order_items (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    order_id INTEGER NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    product_name_snapshot TEXT NOT NULL,
    quantity TEXT NOT NULL CHECK (CAST(quantity AS REAL) > 0),
    unit_price_cop INTEGER NOT NULL CHECK (unit_price_cop >= 0),
    unit_cost_snapshot_cop INTEGER NOT NULL CHECK (unit_cost_snapshot_cop >= 0),
    product_cost_price_history_id INTEGER NOT NULL REFERENCES product_cost_price_history(id) ON DELETE RESTRICT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_order_items_order ON order_items(order_id);

CREATE TABLE order_item_cost_components (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    order_item_id INTEGER NOT NULL REFERENCES order_items(id) ON DELETE CASCADE,
    component_type TEXT NOT NULL CHECK (component_type IN ('ingredient', 'preparation', 'labor', 'production_resource', 'rounding_adjustment')),
    component_name_snapshot TEXT NOT NULL,
    amount_per_unit_cop INTEGER NOT NULL,
    ingredient_price_history_id INTEGER REFERENCES ingredient_price_history(id) ON DELETE RESTRICT,
    production_resource_rate_history_id INTEGER REFERENCES production_resource_rate_history(id) ON DELETE RESTRICT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_order_components_item ON order_item_cost_components(order_item_id);

CREATE TABLE payments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    order_id INTEGER NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
    amount_cop INTEGER NOT NULL,
    paid_at TEXT NOT NULL,
    method TEXT CHECK (method IN ('cash', 'transfer', 'card', 'other')),
    reference TEXT,
    notes TEXT,
    voided_at TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_payments_order_paid ON payments(order_id, paid_at);

CREATE TABLE expense_categories (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL COLLATE NOCASE UNIQUE,
    cost_treatment TEXT NOT NULL CHECK (cost_treatment IN ('material_purchase', 'production_overhead', 'order_specific', 'operating')),
    active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO expense_categories (name, cost_treatment, sort_order) VALUES
('Ingredientes', 'material_purchase', 10),
('Empaque', 'material_purchase', 20),
('Equipos', 'production_overhead', 30),
('Reparaciones', 'production_overhead', 40),
('Servicios públicos', 'production_overhead', 50),
('Entregas', 'order_specific', 60),
('Publicidad', 'operating', 70),
('Comisiones de pago', 'operating', 80),
('Teléfono e internet', 'operating', 90),
('Software', 'operating', 100),
('Permisos y contabilidad', 'operating', 110),
('Mano de obra contratada', 'production_overhead', 120),
('Desperdicios y reembolsos', 'operating', 130);

CREATE TABLE expenses (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    incurred_on TEXT NOT NULL,
    paid_on TEXT,
    supplier TEXT,
    expense_category_id INTEGER NOT NULL REFERENCES expense_categories(id) ON DELETE RESTRICT,
    description TEXT NOT NULL,
    subtotal_cop INTEGER NOT NULL CHECK (subtotal_cop >= 0),
    tax_cop INTEGER NOT NULL DEFAULT 0 CHECK (tax_cop >= 0),
    total_cop INTEGER NOT NULL CHECK (total_cop >= 0 AND total_cop = subtotal_cop + tax_cop),
    business_use_bps INTEGER NOT NULL DEFAULT 10000 CHECK (business_use_bps BETWEEN 0 AND 10000),
    production_resource_id INTEGER REFERENCES production_resources(id) ON DELETE RESTRICT,
    order_id INTEGER REFERENCES orders(id) ON DELETE RESTRICT,
    voided_at TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_expenses_incurred_category ON expenses(incurred_on, expense_category_id);
CREATE INDEX idx_expenses_paid ON expenses(paid_on);
CREATE INDEX idx_expenses_resource_incurred ON expenses(production_resource_id, incurred_on);

-- +goose Down
DROP TABLE IF EXISTS expenses;
DROP TABLE IF EXISTS expense_categories;
DROP TABLE IF EXISTS payments;
DROP TABLE IF EXISTS order_item_cost_components;
DROP TABLE IF EXISTS order_items;
DROP TABLE IF EXISTS orders;
DROP TABLE IF EXISTS product_cost_version_components;
DROP TABLE IF EXISTS product_cost_price_history;
DROP TABLE IF EXISTS product_resource_usage;
DROP TABLE IF EXISTS recipe_components;
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS production_resource_rate_history;
DROP TABLE IF EXISTS production_resources;
DROP TABLE IF EXISTS ingredient_price_history;
DROP TABLE IF EXISTS ingredients;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS settings;
