package importer

import (
	"archive/zip"
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

type sheetRow struct {
	Cells map[string]string
	Row   int
}

func ParseXLSX(data []byte) (*Dataset, error) {
	if err := validateArchive(data); err != nil {
		return nil, err
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("el archivo no es un .xlsx válido: %w", err)
	}
	defer f.Close()
	sheets := map[string]bool{}
	for _, name := range f.GetSheetList() {
		sheets[name] = true
	}
	for _, required := range []string{"Pedidos", "Gastos", "Productos", "Costeo de Recetas", "Ingredientes"} {
		if !sheets[required] {
			return nil, fmt.Errorf("falta la hoja obligatoria %q", required)
		}
	}
	d := &Dataset{SourceKind: "control_negocio_reposteria_simplificado_es"}
	if sheets["Historial de Precios"] || sheets["Historial de Productos"] || sheets["Costos Adicionales"] {
		d.SourceKind = "control_negocio_reposteria_con_historial"
	}
	parseIngredients(f, d, sheets["Historial de Precios"])
	parseProducts(f, d)
	parseRecipes(f, d)
	if sheets["Costos Adicionales"] {
		parseAdditionalCosts(f, d)
	} else {
		parseLegacyProductCosts(f, d)
	}
	parseVersions(f, d, sheets["Historial de Productos"])
	parseOrders(f, d)
	parseExpenses(f, d)
	validateDataset(d)
	return d, nil
}

func validateArchive(data []byte) error {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("el archivo no es un .xlsx válido: %w", err)
	}
	if len(archive.File) > 5000 {
		return fmt.Errorf("el archivo contiene demasiados elementos")
	}
	var expanded uint64
	hasContentTypes := false
	for _, file := range archive.File {
		expanded += file.UncompressedSize64
		if expanded > 100<<20 {
			return fmt.Errorf("el contenido expandido del archivo supera 100 MB")
		}
		name := strings.ReplaceAll(file.Name, "\\", "/")
		if strings.HasPrefix(name, "/") || strings.Contains(name, "../") {
			return fmt.Errorf("el archivo contiene una ruta no válida")
		}
		if name == "[Content_Types].xml" {
			hasContentTypes = true
		}
	}
	if !hasContentTypes {
		return fmt.Errorf("el archivo no tiene la estructura de un libro .xlsx")
	}
	return nil
}

func rows(f *excelize.File, sheet string, headerRow int) ([]sheetRow, error) {
	values, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, err
	}
	if len(values) < headerRow {
		return nil, nil
	}
	head := values[headerRow-1]
	result := make([]sheetRow, 0, len(values)-headerRow)
	for index := headerRow; index < len(values); index++ {
		mapped := map[string]string{}
		nonempty := false
		for column, value := range values[index] {
			if column >= len(head) {
				break
			}
			value = strings.TrimSpace(value)
			if value != "" {
				nonempty = true
			}
			mapped[normalize(head[column])] = value
		}
		if nonempty {
			result = append(result, sheetRow{mapped, index + 1})
		}
	}
	return result, nil
}

func parseIngredients(f *excelize.File, d *Dataset, hasHistory bool) {
	items, err := rows(f, "Ingredientes", 1)
	if err != nil {
		d.Errors = append(d.Errors, issue("Ingredientes", 0, err))
		return
	}
	for _, row := range items {
		name := value(row, "ingrediente")
		if name == "" {
			continue
		}
		unit, ok := unit(value(row, "unidad"))
		if !ok {
			d.Errors = append(d.Errors, Issue{"Ingredientes", row.Row, "Unidad de ingrediente no compatible"})
			continue
		}
		d.Ingredients = append(d.Ingredients, Ingredient{name, value(row, "categoria"), unit, "Ingredientes", row.Row})
		if !hasHistory {
			price, ok := priceFromRow(row, name, "ultima actualizacion", "Ingredientes")
			if ok {
				d.IngredientPrices = append(d.IngredientPrices, price)
			} else {
				d.Errors = append(d.Errors, Issue{"Ingredientes", row.Row, "Datos de precio, paquete o fecha inválidos"})
			}
		}
	}
	if !hasHistory {
		return
	}
	history, err := rows(f, "Historial de Precios", 4)
	if err != nil {
		d.Errors = append(d.Errors, issue("Historial de Precios", 0, err))
		return
	}
	for _, row := range history {
		name := value(row, "ingrediente")
		if name == "" {
			continue
		}
		price, ok := priceFromRow(row, name, "fecha", "Historial de Precios")
		if ok {
			d.IngredientPrices = append(d.IngredientPrices, price)
		} else {
			d.Errors = append(d.Errors, Issue{"Historial de Precios", row.Row, "Datos de precio, paquete o fecha inválidos"})
		}
	}
}

