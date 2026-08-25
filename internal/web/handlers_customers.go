package web

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/andrew/dulcecontrol/internal/web/templates"
)

func (s *Server) customers(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	items, err := s.store.Customers(r.Context(), false, query)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.Customers(templates.CustomersView{Meta: s.meta(r.Context(), "Clientes", "customers", r.URL.Query().Get("ok")), Customers: items, Query: query}))
}

func (s *Server) customerForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, templates.CustomerForm(templates.CustomersView{Meta: s.meta(r.Context(), "Nuevo cliente", "customers", "")}))
}

func (s *Server) createCustomer(w http.ResponseWriter, r *http.Request) {
	customer := customerFromForm(r, 0)
	if err := s.store.CreateCustomer(r.Context(), customer); err != nil {
		s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.CustomerForm(templates.CustomersView{Meta: s.meta(r.Context(), "Nuevo cliente", "customers", ""), Customer: customer, Error: validationMessage(err)}))
		return
	}
	s.redirect(w, r, fmt.Sprintf("/customers/%d?ok=Cliente+creado", customer.ID))
}

func (s *Server) customerDetail(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	customer, err := s.store.Customer(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.CustomerDetail(templates.CustomersView{Meta: s.meta(r.Context(), customer.Name, "customers", r.URL.Query().Get("ok")), Customer: customer, Error: r.URL.Query().Get("error")}))
}

func (s *Server) deleteCustomer(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.store.DeleteCustomer(r.Context(), id); err != nil {
		s.redirectValidation(w, r, fmt.Sprintf("/customers/%d", id), err)
		return
	}
	s.redirect(w, r, "/customers?ok=Cliente+eliminado")
}

func (s *Server) updateCustomer(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	customer := customerFromForm(r, id)
	if err := s.store.UpdateCustomer(r.Context(), customer); err != nil {
		s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.CustomerDetail(templates.CustomersView{Meta: s.meta(r.Context(), customer.Name, "customers", ""), Customer: customer, Error: validationMessage(err)}))
		return
	}
	s.redirect(w, r, fmt.Sprintf("/customers/%d?ok=Cliente+actualizado", id))
}

func customerFromForm(r *http.Request, id int64) *domain.Customer {
	return &domain.Customer{ID: id, Name: strings.TrimSpace(r.FormValue("name")), Phone: strings.TrimSpace(r.FormValue("phone")), Notes: strings.TrimSpace(r.FormValue("notes")), Active: id == 0 || r.FormValue("active") == "1"}
}
