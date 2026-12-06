package identity

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/avent_erp/internal/platform/apperr"
	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/avent_erp/internal/platform/pgerr"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidInput       = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "invalid phone or password", "شماره تماس یا رمز عبور نامعتبر است")
	ErrInvalidCredentials = apperr.New(apperr.CodeInvalidCredentials, http.StatusUnauthorized, "invalid credentials", "نام کاربری یا رمز عبور اشتباه است")
	ErrPhoneTaken         = apperr.New(apperr.CodePhoneTaken, http.StatusConflict, "phone already registered", "این شماره قبلاً ثبت شده است")
	ErrUserNotFound       = apperr.New(apperr.CodeUserNotFound, http.StatusNotFound, "user not found", "کاربر یافت نشد")
)

type Service struct {
	q  *sqlc.Queries
	tm *auth.TokenManager
}

func NewService(q *sqlc.Queries, tm *auth.TokenManager) *Service {
	return &Service{q: q, tm: tm}
}

type RegisterInput struct {
	Phone    string `json:"phone" example:"09121234567"`
	Password string `json:"password" example:"password123"`
	FullName string `json:"full_name" example:"علی رضایی"`
}

type LoginInput struct {
	Phone    string `json:"phone" example:"09121234567"`
	Password string `json:"password" example:"password123"`
}

type AuthResult struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (*AuthResult, error) {
	phone, ok := normalizePhone(in.Phone)
	if !ok || len(in.Password) < 8 {
		return nil, ErrInvalidInput
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	row, err := s.q.CreateUser(ctx, sqlc.CreateUserParams{
		Phone:        phone,
		PasswordHash: string(hash),
		FullName:     strings.TrimSpace(in.FullName),
	})
	if err != nil {
		if pgerr.IsUniqueViolation(err) {
			return nil, ErrPhoneTaken
		}
		return nil, fmt.Errorf("create user: %w", err)
	}

	return s.issueAuth(row)
}

func (s *Service) Login(ctx context.Context, in LoginInput) (*AuthResult, error) {
	phone, ok := normalizePhone(in.Phone)
	if !ok {
		return nil, ErrInvalidCredentials
	}

	row, err := s.q.GetUserByPhone(ctx, phone)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("get user: %w", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(row.PasswordHash), []byte(in.Password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	return s.issueAuth(row)
}

func (s *Service) Me(ctx context.Context, userID string) (*User, error) {
	id, err := uuid.Parse(userID)
	if err != nil {
		return nil, ErrUserNotFound
	}
	row, err := s.q.GetUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("get user: %w", err)
	}
	u := mapUser(row)
	return &u, nil
}

func (s *Service) issueAuth(row sqlc.User) (*AuthResult, error) {
	token, err := s.tm.Issue(row.ID.String(), row.Phone)
	if err != nil {
		return nil, fmt.Errorf("issue token: %w", err)
	}
	return &AuthResult{Token: token, User: mapUser(row)}, nil
}

func mapUser(row sqlc.User) User {
	return User{
		ID:        row.ID.String(),
		Phone:     row.Phone,
		FullName:  row.FullName,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

// normalizePhone keeps digits only and canonicalizes common Iranian mobile forms
// (98912… / 912… → 0912…). Accepts 10..15 digit international numbers.
func normalizePhone(raw string) (string, bool) {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if d, ok := toASCIIDigit(r); ok {
			b.WriteByte(d)
		}
	}
	phone := b.String()

	switch {
	case strings.HasPrefix(phone, "98") && len(phone) == 12:
		phone = "0" + phone[2:]
	case len(phone) == 10 && phone[0] == '9':
		phone = "0" + phone
	}

	if len(phone) < 10 || len(phone) > 15 {
		return "", false
	}
	return phone, true
}

func toASCIIDigit(r rune) (byte, bool) {
	switch {
	case r >= '0' && r <= '9':
		return byte(r), true
	case r >= '۰' && r <= '۹': // Persian
		return byte('0' + (r - '۰')), true
	case r >= '٠' && r <= '٩': // Arabic-Indic
		return byte('0' + (r - '٠')), true
	default:
		return 0, false
	}
}
