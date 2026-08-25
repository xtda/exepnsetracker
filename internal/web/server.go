package web

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/a-h/templ"
	"github.com/andrew/dulcecontrol/internal/app"
	"github.com/andrew/dulcecontrol/internal/auth"
	"github.com/andrew/dulcecontrol/internal/catalog"
	"github.com/andrew/dulcecontrol/internal/database"
	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/andrew/dulcecontrol/internal/importer"
	"github.com/andrew/dulcecontrol/internal/repository"
	"github.com/andrew/dulcecontrol/internal/web/templates"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

//go:embed static/*
var staticFiles embed.FS

type contextKey string

const principalKey contextKey = "principal"

type principal struct {
	Session *domain.Session
	User    *domain.User
}

type Server struct {
	cfg     app.Config
	db      *database.DB
	store   *repository.Store
	auth    *auth.Service
	catalog *catalog.Service
	imports *importer.Service
	log     *slog.Logger
	limiter *loginLimiter
}

func NewServer(cfg app.Config, db *database.DB, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	store := repository.New(db.Bun)
	return &Server{cfg: cfg, db: db, store: store, auth: auth.New(store, cfg.SessionExpiry), catalog: catalog.New(store), imports: importer.New(db.Bun), log: logger, limiter: &loginLimiter{attempts: make(map[string][]time.Time)}}
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.Recoverer, middleware.Compress(5), s.securityHeaders, s.localizeResponses)

	assets, _ := fs.Sub(staticFiles, "static")
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.FS(assets))))
	r.Get("/health", s.health)
	r.Get("/health/live", s.live)
	r.Get("/health/ready", s.health)
	r.Get("/setup", s.setupForm)
	r.Post("/setup", s.setup)
	r.Get("/login", s.loginForm)
	r.Post("/login", s.login)

	r.Group(func(r chi.Router) {
		r.Use(s.requireAuth)
		r.Use(s.requestLog)
		r.Get("/", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/dashboard", http.StatusSeeOther) })
		r.Post("/logout", s.logout)
		r.Post("/language", s.updateLanguage)
		r.Get("/dashboard", s.dashboard)
		r.Get("/customers", s.customers)
		r.Get("/customers/new", s.customerForm)
		r.Post("/customers", s.createCustomer)
		r.Get("/customers/{id}", s.customerDetail)
		r.Post("/customers/{id}", s.updateCustomer)
		r.Post("/customers/{id}/delete", s.deleteCustomer)

		r.Get("/ingredients", s.ingredients)
		r.Get("/ingredients/new", s.ingredientForm)
		r.Get("/ingredients/price-changes", s.priceChanges)
		r.Post("/ingredients", s.createIngredient)
		r.Get("/ingredients/{id}", s.ingredientDetail)
		r.Post("/ingredients/{id}", s.updateIngredient)
		r.Post("/ingredients/{id}/delete", s.deleteIngredient)
		r.Get("/ingredients/{id}/prices", s.ingredientDetail)
		r.Get("/ingredients/{id}/prices/new", s.priceForm)
		r.Post("/ingredients/{id}/prices", s.addIngredientPrice)
		r.Get("/ingredient-prices/{id}/correct", s.correctIngredientPriceForm)
		r.Post("/ingredient-prices/{id}/correct", s.correctIngredientPrice)

		r.Get("/products", s.products)
		r.Get("/products/new", s.productForm)
		r.Post("/products", s.createProduct)
		r.Get("/products/{id}", s.productDetail)
		r.Post("/products/{id}", s.updateProduct)
		r.Get("/products/{id}/cost-preview", s.productCostPreview)
		r.Get("/products/{id}/history", s.productDetail)
		r.Get("/products/{id}/dependencies", s.productDetail)
		r.Get("/products/{id}/recipe", s.recipeForm)
		r.Post("/products/{id}/recipe", s.replaceRecipe)
		r.Get("/products/{id}/resources", s.resourceUsageForm)
		r.Post("/products/{id}/resources", s.replaceResourceUsage)
		r.Get("/products/{id}/versions/new", s.publishVersionForm)
		r.Post("/products/{id}/versions", s.publishVersion)
		r.Get("/product-versions/{id}/correct", s.correctProductVersionForm)
		r.Post("/product-versions/{id}/correct", s.correctProductVersion)

		r.Get("/production-resources", s.resources)
		r.Get("/production-resources/new", s.resourceForm)
		r.Post("/production-resources", s.createResource)
		r.Get("/production-resources/{id}", s.resourceDetail)
		r.Post("/production-resources/{id}", s.updateResource)
		r.Post("/production-resources/{id}/delete", s.deleteResource)
		r.Get("/production-resources/{id}/rates", s.resourceDetail)
		r.Get("/production-resources/{id}/rates/new", s.rateForm)
		r.Post("/production-resources/{id}/rates", s.addResourceRate)
		r.Get("/production-resource-rates/{id}/correct", s.correctResourceRateForm)
		r.Post("/production-resource-rates/{id}/correct", s.correctResourceRate)

		r.Get("/orders", s.orders)
		r.Get("/orders/new", s.orderForm)
		r.Post("/orders", s.createOrder)
		r.Get("/orders/{id}", s.orderDetail)
		r.Get("/orders/{id}/edit", s.editOrderForm)
		r.Post("/orders/{id}", s.updateOrder)
		r.Post("/orders/{id}/delete", s.deleteOrder)
		r.Post("/orders/{id}/complete", s.completeOrder)
		r.Get("/order-items/preview", s.orderItemPreview)
		r.Get("/reports/production-costs", s.productionCostsReport)

		r.Get("/expenses", s.expenses)
		r.Get("/expenses/new", s.expenseForm)
		r.Post("/expenses", s.createExpense)
		r.Get("/expenses/{id}/edit", s.editExpenseForm)
		r.Post("/expenses/{id}", s.updateExpense)
		r.Post("/expenses/{id}/void", s.voidExpense)

		r.Get("/settings", s.settings)
		r.Post("/settings", s.updateSettings)
		r.Get("/settings/expense-categories", s.settings)
		r.Post("/settings/expense-categories", s.updateExpenseCategory)
		r.Post("/admin/backups", s.createBackup)
		r.Get("/imports", s.importsPage)
		r.Post("/imports/preview", s.previewImport)
		r.Get("/imports/{id}", s.importDetail)
		r.Post("/imports/{id}/commit", s.commitImport)

		r.Get("/exports/orders.csv", s.exportOrders)
		r.Get("/exports/order-items.csv", s.exportOrderItems)
		r.Get("/exports/expenses.csv", s.exportExpenses)
		r.Get("/exports/ingredient-prices.csv", s.exportIngredientPrices)
		r.Get("/exports/product-versions.csv", s.exportProductVersions)
		r.Get("/exports/product-cost-components.csv", s.exportProductCostComponents)
		r.Get("/exports/production-resource-rates.csv", s.exportResourceRates)
		r.Get("/exports/preparation-dependencies.csv", s.exportPreparationDependencies)
	})
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		s.renderStatus(w, r, http.StatusNotFound, templates.ErrorPage(s.meta(r.Context(), "No encontrado", "", ""), "404", "No encontramos esa página", "Revisa la dirección o vuelve al resumen."))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		s.renderStatus(w, r, http.StatusMethodNotAllowed, templates.ErrorPage(s.meta(r.Context(), "Acción no permitida", "", ""), "405", "Esa acción no está disponible", "Vuelve a la pantalla anterior e intenta de nuevo."))
	})
	return r
}

