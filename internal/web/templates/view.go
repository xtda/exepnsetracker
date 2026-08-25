package templates

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/andrew/dulcecontrol/internal/costing"
	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/andrew/dulcecontrol/internal/importer"
	"github.com/shopspring/decimal"
)

type Meta struct {
	Title        string
	Active       string
	UserName     string
	CSRFToken    string
	BusinessName string
	Flash        string
	Locale       string
}

func Locale(meta Meta) string {
	if meta.Locale == "en" {
		return "en"
	}
	return "es"
}

type DashboardView struct {
	Meta       Meta
	Metrics    domain.DashboardMetrics
	Points     []domain.MonthlyPoint
	Categories []domain.ExpenseCategoryTotal
	Recent     []domain.OrderSummary
	Month      string
}

type IngredientsView struct {
	Meta        Meta
	Ingredients []domain.Ingredient
	Error       string
}

type IngredientView struct {
	Meta       Meta
	Ingredient *domain.Ingredient
	Prices     []domain.IngredientPrice
	Impacts    []domain.ProductCostImpact
	Error      string
}
type PriceChangesView struct {
	Meta    Meta
	Changes []domain.IngredientPriceChange
	From    string
	To      string
}

type ProductsView struct {
	Meta     Meta
	Products []domain.Product
	Error    string
}

type ProductView struct {
	Meta        Meta
	Product     *domain.Product
	Preview     costing.Result
	PreviewErr  string
	Recipe      []domain.RecipeComponent
	Usages      []domain.ProductResourceUsage
	Versions    []domain.ProductVersion
	Ingredients []domain.Ingredient
	Products    []domain.Product
	Resources   []domain.ProductionResource
	Downstream  []domain.Product
	Error       string
}

type ResourcesView struct {
	Meta      Meta
	Resources []domain.ProductionResource
	Error     string
}

type ResourceView struct {
	Meta     Meta
	Resource *domain.ProductionResource
	Rates    []domain.ProductionResourceRate
	Error    string
}

type OrdersView struct {
	Meta         Meta
	Orders       []domain.OrderSummary
	Products     []domain.Product
	Customers    []domain.Customer
	Order        *domain.Order
	Status       string
	Query        string
	DeliveryFrom string
	DeliveryTo   string
	Error        string
}

type CustomersView struct {
	Meta      Meta
	Customers []domain.Customer
	Customer  *domain.Customer
	Query     string
	Error     string
}

func CustomerValue(customer *domain.Customer, field string) string {
	if customer == nil {
		return ""
	}
	switch field {
	case "name":
		return customer.Name
	case "phone":
		return customer.Phone
	case "notes":
		return customer.Notes
	}
	return ""
}
func CustomerOptionLabel(customer domain.Customer) string {
	if customer.Phone == "" {
		return customer.Name
	}
	return customer.Name + " · " + customer.Phone
}
func OrderCustomerID(order *domain.Order) int64 {
	if order == nil {
		return 0
	}
	return order.CustomerID
}
func OrderNewCustomerValue(order *domain.Order, field string) string {
	if order == nil || order.CustomerID > 0 || order.Customer == nil {
		return ""
	}
	return CustomerValue(order.Customer, field)
}
func OrdersForCustomer(customer *domain.Customer) string {
	if customer == nil {
		return "/orders"
	}
	return "/orders?q=" + url.QueryEscape(customer.Name)
}

func OrderFormTitle(order *domain.Order) string {
	if order == nil {
		return "Nuevo pedido"
	}
	return fmt.Sprintf("Editar pedido #%04d", order.ID)
}
func OrderFormAction(order *domain.Order) templ.SafeURL {
	if order == nil {
		return "/orders"
	}
	return templ.SafeURL(fmt.Sprintf("/orders/%d", order.ID))
}
func OrderFormValue(order *domain.Order, field string) string {
	if order == nil {
		if field == "ordered_on" {
			return time.Now().Format("2006-01-02")
		}
		if field == "status" {
			return "in_progress"
		}
		if field == "delivery_fee" {
			return "0"
		}
		return ""
	}
	switch field {
	case "customer_name":
		return order.CustomerName
	case "customer_phone":
		return order.CustomerPhone
	case "ordered_on":
		return order.OrderedOn.Format("2006-01-02")
	case "delivery_at":
		if order.DeliveryAt != nil {
			return order.DeliveryAt.Format("2006-01-02T15:04")
		}
	case "status":
		return order.Status
	case "delivery_fee":
		return strconv.FormatInt(order.DeliveryFeeCOP, 10)
	case "notes":
		return order.Notes
	}
	return ""
}
func OrderInitialRowCount(order *domain.Order) int {
	if order != nil && len(order.Items) > 0 {
		return len(order.Items)
	}
	return 1
}
func OrderItemProductID(order *domain.Order, index int) int64 {
	if order != nil && index < len(order.Items) {
		return order.Items[index].ProductID
	}
	return 0
}
func OrderItemQuantity(order *domain.Order, index int) string {
	if order != nil && index < len(order.Items) {
		return order.Items[index].Quantity.String()
	}
	return ""
}
func OrderItemPrice(order *domain.Order, index int) string {
	if order != nil && index < len(order.Items) {
		return strconv.FormatInt(order.Items[index].UnitPriceCOP, 10)
	}
	return ""
}

