package web

import (
	"fmt"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/andrew/dulcecontrol/internal/web/templates"
	"github.com/go-chi/chi/v5"
	"github.com/shopspring/decimal"
)

func (s *Server) setupForm(w http.ResponseWriter, r *http.Request) {
	needs, err := s.auth.NeedsSetup(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !needs {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	s.render(w, r, templates.AuthPage("Configura tu negocio", "Crea la cuenta propietaria para comenzar. Los datos se guardan únicamente en tu SQLite.", "/setup", "Crear cuenta", true, ""))
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	result, err := s.auth.Setup(r.Context(), r.FormValue("name"), r.FormValue("email"), r.FormValue("password"))
	if err != nil {
		s.render(w, r, templates.AuthPage("Configura tu negocio", "Crea la cuenta propietaria para comenzar.", "/setup", "Crear cuenta", true, validationMessage(err)))
		return
	}
	s.setSession(w, result)
	http.Redirect(w, r, "/dashboard?ok=Cuenta+creada", http.StatusSeeOther)
}

func (s *Server) loginForm(w http.ResponseWriter, r *http.Request) {
	needs, err := s.auth.NeedsSetup(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if needs {
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return
	}
	s.render(w, r, templates.AuthPage("Bienvenida de nuevo", "Ingresa para ver pedidos, costos y gastos.", "/login", "Ingresar", false, ""))
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	host, _, splitErr := net.SplitHostPort(r.RemoteAddr)
	if splitErr != nil {
		host = r.RemoteAddr
	}
	key := host + "|" + strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	if !s.limiter.allow(key, time.Now()) {
		w.WriteHeader(http.StatusTooManyRequests)
		s.render(w, r, templates.AuthPage("Bienvenida de nuevo", "Espera unos minutos antes de volver a intentar.", "/login", "Ingresar", false, "Demasiados intentos de ingreso"))
		return
	}
	result, err := s.auth.Login(r.Context(), r.FormValue("email"), r.FormValue("password"))
	if err != nil {
		s.limiter.fail(key, time.Now())
		s.render(w, r, templates.AuthPage("Bienvenida de nuevo", "Ingresa para ver pedidos, costos y gastos.", "/login", "Ingresar", false, "Correo o contraseña incorrectos"))
		return
	}
	s.limiter.clear(key)
	s.setSession(w, result)
	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie("dulce_session"); err == nil {
		_ = s.auth.Logout(r.Context(), cookie.Value)
	}
	s.clearSession(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	month := time.Now()
	if value := r.URL.Query().Get("month"); value != "" {
		parsed, err := time.Parse("2006-01", value)
		if err != nil {
			http.Error(w, "mes inválido", http.StatusBadRequest)
			return
		}
		month = parsed
	}
	metrics, points, categories, err := s.store.Dashboard(r.Context(), month)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	recent, err := s.store.Orders(r.Context(), "", "")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if len(recent) > 6 {
		recent = recent[:6]
	}
	view := templates.DashboardView{Meta: s.meta(r.Context(), "Resumen", "dashboard", r.URL.Query().Get("ok")), Metrics: metrics, Points: points, Categories: categories, Recent: recent, Month: month.Format("2006-01")}
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Add("Vary", "HX-Request")
		s.render(w, r, templates.DashboardContent(view))
		return
	}
	s.render(w, r, templates.Dashboard(view))
}

func (s *Server) ingredients(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.Ingredients(r.Context(), true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.Ingredients(templates.IngredientsView{Meta: s.meta(r.Context(), "Ingredientes", "ingredients", r.URL.Query().Get("ok")), Ingredients: items}))
}

func (s *Server) priceChanges(w http.ResponseWriter, r *http.Request) {
	from := time.Now().AddDate(0, -3, 0)
	to := time.Now().AddDate(0, 0, 1)
	var err error
	if raw := r.URL.Query().Get("from"); raw != "" {
		from, err = requiredDate(raw)
	}
	if err == nil {
		if raw := r.URL.Query().Get("to"); raw != "" {
			to, err = requiredDate(raw)
			to = to.AddDate(0, 0, 1)
		}
	}
	if err != nil {
		http.Error(w, "periodo inválido", 400)
		return
	}
	changes, err := s.store.IngredientPriceChanges(r.Context(), from, to)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.PriceChanges(templates.PriceChangesView{Meta: s.meta(r.Context(), "Cambios de precios", "ingredients", ""), Changes: changes, From: from.Format("2006-01-02"), To: to.AddDate(0, 0, -1).Format("2006-01-02")}))
}

func (s *Server) ingredientForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, templates.IngredientForm(s.meta(r.Context(), "Nuevo ingrediente", "ingredients", ""), nil, ""))
}

