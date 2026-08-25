package costing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/shopspring/decimal"
)

type fakeSource struct {
	products   map[int64]*domain.Product
	components map[int64][]domain.RecipeComponent
	prices     map[int64]*domain.IngredientPrice
	usages     map[int64][]domain.ProductResourceUsage
	rates      map[int64]*domain.ProductionResourceRate
}

func (f fakeSource) Product(_ context.Context, id int64) (*domain.Product, error) {
	if product := f.products[id]; product != nil {
		return product, nil
	}
	return nil, errors.New("product not found")
}
func (f fakeSource) RecipeComponents(_ context.Context, id int64) ([]domain.RecipeComponent, error) {
	return f.components[id], nil
}
func (f fakeSource) ProductResourceUsages(_ context.Context, id int64) ([]domain.ProductResourceUsage, error) {
	return f.usages[id], nil
}
func (f fakeSource) IngredientPriceAt(_ context.Context, id int64, _ time.Time) (*domain.IngredientPrice, error) {
	if price := f.prices[id]; price != nil {
		return price, nil
	}
	return nil, ErrMissingPrice
}
func (f fakeSource) ResourceRateAt(_ context.Context, id int64, _ time.Time) (*domain.ProductionResourceRate, error) {
	if rate := f.rates[id]; rate != nil {
		return rate, nil
	}
	return nil, ErrMissingPrice
}

