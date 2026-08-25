package database

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/pressly/goose/v3"
	"github.com/shopspring/decimal"
	"github.com/uptrace/bun/driver/sqliteshim"
)

func TestOpenMigratesAndReadsSettings(t *testing.T) {
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	settings := new(domain.Settings)
	if err := db.Bun.NewSelect().Model(settings).Where("id = 1").Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if settings.CurrencyCode != "COP" {
		t.Fatalf("currency = %q", settings.CurrencyCode)
	}
	if !columnExists(t, db.SQL, "recipe_components", "unit_cost_override_cop") {
		t.Fatal("recipe ingredient override column was not migrated")
	}
	if !columnExists(t, db.SQL, "product_resource_usage", "rate_override_cop_per_basis_unit") {
		t.Fatal("production cost override column was not migrated")
	}
	if columnExists(t, db.SQL, "settings", "default_hourly_rate_cop") {
		t.Fatal("default hourly rate setting was not removed")
	}
}

func TestCustomerMigrationBackfillsExistingOrders(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "legacy.db")
	sqldb, err := sql.Open(sqliteshim.ShimName, "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer sqldb.Close()
	goose.SetBaseFS(migrations)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(sqldb, "migrations", 3); err != nil {
		t.Fatal(err)
	}
	if _, err := sqldb.ExecContext(ctx, `INSERT INTO orders (customer_name, customer_phone, ordered_on, status) VALUES ('Ana', '300123', '2026-07-01', 'confirmed')`); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(sqldb, "migrations", 4); err != nil {
		t.Fatal(err)
	}
	var customerID int64
	var name, phone string
	if err := sqldb.QueryRowContext(ctx, `SELECT customer_id, customer_name_snapshot, customer_phone_snapshot FROM orders LIMIT 1`).Scan(&customerID, &name, &phone); err != nil {
		t.Fatal(err)
	}
	if customerID == 0 || name != "Ana" || phone != "300123" {
		t.Fatalf("migrated order = customer %d, %q, %q", customerID, name, phone)
	}
	var customerName string
	if err := sqldb.QueryRowContext(ctx, `SELECT name FROM customers WHERE id = ?`, customerID).Scan(&customerName); err != nil {
		t.Fatal(err)
	}
	if customerName != "Ana" {
		t.Fatalf("customer name = %q", customerName)
	}
	if err := goose.UpTo(sqldb, "migrations", 5); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := sqldb.QueryRowContext(ctx, `SELECT status FROM orders LIMIT 1`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "in_progress" {
		t.Fatalf("migrated workflow status = %q", status)
	}
}

func TestProductLaborMigrationPreservesCostAsProductionResource(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "legacy-labor.db")
	db, err := sql.Open(sqliteshim.ShimName, "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	goose.SetBaseFS(migrations)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(db, "migrations", 6); err != nil {
		t.Fatal(err)
	}
	result, err := db.ExecContext(ctx, `INSERT INTO products (name, product_type, sale_units_per_batch, labor_minutes_per_batch, hourly_rate_cop) VALUES ('Torta', 'sellable', '1', 90, 20000)`)
	if err != nil {
		t.Fatal(err)
	}
	productID, _ := result.LastInsertId()
	if err := goose.UpTo(db, "migrations", 7); err != nil {
		t.Fatal(err)
	}

	var minutes, hourly int64
	if err := db.QueryRowContext(ctx, `SELECT labor_minutes_per_batch, hourly_rate_cop FROM products WHERE id = ?`, productID).Scan(&minutes, &hourly); err != nil {
		t.Fatal(err)
	}
	if minutes != 0 || hourly != 0 {
		t.Fatalf("legacy product labor was not cleared: %d minutes at %d", minutes, hourly)
	}
	var quantity, override, concept, basis string
	if err := db.QueryRowContext(ctx, `
		SELECT u.quantity_per_batch, u.rate_override_cop_per_basis_unit, r.concept_code, r.allocation_basis
		FROM product_resource_usage u
		JOIN production_resources r ON r.id = u.production_resource_id
		WHERE u.product_id = ?`, productID).Scan(&quantity, &override, &concept, &basis); err != nil {
		t.Fatal(err)
	}
	quantityValue, err := decimal.NewFromString(quantity)
	if err != nil {
		t.Fatal(err)
	}
	overrideValue, err := decimal.NewFromString(override)
	if err != nil {
		t.Fatal(err)
	}
	if concept != "direct_labor" || basis != "production_minute" || quantityValue.Mul(overrideValue).Round(0).IntPart() != 30_000 {
		t.Fatalf("migrated labor = %s × %s (%s/%s)", quantity, override, concept, basis)
	}
}

func columnExists(t *testing.T, db *sql.DB, table, column string) bool {
	t.Helper()
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, pk int
		var name, dataType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &pk); err != nil {
			t.Fatal(err)
		}
		if name == column {
			return true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return false
}
