package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/shopspring/decimal"
	"github.com/uptrace/bun"
)

func (s *Store) Settings(ctx context.Context) (*domain.Settings, error) {
	settings := new(domain.Settings)
	err := s.db.NewSelect().Model(settings).Where("id = 1").Scan(ctx)
	return settings, err
}

func (s *Store) UpdateSettings(ctx context.Context, settings *domain.Settings) error {
	_, err := s.db.NewUpdate().Model(settings).
		Column("business_name", "currency_code", "timezone").
		Set("updated_at = CURRENT_TIMESTAMP").WherePK().Exec(ctx)
	return err
}

func (s *Store) Ingredients(ctx context.Context, activeOnly bool) ([]domain.Ingredient, error) {
	var ingredients []domain.Ingredient
	query := s.db.NewSelect().Model(&ingredients).OrderExpr("name COLLATE NOCASE")
	if activeOnly {
		query.Where("active = 1")
	}
	if err := query.Scan(ctx); err != nil {
		return nil, err
	}
	now := time.Now()
	for i := range ingredients {
		price, err := s.IngredientPriceAt(ctx, ingredients[i].ID, now)
		if err == nil {
			ingredients[i].CurrentPrice = price
		} else if err != sql.ErrNoRows {
			return nil, err
		}
	}
	return ingredients, nil
}

func (s *Store) Ingredient(ctx context.Context, id int64) (*domain.Ingredient, error) {
	ingredient := new(domain.Ingredient)
	err := s.db.NewSelect().Model(ingredient).Where("id = ?", id).Scan(ctx)
	return ingredient, err
}

func (s *Store) CreateIngredient(ctx context.Context, ingredient *domain.Ingredient, price *domain.IngredientPrice) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(ingredient).Exec(ctx); err != nil {
			return err
		}
		if price != nil {
			price.IngredientID = ingredient.ID
			if _, err := tx.NewInsert().Model(price).Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) UpdateIngredient(ctx context.Context, ingredient *domain.Ingredient) error {
	_, err := s.db.NewUpdate().Model(ingredient).Column("name", "category", "canonical_unit", "active").Set("updated_at = CURRENT_TIMESTAMP").WherePK().Exec(ctx)
	return err
}

func (s *Store) AddIngredientPrice(ctx context.Context, price *domain.IngredientPrice) error {
	_, err := s.db.NewInsert().Model(price).Exec(ctx)
	return err
}

func (s *Store) IngredientPrices(ctx context.Context, ingredientID int64) ([]domain.IngredientPrice, error) {
	var prices []domain.IngredientPrice
	err := s.db.NewSelect().Model(&prices).Where("ingredient_id = ?", ingredientID).OrderExpr("effective_from DESC, created_at DESC").Scan(ctx)
	return prices, err
}

func (s *Store) IngredientPrice(ctx context.Context, id int64) (*domain.IngredientPrice, error) {
	price := new(domain.IngredientPrice)
	err := s.db.NewSelect().Model(price).Where("id = ?", id).Scan(ctx)
	return price, err
}

func (s *Store) IngredientPriceAt(ctx context.Context, ingredientID int64, at time.Time) (*domain.IngredientPrice, error) {
	price := new(domain.IngredientPrice)
	err := s.db.NewSelect().Model(price).
		Where("ingredient_id = ?", ingredientID).
		Where("superseded_at IS NULL").
		Where("effective_from <= ?", at).
		OrderExpr("effective_from DESC, created_at DESC").
		Limit(1).
		Scan(ctx)
	return price, err
}

func (s *Store) CorrectIngredientPrice(ctx context.Context, oldID int64, replacement *domain.IngredientPrice, now time.Time) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		old := new(domain.IngredientPrice)
		if err := tx.NewSelect().Model(old).Where("id = ?", oldID).Where("superseded_at IS NULL").Scan(ctx); err != nil {
			return err
		}
		if _, err := tx.NewUpdate().Model(old).Set("superseded_at = ?", now).Set("updated_at = CURRENT_TIMESTAMP").WherePK().Exec(ctx); err != nil {
			return err
		}
		replacement.IngredientID = old.IngredientID
		replacement.SupersedesPriceID = &old.ID
		_, err := tx.NewInsert().Model(replacement).Exec(ctx)
		return err
	})
}

func (s *Store) ProductionResources(ctx context.Context, activeOnly bool) ([]domain.ProductionResource, error) {
	var resources []domain.ProductionResource
	query := s.db.NewSelect().Model(&resources).OrderExpr("name COLLATE NOCASE")
	if activeOnly {
		query.Where("active = 1")
	}
	if err := query.Scan(ctx); err != nil {
		return nil, err
	}
	now := time.Now()
	for i := range resources {
		rate, err := s.ResourceRateAt(ctx, resources[i].ID, now)
		if err == nil {
			resources[i].CurrentRate = rate
		} else if err != sql.ErrNoRows {
			return nil, err
		}
	}
	return resources, nil
}

