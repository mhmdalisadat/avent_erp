package journal

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/modules/organization"
	"github.com/avent_erp/internal/modules/tafzili"
	"github.com/avent_erp/internal/platform/apperr"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/avent_erp/internal/platform/pgerr"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrForbidden    = apperr.Forbidden
	ErrNotFound     = apperr.New(apperr.CodeJournalNotFound, http.StatusNotFound, "journal entry not found", "سند یافت نشد")
	ErrInvalidInput = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "invalid journal input", "اطلاعات سند نامعتبر است")
	ErrConflict     = apperr.New(apperr.CodeConflict, http.StatusConflict, "journal entry conflict", "تداخل در ثبت سند رخ داد؛ دوباره تلاش کنید")
)

type OrgGate interface {
	RequireMember(ctx context.Context, userID, orgID string) error
	RequireAdminister(ctx context.Context, userID, orgID string) error
}

type AccountGate interface {
	RequirePostable(ctx context.Context, orgID, accountID string) error
	RequirePostableMany(ctx context.Context, orgID string, accountIDs []string) error
}

type TafziliGate interface {
	RequireUsable(ctx context.Context, orgID string, pairs []tafzili.LinePair) error
}

type FiscalGate interface {
	RequireInOrg(ctx context.Context, orgID, fiscalYearID string) error
	RequireOpenForEntry(ctx context.Context, orgID, fiscalYearID string, entryDate time.Time) error
}

type Service struct {
	q    *sqlc.Queries
	pool *pgxpool.Pool
	org  OrgGate
	acc  AccountGate
	taf  TafziliGate
	fy   FiscalGate
}

func NewService(q *sqlc.Queries, pool *pgxpool.Pool, org OrgGate, acc AccountGate, taf TafziliGate, fy FiscalGate) *Service {
	return &Service{q: q, pool: pool, org: org, acc: acc, taf: taf, fy: fy}
}

type LineInput struct {
	AccountID   string  `json:"account_id"`
	TafziliID   *string `json:"tafzili_id,omitempty"`
	Description string  `json:"description"`
	Debit       int64   `json:"debit" example:"10000000"`
	Credit      int64   `json:"credit" example:"0"`
}

type UpsertInput struct {
	FiscalYearID string      `json:"fiscal_year_id"`
	EntryDate    string      `json:"entry_date" example:"2026-04-01"`
	Description  string      `json:"description" example:"فروش نقدی"`
	Lines        []LineInput `json:"lines"`
}

func (s *Service) Create(ctx context.Context, userID, orgID string, in UpsertInput) (*Entry, error) {
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	return s.saveNew(ctx, userID, orgID, in)
}

func (s *Service) Update(ctx context.Context, userID, entryID string, in UpsertInput) (*Entry, error) {
	row, err := s.getEntryRow(ctx, entryID)
	if err != nil {
		return nil, err
	}
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}
	if err := s.requireNoSource(ctx, row.ID); err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)
	out, err := s.replaceEntry(ctx, s.q.WithTx(tx), row, in)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return out, nil
}

// CreateTx posts a new entry inside the caller's transaction; access is checked by the caller.
func (s *Service) CreateTx(ctx context.Context, q *sqlc.Queries, userID, orgID string, in UpsertInput) (*Entry, error) {
	return s.insertEntry(ctx, q, userID, orgID, in)
}

// ReplaceTx rewrites an entry's date, description and lines inside the caller's transaction.
func (s *Service) ReplaceTx(ctx context.Context, q *sqlc.Queries, entryID string, in UpsertInput) (*Entry, error) {
	id, err := uuid.Parse(entryID)
	if err != nil {
		return nil, ErrNotFound
	}
	row, err := q.GetJournalEntryByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get entry: %w", err)
	}
	return s.replaceEntry(ctx, q, row, in)
}

// DeleteTx removes an entry inside the caller's transaction while its fiscal year is open.
func (s *Service) DeleteTx(ctx context.Context, q *sqlc.Queries, entryID string) error {
	id, err := uuid.Parse(entryID)
	if err != nil {
		return ErrNotFound
	}
	row, err := q.GetJournalEntryByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("get entry: %w", err)
	}
	if err := mapEntry(row, nil).CanDelete(); err != nil {
		return err
	}
	if err := s.fy.RequireOpenForEntry(ctx, row.OrganizationID.String(), row.FiscalYearID.String(), row.EntryDate); err != nil {
		return s.mapFYErr(err)
	}
	if _, err := q.DeleteJournalEntry(ctx, row.ID); err != nil {
		return fmt.Errorf("delete entry: %w", err)
	}
	return nil
}

