package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/andrew/dulcecontrol/internal/app"
	"github.com/andrew/dulcecontrol/internal/catalog"
	"github.com/andrew/dulcecontrol/internal/database"
	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/andrew/dulcecontrol/internal/repository"
	"github.com/shopspring/decimal"
)

func main() {
	ctx := context.Background()
	cfg, err := app.LoadConfig()
	check(err)
	db, err := database.Open(ctx, cfg.DatabasePath)
	check(err)
	defer db.Close()
	store := repository.New(db.Bun)
	ingredients, err := store.Ingredients(ctx, false)
	check(err)
	products, err := store.Products(ctx, false)
	check(err)
	if len(ingredients) > 0 || len(products) > 0 {
		check(fmt.Errorf("seed requires an empty catalog"))
	}
	service := catalog.New(store)
	effective := time.Now().AddDate(0, 0, -1)
	flour := createIngredient(ctx, service, "Harina", "Secos", "g", "1", "kg", 6000, effective)
	sugar := createIngredient(ctx, service, "Azúcar", "Secos", "g", "1", "kg", 5000, effective)
	chocolate := createIngredient(ctx, service, "Chocolate", "Secos", "g", "500", "g", 18000, effective)
	cream := createIngredient(ctx, service, "Crema de leche", "Lácteos", "ml", "1", "l", 14000, effective)
	packaging := createResource(ctx, store, "Caja para torta", "packaging", "direct_packaging", "unit", "800", effective)
	power := createResource(ctx, store, "Horno eléctrico", "power", "variable_overhead", "equipment_minute", "75", effective)
	labor := createResource(ctx, store, "Mano de obra", "direct_labor", "direct_labor", "production_minute", "250", effective)
	output := decimal.NewFromInt(1000)
	ganache := &domain.Product{Name: "Ganache", ProductType: "preparation", OutputQuantityPerBatch: &output, OutputUnit: "g", Active: true}
	check(store.CreateProduct(ctx, ganache))
	check(service.ReplaceRecipe(ctx, ganache.ID, []domain.RecipeComponent{{IngredientID: &chocolate.ID, QuantityPerBatch: decimal.NewFromInt(500), Unit: "g"}, {IngredientID: &cream.ID, QuantityPerBatch: decimal.NewFromInt(500), Unit: "ml"}}))
	check(store.ReplaceProductResourceUsages(ctx, ganache.ID, []domain.ProductResourceUsage{{ProductionResourceID: labor.ID, QuantityPerBatch: decimal.NewFromInt(20)}}))
	units := decimal.NewFromInt(8)
	markup := int64(3500)
	cake := &domain.Product{Name: "Torta de chocolate", ProductType: "sellable", SaleUnitsPerBatch: &units, TargetMarkupBPS: &markup, Active: true}
	check(store.CreateProduct(ctx, cake))
	check(service.ReplaceRecipe(ctx, cake.ID, []domain.RecipeComponent{{IngredientID: &flour.ID, QuantityPerBatch: decimal.NewFromInt(500), Unit: "g"}, {IngredientID: &sugar.ID, QuantityPerBatch: decimal.NewFromInt(300), Unit: "g"}, {PreparationProductID: &ganache.ID, QuantityPerBatch: decimal.NewFromInt(600), Unit: "g"}}))
	check(store.ReplaceProductResourceUsages(ctx, cake.ID, []domain.ProductResourceUsage{{ProductionResourceID: packaging.ID, QuantityPerBatch: decimal.NewFromInt(8)}, {ProductionResourceID: power.ID, QuantityPerBatch: decimal.NewFromInt(45)}, {ProductionResourceID: labor.ID, QuantityPerBatch: decimal.NewFromInt(120)}}))
	sale := int64(35000)
	_, err = service.PublishVersion(ctx, cake.ID, effective, &sale, "fixture de referencia")
	check(err)
	fmt.Printf("reference fixture created: %s and %s\n", ganache.Name, cake.Name)
}

func createIngredient(ctx context.Context, service *catalog.Service, name, category, canonical, quantity, unit string, cost int64, effective time.Time) *domain.Ingredient {
	amount, err := decimal.NewFromString(quantity)
	check(err)
	ingredient := &domain.Ingredient{Name: name, Category: category, CanonicalUnit: canonical, Active: true}
	check(service.CreateIngredient(ctx, ingredient, &domain.IngredientPrice{PackageQuantity: amount, PackageUnit: unit, PackageCostCOP: cost, EffectiveFrom: effective, Supplier: "Proveedor de prueba"}))
	return ingredient
}
func createResource(ctx context.Context, store *repository.Store, name, concept, costType, basis, rate string, effective time.Time) *domain.ProductionResource {
	amount, err := decimal.NewFromString(rate)
	check(err)
	resource := &domain.ProductionResource{Name: name, ConceptCode: concept, CostType: costType, AllocationBasis: basis, Active: true}
	check(store.CreateProductionResource(ctx, resource, &domain.ProductionResourceRate{RateCOPPerBasisUnit: amount, EffectiveFrom: effective, BusinessUseBPS: 10000, Notes: "fixture de referencia"}))
	return resource
}
func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
