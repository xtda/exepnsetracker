package importer

import (
	"context"
	"os"
	"testing"

	"github.com/andrew/dulcecontrol/internal/database"
	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/xuri/excelize/v2"
)

func TestSimplifiedWorkbookPreviewAndCommit(t *testing.T) {
	data := minimalWorkbook(t)
	dataset, err := ParseXLSX(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(dataset.Errors) > 0 {
		t.Fatalf("parse errors: %+v", dataset.Errors)
	}
	if got := dataset.Summary(); got.Ingredients != 1 || got.IngredientPrices != 1 || got.Products != 1 || got.RecipeLines != 1 || got.ProductVersions != 1 || got.Customers != 1 || got.Orders != 1 {
		t.Fatalf("summary = %+v", got)
	}
	ctx := context.Background()
	db, err := database.Open(ctx, t.TempDir()+"/import.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	user := &domain.User{Email: "owner@example.test", Name: "Owner", PasswordHash: "not-used", Locale: "es", Active: true}
	if _, err := db.Bun.NewInsert().Model(user).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	service := New(db.Bun)
	run, err := service.Preview(ctx, "control.xlsx", data, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Errors) > 0 {
		t.Fatalf("preview errors: %+v", run.Errors)
	}
	if err := service.Commit(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	var customers, orders int
	if customers, err = db.Bun.NewSelect().Table("customers").Count(ctx); err != nil {
		t.Fatal(err)
	}
	if orders, err = db.Bun.NewSelect().Table("orders").Count(ctx); err != nil {
		t.Fatal(err)
	}
	if customers != 1 || orders != 1 {
		t.Fatalf("imported customers/orders = %d/%d", customers, orders)
	}
	var status string
	if err := db.Bun.NewSelect().Table("orders").Column("status").Limit(1).Scan(ctx, &status); err != nil {
		t.Fatal(err)
	}
	payments, err := db.Bun.NewSelect().Table("payments").Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if status != "in_progress" || payments != 0 {
		t.Fatalf("imported workflow = status %q, payment rows %d", status, payments)
	}
	again, err := service.Preview(ctx, "control.xlsx", data, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Errors) < 2 {
		t.Fatalf("expected duplicate and occupied database errors, got %+v", again.Errors)
	}
}

func minimalWorkbook(t *testing.T) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName("Sheet1", "Pedidos"); err != nil {
		t.Fatal(err)
	}
	for _, sheet := range []string{"Gastos", "Productos", "Costeo de Recetas", "Ingredientes"} {
		if _, err := f.NewSheet(sheet); err != nil {
			t.Fatal(err)
		}
	}
	set := func(sheet, cell string, row []any) {
		if err := f.SetSheetRow(sheet, cell, &row); err != nil {
			t.Fatal(err)
		}
	}
	set("Pedidos", "A1", []any{"Fecha del pedido", "Cliente", "Producto", "Cantidad", "Estado", "Precio unitario (automático)", "Domicilio", "Total (automático)", "Monto pagado", "Saldo (automático)", "Ganancia estimada (automática)", "Notas"})
	set("Pedidos", "A2", []any{"2026-01-02", "Ana", "Torta de prueba", 1, "Confirmado", 8000, 0, 8000, 0, 8000, 3000, "Pedido importado"})
	set("Gastos", "A1", []any{"Fecha", "Proveedor", "Categoría", "Descripción", "Subtotal", "Impuesto", "Total"})
	set("Productos", "A1", []any{"Producto", "Unidades por lote", "Costo de ingredientes por lote", "Costo de ingredientes por unidad", "Costo de empaque por unidad", "Horas de trabajo por lote", "Tarifa por hora", "Costo de mano de obra por unidad", "Otro costo por unidad", "Costo total por unidad", "Recargo objetivo %", "Precio sugerido", "Precio de venta real"})
	set("Productos", "A2", []any{"Torta de prueba", 1, 5000, 5000, 0, 0, 15000, 0, 0, 5000, 0.4, 7000, 8000})
	set("Costeo de Recetas", "A1", []any{"Producto", "Ingrediente", "Cantidad por lote", "Unidad", "Costo unitario del ingrediente", "Costo de la línea"})
	set("Costeo de Recetas", "A2", []any{"Torta de prueba", "Harina", 1000, "g", 5, 5000})
	set("Ingredientes", "A1", []any{"Ingrediente", "Categoría", "Tamaño del paquete", "Unidad", "Costo del paquete", "Costo por unidad", "Proveedor", "Última actualización"})
	set("Ingredientes", "A2", []any{"Harina", "Ingredientes secos", 1000, "g", 5000, 5, "Proveedor", "2026-01-01"})
	buffer, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestReferenceWorkbookSmoke(t *testing.T) {
	path := os.Getenv("REFERENCE_WORKBOOK")
	if path == "" {
		t.Skip("set REFERENCE_WORKBOOK for a local workbook smoke test")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dataset, err := ParseXLSX(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("summary: %+v; warnings: %d", dataset.Summary(), len(dataset.Warnings))
	if len(dataset.Errors) > 0 {
		t.Fatalf("unexpected parse errors: %+v", dataset.Errors)
	}
	if len(dataset.Ingredients) == 0 || len(dataset.Products) == 0 || len(dataset.Versions) == 0 {
		t.Fatalf("missing core data: %+v", dataset.Summary())
	}
}

func TestReferenceWorkbookCommitSmoke(t *testing.T) {
	path := os.Getenv("REFERENCE_WORKBOOK")
	if path == "" {
		t.Skip("set REFERENCE_WORKBOOK for a local workbook smoke test")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, t.TempDir()+"/import.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	user := &domain.User{Email: "owner@example.test", Name: "Owner", PasswordHash: "not-used", Locale: "es", Active: true}
	if _, err := db.Bun.NewInsert().Model(user).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	service := New(db.Bun)
	run, err := service.Preview(ctx, "reference.xlsx", data, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Errors) > 0 {
		t.Fatalf("preview errors: %+v", run.Errors)
	}
	if err := service.Commit(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	committed, err := service.Run(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if committed.Status != "committed" {
		t.Fatalf("status = %s", committed.Status)
	}
}
