package ledger

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/modules/organization"
	"github.com/avent_erp/internal/platform/apperr"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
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

func (s *Service) Summary(ctx context.Context, userID, orgID, fiscalYearID string) ([]AccountSummary, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, fyID, fy, err := s.resolveOrgFY(ctx, orgID, fiscalYearID)
	if err != nil {
		return nil, err
	}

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

	out := make([]AccountSummary, 0, len(accounts))
	for _, a := range accounts {
		if !a.IsPostable {
			continue
		}
		open := openMap[a.ID]
		period := periodMap[a.ID]
		close := ClosingFrom(open, period)
		bal, side := Net(close.Debit, close.Credit)
		out = append(out, AccountSummary{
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
		})
	}
	return out, nil
}

// AccountLedger is the statement of one معین. tafziliFilter narrows it: "" = all lines,
// TafziliNone = lines without تفصیلی, otherwise a تفصیلی/شناور ID.
func (s *Service) AccountLedger(ctx context.Context, userID, orgID, accountID, fiscalYearID, tafziliFilter string, rng DateRange) (*AccountLedger, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, fyID, fy, err := s.resolveOrgFY(ctx, orgID, fiscalYearID)
	if err != nil {
		return nil, err
	}
	from, to, err := rng.Resolve(fy.StartDate, fy.EndDate)
	if err != nil {
		return nil, err
	}
	aid, err := uuid.Parse(accountID)
	if err != nil {
		return nil, ErrNotFound
	}
	acc, err := s.q.GetAccountByID(ctx, aid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get account: %w", err)
	}
	if acc.OrganizationID != oid {
		return nil, ErrNotFound
	}

	opening, rows, err := s.accountMovements(ctx, oid, aid, fyID, from, to, tafziliFilter)
	if err != nil {
		return nil, err
	}
	openBal, openSide := Net(opening.Debit, opening.Credit)

	moves := make([]Movement, len(rows))
	var period Totals
	for i, r := range rows {
		period.Debit += r.Debit
		period.Credit += r.Credit
		moves[i] = Movement{
			LineID:           r.LineID.String(),
			EntryID:          r.EntryID.String(),
			EntryNo:          r.EntryNo,
			EntryDate:        r.EntryDate.Format("2006-01-02"),
			EntryDescription: r.EntryDescription,
			EntryStatus:      r.EntryStatus,
			LineNo:           r.LineNo,
			LineDescription:  r.LineDescription,
			Debit:            r.Debit,
			Credit:           r.Credit,
		}
		if r.TafziliID.Valid {
			s := uuid.UUID(r.TafziliID.Bytes).String()
			moves[i].TafziliID = &s
		}
		if r.TafziliCode != nil {
			moves[i].TafziliCode = *r.TafziliCode
		}
		if r.TafziliName != nil {
			moves[i].TafziliName = *r.TafziliName
		}
	}
	moves, closing := BuildRunning(opening, moves)
	closeBal, closeSide := Net(closing.Debit, closing.Credit)

	return &AccountLedger{
		AccountID:      acc.ID.String(),
		Code:           acc.Code,
		Name:           acc.Name,
		AccountType:    acc.AccountType,
		FiscalYearID:   fy.ID.String(),
		FiscalYearName: fy.Name,
		FromDate:       from.Format("2006-01-02"),
		ToDate:         to.Format("2006-01-02"),
		OpeningDebit:   opening.Debit,
		OpeningCredit:  opening.Credit,
		OpeningBalance: openBal,
		OpeningSide:    openSide,
		PeriodDebit:    period.Debit,
		PeriodCredit:   period.Credit,
		ClosingDebit:   closing.Debit,
		ClosingCredit:  closing.Credit,
		ClosingBalance: closeBal,
		ClosingSide:    closeSide,
		Movements:      moves,
	}, nil
}

// TafziliNone selects the lines of a معین that have no تفصیلی.
const TafziliNone = "none"

func (s *Service) accountMovements(ctx context.Context, oid, aid, fyID uuid.UUID, from, to time.Time, tafziliFilter string) (Totals, []sqlc.ListLedgerMovementsRow, error) {
	if tafziliFilter == "" {
		openRow, err := s.q.SumLedgerBeforeDate(ctx, sqlc.SumLedgerBeforeDateParams{
			OrganizationID: oid,
			AccountID:      aid,
			EntryDate:      from,
		})
		if err != nil {
			return Totals{}, nil, fmt.Errorf("opening: %w", err)
		}
		rows, err := s.q.ListLedgerMovements(ctx, sqlc.ListLedgerMovementsParams{
			OrganizationID: oid,
			AccountID:      aid,
			FiscalYearID:   fyID,
			FromDate:       from,
			ToDate:         to,
		})
		if err != nil {
			return Totals{}, nil, fmt.Errorf("movements: %w", err)
		}
		return Totals{Debit: openRow.TotalDebit, Credit: openRow.TotalCredit}, rows, nil
	}

	var tid pgtype.UUID
	if tafziliFilter != TafziliNone {
		id, err := uuid.Parse(tafziliFilter)
		if err != nil {
			return Totals{}, nil, ErrInvalidInput
		}
		tid = pgtype.UUID{Bytes: id, Valid: true}
	}
	openRow, err := s.q.SumLedgerPairBeforeDate(ctx, sqlc.SumLedgerPairBeforeDateParams{
		OrganizationID: oid,
		AccountID:      aid,
		TafziliID:      tid,
		EntryDate:      from,
	})
	if err != nil {
		return Totals{}, nil, fmt.Errorf("opening: %w", err)
	}
	pairRows, err := s.q.ListLedgerPairMovements(ctx, sqlc.ListLedgerPairMovementsParams{
		OrganizationID: oid,
		AccountID:      aid,
		TafziliID:      tid,
		FiscalYearID:   fyID,
		FromDate:       from,
		ToDate:         to,
	})
	if err != nil {
		return Totals{}, nil, fmt.Errorf("movements: %w", err)
	}
	rows := make([]sqlc.ListLedgerMovementsRow, len(pairRows))
	for i, r := range pairRows {
		rows[i] = sqlc.ListLedgerMovementsRow(r)
	}
	return Totals{Debit: openRow.TotalDebit, Credit: openRow.TotalCredit}, rows, nil
}

