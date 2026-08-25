-- +goose Up
ALTER TABLE recipe_components ADD COLUMN unit_cost_override_cop TEXT;
ALTER TABLE product_resource_usage ADD COLUMN rate_override_cop_per_basis_unit TEXT;
ALTER TABLE settings DROP COLUMN default_hourly_rate_cop;

-- +goose Down
ALTER TABLE settings ADD COLUMN default_hourly_rate_cop INTEGER NOT NULL DEFAULT 15000 CHECK (default_hourly_rate_cop >= 0);
ALTER TABLE product_resource_usage DROP COLUMN rate_override_cop_per_basis_unit;
ALTER TABLE recipe_components DROP COLUMN unit_cost_override_cop;