func (s *Store) ProductionResource(ctx context.Context, id int64) (*domain.ProductionResource, error) {
	resource := new(domain.ProductionResource)
	err := s.db.NewSelect().Model(resource).Where("id = ?", id).Scan(ctx)
	return resource, err
}

func (s *Store) CreateProductionResource(ctx context.Context, resource *domain.ProductionResource, rate *domain.ProductionResourceRate) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(resource).Exec(ctx); err != nil {
			return err
		}
		if rate != nil {
			rate.ProductionResourceID = resource.ID
			if _, err := tx.NewInsert().Model(rate).Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) UpdateProductionResource(ctx context.Context, resource *domain.ProductionResource) error {
	_, err := s.db.NewUpdate().Model(resource).Column("name", "equipment_name", "active").Set("updated_at = CURRENT_TIMESTAMP").WherePK().Exec(ctx)
	return err
}

func (s *Store) AddResourceRate(ctx context.Context, rate *domain.ProductionResourceRate) error {
	_, err := s.db.NewInsert().Model(rate).Exec(ctx)
	return err
}

func (s *Store) ResourceRate(ctx context.Context, id int64) (*domain.ProductionResourceRate, error) {
	rate := new(domain.ProductionResourceRate)
	err := s.db.NewSelect().Model(rate).Where("id = ?", id).Scan(ctx)
	return rate, err
}

func (s *Store) CorrectResourceRate(ctx context.Context, oldID int64, replacement *domain.ProductionResourceRate, now time.Time) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		old := new(domain.ProductionResourceRate)
		if err := tx.NewSelect().Model(old).Where("id = ?", oldID).Where("superseded_at IS NULL").Scan(ctx); err != nil {
			return err
		}
		if _, err := tx.NewUpdate().Model(old).Set("superseded_at = ?", now).Set("updated_at = CURRENT_TIMESTAMP").WherePK().Exec(ctx); err != nil {
			return err
		}
		replacement.ProductionResourceID = old.ProductionResourceID
		replacement.SupersedesRateID = &old.ID
		_, err := tx.NewInsert().Model(replacement).Exec(ctx)
		return err
	})
}

func (s *Store) ResourceRates(ctx context.Context, resourceID int64) ([]domain.ProductionResourceRate, error) {
	var rates []domain.ProductionResourceRate
	err := s.db.NewSelect().Model(&rates).Where("production_resource_id = ?", resourceID).OrderExpr("effective_from DESC, created_at DESC").Scan(ctx)
	return rates, err
}

func (s *Store) ResourceRateAt(ctx context.Context, resourceID int64, at time.Time) (*domain.ProductionResourceRate, error) {
	rate := new(domain.ProductionResourceRate)
	err := s.db.NewSelect().Model(rate).
		Where("production_resource_id = ?", resourceID).
		Where("superseded_at IS NULL").
		Where("effective_from <= ?", at).
		OrderExpr("effective_from DESC, created_at DESC").
		Limit(1).
		Scan(ctx)
	return rate, err
}

func (s *Store) Products(ctx context.Context, activeOnly bool) ([]domain.Product, error) {
	var products []domain.Product
	query := s.db.NewSelect().Model(&products).OrderExpr("product_type, name COLLATE NOCASE")
	if activeOnly {
		query.Where("active = 1")
	}
	if err := query.Scan(ctx); err != nil {
		return nil, err
	}
	for i := range products {
		version, err := s.ProductVersionAt(ctx, products[i].ID, time.Now())
		if err == nil {
			products[i].CurrentVersion = version
		} else if err != sql.ErrNoRows {
			return nil, err
		}
	}
	return products, nil
}

func (s *Store) Product(ctx context.Context, id int64) (*domain.Product, error) {
	product := new(domain.Product)
	err := s.db.NewSelect().Model(product).Where("id = ?", id).Scan(ctx)
	return product, err
}

func (s *Store) CreateProduct(ctx context.Context, product *domain.Product) error {
	_, err := s.db.NewInsert().Model(product).Exec(ctx)
	return err
}

func (s *Store) UpdateProduct(ctx context.Context, product *domain.Product) error {
	_, err := s.db.NewUpdate().Model(product).
		Column("name", "product_type", "sale_units_per_batch", "output_quantity_per_batch", "output_unit", "yield_is_provisional", "labor_minutes_per_batch", "hourly_rate_cop", "target_markup_bps", "active").
		Set("updated_at = CURRENT_TIMESTAMP").WherePK().Exec(ctx)
	return err
}

