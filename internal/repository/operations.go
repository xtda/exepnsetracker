package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/shopspring/decimal"
	"github.com/uptrace/bun"
)

type OrderItemInput struct {
	ProductID    int64
	Quantity     decimal.Decimal
	UnitPriceCOP *int64
}

func (s *Store) CreateOrder(ctx context.Context, order *domain.Order, inputs []OrderItemInput) error {
	if len(inputs) == 0 {
		return fmt.Errorf("order requires at least one item")
	}
	order.Status = "in_progress"
	order.CompletedAt = nil
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := resolveOrderCustomer(ctx, tx, order); err != nil {
			return err
		}
		if _, err := tx.NewInsert().Model(order).Exec(ctx); err != nil {
			return err
		}
		for _, input := range inputs {
			if !input.Quantity.IsPositive() {
				return fmt.Errorf("quantity must be positive")
			}
			product := new(domain.Product)
			if err := tx.NewSelect().Model(product).Where("id = ?", input.ProductID).Where("active = 1").Scan(ctx); err != nil {
				return err
			}
			version := new(domain.ProductVersion)
			if err := tx.NewSelect().Model(version).
				Where("product_id = ?", input.ProductID).
				Where("superseded_at IS NULL").
				Where("effective_from <= ?", order.OrderedOn).
				OrderExpr("effective_from DESC, created_at DESC").Limit(1).Scan(ctx); err != nil {
				return fmt.Errorf("%s has no published version for %s: %w", product.Name, order.OrderedOn.Format("2006-01-02"), err)
			}
			if version.CostPerSaleUnitCOP == nil || version.SalePricePerUnitCOP == nil {
				return fmt.Errorf("%s is not sellable", product.Name)
			}
			price := *version.SalePricePerUnitCOP
			if input.UnitPriceCOP != nil {
				price = *input.UnitPriceCOP
			}
			item := &domain.OrderItem{
				OrderID:                   order.ID,
				ProductID:                 product.ID,
				ProductNameSnapshot:       product.Name,
				Quantity:                  input.Quantity,
				UnitPriceCOP:              price,
				UnitCostSnapshotCOP:       *version.CostPerSaleUnitCOP,
				ProductCostPriceHistoryID: version.ID,
			}
			if _, err := tx.NewInsert().Model(item).Exec(ctx); err != nil {
				return err
			}
			var versionComponents []domain.ProductVersionComponent
			if err := tx.NewSelect().Model(&versionComponents).Where("product_cost_price_history_id = ?", version.ID).OrderExpr("id").Scan(ctx); err != nil {
				return err
			}
			if err := copyOrderComponents(ctx, tx, item, version, versionComponents); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) UpdateOrder(ctx context.Context, order *domain.Order, inputs []OrderItemInput) error {
	if len(inputs) == 0 {
		return fmt.Errorf("order requires at least one item")
	}
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := resolveOrderCustomer(ctx, tx, order); err != nil {
			return err
		}
		if _, err := tx.NewUpdate().Model(order).Column("customer_id", "customer_name_snapshot", "customer_phone_snapshot", "ordered_on", "delivery_at", "status", "delivery_fee_cop", "notes").Set("updated_at = CURRENT_TIMESTAMP").WherePK().Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.NewDelete().Model((*domain.OrderItem)(nil)).Where("order_id = ?", order.ID).Exec(ctx); err != nil {
			return err
		}
		for _, input := range inputs {
			if !input.Quantity.IsPositive() {
				return fmt.Errorf("quantity must be positive")
			}
			product := new(domain.Product)
			if err := tx.NewSelect().Model(product).Where("id = ?", input.ProductID).Where("active = 1").Scan(ctx); err != nil {
				return err
			}
			version := new(domain.ProductVersion)
			if err := tx.NewSelect().Model(version).Where("product_id = ?", input.ProductID).Where("superseded_at IS NULL").Where("effective_from <= ?", order.OrderedOn).OrderExpr("effective_from DESC, created_at DESC").Limit(1).Scan(ctx); err != nil {
				return fmt.Errorf("%s has no published version for %s: %w", product.Name, order.OrderedOn.Format("2006-01-02"), err)
			}
			if version.CostPerSaleUnitCOP == nil || version.SalePricePerUnitCOP == nil {
				return fmt.Errorf("%s is not sellable", product.Name)
			}
			price := *version.SalePricePerUnitCOP
			if input.UnitPriceCOP != nil {
				price = *input.UnitPriceCOP
			}
			item := &domain.OrderItem{OrderID: order.ID, ProductID: product.ID, ProductNameSnapshot: product.Name, Quantity: input.Quantity, UnitPriceCOP: price, UnitCostSnapshotCOP: *version.CostPerSaleUnitCOP, ProductCostPriceHistoryID: version.ID}
			if _, err := tx.NewInsert().Model(item).Exec(ctx); err != nil {
				return err
			}
			var components []domain.ProductVersionComponent
			if err := tx.NewSelect().Model(&components).Where("product_cost_price_history_id = ?", version.ID).OrderExpr("id").Scan(ctx); err != nil {
				return err
			}
			if err := copyOrderComponents(ctx, tx, item, version, components); err != nil {
				return err
			}
		}
		return nil
	})
}

