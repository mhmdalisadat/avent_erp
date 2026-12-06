package fiscal

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/avent_erp/internal/modules/organization"
	"github.com/avent_erp/internal/platform/apperr"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/avent_erp/internal/platform/pgerr"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrInvalidInput     = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "invalid fiscal year input", "اطلاعات سال مالی نامعتبر است")
	ErrNotFound         = apperr.New(apperr.CodeFiscalNotFound, http.StatusNotFound, "fiscal year not found", "سال مالی یافت نشد")
	ErrForbidden        = apperr.Forbidden
	ErrAlreadyOpenYear  = apperr.New(apperr.CodeAlreadyOpenYear, http.StatusConflict, "organization already has an open fiscal year", "این سازمان از قبل یک سال مالی باز دارد")
	ErrCannotTransition = apperr.New(apperr.CodeInvalidTransition, http.StatusConflict, "invalid status transition", "تغییر وضعیت سال مالی مجاز نیست")
	ErrFiscalNotOpen    = apperr.New(apperr.CodeFiscalNotOpen, http.StatusBadRequest, "fiscal year is not open", "سال مالی باز نیست")
	ErrDateOutOfRange   = apperr.New(apperr.CodeDateOutOfRange, http.StatusBadRequest, "entry date outside fiscal year", "تاریخ سند خارج از بازه سال مالی است")
)

// OrgGate is the authorization port used by fiscal against organization membership.
type OrgGate interface {
	RequireManageFiscalYear(ctx context.Context, userID, orgID string) error
	RequireMember(ctx context.Context, userID, orgID string) error
}

type Service struct {
	q   *sqlc.Queries
	org OrgGate
}

func NewService(q *sqlc.Queries, org OrgGate) *Service {
	return &Service{q: q, org: org}
}

type CreateInput struct {
	Name      string `json:"name" example:"1405"`
	StartDate string `json:"start_date" example:"2026-03-21"`
	EndDate   string `json:"end_date" example:"2027-03-20"`
}

type UpdateInput struct {
	Name      string `json:"name" example:"1405"`
	StartDate string `json:"start_date" example:"2026-03-21"`
	EndDate   string `json:"end_date" example:"2027-03-20"`
}

func (s *Service) Create(ctx context.Context, userID, orgID string, in CreateInput) (*FiscalYear, error) {
	if err := s.mapOrgErr(s.org.RequireManageFiscalYear(ctx, userID, orgID)); err != nil {
		return nil, err
	}

	name := strings.TrimSpace(in.Name)
	start, err1 := ParseDate(strings.TrimSpace(in.StartDate))
	end, err2 := ParseDate(strings.TrimSpace(in.EndDate))
	if name == "" || err1 != nil || err2 != nil {
		return nil, ErrInvalidInput
	}

	fy := FiscalYear{StartDate: start, EndDate: end}
	if err := fy.ValidateDates(); err != nil {
		return nil, err
	}

	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}

	if err := s.ensureNoOverlap(ctx, oid, start, end, uuid.Nil); err != nil {
		return nil, err
	}

	row, err := s.q.CreateFiscalYear(ctx, sqlc.CreateFiscalYearParams{
		OrganizationID: oid,
		Name:           name,
		StartDate:      start.Time,
		EndDate:        end.Time,
	})
	if err != nil {
		if pgerr.IsUniqueViolation(err) {
			return nil, ErrDateOverlap
		}
		return nil, fmt.Errorf("create fiscal year: %w", err)
	}
	out := mapFY(row)
	return &out, nil
}

func (s *Service) Update(ctx context.Context, userID, fyID string, in UpdateInput) (*FiscalYear, error) {
	row, err := s.getRow(ctx, fyID)
	if err != nil {
		return nil, err
	}
	if err := s.mapOrgErr(s.org.RequireManageFiscalYear(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}

	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, ErrInvalidInput
	}

	start := NewDate(row.StartDate)
	end := NewDate(row.EndDate)
	datesChanged := false

	startRaw := strings.TrimSpace(in.StartDate)
	endRaw := strings.TrimSpace(in.EndDate)
	if startRaw != "" || endRaw != "" {
		if row.Status != string(StatusDraft) {
			return nil, ErrNotEditable
		}
		if startRaw == "" || endRaw == "" {
			return nil, ErrInvalidInput
		}
		parsedStart, err1 := ParseDate(startRaw)
		parsedEnd, err2 := ParseDate(endRaw)
		if err1 != nil || err2 != nil {
			return nil, ErrInvalidInput
		}
		start, end = parsedStart, parsedEnd
		datesChanged = true
	}

	fy := FiscalYear{StartDate: start, EndDate: end}
	if err := fy.ValidateDates(); err != nil {
		return nil, err
	}

	if datesChanged {
		if err := s.ensureNoOverlap(ctx, row.OrganizationID, start, end, row.ID); err != nil {
			return nil, err
		}
	}

	updated, err := s.q.UpdateFiscalYear(ctx, sqlc.UpdateFiscalYearParams{
		ID:        row.ID,
		Name:      name,
		StartDate: start.Time,
		EndDate:   end.Time,
	})
	if err != nil {
		if pgerr.IsUniqueViolation(err) {
			return nil, ErrDateOverlap
		}
		return nil, fmt.Errorf("update fiscal year: %w", err)
	}
	out := mapFY(updated)
	return &out, nil
}