func priceFromRow(row sheetRow, name, dateKey, sheet string) (IngredientPrice, bool) {
	qty, err := positiveDecimal(valueAny(row, "tamano del paquete", "tamano paquete"))
	if err != nil {
		return IngredientPrice{}, false
	}
	u, ok := unit(value(row, "unidad"))
	if !ok {
		return IngredientPrice{}, false
	}
	cost, err := money(valueAny(row, "costo del paquete", "costo paquete"))
	if err != nil {
		return IngredientPrice{}, false
	}
	date, err := excelDate(value(row, dateKey))
	if err != nil {
		return IngredientPrice{}, false
	}
	return IngredientPrice{name, qty.String(), u, cost, value(row, "proveedor"), date, value(row, "notas"), sheet, row.Row}, true
}

func parseProducts(f *excelize.File, d *Dataset) {
	items, err := rows(f, "Productos", 1)
	if err != nil {
		d.Errors = append(d.Errors, issue("Productos", 0, err))
		return
	}
	for _, row := range items {
		name := value(row, "producto")
		if name == "" {
			continue
		}
		saleUnits, err := positiveDecimal(value(row, "unidades por lote"))
		if err != nil {
			d.Errors = append(d.Errors, Issue{"Productos", row.Row, "Unidades por lote inválidas"})
			continue
		}
		kind := "sellable"
		if value(row, "precio de venta real") == "" && d.SourceKind == "control_negocio_reposteria_con_historial" {
			kind = "preparation"
		}
		var markup *int64
		if raw := value(row, "recargo objetivo"); raw != "" {
			if v, e := number(raw); e == nil {
				x := v.Mul(decimal.NewFromInt(10000)).Round(0).IntPart()
				markup = &x
			}
		}
		product := Product{Name: name, ProductType: kind, SaleUnits: saleUnits.String(), MarkupBPS: markup, Sheet: "Productos", Row: row.Row}
		if kind == "preparation" {
			product.SaleUnits = ""
			product.OutputUnit = "g"
			product.Provisional = true
		}
		d.Products = append(d.Products, product)
	}
}

func parseRecipes(f *excelize.File, d *Dataset) {
	items, err := rows(f, "Costeo de Recetas", 1)
	if err != nil {
		d.Errors = append(d.Errors, issue("Costeo de Recetas", 0, err))
		return
	}
	sums := map[string]decimal.Decimal{}
	for _, row := range items {
		product, ingredient := value(row, "producto"), value(row, "ingrediente")
		if product == "" || ingredient == "" {
			continue
		}
		qty, err := positiveDecimal(value(row, "cantidad por lote"))
		if err != nil {
			d.Errors = append(d.Errors, Issue{"Costeo de Recetas", row.Row, "Cantidad por lote inválida"})
			continue
		}
		u, ok := unit(value(row, "unidad"))
		if !ok {
			d.Errors = append(d.Errors, Issue{"Costeo de Recetas", row.Row, "Unidad no compatible"})
			continue
		}
		d.Recipes = append(d.Recipes, Recipe{product, ingredient, qty.String(), u, "Costeo de Recetas", row.Row})
		sums[product] = sums[product].Add(qty)
	}
	for i := range d.Products {
		if d.Products[i].ProductType == "preparation" {
			d.Products[i].OutputQuantity = sums[d.Products[i].Name].String()
			d.Warnings = append(d.Warnings, Issue{"Productos", d.Products[i].Row, "El rendimiento de esta preparación se estimó sumando cantidades de receta; confírmalo después de importar"})
		}
	}
}

func parseAdditionalCosts(f *excelize.File, d *Dataset) {
	items, err := rows(f, "Costos Adicionales", 1)
	if err != nil {
		d.Errors = append(d.Errors, issue("Costos Adicionales", 0, err))
		return
	}
	seen := map[string]bool{}
	date := earliestPriceDate(d)
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	for _, row := range items {
		product, concept := value(row, "producto"), value(row, "concepto")
		if product == "" || concept == "" {
			continue
		}
		cost, err := money(value(row, "costo por lote"))
		if err != nil {
			d.Errors = append(d.Errors, Issue{"Costos Adicionales", row.Row, "Costo por lote inválido"})
			continue
		}
		name := fmt.Sprintf("%s · %d COP/lote", concept, cost)
		if !seen[name] {
			code, treatment := classifyResource(concept)
			d.Resources = append(d.Resources, Resource{name, code, treatment, strconv.FormatInt(cost, 10), date, "Costos Adicionales", row.Row})
			seen[name] = true
		}
		d.Usages = append(d.Usages, Usage{product, name, "1", "Costos Adicionales", row.Row})
	}
}

