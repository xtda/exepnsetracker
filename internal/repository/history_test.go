package repository_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/andrew/dulcecontrol/internal/catalog"
	"github.com/andrew/dulcecontrol/internal/database"
	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/andrew/dulcecontrol/internal/repository"
	"github.com/shopspring/decimal"
)

func openStore(t *testing.T) (*repository.Store, *database.DB) {
	t.Helper()
	db, err := database.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return repository.New(db.Bun), db
}

func TestCompletingOrderAlsoMarksItPaidWithoutPaymentRows(t *testing.T) {
	ctx := context.Background()
	store, db := openStore(t)
	at := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	units := decimal.NewFromInt(1)
	cost := int64(40)
	sale := int64(100)
	product := &domain.Product{Name: "Brownie", ProductType: "sellable", SaleUnitsPerBatch: &units, Active: true}
	if err := store.CreateProduct(ctx, product); err != nil {
		t.Fatal(err)
	}
	version := &domain.ProductVersion{ProductID: product.ID, EffectiveFrom: at, SaleUnitsPerBatchSnapshot: &units, BatchCostCOP: 40, CostPerSaleUnitCOP: &cost, SalePricePerUnitCOP: &sale}
	if err := store.InsertProductVersion(ctx, version, nil); err != nil {
		t.Fatal(err)
	}
	order := &domain.Order{CustomerName: "Dora", OrderedOn: at}
	if err := store.CreateOrder(ctx, order, []repository.OrderItemInput{{ProductID: product.ID, Quantity: units}}); err != nil {
		t.Fatal(err)
	}
	if order.Status != "in_progress" {
		t.Fatalf("new order status = %q", order.Status)
	}
	completedAt := at.Add(2 * time.Hour)
	if err := store.CompleteOrder(ctx, order.ID, completedAt); err != nil {
		t.Fatal(err)
	}
	reloaded, err := store.Order(ctx, order.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Status != "completed" || reloaded.CompletedAt == nil || !reloaded.CompletedAt.Equal(completedAt) {
		t.Fatalf("completed order = status %q at %v", reloaded.Status, reloaded.CompletedAt)
	}
	if err := store.CompleteOrder(ctx, order.ID, completedAt.Add(time.Hour)); err == nil {
		t.Fatal("expected second completion to be rejected")
	}
	count, err := db.Bun.NewSelect().Table("payments").Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("payment rows = %d, want 0", count)
	}
}

func TestCustomerReuseAndOrderContactSnapshots(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)
	at := time.Date(2026, 7, 11, 0, 0, 0, 0, time.UTC)
	units := decimal.NewFromInt(1)
	cost := int64(40)
	sale := int64(100)
	product := &domain.Product{Name: "Galleta", ProductType: "sellable", SaleUnitsPerBatch: &units, Active: true}
	if err := store.CreateProduct(ctx, product); err != nil {
		t.Fatal(err)
	}
	version := &domain.ProductVersion{ProductID: product.ID, EffectiveFrom: at, SaleUnitsPerBatchSnapshot: &units, BatchCostCOP: cost, CostPerSaleUnitCOP: &cost, SalePricePerUnitCOP: &sale}
	if err := store.InsertProductVersion(ctx, version, nil); err != nil {
		t.Fatal(err)
	}

	first := &domain.Order{Customer: &domain.Customer{Name: "Ana", Phone: "300 123"}, OrderedOn: at, Status: "confirmed"}
	if err := store.CreateOrder(ctx, first, []repository.OrderItemInput{{ProductID: product.ID, Quantity: units}}); err != nil {
		t.Fatal(err)
	}
	second := &domain.Order{Customer: &domain.Customer{Name: " ana ", Phone: "300 123"}, OrderedOn: at, Status: "confirmed"}
	if err := store.CreateOrder(ctx, second, []repository.OrderItemInput{{ProductID: product.ID, Quantity: units}}); err != nil {
		t.Fatal(err)
	}
	if second.CustomerID != first.CustomerID {
		t.Fatalf("customer IDs differ: %d and %d", first.CustomerID, second.CustomerID)
	}

	customer, err := store.Customer(ctx, first.CustomerID)
	if err != nil {
		t.Fatal(err)
	}
	customer.Name = "Ana María"
	customer.Phone = "311 999"
	if err := store.UpdateCustomer(ctx, customer); err != nil {
		t.Fatal(err)
	}
	reloaded, err := store.Order(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.CustomerName != "Ana" || reloaded.CustomerPhone != "300 123" {
		t.Fatalf("historical contact changed: %q / %q", reloaded.CustomerName, reloaded.CustomerPhone)
	}
	if reloaded.Customer.Name != "Ana María" {
		t.Fatalf("current customer name = %q", reloaded.Customer.Name)
	}
}

