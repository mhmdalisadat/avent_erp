package tafzili

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/modules/organization"
	"github.com/avent_erp/internal/platform/apperr"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/avent_erp/internal/platform/pgerr"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrForbidden       = apperr.Forbidden
	ErrCodeTaken       = apperr.New(apperr.CodeCodeTaken, http.StatusConflict, "tafzili code already exists", "کد تفصیلی تکراری است")
	ErrNestedCodeTaken = apperr.New(apperr.CodeDetailCodeTaken, http.StatusConflict, "tafzili code already exists under this ledger", "کد تفصیلی زیر این معین تکراری است")
	ErrInUse           = apperr.New(apperr.CodeTafziliInUse, http.StatusConflict, "tafzili has journal lines and cannot be deleted", "تفصیلی که سند خورده قابل حذف نیست")
)

type OrgGate interface {
	RequireMember(ctx context.Context, userID, orgID string) error
	RequireAdminister(ctx context.Context, userID, orgID string) error
}

type Service struct {
	q   *sqlc.Queries
	org OrgGate
}

func NewService(q *sqlc.Queries, org OrgGate) *Service {
	return &Service{q: q, org: org}
}

type CreateInput struct {
	Code string `json:"code" example:"1101"`
	Name string `json:"name" example:"صندوق اصلی"`
	// AccountID nests the تفصیلی under a معین in nested mode; omit for the floating catalog.
	AccountID *string `json:"account_id,omitempty" example:"11111111-1111-1111-1111-111111111111"`
}

type UpdateInput struct {
	Code     *string `json:"code,omitempty"`
	Name     *string `json:"name,omitempty"`
	IsActive *bool   `json:"is_active,omitempty"`
}

func (s *Service) Create(ctx context.Context, userID, orgID string, in CreateInput) (*Item, error) {
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	code := strings.TrimSpace(in.Code)
	name := strings.TrimSpace(in.Name)
	if code == "" || name == "" {
		return nil, ErrInvalidInput
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	owner := pgtype.UUID{}
	if in.AccountID != nil && strings.TrimSpace(*in.AccountID) != "" {
		ledger, err := s.requireNestedLedger(ctx, oid, strings.TrimSpace(*in.AccountID))
		if err != nil {
			return nil, err
		}
		owner = uuidToPg(ledger.ID)
	}
	row, err := s.q.CreateTafzili(ctx, sqlc.CreateTafziliParams{
		OrganizationID: oid,
		Code:           code,
		Name:           name,
		AccountID:      owner,
	})
	if err != nil {
		if pgerr.IsUniqueViolation(err) {
			if owner.Valid {
				return nil, ErrNestedCodeTaken
			}
			return nil, ErrCodeTaken
		}
		return nil, fmt.Errorf("create tafzili: %w", err)
	}
	out := mapItem(row)
	return &out, nil
}

func (s *Service) LedgerLinks(ctx context.Context, userID, orgID string) ([]LedgerLink, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	rows, err := s.q.ListLedgerTafziliPairsByOrg(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list ledger tafzili links: %w", err)
	}
	out := make([]LedgerLink, len(rows))
	for i, r := range rows {
		out[i] = LedgerLink{AccountID: r.AccountID.String(), TafziliID: r.TafziliID.String()}
	}
	return out, nil
}

func (s *Service) List(ctx context.Context, userID, orgID string) ([]Item, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	rows, err := s.q.ListTafziliByOrgID(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list tafzili: %w", err)
	}
	out := make([]Item, len(rows))
	for i, r := range rows {
		out[i] = mapItem(r)
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, userID, id string) (*Item, error) {
	row, err := s.getRow(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}
	out := mapItem(row)
	return &out, nil
}

func (s *Service) Update(ctx context.Context, userID, id string, in UpdateInput) (*Item, error) {
	row, err := s.getRow(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}
	name := row.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, ErrInvalidInput
		}
	}
	code := row.Code
	if in.Code != nil {
		code = strings.TrimSpace(*in.Code)
		if code == "" {
			return nil, ErrInvalidInput
		}
	}
	active := row.IsActive
	if in.IsActive != nil {
		active = *in.IsActive
	}
	if in.Code == nil && in.Name == nil && in.IsActive == nil {
		return nil, ErrInvalidInput
	}
	updated, err := s.q.UpdateTafzili(ctx, sqlc.UpdateTafziliParams{
		ID:       row.ID,
		Code:     code,
		Name:     name,
		IsActive: active,
	})
	if err != nil {
		if pgerr.IsUniqueViolation(err) {
			if row.AccountID.Valid {
				return nil, ErrNestedCodeTaken
			}
			return nil, ErrCodeTaken
		}
		return nil, fmt.Errorf("update tafzili: %w", err)
	}
	out := mapItem(updated)
	return &out, nil
}