func parseLegacyProductCosts(f *excelize.File, d *Dataset) {
	items, _ := rows(f, "Productos", 1)
	date := earliestPriceDate(d)
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	seen := map[string]bool{}
	for _, row := range items {
		product := value(row, "producto")
		units, _ := number(value(row, "unidades por lote"))
		costs := []struct {
			concept string
			amount  decimal.Decimal
		}{}
		if v, e := number(value(row, "costo de empaque por unidad")); e == nil && v.IsPositive() {
			costs = append(costs, struct {
				concept string
				amount  decimal.Decimal
			}{"Empaque", v.Mul(units)})
		}
		if h, e := number(value(row, "horas de trabajo por lote")); e == nil && h.IsPositive() {
			if rate, e2 := number(value(row, "tarifa por hora")); e2 == nil {
				costs = append(costs, struct {
					concept string
					amount  decimal.Decimal
				}{"Mano de obra", h.Mul(rate)})
			}
		}
		if v, e := number(value(row, "otro costo por unidad")); e == nil && v.IsPositive() {
			costs = append(costs, struct {
				concept string
				amount  decimal.Decimal
			}{"Otro", v.Mul(units)})
		}
		for _, item := range costs {
			amount := item.amount.Round(0).IntPart()
			name := fmt.Sprintf("%s · %d COP/lote", item.concept, amount)
			if !seen[name] {
				code, treatment := classifyResource(item.concept)
				d.Resources = append(d.Resources, Resource{name, code, treatment, strconv.FormatInt(amount, 10), date, "Productos", row.Row})
				seen[name] = true
			}
			d.Usages = append(d.Usages, Usage{product, name, "1", "Productos", row.Row})
		}
	}
}

func parseVersions(f *excelize.File, d *Dataset, hasHistory bool) {
	products, _ := rows(f, "Productos", 1)
	productRows := map[string]sheetRow{}
	saleUnits := map[string]decimal.Decimal{}
	for _, row := range products {
		name := value(row, "producto")
		productRows[name] = row
		saleUnits[name], _ = number(value(row, "unidades por lote"))
	}
	if hasHistory {
		items, err := rows(f, "Historial de Productos", 4)
		if err != nil {
			d.Errors = append(d.Errors, issue("Historial de Productos", 0, err))
			return
		}
		for _, row := range items {
			name := value(row, "producto")
			if name == "" {
				continue
			}
			unitCost, e := money(value(row, "costo por unidad"))
			if e != nil {
				d.Errors = append(d.Errors, Issue{"Historial de Productos", row.Row, "Costo por unidad inválido"})
				continue
			}
			date, e := excelDate(value(row, "fecha de vigencia"))
			if e != nil {
				d.Errors = append(d.Errors, Issue{"Historial de Productos", row.Row, "Fecha inválida"})
				continue
			}
			units := saleUnits[name]
			if !units.IsPositive() {
				units = decimal.NewFromInt(1)
			}
			batch := decimal.NewFromInt(unitCost).Mul(units).Round(0).IntPart()
			var price *int64
			if raw := value(row, "precio de venta"); raw != "" {
				if x, e := money(raw); e == nil {
					price = &x
				}
			}
			uc := unitCost
			d.Versions = append(d.Versions, Version{name, date, batch, &uc, price, "Historial de Productos", row.Row})
		}
		return
	}
	date := earliestOrderDate(f)
	if date == "" {
		date = earliestPriceDate(d)
	}
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	for name, row := range productRows {
		unitCost, e := money(value(row, "costo total por unidad"))
		if e != nil {
			continue
		}
		units := saleUnits[name]
		if !units.IsPositive() {
			units = decimal.NewFromInt(1)
		}
		batch := decimal.NewFromInt(unitCost).Mul(units).Round(0).IntPart()
		var price *int64
		if raw := value(row, "precio de venta real"); raw != "" {
			if x, e := money(raw); e == nil {
				price = &x
			}
		}
		uc := unitCost
		d.Versions = append(d.Versions, Version{name, date, batch, &uc, price, "Productos", row.Row})
	}
}

