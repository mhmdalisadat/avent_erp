package ledger

import (
	"net/http"
	"strings"
	"time"

	"github.com/avent_erp/internal/platform/apperr"
)

type BalanceSide string

const (
	SideDebit  BalanceSide = "debit"
	SideCredit BalanceSide = "credit"
	SideZero   BalanceSide = "zero"
)

var ErrInvalidInput = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "invalid ledger input", "ورودی دفتر کل نامعتبر است")

var (
	ErrRangeOrder = apperr.New(apperr.CodeInvalidDateRange, http.StatusBadRequest,
		"from_date is after to_date", "«از تاریخ» نباید بعد از «تا تاریخ» باشد")
	ErrRangeOutsideYear = apperr.New(apperr.CodeInvalidDateRange, http.StatusBadRequest,
		"date range must be inside the fiscal year", "بازه تاریخ باید داخل سال مالی باشد")
)

// DateRange narrows a report to [From, To] (YYYY-MM-DD); an empty end defaults to the fiscal year's bound.
type DateRange struct {
	From string
	To   string
}

// Resolve returns the range bounds inside the fiscal year [start, end].
func (r DateRange) Resolve(start, end time.Time) (time.Time, time.Time, error) {
	from, to := start, end
	if s := strings.TrimSpace(r.From); s != "" {
		d, err := time.Parse("2006-01-02", s)
		if err != nil {
			return time.Time{}, time.Time{}, ErrInvalidInput
		}
		from = d
	}
	if s := strings.TrimSpace(r.To); s != "" {
		d, err := time.Parse("2006-01-02", s)
		if err != nil {
			return time.Time{}, time.Time{}, ErrInvalidInput
		}
		to = d
	}
	if from.After(to) {
		return time.Time{}, time.Time{}, ErrRangeOrder
	}
	if from.Before(dateOnly(start)) || to.After(dateOnly(end)) {
		return time.Time{}, time.Time{}, ErrRangeOutsideYear
	}
	return from, to, nil
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// Totals is a debit/credit pair in rials.
type Totals struct {
	Debit  int64 `json:"debit"`
	Credit int64 `json:"credit"`
}

func (t Totals) Add(other Totals) Totals {
	return Totals{Debit: t.Debit + other.Debit, Credit: t.Credit + other.Credit}
}

// Net returns absolute balance and which side it sits on.
func Net(debit, credit int64) (amount int64, side BalanceSide) {
	switch {
	case debit > credit:
		return debit - credit, SideDebit
	case credit > debit:
		return credit - debit, SideCredit
	default:
		return 0, SideZero
	}
}

// ClosingFrom combines opening + period into closing totals.
func ClosingFrom(opening, period Totals) Totals {
	return opening.Add(period)
}

type Movement struct {
	LineID           string      `json:"line_id"`
	EntryID          string      `json:"entry_id"`
	EntryNo          int32       `json:"entry_no"`
	EntryDate        string      `json:"entry_date"`
	EntryDescription string      `json:"entry_description"`
	EntryStatus      string      `json:"entry_status"`
	LineNo           int32       `json:"line_no"`
	LineDescription  string      `json:"line_description"`
	TafziliID        *string     `json:"tafzili_id,omitempty"`
	TafziliCode      string      `json:"tafzili_code,omitempty"`
	TafziliName      string      `json:"tafzili_name,omitempty"`
	AccountID        string      `json:"account_id,omitempty"`
	AccountCode      string      `json:"account_code,omitempty"` // segment after the کل code
	AccountName      string      `json:"account_name,omitempty"`
	GroupCode        string      `json:"group_code,omitempty"`
	GroupName        string      `json:"group_name,omitempty"`
	FullCode         string      `json:"full_code,omitempty"`
	Debit            int64       `json:"debit"`
	Credit           int64       `json:"credit"`
	RunningDebit     int64       `json:"running_debit"`
	RunningCredit    int64       `json:"running_credit"`
	RunningBalance   int64       `json:"running_balance"`
	RunningSide      BalanceSide `json:"running_side"`
}

type AccountSummary struct {
	AccountID     string      `json:"account_id"`
	Code          string      `json:"code"`
	Name          string      `json:"name"`
	AccountType   string      `json:"account_type"`
	OpeningDebit  int64       `json:"opening_debit"`
	OpeningCredit int64       `json:"opening_credit"`
	PeriodDebit   int64       `json:"period_debit"`
	PeriodCredit  int64       `json:"period_credit"`
	ClosingDebit  int64       `json:"closing_debit"`
	ClosingCredit int64       `json:"closing_credit"`
	Balance       int64       `json:"balance"`
	BalanceSide   BalanceSide `json:"balance_side"`
}

type AccountLedger struct {
	AccountID      string      `json:"account_id"`
	Code           string      `json:"code"`
	Name           string      `json:"name"`
	AccountType    string      `json:"account_type"`
	FiscalYearID   string      `json:"fiscal_year_id"`
	FiscalYearName string      `json:"fiscal_year_name"`
	FromDate       string      `json:"from_date"`
	ToDate         string      `json:"to_date"`
	OpeningDebit   int64       `json:"opening_debit"`
	OpeningCredit  int64       `json:"opening_credit"`
	OpeningBalance int64       `json:"opening_balance"`
	OpeningSide    BalanceSide `json:"opening_side"`
	PeriodDebit    int64       `json:"period_debit"`
	PeriodCredit   int64       `json:"period_credit"`
	ClosingDebit   int64       `json:"closing_debit"`
	ClosingCredit  int64       `json:"closing_credit"`
	ClosingBalance int64       `json:"closing_balance"`
	ClosingSide    BalanceSide `json:"closing_side"`
	Movements      []Movement  `json:"movements"`
}

// TafziliLedger is the statement of one تفصیلی/شناور across every معین it was posted on.
type TafziliLedger struct {
	TafziliID      string      `json:"tafzili_id"`
	Code           string      `json:"code"`
	Name           string      `json:"name"`
	Kind           string      `json:"kind"` // nested | floating
	FiscalYearID   string      `json:"fiscal_year_id"`
	FiscalYearName string      `json:"fiscal_year_name"`
	FromDate       string      `json:"from_date"`
	ToDate         string      `json:"to_date"`
	OpeningDebit   int64       `json:"opening_debit"`
	OpeningCredit  int64       `json:"opening_credit"`
	OpeningBalance int64       `json:"opening_balance"`
	OpeningSide    BalanceSide `json:"opening_side"`
	PeriodDebit    int64       `json:"period_debit"`
	PeriodCredit   int64       `json:"period_credit"`
	ClosingDebit   int64       `json:"closing_debit"`
	ClosingCredit  int64       `json:"closing_credit"`
	ClosingBalance int64       `json:"closing_balance"`
	ClosingSide    BalanceSide `json:"closing_side"`
	Movements      []Movement  `json:"movements"`
}

// BuildRunning applies opening then each movement in order.
func BuildRunning(opening Totals, moves []Movement) ([]Movement, Totals) {
	run := opening
	out := make([]Movement, len(moves))
	for i, m := range moves {
		run.Debit += m.Debit
		run.Credit += m.Credit
		bal, side := Net(run.Debit, run.Credit)
		m.RunningDebit = run.Debit
		m.RunningCredit = run.Credit
		m.RunningBalance = bal
		m.RunningSide = side
		out[i] = m
	}
	return out, run
}