func TestHistoricalOrderSnapshotsSurviveIngredientPriceChanges(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)
	service := catalog.New(store)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	ingredient := &domain.Ingredient{Name: "Harina", Category: "Secos", CanonicalUnit: "g", Active: true}
	price := &domain.IngredientPrice{PackageQuantity: decimal.NewFromInt(1), PackageUnit: "kg", PackageCostCOP: 10_000, EffectiveFrom: base}
	if err := service.CreateIngredient(ctx, ingredient, price); err != nil {
		t.Fatal(err)
	}

	units := decimal.NewFromInt(10)
	markup := int64(5000)
	product := &domain.Product{Name: "Torta", ProductType: "sellable", SaleUnitsPerBatch: &units, LaborMinutesPerBatch: 0, TargetMarkupBPS: &markup, Active: true}
	if err := store.CreateProduct(ctx, product); err != nil {
		t.Fatal(err)
	}
	if err := service.ReplaceRecipe(ctx, product.ID, []domain.RecipeComponent{{IngredientID: &ingredient.ID, QuantityPerBatch: decimal.NewFromInt(100), Unit: "g"}}); err != nil {
		t.Fatal(err)
	}
	firstPrice := int64(200)
	version1, err := service.PublishVersion(ctx, product.ID, base.AddDate(0, 0, 1), &firstPrice, "inicial")
	if err != nil {
		t.Fatal(err)
	}
	if got := *version1.CostPerSaleUnitCOP; got != 100 {
		t.Fatalf("first unit cost = %d, want 100", got)
	}

	oldOrder := &domain.Order{CustomerName: "Ana", OrderedOn: base.AddDate(0, 0, 1), Status: "confirmed"}
	if err := store.CreateOrder(ctx, oldOrder, []repository.OrderItemInput{{ProductID: product.ID, Quantity: decimal.NewFromInt(1)}}); err != nil {
		t.Fatal(err)
	}

	newPrice := &domain.IngredientPrice{PackageQuantity: decimal.NewFromInt(1), PackageUnit: "kg", PackageCostCOP: 20_000, EffectiveFrom: base.AddDate(0, 0, 2)}
	if err := service.AddIngredientPrice(ctx, ingredient.ID, newPrice); err != nil {
		t.Fatal(err)
	}
	secondPrice := int64(350)
	version2, err := service.PublishVersion(ctx, product.ID, base.AddDate(0, 0, 2), &secondPrice, "aumento")
	if err != nil {
		t.Fatal(err)
	}
	if got := *version2.CostPerSaleUnitCOP; got != 200 {
		t.Fatalf("second unit cost = %d, want 200", got)
	}

	reloaded, err := store.Order(ctx, oldOrder.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Items[0].UnitCostSnapshotCOP; got != 100 {
		t.Fatalf("historical cost changed to %d", got)
	}
	if got := reloaded.Items[0].ProductCostPriceHistoryID; got != version1.ID {
		t.Fatalf("historical version = %d, want %d", got, version1.ID)
	}
	var reconciled int64
	for _, component := range reloaded.Items[0].Components {
		reconciled += component.AmountPerUnitCOP
	}
	if reconciled != reloaded.Items[0].UnitCostSnapshotCOP {
		t.Fatalf("components = %d, item cost = %d", reconciled, reloaded.Items[0].UnitCostSnapshotCOP)
	}

	backdated := &domain.Order{CustomerName: "Bea", OrderedOn: base.AddDate(0, 0, 1), Status: "confirmed"}
	if err := store.CreateOrder(ctx, backdated, []repository.OrderItemInput{{ProductID: product.ID, Quantity: decimal.NewFromInt(1)}}); err != nil {
		t.Fatal(err)
	}
	backdated, _ = store.Order(ctx, backdated.ID)
	if got := backdated.Items[0].UnitCostSnapshotCOP; got != 100 {
		t.Fatalf("backdated cost = %d, want 100", got)
	}

	current := &domain.Order{CustomerName: "Carla", OrderedOn: base.AddDate(0, 0, 3), Status: "confirmed"}
	if err := store.CreateOrder(ctx, current, []repository.OrderItemInput{{ProductID: product.ID, Quantity: decimal.NewFromInt(1)}}); err != nil {
		t.Fatal(err)
	}
	current, _ = store.Order(ctx, current.ID)
	if got := current.Items[0].UnitCostSnapshotCOP; got != 200 {
		t.Fatalf("current cost = %d, want 200", got)
	}
}

