-- +goose Up
INSERT INTO production_resources (
    name,
    concept_code,
    cost_type,
    allocation_basis,
    active,
    created_at,
    updated_at
)
SELECT
    'Mano de obra por minuto (migración automática)',
    'direct_labor',
    'direct_labor',
    'production_minute',
    1,
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP
WHERE EXISTS (
    SELECT 1
    FROM products p
    WHERE p.labor_minutes_per_batch > 0
      AND p.hourly_rate_cop > 0
      AND NOT EXISTS (
          SELECT 1
          FROM product_resource_usage u
          JOIN production_resources r ON r.id = u.production_resource_id
          WHERE u.product_id = p.id
            AND r.concept_code = 'direct_labor'
      )
)
AND NOT EXISTS (
    SELECT 1
    FROM production_resources
    WHERE concept_code = 'direct_labor'
      AND allocation_basis = 'production_minute'
);

INSERT INTO production_resource_rate_history (
    production_resource_id,
    rate_cop_per_basis_unit,
    effective_from,
    business_use_bps,
    notes,
    created_at,
    updated_at
)
SELECT
    r.id,
    '0',
    '1970-01-01',
    10000,
    'Tarifa base para migrar mano de obra; cada producto conserva su tarifa mediante un ajuste.',
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP
FROM production_resources r
WHERE r.concept_code = 'direct_labor'
  AND r.allocation_basis = 'production_minute'
  AND EXISTS (
      SELECT 1
      FROM products p
      WHERE p.labor_minutes_per_batch > 0
        AND p.hourly_rate_cop > 0
  )
  AND NOT EXISTS (
      SELECT 1
      FROM production_resource_rate_history h
      WHERE h.production_resource_id = r.id
  );

INSERT INTO product_resource_usage (
    product_id,
    production_resource_id,
    quantity_per_batch,
    rate_override_cop_per_basis_unit,
    created_at,
    updated_at
)
SELECT
    p.id,
    (
        SELECT r.id
        FROM production_resources r
        WHERE r.concept_code = 'direct_labor'
          AND r.allocation_basis = 'production_minute'
        ORDER BY r.id
        LIMIT 1
    ),
    CAST(p.labor_minutes_per_batch AS TEXT),
    CAST(CAST(p.hourly_rate_cop AS REAL) / 60.0 AS TEXT),
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP
FROM products p
WHERE p.labor_minutes_per_batch > 0
  AND p.hourly_rate_cop > 0
  AND NOT EXISTS (
      SELECT 1
      FROM product_resource_usage u
      JOIN production_resources r ON r.id = u.production_resource_id
      WHERE u.product_id = p.id
        AND r.concept_code = 'direct_labor'
  );

UPDATE products
SET labor_minutes_per_batch = 0,
    hourly_rate_cop = 0,
    yield_is_provisional = 0,
    updated_at = CURRENT_TIMESTAMP;

-- +goose Down
UPDATE products
SET labor_minutes_per_batch = CAST((
        SELECT u.quantity_per_batch
        FROM product_resource_usage u
        JOIN production_resources r ON r.id = u.production_resource_id
        WHERE u.product_id = products.id
          AND r.name = 'Mano de obra por minuto (migración automática)'
        LIMIT 1
    ) AS INTEGER),
    hourly_rate_cop = CAST(ROUND((
        SELECT CAST(u.rate_override_cop_per_basis_unit AS REAL) * 60.0
        FROM product_resource_usage u
        JOIN production_resources r ON r.id = u.production_resource_id
        WHERE u.product_id = products.id
          AND r.name = 'Mano de obra por minuto (migración automática)'
        LIMIT 1
    )) AS INTEGER)
WHERE EXISTS (
    SELECT 1
    FROM product_resource_usage u
    JOIN production_resources r ON r.id = u.production_resource_id
    WHERE u.product_id = products.id
      AND r.name = 'Mano de obra por minuto (migración automática)'
);

DELETE FROM product_resource_usage
WHERE production_resource_id IN (
    SELECT id
    FROM production_resources
    WHERE name = 'Mano de obra por minuto (migración automática)'
);
