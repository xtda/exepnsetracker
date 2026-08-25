package templates

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/andrew/dulcecontrol/internal/domain"
)

func TestSpanishCOPFormatting(t *testing.T) {
	if got := COP(1234567); got != "COP 1.234.567" {
		t.Fatalf("COP = %q", got)
	}
	if got := COP(-2500); got != "−COP 2.500" {
		t.Fatalf("negative COP = %q", got)
	}
	date := time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	if got := Date(date); got != "10 jul 2026" {
		t.Fatalf("date = %q", got)
	}
}

func TestOperationalFormsUseRepeatableRowsAndSimpleExpenses(t *testing.T) {
	meta := Meta{Title: "Test", BusinessName: "Dulce", UserName: "Owner", CSRFToken: "token"}
	var orders bytes.Buffer
	if err := OrderForm(OrdersView{Meta: meta}).Render(context.Background(), &orders); err != nil {
		t.Fatal(err)
	}
	if strings.Count(orders.String(), `name="product_id_`) != 1 || !strings.Contains(orders.String(), "data-add-row") || !strings.Contains(orders.String(), "Agregar producto") {
		t.Fatalf("order repeater missing: %s", orders.String())
	}
	for _, customerControl := range []string{`name="customer_id"`, `name="new_customer_name"`, `data-new-customer-fields`} {
		if !strings.Contains(orders.String(), customerControl) {
			t.Fatalf("order customer control %s missing", customerControl)
		}
	}
	if strings.Contains(orders.String(), `name="customer_name"`) {
		t.Fatal("legacy order customer field is still rendered")
	}
	if strings.Contains(orders.String(), `name="status"`) || strings.Contains(orders.String(), `name="amount_cop"`) {
		t.Fatal("order form still exposes status or payment amounts")
	}
	var detail bytes.Buffer
	if err := OrderDetail(OrderView{Meta: meta, Order: &domain.Order{ID: 12, Status: "in_progress"}}).Render(context.Background(), &detail); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(detail.String(), `/orders/12/complete`) || !strings.Contains(detail.String(), "Completar pedido") {
		t.Fatalf("simple completion action missing: %s", detail.String())
	}
	for _, removed := range []string{`name="amount_cop"`, "Historial de pagos", "/payments/"} {
		if strings.Contains(detail.String(), removed) {
			t.Fatalf("order detail still contains %s", removed)
		}
	}
	var expenses bytes.Buffer
	if err := ExpenseForm(ExpensesView{Meta: meta}).Render(context.Background(), &expenses); err != nil {
		t.Fatal(err)
	}
	for _, removed := range []string{"business_use_percent", "production_resource_id", "order_id"} {
		if strings.Contains(expenses.String(), removed) {
			t.Fatalf("expense form still contains %s", removed)
		}
	}
}

func TestDangerZoneRequiresConfirmationAndCSRF(t *testing.T) {
	meta := Meta{CSRFToken: "delete-token"}
	var output bytes.Buffer
	if err := DangerZone(meta, "/orders/12/delete", "Permanent", "Delete order", "Are you sure?").Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	html := output.String()
	for _, want := range []string{`action="/orders/12/delete"`, `name="csrf_token" value="delete-token"`, `data-confirm="Are you sure?"`, `button--danger`} {
		if !strings.Contains(html, want) {
			t.Fatalf("danger zone missing %s: %s", want, html)
		}
	}
}

func TestProductCostOverrideControlsAndSettingsSimplification(t *testing.T) {
	meta := Meta{Title: "Test", BusinessName: "Dulce", CSRFToken: "token"}
	var recipe bytes.Buffer
	if err := RecipeRow(4, domain.RecipeComponent{}, nil, nil).Render(context.Background(), &recipe); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(recipe.String(), `name="unit_cost_override_4"`) || !strings.Contains(recipe.String(), "Costo unitario opcional") {
		t.Fatalf("ingredient override missing: %s", recipe.String())
	}

	var resources bytes.Buffer
	if err := ResourceUsageRow(7, nil, nil).Render(context.Background(), &resources); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resources.String(), `name="resource_rate_override_7"`) || !strings.Contains(resources.String(), "Tarifa opcional") {
		t.Fatalf("resource override missing: %s", resources.String())
	}

	var settings bytes.Buffer
	if err := SettingsPage(SettingsView{Meta: meta, Settings: &domain.Settings{ID: 1, BusinessName: "Dulce", CurrencyCode: "COP", Timezone: "America/Bogota"}}).Render(context.Background(), &settings); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(settings.String(), "default_hourly_rate_cop") || strings.Contains(settings.String(), "Tarifa por hora predeterminada") {
		t.Fatalf("default hourly rate is still rendered: %s", settings.String())
	}
}

func TestProductFormsOmitYieldAndDirectLaborControls(t *testing.T) {
	meta := Meta{Title: "Test", BusinessName: "Dulce", CSRFToken: "token"}
	removed := []string{
		"sale_units_per_batch",
		"output_quantity_per_batch",
		"output_unit",
		"labor_minutes_per_batch",
		"hourly_rate_cop",
		"yield_is_provisional",
	}

	var create bytes.Buffer
	if err := ProductForm(meta, "").Render(context.Background(), &create); err != nil {
		t.Fatal(err)
	}
	var edit bytes.Buffer
	if err := ProductDetail(ProductView{Meta: meta, Product: &domain.Product{ID: 1, Name: "Torta", ProductType: "sellable", Active: true}}).Render(context.Background(), &edit); err != nil {
		t.Fatal(err)
	}
	for _, field := range removed {
		if strings.Contains(create.String(), field) || strings.Contains(edit.String(), field) {
			t.Fatalf("removed product field %s is still rendered", field)
		}
	}
	for _, required := range []string{`name="name"`, `name="product_type"`, `name="target_markup_percent"`} {
		if !strings.Contains(create.String(), required) || !strings.Contains(edit.String(), required) {
			t.Fatalf("simplified product field %s missing", required)
		}
	}
}
