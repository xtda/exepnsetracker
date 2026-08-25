package catalog

import (
	"context"
	"fmt"
	"time"

	"github.com/andrew/dulcecontrol/internal/costing"
	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/andrew/dulcecontrol/internal/repository"
	"github.com/shopspring/decimal"
)

type Service struct {
	store      *repository.Store
	calculator *costing.Calculator
}

func New(store *repository.Store) *Service {
	return &Service{store: store, calculator: costing.New(store)}
}

func (s *Service) CreateIngredient(ctx context.Context, ingredient *domain.Ingredient, price *domain.IngredientPrice) error {
	if ingredient.Name == "" || ingredient.Category == "" {
		return fmt.Errorf("name and category are required")
	}
	if ingredient.CanonicalUnit != "g" && ingredient.CanonicalUnit != "ml" && ingredient.CanonicalUnit != "unit" {
		return fmt.Errorf("invalid canonical unit")
	}
	if price != nil {
		if err := normalizePrice(ingredient, price); err != nil {
			return err
		}
	}
	return s.store.CreateIngredient(ctx, ingredient, price)
}

func (s *Service) AddIngredientPrice(ctx context.Context, ingredientID int64, price *domain.IngredientPrice) error {
	ingredient, err := s.store.Ingredient(ctx, ingredientID)
	if err != nil {
		return err
	}
	price.IngredientID = ingredientID
	if err := normalizePrice(ingredient, price); err != nil {
		return err
	}
	return s.store.AddIngredientPrice(ctx, price)
}

func (s *Service) CorrectIngredientPrice(ctx context.Context, oldID int64, replacement *domain.IngredientPrice) error {
	old, err := s.store.IngredientPrice(ctx, oldID)
	if err != nil {
		return err
	}
	ingredient, err := s.store.Ingredient(ctx, old.IngredientID)
	if err != nil {
		return err
	}
	if err := normalizePrice(ingredient, replacement); err != nil {
		return err
	}
	return s.store.CorrectIngredientPrice(ctx, oldID, replacement, time.Now())
}

func normalizePrice(ingredient *domain.Ingredient, price *domain.IngredientPrice) error {
	normalized, err := repository.NormalizePackage(price.PackageQuantity, price.PackageUnit, ingredient.CanonicalUnit)
	if err != nil {
		return err
	}
	if price.PackageCostCOP < 0 {
		return fmt.Errorf("package cost cannot be negative")
	}
	price.NormalizedQuantity = normalized
	price.NormalizedUnitCost = decimal.NewFromInt(price.PackageCostCOP).Div(normalized)
	return nil
}

func (s *Service) ReplaceRecipe(ctx context.Context, productID int64, components []domain.RecipeComponent) error {
	for _, component := range components {
		if !component.QuantityPerBatch.IsPositive() {
			return fmt.Errorf("all component quantities must be positive")
		}
		if component.UnitCostOverrideCOP != nil && component.UnitCostOverrideCOP.IsNegative() {
			return fmt.Errorf("ingredient cost override cannot be negative")
		}
		if component.IngredientID != nil {
			ingredient, err := s.store.Ingredient(ctx, *component.IngredientID)
			if err != nil {
				return err
			}
			if component.Unit != ingredient.CanonicalUnit {
				return fmt.Errorf("%s must be measured in %s", ingredient.Name, ingredient.CanonicalUnit)
			}
		}
		if component.PreparationProductID != nil {
			if component.UnitCostOverrideCOP != nil {
				return fmt.Errorf("cost overrides only apply to purchased ingredients")
			}
			preparation, err := s.store.Product(ctx, *component.PreparationProductID)
			if err != nil {
				return err
			}
			if preparation.ProductType != "preparation" || preparation.OutputUnit == "" {
				return fmt.Errorf("%s is not a measured preparation", preparation.Name)
			}
			if component.Unit != preparation.OutputUnit {
				return fmt.Errorf("%s must be measured in %s", preparation.Name, preparation.OutputUnit)
			}
			if *component.PreparationProductID == productID {
				return fmt.Errorf("a product cannot contain itself")
			}
			cycle, err := s.wouldCreateCycle(ctx, productID, *component.PreparationProductID, map[int64]bool{})
			if err != nil {
				return err
			}
			if cycle {
				return fmt.Errorf("this preparation would create a recipe cycle")
			}
		}
	}
	return s.store.ReplaceRecipeComponents(ctx, productID, components)
}

func (s *Service) wouldCreateCycle(ctx context.Context, target, candidate int64, visited map[int64]bool) (bool, error) {
	if candidate == target {
		return true, nil
	}
	if visited[candidate] {
		return false, nil
	}
	visited[candidate] = true
	components, err := s.store.RecipeComponents(ctx, candidate)
	if err != nil {
		return false, err
	}
	for _, component := range components {
		if component.PreparationProductID == nil {
			continue
		}
		cycle, err := s.wouldCreateCycle(ctx, target, *component.PreparationProductID, visited)
		if err != nil || cycle {
			return cycle, err
		}
	}
	return false, nil
}