func (s *Server) createIngredient(w http.ResponseWriter, r *http.Request) {
	price, err := ingredientPriceFromForm(r)
	if err != nil {
		s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.IngredientForm(s.meta(r.Context(), "Nuevo ingrediente", "ingredients", ""), nil, err.Error()))
		return
	}
	ingredient := &domain.Ingredient{Name: strings.TrimSpace(r.FormValue("name")), Category: strings.TrimSpace(r.FormValue("category")), CanonicalUnit: r.FormValue("canonical_unit"), Active: true}
	if err := s.catalog.CreateIngredient(r.Context(), ingredient, price); err != nil {
		s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.IngredientForm(s.meta(r.Context(), "Nuevo ingrediente", "ingredients", ""), nil, validationMessage(err)))
		return
	}
	s.redirect(w, r, fmt.Sprintf("/ingredients/%d?ok=Ingrediente+creado", ingredient.ID))
}

func (s *Server) ingredientDetail(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ingredient, err := s.store.Ingredient(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	prices, err := s.store.IngredientPrices(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var active []domain.IngredientPrice
	for _, price := range prices {
		if price.SupersededAt == nil {
			active = append(active, price)
		}
	}
	var impacts []domain.ProductCostImpact
	if len(active) >= 2 {
		impacts, _ = s.catalog.IngredientImpacts(r.Context(), id, active[1].EffectiveFrom, active[0].EffectiveFrom)
	}
	s.render(w, r, templates.IngredientDetail(templates.IngredientView{Meta: s.meta(r.Context(), ingredient.Name, "ingredients", r.URL.Query().Get("ok")), Ingredient: ingredient, Prices: prices, Impacts: impacts, Error: r.URL.Query().Get("error")}))
}

func (s *Server) deleteIngredient(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.store.DeleteIngredient(r.Context(), id); err != nil {
		s.redirectValidation(w, r, fmt.Sprintf("/ingredients/%d", id), err)
		return
	}
	s.redirect(w, r, "/ingredients?ok=Ingrediente+eliminado")
}
func (s *Server) updateIngredient(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ingredient, err := s.store.Ingredient(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	category := strings.TrimSpace(r.FormValue("category"))
	if name == "" || category == "" {
		http.Error(w, "nombre y categoría son obligatorios", 422)
		return
	}
	ingredient.Name = name
	ingredient.Category = category
	ingredient.Active = r.FormValue("active") == "1"
	if err = s.store.UpdateIngredient(r.Context(), ingredient); err != nil {
		s.fail(w, r, err)
		return
	}
	s.redirect(w, r, fmt.Sprintf("/ingredients/%d?ok=Ingrediente+actualizado", id))
}

func (s *Server) priceForm(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ingredient, err := s.store.Ingredient(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.PriceForm(s.meta(r.Context(), "Nuevo precio", "ingredients", ""), ingredient, ""))
}

func (s *Server) addIngredientPrice(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ingredient, err := s.store.Ingredient(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	price, err := ingredientPriceFromForm(r)
	if err == nil {
		err = s.catalog.AddIngredientPrice(r.Context(), id, price)
	}
	if err != nil {
		s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.PriceForm(s.meta(r.Context(), "Nuevo precio", "ingredients", ""), ingredient, validationMessage(err)))
		return
	}
	s.redirect(w, r, fmt.Sprintf("/ingredients/%d?ok=Precio+registrado", id))
}

func (s *Server) correctIngredientPriceForm(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	price, err := s.store.IngredientPrice(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ingredient, err := s.store.Ingredient(r.Context(), price.IngredientID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.PriceCorrectionForm(s.meta(r.Context(), "Corregir precio", "ingredients", ""), ingredient, price, ""))
}

func (s *Server) correctIngredientPrice(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	old, err := s.store.IngredientPrice(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ingredient, err := s.store.Ingredient(r.Context(), old.IngredientID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	replacement, err := ingredientPriceFromForm(r)
	if err == nil {
		err = s.catalog.CorrectIngredientPrice(r.Context(), id, replacement)
	}
	if err != nil {
		s.render(w, r, templates.PriceCorrectionForm(s.meta(r.Context(), "Corregir precio", "ingredients", ""), ingredient, old, validationMessage(err)))
		return
	}
	s.redirect(w, r, fmt.Sprintf("/ingredients/%d?ok=Precio+corregido", ingredient.ID))
}

func ingredientPriceFromForm(r *http.Request) (*domain.IngredientPrice, error) {
	quantity, err := requiredDecimal(r.FormValue("package_quantity"), "cantidad del paquete")
	if err != nil {
		return nil, err
	}
	cost, err := requiredInt(r.FormValue("package_cost_cop"), "costo del paquete")
	if err != nil {
		return nil, err
	}
	effective, err := requiredDate(r.FormValue("effective_from"))
	if err != nil {
		return nil, err
	}
	return &domain.IngredientPrice{PackageQuantity: quantity, PackageUnit: r.FormValue("package_unit"), PackageCostCOP: cost, Supplier: strings.TrimSpace(r.FormValue("supplier")), EffectiveFrom: effective, Notes: strings.TrimSpace(r.FormValue("notes"))}, nil
}

func (s *Server) products(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.Products(r.Context(), true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.Products(templates.ProductsView{Meta: s.meta(r.Context(), "Productos", "products", r.URL.Query().Get("ok")), Products: items}))
}

func (s *Server) productForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, templates.ProductForm(s.meta(r.Context(), "Nuevo producto", "products", ""), ""))
}

func (s *Server) createProduct(w http.ResponseWriter, r *http.Request) {
	product, err := productFromForm(r)
	if err == nil {
		err = s.store.CreateProduct(r.Context(), product)
	}
	if err != nil {
		s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.ProductForm(s.meta(r.Context(), "Nuevo producto", "products", ""), validationMessage(err)))
		return
	}
	s.redirect(w, r, fmt.Sprintf("/products/%d?ok=Producto+creado", product.ID))
}

func productFromForm(r *http.Request) (*domain.Product, error) {
	name := strings.TrimSpace(r.FormValue("name"))
	kind := r.FormValue("product_type")
	if name == "" || (kind != "sellable" && kind != "preparation") {
		return nil, fmt.Errorf("nombre y tipo válidos son obligatorios")
	}
	markup, err := decimal.NewFromString(defaultValue(r.FormValue("target_markup_percent"), "0"))
	if err != nil {
		return nil, fmt.Errorf("recargo inválido")
	}
	bps := markup.Mul(decimal.NewFromInt(100)).Round(0).IntPart()
	one := decimal.NewFromInt(1)
	product := &domain.Product{Name: name, ProductType: kind, TargetMarkupBPS: &bps, Active: true}
	if kind == "sellable" {
		product.SaleUnitsPerBatch = &one
	} else {
		product.OutputQuantityPerBatch = &one
		product.OutputUnit = "unit"
	}
	return product, nil
}

func (s *Server) productView(r *http.Request, id int64) (templates.ProductView, error) {
	product, err := s.store.Product(r.Context(), id)
	if err != nil {
		return templates.ProductView{}, err
	}
	recipe, err := s.store.RecipeComponents(r.Context(), id)
	if err != nil {
		return templates.ProductView{}, err
	}
	usages, err := s.store.ProductResourceUsages(r.Context(), id)
	if err != nil {
		return templates.ProductView{}, err
	}
	versions, err := s.store.ProductVersions(r.Context(), id)
	if err != nil {
		return templates.ProductView{}, err
	}
	ingredients, err := s.store.Ingredients(r.Context(), true)
	if err != nil {
		return templates.ProductView{}, err
	}
	products, err := s.store.Products(r.Context(), true)
	if err != nil {
		return templates.ProductView{}, err
	}
	resources, err := s.store.ProductionResources(r.Context(), true)
	if err != nil {
		return templates.ProductView{}, err
	}
	var downstream []domain.Product
	if product.ProductType == "preparation" {
		downstream, _ = s.store.ProductsAffectedByPreparation(r.Context(), product.ID)
	}
	view := templates.ProductView{Meta: s.meta(r.Context(), product.Name, "products", r.URL.Query().Get("ok")), Product: product, Recipe: recipe, Usages: usages, Versions: versions, Ingredients: ingredients, Products: products, Resources: resources, Downstream: downstream}
	view.Preview, err = s.catalog.Preview(r.Context(), id, time.Now())
	if err != nil {
		view.PreviewErr = validationMessage(err)
	}
	return view, nil
}

func (s *Server) productDetail(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	view, err := s.productView(r, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.ProductDetail(view))
}
func (s *Server) updateProduct(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	changes, err := productFromForm(r)
	if err != nil {
		http.Error(w, validationMessage(err), 422)
		return
	}
	product, err := s.store.Product(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	previousType := product.ProductType
	product.Name = changes.Name
	product.ProductType = changes.ProductType
	product.TargetMarkupBPS = changes.TargetMarkupBPS
	product.Active = r.FormValue("active") == "1"
	product.LaborMinutesPerBatch = 0
	product.HourlyRateCOP = 0
	product.YieldIsProvisional = false
	if previousType != changes.ProductType {
		product.SaleUnitsPerBatch = changes.SaleUnitsPerBatch
		product.OutputQuantityPerBatch = changes.OutputQuantityPerBatch
		product.OutputUnit = changes.OutputUnit
	}
	if err = s.store.UpdateProduct(r.Context(), product); err != nil {
		s.fail(w, r, err)
		return
	}
	s.redirect(w, r, fmt.Sprintf("/products/%d?ok=Producto+actualizado", id))
}
func (s *Server) productCostPreview(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	view, err := s.productView(r, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Add("Vary", "HX-Request")
	s.render(w, r, templates.ProductCostPreview(view))
}
func (s *Server) recipeForm(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	view, err := s.productView(r, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.RecipeForm(view))
}

func (s *Server) replaceRecipe(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var components []domain.RecipeComponent
	for _, i := range formIndexes(r, "component_id_") {
		value := r.FormValue(fmt.Sprintf("component_id_%d", i))
		if value == "" {
			continue
		}
		componentID, parseErr := strconv.ParseInt(value, 10, 64)
		if parseErr != nil {
			err = fmt.Errorf("componente inválido")
			break
		}
		quantity, parseErr := requiredDecimal(r.FormValue(fmt.Sprintf("quantity_%d", i)), "cantidad")
		if parseErr != nil {
			err = parseErr
			break
		}
		override, parseErr := optionalNonNegativeDecimal(r.FormValue(fmt.Sprintf("unit_cost_override_%d", i)), "costo unitario ajustado")
		if parseErr != nil {
			err = parseErr
			break
		}
		component := domain.RecipeComponent{QuantityPerBatch: quantity, Unit: r.FormValue(fmt.Sprintf("unit_%d", i))}
		if r.FormValue(fmt.Sprintf("component_type_%d", i)) == "preparation" {
			if override != nil {
				err = fmt.Errorf("el costo unitario ajustado solo aplica a ingredientes")
				break
			}
			component.PreparationProductID = &componentID
		} else {
			component.IngredientID = &componentID
			component.UnitCostOverrideCOP = override
		}
		components = append(components, component)
	}
	if err == nil {
		err = s.catalog.ReplaceRecipe(r.Context(), id, components)
	}
	if err != nil {
		view, loadErr := s.productView(r, id)
		if loadErr != nil {
			s.fail(w, r, loadErr)
			return
		}
		view.Error = validationMessage(err)
		s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.RecipeForm(view))
		return
	}
	s.redirect(w, r, fmt.Sprintf("/products/%d?ok=Receta+guardada", id))
}

func (s *Server) resourceUsageForm(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	view, err := s.productView(r, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.ResourceUsageForm(view))
}
func (s *Server) replaceResourceUsage(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var usages []domain.ProductResourceUsage
	usages, err = resourceUsagesFromForm(r)
	if err == nil {
		err = s.store.ReplaceProductResourceUsages(r.Context(), id, usages)
	}
	if err != nil {
		view, loadErr := s.productView(r, id)
		if loadErr != nil {
			s.fail(w, r, loadErr)
			return
		}
		view.Error = validationMessage(err)
		view.Usages = usages
		s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.ResourceUsageForm(view))
		return
	}
	s.redirect(w, r, fmt.Sprintf("/products/%d?ok=Costos+guardados", id))
}

func resourceUsagesFromForm(r *http.Request) ([]domain.ProductResourceUsage, error) {
	var usages []domain.ProductResourceUsage
	seen := map[int64]bool{}
	for _, i := range formIndexes(r, "resource_id_") {
		raw := r.FormValue(fmt.Sprintf("resource_id_%d", i))
		if raw == "" {
			continue
		}
		resourceID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return usages, fmt.Errorf("recurso inválido")
		}
		if seen[resourceID] {
			return usages, fmt.Errorf("no repitas el mismo costo adicional")
		}
		quantity, err := requiredDecimal(r.FormValue(fmt.Sprintf("resource_quantity_%d", i)), "cantidad del recurso")
		if err != nil {
			return usages, err
		}
		override, err := optionalNonNegativeDecimal(r.FormValue(fmt.Sprintf("resource_rate_override_%d", i)), "tarifa ajustada")
		if err != nil {
			return usages, err
		}
		seen[resourceID] = true
		usages = append(usages, domain.ProductResourceUsage{ProductionResourceID: resourceID, QuantityPerBatch: quantity, RateOverrideCOPPerBasisUnit: override})
	}
	return usages, nil
}

func formIndexes(r *http.Request, prefix string) []int {
	_ = r.ParseForm()
	indexes := make([]int, 0)
	for key := range r.PostForm {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		index, err := strconv.Atoi(strings.TrimPrefix(key, prefix))
		if err == nil && index >= 0 {
			indexes = append(indexes, index)
		}
	}
	sort.Ints(indexes)
	return indexes
}

func (s *Server) publishVersionForm(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	view, err := s.productView(r, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.PublishVersionForm(view))
}
func (s *Server) publishVersion(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	effective, e := requiredDate(r.FormValue("effective_from"))
	if e != nil {
		err = e
	}
	var price *int64
	if raw := r.FormValue("sale_price_cop"); raw != "" {
		value, e := requiredInt(raw, "precio")
		if e != nil {
			err = e
		} else {
			price = &value
		}
	}
	if err == nil {
		_, err = s.catalog.PublishVersion(r.Context(), id, effective, price, strings.TrimSpace(r.FormValue("notes")))
	}
	if err != nil {
		view, loadErr := s.productView(r, id)
		if loadErr != nil {
			s.fail(w, r, loadErr)
			return
		}
		view.Error = validationMessage(err)
		s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.PublishVersionForm(view))
		return
	}
	s.redirect(w, r, fmt.Sprintf("/products/%d?ok=Versión+publicada", id))
}

func (s *Server) correctProductVersionForm(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	version, err := s.store.ProductVersion(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	product, err := s.store.Product(r.Context(), version.ProductID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.ProductVersionCorrectionForm(s.meta(r.Context(), "Corregir versión", "products", ""), product, version, ""))
}

func (s *Server) correctProductVersion(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	version, err := s.store.ProductVersion(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	product, err := s.store.Product(r.Context(), version.ProductID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	effective, parseErr := requiredDate(r.FormValue("effective_from"))
	if parseErr != nil {
		err = parseErr
	}
	var price *int64
	if raw := r.FormValue("sale_price_cop"); raw != "" {
		value, priceErr := requiredInt(raw, "precio")
		if priceErr != nil {
			err = priceErr
		} else {
			price = &value
		}
	}
	if err == nil {
		_, err = s.catalog.CorrectProductVersion(r.Context(), id, effective, price, strings.TrimSpace(r.FormValue("notes")))
	}
	if err != nil {
		s.render(w, r, templates.ProductVersionCorrectionForm(s.meta(r.Context(), "Corregir versión", "products", ""), product, version, validationMessage(err)))
		return
	}
	s.redirect(w, r, fmt.Sprintf("/products/%d?ok=Versión+corregida", product.ID))
}

func routeID(r *http.Request) (int64, error) { return strconv.ParseInt(chi.URLParam(r, "id"), 10, 64) }
func requiredDate(value string) (time.Time, error) {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, fmt.Errorf("fecha inválida")
	}
	return parsed, nil
}
func requiredDecimal(value, label string) (decimal.Decimal, error) {
	parsed, err := decimal.NewFromString(strings.TrimSpace(value))
	if err != nil || !parsed.IsPositive() {
		return decimal.Zero, fmt.Errorf("%s debe ser mayor que cero", label)
	}
	return parsed, nil
}
func optionalDecimal(value string) (*decimal.Decimal, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	parsed, err := requiredDecimal(value, "cantidad")
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}
func optionalNonNegativeDecimal(value, label string) (*decimal.Decimal, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	parsed, err := decimal.NewFromString(strings.TrimSpace(value))
	if err != nil || parsed.IsNegative() {
		return nil, fmt.Errorf("%s inválido", label)
	}
	return &parsed, nil
}
func requiredInt(value, label string) (int64, error) {
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || parsed < 0 {
		return 0, fmt.Errorf("%s inválido", label)
	}
	return parsed, nil
}
func signedInt(value, label string) (int64, error) {
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s inválido", label)
	}
	return parsed, nil
}
func defaultValue(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
