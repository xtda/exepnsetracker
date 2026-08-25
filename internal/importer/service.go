package importer

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/andrew/dulcecontrol/internal/repository"
	"github.com/shopspring/decimal"
	"github.com/uptrace/bun"
)

const MaxUploadBytes = 10 << 20

type Service struct{ db *bun.DB }

func New(db *bun.DB) *Service { return &Service{db: db} }

func (s *Service) Preview(ctx context.Context, fileName string, data []byte, userID int64) (*Run, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("selecciona un archivo .xlsx")
	}
	if len(data) > MaxUploadBytes {
		return nil, fmt.Errorf("el archivo supera el límite de 10 MB")
	}
	if !strings.HasSuffix(strings.ToLower(fileName), ".xlsx") {
		return nil, fmt.Errorf("solo se admiten archivos .xlsx")
	}
	dataset, err := ParseXLSX(data)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	var committed int
	if err := s.db.NewSelect().Table("import_runs").Where("file_sha256 = ? AND status = 'committed'", hash).ColumnExpr("COUNT(*)").Scan(ctx, &committed); err != nil {
		return nil, err
	}
	if committed > 0 {
		dataset.Errors = append(dataset.Errors, Issue{"Archivo", 0, "Este mismo archivo ya fue importado"})
	}
	if occupied, err := s.operationalRows(ctx, s.db); err != nil {
		return nil, err
	} else if occupied > 0 {
		dataset.Errors = append(dataset.Errors, Issue{"Aplicación", 0, "La importación completa solo se permite antes de crear ingredientes, productos, pedidos, gastos o costos de producción"})
	}
	payload, _ := json.Marshal(dataset)
	summary, _ := json.Marshal(dataset.Summary())
	warnings, _ := json.Marshal(dataset.Warnings)
	run := &Run{FileName: fileName, FileSHA256: hash, SourceKind: dataset.SourceKind, Status: "preview", PayloadJSON: string(payload), SummaryJSON: string(summary), WarningsJSON: string(warnings), CreatedByUserID: userID}
	if _, err := s.db.NewInsert().Model(run).Exec(ctx); err != nil {
		return nil, err
	}
	hydrateRun(run)
	return run, nil
}

func (s *Service) Runs(ctx context.Context) ([]Run, error) {
	var runs []Run
	if err := s.db.NewSelect().Model(&runs).OrderExpr("created_at DESC, id DESC").Limit(30).Scan(ctx); err != nil {
		return nil, err
	}
	for i := range runs {
		hydrateRun(&runs[i])
	}
	return runs, nil
}

func (s *Service) Run(ctx context.Context, id int64) (*Run, error) {
	run := new(Run)
	if err := s.db.NewSelect().Model(run).Where("id = ?", id).Scan(ctx); err != nil {
		return nil, err
	}
	hydrateRun(run)
	return run, nil
}

func (s *Service) Commit(ctx context.Context, id int64) error {
	run, err := s.Run(ctx, id)
	if err != nil {
		return err
	}
	if run.Status != "preview" {
		return fmt.Errorf("esta importación ya no está pendiente")
	}
	if len(run.Errors) > 0 {
		return fmt.Errorf("corrige los errores detectados antes de importar")
	}
	var d Dataset
	if err := json.Unmarshal([]byte(run.PayloadJSON), &d); err != nil {
		return fmt.Errorf("leer vista previa: %w", err)
	}
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if occupied, err := s.operationalRows(ctx, tx); err != nil {
			return err
		} else if occupied > 0 {
			return fmt.Errorf("ya existen datos operativos; la importación completa fue detenida")
		}
		var duplicate int
		if err := tx.NewSelect().Table("import_runs").Where("file_sha256 = ? AND status = 'committed'", run.FileSHA256).ColumnExpr("COUNT(*)").Scan(ctx, &duplicate); err != nil {
			return err
		}
		if duplicate > 0 {
			return fmt.Errorf("este mismo archivo ya fue importado")
		}
		return s.insertDataset(ctx, tx, run, &d)
	})
}

type queryer interface{ NewSelect() *bun.SelectQuery }

func (s *Service) operationalRows(ctx context.Context, q queryer) (int, error) {
	total := 0
	for _, table := range []string{"ingredients", "products", "production_resources", "customers", "orders", "expenses"} {
		var count int
		if err := q.NewSelect().Table(table).ColumnExpr("COUNT(*)").Scan(ctx, &count); err != nil {
			return 0, err
		}
		total += count
	}
	return total, nil
}