type loginLimiter struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
}

func (l *loginLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-15 * time.Minute)
	kept := l.attempts[key][:0]
	for _, at := range l.attempts[key] {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	l.attempts[key] = kept
	return len(kept) < 5
}

func (l *loginLimiter) fail(key string, now time.Time) {
	l.mu.Lock()
	l.attempts[key] = append(l.attempts[key], now)
	l.mu.Unlock()
}
func (l *loginLimiter) clear(key string) { l.mu.Lock(); delete(l.attempts, key); l.mu.Unlock() }

func (s *Server) requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		wrapped := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(wrapped, r)
		p, _ := r.Context().Value(principalKey).(principal)
		var userID int64
		if p.User != nil {
			userID = p.User.ID
		}
		s.log.Info("http request", "request_id", middleware.GetReqID(r.Context()), "method", r.Method, "route", chi.RouteContext(r.Context()).RoutePattern(), "status", wrapped.Status(), "bytes", wrapped.BytesWritten(), "duration_ms", time.Since(started).Milliseconds(), "user_id", userID)
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("dulce_session")
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		session, user, err := s.auth.Authenticate(r.Context(), cookie.Value)
		if err != nil {
			s.clearSession(w)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			r.Body = http.MaxBytesReader(w, r.Body, importer.MaxUploadBytes+(1<<20))
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.FormValue("csrf_token") != session.CSRFToken {
			http.Error(w, "solicitud inválida: actualiza la página e intenta de nuevo", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey, principal{Session: session, User: user})))
	})
}