func ResourceUsageRowCount(usages []domain.ProductResourceUsage) int {
	if len(usages) > 0 {
		return len(usages)
	}
	return 1
}
func ResourceUsageID(usages []domain.ProductResourceUsage, index int) int64 {
	if index < len(usages) {
		return usages[index].ProductionResourceID
	}
	return 0
}
func ResourceUsageQuantity(usages []domain.ProductResourceUsage, index int) string {
	if index < len(usages) {
		return usages[index].QuantityPerBatch.String()
	}
	return ""
}
func ResourceUsageOverride(usages []domain.ProductResourceUsage, index int) string {
	if index < len(usages) && usages[index].RateOverrideCOPPerBasisUnit != nil {
		return usages[index].RateOverrideCOPPerBasisUnit.String()
	}
	return ""
}
func RecipeOverrideValue(component domain.RecipeComponent) string {
	if component.UnitCostOverrideCOP == nil {
		return ""
	}
	return component.UnitCostOverrideCOP.String()
}
func AllocationLabel(value string) string {
	return map[string]string{"unit": "Por unidad", "batch": "Por lote", "production_minute": "Por minuto de producción", "equipment_minute": "Por minuto de equipo"}[value]
}

type OrderView struct {
	Meta  Meta
	Order *domain.Order
	Error string
}

type ExpensesView struct {
	Meta        Meta
	Expenses    []domain.Expense
	Categories  []domain.ExpenseCategory
	Expense     *domain.Expense
	From        string
	To          string
	CategoryID  int64
	PeriodTotal int64
	Error       string
}

type SettingsView struct {
	Meta       Meta
	Settings   *domain.Settings
	Categories []domain.ExpenseCategory
	Error      string
}

type ImportsView struct {
	Meta  Meta
	Runs  []importer.Run
	Run   *importer.Run
	Error string
}

func ImportSourceLabel(value string) string {
	if value == "control_negocio_reposteria_con_historial" {
		return "Libro con historiales"
	}
	return "Libro simplificado"
}

func ImportStatusLabel(value string) string {
	return map[string]string{"preview": "Pendiente de revisión", "committed": "Importado", "failed": "Falló"}[value]
}

func ImportIssueRow(row int) string {
	if row == 0 {
		return ""
	}
	return fmt.Sprintf(" · fila %d", row)
}

func COP(value int64) string {
	sign := ""
	if value < 0 {
		sign = "−"
		value = -value
	}
	raw := strconv.FormatInt(value, 10)
	parts := make([]string, 0, (len(raw)+2)/3)
	for len(raw) > 3 {
		parts = append([]string{raw[len(raw)-3:]}, parts...)
		raw = raw[:len(raw)-3]
	}
	parts = append([]string{raw}, parts...)
	return sign + "COP " + strings.Join(parts, ".")
}

func Date(value time.Time) string {
	if value.IsZero() {
		return "—"
	}
	return formatSpanishDate(value)
}

func DateTime(value *time.Time) string {
	if value == nil || value.IsZero() {
		return "Sin fecha"
	}
	return formatSpanishDate(*value) + value.Format(" · 15:04")
}

func formatSpanishDate(value time.Time) string {
	months := []string{"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"}
	return fmt.Sprintf("%02d %s %04d", value.Day(), months[int(value.Month())-1], value.Year())
}

func Percent(value float64) string { return fmt.Sprintf("%.1f%%", value*100) }

func Decimal(value decimal.Decimal) string { return value.StringFixedBank(2) }

func URL(path string, id int64) templ.SafeURL {
	return templ.SafeURL(fmt.Sprintf("%s/%d", path, id))
}

func StatusLabel(status string) string {
	return map[string]string{"quote": "Cotización", "confirmed": "Confirmado", "in_progress": "En proceso", "completed": "Completado", "cancelled": "Cancelado"}[status]
}

func StatusClass(status string) string {
	return "status status--" + strings.ReplaceAll(status, "_", "-")
}

func PaymentStatusLabel(status string) string {
	if status == "completed" {
		return "Pagado"
	}
	if status == "cancelled" {
		return "No aplica"
	}
	return "Pendiente"
}

