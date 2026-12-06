package reports

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/modules/ledger"
	"github.com/avent_erp/internal/modules/organization"
	"github.com/avent_erp/internal/platform/apperr"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrForbidden = apperr.Forbidden
	ErrNotFound  = apperr.New(apperr.CodeNotFound, http.StatusNotFound, "not found", "مورد یافت نشد")
)

type OrgGate interface {
	RequireMember(ctx context.Context, userID, orgID string) error
}

type Service struct {
	q   *sqlc.Queries
	org OrgGate
}

func NewService(q *sqlc.Queries, org OrgGate) *Service {
	return &Service{q: q, org: org}
}

func (s *Service) JournalBook(ctx context.Context, userID, orgID, fiscalYearID string) (*JournalBook, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, fyID, fy, err := s.resolveOrgFY(ctx, orgID, fiscalYearID)
	if err != nil {
		return nil, err
	}

	rows, err := s.q.ListJournalBookLines(ctx, sqlc.ListJournalBookLinesParams{
		OrganizationID: oid,
		FiscalYearID:   fyID,
	})
	if err != nil {
		return nil, fmt.Errorf("journal book: %w", err)
	}

	out := &JournalBook{
		FiscalYearID:   fy.ID.String(),
		FiscalYearName: fy.Name,
		Entries:        []JournalBookEntry{},
	}

	var current *JournalBookEntry
	for _, r := range rows {
		id := r.EntryID.String()
		if current == nil || current.EntryID != id {
			if current != nil {
				out.Entries = append(out.Entries, *current)
				out.TotalDebit += current.TotalDebit
				out.TotalCredit += current.TotalCredit
			}
			current = &JournalBookEntry{
				EntryID:          id,
				EntryNo:          r.EntryNo,
				EntryDate:        r.EntryDate.Format("2006-01-02"),
				EntryDescription: r.EntryDescription,
				EntryStatus:      r.EntryStatus,
				Lines:            []JournalBookLine{},
			}
		}
		line := JournalBookLine{
			LineID:          r.LineID.String(),
			LineNo:          r.LineNo,
			AccountID:       r.AccountID.String(),
			AccountCode:     r.AccountCode,
			AccountName:     r.AccountName,
			AccountType:     r.AccountType,
			LineDescription: r.LineDescription,
			Debit:           r.Debit,
			Credit:          r.Credit,
		}
		if r.TafziliID.Valid {
			s := uuid.UUID(r.TafziliID.Bytes).String()
			line.TafziliID = &s
		}
		if r.TafziliCode != nil {
			line.TafziliCode = *r.TafziliCode
		}
		if r.TafziliName != nil {
			line.TafziliName = *r.TafziliName
		}
		current.Lines = append(current.Lines, line)
		current.TotalDebit += r.Debit
		current.TotalCredit += r.Credit
	}
	if current != nil {
		out.Entries = append(out.Entries, *current)
		out.TotalDebit += current.TotalDebit
		out.TotalCredit += current.TotalCredit
	}
	return out, nil
}

func (s *Service) GeneralLedger(ctx context.Context, userID, orgID, fiscalYearID string) (*GeneralLedger, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, fyID, fy, err := s.resolveOrgFY(ctx, orgID, fiscalYearID)
	if err != nil {
		return nil, err
	}
	rows, err := s.accountRows(ctx, oid, fyID, fy)
	if err != nil {
		return nil, err
	}
	return &GeneralLedger{
		FiscalYearID:   fy.ID.String(),
		FiscalYearName: fy.Name,
		Accounts:       rows,
	}, nil
}

// TrialBalance over rng inside the fiscal year; an empty range covers the whole year.
func (s *Service) TrialBalance(ctx context.Context, userID, orgID, fiscalYearID string, rng ledger.DateRange) (*TrialBalance, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, _, fy, err := s.resolveOrgFY(ctx, orgID, fiscalYearID)
	if err != nil {
		return nil, err
	}
	from, to, err := rng.Resolve(fy.StartDate, fy.EndDate)
	if err != nil {
		return nil, err
	}
	rows, err := s.trialRows(ctx, oid, from, to)
	if err != nil {
		return nil, err
	}
	tb := BuildTrialBalance(fy.ID.String(), fy.Name, rows)
	tb.FromDate = from.Format("2006-01-02")
	tb.ToDate = to.Format("2006-01-02")
	return &tb, nil
}

