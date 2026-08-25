package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/uptrace/bun"
)

func requireRecord(ctx context.Context, tx bun.Tx, table string, id int64) error {
	var count int
	if err := tx.NewSelect().Table(table).ColumnExpr("COUNT(*)").Where("id = ?", id).Scan(ctx, &count); err != nil {
		return err
	}
	if count == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func dependencyCount(ctx context.Context, tx bun.Tx, query string, id int64) (int, error) {
	var count int
	if err := tx.QueryRowContext(ctx, query, id).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) DeleteIngredient(ctx context.Context, id int64) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := requireRecord(ctx, tx, "ingredients", id); err != nil {
			return err
		}
		queries := []string{
			`SELECT COUNT(*) FROM recipe_components WHERE ingredient_id = ?`,
			`SELECT COUNT(*) FROM product_cost_version_components c JOIN ingredient_price_history p ON p.id = c.source_ingredient_price_id WHERE p.ingredient_id = ?`,
			`SELECT COUNT(*) FROM order_item_cost_components c JOIN ingredient_price_history p ON p.id = c.ingredient_price_history_id WHERE p.ingredient_id = ?`,
		}
		for _, query := range queries {
			count, err := dependencyCount(ctx, tx, query, id)
			if err != nil {
				return err
			}
			if count > 0 {
				return fmt.Errorf("no puedes eliminar este ingrediente porque se usa en recetas o historial de costos")
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM import_entity_links WHERE (entity_type = 'ingredient' AND entity_id = ?) OR (entity_type = 'ingredient_price' AND entity_id IN (SELECT id FROM ingredient_price_history WHERE ingredient_id = ?))`, id, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE ingredient_price_history SET supersedes_price_id = NULL WHERE ingredient_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM ingredient_price_history WHERE ingredient_id = ?`, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM ingredients WHERE id = ?`, id)
		return err
	})
}

func (s *Store) DeleteProductionResource(ctx context.Context, id int64) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := requireRecord(ctx, tx, "production_resources", id); err != nil {
			return err
		}
		queries := []string{
			`SELECT COUNT(*) FROM product_resource_usage WHERE production_resource_id = ?`,
			`SELECT COUNT(*) FROM product_cost_version_components c JOIN production_resource_rate_history r ON r.id = c.source_resource_rate_id WHERE r.production_resource_id = ?`,
			`SELECT COUNT(*) FROM order_item_cost_components c JOIN production_resource_rate_history r ON r.id = c.production_resource_rate_history_id WHERE r.production_resource_id = ?`,
		}
		for _, query := range queries {
			count, err := dependencyCount(ctx, tx, query, id)
			if err != nil {
				return err
			}
			if count > 0 {
				return fmt.Errorf("no puedes eliminar este costo porque se usa en productos o historial de costos")
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE expenses SET production_resource_id = NULL WHERE production_resource_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM import_entity_links WHERE entity_type = 'production_resource' AND entity_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE production_resource_rate_history SET supersedes_rate_id = NULL WHERE production_resource_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM production_resource_rate_history WHERE production_resource_id = ?`, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM production_resources WHERE id = ?`, id)
		return err
	})
}

func (s *Store) DeleteOrder(ctx context.Context, id int64) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := requireRecord(ctx, tx, "orders", id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE expenses SET order_id = NULL WHERE order_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM payments WHERE order_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM import_entity_links WHERE entity_type = 'order' AND entity_id = ?`, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM orders WHERE id = ?`, id)
		return err
	})
}

func (s *Store) DeleteCustomer(ctx context.Context, id int64) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := requireRecord(ctx, tx, "customers", id); err != nil {
			return err
		}
		count, err := dependencyCount(ctx, tx, `SELECT COUNT(*) FROM orders WHERE customer_id = ?`, id)
		if err != nil {
			return err
		}
		if count > 0 {
			return fmt.Errorf("no puedes eliminar este cliente porque tiene pedidos registrados")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM import_entity_links WHERE entity_type = 'customer' AND entity_id = ?`, id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM customers WHERE id = ?`, id)
		return err
	})
}
