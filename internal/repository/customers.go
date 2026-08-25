package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/uptrace/bun"
)

func (s *Store) Customers(ctx context.Context, activeOnly bool, search string) ([]domain.Customer, error) {
	var customers []domain.Customer
	query := s.db.NewSelect().Model(&customers).OrderExpr("name COLLATE NOCASE, id")
	if activeOnly {
		query.Where("active = 1")
	}
	if search = strings.TrimSpace(search); search != "" {
		query.Where("name LIKE ? OR phone LIKE ?", "%"+search+"%", "%"+search+"%")
	}
	if err := query.Scan(ctx); err != nil {
		return nil, err
	}
	for i := range customers {
		count, err := s.db.NewSelect().Model((*domain.Order)(nil)).Where("customer_id = ?", customers[i].ID).Count(ctx)
		if err != nil {
			return nil, err
		}
		customers[i].OrderCount = count
	}
	return customers, nil
}

func (s *Store) Customer(ctx context.Context, id int64) (*domain.Customer, error) {
	customer := new(domain.Customer)
	if err := s.db.NewSelect().Model(customer).Where("id = ?", id).Scan(ctx); err != nil {
		return nil, err
	}
	customer.OrderCount, _ = s.db.NewSelect().Model((*domain.Order)(nil)).Where("customer_id = ?", id).Count(ctx)
	return customer, nil
}

func (s *Store) CreateCustomer(ctx context.Context, customer *domain.Customer) error {
	customer.Name = strings.TrimSpace(customer.Name)
	customer.Phone = strings.TrimSpace(customer.Phone)
	customer.Notes = strings.TrimSpace(customer.Notes)
	if customer.Name == "" {
		return fmt.Errorf("el nombre del cliente es obligatorio")
	}
	customer.Active = true
	_, err := s.db.NewInsert().Model(customer).Exec(ctx)
	return err
}

func (s *Store) UpdateCustomer(ctx context.Context, customer *domain.Customer) error {
	customer.Name = strings.TrimSpace(customer.Name)
	customer.Phone = strings.TrimSpace(customer.Phone)
	customer.Notes = strings.TrimSpace(customer.Notes)
	if customer.Name == "" {
		return fmt.Errorf("el nombre del cliente es obligatorio")
	}
	_, err := s.db.NewUpdate().Model(customer).Column("name", "phone", "notes", "active").Set("updated_at = CURRENT_TIMESTAMP").WherePK().Exec(ctx)
	return err
}

func resolveOrderCustomer(ctx context.Context, tx bun.Tx, order *domain.Order) error {
	customer := new(domain.Customer)
	if order.CustomerID > 0 {
		if err := tx.NewSelect().Model(customer).Where("id = ?", order.CustomerID).Scan(ctx); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("cliente inválido")
			}
			return fmt.Errorf("select customer: %w", err)
		}
	} else {
		candidate := order.Customer
		if candidate == nil {
			candidate = &domain.Customer{Name: order.CustomerName, Phone: order.CustomerPhone}
		}
		candidate.Name = strings.TrimSpace(candidate.Name)
		candidate.Phone = strings.TrimSpace(candidate.Phone)
		candidate.Notes = strings.TrimSpace(candidate.Notes)
		if candidate.Name == "" {
			return fmt.Errorf("el nombre del cliente es obligatorio")
		}
		err := tx.NewSelect().Model(customer).Where("LOWER(TRIM(name)) = LOWER(?)", candidate.Name).Where("LOWER(COALESCE(TRIM(phone), '')) = LOWER(?)", candidate.Phone).OrderExpr("id").Limit(1).Scan(ctx)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if errors.Is(err, sql.ErrNoRows) {
			customer = &domain.Customer{Name: candidate.Name, Phone: candidate.Phone, Notes: candidate.Notes, Active: true}
			if _, err := tx.NewInsert().Model(customer).Exec(ctx); err != nil {
				return fmt.Errorf("create customer: %w", err)
			}
		}
	}
	order.CustomerID = customer.ID
	order.CustomerName = customer.Name
	order.CustomerPhone = customer.Phone
	order.Customer = customer
	return nil
}
