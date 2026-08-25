-- +goose Up
ALTER TABLE orders ADD COLUMN completed_at TEXT;

UPDATE orders
SET status = 'in_progress', cancelled_at = NULL
WHERE status IN ('quote', 'confirmed');

UPDATE orders
SET completed_at = COALESCE(updated_at, ordered_on)
WHERE status = 'completed' AND completed_at IS NULL;

CREATE INDEX idx_orders_completed_at ON orders(completed_at);

-- +goose Down
DROP INDEX IF EXISTS idx_orders_completed_at;
ALTER TABLE orders DROP COLUMN completed_at;
