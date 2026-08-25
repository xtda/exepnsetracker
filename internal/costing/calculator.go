package costing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/shopspring/decimal"
)

var (
	ErrMissingPrice = errors.New("missing effective price")
	ErrRecipeCycle  = errors.New("recipe cycle")
)

type Source interface {
	Product(context.Context, int64) (*domain.Product, error)
	RecipeComponents(context.Context, int64) ([]domain.RecipeComponent, error)
	ProductResourceUsages(context.Context, int64) ([]domain.ProductResourceUsage, error)
	IngredientPriceAt(context.Context, int64, time.Time) (*domain.IngredientPrice, error)
	ResourceRateAt(context.Context, int64, time.Time) (*domain.ProductionResourceRate, error)
}

type Calculator struct {
	source Source
}

type Component struct {
	Type                     string
	Name                     string
	BatchAmountCOP           int64
	IngredientPriceID        *int64
	PreparationProductID     *int64
	ProductionResourceRateID *int64
}

type Result struct {
	ProductID            int64
	ProductName          string
	BatchCostCOP         int64
	CostPerSaleUnitCOP   *int64
	CostPerOutputUnitCOP *decimal.Decimal
	SuggestedPriceCOP    *int64
	Components           []Component
}

func New(source Source) *Calculator {
	return &Calculator{source: source}
}

func (c *Calculator) Calculate(ctx context.Context, productID int64, effectiveAt time.Time) (Result, error) {
	return c.calculate(ctx, productID, effectiveAt, nil)
}

func (c *Calculator) calculate(ctx context.Context, productID int64, effectiveAt time.Time, path []int64) (Result, error) {
	for i, id := range path {
		if id == productID {
			cycle := append(append([]int64{}, path[i:]...), productID)
			parts := make([]string, len(cycle))
			for j, value := range cycle {
				parts[j] = fmt.Sprintf("%d", value)
			}
			return Result{}, fmt.Errorf("%w: %s", ErrRecipeCycle, strings.Join(parts, " -> "))
		}
	}

	product, err := c.source.Product(ctx, productID)
	if err != nil {
		return Result{}, err
	}
	components, err := c.source.RecipeComponents(ctx, productID)
	if err != nil {
		return Result{}, err
	}
	path = append(path, productID)
	result := Result{ProductID: product.ID, ProductName: product.Name}

	for _, component := range components {
		switch {
		case component.IngredientID != nil:
			price, err := c.source.IngredientPriceAt(ctx, *component.IngredientID, effectiveAt)
			if err != nil {
				return Result{}, fmt.Errorf("ingredient %d: %w", *component.IngredientID, err)
			}
			unitCost := price.NormalizedUnitCost
			name := nameOr(component.Ingredient, fmt.Sprintf("Ingrediente %d", *component.IngredientID))
			if component.UnitCostOverrideCOP != nil {
				unitCost = *component.UnitCostOverrideCOP
				name += " · costo ajustado"
			}
			amount := component.QuantityPerBatch.Mul(unitCost)
			result.Components = append(result.Components, Component{
				Type:              "ingredient",
				Name:              name,
				BatchAmountCOP:    roundCOP(amount),
				IngredientPriceID: &price.ID,
			})
		case component.PreparationProductID != nil:
			preparation, err := c.calculate(ctx, *component.PreparationProductID, effectiveAt, path)
			if err != nil {
				return Result{}, err
			}
			if preparation.CostPerOutputUnitCOP == nil {
				return Result{}, fmt.Errorf("preparation %d has no output unit cost", *component.PreparationProductID)
			}
			amount := component.QuantityPerBatch.Mul(*preparation.CostPerOutputUnitCOP)
			preparationID := *component.PreparationProductID
			result.Components = append(result.Components, Component{
				Type:                 "preparation",
				Name:                 preparation.ProductName,
				BatchAmountCOP:       roundCOP(amount),
				PreparationProductID: &preparationID,
			})
		}
	}

	resources, err := c.source.ProductResourceUsages(ctx, productID)
	if err != nil {
		return Result{}, err
	}
	for _, usage := range resources {
		rate, err := c.source.ResourceRateAt(ctx, usage.ProductionResourceID, effectiveAt)
		if err != nil {
			return Result{}, fmt.Errorf("resource %d: %w", usage.ProductionResourceID, err)
		}
		effectiveRate := rate.RateCOPPerBasisUnit
		name := resourceName(usage)
		if usage.RateOverrideCOPPerBasisUnit != nil {
			effectiveRate = *usage.RateOverrideCOPPerBasisUnit
			name += " · tarifa ajustada"
		}
		amount := usage.QuantityPerBatch.Mul(effectiveRate)
		result.Components = append(result.Components, Component{
			Type:                     "production_resource",
			Name:                     name,
			BatchAmountCOP:           roundCOP(amount),
			ProductionResourceRateID: &rate.ID,
		})
	}

	for _, component := range result.Components {
		result.BatchCostCOP += component.BatchAmountCOP
	}
	if product.SaleUnitsPerBatch != nil && product.SaleUnitsPerBatch.IsPositive() {
		value := roundCOP(decimal.NewFromInt(result.BatchCostCOP).Div(*product.SaleUnitsPerBatch))
		result.CostPerSaleUnitCOP = &value
		if product.TargetMarkupBPS != nil {
			multiplier := decimal.NewFromInt(10000 + *product.TargetMarkupBPS).Div(decimal.NewFromInt(10000))
			suggested := roundCOP(decimal.NewFromInt(value).Mul(multiplier))
			result.SuggestedPriceCOP = &suggested
		}
	}
	if product.OutputQuantityPerBatch != nil && product.OutputQuantityPerBatch.IsPositive() {
		value := decimal.NewFromInt(result.BatchCostCOP).Div(*product.OutputQuantityPerBatch)
		result.CostPerOutputUnitCOP = &value
	}
	return result, nil
}

func roundCOP(value decimal.Decimal) int64 {
	return value.Round(0).IntPart()
}

func nameOr(ingredient *domain.Ingredient, fallback string) string {
	if ingredient != nil && ingredient.Name != "" {
		return ingredient.Name
	}
	return fallback
}

func resourceName(usage domain.ProductResourceUsage) string {
	if usage.Resource != nil && usage.Resource.Name != "" {
		return usage.Resource.Name
	}
	return fmt.Sprintf("Recurso %d", usage.ProductionResourceID)
}