func (s *Service) trialRows(ctx context.Context, oid uuid.UUID, from, to time.Time) ([]TrialRow, error) {
	sums, err := s.q.SumTrialBalanceLines(ctx, sqlc.SumTrialBalanceLinesParams{
		OrganizationID: oid,
		FromDate:       from,
		ToDate:         to,
	})
	if err != nil {
		return nil, fmt.Errorf("sum trial balance: %w", err)
	}
	accs, err := s.q.ListAccountsByOrgID(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	tafs, err := s.q.ListTafziliByOrgID(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list tafzili: %w", err)
	}
	accByID := make(map[uuid.UUID]sqlc.Account, len(accs))
	for _, a := range accs {
		accByID[a.ID] = a
	}
	tafByID := make(map[uuid.UUID]sqlc.Tafzili, len(tafs))
	for _, t := range tafs {
		tafByID[t.ID] = t
	}

	out := make([]TrialRow, 0, len(sums))
	for _, r := range sums {
		a, ok := accByID[r.AccountID]
		if !ok {
			continue
		}
		row := TrialRow{
			AccountID:     a.ID.String(),
			AccountType:   a.AccountType,
			LedgerCode:    a.Code,
			LedgerName:    a.Name,
			OpeningDebit:  r.OpeningDebit,
			OpeningCredit: r.OpeningCredit,
			Debit:         r.PeriodDebit,
			Credit:        r.PeriodCredit,
		}
		if a.ParentID.Valid {
			if g, ok := accByID[uuid.UUID(a.ParentID.Bytes)]; ok {
				row.GroupID = g.ID.String()
				row.GroupCode = g.Code
				row.GroupName = g.Name
				row.LedgerCode = accounts.LedgerSegment(g.Code, a.Code)
			}
		}
		if r.TafziliID.Valid {
			tid := uuid.UUID(r.TafziliID.Bytes)
			id := tid.String()
			row.TafziliID = &id
			if t, ok := tafByID[tid]; ok {
				row.TafziliCode = t.Code
				row.TafziliName = t.Name
				row.TafziliKind = "floating"
				if t.AccountID.Valid {
					row.TafziliKind = "nested"
				}
			}
		}
		out = append(out, row)
	}
	return out, nil
}

func (s *Service) IncomeStatement(ctx context.Context, userID, orgID, fiscalYearID string) (*IncomeStatement, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, fyID, fy, err := s.resolveOrgFY(ctx, orgID, fiscalYearID)
	if err != nil {
		return nil, err
	}
	rows, err := s.accountRows(ctx, oid, fyID, fy)
	if err != nil {
		return nil, err
	}
	is := BuildIncomeStatement(fy.ID.String(), fy.Name, rows)
	return &is, nil
}

func (s *Service) BalanceSheet(ctx context.Context, userID, orgID, fiscalYearID string) (*BalanceSheet, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, fyID, fy, err := s.resolveOrgFY(ctx, orgID, fiscalYearID)
	if err != nil {
		return nil, err
	}
	rows, err := s.accountRows(ctx, oid, fyID, fy)
	if err != nil {
		return nil, err
	}
	is := BuildIncomeStatement(fy.ID.String(), fy.Name, rows)
	bs := BuildBalanceSheet(fy.ID.String(), fy.Name, rows, is.NetIncome)
	return &bs, nil
}

func (s *Service) accountRows(ctx context.Context, oid, fyID uuid.UUID, fy sqlc.FiscalYear) ([]AccountRow, error) {
	accounts, err := s.q.ListAccountsByOrgID(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	openings, err := s.q.SumLedgerOpeningsByOrg(ctx, sqlc.SumLedgerOpeningsByOrgParams{
		OrganizationID: oid,
		EntryDate:      fy.StartDate,
	})
	if err != nil {
		return nil, fmt.Errorf("sum openings: %w", err)
	}
	periods, err := s.q.SumLedgerPeriodByOrgFY(ctx, sqlc.SumLedgerPeriodByOrgFYParams{
		OrganizationID: oid,
		FiscalYearID:   fyID,
	})
	if err != nil {
		return nil, fmt.Errorf("sum period: %w", err)
	}

	openMap := make(map[uuid.UUID]Totals, len(openings))
	for _, r := range openings {
		openMap[r.AccountID] = Totals{Debit: r.TotalDebit, Credit: r.TotalCredit}
	}
	periodMap := make(map[uuid.UUID]Totals, len(periods))
	for _, r := range periods {
		periodMap[r.AccountID] = Totals{Debit: r.TotalDebit, Credit: r.TotalCredit}
	}
	customTypes, err := s.q.ListAccountCustomTypesByOrgID(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list custom types: %w", err)
	}
	typeByID := make(map[uuid.UUID]sqlc.ListAccountCustomTypesByOrgIDRow, len(customTypes))
	for _, t := range customTypes {
		typeByID[t.ID] = t
	}

	out := make([]AccountRow, 0, len(accounts))
	for _, a := range accounts {
		if !a.IsPostable {
			continue
		}
		open := openMap[a.ID]
		period := periodMap[a.ID]
		close := ClosingFrom(open, period)
		bal, side := Net(close.Debit, close.Credit)
		row := AccountRow{
			AccountID:     a.ID.String(),
			Code:          a.Code,
			Name:          a.Name,
			AccountType:   a.AccountType,
			OpeningDebit:  open.Debit,
			OpeningCredit: open.Credit,
			PeriodDebit:   period.Debit,
			PeriodCredit:  period.Credit,
			ClosingDebit:  close.Debit,
			ClosingCredit: close.Credit,
			Balance:       bal,
			BalanceSide:   side,
		}
		if a.CustomTypeID.Valid {
			if t, ok := typeByID[uuid.UUID(a.CustomTypeID.Bytes)]; ok {
				row.CustomTypeID = t.ID.String()
				row.CustomTypeName = t.Name
				row.Nature = t.Nature
			}
		}
		out = append(out, row)
	}
	return out, nil
}

func (s *Service) resolveOrgFY(ctx context.Context, orgID, fiscalYearID string) (uuid.UUID, uuid.UUID, sqlc.FiscalYear, error) {
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return uuid.Nil, uuid.Nil, sqlc.FiscalYear{}, ErrInvalidInput
	}
	fyID, err := uuid.Parse(fiscalYearID)
	if err != nil {
		return uuid.Nil, uuid.Nil, sqlc.FiscalYear{}, ErrInvalidInput
	}
	fy, err := s.q.GetFiscalYearByID(ctx, fyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, uuid.Nil, sqlc.FiscalYear{}, ErrNotFound
		}
		return uuid.Nil, uuid.Nil, sqlc.FiscalYear{}, fmt.Errorf("get fiscal year: %w", err)
	}
	if fy.OrganizationID != oid {
		return uuid.Nil, uuid.Nil, sqlc.FiscalYear{}, ErrNotFound
	}
	return oid, fyID, fy, nil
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