func dashboardJSON(points []domain.MonthlyPoint) string {
	payload := map[string]any{
		"labels":      pointsMap(points, func(p domain.MonthlyPoint) any { return p.MonthLabel }),
		"sales":       pointsMap(points, func(p domain.MonthlyPoint) any { return p.SalesCOP }),
		"cost":        pointsMap(points, func(p domain.MonthlyPoint) any { return p.ProductionCostCOP }),
		"margin":      pointsMap(points, func(p domain.MonthlyPoint) any { return p.ProductionMarginCOP }),
		"collections": pointsMap(points, func(p domain.MonthlyPoint) any { return p.CollectionsCOP }),
		"expenses":    pointsMap(points, func(p domain.MonthlyPoint) any { return p.PaidExpensesCOP }),
		"cash":        pointsMap(points, func(p domain.MonthlyPoint) any { return p.CashMovementCOP }),
	}
	encoded, _ := json.Marshal(payload)
	return string(encoded)
}

func ingredientJSON(prices []domain.IngredientPrice) string {
	labels := make([]string, 0, len(prices))
	values := make([]float64, 0, len(prices))
	for i := len(prices) - 1; i >= 0; i-- {
		if prices[i].SupersededAt != nil {
			continue
		}
		labels = append(labels, prices[i].EffectiveFrom.Format("2006-01-02"))
		value, _ := prices[i].NormalizedUnitCost.Float64()
		values = append(values, value)
	}
	encoded, _ := json.Marshal(map[string]any{"labels": labels, "values": values})
	return string(encoded)
}

func productHistoryJSON(versions []domain.ProductVersion) string {
	labels := make([]string, 0, len(versions))
	costs := make([]int64, 0, len(versions))
	prices := make([]int64, 0, len(versions))
	for i := len(versions) - 1; i >= 0; i-- {
		if versions[i].SupersededAt != nil {
			continue
		}
		labels = append(labels, versions[i].EffectiveFrom.Format("2006-01-02"))
		cost := versions[i].BatchCostCOP
		if versions[i].CostPerSaleUnitCOP != nil {
			cost = *versions[i].CostPerSaleUnitCOP
		}
		costs = append(costs, cost)
		prices = append(prices, intValue(versions[i].SalePricePerUnitCOP))
	}
	encoded, _ := json.Marshal(map[string]any{"labels": labels, "costs": costs, "prices": prices})
	return string(encoded)
}

func IngredientChange(prices []domain.IngredientPrice, index int) string {
	if index < 0 || index+1 >= len(prices) || prices[index].SupersededAt != nil {
		return "—"
	}
	current := prices[index].NormalizedUnitCost
	var previous *decimal.Decimal
	for i := index + 1; i < len(prices); i++ {
		if prices[i].SupersededAt == nil {
			value := prices[i].NormalizedUnitCost
			previous = &value
			break
		}
	}
	if previous == nil || previous.IsZero() {
		return "—"
	}
	delta := current.Sub(*previous)
	percent := delta.Div(*previous).Mul(decimal.NewFromInt(100))
	sign := "+"
	if delta.IsNegative() {
		sign = ""
	}
	return fmt.Sprintf("%s%s (%s%s%%)", sign, delta.StringFixedBank(2), sign, percent.StringFixedBank(1))
}

func ExpenseFormTitle(expense *domain.Expense) string {
	if expense == nil {
		return "Registrar gasto"
	}
	return "Editar gasto"
}
func ExpenseSubmitLabel(expense *domain.Expense) string {
	if expense == nil {
		return "Guardar gasto"
	}
	return "Guardar cambios"
}
func ExpenseFormAction(expense *domain.Expense) templ.SafeURL {
	if expense == nil {
		return "/expenses"
	}
	return templ.SafeURL(fmt.Sprintf("/expenses/%d", expense.ID))
}
func ExpenseDate(expense *domain.Expense, paid bool) string {
	if expense == nil {
		return time.Now().Format("2006-01-02")
	}
	if paid {
		if expense.PaidOn == nil {
			return ""
		}
		return expense.PaidOn.Format("2006-01-02")
	}
	return expense.IncurredOn.Format("2006-01-02")
}
func ExpenseSupplier(expense *domain.Expense) string {
	if expense == nil {
		return ""
	}
	return expense.Supplier
}
func ExpenseDescription(expense *domain.Expense) string {
	if expense == nil {
		return ""
	}
	return expense.Description
}
func ExpenseSubtotal(expense *domain.Expense) string {
	if expense == nil {
		return ""
	}
	return strconv.FormatInt(expense.SubtotalCOP, 10)
}
func ExpenseTax(expense *domain.Expense) string {
	if expense == nil {
		return "0"
	}
	return strconv.FormatInt(expense.TaxCOP, 10)
}
func pointsMap(points []domain.MonthlyPoint, fn func(domain.MonthlyPoint) any) []any {
	values := make([]any, len(points))
	for i, point := range points {
		values[i] = fn(point)
	}
	return values
}

func intValue(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

func MarkupPercent(value *int64) string {
	if value == nil {
		return ""
	}
	return decimal.NewFromInt(*value).Div(decimal.NewFromInt(100)).String()
}