func (s *Store) RecipeComponents(ctx context.Context, productID int64) ([]domain.RecipeComponent, error) {
	var components []domain.RecipeComponent
	if err := s.db.NewSelect().Model(&components).Where("product_id = ?", productID).OrderExpr("id").Scan(ctx); err != nil {
		return nil, err
	}
	for i := range components {
		if components[i].IngredientID != nil {
			ingredient, err := s.Ingredient(ctx, *components[i].IngredientID)
			if err != nil {
				return nil, err
			}
			components[i].Ingredient = ingredient
		}
		if components[i].PreparationProductID != nil {
			product, err := s.Product(ctx, *components[i].PreparationProductID)
			if err != nil {
				return nil, err
			}
			components[i].Preparation = product
		}
	}
	return components, nil
}

func (s *Store) ReplaceRecipeComponents(ctx context.Context, productID int64, components []domain.RecipeComponent) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewDelete().Model((*domain.RecipeComponent)(nil)).Where("product_id = ?", productID).Exec(ctx); err != nil {
			return err
		}
		for i := range components {
			components[i].ProductID = productID
			if _, err := tx.NewInsert().Model(&components[i]).Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) ProductResourceUsages(ctx context.Context, productID int64) ([]domain.ProductResourceUsage, error) {
	var usages []domain.ProductResourceUsage
	if err := s.db.NewSelect().Model(&usages).Where("product_id = ?", productID).OrderExpr("id").Scan(ctx); err != nil {
		return nil, err
	}
	for i := range usages {
		resource, err := s.ProductionResource(ctx, usages[i].ProductionResourceID)
		if err != nil {
			return nil, err
		}
		usages[i].Resource = resource
	}
	return usages, nil
}

func (s *Store) ReplaceProductResourceUsages(ctx context.Context, productID int64, usages []domain.ProductResourceUsage) error {
	for _, usage := range usages {
		if usage.RateOverrideCOPPerBasisUnit != nil && usage.RateOverrideCOPPerBasisUnit.IsNegative() {
			return fmt.Errorf("production cost rate override cannot be negative")
		}
	}
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewDelete().Model((*domain.ProductResourceUsage)(nil)).Where("product_id = ?", productID).Exec(ctx); err != nil {
			return err
		}
		for i := range usages {
			usages[i].ProductID = productID
			if _, err := tx.NewInsert().Model(&usages[i]).Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) ProductVersions(ctx context.Context, productID int64) ([]domain.ProductVersion, error) {
	var versions []domain.ProductVersion
	err := s.db.NewSelect().Model(&versions).Where("product_id = ?", productID).OrderExpr("effective_from DESC, created_at DESC").Scan(ctx)
	return versions, err
}

func (s *Store) ProductVersion(ctx context.Context, id int64) (*domain.ProductVersion, error) {
	version := new(domain.ProductVersion)
	if err := s.db.NewSelect().Model(version).Where("id = ?", id).Scan(ctx); err != nil {
		return nil, err
	}
	components, err := s.ProductVersionComponents(ctx, id)
	if err != nil {
		return nil, err
	}
	version.Components = components
	return version, nil
}

func (s *Store) CorrectProductVersion(ctx context.Context, oldID int64, replacement *domain.ProductVersion, components []domain.ProductVersionComponent, now time.Time) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		old := new(domain.ProductVersion)
		if err := tx.NewSelect().Model(old).Where("id = ?", oldID).Where("superseded_at IS NULL").Scan(ctx); err != nil {
			return err
		}
		if _, err := tx.NewUpdate().Model(old).Set("superseded_at = ?", now).Set("updated_at = CURRENT_TIMESTAMP").WherePK().Exec(ctx); err != nil {
			return err
		}
		replacement.ProductID = old.ProductID
		replacement.SupersedesVersionID = &old.ID
		if _, err := tx.NewInsert().Model(replacement).Exec(ctx); err != nil {
			return err
		}
		for i := range components {
			components[i].ProductVersionID = replacement.ID
			if _, err := tx.NewInsert().Model(&components[i]).Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) ProductVersionAt(ctx context.Context, productID int64, at time.Time) (*domain.ProductVersion, error) {
	version := new(domain.ProductVersion)
	if err := s.db.NewSelect().Model(version).
		Where("product_id = ?", productID).
		Where("superseded_at IS NULL").
		Where("effective_from <= ?", at).
		OrderExpr("effective_from DESC, created_at DESC").Limit(1).Scan(ctx); err != nil {
		return nil, err
	}
	components, err := s.ProductVersionComponents(ctx, version.ID)
	if err != nil {
		return nil, err
	}
	version.Components = components
	return version, nil
}

func (s *Store) ProductVersionComponents(ctx context.Context, versionID int64) ([]domain.ProductVersionComponent, error) {
	var components []domain.ProductVersionComponent
	err := s.db.NewSelect().Model(&components).Where("product_cost_price_history_id = ?", versionID).OrderExpr("id").Scan(ctx)
	return components, err
}

func (s *Store) InsertProductVersion(ctx context.Context, version *domain.ProductVersion, components []domain.ProductVersionComponent) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(version).Exec(ctx); err != nil {
			return err
		}
		for i := range components {
			components[i].ProductVersionID = version.ID
			if _, err := tx.NewInsert().Model(&components[i]).Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}

func NormalizePackage(quantity decimal.Decimal, unit, canonical string) (decimal.Decimal, error) {
	if !quantity.IsPositive() {
		return decimal.Zero, fmt.Errorf("package quantity must be positive")
	}
	switch {
	case unit == canonical:
		return quantity, nil
	case unit == "kg" && canonical == "g":
		return quantity.Mul(decimal.NewFromInt(1000)), nil
	case unit == "l" && canonical == "ml":
		return quantity.Mul(decimal.NewFromInt(1000)), nil
	default:
		return decimal.Zero, fmt.Errorf("cannot convert %s to %s", unit, canonical)
	}
}

func (s *Store) ProductsAffectedByIngredient(ctx context.Context, ingredientID int64) ([]domain.Product, error) {
	var directIDs []int64
	if err := s.db.NewSelect().TableExpr("recipe_components").Column("product_id").Where("ingredient_id = ?", ingredientID).Scan(ctx, &directIDs); err != nil {
		return nil, err
	}
	affected := map[int64]bool{}
	queue := append([]int64(nil), directIDs...)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if affected[id] {
			continue
		}
		affected[id] = true
		var parents []int64
		if err := s.db.NewSelect().TableExpr("recipe_components").Column("product_id").Where("preparation_product_id = ?", id).Scan(ctx, &parents); err != nil {
			return nil, err
		}
		queue = append(queue, parents...)
	}
	products := make([]domain.Product, 0, len(affected))
	for id := range affected {
		product, err := s.Product(ctx, id)
		if err != nil {
			return nil, err
		}
		products = append(products, *product)
	}
	return products, nil
}

