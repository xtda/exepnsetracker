package web

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/andrew/dulcecontrol/internal/backup"
	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/andrew/dulcecontrol/internal/repository"
	"github.com/andrew/dulcecontrol/internal/web/templates"
	"github.com/shopspring/decimal"
)

func (s *Server) resources(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ProductionResources(r.Context(), true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.Resources(templates.ResourcesView{Meta: s.meta(r.Context(), "Costos de producción", "resources", r.URL.Query().Get("ok")), Resources: items}))
}
func (s *Server) resourceForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, templates.ResourceForm(s.meta(r.Context(), "Nuevo costo", "resources", ""), ""))
}
func (s *Server) createResource(w http.ResponseWriter, r *http.Request) {
	resource := &domain.ProductionResource{Name: strings.TrimSpace(r.FormValue("name")), ConceptCode: r.FormValue("concept_code"), CostType: r.FormValue("cost_type"), AllocationBasis: r.FormValue("allocation_basis"), EquipmentName: strings.TrimSpace(r.FormValue("equipment_name")), Active: true}
	rate, err := resourceRateFromForm(r)
	if resource.Name == "" {
		err = fmt.Errorf("el nombre es obligatorio")
	}
	if err == nil {
		err = s.store.CreateProductionResource(r.Context(), resource, rate)
	}
	if err != nil {
		s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.ResourceForm(s.meta(r.Context(), "Nuevo costo", "resources", ""), validationMessage(err)))
		return
	}
	s.redirect(w, r, fmt.Sprintf("/production-resources/%d?ok=Recurso+creado", resource.ID))
}
func (s *Server) resourceDetail(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	resource, err := s.store.ProductionResource(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	rates, err := s.store.ResourceRates(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.ResourceDetail(templates.ResourceView{Meta: s.meta(r.Context(), resource.Name, "resources", r.URL.Query().Get("ok")), Resource: resource, Rates: rates, Error: r.URL.Query().Get("error")}))
}

func (s *Server) deleteResource(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.store.DeleteProductionResource(r.Context(), id); err != nil {
		s.redirectValidation(w, r, fmt.Sprintf("/production-resources/%d", id), err)
		return
	}
	s.redirect(w, r, "/production-resources?ok=Costo+eliminado")
}
func (s *Server) updateResource(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	resource, err := s.store.ProductionResource(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		http.Error(w, "el nombre es obligatorio", 422)
		return
	}
	resource.Name = name
	resource.EquipmentName = strings.TrimSpace(r.FormValue("equipment_name"))
	resource.Active = r.FormValue("active") == "1"
	if err = s.store.UpdateProductionResource(r.Context(), resource); err != nil {
		s.fail(w, r, err)
		return
	}
	s.redirect(w, r, fmt.Sprintf("/production-resources/%d?ok=Recurso+actualizado", id))
}
func (s *Server) rateForm(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	resource, err := s.store.ProductionResource(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.RateForm(s.meta(r.Context(), "Nueva tarifa", "resources", ""), resource, ""))
}
func (s *Server) addResourceRate(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	resource, err := s.store.ProductionResource(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	rate, err := resourceRateFromForm(r)
	if err == nil {
		rate.ProductionResourceID = id
		err = s.store.AddResourceRate(r.Context(), rate)
	}
	if err != nil {
		s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.RateForm(s.meta(r.Context(), "Nueva tarifa", "resources", ""), resource, validationMessage(err)))
		return
	}
	s.redirect(w, r, fmt.Sprintf("/production-resources/%d?ok=Tarifa+registrada", id))
}

func (s *Server) correctResourceRateForm(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	rate, err := s.store.ResourceRate(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	resource, err := s.store.ProductionResource(r.Context(), rate.ProductionResourceID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.RateCorrectionForm(s.meta(r.Context(), "Corregir tarifa", "resources", ""), resource, rate, ""))
}

func (s *Server) correctResourceRate(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	old, err := s.store.ResourceRate(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	resource, err := s.store.ProductionResource(r.Context(), old.ProductionResourceID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	replacement, err := resourceRateFromForm(r)
	if err == nil {
		err = s.store.CorrectResourceRate(r.Context(), id, replacement, time.Now())
	}
	if err != nil {
		s.render(w, r, templates.RateCorrectionForm(s.meta(r.Context(), "Corregir tarifa", "resources", ""), resource, old, validationMessage(err)))
		return
	}
	s.redirect(w, r, fmt.Sprintf("/production-resources/%d?ok=Tarifa+corregida", resource.ID))
}
func resourceRateFromForm(r *http.Request) (*domain.ProductionResourceRate, error) {
	effective, err := requiredDate(r.FormValue("effective_from"))
	if err != nil {
		return nil, err
	}
	business, err := decimal.NewFromString(defaultValue(r.FormValue("business_use_percent"), "100"))
	if err != nil || business.IsNegative() || business.GreaterThan(decimal.NewFromInt(100)) {
		return nil, fmt.Errorf("porcentaje de uso inválido")
	}
	bps := business.Mul(decimal.NewFromInt(100)).Round(0).IntPart()
	var sourceCost *int64
	if raw := strings.TrimSpace(r.FormValue("source_cost_cop")); raw != "" {
		value, e := requiredInt(raw, "costo fuente")
		if e != nil {
			return nil, e
		}
		sourceCost = &value
	}
	capacity, err := optionalDecimal(r.FormValue("normal_capacity"))
	if err != nil {
		return nil, err
	}
	var rate decimal.Decimal
	if raw := strings.TrimSpace(r.FormValue("rate")); raw != "" {
		rate, err = decimal.NewFromString(raw)
		if err != nil || rate.IsNegative() {
			return nil, fmt.Errorf("tarifa inválida")
		}
	} else if sourceCost != nil && capacity != nil {
		rate = decimal.NewFromInt(*sourceCost).Mul(decimal.NewFromInt(bps)).Div(decimal.NewFromInt(10000)).Div(*capacity)
	} else {
		return nil, fmt.Errorf("ingresa una tarifa o costo y capacidad")
	}
	return &domain.ProductionResourceRate{RateCOPPerBasisUnit: rate, EffectiveFrom: effective, SourceCostCOP: sourceCost, BusinessUseBPS: bps, NormalCapacityQuantity: capacity, Notes: strings.TrimSpace(r.FormValue("notes"))}, nil
}

func (s *Server) orders(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	query := r.URL.Query().Get("q")
	items, err := s.store.Orders(r.Context(), status, query)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	items = filterOrdersByDelivery(items, r.URL.Query().Get("delivery_from"), r.URL.Query().Get("delivery_to"))
	view := templates.OrdersView{Meta: s.meta(r.Context(), "Pedidos", "orders", r.URL.Query().Get("ok")), Orders: items, Status: status, Query: query, DeliveryFrom: r.URL.Query().Get("delivery_from"), DeliveryTo: r.URL.Query().Get("delivery_to")}
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Add("Vary", "HX-Request")
		s.render(w, r, templates.OrdersList(view))
		return
	}
	s.render(w, r, templates.Orders(view))
}
func filterOrdersByDelivery(items []domain.OrderSummary, fromRaw, toRaw string) []domain.OrderSummary {
	var from, to time.Time
	if fromRaw != "" {
		from, _ = time.Parse("2006-01-02", fromRaw)
	}
	if toRaw != "" {
		to, _ = time.Parse("2006-01-02", toRaw)
		to = to.AddDate(0, 0, 1)
	}
	if from.IsZero() && to.IsZero() {
		return items
	}
	filtered := items[:0]
	for _, item := range items {
		if item.DeliveryAt == nil {
			continue
		}
		if !from.IsZero() && item.DeliveryAt.Before(from) {
			continue
		}
		if !to.IsZero() && !item.DeliveryAt.Before(to) {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered
}
func (s *Server) orderForm(w http.ResponseWriter, r *http.Request) {
	view, err := s.orderFormView(r, nil, "")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.OrderForm(view))
}
func (s *Server) createOrder(w http.ResponseWriter, r *http.Request) {
	order, inputs, err := orderFromForm(r, 0)
	if err == nil {
		err = s.store.CreateOrder(r.Context(), order, inputs)
	}
	if err != nil {
		s.renderOrderFormError(w, r, order, err)
		return
	}
	s.redirect(w, r, fmt.Sprintf("/orders/%d?ok=Pedido+creado", order.ID))
}

func orderFromForm(r *http.Request, id int64) (*domain.Order, []repository.OrderItemInput, error) {
	ordered, err := requiredDate(r.FormValue("ordered_on"))
	var delivery *time.Time
	if raw := r.FormValue("delivery_at"); raw != "" {
		parsed, e := time.Parse("2006-01-02T15:04", raw)
		if e != nil {
			err = fmt.Errorf("fecha de entrega inválida")
		} else {
			delivery = &parsed
		}
	}
	fee, e := requiredInt(defaultValue(r.FormValue("delivery_fee_cop"), "0"), "domicilio")
	if e != nil {
		err = e
	}
	order := &domain.Order{ID: id, OrderedOn: ordered, DeliveryAt: delivery, Status: "in_progress", DeliveryFeeCOP: fee, Notes: strings.TrimSpace(r.FormValue("notes"))}
	customerID, customerErr := optionalID(strings.TrimSpace(r.FormValue("customer_id")))
	if customerErr != nil {
		err = fmt.Errorf("cliente inválido")
	} else if customerID != nil {
		order.CustomerID = *customerID
	} else {
		customer := &domain.Customer{Name: strings.TrimSpace(r.FormValue("new_customer_name")), Phone: strings.TrimSpace(r.FormValue("new_customer_phone"))}
		order.Customer = customer
		order.CustomerName = customer.Name
		order.CustomerPhone = customer.Phone
		if customer.Name == "" {
			err = fmt.Errorf("el nombre del cliente es obligatorio")
		}
	}
	var inputs []repository.OrderItemInput
	for _, i := range formIndexes(r, "product_id_") {
		raw := r.FormValue(fmt.Sprintf("product_id_%d", i))
		if raw == "" {
			continue
		}
		productID, parseErr := strconv.ParseInt(raw, 10, 64)
		if parseErr != nil {
			err = fmt.Errorf("producto inválido")
			break
		}
		quantity, parseErr := requiredDecimal(r.FormValue(fmt.Sprintf("quantity_%d", i)), "cantidad")
		if parseErr != nil {
			err = parseErr
			break
		}
		var price *int64
		if priceRaw := r.FormValue(fmt.Sprintf("unit_price_%d", i)); priceRaw != "" {
			value, priceErr := requiredInt(priceRaw, "precio")
			if priceErr != nil {
				err = priceErr
				break
			}
			price = &value
		}
		inputs = append(inputs, repository.OrderItemInput{ProductID: productID, Quantity: quantity, UnitPriceCOP: price})
		order.Items = append(order.Items, domain.OrderItem{ProductID: productID, Quantity: quantity, UnitPriceCOP: intValueOrZero(price)})
	}
	return order, inputs, err
}
func intValueOrZero(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}
func (s *Server) renderOrderFormError(w http.ResponseWriter, r *http.Request, order *domain.Order, err error) {
	view, loadErr := s.orderFormView(r, order, validationMessage(err))
	if loadErr != nil {
		s.fail(w, r, loadErr)
		return
	}
	s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.OrderForm(view))
}

func (s *Server) orderFormView(r *http.Request, order *domain.Order, formError string) (templates.OrdersView, error) {
	products, err := s.store.Products(r.Context(), true)
	if err != nil {
		return templates.OrdersView{}, err
	}
	customers, err := s.store.Customers(r.Context(), true, "")
	if err != nil {
		return templates.OrdersView{}, err
	}
	if order != nil && order.Customer != nil && order.CustomerID > 0 {
		found := false
		for _, customer := range customers {
			if customer.ID == order.CustomerID {
				found = true
				break
			}
		}
		if !found {
			customers = append(customers, *order.Customer)
		}
	}
	return templates.OrdersView{
		Meta:      s.meta(r.Context(), OrderFormMetaTitle(order), "orders", ""),
		Products:  products,
		Customers: customers,
		Order:     order,
		Error:     formError,
	}, nil
}
func OrderFormMetaTitle(order *domain.Order) string {
	if order != nil && order.ID > 0 {
		return "Editar pedido"
	}
	return "Nuevo pedido"
}
func (s *Server) editOrderForm(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	order, err := s.store.Order(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	view, err := s.orderFormView(r, order, "")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.OrderForm(view))
}
func (s *Server) updateOrder(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	order, inputs, err := orderFromForm(r, id)
	if current, loadErr := s.store.Order(r.Context(), id); loadErr != nil {
		err = loadErr
	} else {
		order.Status = current.Status
	}
	if err == nil {
		err = s.store.UpdateOrder(r.Context(), order, inputs)
	}
	if err != nil {
		s.renderOrderFormError(w, r, order, err)
		return
	}
	s.redirect(w, r, fmt.Sprintf("/orders/%d?ok=Pedido+actualizado", id))
}
func (s *Server) orderDetail(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	order, err := s.store.Order(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.OrderDetail(templates.OrderView{Meta: s.meta(r.Context(), "Pedido", "orders", r.URL.Query().Get("ok")), Order: order, Error: r.URL.Query().Get("error")}))
}

func (s *Server) deleteOrder(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.store.DeleteOrder(r.Context(), id); err != nil {
		s.redirectValidation(w, r, fmt.Sprintf("/orders/%d", id), err)
		return
	}
	s.redirect(w, r, "/orders?ok=Pedido+eliminado")
}
func (s *Server) orderItemPreview(w http.ResponseWriter, r *http.Request) {
	productID, err := strconv.ParseInt(r.URL.Query().Get("product_id"), 10, 64)
	if err != nil {
		http.Error(w, "producto inválido", 400)
		return
	}
	quantity, err := requiredDecimal(r.URL.Query().Get("quantity"), "cantidad")
	if err != nil {
		http.Error(w, err.Error(), 422)
		return
	}
	ordered := time.Now()
	if raw := r.URL.Query().Get("ordered_on"); raw != "" {
		ordered, err = requiredDate(raw)
		if err != nil {
			http.Error(w, err.Error(), 422)
			return
		}
	}
	product, err := s.store.Product(r.Context(), productID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	version, err := s.store.ProductVersionAt(r.Context(), productID, ordered)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Add("Vary", "HX-Request")
	s.render(w, r, templates.OrderItemPreview(product, version, quantity))
}
func (s *Server) productionCostsReport(w http.ResponseWriter, r *http.Request) {
	clone := r.Clone(r.Context())
	query := clone.URL.Query()
	if raw := query.Get("from"); len(raw) >= 7 {
		query.Set("month", raw[:7])
	}
	clone.URL.RawQuery = query.Encode()
	s.dashboard(w, clone)
}
func (s *Server) completeOrder(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err = s.store.CompleteOrder(r.Context(), id, time.Now()); err != nil {
		s.redirectValidation(w, r, fmt.Sprintf("/orders/%d", id), err)
		return
	}
	s.redirect(w, r, fmt.Sprintf("/orders/%d?ok=Pedido+completado+y+pagado", id))
}

func (s *Server) expenses(w http.ResponseWriter, r *http.Request) {
	var from, to *time.Time
	if raw := r.URL.Query().Get("from"); raw != "" {
		value, err := requiredDate(raw)
		if err != nil {
			http.Error(w, "fecha inicial inválida", 400)
			return
		}
		from = &value
	}
	if raw := r.URL.Query().Get("to"); raw != "" {
		value, err := requiredDate(raw)
		if err != nil {
			http.Error(w, "fecha final inválida", 400)
			return
		}
		value = value.AddDate(0, 0, 1)
		to = &value
	}
	categoryID, _ := strconv.ParseInt(r.URL.Query().Get("category"), 10, 64)
	items, err := s.store.Expenses(r.Context(), from, to, categoryID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	categories, err := s.store.ExpenseCategories(r.Context(), true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var total int64
	for _, item := range items {
		total += item.TotalCOP * item.BusinessUseBPS / 10000
	}
	s.render(w, r, templates.Expenses(templates.ExpensesView{Meta: s.meta(r.Context(), "Gastos", "expenses", r.URL.Query().Get("ok")), Expenses: items, Categories: categories, From: r.URL.Query().Get("from"), To: r.URL.Query().Get("to"), CategoryID: categoryID, PeriodTotal: total}))
}
func (s *Server) expenseView(r *http.Request, expense *domain.Expense) (templates.ExpensesView, error) {
	categories, err := s.store.ExpenseCategories(r.Context(), true)
	if err != nil {
		return templates.ExpensesView{}, err
	}
	return templates.ExpensesView{Meta: s.meta(r.Context(), "Registrar gasto", "expenses", ""), Categories: categories, Expense: expense}, nil
}
func (s *Server) expenseForm(w http.ResponseWriter, r *http.Request) {
	view, err := s.expenseView(r, nil)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.ExpenseForm(view))
}
func (s *Server) createExpense(w http.ResponseWriter, r *http.Request) {
	view, loadErr := s.expenseView(r, nil)
	if loadErr != nil {
		s.fail(w, r, loadErr)
		return
	}
	expense, err := expenseFromForm(r)
	view.Expense = expense
	if err == nil {
		err = s.store.CreateExpense(r.Context(), expense)
	}
	if err != nil {
		view.Error = validationMessage(err)
		s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.ExpenseForm(view))
		return
	}
	s.redirect(w, r, "/expenses?ok=Gasto+registrado")
}

func expenseFromForm(r *http.Request) (*domain.Expense, error) {
	incurred, err := requiredDate(r.FormValue("incurred_on"))
	var paid *time.Time
	if raw := r.FormValue("paid_on"); raw != "" {
		parsed, e := requiredDate(raw)
		if e != nil {
			err = e
		} else {
			paid = &parsed
		}
	}
	categoryID, e := strconv.ParseInt(r.FormValue("expense_category_id"), 10, 64)
	if e != nil {
		err = fmt.Errorf("categoría inválida")
	}
	subtotal, e := requiredInt(r.FormValue("subtotal_cop"), "subtotal")
	if e != nil {
		err = e
	}
	tax, e := requiredInt(defaultValue(r.FormValue("tax_cop"), "0"), "impuesto")
	if e != nil {
		err = e
	}
	expense := &domain.Expense{IncurredOn: incurred, PaidOn: paid, Supplier: strings.TrimSpace(r.FormValue("supplier")), ExpenseCategoryID: categoryID, Description: strings.TrimSpace(r.FormValue("description")), SubtotalCOP: subtotal, TaxCOP: tax, TotalCOP: subtotal + tax, BusinessUseBPS: 10000}
	if expense.Description == "" {
		err = fmt.Errorf("la descripción es obligatoria")
	}
	return expense, err
}

func (s *Server) editExpenseForm(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	expense, err := s.store.Expense(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	view, err := s.expenseView(r, expense)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.ExpenseForm(view))
}
func (s *Server) updateExpense(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	expense, err := expenseFromForm(r)
	expense.ID = id
	view, loadErr := s.expenseView(r, expense)
	if loadErr != nil {
		s.fail(w, r, loadErr)
		return
	}
	if err == nil {
		err = s.store.UpdateExpense(r.Context(), expense)
	}
	if err != nil {
		view.Error = validationMessage(err)
		s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.ExpenseForm(view))
		return
	}
	s.redirect(w, r, "/expenses?ok=Gasto+actualizado")
}
func (s *Server) voidExpense(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err = s.store.VoidExpense(r.Context(), id, time.Now()); err != nil {
		s.fail(w, r, err)
		return
	}
	s.redirect(w, r, "/expenses?ok=Gasto+anulado")
}
func optionalID(raw string) (*int64, error) {
	if raw == "" {
		return nil, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.Settings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	categories, err := s.store.ExpenseCategories(r.Context(), false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.SettingsPage(templates.SettingsView{Meta: s.meta(r.Context(), "Configuración", "settings", r.URL.Query().Get("ok")), Settings: settings, Categories: categories}))
}
func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.Settings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	settings.BusinessName = strings.TrimSpace(r.FormValue("business_name"))
	settings.CurrencyCode = "COP"
	settings.Timezone = strings.TrimSpace(r.FormValue("timezone"))
	if settings.BusinessName == "" || settings.Timezone == "" {
		err = fmt.Errorf("nombre y zona horaria son obligatorios")
	}
	if err == nil {
		err = s.store.UpdateSettings(r.Context(), settings)
	}
	if err != nil {
		categories, _ := s.store.ExpenseCategories(r.Context(), false)
		s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.SettingsPage(templates.SettingsView{Meta: s.meta(r.Context(), "Configuración", "settings", ""), Settings: settings, Categories: categories, Error: validationMessage(err)}))
		return
	}
	s.redirect(w, r, "/settings?ok=Configuración+guardada")
}
func (s *Server) updateExpenseCategory(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.FormValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "categoría inválida", 400)
		return
	}
	sortOrder, err := strconv.Atoi(r.FormValue("sort_order"))
	if err != nil {
		http.Error(w, "orden inválido", 422)
		return
	}
	if err = s.store.UpdateExpenseCategory(r.Context(), id, r.FormValue("active") == "1", sortOrder); err != nil {
		s.fail(w, r, err)
		return
	}
	s.redirect(w, r, "/settings?ok=Categoría+actualizada")
}
func (s *Server) createBackup(w http.ResponseWriter, r *http.Request) {
	if _, err := backup.Create(r.Context(), s.db.SQL, s.cfg.BackupDir, time.Now()); err != nil {
		s.fail(w, r, err)
		return
	}
	s.redirect(w, r, "/settings?ok=Copia+creada")
}