func (s *Service) List(ctx context.Context, userID, orgID string) ([]FiscalYear, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	rows, err := s.q.ListFiscalYearsByOrgID(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list fiscal years: %w", err)
	}
	out := make([]FiscalYear, len(rows))
	for i, r := range rows {
		out[i] = mapFY(r)
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, userID, fyID string) (*FiscalYear, error) {
	row, err := s.getRow(ctx, fyID)
	if err != nil {
		return nil, err
	}
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}
	out := mapFY(row)
	return &out, nil
}

func (s *Service) Open(ctx context.Context, userID, fyID string) (*FiscalYear, error) {
	row, err := s.getRow(ctx, fyID)
	if err != nil {
		return nil, err
	}
	if err := s.mapOrgErr(s.org.RequireManageFiscalYear(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}

	fy := mapFY(row)
	if err := fy.CanOpen(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCannotTransition, err)
	}

	// Partial unique index enforces one open year per org; race-safe without a pre-check.
	updated, err := s.q.OpenFiscalYear(ctx, row.ID)
	if err != nil {
		switch {
		case pgerr.IsUniqueViolation(err):
			return nil, ErrAlreadyOpenYear
		case errors.Is(err, pgx.ErrNoRows):
			return nil, ErrCannotTransition
		default:
			return nil, fmt.Errorf("open fiscal year: %w", err)
		}
	}
	out := mapFY(updated)
	return &out, nil
}

func (s *Service) Close(ctx context.Context, userID, fyID string) (*FiscalYear, error) {
	row, err := s.getRow(ctx, fyID)
	if err != nil {
		return nil, err
	}
	if err := s.mapOrgErr(s.org.RequireManageFiscalYear(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}

	fy := mapFY(row)
	if err := fy.CanClose(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCannotTransition, err)
	}

	updated, err := s.q.CloseFiscalYear(ctx, row.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrCannotTransition
		}
		return nil, fmt.Errorf("close fiscal year: %w", err)
	}
	out := mapFY(updated)
	return &out, nil
}

func (s *Service) mapOrgErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, organization.ErrForbidden) {
		return ErrForbidden
	}
	return err
}

// RequireInOrg ensures the fiscal year exists and belongs to the organization.
func (s *Service) RequireInOrg(ctx context.Context, orgID, fiscalYearID string) error {
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return ErrNotFound
	}
	row, err := s.getRow(ctx, fiscalYearID)
	if err != nil {
		return err
	}
	if row.OrganizationID != oid {
		return ErrNotFound
	}
	return nil
}

// RequireOpenForEntry ensures FY belongs to org, is open, and entryDate is in range (inclusive).
func (s *Service) RequireOpenForEntry(ctx context.Context, orgID, fiscalYearID string, entryDate time.Time) error {
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return ErrNotFound
	}
	row, err := s.getRow(ctx, fiscalYearID)
	if err != nil {
		return err
	}
	if row.OrganizationID != oid {
		return ErrNotFound
	}
	if row.Status != string(StatusOpen) {
		return ErrFiscalNotOpen
	}
	d := NewDate(entryDate)
	start := NewDate(row.StartDate)
	end := NewDate(row.EndDate)
	if d.Before(start.Time) || d.After(end.Time) {
		return ErrDateOutOfRange
	}
	return nil
}

func (s *Service) getRow(ctx context.Context, fyID string) (sqlc.FiscalYear, error) {
	id, err := uuid.Parse(fyID)
	if err != nil {
		return sqlc.FiscalYear{}, ErrNotFound
	}
	row, err := s.q.GetFiscalYearByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.FiscalYear{}, ErrNotFound
		}
		return sqlc.FiscalYear{}, fmt.Errorf("get fiscal year: %w", err)
	}
	return row, nil
}

func (s *Service) ensureNoOverlap(ctx context.Context, orgID uuid.UUID, start, end Date, excludeID uuid.UUID) error {
	n, err := s.q.CountOverlappingFiscalYears(ctx, sqlc.CountOverlappingFiscalYearsParams{
		OrganizationID: orgID,
		RangeStart:     start.Time,
		RangeEnd:       end.Time,
		ExcludeID:      excludeID,
	})
	if err != nil {
		return fmt.Errorf("check fiscal year overlap: %w", err)
	}
	if n > 0 {
		return ErrDateOverlap
	}
	return nil
}

func mapFY(row sqlc.FiscalYear) FiscalYear {
	return FiscalYear{
		ID:             row.ID.String(),
		OrganizationID: row.OrganizationID.String(),
		Name:           row.Name,
		StartDate:      NewDate(row.StartDate),
		EndDate:        NewDate(row.EndDate),
		Status:         Status(row.Status),
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
}