func (s *Service) replaceEntry(ctx context.Context, q *sqlc.Queries, row sqlc.JournalEntry, in UpsertInput) (*Entry, error) {
	entry := mapEntry(row, nil)
	if err := entry.CanUpdate(); err != nil {
		return nil, err
	}
	if err := entry.RequireSameFiscalYear(strings.TrimSpace(in.FiscalYearID)); err != nil {
		return nil, err
	}
	date, lines, err := s.validatePayload(ctx, row.OrganizationID.String(), row.FiscalYearID.String(), in)
	if err != nil {
		return nil, err
	}
	updated, err := q.UpdateJournalEntry(ctx, sqlc.UpdateJournalEntryParams{
		ID:          row.ID,
		EntryDate:   date,
		Description: strings.TrimSpace(in.Description),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotEditable
		}
		return nil, fmt.Errorf("update entry: %w", err)
	}
	if err := q.DeleteJournalLinesByEntryID(ctx, row.ID); err != nil {
		return nil, fmt.Errorf("clear lines: %w", err)
	}
	savedLines, err := s.insertLines(ctx, q, row.ID, lines)
	if err != nil {
		return nil, err
	}
	out := mapEntry(updated, savedLines)
	return &out, nil
}

func (s *Service) requireNoSource(ctx context.Context, entryID uuid.UUID) error {
	sources, err := s.sourcesOf(ctx, []uuid.UUID{entryID})
	if err != nil {
		return err
	}
	if sources[entryID] != nil {
		return ErrIssuedByInvoice
	}
	return nil
}

func (s *Service) sourcesOf(ctx context.Context, entryIDs []uuid.UUID) (map[uuid.UUID]*Source, error) {
	rows, err := s.q.ListInvoiceSourcesByEntryIDs(ctx, entryIDs)
	if err != nil {
		return nil, fmt.Errorf("list entry sources: %w", err)
	}
	out := make(map[uuid.UUID]*Source, len(rows))
	for _, r := range rows {
		out[r.JournalEntryID] = &Source{Kind: r.Kind, ID: r.ID.String(), No: r.InvoiceNo}
	}
	return out, nil
}

func (s *Service) Delete(ctx context.Context, userID, entryID string) error {
	row, err := s.getEntryRow(ctx, entryID)
	if err != nil {
		return err
	}
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, row.OrganizationID.String())); err != nil {
		return err
	}
	if err := mapEntry(row, nil).CanDelete(); err != nil {
		return err
	}
	if err := s.requireNoSource(ctx, row.ID); err != nil {
		return err
	}
	if err := s.fy.RequireOpenForEntry(ctx, row.OrganizationID.String(), row.FiscalYearID.String(), row.EntryDate); err != nil {
		return s.mapFYErr(err)
	}
	n, err := s.q.DeleteJournalEntry(ctx, row.ID)
	if err != nil {
		return fmt.Errorf("delete entry: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) List(ctx context.Context, userID, orgID, fiscalYearID string) ([]Entry, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	fyID, err := uuid.Parse(fiscalYearID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	if err := s.fy.RequireInOrg(ctx, orgID, fiscalYearID); err != nil {
		return nil, s.mapFYErr(err)
	}
	rows, err := s.q.ListJournalEntriesByOrgFY(ctx, sqlc.ListJournalEntriesByOrgFYParams{
		OrganizationID: oid,
		FiscalYearID:   fyID,
	})
	if err != nil {
		return nil, fmt.Errorf("list entries: %w", err)
	}
	if len(rows) == 0 {
		return []Entry{}, nil
	}

	entryIDs := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		entryIDs[i] = r.ID
	}
	allLines, err := s.q.ListJournalLinesByEntryIDs(ctx, entryIDs)
	if err != nil {
		return nil, fmt.Errorf("list lines: %w", err)
	}
	linesByEntry := make(map[uuid.UUID][]Line, len(rows))
	for _, l := range allLines {
		linesByEntry[l.EntryID] = append(linesByEntry[l.EntryID], mapLine(l))
	}
	sources, err := s.sourcesOf(ctx, entryIDs)
	if err != nil {
		return nil, err
	}

	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = mapEntry(r, linesByEntry[r.ID])
		out[i].Source = sources[r.ID]
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, userID, entryID string) (*Entry, error) {
	row, err := s.getEntryRow(ctx, entryID)
	if err != nil {
		return nil, err
	}
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}
	lines, err := s.q.ListJournalLinesByEntryID(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("list lines: %w", err)
	}
	sources, err := s.sourcesOf(ctx, []uuid.UUID{row.ID})
	if err != nil {
		return nil, err
	}
	out := mapEntry(row, mapLines(lines))
	out.Source = sources[row.ID]
	return &out, nil
}

