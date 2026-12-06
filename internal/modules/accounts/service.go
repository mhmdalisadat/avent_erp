package accounts

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/avent_erp/internal/modules/organization"
	"github.com/avent_erp/internal/platform/apperr"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/avent_erp/internal/platform/pgerr"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrForbidden         = apperr.Forbidden
	ErrNotFound          = apperr.New(apperr.CodeAccountNotFound, http.StatusNotFound, "account not found", "حساب یافت نشد")
	ErrCodeTaken         = apperr.New(apperr.CodeCodeTaken, http.StatusConflict, "control account code already exists", "کد حساب کل تکراری است")
	ErrLedgerCodeTaken   = apperr.New(apperr.CodeLedgerCodeTaken, http.StatusConflict, "ledger account code already exists under this control account", "کد معین زیر این حساب کل تکراری است")
	ErrHasChildren       = apperr.New(apperr.CodeHasChildren, http.StatusConflict, "account has active children", "حساب دارای زیرمجموعه است")
	ErrNotPostable       = apperr.New(apperr.CodeNotPostable, http.StatusBadRequest, "account is not postable", "حساب قابل ثبت سند نیست")
	ErrInUse             = apperr.New(apperr.CodeAccountInUse, http.StatusConflict, "account has journal lines and cannot be deleted", "حسابی که سند خورده قابل حذف نیست")
	ErrHasNestedTafzili  = apperr.New(apperr.CodeHasChildren, http.StatusConflict, "ledger has nested tafzili", "معین دارای تفصیلی زیرمجموعه است")
	ErrTafziliModeLocked = apperr.New(apperr.CodeTafziliModeLocked, http.StatusConflict,
		"tafzili mode cannot change: ledger has nested tafzili or journal lines with tafzili",
		"نوع تفصیلی این معین قابل تغییر نیست؛ تفصیلی زیرمجموعه دارد یا با تفصیلی سند خورده است")
)

// OrgGate is the authorization port against organization membership.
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
	Code string `json:"code" example:"1100"`
	Name string `json:"name" example:"صندوق"`
	// AccountType may be omitted when CustomTypeID is set; it then takes the custom type's base.
	AccountType  AccountType `json:"account_type" example:"asset" enums:"asset,liability,equity,revenue,expense,memorandum"`
	Level        Level       `json:"level" example:"ledger" enums:"group,ledger"`
	ParentID     *string     `json:"parent_id,omitempty" example:"11111111-1111-1111-1111-111111111111"`
	TafziliMode  TafziliMode `json:"tafzili_mode,omitempty" example:"floating" enums:"floating,nested"`
	CustomTypeID *string     `json:"custom_type_id,omitempty" example:"22222222-2222-2222-2222-222222222222"`
}

type UpdateInput struct {
	Code        *string      `json:"code,omitempty" example:"1101"`
	Name        *string      `json:"name,omitempty" example:"صندوق فروشگاه"`
	IsActive    *bool        `json:"is_active,omitempty" example:"true"`
	TafziliMode *TafziliMode `json:"tafzili_mode,omitempty" example:"nested" enums:"floating,nested"`
	// CustomTypeID "" clears the custom type; its base must equal the account's type.
	CustomTypeID *string `json:"custom_type_id,omitempty" example:"22222222-2222-2222-2222-222222222222"`
}

func (s *Service) Create(ctx context.Context, userID, orgID string, in CreateInput) (*Account, error) {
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

	var parent *Account
	parentUUID := pgtype.UUID{}
	if in.ParentID != nil && strings.TrimSpace(*in.ParentID) != "" {
		p, err := s.getRow(ctx, strings.TrimSpace(*in.ParentID))
		if err != nil {
			return nil, ErrInvalidParent
		}
		if p.OrganizationID != oid {
			return nil, ErrInvalidParent
		}
		mapped := mapAccount(p)
		parent = &mapped
		parentUUID = uuidToPg(p.ID)
	}

	customType := pgtype.UUID{}
	if in.CustomTypeID != nil && strings.TrimSpace(*in.CustomTypeID) != "" {
		ct, err := s.customTypeInOrg(ctx, *in.CustomTypeID, oid)
		if err != nil {
			return nil, err
		}
		base := AccountType(ct.BaseType)
		if in.AccountType == "" {
			in.AccountType = base
		}
		if in.AccountType != base || (parent != nil && parent.AccountType != base) {
			return nil, ErrCustomTypeMismatch
		}
		customType = uuidToPg(ct.ID)
	}
	// A معین under a custom-group کل belongs to that same group.
	if parent != nil && parent.AccountType == TypeCustom && parent.CustomTypeID != nil {
		if !customType.Valid {
			in.AccountType = TypeCustom
			pid, _ := uuid.Parse(*parent.CustomTypeID)
			customType = uuidToPg(pid)
		} else if uuid.UUID(customType.Bytes).String() != *parent.CustomTypeID {
			return nil, ErrCustomGroupLocked
		}
	}
	if in.AccountType == TypeCustom && !customType.Valid {
		return nil, ErrInvalidType
	}

	if err := ValidateHierarchy(in.Level, in.AccountType, parent); err != nil {
		return nil, err
	}
	mode, err := ResolveTafziliMode(in.Level, in.TafziliMode)
	if err != nil {
		return nil, err
	}

	if in.Level == LevelLedger {
		siblings, err := s.q.ListLedgerCodesByParent(ctx, parentUUID)
		if err != nil {
			return nil, fmt.Errorf("list ledger codes: %w", err)
		}
		segment := LedgerSegment(parent.Code, code)
		for _, c := range siblings {
			if LedgerSegment(parent.Code, c) == segment {
				return nil, ErrLedgerCodeTaken
			}
		}
	}

	row, err := s.q.CreateAccount(ctx, sqlc.CreateAccountParams{
		OrganizationID: oid,
		ParentID:       parentUUID,
		Code:           code,
		Name:           name,
		AccountType:    string(in.AccountType),
		Level:          string(in.Level),
		IsPostable:     IsPostableLevel(in.Level),
		TafziliMode:    string(mode),
		CustomTypeID:   customType,
	})
	if err != nil {
		if pgerr.IsUniqueViolation(err) {
			if in.Level == LevelLedger {
				return nil, ErrLedgerCodeTaken
			}
			return nil, ErrCodeTaken
		}
		if pgerr.IsForeignKeyViolation(err) && customType.Valid {
			return nil, ErrCustomTypeMismatch
		}
		return nil, fmt.Errorf("create account: %w", err)
	}
	out := mapAccount(row)
	return &out, nil
}