func TestCalculateFullCostStack(t *testing.T) {
	one := decimal.NewFromInt(1)
	grams := decimal.NewFromInt(100)
	markup := int64(4000)
	source := fakeSource{
		products: map[int64]*domain.Product{
			1: {ID: 1, Name: "Crema", ProductType: "preparation", OutputQuantityPerBatch: &grams},
			2: {ID: 2, Name: "Torta", ProductType: "sellable", SaleUnitsPerBatch: &one, TargetMarkupBPS: &markup},
		},
		components: map[int64][]domain.RecipeComponent{
			1: {{IngredientID: ptr(int64(1)), QuantityPerBatch: decimal.NewFromInt(100), Ingredient: &domain.Ingredient{Name: "Crema de leche"}}},
			2: {
				{IngredientID: ptr(int64(2)), QuantityPerBatch: decimal.NewFromInt(500), Ingredient: &domain.Ingredient{Name: "Harina"}},
				{PreparationProductID: ptr(int64(1)), QuantityPerBatch: decimal.NewFromInt(50)},
			},
		},
		prices: map[int64]*domain.IngredientPrice{
			1: {ID: 1, NormalizedUnitCost: decimal.NewFromInt(20)},
			2: {ID: 2, NormalizedUnitCost: decimal.NewFromInt(5)},
		},
		usages: map[int64][]domain.ProductResourceUsage{
			2: {
				{ProductionResourceID: 1, QuantityPerBatch: decimal.NewFromInt(1), Resource: &domain.ProductionResource{Name: "Caja"}},
				{ProductionResourceID: 2, QuantityPerBatch: decimal.NewFromInt(1), Resource: &domain.ProductionResource{Name: "Mano de obra"}},
			},
		},
		rates: map[int64]*domain.ProductionResourceRate{
			1: {ID: 1, RateCOPPerBasisUnit: decimal.NewFromInt(2000)},
			2: {ID: 2, RateCOPPerBasisUnit: decimal.NewFromInt(10000)},
		},
	}

	result, err := New(source).Calculate(context.Background(), 2, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// Harina 2,500 + preparation 1,000 + labor resource 10,000 + packaging 2,000.
	if result.BatchCostCOP != 15500 {
		t.Fatalf("batch cost = %d, want 15500", result.BatchCostCOP)
	}
	if result.CostPerSaleUnitCOP == nil || *result.CostPerSaleUnitCOP != 15500 {
		t.Fatalf("sale unit cost = %v", result.CostPerSaleUnitCOP)
	}
	if result.SuggestedPriceCOP == nil || *result.SuggestedPriceCOP != 21700 {
		t.Fatalf("suggested price = %v", result.SuggestedPriceCOP)
	}
}

func TestLegacyProductLaborFieldsDoNotAddCost(t *testing.T) {
	one := decimal.NewFromInt(1)
	source := fakeSource{products: map[int64]*domain.Product{
		1: {ID: 1, Name: "Torta", ProductType: "sellable", SaleUnitsPerBatch: &one, LaborMinutesPerBatch: 90, HourlyRateCOP: 20_000},
	}}

	result, err := New(source).Calculate(context.Background(), 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if result.BatchCostCOP != 0 || len(result.Components) != 0 {
		t.Fatalf("legacy labor fields still add cost: %+v", result)
	}
}

func TestCalculateUsesProductSpecificIngredientAndResourceOverrides(t *testing.T) {
	one := decimal.NewFromInt(1)
	ingredientOverride := decimal.NewFromInt(8)
	resourceOverride := decimal.NewFromInt(35)
	source := fakeSource{
		products: map[int64]*domain.Product{
			1: {ID: 1, Name: "Torta caliente", ProductType: "sellable", SaleUnitsPerBatch: &one},
		},
		components: map[int64][]domain.RecipeComponent{
			1: {{
				IngredientID:        ptr(int64(1)),
				QuantityPerBatch:    decimal.NewFromInt(10),
				UnitCostOverrideCOP: &ingredientOverride,
				Ingredient:          &domain.Ingredient{Name: "Harina"},
			}},
		},
		prices: map[int64]*domain.IngredientPrice{
			1: {ID: 11, NormalizedUnitCost: decimal.NewFromInt(5)},
		},
		usages: map[int64][]domain.ProductResourceUsage{
			1: {{
				ProductionResourceID:        2,
				QuantityPerBatch:            decimal.NewFromInt(2),
				RateOverrideCOPPerBasisUnit: &resourceOverride,
				Resource:                    &domain.ProductionResource{Name: "Gas"},
			}},
		},
		rates: map[int64]*domain.ProductionResourceRate{
			2: {ID: 22, RateCOPPerBasisUnit: decimal.NewFromInt(20)},
		},
	}

	result, err := New(source).Calculate(context.Background(), 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if result.BatchCostCOP != 150 {
		t.Fatalf("batch cost = %d, want 150", result.BatchCostCOP)
	}
	if len(result.Components) != 2 {
		t.Fatalf("components = %+v", result.Components)
	}
	if result.Components[0].Name != "Harina · costo ajustado" || result.Components[0].BatchAmountCOP != 80 || result.Components[0].IngredientPriceID == nil || *result.Components[0].IngredientPriceID != 11 {
		t.Fatalf("ingredient component = %+v", result.Components[0])
	}
	if result.Components[1].Name != "Gas · tarifa ajustada" || result.Components[1].BatchAmountCOP != 70 || result.Components[1].ProductionResourceRateID == nil || *result.Components[1].ProductionResourceRateID != 22 {
		t.Fatalf("resource component = %+v", result.Components[1])
	}
}

func TestCycleDetection(t *testing.T) {
	one := decimal.NewFromInt(1)
	source := fakeSource{
		products: map[int64]*domain.Product{1: {ID: 1, Name: "A", OutputQuantityPerBatch: &one}, 2: {ID: 2, Name: "B", OutputQuantityPerBatch: &one}},
		components: map[int64][]domain.RecipeComponent{
			1: {{PreparationProductID: ptr(int64(2)), QuantityPerBatch: one}},
			2: {{PreparationProductID: ptr(int64(1)), QuantityPerBatch: one}},
		},
	}
	_, err := New(source).Calculate(context.Background(), 1, time.Now())
	if !errors.Is(err, ErrRecipeCycle) {
		t.Fatalf("expected recipe cycle, got %v", err)
	}
}

func ptr[T any](value T) *T { return &value }
