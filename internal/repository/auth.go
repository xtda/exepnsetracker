package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/andrew/dulcecontrol/internal/domain"
)

func (s *Store) UserCount(ctx context.Context) (int, error) {
	return s.db.NewSelect().Model((*domain.User)(nil)).Count(ctx)
}

func (s *Store) CreateUser(ctx context.Context, user *domain.User) error {
	if user.Locale == "" {
		user.Locale = "es"
	}
	_, err := s.db.NewInsert().Model(user).Exec(ctx)
	return err
}

func (s *Store) UpdateUserLocale(ctx context.Context, userID int64, locale string) error {
	_, err := s.db.NewUpdate().Model((*domain.User)(nil)).Set("locale = ?", locale).Set("updated_at = CURRENT_TIMESTAMP").Where("id = ?", userID).Exec(ctx)
	return err
}

func (s *Store) UserByEmail(ctx context.Context, email string) (*domain.User, error) {
	user := new(domain.User)
	err := s.db.NewSelect().Model(user).Where("email = ? COLLATE NOCASE", email).Scan(ctx)
	return user, err
}

func (s *Store) SaveSession(ctx context.Context, session *domain.Session) error {
	_, err := s.db.NewInsert().Model(session).Exec(ctx)
	return err
}

func (s *Store) SessionUser(ctx context.Context, id string, now time.Time) (*domain.Session, *domain.User, error) {
	session := new(domain.Session)
	if err := s.db.NewSelect().Model(session).Where("id = ?", id).Where("expires_at > ?", now).Scan(ctx); err != nil {
		return nil, nil, err
	}
	user := new(domain.User)
	if err := s.db.NewSelect().Model(user).Where("id = ?", session.UserID).Where("active = 1").Scan(ctx); err != nil {
		return nil, nil, err
	}
	return session, user, nil
}

func (s *Store) DeleteSession(ctx context.Context, id string) error {
	_, err := s.db.NewDelete().Model((*domain.Session)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}

func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	_, err := s.db.NewDelete().Model((*domain.Session)(nil)).Where("expires_at <= ?", now).Exec(ctx)
	return err
}

func (s *Store) TouchLogin(ctx context.Context, userID int64, at time.Time) error {
	_, err := s.db.NewUpdate().Model((*domain.User)(nil)).Set("last_login_at = ?", at).Set("updated_at = CURRENT_TIMESTAMP").Where("id = ?", userID).Exec(ctx)
	return err
}

func IsNotFound(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}