func (s *Service) insertDataset(ctx context.Context, tx bun.Tx, run *Run, d *Dataset) error {
	ingredientIDs := map[string]int64{}
	ingredientUnits := map[string]string{}
	for _, item := range d.Ingredients {
		model := &domain.Ingredient{Name: item.Name, Category: item.Category, CanonicalUnit: item.Unit, Active: true}
		if _, err := tx.NewInsert().Model(model).Exec(ctx); err != nil {
			return fmt.Errorf("ingrediente %s: %w", item.Name, err)
		}
		ingredientIDs[normalize(item.Name)] = model.ID
		ingredientUnits[normalize(item.Name)] = item.Unit
		if err := insertLink(ctx, tx, run.ID, "ingredient", model.ID, item.Sheet, item.Row, item.Name); err != nil {
			return err
		}
	}
	sort.SliceStable(d.IngredientPrices, func(i, j int) bool { return d.IngredientPrices[i].EffectiveFrom < d.IngredientPrices[j].EffectiveFrom })
	for _, item := range d.IngredientPrices {
		id := ingredientIDs[normalize(item.Ingredient)]
		qty, _ := decimal.NewFromString(item.Quantity)
		normalized, err := repository.NormalizePackage(qty, item.Unit, ingredientUnits[normalize(item.Ingredient)])
		if err != nil {
			return fmt.Errorf("precio de %s: %w", item.Ingredient, err)
		}
		date, _ := time.Parse("2006-01-02", item.EffectiveFrom)
		model := &domain.IngredientPrice{IngredientID: id, PackageQuantity: qty, PackageUnit: item.Unit, NormalizedQuantity: normalized, PackageCostCOP: item.CostCOP, NormalizedUnitCost: decimal.NewFromInt(item.CostCOP).Div(normalized), Supplier: item.Supplier, EffectiveFrom: date, Notes: importNote(item.Notes, run.ID)}
		if _, err := tx.NewInsert().Model(model).Exec(ctx); err != nil {
			return fmt.Errorf("historial de %s: %w", item.Ingredient, err)
		}
		if err := insertLink(ctx, tx, run.ID, "ingredient_price", model.ID, item.Sheet, item.Row, item.Ingredient); err != nil {
			return err
		}
	}
	productIDs := map[string]int64{}
	products := map[string]*domain.Product{}
	for _, item := range d.Products {
		model := &domain.Product{Name: item.Name, ProductType: item.ProductType, OutputUnit: item.OutputUnit, YieldIsProvisional: item.Provisional, TargetMarkupBPS: item.MarkupBPS, Active: true}
		if item.SaleUnits != "" {
			v, _ := decimal.NewFromString(item.SaleUnits)
			model.SaleUnitsPerBatch = &v
		}
		if item.OutputQuantity != "" {
			v, _ := decimal.NewFromString(item.OutputQuantity)
			model.OutputQuantityPerBatch = &v
		}
		if _, err := tx.NewInsert().Model(model).Exec(ctx); err != nil {
			return fmt.Errorf("producto %s: %w", item.Name, err)
		}
		productIDs[normalize(item.Name)] = model.ID
		products[normalize(item.Name)] = model
		if err := insertLink(ctx, tx, run.ID, "product", model.ID, item.Sheet, item.Row, item.Name); err != nil {
			return err
		}
	}
	for _, item := range d.Recipes {
		qty, _ := decimal.NewFromString(item.Quantity)
		ingredientID := ingredientIDs[normalize(item.Ingredient)]
		model := &domain.RecipeComponent{ProductID: productIDs[normalize(item.Product)], IngredientID: &ingredientID, QuantityPerBatch: qty, Unit: item.Unit}
		if _, err := tx.NewInsert().Model(model).Exec(ctx); err != nil {
			return fmt.Errorf("receta %s / %s: %w", item.Product, item.Ingredient, err)
		}
		if err := insertLink(ctx, tx, run.ID, "recipe_component", model.ID, item.Sheet, item.Row, item.Product+" / "+item.Ingredient); err != nil {
			return err
		}
	}
	resourceIDs := map[string]int64{}
	for _, item := range d.Resources {
		model := &domain.ProductionResource{Name: item.Name, ConceptCode: item.ConceptCode, CostType: item.CostType, AllocationBasis: "batch", Active: true}
		if _, err := tx.NewInsert().Model(model).Exec(ctx); err != nil {
			return err
		}
		resourceIDs[normalize(item.Name)] = model.ID
		date, _ := time.Parse("2006-01-02", item.EffectiveFrom)
		rate, _ := decimal.NewFromString(item.Rate)
		rateModel := &domain.ProductionResourceRate{ProductionResourceID: model.ID, RateCOPPerBasisUnit: rate, EffectiveFrom: date, BusinessUseBPS: 10000, Notes: fmt.Sprintf("Importado del libro · importación #%d", run.ID)}
		if _, err := tx.NewInsert().Model(rateModel).Exec(ctx); err != nil {
			return err
		}
		if err := insertLink(ctx, tx, run.ID, "production_resource", model.ID, item.Sheet, item.Row, item.Name); err != nil {
			return err
		}
	}
	for _, item := range d.Usages {
		qty, _ := decimal.NewFromString(item.Quantity)
		model := &domain.ProductResourceUsage{ProductID: productIDs[normalize(item.Product)], ProductionResourceID: resourceIDs[normalize(item.Resource)], QuantityPerBatch: qty}
		if _, err := tx.NewInsert().Model(model).Exec(ctx); err != nil {
			return err
		}
	}
	versions := map[string][]domain.ProductVersion{}
	for _, item := range d.Versions {
		product := products[normalize(item.Product)]
		if product == nil {
			return fmt.Errorf("producto de versión desconocido: %s", item.Product)
		}
		date, _ := time.Parse("2006-01-02", item.EffectiveFrom)
		model := domain.ProductVersion{ProductID: product.ID, EffectiveFrom: date, SaleUnitsPerBatchSnapshot: product.SaleUnitsPerBatch, OutputQuantityPerBatchSnapshot: product.OutputQuantityPerBatch, OutputUnitSnapshot: product.OutputUnit, BatchCostCOP: item.BatchCostCOP, SalePricePerUnitCOP: item.SalePriceCOP, TargetMarkupBPSSnapshot: product.TargetMarkupBPS, Notes: fmt.Sprintf("Costo histórico importado desde Excel · importación #%d", run.ID)}
		if product.ProductType == "sellable" {
			model.CostPerSaleUnitCOP = item.UnitCostCOP
		} else if product.OutputQuantityPerBatch != nil && product.OutputQuantityPerBatch.IsPositive() {
			v := decimal.NewFromInt(item.BatchCostCOP).Div(*product.OutputQuantityPerBatch)
			model.CostPerOutputUnitCOP = &v
		}
		if _, err := tx.NewInsert().Model(&model).Exec(ctx); err != nil {
			return fmt.Errorf("versión de %s: %w", item.Product, err)
		}
		component := &domain.ProductVersionComponent{ProductVersionID: model.ID, ComponentType: "rounding_adjustment", ComponentNameSnapshot: "Costo histórico importado desde Excel", BatchAmountCOP: item.BatchCostCOP}
		if _, err := tx.NewInsert().Model(component).Exec(ctx); err != nil {
			return err
		}
		versions[normalize(item.Product)] = append(versions[normalize(item.Product)], model)
		if err := insertLink(ctx, tx, run.ID, "product_version", model.ID, item.Sheet, item.Row, item.Product); err != nil {
			return err
		}
	}
	for key := range versions {
		sort.Slice(versions[key], func(i, j int) bool { return versions[key][i].EffectiveFrom.Before(versions[key][j].EffectiveFrom) })
	}
	customerIDs := map[string]int64{}
	for _, item := range d.Orders {
		key := normalize(item.Customer)
		if key == "" || customerIDs[key] != 0 {
			continue
		}
		customer := &domain.Customer{Name: strings.TrimSpace(item.Customer), Active: true}
		if _, err := tx.NewInsert().Model(customer).Exec(ctx); err != nil {
			return fmt.Errorf("cliente %s: %w", item.Customer, err)
		}
		customerIDs[key] = customer.ID
		if err := insertLink(ctx, tx, run.ID, "customer", customer.ID, item.Sheet, item.Row, item.Customer); err != nil {
			return err
		}
	}
	for _, item := range d.Orders {
		date, _ := time.Parse("2006-01-02", item.OrderedOn)
		product := products[normalize(item.Product)]
		version, ok := versionAt(versions[normalize(item.Product)], date)
		if !ok {
			return fmt.Errorf("%s no tiene costo vigente para el pedido de %s", item.Product, item.OrderedOn)
		}
		order := &domain.Order{CustomerID: customerIDs[normalize(item.Customer)], CustomerName: item.Customer, OrderedOn: date, Status: item.Status, DeliveryFeeCOP: item.DeliveryFeeCOP, Notes: item.Notes}
		if item.Status == "completed" {
			t := date
			order.CompletedAt = &t
		} else if item.Status == "cancelled" {
			t := date
			order.CancelledAt = &t
		}
		if _, err := tx.NewInsert().Model(order).Exec(ctx); err != nil {
			return err
		}
		qty, _ := decimal.NewFromString(item.Quantity)
		price := int64(0)
		if item.UnitPriceCOP != nil {
			price = *item.UnitPriceCOP
		}
		cost := int64(0)
		if version.CostPerSaleUnitCOP != nil {
			cost = *version.CostPerSaleUnitCOP
		}
		if item.UnitCostCOP != nil {
			cost = *item.UnitCostCOP
		}
		line := &domain.OrderItem{OrderID: order.ID, ProductID: product.ID, ProductNameSnapshot: product.Name, Quantity: qty, UnitPriceCOP: price, UnitCostSnapshotCOP: cost, ProductCostPriceHistoryID: version.ID}
		if _, err := tx.NewInsert().Model(line).Exec(ctx); err != nil {
			return err
		}
		component := &domain.OrderItemCostComponent{OrderItemID: line.ID, ComponentType: "rounding_adjustment", ComponentNameSnapshot: "Costo histórico importado desde Excel", AmountPerUnitCOP: cost}
		if _, err := tx.NewInsert().Model(component).Exec(ctx); err != nil {
			return err
		}
		if err := insertLink(ctx, tx, run.ID, "order", order.ID, item.Sheet, item.Row, item.Customer); err != nil {
			return err
		}
	}
	categoryIDs := map[string]int64{}
	var categories []domain.ExpenseCategory
	if err := tx.NewSelect().Model(&categories).Scan(ctx); err != nil {
		return err
	}
	for _, c := range categories {
		categoryIDs[normalize(c.Name)] = c.ID
	}
	for _, item := range d.Expenses {
		categoryID := categoryIDs[normalize(item.Category)]
		if categoryID == 0 {
			return fmt.Errorf("categoría de gasto desconocida: %s", item.Category)
		}
		date, _ := time.Parse("2006-01-02", item.IncurredOn)
		paid := date
		model := &domain.Expense{IncurredOn: date, PaidOn: &paid, Supplier: item.Supplier, ExpenseCategoryID: categoryID, Description: item.Description, SubtotalCOP: item.SubtotalCOP, TaxCOP: item.TaxCOP, TotalCOP: item.TotalCOP, BusinessUseBPS: 10000}
		if _, err := tx.NewInsert().Model(model).Exec(ctx); err != nil {
			return err
		}
		if err := insertLink(ctx, tx, run.ID, "expense", model.ID, item.Sheet, item.Row, item.Description); err != nil {
			return err
		}
	}
	now := time.Now()
	result, err := tx.ExecContext(ctx, "UPDATE import_runs SET status = 'committed', committed_at = ? WHERE id = ? AND status = 'preview'", now, run.ID)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return sql.ErrNoRows
	}
	return nil
}

func versionAt(items []domain.ProductVersion, at time.Time) (domain.ProductVersion, bool) {
	var chosen domain.ProductVersion
	ok := false
	for _, item := range items {
		if !item.EffectiveFrom.After(at) {
			chosen = item
			ok = true
		}
	}
	return chosen, ok
}
func importNote(notes string, runID int64) string {
	prefix := fmt.Sprintf("Importado desde Excel · importación #%d", runID)
	if strings.TrimSpace(notes) == "" {
		return prefix
	}
	return strings.TrimSpace(notes) + " · " + prefix
}
func insertLink(ctx context.Context, tx bun.Tx, runID int64, entityType string, entityID int64, sheet string, row int, key string) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO import_entity_links (import_run_id, entity_type, entity_id, source_sheet, source_row, source_key) VALUES (?, ?, ?, ?, ?, ?)", runID, entityType, entityID, sheet, row, key)
	return err
}