func (s *Server) meta(ctx context.Context, title, active, flash string) templates.Meta {
	p, _ := ctx.Value(principalKey).(principal)
	settings, err := s.store.Settings(ctx)
	business := "Dulce Control"
	if err == nil && settings.BusinessName != "" {
		business = settings.BusinessName
	}
	meta := templates.Meta{Title: title, Active: active, BusinessName: business, Flash: flash, Locale: "es"}
	if p.User != nil {
		meta.UserName = p.User.Name
		if p.User.Locale == "en" {
			meta.Locale = "en"
		}
	}
	if p.Session != nil {
		meta.CSRFToken = p.Session.CSRFToken
	}
	return meta
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, component templ.Component) {
	s.renderStatus(w, r, http.StatusOK, component)
}

func (s *Server) renderStatus(w http.ResponseWriter, r *http.Request, status int, component templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := component.Render(r.Context(), w); err != nil {
		s.log.Error("render page", "error", err, "path", r.URL.Path)
	}
}

func (s *Server) redirect(w http.ResponseWriter, r *http.Request, target string) {
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", target)
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	if repository.IsNotFound(err) {
		s.renderStatus(w, r, http.StatusNotFound, templates.ErrorPage(s.meta(r.Context(), "No encontrado", "", ""), "404", "No encontramos ese registro", "Puede haberse archivado o eliminado."))
		return
	}
	s.log.Error("request failed", "error", err, "path", r.URL.Path)
	s.renderStatus(w, r, http.StatusInternalServerError, templates.ErrorPage(s.meta(r.Context(), "Error", "", ""), "500", "No pudimos completar la solicitud", "Tus datos no se modificaron. Intenta de nuevo."))
}

func (s *Server) setSession(w http.ResponseWriter, result *auth.LoginResult) {
	http.SetCookie(w, &http.Cookie{Name: "dulce_session", Value: result.Token, Path: "/", HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode, Expires: result.ExpiresAt})
	s.setLocale(w, result.User.Locale)
}

func (s *Server) clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: "dulce_session", Path: "/", HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: -1, Expires: time.Unix(1, 0)})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.db.SQL.PingContext(ctx); err != nil {
		http.Error(w, "unhealthy", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = fmt.Fprintln(w, "ok")
}

func (s *Server) live(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = fmt.Fprintln(w, "ok")
}

func validationMessage(err error) string {
	if err == nil {
		return ""
	}
	var target interface{ Unwrap() error }
	if errors.As(err, &target) && target.Unwrap() != nil {
		return target.Unwrap().Error()
	}
	return err.Error()
}

func (s *Server) redirectValidation(w http.ResponseWriter, r *http.Request, path string, err error) {
	s.redirect(w, r, path+"?error="+url.QueryEscape(validationMessage(err)))
}