func (s *Service) Post(ctx context.Context, userID, entryID string) (*Entry, error) {
	row, err := s.getEntryRow(ctx, entryID)
	if err != nil {
		return nil, err
	}
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}
	if err := mapEntry(row, nil).CanPost(); err != nil {
		return nil, err
	}

	lines, err := s.q.ListJournalLinesByEntryID(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("list lines: %w", err)
	}
	mapped := mapLines(lines)
	if _, _, err := ValidateBalance(mapped); err != nil {
		return nil, err
	}
	if err := s.fy.RequireOpenForEntry(ctx, row.OrganizationID.String(), row.FiscalYearID.String(), row.EntryDate); err != nil {
		return nil, s.mapFYErr(err)
	}

	uid, err := uuid.Parse(userID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	updated, err := s.q.PostJournalEntry(ctx, sqlc.PostJournalEntryParams{
		ID:             row.ID,
		PostedByUserID: uuidToPg(uid),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotDraft
		}
		return nil, fmt.Errorf("post entry: %w", err)
	}
	out := mapEntry(updated, mapped)
	return &out, nil
}

func (s *Service) saveNew(ctx context.Context, userID, orgID string, in UpsertInput) (*Entry, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)
	out, err := s.insertEntry(ctx, s.q.WithTx(tx), userID, orgID, in)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return out, nil
}

func (s *Service) insertEntry(
	ctx context.Context,
	q *sqlc.Queries,
	userID, orgID string,
	in UpsertInput,
) (*Entry, error) {
	fyID := strings.TrimSpace(in.FiscalYearID)
	date, lines, err := s.validatePayload(ctx, orgID, fyID, in)
	if err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	fyUUID, err := uuid.Parse(fyID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	uid, err := uuid.Parse(userID)
	if err != nil {
		return nil, ErrInvalidInput
	}

	if err := q.LockJournalEntryNo(ctx, sqlc.LockJournalEntryNoParams{
		OrganizationID: oid.String(),
		FiscalYearID:   fyUUID.String(),
	}); err != nil {
		return nil, fmt.Errorf("lock entry no: %w", err)
	}

	nextNo, err := q.NextJournalEntryNo(ctx, sqlc.NextJournalEntryNoParams{
		OrganizationID: oid,
		FiscalYearID:   fyUUID,
	})
	if err != nil {
		return nil, fmt.Errorf("next entry no: %w", err)
	}

	now := time.Now()
	row, err := q.CreateJournalEntry(ctx, sqlc.CreateJournalEntryParams{
		OrganizationID:  oid,
		FiscalYearID:    fyUUID,
		EntryNo:         nextNo,
		EntryDate:       date,
		Description:     strings.TrimSpace(in.Description),
		Status:          string(StatusPosted),
		CreatedByUserID: uid,
		PostedAt:        pgtype.Timestamptz{Time: now, Valid: true},
		PostedByUserID:  uuidToPg(uid),
	})
	if err != nil {
		if pgerr.IsUniqueViolation(err) {
			return nil, ErrConflict
		}
		return nil, fmt.Errorf("create entry: %w", err)
	}

	savedLines, err := s.insertLines(ctx, q, row.ID, lines)
	if err != nil {
		return nil, err
	}
	out := mapEntry(row, savedLines)
	return &out, nil
}

func (s *Service) validatePayload(ctx context.Context, orgID, fiscalYearID string, in UpsertInput) (time.Time, []Line, error) {
	date, err := time.Parse("2006-01-02", strings.TrimSpace(in.EntryDate))
	if err != nil {
		return time.Time{}, nil, ErrInvalidInput
	}
	if err := s.fy.RequireOpenForEntry(ctx, orgID, fiscalYearID, date); err != nil {
		return time.Time{}, nil, s.mapFYErr(err)
	}

	lines := make([]Line, 0, len(in.Lines))
	accountIDs := make([]string, 0, len(in.Lines))
	tafPairs := make([]tafzili.LinePair, 0)
	for i, li := range in.Lines {
		if err := ValidateLine(li.Debit, li.Credit); err != nil {
			return time.Time{}, nil, err
		}
		aid := strings.TrimSpace(li.AccountID)
		accountIDs = append(accountIDs, aid)
		var tafID *string
		if li.TafziliID != nil {
			tid := strings.TrimSpace(*li.TafziliID)
			if tid != "" {
				tafID = &tid
				tafPairs = append(tafPairs, tafzili.LinePair{AccountID: aid, TafziliID: tid})
			}
		}
		lines = append(lines, Line{
			LineNo:      int32(i + 1),
			AccountID:   aid,
			TafziliID:   tafID,
			Description: strings.TrimSpace(li.Description),
			Debit:       li.Debit,
			Credit:      li.Credit,
		})
	}
	if err := s.acc.RequirePostableMany(ctx, orgID, accountIDs); err != nil {
		return time.Time{}, nil, s.mapAccErr(err)
	}
	if len(tafPairs) > 0 {
		if err := s.taf.RequireUsable(ctx, orgID, tafPairs); err != nil {
			return time.Time{}, nil, s.mapTafErr(err)
		}
	}
	if _, _, err := ValidateBalance(lines); err != nil {
		return time.Time{}, nil, err
	}
	return date, lines, nil
}

func (s *Service) insertLines(ctx context.Context, q *sqlc.Queries, entryID uuid.UUID, lines []Line) ([]Line, error) {
	out := make([]Line, 0, len(lines))
	for i, l := range lines {
		aid, err := uuid.Parse(l.AccountID)
		if err != nil {
			return nil, ErrInvalidInput
		}
		taf := pgtype.UUID{}
		if l.TafziliID != nil && strings.TrimSpace(*l.TafziliID) != "" {
			tid, err := uuid.Parse(strings.TrimSpace(*l.TafziliID))
			if err != nil {
				return nil, ErrInvalidInput
			}
			taf = uuidToPg(tid)
		}
		saved, err := q.CreateJournalLine(ctx, sqlc.CreateJournalLineParams{
			EntryID:     entryID,
			LineNo:      int32(i + 1),
			AccountID:   aid,
			TafziliID:   taf,
			Description: l.Description,
			Debit:       l.Debit,
			Credit:      l.Credit,
		})
		if err != nil {
			return nil, fmt.Errorf("create line: %w", err)
		}
		out = append(out, mapLine(saved))
	}
	return out, nil
}

func (s *Service) getEntryRow(ctx context.Context, entryID string) (sqlc.JournalEntry, error) {
	id, err := uuid.Parse(entryID)
	if err != nil {
		return sqlc.JournalEntry{}, ErrNotFound
	}
	row, err := s.q.GetJournalEntryByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.JournalEntry{}, ErrNotFound
		}
		return sqlc.JournalEntry{}, fmt.Errorf("get entry: %w", err)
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

func (s *Service) mapAccErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, accounts.ErrNotPostable) || errors.Is(err, accounts.ErrNotFound) {
		return ErrInvalidLine
	}
	return err
}