func copyOrderComponents(ctx context.Context, tx bun.Tx, item *domain.OrderItem, version *domain.ProductVersion, components []domain.ProductVersionComponent) error {
	if version.SaleUnitsPerBatchSnapshot == nil || !version.SaleUnitsPerBatchSnapshot.IsPositive() {
		return fmt.Errorf("product version has no sale units")
	}
	total := int64(0)
	for _, source := range components {
		amount := decimal.NewFromInt(source.BatchAmountCOP).Div(*version.SaleUnitsPerBatchSnapshot).Round(0).IntPart()
		component := &domain.OrderItemCostComponent{
			OrderItemID:                     item.ID,
			ComponentType:                   source.ComponentType,
			ComponentNameSnapshot:           source.ComponentNameSnapshot,
			AmountPerUnitCOP:                amount,
			IngredientPriceHistoryID:        source.SourceIngredientPriceID,
			ProductionResourceRateHistoryID: source.SourceResourceRateID,
		}
		if _, err := tx.NewInsert().Model(component).Exec(ctx); err != nil {
			return err
		}
		total += amount
	}
	if adjustment := item.UnitCostSnapshotCOP - total; adjustment != 0 {
		component := &domain.OrderItemCostComponent{
			OrderItemID:           item.ID,
			ComponentType:         "rounding_adjustment",
			ComponentNameSnapshot: "Ajuste de redondeo",
			AmountPerUnitCOP:      adjustment,
		}
		if _, err := tx.NewInsert().Model(component).Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Orders(ctx context.Context, status, query string) ([]domain.OrderSummary, error) {
	var rows []domain.OrderSummary
	q := s.db.NewSelect().TableExpr("orders AS o").
		ColumnExpr("o.id, o.customer_name_snapshot AS customer_name, o.ordered_on, o.delivery_at, o.completed_at, o.status").
		ColumnExpr("CAST(ROUND(COALESCE(SUM(CAST(oi.quantity AS REAL) * oi.unit_price_cop), 0)) AS INTEGER) + o.delivery_fee_cop AS total_cop").
		ColumnExpr("CAST(ROUND(COALESCE(SUM(CAST(oi.quantity AS REAL) * oi.unit_cost_snapshot_cop), 0)) AS INTEGER) AS production_cost").
		ColumnExpr("GROUP_CONCAT(oi.product_name_snapshot, ', ') AS product_names").
		Join("LEFT JOIN order_items AS oi ON oi.order_id = o.id").
		GroupExpr("o.id").OrderExpr("COALESCE(o.delivery_at, o.ordered_on) DESC, o.id DESC")
	if status != "" {
		q.Where("o.status = ?", status)
	}
	if query != "" {
		term := "%" + strings.TrimSpace(query) + "%"
		q.Where("(o.customer_name_snapshot LIKE ? OR oi.product_name_snapshot LIKE ?)", term, term)
	}
	if err := q.Scan(ctx, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Store) Order(ctx context.Context, id int64) (*domain.Order, error) {
	order := new(domain.Order)
	if err := s.db.NewSelect().Model(order).Where("id = ?", id).Scan(ctx); err != nil {
		return nil, err
	}
	order.Customer = new(domain.Customer)
	if err := s.db.NewSelect().Model(order.Customer).Where("id = ?", order.CustomerID).Scan(ctx); err != nil {
		return nil, err
	}
	if err := s.db.NewSelect().Model(&order.Items).Where("order_id = ?", id).OrderExpr("id").Scan(ctx); err != nil {
		return nil, err
	}
	for i := range order.Items {
		if err := s.db.NewSelect().Model(&order.Items[i].Components).Where("order_item_id = ?", order.Items[i].ID).OrderExpr("id").Scan(ctx); err != nil {
			return nil, err
		}
	}
	return order, nil
}

func (s *Store) CompleteOrder(ctx context.Context, id int64, now time.Time) error {
	result, err := s.db.NewUpdate().Model((*domain.Order)(nil)).
		Set("status = 'completed'").
		Set("completed_at = ?", now).
		Set("updated_at = CURRENT_TIMESTAMP").
		Where("id = ?", id).
		Where("status = 'in_progress'").
		Exec(ctx)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return fmt.Errorf("solo un pedido en proceso se puede completar")
	}
	return nil
}

func OrderTotals(order *domain.Order) (total, cost int64) {
	total = order.DeliveryFeeCOP
	for _, item := range order.Items {
		total += item.Quantity.Mul(decimal.NewFromInt(item.UnitPriceCOP)).Round(0).IntPart()
		cost += item.Quantity.Mul(decimal.NewFromInt(item.UnitCostSnapshotCOP)).Round(0).IntPart()
	}
	return total, cost
}

func (s *Store) ExpenseCategories(ctx context.Context, activeOnly bool) ([]domain.ExpenseCategory, error) {
	var categories []domain.ExpenseCategory
	query := s.db.NewSelect().Model(&categories).OrderExpr("sort_order, name COLLATE NOCASE")
	if activeOnly {
		query.Where("active = 1")
	}
	err := query.Scan(ctx)
	return categories, err
}

func (s *Store) UpdateExpenseCategory(ctx context.Context, id int64, active bool, sortOrder int) error {
	_, err := s.db.NewUpdate().Model((*domain.ExpenseCategory)(nil)).Set("active = ?", active).Set("sort_order = ?", sortOrder).Set("updated_at = CURRENT_TIMESTAMP").Where("id = ?", id).Exec(ctx)
	return err
}

func (s *Store) Expenses(ctx context.Context, from, to *time.Time, categoryID int64) ([]domain.Expense, error) {
	var expenses []domain.Expense
	query := s.db.NewSelect().Model(&expenses).Where("voided_at IS NULL").OrderExpr("incurred_on DESC, id DESC")
	if from != nil {
		query.Where("incurred_on >= ?", *from)
	}
	if to != nil {
		query.Where("incurred_on < ?", *to)
	}
	if categoryID > 0 {
		query.Where("expense_category_id = ?", categoryID)
	}
	if err := query.Scan(ctx); err != nil {
		return nil, err
	}
	for i := range expenses {
		category := new(domain.ExpenseCategory)
		if err := s.db.NewSelect().Model(category).Where("id = ?", expenses[i].ExpenseCategoryID).Scan(ctx); err != nil {
			return nil, err
		}
		expenses[i].Category = category
	}
	return expenses, nil
}

func (s *Store) CreateExpense(ctx context.Context, expense *domain.Expense) error {
	if expense.TotalCOP != expense.SubtotalCOP+expense.TaxCOP {
		return fmt.Errorf("expense total must equal subtotal plus tax")
	}
	_, err := s.db.NewInsert().Model(expense).Exec(ctx)
	return err
}

func (s *Store) Expense(ctx context.Context, id int64) (*domain.Expense, error) {
	expense := new(domain.Expense)
	if err := s.db.NewSelect().Model(expense).Where("id = ?", id).Scan(ctx); err != nil {
		return nil, err
	}
	return expense, nil
}

func (s *Store) UpdateExpense(ctx context.Context, expense *domain.Expense) error {
	if expense.TotalCOP != expense.SubtotalCOP+expense.TaxCOP {
		return fmt.Errorf("expense total must equal subtotal plus tax")
	}
	_, err := s.db.NewUpdate().Model(expense).Column("incurred_on", "paid_on", "supplier", "expense_category_id", "description", "subtotal_cop", "tax_cop", "total_cop", "business_use_bps", "production_resource_id", "order_id").Set("updated_at = CURRENT_TIMESTAMP").WherePK().Where("voided_at IS NULL").Exec(ctx)
	return err
}

func (s *Store) VoidExpense(ctx context.Context, id int64, now time.Time) error {
	_, err := s.db.NewUpdate().Model((*domain.Expense)(nil)).Set("voided_at = ?", now).Set("updated_at = CURRENT_TIMESTAMP").Where("id = ?", id).Where("voided_at IS NULL").Exec(ctx)
	return err
}

func (s *Store) Dashboard(ctx context.Context, month time.Time) (domain.DashboardMetrics, []domain.MonthlyPoint, []domain.ExpenseCategoryTotal, error) {
	start := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, month.Location())
	end := start.AddDate(0, 1, 0)
	metrics := domain.DashboardMetrics{Month: start}
	if err := s.scanDashboardMetrics(ctx, &metrics, start, end); err != nil {
		return metrics, nil, nil, err
	}
	points := make([]domain.MonthlyPoint, 0, 12)
	for i := -11; i <= 0; i++ {
		pointStart := start.AddDate(0, i, 0)
		pointEnd := pointStart.AddDate(0, 1, 0)
		point := domain.DashboardMetrics{}
		if err := s.scanDashboardMetrics(ctx, &point, pointStart, pointEnd); err != nil {
			return metrics, nil, nil, err
		}
		points = append(points, domain.MonthlyPoint{
			MonthLabel: pointStart.Format("Jan 2006"), SalesCOP: point.RealizedSalesCOP,
			ProductionCostCOP: point.StandardProductionCOP, ProductionMarginCOP: point.ProductionMarginCOP,
			CollectionsCOP: point.CollectionsCOP, PaidExpensesCOP: point.PaidExpensesCOP, CashMovementCOP: point.CashMovementCOP,
		})
	}
	var categories []domain.ExpenseCategoryTotal
	if err := s.db.NewSelect().TableExpr("expenses AS e").
		ColumnExpr("c.name").
		ColumnExpr("COALESCE(SUM(e.total_cop * e.business_use_bps / 10000), 0) AS total_cop").
		Join("JOIN expense_categories AS c ON c.id = e.expense_category_id").
		Where("e.voided_at IS NULL").Where("e.incurred_on >= ? AND e.incurred_on < ?", start, end).
		GroupExpr("c.id").OrderExpr("total_cop DESC").Scan(ctx, &categories); err != nil {
		return metrics, nil, nil, err
	}
	return metrics, points, categories, nil
}

func (s *Store) scanDashboardMetrics(ctx context.Context, metrics *domain.DashboardMetrics, start, end time.Time) error {
	row := struct {
		Sales, Cost, Collections, PaidExpenses, WorkbookSales, IncurredExpenses, InProgressValue, CompletedCount, ActualProductionExpenses, UnpaidExpenses int64
	}{}
	queries := []struct {
		dest *int64
		sql  string
		args []any
	}{
		{&row.Sales, `SELECT CAST(ROUND(COALESCE(SUM(CAST(oi.quantity AS REAL) * oi.unit_price_cop),0)) AS INTEGER) FROM orders o JOIN order_items oi ON oi.order_id=o.id WHERE o.status='completed' AND o.ordered_on>=? AND o.ordered_on<?`, []any{start, end}},
		{&row.Cost, `SELECT CAST(ROUND(COALESCE(SUM(CAST(oi.quantity AS REAL) * oi.unit_cost_snapshot_cop),0)) AS INTEGER) FROM orders o JOIN order_items oi ON oi.order_id=o.id WHERE o.status='completed' AND o.ordered_on>=? AND o.ordered_on<?`, []any{start, end}},
		{&row.Collections, `SELECT CAST(ROUND(COALESCE(SUM(order_total),0)) AS INTEGER) FROM (SELECT COALESCE(SUM(CAST(oi.quantity AS REAL) * oi.unit_price_cop),0) + o.delivery_fee_cop AS order_total FROM orders o LEFT JOIN order_items oi ON oi.order_id=o.id WHERE o.status='completed' AND o.completed_at>=? AND o.completed_at<? GROUP BY o.id)`, []any{start, end}},
		{&row.PaidExpenses, `SELECT COALESCE(SUM(total_cop * business_use_bps / 10000),0) FROM expenses WHERE voided_at IS NULL AND paid_on>=? AND paid_on<?`, []any{start, end}},
		{&row.WorkbookSales, `SELECT CAST(ROUND(COALESCE(SUM(order_total),0)) AS INTEGER) FROM (SELECT COALESCE(SUM(CAST(oi.quantity AS REAL) * oi.unit_price_cop),0) + o.delivery_fee_cop AS order_total FROM orders o LEFT JOIN order_items oi ON oi.order_id=o.id WHERE o.status<>'cancelled' AND o.ordered_on>=? AND o.ordered_on<? GROUP BY o.id)`, []any{start, end}},
		{&row.IncurredExpenses, `SELECT COALESCE(SUM(total_cop * business_use_bps / 10000),0) FROM expenses WHERE voided_at IS NULL AND incurred_on>=? AND incurred_on<?`, []any{start, end}},
		{&row.InProgressValue, `SELECT CAST(ROUND(COALESCE(SUM((SELECT COALESCE(SUM(CAST(oi.quantity AS REAL) * oi.unit_price_cop),0) FROM order_items oi WHERE oi.order_id=o.id) + o.delivery_fee_cop),0)) AS INTEGER) FROM orders o WHERE o.status='in_progress'`, nil},
		{&row.CompletedCount, `SELECT COUNT(*) FROM orders WHERE status='completed' AND ordered_on>=? AND ordered_on<?`, []any{start, end}},
		{&row.ActualProductionExpenses, `SELECT COALESCE(SUM(e.total_cop * e.business_use_bps / 10000),0) FROM expenses e JOIN expense_categories c ON c.id=e.expense_category_id WHERE e.voided_at IS NULL AND c.cost_treatment IN ('material_purchase','production_overhead','order_specific') AND e.incurred_on>=? AND e.incurred_on<?`, []any{start, end}},
		{&row.UnpaidExpenses, `SELECT COALESCE(SUM(total_cop * business_use_bps / 10000),0) FROM expenses WHERE voided_at IS NULL AND paid_on IS NULL`, nil},
	}
	for _, query := range queries {
		if err := s.db.NewRaw(query.sql, query.args...).Scan(ctx, query.dest); err != nil && err != sql.ErrNoRows {
			return err
		}
	}
	metrics.RealizedSalesCOP = row.Sales
	metrics.StandardProductionCOP = row.Cost
	metrics.ProductionMarginCOP = row.Sales - row.Cost
	metrics.CollectionsCOP = row.Collections
	metrics.PaidExpensesCOP = row.PaidExpenses
	metrics.CashMovementCOP = row.Collections - row.PaidExpenses
	metrics.WorkbookSalesCOP = row.WorkbookSales
	metrics.IncurredExpensesCOP = row.IncurredExpenses
	metrics.SalesVsExpensesCOP = row.WorkbookSales - row.IncurredExpenses
	metrics.InProgressOrderValueCOP = row.InProgressValue
	metrics.ActualProductionExpensesCOP = row.ActualProductionExpenses
	metrics.ProductionCostVarianceCOP = row.ActualProductionExpenses - row.Cost
	metrics.UnpaidExpensesCOP = row.UnpaidExpenses
	metrics.CompletedOrderCount = row.CompletedCount
	if row.CompletedCount > 0 {
		metrics.AverageOrderValueCOP = row.Sales / row.CompletedCount
	}
	if row.Sales > 0 {
		metrics.ProductionMarginPercent = float64(row.Sales-row.Cost) / float64(row.Sales)
	}
	return nil
}
