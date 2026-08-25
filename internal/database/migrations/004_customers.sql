-- +goose Up
CREATE TABLE customers (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL COLLATE NOCASE,
    phone TEXT,
    notes TEXT,
    active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_customers_name ON customers(name COLLATE NOCASE);

INSERT INTO customers (name, phone)
SELECT MIN(TRIM(customer_name)), NULLIF(MIN(COALESCE(TRIM(customer_phone), '')), '')
FROM orders
GROUP BY LOWER(TRIM(customer_name)), LOWER(COALESCE(TRIM(customer_phone), ''));

ALTER TABLE orders RENAME COLUMN customer_name TO customer_name_snapshot;
ALTER TABLE orders RENAME COLUMN customer_phone TO customer_phone_snapshot;
ALTER TABLE orders ADD COLUMN customer_id INTEGER REFERENCES customers(id) ON DELETE RESTRICT;

UPDATE orders
SET customer_id = (
    SELECT c.id
    FROM customers c
    WHERE LOWER(TRIM(c.name)) = LOWER(TRIM(orders.customer_name_snapshot))
      AND LOWER(COALESCE(TRIM(c.phone), '')) = LOWER(COALESCE(TRIM(orders.customer_phone_snapshot), ''))
    ORDER BY c.id
    LIMIT 1
);

CREATE INDEX idx_orders_customer ON orders(customer_id, ordered_on DESC);

-- +goose StatementBegin
CREATE TRIGGER orders_customer_required_insert
BEFORE INSERT ON orders
WHEN NEW.customer_id IS NULL
BEGIN
    SELECT RAISE(ABORT, 'customer is required');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER orders_customer_required_update
BEFORE UPDATE OF customer_id ON orders
WHEN NEW.customer_id IS NULL
BEGIN
    SELECT RAISE(ABORT, 'customer is required');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER IF EXISTS orders_customer_required_update;
DROP TRIGGER IF EXISTS orders_customer_required_insert;
DROP INDEX IF EXISTS idx_orders_customer;
ALTER TABLE orders DROP COLUMN customer_id;
ALTER TABLE orders RENAME COLUMN customer_name_snapshot TO customer_name;
ALTER TABLE orders RENAME COLUMN customer_phone_snapshot TO customer_phone;
DROP INDEX IF EXISTS idx_customers_name;
DROP TABLE IF EXISTS customers;