func parseOrders(f *excelize.File, d *Dataset) {
	items, err := rows(f, "Pedidos", 1)
	if err != nil {
		return
	}
	for _, row := range items {
		customer, product := value(row, "cliente"), value(row, "producto")
		if customer == "" && product == "" {
			continue
		}
		date, e := excelDate(value(row, "fecha del pedido"))
		if e != nil {
			d.Errors = append(d.Errors, Issue{"Pedidos", row.Row, "Fecha del pedido inválida"})
			continue
		}
		qty, e := positiveDecimal(value(row, "cantidad"))
		if e != nil {
			d.Errors = append(d.Errors, Issue{"Pedidos", row.Row, "Cantidad inválida"})
			continue
		}
		price, e := money(valueAny(row, "precio unitario historico", "precio unitario"))
		if e != nil {
			d.Errors = append(d.Errors, Issue{"Pedidos", row.Row, "Precio unitario inválido"})
			continue
		}
		var cost *int64
		if raw := value(row, "costo unitario historico"); raw != "" {
			if x, e := money(raw); e == nil {
				cost = &x
			}
		}
		delivery, _ := moneyDefault(value(row, "domicilio"))
		status, ok := orderStatus(value(row, "estado"))
		if !ok {
			d.Errors = append(d.Errors, Issue{"Pedidos", row.Row, "Estado de pedido no compatible"})
			continue
		}
		p := price
		d.Orders = append(d.Orders, Order{date, customer, product, qty.String(), status, &p, cost, delivery, value(row, "notas"), "Pedidos", row.Row})
	}
}

func parseExpenses(f *excelize.File, d *Dataset) {
	items, err := rows(f, "Gastos", 1)
	if err != nil {
		return
	}
	for _, row := range items {
		desc := value(row, "descripcion")
		if desc == "" {
			continue
		}
		date, e := excelDate(value(row, "fecha"))
		if e != nil {
			d.Errors = append(d.Errors, Issue{"Gastos", row.Row, "Fecha de gasto inválida"})
			continue
		}
		subtotal, e := money(value(row, "subtotal"))
		if e != nil {
			d.Errors = append(d.Errors, Issue{"Gastos", row.Row, "Subtotal inválido"})
			continue
		}
		tax, _ := moneyDefault(value(row, "impuesto"))
		total, _ := moneyDefault(value(row, "total"))
		if total == 0 {
			total = subtotal + tax
		}
		if total != subtotal+tax {
			d.Errors = append(d.Errors, Issue{"Gastos", row.Row, "El total no coincide con subtotal más impuesto"})
			continue
		}
		d.Expenses = append(d.Expenses, Expense{date, value(row, "proveedor"), value(row, "categoria"), desc, subtotal, tax, total, "Gastos", row.Row})
	}
}

func validateDataset(d *Dataset) {
	ing := map[string]bool{}
	ingCategory := map[string]string{}
	for _, x := range d.Ingredients {
		key := normalize(x.Name)
		if ing[key] {
			d.Errors = append(d.Errors, Issue{x.Sheet, x.Row, "Ingrediente duplicado: " + x.Name})
		}
		ing[key] = true
		ingCategory[key] = normalize(x.Category)
	}
	prod := map[string]bool{}
	for _, x := range d.Products {
		key := normalize(x.Name)
		if prod[key] {
			d.Errors = append(d.Errors, Issue{x.Sheet, x.Row, "Producto duplicado: " + x.Name})
		}
		prod[key] = true
	}
	for _, x := range d.IngredientPrices {
		if !ing[normalize(x.Ingredient)] {
			d.Errors = append(d.Errors, Issue{x.Sheet, x.Row, "Precio para ingrediente desconocido: " + x.Ingredient})
		}
	}
	for _, x := range d.Recipes {
		if !prod[normalize(x.Product)] {
			d.Errors = append(d.Errors, Issue{x.Sheet, x.Row, "Receta para producto desconocido: " + x.Product})
		}
		if !ing[normalize(x.Ingredient)] {
			d.Errors = append(d.Errors, Issue{x.Sheet, x.Row, "Ingrediente de receta desconocido: " + x.Ingredient})
		}
		if ingCategory[normalize(x.Ingredient)] == "preparaciones" {
			d.Warnings = append(d.Warnings, Issue{x.Sheet, x.Row, "La preparación " + x.Ingredient + " se conservará como ingrediente con costo histórico; revisa después si debe vincularse a una preparación interna"})
		}
	}
	for _, x := range d.Orders {
		if !prod[normalize(x.Product)] {
			d.Errors = append(d.Errors, Issue{x.Sheet, x.Row, "Pedido para producto desconocido: " + x.Product})
		}
	}
	seen := map[string]bool{}
	for _, x := range d.Versions {
		k := normalize(x.Product) + "|" + x.EffectiveFrom
		if seen[k] {
			d.Errors = append(d.Errors, Issue{x.Sheet, x.Row, "Versión duplicada para producto y fecha"})
		}
		seen[k] = true
	}
	sort.Slice(d.Versions, func(i, j int) bool { return d.Versions[i].EffectiveFrom < d.Versions[j].EffectiveFrom })
}

