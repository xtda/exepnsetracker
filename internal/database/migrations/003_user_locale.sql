-- +goose Up
ALTER TABLE users ADD COLUMN locale TEXT NOT NULL DEFAULT 'es' CHECK (locale IN ('es', 'en'));

-- +goose Down
ALTER TABLE users DROP COLUMN locale;
