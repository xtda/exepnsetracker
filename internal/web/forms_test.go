package web

import (
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestResourceRateDerivationUsesBusinessShareAndCapacity(t *testing.T) {
	values := url.Values{"effective_from": {"2026-01-01"}, "source_cost_cop": {"10000"}, "normal_capacity": {"100"}, "business_use_percent": {"50"}}
	req := httptest.NewRequest("POST", "/", strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rate, err := resourceRateFromForm(req)
	if err != nil {
		t.Fatal(err)
	}
	if got := rate.RateCOPPerBasisUnit.String(); got != "50" {
		t.Fatalf("derived rate = %s, want 50", got)
	}
	if rate.BusinessUseBPS != 5000 {
		t.Fatalf("business use = %d", rate.BusinessUseBPS)
	}
}

func TestExpenseFormUsesFullBusinessAmountAndNoLinks(t *testing.T) {
	values := url.Values{"incurred_on": {"2026-07-11"}, "expense_category_id": {"3"}, "description": {"Electricity"}, "subtotal_cop": {"10000"}, "tax_cop": {"1900"}, "business_use_percent": {"25"}, "production_resource_id": {"8"}, "order_id": {"9"}}
	req := httptest.NewRequest("POST", "/expenses", strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	expense, err := expenseFromForm(req)
	if err != nil {
		t.Fatal(err)
	}
	if expense.BusinessUseBPS != 10000 {
		t.Fatalf("business use = %d", expense.BusinessUseBPS)
	}
	if expense.ProductionResourceID != nil || expense.OrderID != nil {
		t.Fatalf("removed links were accepted: %+v", expense)
	}
}

func TestOrderFormAcceptsMoreThanFiveItems(t *testing.T) {
	values := url.Values{"ordered_on": {"2026-07-11"}, "new_customer_name": {"Customer"}, "delivery_fee_cop": {"0"}}
	for i := 0; i < 7; i++ {
		values.Set("product_id_"+strconv.Itoa(i), strconv.Itoa(i+1))
		values.Set("quantity_"+strconv.Itoa(i), "1")
	}
	req := httptest.NewRequest("POST", "/orders", strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_, items, err := orderFromForm(req, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 7 {
		t.Fatalf("items = %d", len(items))
	}
}

func TestOrderFormAcceptsExistingOrNewCustomer(t *testing.T) {
	tests := []struct {
		name       string
		values     url.Values
		customerID int64
		newName    string
	}{
		{"existing", url.Values{"ordered_on": {"2026-07-11"}, "customer_id": {"42"}, "delivery_fee_cop": {"0"}}, 42, ""},
		{"new", url.Values{"ordered_on": {"2026-07-11"}, "new_customer_name": {"Lucia"}, "new_customer_phone": {"3001234567"}, "delivery_fee_cop": {"0"}}, 0, "Lucia"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/orders", strings.NewReader(test.values.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			order, _, err := orderFromForm(req, 0)
			if err != nil {
				t.Fatal(err)
			}
			if order.CustomerID != test.customerID {
				t.Fatalf("customer ID = %d, want %d", order.CustomerID, test.customerID)
			}
			if order.Status != "in_progress" {
				t.Fatalf("status = %q", order.Status)
			}
			if test.newName != "" && (order.Customer == nil || order.Customer.Name != test.newName) {
				t.Fatalf("new customer = %+v", order.Customer)
			}
		})
	}
}

func TestAdditionalCostRowsUseStableIndexes(t *testing.T) {
	values := url.Values{"resource_id_0": {"2"}, "resource_quantity_0": {"1.5"}, "resource_id_12": {"7"}, "resource_quantity_12": {"3"}, "resource_rate_override_12": {"42.5"}}
	req := httptest.NewRequest("POST", "/products/1/resources", strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	usages, err := resourceUsagesFromForm(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(usages) != 2 || usages[1].ProductionResourceID != 7 {
		t.Fatalf("usages = %+v", usages)
	}
	if usages[0].RateOverrideCOPPerBasisUnit != nil || usages[1].RateOverrideCOPPerBasisUnit == nil || usages[1].RateOverrideCOPPerBasisUnit.String() != "42.5" {
		t.Fatalf("overrides = %+v", usages)
	}
	values.Set("resource_id_12", "2")
	duplicate := httptest.NewRequest("POST", "/products/1/resources", strings.NewReader(values.Encode()))
	duplicate.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := resourceUsagesFromForm(duplicate); err == nil {
		t.Fatal("expected duplicate resource error")
	}
}

func TestProductFormUsesImplicitSingleUnitAndIgnoresRemovedFields(t *testing.T) {
	tests := []struct {
		kind string
		want string
	}{
		{kind: "sellable", want: "sale"},
		{kind: "preparation", want: "output"},
	}
	for _, test := range tests {
		t.Run(test.kind, func(t *testing.T) {
			values := url.Values{
				"name":                      {"Torta"},
				"product_type":              {test.kind},
				"target_markup_percent":     {"30"},
				"sale_units_per_batch":      {"99"},
				"output_quantity_per_batch": {"88"},
				"output_unit":               {"g"},
				"labor_minutes_per_batch":   {"120"},
				"hourly_rate_cop":           {"50000"},
				"yield_is_provisional":      {"1"},
			}
			req := httptest.NewRequest("POST", "/products", strings.NewReader(values.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			product, err := productFromForm(req)
			if err != nil {
				t.Fatal(err)
			}
			if product.LaborMinutesPerBatch != 0 || product.HourlyRateCOP != 0 || product.YieldIsProvisional {
				t.Fatalf("removed fields were accepted: %+v", product)
			}
			if test.want == "sale" {
				if product.SaleUnitsPerBatch == nil || product.SaleUnitsPerBatch.String() != "1" || product.OutputQuantityPerBatch != nil {
					t.Fatalf("sellable defaults = %+v", product)
				}
			} else if product.OutputQuantityPerBatch == nil || product.OutputQuantityPerBatch.String() != "1" || product.OutputUnit != "unit" || product.SaleUnitsPerBatch != nil {
				t.Fatalf("preparation defaults = %+v", product)
			}
		})
	}
}
