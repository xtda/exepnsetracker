package domain

import (
	"github.com/shopspring/decimal"
	"time"
)

type OrderSummary struct {
	ID             int64
	CustomerName   string
	OrderedOn      time.Time
	DeliveryAt     *time.Time
	CompletedAt    *time.Time
	Status         string
	TotalCOP       int64
	ProductionCost int64
	ProductNames   string
}

type DashboardMetrics struct {
	Month                       time.Time
	RealizedSalesCOP            int64
	StandardProductionCOP       int64
	ProductionMarginCOP         int64
	CollectionsCOP              int64
	PaidExpensesCOP             int64
	CashMovementCOP             int64
	WorkbookSalesCOP            int64
	IncurredExpensesCOP         int64
	SalesVsExpensesCOP          int64
	InProgressOrderValueCOP     int64
	CompletedOrderCount         int64
	AverageOrderValueCOP        int64
	ProductionMarginPercent     float64
	ActualProductionExpensesCOP int64
	ProductionCostVarianceCOP   int64
	UnpaidExpensesCOP           int64
}

type MonthlyPoint struct {
	MonthLabel          string
	SalesCOP            int64
	ProductionCostCOP   int64
	ProductionMarginCOP int64
	CollectionsCOP      int64
	PaidExpensesCOP     int64
	CashMovementCOP     int64
}

type ExpenseCategoryTotal struct {
	Name     string
	TotalCOP int64
}

type ProductCostImpact struct {
	ProductID   int64
	ProductName string
	BeforeCOP   int64
	AfterCOP    int64
	DeltaCOP    int64
	Percent     float64
}

type IngredientPriceChange struct {
	IngredientID   int64
	IngredientName string
	EffectiveFrom  time.Time
	Unit           string
	Before         decimal.Decimal
	After          decimal.Decimal
	Delta          decimal.Decimal
	Percent        float64
}