func TestProductCostOverridesPersistAndDoNotRewriteHistoricalOrders(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)
	service := catalog.New(store)
	base := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)

	ingredient := &domain.Ingredient{Name: "Harina", Category: "Secos", CanonicalUnit: "g", Active: true}
	if err := service.CreateIngredient(ctx, ingredient, &domain.IngredientPrice{PackageQuantity: decimal.NewFromInt(1000), PackageUnit: "g", PackageCostCOP: 10_000, EffectiveFrom: base}); err != nil {
		t.Fatal(err)
	}
	resource := &domain.ProductionResource{Name: "Gas", ConceptCode: "gas", CostType: "variable_overhead", AllocationBasis: "batch", Active: true}
	resourceRate := &domain.ProductionResourceRate{RateCOPPerBasisUnit: decimal.NewFromInt(100), EffectiveFrom: base, BusinessUseBPS: 10000}
	if err := store.CreateProductionResource(ctx, resource, resourceRate); err != nil {
		t.Fatal(err)
	}
	units := decimal.NewFromInt(1)
	product := &domain.Product{Name: "Torta caliente", ProductType: "sellable", SaleUnitsPerBatch: &units, Active: true}
	if err := store.CreateProduct(ctx, product); err != nil {
		t.Fatal(err)
	}
	ingredientOverride := decimal.NewFromInt(15)
	resourceOverride := decimal.NewFromInt(200)
	if err := service.ReplaceRecipe(ctx, product.ID, []domain.RecipeComponent{{IngredientID: &ingredient.ID, QuantityPerBatch: decimal.NewFromInt(100), Unit: "g", UnitCostOverrideCOP: &ingredientOverride}}); err != nil {
		t.Fatal(err)
	}
	if err := store.ReplaceProductResourceUsages(ctx, product.ID, []domain.ProductResourceUsage{{ProductionResourceID: resource.ID, QuantityPerBatch: decimal.NewFromInt(2), RateOverrideCOPPerBasisUnit: &resourceOverride}}); err != nil {
		t.Fatal(err)
	}

	recipe, err := store.RecipeComponents(ctx, product.ID)
	if err != nil || len(recipe) != 1 || recipe[0].UnitCostOverrideCOP == nil || recipe[0].UnitCostOverrideCOP.String() != "15" {
		t.Fatalf("stored recipe override = %+v, err = %v", recipe, err)
	}
	usages, err := store.ProductResourceUsages(ctx, product.ID)
	if err != nil || len(usages) != 1 || usages[0].RateOverrideCOPPerBasisUnit == nil || usages[0].RateOverrideCOPPerBasisUnit.String() != "200" {
		t.Fatalf("stored resource override = %+v, err = %v", usages, err)
	}

	firstSale := int64(3000)
	version1, err := service.PublishVersion(ctx, product.ID, base.AddDate(0, 0, 1), &firstSale, "ajustes por producto")
	if err != nil {
		t.Fatal(err)
	}
	if version1.BatchCostCOP != 1900 || len(version1.Components) != 2 || version1.Components[0].ComponentNameSnapshot != "Harina · costo ajustado" || version1.Components[1].ComponentNameSnapshot != "Gas · tarifa ajustada" {
		t.Fatalf("first version = %+v", version1)
	}
	order := &domain.Order{CustomerName: "Ana", OrderedOn: base.AddDate(0, 0, 1)}
	if err := store.CreateOrder(ctx, order, []repository.OrderItemInput{{ProductID: product.ID, Quantity: units}}); err != nil {
		t.Fatal(err)
	}

	ingredientOverride = decimal.NewFromInt(20)
	resourceOverride = decimal.NewFromInt(300)
	if err := service.ReplaceRecipe(ctx, product.ID, []domain.RecipeComponent{{IngredientID: &ingredient.ID, QuantityPerBatch: decimal.NewFromInt(100), Unit: "g", UnitCostOverrideCOP: &ingredientOverride}}); err != nil {
		t.Fatal(err)
	}
	if err := store.ReplaceProductResourceUsages(ctx, product.ID, []domain.ProductResourceUsage{{ProductionResourceID: resource.ID, QuantityPerBatch: decimal.NewFromInt(2), RateOverrideCOPPerBasisUnit: &resourceOverride}}); err != nil {
		t.Fatal(err)
	}
	secondSale := int64(4000)
	version2, err := service.PublishVersion(ctx, product.ID, base.AddDate(0, 0, 2), &secondSale, "nuevos ajustes")
	if err != nil {
		t.Fatal(err)
	}
	if version2.BatchCostCOP != 2600 {
		t.Fatalf("second version cost = %d, want 2600", version2.BatchCostCOP)
	}
	reloaded, err := store.Order(ctx, order.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Items[0].UnitCostSnapshotCOP != 1900 || reloaded.Items[0].ProductCostPriceHistoryID != version1.ID {
		t.Fatalf("historical order changed = %+v", reloaded.Items[0])
	}
}