func (s *Service) List(ctx context.Context, userID, orgID string) ([]Account, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	rows, err := s.q.ListAccountsByOrgID(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	out := make([]Account, len(rows))
	for i, r := range rows {
		out[i] = mapAccount(r)
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, userID, accountID string) (*Account, error) {
	row, err := s.getRow(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}
	out := mapAccount(row)
	return &out, nil
}

func (s *Service) Update(ctx context.Context, userID, accountID string, in UpdateInput) (*Account, error) {
	row, err := s.getRow(ctx, accountID)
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
		if code != row.Code && Level(row.Level) == LevelLedger {
			if err := s.requireLedgerCodeFree(ctx, row, code); err != nil {
				return nil, err
			}
		}
	}

	active := row.IsActive
	if in.IsActive != nil {
		active = *in.IsActive
		if !active && row.IsActive {
			n, err := s.q.CountActiveChildren(ctx, uuidToPg(row.ID))
			if err != nil {
				return nil, fmt.Errorf("count children: %w", err)
			}
			if n > 0 {
				return nil, ErrHasChildren
			}
		}
	}

	mode := TafziliMode(row.TafziliMode)
	if in.TafziliMode != nil && *in.TafziliMode != mode {
		next, err := ResolveTafziliMode(Level(row.Level), *in.TafziliMode)
		if err != nil {
			return nil, err
		}
		if err := s.requireTafziliModeChangeable(ctx, row.ID); err != nil {
			return nil, err
		}
		mode = next
	}

	customType := row.CustomTypeID
	if in.CustomTypeID != nil && AccountType(row.AccountType) == TypeCustom {
		if raw := strings.TrimSpace(*in.CustomTypeID); !row.CustomTypeID.Valid || raw != uuid.UUID(row.CustomTypeID.Bytes).String() {
			return nil, ErrCustomGroupLocked
		}
	} else if in.CustomTypeID != nil {
		if raw := strings.TrimSpace(*in.CustomTypeID); raw == "" {
			customType = pgtype.UUID{}
		} else {
			ct, err := s.customTypeInOrg(ctx, raw, row.OrganizationID)
			if err != nil {
				return nil, err
			}
			if ct.BaseType != row.AccountType {
				return nil, ErrCustomTypeMismatch
			}
			customType = uuidToPg(ct.ID)
		}
	}

	if in.Code == nil && in.Name == nil && in.IsActive == nil && in.TafziliMode == nil && in.CustomTypeID == nil {
		return nil, ErrInvalidInput
	}

	updated, err := s.q.UpdateAccount(ctx, sqlc.UpdateAccountParams{
		ID:           row.ID,
		Code:         code,
		Name:         name,
		IsActive:     active,
		TafziliMode:  string(mode),
		CustomTypeID: customType,
	})
	if err != nil {
		if pgerr.IsUniqueViolation(err) {
			if Level(row.Level) == LevelLedger {
				return nil, ErrLedgerCodeTaken
			}
			return nil, ErrCodeTaken
		}
		if pgerr.IsForeignKeyViolation(err) && customType.Valid {
			return nil, ErrCustomTypeMismatch
		}
		return nil, fmt.Errorf("update account: %w", err)
	}
	out := mapAccount(updated)
	return &out, nil
}

// Delete permanently removes an account that has no children and no journal lines.
func (s *Service) Delete(ctx context.Context, userID, accountID string) error {
	row, err := s.getRow(ctx, accountID)
	if err != nil {
		return err
	}
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, row.OrganizationID.String())); err != nil {
		return err
	}

	children, err := s.q.CountChildrenByAccount(ctx, uuidToPg(row.ID))
	if err != nil {
		return fmt.Errorf("count children: %w", err)
	}
	if children > 0 {
		return ErrHasChildren
	}

	nested, err := s.q.CountNestedTafziliByAccount(ctx, uuidToPg(row.ID))
	if err != nil {
		return fmt.Errorf("count nested tafzili: %w", err)
	}
	if nested > 0 {
		return ErrHasNestedTafzili
	}

	used, err := s.q.CountJournalLinesByAccount(ctx, row.ID)
	if err != nil {
		return fmt.Errorf("count journal lines: %w", err)
	}
	if used > 0 {
		return ErrInUse
	}

	n, err := s.q.DeleteAccount(ctx, row.ID)
	if err != nil {
		if pgerr.IsForeignKeyViolation(err) {
			return ErrInUse
		}
		return fmt.Errorf("delete account: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// RequirePostable ensures the account belongs to org, is active, and accepts journal lines.
func (s *Service) RequirePostable(ctx context.Context, orgID, accountID string) error {
	return s.RequirePostableMany(ctx, orgID, []string{accountID})
}

// RequirePostableMany batch-validates postable accounts (one query).
func (s *Service) RequirePostableMany(ctx context.Context, orgID string, accountIDs []string) error {
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return ErrNotPostable
	}
	ids := make([]uuid.UUID, 0, len(accountIDs))
	seen := make(map[uuid.UUID]struct{}, len(accountIDs))
	for _, raw := range accountIDs {
		id, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			return ErrNotPostable
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return ErrNotPostable
	}

	rows, err := s.q.ListAccountsByIDs(ctx, sqlc.ListAccountsByIDsParams{
		OrganizationID: oid,
		Ids:            ids,
	})
	if err != nil {
		return fmt.Errorf("list accounts by ids: %w", err)
	}
	byID := make(map[uuid.UUID]sqlc.Account, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	for _, id := range ids {
		row, ok := byID[id]
		if !ok || row.OrganizationID != oid || !row.IsActive || !row.IsPostable {
			return ErrNotPostable
		}
	}
	return nil
}

// requireTafziliModeChangeable: switching modes would orphan nested تفصیلی or
// invalidate تفصیلی already posted against this معین.
// requireLedgerCodeFree rejects a معین code whose segment is already used by a sibling under the same کل.
func (s *Service) requireLedgerCodeFree(ctx context.Context, row sqlc.Account, code string) error {
	if !row.ParentID.Valid {
		return nil
	}
	parent, err := s.q.GetAccountByID(ctx, uuid.UUID(row.ParentID.Bytes))
	if err != nil {
		return fmt.Errorf("get parent: %w", err)
	}
	siblings, err := s.q.ListLedgerCodesByParent(ctx, row.ParentID)
	if err != nil {
		return fmt.Errorf("list ledger codes: %w", err)
	}
	segment := LedgerSegment(parent.Code, code)
	own := LedgerSegment(parent.Code, row.Code)
	taken := 0
	for _, c := range siblings {
		if LedgerSegment(parent.Code, c) == segment {
			taken++
		}
	}
	if segment == own {
		taken--
	}
	if taken > 0 {
		return ErrLedgerCodeTaken
	}
	return nil
}

func (s *Service) requireTafziliModeChangeable(ctx context.Context, accountID uuid.UUID) error {
	nested, err := s.q.CountNestedTafziliByAccount(ctx, uuidToPg(accountID))
	if err != nil {
		return fmt.Errorf("count nested tafzili: %w", err)
	}
	posted, err := s.q.CountTafziliLinesByAccount(ctx, accountID)
	if err != nil {
		return fmt.Errorf("count tafzili lines: %w", err)
	}
	if nested > 0 || posted > 0 {
		return ErrTafziliModeLocked
	}
	return nil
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

func (s *Service) getRow(ctx context.Context, accountID string) (sqlc.Account, error) {
	id, err := uuid.Parse(accountID)
	if err != nil {
		return sqlc.Account{}, ErrNotFound
	}
	row, err := s.q.GetAccountByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Account{}, ErrNotFound
		}
		return sqlc.Account{}, fmt.Errorf("get account: %w", err)
	}
	return row, nil
}

func mapAccount(row sqlc.Account) Account {
	a := Account{
		ID:             row.ID.String(),
		OrganizationID: row.OrganizationID.String(),
		Code:           row.Code,
		Name:           row.Name,
		AccountType:    AccountType(row.AccountType),
		Level:          Level(row.Level),
		TafziliMode:    TafziliMode(row.TafziliMode),
		IsPostable:     row.IsPostable,
		IsActive:       row.IsActive,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
	if row.ParentID.Valid {
		s := uuid.UUID(row.ParentID.Bytes).String()
		a.ParentID = &s
	}
	if row.CustomTypeID.Valid {
		s := uuid.UUID(row.CustomTypeID.Bytes).String()
		a.CustomTypeID = &s
	}
	return a
}

func uuidToPg(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}
