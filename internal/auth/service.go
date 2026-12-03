package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const SessionLifetime = 12 * time.Hour

var usernamePattern = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)

type Service struct {
	repo      Repository
	dummyHash []byte
}

func NewService(repo Repository) *Service {
	hash, err := bcrypt.GenerateFromPassword([]byte("dummy-password-never-used-to-login"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return &Service{repo: repo, dummyHash: hash}
}
func validatePassword(password string) error {
	if !utf8.ValidString(password) || utf8.RuneCountInString(password) < 15 || len(password) > 72 {
		return &ValidationError{"Use at least 15 characters and at most 72 UTF-8 bytes for your password."}
	}
	return nil
}
func (s *Service) Register(ctx context.Context, req RegisterRequest) (*User, error) {
	req.Username = strings.ToLower(strings.TrimSpace(req.Username))
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if !usernamePattern.MatchString(req.Username) {
		return nil, &ValidationError{"Username must be 3–32 letters, numbers, or underscores."}
	}
	address, err := mail.ParseAddress(req.Email)
	if err != nil || address.Address != req.Email || len(req.Email) > 254 {
		return nil, &ValidationError{"Enter a valid email address."}
	}
	if err = validatePassword(req.Password); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	u := &User{Username: req.Username, Email: req.Email, PasswordHash: string(hash), Role: "customer"}
	if err = s.repo.Create(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}
func (s *Service) Login(ctx context.Context, req LoginRequest) (*User, string, error) {
	identifier := strings.ToLower(strings.TrimSpace(req.Identifier))
	if identifier == "" || len(identifier) > 254 || len(req.Password) > 72 || req.Password == "" {
		return nil, "", ErrInvalidCredentials
	}
	u, err := s.repo.GetByIdentifier(ctx, identifier)
	if errors.Is(err, ErrUserNotFound) {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(req.Password))
		return nil, "", ErrInvalidCredentials
	}
	if err != nil {
		return nil, "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)) != nil {
		return nil, "", ErrInvalidCredentials
	}
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		return nil, "", err
	}
	token := hex.EncodeToString(raw)
	// Lock and recheck the verified password hash so a concurrent password change
	// cannot issue a new session using the old credential.
	if err = s.repo.CreateSession(ctx, u.ID, u.PasswordHash, hashToken(token), time.Now().Add(SessionLifetime)); err != nil {
		return nil, "", err
	}
	return u, token, nil
}
func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
func (s *Service) Authenticate(ctx context.Context, token string) (*User, error) {
	if len(token) != 64 {
		return nil, ErrUnauthorized
	}
	if _, err := hex.DecodeString(token); err != nil {
		return nil, ErrUnauthorized
	}
	return s.repo.GetSessionUser(ctx, hashToken(token), time.Now())
}
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.repo.DeleteSession(ctx, hashToken(token))
}
func (s *Service) ChangePassword(ctx context.Context, u *User, req ChangePasswordRequest) error {
	if len(req.CurrentPassword) > 72 || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.CurrentPassword)) != nil {
		return ErrInvalidCredentials
	}
	if err := validatePassword(req.NewPassword); err != nil {
		return err
	}
	if req.CurrentPassword == req.NewPassword {
		return ErrPasswordUnchanged
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.repo.ChangePassword(ctx, u.ID, u.PasswordHash, string(hash))
}
