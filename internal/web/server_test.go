package web

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/andrew/dulcecontrol/internal/app"
	"github.com/andrew/dulcecontrol/internal/database"
)

func testServer(t *testing.T) http.Handler {
	t.Helper()
	root := t.TempDir()
	db, err := database.Open(context.Background(), filepath.Join(root, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	cfg := app.Config{Address: ":0", DatabasePath: filepath.Join(root, "test.db"), BackupDir: filepath.Join(root, "backups"), SessionExpiry: time.Hour}
	return NewServer(cfg, db, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
}

func postForm(handler http.Handler, path string, values url.Values, cookie *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestAuthCSRFAndHTMXResponses(t *testing.T) {
	handler := testServer(t)
	unauth := httptest.NewRecorder()
	handler.ServeHTTP(unauth, httptest.NewRequest(http.MethodGet, "/dashboard", nil))
	if unauth.Code != http.StatusSeeOther {
		t.Fatalf("unauthenticated dashboard = %d", unauth.Code)
	}
	setup := postForm(handler, "/setup", url.Values{"name": {"Dueña"}, "email": {"owner@example.test"}, "password": {"long-test-password"}}, nil, nil)
	if setup.Code != http.StatusSeeOther {
		t.Fatalf("setup = %d: %s", setup.Code, setup.Body.String())
	}
	cookies := setup.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("setup did not issue session cookie")
	}
	cookie := cookies[0]
	dashboardReq := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
	dashboardReq.AddCookie(cookie)
	dashboard := httptest.NewRecorder()
	handler.ServeHTTP(dashboard, dashboardReq)
	if dashboard.Code != http.StatusOK {
		t.Fatalf("dashboard = %d", dashboard.Code)
	}
	if !strings.Contains(dashboard.Body.String(), "Así va el negocio") {
		t.Fatal("dashboard content missing")
	}
	match := regexp.MustCompile(`name="csrf_token" value="([^"]+)"`).FindStringSubmatch(dashboard.Body.String())
	if len(match) != 2 {
		t.Fatal("CSRF token missing")
	}
	csrf := match[1]
	createdCustomer := postForm(handler, "/customers", url.Values{"csrf_token": {csrf}, "name": {"Ana"}, "phone": {"300123"}}, cookie, nil)
	if createdCustomer.Code != http.StatusSeeOther || !strings.HasPrefix(createdCustomer.Header().Get("Location"), "/customers/") {
		t.Fatalf("create customer = %d location %q", createdCustomer.Code, createdCustomer.Header().Get("Location"))
	}
	customersReq := httptest.NewRequest(http.MethodGet, "/customers?q=Ana", nil)
	customersReq.AddCookie(cookie)
	customers := httptest.NewRecorder()
	handler.ServeHTTP(customers, customersReq)
	if customers.Code != http.StatusOK || !strings.Contains(customers.Body.String(), "Ana") {
		t.Fatalf("customers page = %d: %s", customers.Code, customers.Body.String())
	}
	deleteCustomer := postForm(handler, createdCustomer.Header().Get("Location")[:strings.Index(createdCustomer.Header().Get("Location"), "?")]+"/delete", url.Values{"csrf_token": {csrf}}, cookie, nil)
	if deleteCustomer.Code != http.StatusSeeOther || deleteCustomer.Header().Get("Location") != "/customers?ok=Cliente+eliminado" {
		t.Fatalf("delete customer = %d location %q", deleteCustomer.Code, deleteCustomer.Header().Get("Location"))
	}
	forbidden := postForm(handler, "/settings", url.Values{"business_name": {"X"}}, cookie, nil)
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF = %d", forbidden.Code)
	}
	fragmentReq := httptest.NewRequest(http.MethodGet, "/dashboard?month=2026-01", nil)
	fragmentReq.AddCookie(cookie)
	fragmentReq.Header.Set("HX-Request", "true")
	fragment := httptest.NewRecorder()
	handler.ServeHTTP(fragment, fragmentReq)
	if fragment.Code != http.StatusOK {
		t.Fatalf("fragment = %d", fragment.Code)
	}
	if strings.Contains(fragment.Body.String(), "<!doctype html>") {
		t.Fatal("HTMX response returned full document")
	}
	if !strings.Contains(fragment.Header().Get("Vary"), "HX-Request") {
		t.Fatal("HTMX response missing Vary")
	}
	invalid := postForm(handler, "/ingredients", url.Values{"csrf_token": {csrf}, "name": {"Harina"}}, cookie, nil)
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid ingredient = %d", invalid.Code)
	}
	valid := postForm(handler, "/ingredients", url.Values{"csrf_token": {csrf}, "name": {"Harina"}, "category": {"Secos"}, "canonical_unit": {"g"}, "package_quantity": {"1"}, "package_unit": {"kg"}, "package_cost_cop": {"10000"}, "effective_from": {"2026-01-01"}}, cookie, map[string]string{"HX-Request": "true"})
	if valid.Code != http.StatusOK {
		t.Fatalf("HTMX create = %d: %s", valid.Code, valid.Body.String())
	}
	if valid.Header().Get("HX-Redirect") == "" {
		t.Fatal("HTMX create missing HX-Redirect")
	}
}

func TestUserCanSwitchLanguage(t *testing.T) {
	handler := testServer(t)
	setup := postForm(handler, "/setup", url.Values{"name": {"Owner"}, "email": {"owner@example.test"}, "password": {"long-test-password"}}, nil, nil)
	if setup.Code != http.StatusSeeOther {
		t.Fatalf("setup = %d", setup.Code)
	}
	var session *http.Cookie
	for _, cookie := range setup.Result().Cookies() {
		if cookie.Name == "dulce_session" {
			session = cookie
		}
	}
	if session == nil {
		t.Fatal("session cookie missing")
	}
	dashboardReq := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
	dashboardReq.AddCookie(session)
	dashboard := httptest.NewRecorder()
	handler.ServeHTTP(dashboard, dashboardReq)
	match := regexp.MustCompile(`name="csrf_token" value="([^"]+)"`).FindStringSubmatch(dashboard.Body.String())
	if len(match) != 2 {
		t.Fatal("CSRF token missing")
	}
	switchReq := httptest.NewRequest(http.MethodPost, "/language", strings.NewReader(url.Values{"csrf_token": {match[1]}, "locale": {"en"}}.Encode()))
	switchReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	switchReq.Header.Set("Referer", "http://example.com/settings")
	switchReq.Host = "example.com"
	switchReq.AddCookie(session)
	switchResponse := httptest.NewRecorder()
	handler.ServeHTTP(switchResponse, switchReq)
	if switchResponse.Code != http.StatusSeeOther || switchResponse.Header().Get("Location") != "/settings" {
		t.Fatalf("switch = %d location %q", switchResponse.Code, switchResponse.Header().Get("Location"))
	}
	var locale *http.Cookie
	for _, cookie := range switchResponse.Result().Cookies() {
		if cookie.Name == localeCookie {
			locale = cookie
		}
	}
	if locale == nil || locale.Value != "en" {
		t.Fatal("English locale cookie missing")
	}
	englishReq := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
	englishReq.AddCookie(session)
	englishReq.AddCookie(locale)
	english := httptest.NewRecorder()
	handler.ServeHTTP(english, englishReq)
	if english.Code != http.StatusOK {
		t.Fatalf("English dashboard = %d", english.Code)
	}
	body := english.Body.String()
	if !strings.Contains(body, `<html lang="en">`) || !strings.Contains(body, "How the business is doing") || !strings.Contains(body, "Production margin") {
		t.Fatalf("dashboard was not translated: %s", body[:min(len(body), 1000)])
	}
	login := postForm(handler, "/login", url.Values{"email": {"owner@example.test"}, "password": {"long-test-password"}}, nil, nil)
	if login.Code != http.StatusSeeOther {
		t.Fatalf("login = %d", login.Code)
	}
	foundPersistedLocale := false
	for _, cookie := range login.Result().Cookies() {
		if cookie.Name == localeCookie && cookie.Value == "en" {
			foundPersistedLocale = true
		}
	}
	if !foundPersistedLocale {
		t.Fatal("login did not restore persisted English locale")
	}
	loginPageReq := httptest.NewRequest(http.MethodGet, "/login", nil)
	loginPageReq.AddCookie(locale)
	loginPage := httptest.NewRecorder()
	handler.ServeHTTP(loginPage, loginPageReq)
	if !strings.Contains(loginPage.Body.String(), "Welcome back") {
		t.Fatal("login page did not honor locale cookie")
	}
}

func TestTranslateHTMLFragment(t *testing.T) {
	translated, err := translateHTML([]byte(`<section aria-label="Idioma"><h1>Resumen</h1><p>10 jul 2026</p><span>2 pedidos registrados</span><button>Nuevo cliente</button><form data-confirm="¿Eliminar este cliente?"></form></section>`), "en")
	if err != nil {
		t.Fatal(err)
	}
	body := string(translated)
	for _, want := range []string{"Language", "Overview", "10 Jul 2026", "2 orders recorded", "New customer", `data-confirm="Delete this customer?"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
}
