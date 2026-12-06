package organization

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/avent_erp/internal/platform/apperr"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/avent_erp/internal/platform/pgerr"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidName   = apperr.New(apperr.CodeInvalidName, http.StatusBadRequest, "name is required", "نام سازمان الزامی است")
	ErrInvalidRole   = apperr.New(apperr.CodeInvalidRole, http.StatusBadRequest, "invalid role", "نقش نامعتبر است")
	ErrForbidden     = apperr.Forbidden
	ErrOrgNotFound   = apperr.New(apperr.CodeOrgNotFound, http.StatusNotFound, "organization not found", "سازمان یافت نشد")
	ErrAlreadyMember = apperr.New(apperr.CodeAlreadyMember, http.StatusConflict, "user already a member", "کاربر از قبل عضو این سازمان است")
	ErrInvalidUserID = apperr.New(apperr.CodeInvalidUserID, http.StatusBadRequest, "invalid user id", "شناسه کاربر نامعتبر است")
	ErrUserNotFound  = apperr.New(apperr.CodeUserNotFound, http.StatusNotFound, "user not found", "کاربر یافت نشد")
)

type Service struct {
	q    *sqlc.Queries
	pool *pgxpool.Pool
}

func NewService(q *sqlc.Queries, pool *pgxpool.Pool) *Service {
	return &Service{q: q, pool: pool}
}

type CreateOrgInput struct {
	Name string `json:"name" example:"فروشگاه اونت"`
}

type UpdateOrgInput struct {
	Name string `json:"name" example:"فروشگاه علی"`
}

type AddMemberInput struct {
	UserID string `json:"user_id" example:"11111111-1111-1111-1111-111111111111"`
	Role   Role   `json:"role" example:"member" enums:"admin,member"`
}

func (s *Service) Create(ctx context.Context, creatorUserID string, in CreateOrgInput) (*Organization, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, ErrInvalidName
	}
	uid, err := uuid.Parse(creatorUserID)
	if err != nil {
		return nil, ErrInvalidUserID
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	qtx := s.q.WithTx(tx)
	org, err := qtx.CreateOrganization(ctx, sqlc.CreateOrganizationParams{
		Name:            name,
		CreatedByUserID: uid,
	})
	if err != nil {
		return nil, fmt.Errorf("create organization: %w", err)
	}

	if _, err := qtx.CreateMembership(ctx, sqlc.CreateMembershipParams{
		UserID:         uid,
		OrganizationID: org.ID,
		Role:           string(RoleOwner),
	}); err != nil {
		return nil, fmt.Errorf("create owner membership: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	o := mapOrg(org)
	return &o, nil
}

func (s *Service) Get(ctx context.Context, userID, orgID string) (*Organization, error) {
	_, oid, err := s.requireMembership(ctx, userID, orgID)
	if err != nil {
		return nil, err
	}
	row, err := s.q.GetOrganizationByID(ctx, oid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrOrgNotFound
		}
		return nil, fmt.Errorf("get organization: %w", err)
	}
	o := mapOrg(row)
	return &o, nil
}

func (s *Service) Update(ctx context.Context, userID, orgID string, in UpdateOrgInput) (*Organization, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, ErrInvalidName
	}
	mem, oid, err := s.requireMembership(ctx, userID, orgID)
	if err != nil {
		return nil, err
	}
	if !CanAdminister(mem.Role) {
		return nil, ErrForbidden
	}
	row, err := s.q.UpdateOrganization(ctx, sqlc.UpdateOrganizationParams{
		ID:   oid,
		Name: name,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrOrgNotFound
		}
		return nil, fmt.Errorf("update organization: %w", err)
	}
	o := mapOrg(row)
	return &o, nil
}

func (s *Service) ListMine(ctx context.Context, userID string) ([]Organization, error) {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return nil, ErrInvalidUserID
	}
	rows, err := s.q.ListOrganizationsByUserID(ctx, uid)
	if err != nil {
		return nil, fmt.Errorf("list organizations: %w", err)
	}
	out := make([]Organization, len(rows))
	for i, r := range rows {
		out[i] = mapOrg(r)
	}
	return out, nil
}

func (s *Service) AddMember(ctx context.Context, actorUserID, orgID string, in AddMemberInput) (*Membership, error) {
	if !ValidRole(in.Role) || in.Role == RoleOwner {
		return nil, ErrInvalidRole
	}

	mem, oid, err := s.requireMembership(ctx, actorUserID, orgID)
	if err != nil {
		return nil, err
	}
	if !CanManageMembers(mem.Role) {
		return nil, ErrForbidden
	}

	newUID, err := uuid.Parse(in.UserID)
	if err != nil {
		return nil, ErrInvalidUserID
	}

	row, err := s.q.CreateMembership(ctx, sqlc.CreateMembershipParams{
		UserID:         newUID,
		OrganizationID: oid,
		Role:           string(in.Role),
	})
	if err != nil {
		switch {
		case pgerr.IsUniqueViolation(err):
			return nil, ErrAlreadyMember
		case pgerr.IsForeignKeyViolation(err):
			return nil, ErrUserNotFound
		default:
			return nil, fmt.Errorf("create membership: %w", err)
		}
	}
	m := mapMembership(row)
	return &m, nil
}

func (s *Service) ListMembers(ctx context.Context, userID, orgID string) ([]Membership, error) {
	_, oid, err := s.requireMembership(ctx, userID, orgID)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListMembershipsByOrgID(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list memberships: %w", err)
	}
	out := make([]Membership, len(rows))
	for i, r := range rows {
		out[i] = mapMembership(r)
	}
	return out, nil
}

func (s *Service) requireMembership(ctx context.Context, userID, orgID string) (Membership, uuid.UUID, error) {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return Membership{}, uuid.Nil, ErrForbidden
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return Membership{}, uuid.Nil, ErrForbidden
	}
	row, err := s.q.GetMembership(ctx, sqlc.GetMembershipParams{
		UserID:         uid,
		OrganizationID: oid,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Membership{}, uuid.Nil, ErrForbidden
		}
		return Membership{}, uuid.Nil, fmt.Errorf("get membership: %w", err)
	}
	return mapMembership(row), oid, nil
}

// RequireAdminister checks membership and owner/admin privileges for other modules.
func (s *Service) RequireAdminister(ctx context.Context, userID, orgID string) error {
	mem, _, err := s.requireMembership(ctx, userID, orgID)
	if err != nil {
		return err
	}
	if !CanAdminister(mem.Role) {
		return ErrForbidden
	}
	return nil
}

// RequireManageFiscalYear checks membership and fiscal permission for other modules.
func (s *Service) RequireManageFiscalYear(ctx context.Context, userID, orgID string) error {
	return s.RequireAdminister(ctx, userID, orgID)
}

// RequireMember checks that the user belongs to the organization.
func (s *Service) RequireMember(ctx context.Context, userID, orgID string) error {
	_, _, err := s.requireMembership(ctx, userID, orgID)
	return err
}

func mapOrg(row sqlc.Organization) Organization {
	return Organization{
		ID:              row.ID.String(),
		Name:            row.Name,
		CreatedByUserID: row.CreatedByUserID.String(),
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}
}

func mapMembership(row sqlc.Membership) Membership {
	return Membership{
		ID:             row.ID.String(),
		UserID:         row.UserID.String(),
		OrganizationID: row.OrganizationID.String(),
		Role:           Role(row.Role),
		IsActive:       row.IsActive,
		CreatedAt:      row.CreatedAt,
	}
}