func (s *Service) Preview(ctx context.Context, productID int64, at time.Time) (costing.Result, error) {
	return s.calculator.Calculate(ctx, productID, at)
}

func (s *Service) IngredientImpacts(ctx context.Context, ingredientID int64, before, after time.Time) ([]domain.ProductCostImpact, error) {
	products, err := s.store.ProductsAffectedByIngredient(ctx, ingredientID)
	if err != nil {
		return nil, err
	}
	impacts := make([]domain.ProductCostImpact, 0, len(products))
	for _, product := range products {
		oldResult, oldErr := s.calculator.Calculate(ctx, product.ID, before)
		newResult, newErr := s.calculator.Calculate(ctx, product.ID, after)
		if oldErr != nil || newErr != nil {
			continue
		}
		beforeCost := oldResult.BatchCostCOP
		afterCost := newResult.BatchCostCOP
		if product.ProductType == "sellable" && oldResult.CostPerSaleUnitCOP != nil && newResult.CostPerSaleUnitCOP != nil {
			beforeCost = *oldResult.CostPerSaleUnitCOP
			afterCost = *newResult.CostPerSaleUnitCOP
		}
		impact := domain.ProductCostImpact{ProductID: product.ID, ProductName: product.Name, BeforeCOP: beforeCost, AfterCOP: afterCost, DeltaCOP: afterCost - beforeCost}
		if beforeCost != 0 {
			impact.Percent = float64(impact.DeltaCOP) / float64(beforeCost)
		}
		impacts = append(impacts, impact)
	}
	return impacts, nil
}

func (s *Service) PublishVersion(ctx context.Context, productID int64, effectiveFrom time.Time, salePriceCOP *int64, notes string) (*domain.ProductVersion, error) {
	preparationVersions, err := s.materializePreparationVersions(ctx, productID, effectiveFrom, map[int64]bool{})
	if err != nil {
		return nil, err
	}
	product, err := s.store.Product(ctx, productID)
	if err != nil {
		return nil, err
	}
	result, err := s.calculator.Calculate(ctx, productID, effectiveFrom)
	if err != nil {
		return nil, err
	}
	version := &domain.ProductVersion{
		ProductID:                      product.ID,
		EffectiveFrom:                  effectiveFrom,
		SaleUnitsPerBatchSnapshot:      product.SaleUnitsPerBatch,
		OutputQuantityPerBatchSnapshot: product.OutputQuantityPerBatch,
		OutputUnitSnapshot:             product.OutputUnit,
		BatchCostCOP:                   result.BatchCostCOP,
		CostPerSaleUnitCOP:             result.CostPerSaleUnitCOP,
		CostPerOutputUnitCOP:           result.CostPerOutputUnitCOP,
		SalePricePerUnitCOP:            salePriceCOP,
		TargetMarkupBPSSnapshot:        product.TargetMarkupBPS,
		Notes:                          notes,
	}
	if product.ProductType == "sellable" && salePriceCOP == nil {
		if result.SuggestedPriceCOP == nil {
			return nil, fmt.Errorf("sellable product needs a selling price")
		}
		version.SalePricePerUnitCOP = result.SuggestedPriceCOP
	}
	components := make([]domain.ProductVersionComponent, 0, len(result.Components))
	for _, component := range result.Components {
		var preparationVersionID *int64
		if component.PreparationProductID != nil {
			if id, ok := preparationVersions[*component.PreparationProductID]; ok {
				value := id
				preparationVersionID = &value
			}
		}
		components = append(components, domain.ProductVersionComponent{
			ComponentType:              component.Type,
			ComponentNameSnapshot:      component.Name,
			BatchAmountCOP:             component.BatchAmountCOP,
			SourceIngredientPriceID:    component.IngredientPriceID,
			SourceResourceRateID:       component.ProductionResourceRateID,
			SourcePreparationVersionID: preparationVersionID,
		})
	}
	if err := s.store.InsertProductVersion(ctx, version, components); err != nil {
		return nil, err
	}
	version.Components = components
	return version, nil
}

