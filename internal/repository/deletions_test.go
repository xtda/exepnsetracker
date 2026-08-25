package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/andrew/dulcecontrol/internal/catalog"
	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/andrew/dulcecontrol/internal/repository"
	"github.com/shopspring/decimal"
)

func TestSafeCatalogDeletionRules(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)
	service := catalog.New(store)
	at := time.Date(2026, 7, 11, 0, 0, 0, 0, time.UTC)

	freeIngredient := &domain.Ingredient{Name: "Canela", Category: "Secos", CanonicalUnit: "g", Active: true}
	freePrice := &domain.IngredientPrice{PackageQuantity: decimal.NewFromInt(100), PackageUnit: "g", PackageCostCOP: 5000, EffectiveFrom: at}
	if err := service.CreateIngredient(ctx, freeIngredient, freePrice); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteIngredient(ctx, freeIngredient.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Ingredient(ctx, freeIngredient.ID); !repository.IsNotFound(err) {
		t.Fatalf("deleted ingredient lookup error = %v", err)
	}

	usedIngredient := &domain.Ingredient{Name: "Harina", Category: "Secos", CanonicalUnit: "g", Active: true}
	usedPrice := &domain.IngredientPrice{PackageQuantity: decimal.NewFromInt(1000), PackageUnit: "g", PackageCostCOP: 5000, EffectiveFrom: at}
	if err := service.CreateIngredient(ctx, usedIngredient, usedPrice); err != nil {
		t.Fatal(err)
	}
	units := decimal.NewFromInt(1)
	product := &domain.Product{Name: "Torta", ProductType: "sellable", SaleUnitsPerBatch: &units, Active: true}
	if err := store.CreateProduct(ctx, product); err != nil {
		t.Fatal(err)
	}
	if err := service.ReplaceRecipe(ctx, product.ID, []domain.RecipeComponent{{IngredientID: &usedIngredient.ID, QuantityPerBatch: decimal.NewFromInt(100), Unit: "g"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteIngredient(ctx, usedIngredient.ID); err == nil {
		t.Fatal("expected ingredient dependency rejection")
	}

	freeResource := &domain.ProductionResource{Name: "Bolsa", ConceptCode: "packaging", CostType: "direct_packaging", AllocationBasis: "batch", Active: true}
	freeRate := &domain.ProductionResourceRate{RateCOPPerBasisUnit: decimal.NewFromInt(100), EffectiveFrom: at, BusinessUseBPS: 10000}
	if err := store.CreateProductionResource(ctx, freeResource, freeRate); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteProductionResource(ctx, freeResource.ID); err != nil {
		t.Fatal(err)
	}

	usedResource := &domain.ProductionResource{Name: "Horno", ConceptCode: "power", CostType: "variable_overhead", AllocationBasis: "batch", Active: true}
	usedRate := &domain.ProductionResourceRate{RateCOPPerBasisUnit: decimal.NewFromInt(500), EffectiveFrom: at, BusinessUseBPS: 10000}
	if err := store.CreateProductionResource(ctx, usedResource, usedRate); err != nil {
		t.Fatal(err)
	}
	if err := store.ReplaceProductResourceUsages(ctx, product.ID, []domain.ProductResourceUsage{{ProductionResourceID: usedResource.ID, QuantityPerBatch: decimal.NewFromInt(1)}}); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteProductionResource(ctx, usedResource.ID); err == nil {
		t.Fatal("expected production-cost dependency rejection")
	}
}

func TestOrderDeletionUnlocksCustomerDeletion(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)
	at := time.Date(2026, 7, 11, 0, 0, 0, 0, time.UTC)
	units := decimal.NewFromInt(1)
	cost := int64(40)
	price := int64(100)
	product := &domain.Product{Name: "Brownie", ProductType: "sellable", SaleUnitsPerBatch: &units, Active: true}
	if err := store.CreateProduct(ctx, product); err != nil {
		t.Fatal(err)
	}
	version := &domain.ProductVersion{ProductID: product.ID, EffectiveFrom: at, SaleUnitsPerBatchSnapshot: &units, BatchCostCOP: cost, CostPerSaleUnitCOP: &cost, SalePricePerUnitCOP: &price}
	if err := store.InsertProductVersion(ctx, version, nil); err != nil {
		t.Fatal(err)
	}
	order := &domain.Order{Customer: &domain.Customer{Name: "Ana"}, OrderedOn: at, Status: "confirmed"}
	if err := store.CreateOrder(ctx, order, []repository.OrderItemInput{{ProductID: product.ID, Quantity: units}}); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteCustomer(ctx, order.CustomerID); err == nil {
		t.Fatal("expected customer dependency rejection")
	}
	if err := store.DeleteOrder(ctx, order.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Order(ctx, order.ID); !repository.IsNotFound(err) {
		t.Fatalf("deleted order lookup error = %v", err)
	}
	if err := store.DeleteCustomer(ctx, order.CustomerID); err != nil {
		t.Fatal(err)
	}
}
