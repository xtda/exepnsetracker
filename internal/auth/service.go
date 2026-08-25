package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/andrew/dulcecontrol/internal/domain"
	"github.com/andrew/dulcecontrol/internal/repository"
	"golang.org/x/crypto/argon2"
)

type Service struct {
	store  *repository.Store
	expiry time.Duration
}

type LoginResult struct {
	User      *domain.User
	Token     string
	CSRFToken string
	ExpiresAt time.Time
}

func New(store *repository.Store, expiry time.Duration) *Service {
	return &Service{store: store, expiry: expiry}
}

func (s *Service) NeedsSetup(ctx context.Context) (bool, error) {
	count, err := s.store.UserCount(ctx)
	return count == 0, err
}

func (s *Service) Setup(ctx context.Context, name, email, password string) (*LoginResult, error) {
	needs, err := s.NeedsSetup(ctx)
	if err != nil {
		return nil, err
	}
	if !needs {
		return nil, fmt.Errorf("setup is already complete")
	}
	if strings.TrimSpace(name) == "" || !strings.Contains(email, "@") || len(password) < 10 {
		return nil, fmt.Errorf("name, valid email, and a password of at least 10 characters are required")
	}
	hash, err := hashPassword(password)
	if err != nil {
		return nil, err
	}
	user := &domain.User{Name: strings.TrimSpace(name), Email: strings.ToLower(strings.TrimSpace(email)), PasswordHash: hash, Locale: "es", Active: true}
	if err := s.store.CreateUser(ctx, user); err != nil {
		return nil, err
	}
	return s.createSession(ctx, user)
}

func (s *Service) Login(ctx context.Context, email, password string) (*LoginResult, error) {
	user, err := s.store.UserByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil || !user.Active || !verifyPassword(password, user.PasswordHash) {
		return nil, fmt.Errorf("invalid email or password")
	}
	_ = s.store.TouchLogin(ctx, user.ID, time.Now())
	return s.createSession(ctx, user)
}

func (s *Service) createSession(ctx context.Context, user *domain.User) (*LoginResult, error) {
	token, err := randomToken(32)
	if err != nil {
		return nil, err
	}
	csrf, err := randomToken(24)
	if err != nil {
		return nil, err
	}
	expires := time.Now().Add(s.expiry)
	session := &domain.Session{ID: tokenHash(token), UserID: user.ID, CSRFToken: csrf, ExpiresAt: expires}
	if err := s.store.SaveSession(ctx, session); err != nil {
		return nil, err
	}
	return &LoginResult{User: user, Token: token, CSRFToken: csrf, ExpiresAt: expires}, nil
}

func (s *Service) Authenticate(ctx context.Context, rawToken string) (*domain.Session, *domain.User, error) {
	if rawToken == "" {
		return nil, nil, fmt.Errorf("missing session")
	}
	return s.store.SessionUser(ctx, tokenHash(rawToken), time.Now())
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	return s.store.DeleteSession(ctx, tokenHash(rawToken))
}

func tokenHash(token string) string {
	hash := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(hash[:])
}

func randomToken(size int) (string, error) {
	buffer := make([]byte, size)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32)
	return fmt.Sprintf("$argon2id$v=19$m=65536,t=3,p=2$%s$%s", base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(hash)), nil
}

func verifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var memory uint32
	var iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	actual := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}
