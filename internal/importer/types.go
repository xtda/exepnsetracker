package importer

import (
	"encoding/json"
	"time"

	"github.com/uptrace/bun"
)

type Run struct {
	bun.BaseModel   `bun:"table:import_runs"`
	ID              int64 `bun:",pk,autoincrement"`
	FileName        string
	FileSHA256      string
	SourceKind      string
	Status          string
	PayloadJSON     string
	SummaryJSON     string
	WarningsJSON    string
	ErrorText       string
	CreatedByUserID int64
	CreatedAt       time.Time
	CommittedAt     *time.Time
	Summary         Summary `bun:"-"`
	Warnings        []Issue `bun:"-"`
	Errors          []Issue `bun:"-"`
}

type Issue struct {
	Sheet   string `json:"sheet"`
	Row     int    `json:"row"`
	Message string `json:"message"`
}

type Summary struct {
	Ingredients      int `json:"ingredients"`
	IngredientPrices int `json:"ingredient_prices"`
	Products         int `json:"products"`
	RecipeLines      int `json:"recipe_lines"`
	Resources        int `json:"resources"`
	ProductVersions  int `json:"product_versions"`
	Customers        int `json:"customers"`
	Orders           int `json:"orders"`
	Expenses         int `json:"expenses"`
}

type Dataset struct {
	SourceKind       string            `json:"source_kind"`
	Ingredients      []Ingredient      `json:"ingredients"`
	IngredientPrices []IngredientPrice `json:"ingredient_prices"`
	Products         []Product         `json:"products"`
	Recipes          []Recipe          `json:"recipes"`
	Resources        []Resource        `json:"resources"`
	Usages           []Usage           `json:"usages"`
	Versions         []Version         `json:"versions"`
	Orders           []Order           `json:"orders"`
	Expenses         []Expense         `json:"expenses"`
	Warnings         []Issue           `json:"warnings"`
	Errors           []Issue           `json:"errors"`
}

type Ingredient struct {
	Name, Category, Unit, Sheet string
	Row                         int
}
type IngredientPrice struct {
	Ingredient, Quantity, Unit            string
	CostCOP                               int64
	Supplier, EffectiveFrom, Notes, Sheet string
	Row                                   int
}
type Product struct {
	Name, ProductType, SaleUnits, OutputQuantity, OutputUnit string
	Provisional                                              bool
	MarkupBPS                                                *int64
	Sheet                                                    string
	Row                                                      int
}
type Recipe struct {
	Product, Ingredient, Quantity, Unit, Sheet string
	Row                                        int
}
type Resource struct {
	Name, ConceptCode, CostType, Rate, EffectiveFrom, Sheet string
	Row                                                     int
}
type Usage struct {
	Product, Resource, Quantity, Sheet string
	Row                                int
}
type Version struct {
	Product, EffectiveFrom    string
	BatchCostCOP              int64
	UnitCostCOP, SalePriceCOP *int64
	Sheet                     string
	Row                       int
}
type Order struct {
	OrderedOn, Customer, Product, Quantity, Status string
	UnitPriceCOP, UnitCostCOP                      *int64
	DeliveryFeeCOP                                 int64
	Notes, Sheet                                   string
	Row                                            int
}
type Expense struct {
	IncurredOn, Supplier, Category, Description string
	SubtotalCOP, TaxCOP, TotalCOP               int64
	Sheet                                       string
	Row                                         int
}

func (d *Dataset) Summary() Summary {
	customers := make(map[string]struct{})
	for _, order := range d.Orders {
		if key := normalize(order.Customer); key != "" {
			customers[key] = struct{}{}
		}
	}
	return Summary{
		Ingredients:      len(d.Ingredients),
		IngredientPrices: len(d.IngredientPrices),
		Products:         len(d.Products),
		RecipeLines:      len(d.Recipes),
		Resources:        len(d.Resources),
		ProductVersions:  len(d.Versions),
		Customers:        len(customers),
		Orders:           len(d.Orders),
		Expenses:         len(d.Expenses),
	}
}

func hydrateRun(run *Run) {
	_ = json.Unmarshal([]byte(run.SummaryJSON), &run.Summary)
	_ = json.Unmarshal([]byte(run.WarningsJSON), &run.Warnings)
	var dataset Dataset
	if json.Unmarshal([]byte(run.PayloadJSON), &dataset) == nil {
		run.Errors = dataset.Errors
	}
}