func (s *Service) TafziliLedger(ctx context.Context, userID, orgID, tafziliID, fiscalYearID string, rng DateRange) (*TafziliLedger, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, fyID, fy, err := s.resolveOrgFY(ctx, orgID, fiscalYearID)
	if err != nil {
		return nil, err
	}
	from, to, err := rng.Resolve(fy.StartDate, fy.EndDate)
	if err != nil {
		return nil, err
	}
	tid, err := uuid.Parse(tafziliID)
	if err != nil {
		return nil, ErrNotFound
	}
	taf, err := s.q.GetTafziliByID(ctx, tid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get tafzili: %w", err)
	}
	if taf.OrganizationID != oid {
		return nil, ErrNotFound
	}
	ptid := pgtype.UUID{Bytes: tid, Valid: true}

	openRow, err := s.q.SumTafziliBeforeDate(ctx, sqlc.SumTafziliBeforeDateParams{
		OrganizationID: oid,
		TafziliID:      ptid,
		EntryDate:      from,
	})
	if err != nil {
		return nil, fmt.Errorf("opening: %w", err)
	}
	opening := Totals{Debit: openRow.TotalDebit, Credit: openRow.TotalCredit}
	openBal, openSide := Net(opening.Debit, opening.Credit)

	rows, err := s.q.ListTafziliMovements(ctx, sqlc.ListTafziliMovementsParams{
		OrganizationID: oid,
		TafziliID:      ptid,
		FiscalYearID:   fyID,
		FromDate:       from,
		ToDate:         to,
	})
	if err != nil {
		return nil, fmt.Errorf("movements: %w", err)
	}

	moves := make([]Movement, len(rows))
	var period Totals
	for i, r := range rows {
		period.Debit += r.Debit
		period.Credit += r.Credit
		m := Movement{
			LineID:           r.LineID.String(),
			EntryID:          r.EntryID.String(),
			EntryNo:          r.EntryNo,
			EntryDate:        r.EntryDate.Format("2006-01-02"),
			EntryDescription: r.EntryDescription,
			EntryStatus:      r.EntryStatus,
			LineNo:           r.LineNo,
			LineDescription:  r.LineDescription,
			TafziliID:        &tafziliID,
			TafziliCode:      taf.Code,
			TafziliName:      taf.Name,
			AccountID:        r.AccountID.String(),
			AccountCode:      r.AccountCode,
			AccountName:      r.AccountName,
			Debit:            r.Debit,
			Credit:           r.Credit,
		}
		if r.GroupCode != nil {
			m.GroupCode = *r.GroupCode
			m.AccountCode = accounts.LedgerSegment(*r.GroupCode, r.AccountCode)
		}
		if r.GroupName != nil {
			m.GroupName = *r.GroupName
		}
		m.FullCode = accounts.FullCode(m.GroupCode, m.AccountCode, taf.Code)
		moves[i] = m
	}
	moves, closing := BuildRunning(opening, moves)
	closeBal, closeSide := Net(closing.Debit, closing.Credit)

	kind := "floating"
	if taf.AccountID.Valid {
		kind = "nested"
	}
	return &TafziliLedger{
		TafziliID:      taf.ID.String(),
		Code:           taf.Code,
		Name:           taf.Name,
		Kind:           kind,
		FiscalYearID:   fy.ID.String(),
		FiscalYearName: fy.Name,
		FromDate:       from.Format("2006-01-02"),
		ToDate:         to.Format("2006-01-02"),
		OpeningDebit:   opening.Debit,
		OpeningCredit:  opening.Credit,
		OpeningBalance: openBal,
		OpeningSide:    openSide,
		PeriodDebit:    period.Debit,
		PeriodCredit:   period.Credit,
		ClosingDebit:   closing.Debit,
		ClosingCredit:  closing.Credit,
		ClosingBalance: closeBal,
		ClosingSide:    closeSide,
		Movements:      moves,
	}, nil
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