func (s *Service) Delete(ctx context.Context, userID, id string) error {
	row, err := s.getRow(ctx, id)
	if err != nil {
		return err
	}
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, row.OrganizationID.String())); err != nil {
		return err
	}
	used, err := s.q.CountJournalLinesByTafzili(ctx, uuidToPg(row.ID))
	if err != nil {
		return fmt.Errorf("count journal lines: %w", err)
	}
	if used > 0 {
		return ErrInUse
	}
	n, err := s.q.DeleteTafzili(ctx, row.ID)
	if err != nil {
		if pgerr.IsForeignKeyViolation(err) {
			return ErrInUse
		}
		return fmt.Errorf("delete tafzili: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// RequireUsable batch-validates journal line تفصیلی: active, in the org, and
// allowed by the line's معین tafzili mode. Accounts themselves are validated by the caller.
func (s *Service) RequireUsable(ctx context.Context, orgID string, pairs []LinePair) error {
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return ErrNotActive
	}
	type pair struct{ account, tafzili uuid.UUID }
	parsed := make([]pair, 0, len(pairs))
	tafIDs := make([]uuid.UUID, 0, len(pairs))
	accIDs := make([]uuid.UUID, 0, len(pairs))
	for _, p := range pairs {
		tid, err := uuid.Parse(strings.TrimSpace(p.TafziliID))
		if err != nil {
			return ErrNotActive
		}
		aid, err := uuid.Parse(strings.TrimSpace(p.AccountID))
		if err != nil {
			return ErrNotAllowed
		}
		parsed = append(parsed, pair{account: aid, tafzili: tid})
		tafIDs = append(tafIDs, tid)
		accIDs = append(accIDs, aid)
	}
	if len(parsed) == 0 {
		return nil
	}

	tafRows, err := s.q.ListTafziliByIDs(ctx, sqlc.ListTafziliByIDsParams{OrganizationID: oid, Ids: tafIDs})
	if err != nil {
		return fmt.Errorf("list tafzili by ids: %w", err)
	}
	tafByID := make(map[uuid.UUID]sqlc.Tafzili, len(tafRows))
	for _, r := range tafRows {
		tafByID[r.ID] = r
	}
	accRows, err := s.q.ListAccountsByIDs(ctx, sqlc.ListAccountsByIDsParams{OrganizationID: oid, Ids: accIDs})
	if err != nil {
		return fmt.Errorf("list accounts by ids: %w", err)
	}
	accByID := make(map[uuid.UUID]sqlc.Account, len(accRows))
	for _, r := range accRows {
		accByID[r.ID] = r
	}

	for _, p := range parsed {
		t, ok := tafByID[p.tafzili]
		if !ok || t.OrganizationID != oid || !t.IsActive {
			return ErrNotActive
		}
		a, ok := accByID[p.account]
		if !ok {
			return ErrNotAllowed
		}
		if !AllowedOnLedger(pgUUIDString(t.AccountID), a.ID.String(), accounts.TafziliMode(a.TafziliMode)) {
			return ErrNotAllowed
		}
	}
	return nil
}

func (s *Service) requireNestedLedger(ctx context.Context, orgID uuid.UUID, accountID string) (sqlc.Account, error) {
	id, err := uuid.Parse(accountID)
	if err != nil {
		return sqlc.Account{}, ErrInvalidLedger
	}
	row, err := s.q.GetAccountByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Account{}, ErrInvalidLedger
		}
		return sqlc.Account{}, fmt.Errorf("get account: %w", err)
	}
	if row.OrganizationID != orgID || row.Level != string(accounts.LevelLedger) ||
		!row.IsActive || row.TafziliMode != string(accounts.TafziliNested) {
		return sqlc.Account{}, ErrInvalidLedger
	}
	return row, nil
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

func (s *Service) getRow(ctx context.Context, id string) (sqlc.Tafzili, error) {
	uid, err := uuid.Parse(id)
	if err != nil {
		return sqlc.Tafzili{}, ErrNotFound
	}
	row, err := s.q.GetTafziliByID(ctx, uid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Tafzili{}, ErrNotFound
		}
		return sqlc.Tafzili{}, fmt.Errorf("get tafzili: %w", err)
	}
	return row, nil
}

func pgUUIDString(id pgtype.UUID) *string {
	if !id.Valid {
		return nil
	}
	s := uuid.UUID(id.Bytes).String()
	return &s
}

func mapItem(row sqlc.Tafzili) Item {
	return Item{
		ID:             row.ID.String(),
		OrganizationID: row.OrganizationID.String(),
		AccountID:      pgUUIDString(row.AccountID),
		Code:           row.Code,
		Name:           row.Name,
		IsActive:       row.IsActive,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
}

func uuidToPg(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}