func (s *Service) mapTafErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, tafzili.ErrNotActive) || errors.Is(err, tafzili.ErrNotFound) {
		return ErrInvalidLine
	}
	return err
}

func (s *Service) mapFYErr(err error) error {
	// Fiscal gate already returns *apperr.Error; keep for a single mapping boundary.
	return err
}

func mapEntry(row sqlc.JournalEntry, lines []Line) Entry {
	e := Entry{
		ID:              row.ID.String(),
		OrganizationID:  row.OrganizationID.String(),
		FiscalYearID:    row.FiscalYearID.String(),
		EntryNo:         row.EntryNo,
		EntryDate:       row.EntryDate.Format("2006-01-02"),
		Description:     row.Description,
		Status:          Status(row.Status),
		CreatedByUserID: row.CreatedByUserID.String(),
		Lines:           lines,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}
	if row.PostedAt.Valid {
		t := row.PostedAt.Time
		e.PostedAt = &t
	}
	if row.PostedByUserID.Valid {
		s := uuid.UUID(row.PostedByUserID.Bytes).String()
		e.PostedByUserID = &s
	}
	for _, l := range lines {
		e.TotalDebit += l.Debit
		e.TotalCredit += l.Credit
	}
	return e
}

func mapLines(rows []sqlc.JournalLine) []Line {
	out := make([]Line, len(rows))
	for i, r := range rows {
		out[i] = mapLine(r)
	}
	return out
}

func mapLine(row sqlc.JournalLine) Line {
	l := Line{
		ID:          row.ID.String(),
		EntryID:     row.EntryID.String(),
		LineNo:      row.LineNo,
		AccountID:   row.AccountID.String(),
		Description: row.Description,
		Debit:       row.Debit,
		Credit:      row.Credit,
	}
	if row.TafziliID.Valid {
		s := uuid.UUID(row.TafziliID.Bytes).String()
		l.TafziliID = &s
	}
	return l
}

func uuidToPg(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}