func (s *Server) exportOrders(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.Orders(r.Context(), r.URL.Query().Get("status"), r.URL.Query().Get("q"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	items = filterOrdersByDelivery(items, r.URL.Query().Get("delivery_from"), r.URL.Query().Get("delivery_to"))
	writer := csvResponse(w, "pedidos.csv")
	_ = writer.Write([]string{"id", "cliente", "fecha_pedido", "entrega", "estado", "estado_pago", "productos", "total_cop", "costo_produccion_cop"})
	for _, item := range items {
		_ = writer.Write([]string{strconv.FormatInt(item.ID, 10), item.CustomerName, item.OrderedOn.Format("2006-01-02"), templates.DateTime(item.DeliveryAt), item.Status, templates.PaymentStatusLabel(item.Status), item.ProductNames, strconv.FormatInt(item.TotalCOP, 10), strconv.FormatInt(item.ProductionCost, 10)})
	}
	writer.Flush()
}
func (s *Server) exportExpenses(w http.ResponseWriter, r *http.Request) {
	var from, to *time.Time
	if raw := r.URL.Query().Get("from"); raw != "" {
		value, parseErr := requiredDate(raw)
		if parseErr != nil {
			http.Error(w, "fecha inválida", 400)
			return
		}
		from = &value
	}
	if raw := r.URL.Query().Get("to"); raw != "" {
		value, parseErr := requiredDate(raw)
		if parseErr != nil {
			http.Error(w, "fecha inválida", 400)
			return
		}
		value = value.AddDate(0, 0, 1)
		to = &value
	}
	categoryID, _ := strconv.ParseInt(r.URL.Query().Get("category"), 10, 64)
	items, err := s.store.Expenses(r.Context(), from, to, categoryID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writer := csvResponse(w, "gastos.csv")
	_ = writer.Write([]string{"id", "fecha_incurrida", "fecha_pagada", "proveedor", "categoría", "descripción", "subtotal_cop", "impuesto_cop", "total_cop", "uso_negocio_bps"})
	for _, item := range items {
		paid := ""
		if item.PaidOn != nil {
			paid = item.PaidOn.Format("2006-01-02")
		}
		category := ""
		if item.Category != nil {
			category = item.Category.Name
		}
		_ = writer.Write([]string{strconv.FormatInt(item.ID, 10), item.IncurredOn.Format("2006-01-02"), paid, item.Supplier, category, item.Description, strconv.FormatInt(item.SubtotalCOP, 10), strconv.FormatInt(item.TaxCOP, 10), strconv.FormatInt(item.TotalCOP, 10), strconv.FormatInt(item.BusinessUseBPS, 10)})
	}
	writer.Flush()
}
func (s *Server) exportIngredientPrices(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.Ingredients(r.Context(), false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writer := csvResponse(w, "historial-precios-ingredientes.csv")
	_ = writer.Write([]string{"ingrediente", "categoría", "unidad_canónica", "vigente_desde", "cantidad_paquete", "unidad_paquete", "costo_paquete_cop", "costo_unitario_normalizado", "cambio_unitario", "proveedor", "reemplazado"})
	for _, item := range items {
		prices, e := s.store.IngredientPrices(r.Context(), item.ID)
		if e != nil {
			s.fail(w, r, e)
			return
		}
		for index, price := range prices {
			superseded := "no"
			if price.SupersededAt != nil {
				superseded = "sí"
			}
			_ = writer.Write([]string{item.Name, item.Category, item.CanonicalUnit, price.EffectiveFrom.Format("2006-01-02"), price.PackageQuantity.String(), price.PackageUnit, strconv.FormatInt(price.PackageCostCOP, 10), price.NormalizedUnitCost.String(), templates.IngredientChange(prices, index), price.Supplier, superseded})
		}
	}
	writer.Flush()
}

func (s *Server) exportOrderItems(w http.ResponseWriter, r *http.Request) {
	orders, err := s.store.Orders(r.Context(), r.URL.Query().Get("status"), r.URL.Query().Get("q"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	orders = filterOrdersByDelivery(orders, r.URL.Query().Get("delivery_from"), r.URL.Query().Get("delivery_to"))
	writer := csvResponse(w, "lineas-pedido.csv")
	_ = writer.Write([]string{"pedido_id", "articulo_id", "producto", "cantidad", "precio_unitario_cop", "costo_unitario_cop", "version_costo_id"})
	for _, summary := range orders {
		order, err := s.store.Order(r.Context(), summary.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for _, item := range order.Items {
			_ = writer.Write([]string{strconv.FormatInt(order.ID, 10), strconv.FormatInt(item.ID, 10), item.ProductNameSnapshot, item.Quantity.String(), strconv.FormatInt(item.UnitPriceCOP, 10), strconv.FormatInt(item.UnitCostSnapshotCOP, 10), strconv.FormatInt(item.ProductCostPriceHistoryID, 10)})
		}
	}
	writer.Flush()
}

func (s *Server) exportProductVersions(w http.ResponseWriter, r *http.Request) {
	products, err := s.store.Products(r.Context(), false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writer := csvResponse(w, "versiones-productos.csv")
	_ = writer.Write([]string{"version_id", "producto_id", "producto", "tipo", "vigente_desde", "costo_lote_cop", "costo_unidad_venta_cop", "precio_venta_cop", "reemplazada", "notas"})
	for _, product := range products {
		versions, err := s.store.ProductVersions(r.Context(), product.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for _, version := range versions {
			unitCost := ""
			if version.CostPerSaleUnitCOP != nil {
				unitCost = strconv.FormatInt(*version.CostPerSaleUnitCOP, 10)
			}
			sale := ""
			if version.SalePricePerUnitCOP != nil {
				sale = strconv.FormatInt(*version.SalePricePerUnitCOP, 10)
			}
			superseded := "no"
			if version.SupersededAt != nil {
				superseded = "sí"
			}
			_ = writer.Write([]string{strconv.FormatInt(version.ID, 10), strconv.FormatInt(product.ID, 10), product.Name, product.ProductType, version.EffectiveFrom.Format("2006-01-02"), strconv.FormatInt(version.BatchCostCOP, 10), unitCost, sale, superseded, version.Notes})
		}
	}
	writer.Flush()
}

func (s *Server) exportProductCostComponents(w http.ResponseWriter, r *http.Request) {
	products, err := s.store.Products(r.Context(), false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writer := csvResponse(w, "componentes-costos.csv")
	_ = writer.Write([]string{"version_id", "producto_id", "producto", "tipo_componente", "componente", "monto_lote_cop", "precio_ingrediente_id", "tarifa_recurso_id"})
	for _, product := range products {
		versions, err := s.store.ProductVersions(r.Context(), product.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for _, version := range versions {
			components, err := s.store.ProductVersionComponents(r.Context(), version.ID)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			for _, component := range components {
				ingredientID := ""
				if component.SourceIngredientPriceID != nil {
					ingredientID = strconv.FormatInt(*component.SourceIngredientPriceID, 10)
				}
				resourceID := ""
				if component.SourceResourceRateID != nil {
					resourceID = strconv.FormatInt(*component.SourceResourceRateID, 10)
				}
				_ = writer.Write([]string{strconv.FormatInt(version.ID, 10), strconv.FormatInt(product.ID, 10), product.Name, component.ComponentType, component.ComponentNameSnapshot, strconv.FormatInt(component.BatchAmountCOP, 10), ingredientID, resourceID})
			}
		}
	}
	writer.Flush()
}

func (s *Server) exportResourceRates(w http.ResponseWriter, r *http.Request) {
	resources, err := s.store.ProductionResources(r.Context(), false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writer := csvResponse(w, "tarifas-produccion.csv")
	_ = writer.Write([]string{"tarifa_id", "recurso_id", "recurso", "concepto", "base_asignación", "vigente_desde", "tarifa_cop", "uso_negocio_bps", "costo_fuente_cop", "capacidad_normal", "reemplazada"})
	for _, resource := range resources {
		rates, err := s.store.ResourceRates(r.Context(), resource.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for _, rate := range rates {
			source := ""
			if rate.SourceCostCOP != nil {
				source = strconv.FormatInt(*rate.SourceCostCOP, 10)
			}
			capacity := ""
			if rate.NormalCapacityQuantity != nil {
				capacity = rate.NormalCapacityQuantity.String()
			}
			superseded := "no"
			if rate.SupersededAt != nil {
				superseded = "sí"
			}
			_ = writer.Write([]string{strconv.FormatInt(rate.ID, 10), strconv.FormatInt(resource.ID, 10), resource.Name, resource.ConceptCode, resource.AllocationBasis, rate.EffectiveFrom.Format("2006-01-02"), rate.RateCOPPerBasisUnit.String(), strconv.FormatInt(rate.BusinessUseBPS, 10), source, capacity, superseded})
		}
	}
	writer.Flush()
}

func (s *Server) exportPreparationDependencies(w http.ResponseWriter, r *http.Request) {
	products, err := s.store.Products(r.Context(), false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	names := make(map[int64]string, len(products))
	for _, product := range products {
		names[product.ID] = product.Name
	}
	writer := csvResponse(w, "dependencias-preparaciones.csv")
	_ = writer.Write([]string{"producto_id", "producto", "preparación_id", "preparación", "cantidad_por_lote", "unidad"})
	for _, product := range products {
		components, err := s.store.RecipeComponents(r.Context(), product.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for _, component := range components {
			if component.PreparationProductID != nil {
				_ = writer.Write([]string{strconv.FormatInt(product.ID, 10), product.Name, strconv.FormatInt(*component.PreparationProductID, 10), names[*component.PreparationProductID], component.QuantityPerBatch.String(), component.Unit})
			}
		}
	}
	writer.Flush()
}
func csvResponse(w http.ResponseWriter, filename string) *csv.Writer {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	_, _ = w.Write([]byte("\xEF\xBB\xBF"))
	return csv.NewWriter(w)
}