func (s *Service) materializePreparationVersions(ctx context.Context, productID int64, effectiveFrom time.Time, visiting map[int64]bool) (map[int64]int64, error) {
	if visiting[productID] {
		return nil, fmt.Errorf("recipe cycle while publishing product %d", productID)
	}
	visiting[productID] = true
	defer delete(visiting, productID)
	resultIDs := map[int64]int64{}
	recipe, err := s.store.RecipeComponents(ctx, productID)
	if err != nil {
		return nil, err
	}
	for _, component := range recipe {
		if component.PreparationProductID == nil {
			continue
		}
		preparationID := *component.PreparationProductID
		nested, err := s.materializePreparationVersions(ctx, preparationID, effectiveFrom, visiting)
		if err != nil {
			return nil, err
		}
		for key, value := range nested {
			resultIDs[key] = value
		}
		calculated, err := s.calculator.Calculate(ctx, preparationID, effectiveFrom)
		if err != nil {
			return nil, err
		}
		existing, findErr := s.store.ProductVersionAt(ctx, preparationID, effectiveFrom)
		if findErr == nil && existing.BatchCostCOP == calculated.BatchCostCOP {
			resultIDs[preparationID] = existing.ID
			continue
		}
		if findErr == nil && existing.EffectiveFrom.Equal(effectiveFrom) {
			return nil, fmt.Errorf("preparation %s already has a different version on %s; correct or republish it first", calculated.ProductName, effectiveFrom.Format("2006-01-02"))
		}
		preparation, err := s.store.Product(ctx, preparationID)
		if err != nil {
			return nil, err
		}
		version := &domain.ProductVersion{ProductID: preparation.ID, EffectiveFrom: effectiveFrom, SaleUnitsPerBatchSnapshot: preparation.SaleUnitsPerBatch, OutputQuantityPerBatchSnapshot: preparation.OutputQuantityPerBatch, OutputUnitSnapshot: preparation.OutputUnit, BatchCostCOP: calculated.BatchCostCOP, CostPerSaleUnitCOP: calculated.CostPerSaleUnitCOP, CostPerOutputUnitCOP: calculated.CostPerOutputUnitCOP, TargetMarkupBPSSnapshot: preparation.TargetMarkupBPS, Notes: "Materializada al publicar producto dependiente"}
		versionComponents := make([]domain.ProductVersionComponent, 0, len(calculated.Components))
		for _, part := range calculated.Components {
			var sourcePreparation *int64
			if part.PreparationProductID != nil {
				if id, ok := resultIDs[*part.PreparationProductID]; ok {
					value := id
					sourcePreparation = &value
				}
			}
			versionComponents = append(versionComponents, domain.ProductVersionComponent{ComponentType: part.Type, ComponentNameSnapshot: part.Name, BatchAmountCOP: part.BatchAmountCOP, SourceIngredientPriceID: part.IngredientPriceID, SourcePreparationVersionID: sourcePreparation, SourceResourceRateID: part.ProductionResourceRateID})
		}
		if err := s.store.InsertProductVersion(ctx, version, versionComponents); err != nil {
			return nil, err
		}
		resultIDs[preparationID] = version.ID
	}
	return resultIDs, nil
}

func (s *Service) CorrectProductVersion(ctx context.Context, oldID int64, effectiveFrom time.Time, salePriceCOP *int64, notes string) (*domain.ProductVersion, error) {
	old, err := s.store.ProductVersion(ctx, oldID)
	if err != nil {
		return nil, err
	}
	product, err := s.store.Product(ctx, old.ProductID)
	if err != nil {
		return nil, err
	}
	preparationVersions, err := s.materializePreparationVersions(ctx, product.ID, effectiveFrom, map[int64]bool{})
	if err != nil {
		return nil, err
	}
	result, err := s.calculator.Calculate(ctx, product.ID, effectiveFrom)
	if err != nil {
		return nil, err
	}
	version := &domain.ProductVersion{ProductID: product.ID, EffectiveFrom: effectiveFrom, SaleUnitsPerBatchSnapshot: product.SaleUnitsPerBatch, OutputQuantityPerBatchSnapshot: product.OutputQuantityPerBatch, OutputUnitSnapshot: product.OutputUnit, BatchCostCOP: result.BatchCostCOP, CostPerSaleUnitCOP: result.CostPerSaleUnitCOP, CostPerOutputUnitCOP: result.CostPerOutputUnitCOP, SalePricePerUnitCOP: salePriceCOP, TargetMarkupBPSSnapshot: product.TargetMarkupBPS, Notes: notes}
	if product.ProductType == "sellable" && version.SalePricePerUnitCOP == nil {
		version.SalePricePerUnitCOP = old.SalePricePerUnitCOP
	}
	components := make([]domain.ProductVersionComponent, 0, len(result.Components))
	for _, component := range result.Components {
		var sourcePreparation *int64
		if component.PreparationProductID != nil {
			if id, ok := preparationVersions[*component.PreparationProductID]; ok {
				value := id
				sourcePreparation = &value
			}
		}
		components = append(components, domain.ProductVersionComponent{ComponentType: component.Type, ComponentNameSnapshot: component.Name, BatchAmountCOP: component.BatchAmountCOP, SourceIngredientPriceID: component.IngredientPriceID, SourcePreparationVersionID: sourcePreparation, SourceResourceRateID: component.ProductionResourceRateID})
	}
	if err := s.store.CorrectProductVersion(ctx, oldID, version, components, time.Now()); err != nil {
		return nil, err
	}
	version.Components = components
	return version, nil
}