func TestPriceCorrectionSupersedesWithoutDeletingHistory(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)
	service := catalog.New(store)
	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	ingredient := &domain.Ingredient{Name: "Chocolate", Category: "Secos", CanonicalUnit: "g", Active: true}
	original := &domain.IngredientPrice{PackageQuantity: decimal.NewFromInt(1), PackageUnit: "kg", PackageCostCOP: 30_000, EffectiveFrom: base}
	if err := service.CreateIngredient(ctx, ingredient, original); err != nil {
		t.Fatal(err)
	}
	replacement := &domain.IngredientPrice{PackageQuantity: decimal.NewFromInt(1), PackageUnit: "kg", PackageCostCOP: 32_000, EffectiveFrom: base, Notes: "factura corregida"}
	if err := service.CorrectIngredientPrice(ctx, original.ID, replacement); err != nil {
		t.Fatal(err)
	}
	prices, err := store.IngredientPrices(ctx, ingredient.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(prices) != 2 {
		t.Fatalf("history length = %d, want 2", len(prices))
	}
	var storedOriginal *domain.IngredientPrice
	for i := range prices {
		if prices[i].ID == original.ID {
			storedOriginal = &prices[i]
		}
	}
	if storedOriginal == nil || storedOriginal.SupersededAt == nil {
		t.Fatal("original price was not marked superseded")
	}
	if replacement.SupersedesPriceID == nil || *replacement.SupersedesPriceID != original.ID {
		t.Fatal("replacement does not link to original")
	}
	selected, err := store.IngredientPriceAt(ctx, ingredient.ID, base)
	if err != nil {
		t.Fatal(err)
	}
	if selected.ID != replacement.ID {
		t.Fatalf("selected price = %d, want replacement %d", selected.ID, replacement.ID)
	}
}

func TestDashboardCountsEqualDeliveryFeesPerOrder(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)
	month := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	product := &domain.Product{Name: "Galleta", ProductType: "sellable", Active: true}
	if err := store.CreateProduct(ctx, product); err != nil {
		t.Fatal(err)
	}
	units := decimal.NewFromInt(1)
	cost := int64(40)
	sale := int64(100)
	version := &domain.ProductVersion{ProductID: product.ID, EffectiveFrom: month, SaleUnitsPerBatchSnapshot: &units, BatchCostCOP: 40, CostPerSaleUnitCOP: &cost, SalePricePerUnitCOP: &sale}
	if err := store.InsertProductVersion(ctx, version, nil); err != nil {
		t.Fatal(err)
	}
	var orders []*domain.Order
	for _, name := range []string{"A", "B"} {
		order := &domain.Order{CustomerName: name, OrderedOn: month.AddDate(0, 0, 1), Status: "confirmed", DeliveryFeeCOP: 20}
		if err := store.CreateOrder(ctx, order, []repository.OrderItemInput{{ProductID: product.ID, Quantity: decimal.NewFromInt(1)}}); err != nil {
			t.Fatal(err)
		}
		orders = append(orders, order)
	}
	metrics, _, _, err := store.Dashboard(ctx, month)
	if err != nil {
		t.Fatal(err)
	}
	if got := metrics.WorkbookSalesCOP; got != 240 {
		t.Fatalf("sales including delivery = %d, want 240", got)
	}
	if got := metrics.InProgressOrderValueCOP; got != 240 {
		t.Fatalf("in-progress value = %d, want 240", got)
	}
	if err := store.CompleteOrder(ctx, orders[0].ID, month.AddDate(0, 0, 2)); err != nil {
		t.Fatal(err)
	}
	metrics, _, _, err = store.Dashboard(ctx, month)
	if err != nil {
		t.Fatal(err)
	}
	if metrics.CollectionsCOP != 120 || metrics.InProgressOrderValueCOP != 120 {
		t.Fatalf("completed/in-progress values = %d/%d", metrics.CollectionsCOP, metrics.InProgressOrderValueCOP)
	}
}