func value(row sheetRow, prefix string) string {
	prefix = normalize(prefix)
	for key, v := range row.Cells {
		if key == prefix || strings.HasPrefix(key, prefix+" ") {
			return v
		}
	}
	return ""
}
func valueAny(row sheetRow, prefixes ...string) string {
	for _, p := range prefixes {
		if v := value(row, p); v != "" {
			return v
		}
	}
	return ""
}
func normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n").Replace(s)
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ")
}
func number(raw string) (decimal.Decimal, error) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, ",", ""))
	if raw == "" {
		return decimal.Zero, fmt.Errorf("vacío")
	}
	return decimal.NewFromString(raw)
}
func positiveDecimal(raw string) (decimal.Decimal, error) {
	v, e := number(raw)
	if e != nil || !v.IsPositive() {
		return decimal.Zero, fmt.Errorf("debe ser positivo")
	}
	return v, nil
}
func money(raw string) (int64, error) {
	v, e := number(raw)
	if e != nil || v.IsNegative() {
		return 0, fmt.Errorf("monto inválido")
	}
	return v.Round(0).IntPart(), nil
}
func moneyDefault(raw string) (int64, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	return money(raw)
}
func unit(raw string) (string, bool) {
	switch normalize(raw) {
	case "g", "gramo", "gramos":
		return "g", true
	case "kg", "kilogramo", "kilogramos":
		return "kg", true
	case "ml", "mililitro", "mililitros":
		return "ml", true
	case "l", "litro", "litros":
		return "l", true
	case "unidad", "unidades", "unit":
		return "unit", true
	}
	return "", false
}
func excelDate(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if n, e := strconv.ParseFloat(raw, 64); e == nil {
		t, e := excelize.ExcelDateToTime(n, false)
		if e == nil {
			return t.Format("2006-01-02"), nil
		}
	}
	for _, layout := range []string{"2006-01-02", "1/2/06", "1/2/2006", "02/01/2006", "02-01-2006", "Jan 2, 2006"} {
		if t, e := time.Parse(layout, raw); e == nil {
			return t.Format("2006-01-02"), nil
		}
	}
	return "", fmt.Errorf("fecha inválida")
}
func classifyResource(raw string) (string, string) {
	switch normalize(raw) {
	case "desmoldante":
		return "release_agent", "variable_overhead"
	case "luz", "electricidad":
		return "power", "variable_overhead"
	case "agua":
		return "water", "variable_overhead"
	case "gas":
		return "gas", "variable_overhead"
	case "mano de obra":
		return "direct_labor", "direct_labor"
	case "vaso", "empaque":
		return "packaging", "direct_packaging"
	}
	return "other", "variable_overhead"
}
func orderStatus(raw string) (string, bool) {
	switch normalize(raw) {
	case "cotizacion", "confirmado", "en proceso":
		return "in_progress", true
	case "completado":
		return "completed", true
	case "cancelado":
		return "cancelled", true
	}
	return "", false
}
func issue(sheet string, row int, err error) Issue { return Issue{sheet, row, err.Error()} }
func earliestPriceDate(d *Dataset) string {
	v := ""
	for _, p := range d.IngredientPrices {
		if v == "" || p.EffectiveFrom < v {
			v = p.EffectiveFrom
		}
	}
	return v
}
func earliestOrderDate(f *excelize.File) string {
	items, _ := rows(f, "Pedidos", 1)
	v := ""
	for _, row := range items {
		if d, e := excelDate(value(row, "fecha del pedido")); e == nil && (v == "" || d < v) {
			v = d
		}
	}
	return v
}