func (s *Store) ProductsAffectedByPreparation(ctx context.Context, preparationID int64) ([]domain.Product, error) {
	affected := map[int64]bool{}
	queue := []int64{preparationID}
	for len(queue) > 0 {
		candidate := queue[0]
		queue = queue[1:]
		var parents []int64
		if err := s.db.NewSelect().TableExpr("recipe_components").Column("product_id").Where("preparation_product_id = ?", candidate).Scan(ctx, &parents); err != nil {
			return nil, err
		}
		for _, id := range parents {
			if !affected[id] {
				affected[id] = true
				queue = append(queue, id)
			}
		}
	}
	products := make([]domain.Product, 0, len(affected))
	for id := range affected {
		product, err := s.Product(ctx, id)
		if err != nil {
			return nil, err
		}
		products = append(products, *product)
	}
	return products, nil
}

func (s *Store) IngredientPriceChanges(ctx context.Context, from, to time.Time) ([]domain.IngredientPriceChange, error) {
	ingredients, err := s.Ingredients(ctx, false)
	if err != nil {
		return nil, err
	}
	var changes []domain.IngredientPriceChange
	for _, ingredient := range ingredients {
		prices, err := s.IngredientPrices(ctx, ingredient.ID)
		if err != nil {
			return nil, err
		}
		for index, current := range prices {
			if current.SupersededAt != nil || current.EffectiveFrom.Before(from) || !current.EffectiveFrom.Before(to) {
				continue
			}
			var previous *domain.IngredientPrice
			for i := index + 1; i < len(prices); i++ {
				if prices[i].SupersededAt == nil {
					previous = &prices[i]
					break
				}
			}
			if previous == nil || previous.NormalizedUnitCost.IsZero() {
				continue
			}
			delta := current.NormalizedUnitCost.Sub(previous.NormalizedUnitCost)
			percentValue, _ := delta.Div(previous.NormalizedUnitCost).Float64()
			changes = append(changes, domain.IngredientPriceChange{IngredientID: ingredient.ID, IngredientName: ingredient.Name, EffectiveFrom: current.EffectiveFrom, Unit: ingredient.CanonicalUnit, Before: previous.NormalizedUnitCost, After: current.NormalizedUnitCost, Delta: delta, Percent: percentValue})
		}
	}
	return changes, nil
}
