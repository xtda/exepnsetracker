package domain

import (
	"time"

	"github.com/shopspring/decimal"
	"github.com/uptrace/bun"
)

type Settings struct {
	bun.BaseModel `bun:"table:settings"`
	ID            int64 `bun:",pk"`
	BusinessName  string
	CurrencyCode  string
	Timezone      string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type User struct {
	bun.BaseModel `bun:"table:users"`
	ID            int64 `bun:",pk,autoincrement"`
	Email         string
	Name          string
	PasswordHash  string
	Locale        string
	Active        bool
	LastLoginAt   *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Session struct {
	bun.BaseModel `bun:"table:sessions"`
	ID            string `bun:",pk"`
	UserID        int64
	CSRFToken     string
	ExpiresAt     time.Time
	CreatedAt     time.Time
}

type Ingredient struct {
	bun.BaseModel `bun:"table:ingredients"`
	ID            int64 `bun:",pk,autoincrement"`
	Name          string
	Category      string
	CanonicalUnit string
	Active        bool
	CreatedAt     time.Time
	UpdatedAt     time.Time
	CurrentPrice  *IngredientPrice `bun:"-"`
}

type IngredientPrice struct {
	bun.BaseModel      `bun:"table:ingredient_price_history"`
	ID                 int64 `bun:",pk,autoincrement"`
	IngredientID       int64
	PackageQuantity    decimal.Decimal
	PackageUnit        string
	NormalizedQuantity decimal.Decimal
	PackageCostCOP     int64
	NormalizedUnitCost decimal.Decimal
	Supplier           string
	EffectiveFrom      time.Time
	Notes              string
	SupersedesPriceID  *int64
	SupersededAt       *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type ProductionResource struct {
	bun.BaseModel   `bun:"table:production_resources"`
	ID              int64 `bun:",pk,autoincrement"`
	Name            string
	ConceptCode     string
	CostType        string
	AllocationBasis string
	EquipmentName   string
	Active          bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
	CurrentRate     *ProductionResourceRate `bun:"-"`
}

type ProductionResourceRate struct {
	bun.BaseModel          `bun:"table:production_resource_rate_history"`
	ID                     int64 `bun:",pk,autoincrement"`
	ProductionResourceID   int64
	RateCOPPerBasisUnit    decimal.Decimal
	EffectiveFrom          time.Time
	SourcePeriodStart      *time.Time
	SourcePeriodEnd        *time.Time
	SourceCostCOP          *int64
	BusinessUseBPS         int64
	NormalCapacityQuantity *decimal.Decimal
	Notes                  string
	SupersedesRateID       *int64
	SupersededAt           *time.Time
	CreatedAt              time.Time
	UpdatedAt              time.Time
}

type Product struct {
	bun.BaseModel `bun:"table:products"`
	ID            int64 `bun:",pk,autoincrement"`
	Name          string
	ProductType   string
	// Compatibility-only yield values preserve imported and historical recipes.
	// New products use an implicit single sale/output unit and these are not user-editable.
	SaleUnitsPerBatch      *decimal.Decimal
	OutputQuantityPerBatch *decimal.Decimal
	OutputUnit             string `bun:",nullzero"`
	// Legacy product labor/yield fields are retained for database compatibility.
	// The active calculator ignores them; labor is a production resource.
	YieldIsProvisional   bool
	LaborMinutesPerBatch int64
	HourlyRateCOP        int64
	TargetMarkupBPS      *int64
	Active               bool
	CreatedAt            time.Time
	UpdatedAt            time.Time
	CurrentVersion       *ProductVersion `bun:"-"`
}

type RecipeComponent struct {
	bun.BaseModel        `bun:"table:recipe_components"`
	ID                   int64 `bun:",pk,autoincrement"`
	ProductID            int64
	IngredientID         *int64
	PreparationProductID *int64
	QuantityPerBatch     decimal.Decimal
	Unit                 string
	UnitCostOverrideCOP  *decimal.Decimal
	CreatedAt            time.Time
	UpdatedAt            time.Time
	Ingredient           *Ingredient `bun:"-"`
	Preparation          *Product    `bun:"-"`
}

type ProductResourceUsage struct {
	bun.BaseModel               `bun:"table:product_resource_usage"`
	ID                          int64 `bun:",pk,autoincrement"`
	ProductID                   int64
	ProductionResourceID        int64
	QuantityPerBatch            decimal.Decimal
	RateOverrideCOPPerBasisUnit *decimal.Decimal
	CreatedAt                   time.Time
	UpdatedAt                   time.Time
	Resource                    *ProductionResource `bun:"-"`
}

type ProductVersion struct {
	bun.BaseModel                  `bun:"table:product_cost_price_history"`
	ID                             int64 `bun:",pk,autoincrement"`
	ProductID                      int64
	EffectiveFrom                  time.Time
	SaleUnitsPerBatchSnapshot      *decimal.Decimal
	OutputQuantityPerBatchSnapshot *decimal.Decimal
	OutputUnitSnapshot             string `bun:",nullzero"`
	BatchCostCOP                   int64
	CostPerSaleUnitCOP             *int64
	CostPerOutputUnitCOP           *decimal.Decimal
	SalePricePerUnitCOP            *int64
	TargetMarkupBPSSnapshot        *int64
	Notes                          string
	SupersedesVersionID            *int64
	SupersededAt                   *time.Time
	CreatedAt                      time.Time
	UpdatedAt                      time.Time
	Components                     []ProductVersionComponent `bun:"-"`
}

type ProductVersionComponent struct {
	bun.BaseModel              `bun:"table:product_cost_version_components"`
	ID                         int64 `bun:",pk,autoincrement"`
	ProductVersionID           int64 `bun:"product_cost_price_history_id"`
	ComponentType              string
	ComponentNameSnapshot      string
	BatchAmountCOP             int64
	SourceIngredientPriceID    *int64
	SourcePreparationVersionID *int64
	SourceResourceRateID       *int64
	CreatedAt                  time.Time
	UpdatedAt                  time.Time
}

type Customer struct {
	bun.BaseModel `bun:"table:customers"`
	ID            int64 `bun:",pk,autoincrement"`
	Name          string
	Phone         string
	Notes         string
	Active        bool
	CreatedAt     time.Time
	UpdatedAt     time.Time
	OrderCount    int `bun:"-"`
}

type Order struct {
	bun.BaseModel  `bun:"table:orders"`
	ID             int64 `bun:",pk,autoincrement"`
	CustomerID     int64
	CustomerName   string `bun:"customer_name_snapshot"`
	CustomerPhone  string `bun:"customer_phone_snapshot"`
	OrderedOn      time.Time
	DeliveryAt     *time.Time
	Status         string
	DeliveryFeeCOP int64
	Notes          string
	CancelledAt    *time.Time
	CompletedAt    *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Items          []OrderItem `bun:"-"`
	Customer       *Customer   `bun:"-"`
}

type OrderItem struct {
	bun.BaseModel             `bun:"table:order_items"`
	ID                        int64 `bun:",pk,autoincrement"`
	OrderID                   int64
	ProductID                 int64
	ProductNameSnapshot       string
	Quantity                  decimal.Decimal
	UnitPriceCOP              int64
	UnitCostSnapshotCOP       int64
	ProductCostPriceHistoryID int64
	CreatedAt                 time.Time
	UpdatedAt                 time.Time
	Components                []OrderItemCostComponent `bun:"-"`
}

type OrderItemCostComponent struct {
	bun.BaseModel                   `bun:"table:order_item_cost_components"`
	ID                              int64 `bun:",pk,autoincrement"`
	OrderItemID                     int64
	ComponentType                   string
	ComponentNameSnapshot           string
	AmountPerUnitCOP                int64
	IngredientPriceHistoryID        *int64
	ProductionResourceRateHistoryID *int64
	CreatedAt                       time.Time
	UpdatedAt                       time.Time
}

type Payment struct {
	bun.BaseModel `bun:"table:payments"`
	ID            int64 `bun:",pk,autoincrement"`
	OrderID       int64
	AmountCOP     int64
	PaidAt        time.Time
	Method        string
	Reference     string
	Notes         string
	VoidedAt      *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type ExpenseCategory struct {
	bun.BaseModel `bun:"table:expense_categories"`
	ID            int64 `bun:",pk,autoincrement"`
	Name          string
	CostTreatment string
	Active        bool
	SortOrder     int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Expense struct {
	bun.BaseModel        `bun:"table:expenses"`
	ID                   int64 `bun:",pk,autoincrement"`
	IncurredOn           time.Time
	PaidOn               *time.Time
	Supplier             string
	ExpenseCategoryID    int64
	Description          string
	SubtotalCOP          int64
	TaxCOP               int64
	TotalCOP             int64
	BusinessUseBPS       int64
	ProductionResourceID *int64
	OrderID              *int64
	VoidedAt             *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
	Category             *ExpenseCategory `bun:"-"`
}