func TestExpenseCashMovementUsesPaidDate(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)
	june := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	july := june.AddDate(0, 1, 0)
	categories, err := store.ExpenseCategories(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	expense := &domain.Expense{IncurredOn: june.AddDate(0, 0, 5), PaidOn: &july, Supplier: "Energía", ExpenseCategoryID: categories[0].ID, Description: "Factura", SubtotalCOP: 1000, TotalCOP: 1000, BusinessUseBPS: 5000}
	if err := store.CreateExpense(ctx, expense); err != nil {
		t.Fatal(err)
	}
	juneMetrics, _, _, err := store.Dashboard(ctx, june)
	if err != nil {
		t.Fatal(err)
	}
	if juneMetrics.IncurredExpensesCOP != 500 {
		t.Fatalf("incurred = %d", juneMetrics.IncurredExpensesCOP)
	}
	if juneMetrics.PaidExpensesCOP != 0 || juneMetrics.CashMovementCOP != 0 {
		t.Fatalf("june cash expense = %d movement = %d", juneMetrics.PaidExpensesCOP, juneMetrics.CashMovementCOP)
	}
	julyMetrics, _, _, err := store.Dashboard(ctx, july)
	if err != nil {
		t.Fatal(err)
	}
	if julyMetrics.PaidExpensesCOP != 500 || julyMetrics.CashMovementCOP != -500 {
		t.Fatalf("july paid = %d movement = %d", julyMetrics.PaidExpensesCOP, julyMetrics.CashMovementCOP)
	}
}

func TestPublishingSellableMaterializesPreparationDependency(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)
	service := catalog.New(store)
	at := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	ingredient := &domain.Ingredient{Name: "Crema", Category: "Lácteos", CanonicalUnit: "g", Active: true}
	if err := service.CreateIngredient(ctx, ingredient, &domain.IngredientPrice{PackageQuantity: decimal.NewFromInt(100), PackageUnit: "g", PackageCostCOP: 1000, EffectiveFrom: at}); err != nil {
		t.Fatal(err)
	}
	output := decimal.NewFromInt(100)
	prep := &domain.Product{Name: "Relleno", ProductType: "preparation", OutputQuantityPerBatch: &output, OutputUnit: "g", Active: true}
	if err := store.CreateProduct(ctx, prep); err != nil {
		t.Fatal(err)
	}
	if err := service.ReplaceRecipe(ctx, prep.ID, []domain.RecipeComponent{{IngredientID: &ingredient.ID, QuantityPerBatch: decimal.NewFromInt(100), Unit: "g"}}); err != nil {
		t.Fatal(err)
	}
	units := decimal.NewFromInt(1)
	sellable := &domain.Product{Name: "Postre", ProductType: "sellable", SaleUnitsPerBatch: &units, Active: true}
	if err := store.CreateProduct(ctx, sellable); err != nil {
		t.Fatal(err)
	}
	if err := service.ReplaceRecipe(ctx, sellable.ID, []domain.RecipeComponent{{PreparationProductID: &prep.ID, QuantityPerBatch: decimal.NewFromInt(50), Unit: "g"}}); err != nil {
		t.Fatal(err)
	}
	sale := int64(2000)
	version, err := service.PublishVersion(ctx, sellable.ID, at, &sale, "publicación")
	if err != nil {
		t.Fatal(err)
	}
	if len(version.Components) != 1 || version.Components[0].SourcePreparationVersionID == nil {
		t.Fatal("published component did not capture preparation version")
	}
	prepVersion, err := store.ProductVersion(ctx, *version.Components[0].SourcePreparationVersionID)
	if err != nil {
		t.Fatal(err)
	}
	if prepVersion.ProductID != prep.ID {
		t.Fatalf("preparation version product = %d", prepVersion.ProductID)
	}
}
