package reports

import (
	"net/http"
	"sort"
	"strings"

	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/platform/apperr"
)

type BalanceSide string

const (
	SideDebit  BalanceSide = "debit"
	SideCredit BalanceSide = "credit"
	SideZero   BalanceSide = "zero"
)

var ErrInvalidInput = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "invalid report input", "ورودی گزارش نامعتبر است")

type Totals struct {
	Debit  int64
	Credit int64
}

func (t Totals) Add(other Totals) Totals {
	return Totals{Debit: t.Debit + other.Debit, Credit: t.Credit + other.Credit}
}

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

// NormalSide is the expected balance side for an account type.
func NormalSide(accountType string) BalanceSide {
	switch accountType {
	case "asset", "expense":
		return SideDebit
	case "liability", "equity", "revenue":
		return SideCredit
	default:
		return SideZero
	}
}

// PresentAmount returns the absolute balance on the account's normal side when possible.
// For contra situations (balance on opposite side), amount is still absolute with actual side.
func PresentAmount(accountType string, debit, credit int64) (amount int64, side BalanceSide) {
	return Net(debit, credit)
}

// SignedOnNormal returns +amount when balance sits on the normal side, -amount when opposite.
func SignedOnNormal(accountType string, debit, credit int64) int64 {
	amount, side := Net(debit, credit)
	if amount == 0 {
		return 0
	}
	if side == NormalSide(accountType) {
		return amount
	}
	return -amount
}

// --- Journal book ---

type JournalBookLine struct {
	LineID          string  `json:"line_id"`
	LineNo          int32   `json:"line_no"`
	AccountID       string  `json:"account_id"`
	AccountCode     string  `json:"account_code"`
	AccountName     string  `json:"account_name"`
	AccountType     string  `json:"account_type"`
	TafziliID       *string `json:"tafzili_id,omitempty"`
	TafziliCode     string  `json:"tafzili_code,omitempty"`
	TafziliName     string  `json:"tafzili_name,omitempty"`
	LineDescription string  `json:"line_description"`
	Debit           int64   `json:"debit"`
	Credit          int64   `json:"credit"`
}

type JournalBookEntry struct {
	EntryID          string            `json:"entry_id"`
	EntryNo          int32             `json:"entry_no"`
	EntryDate        string            `json:"entry_date"`
	EntryDescription string            `json:"entry_description"`
	EntryStatus      string            `json:"entry_status"`
	TotalDebit       int64             `json:"total_debit"`
	TotalCredit      int64             `json:"total_credit"`
	Lines            []JournalBookLine `json:"lines"`
}

type JournalBook struct {
	FiscalYearID   string             `json:"fiscal_year_id"`
	FiscalYearName string             `json:"fiscal_year_name"`
	Entries        []JournalBookEntry `json:"entries"`
	TotalDebit     int64              `json:"total_debit"`
	TotalCredit    int64              `json:"total_credit"`
}

// --- Shared account row ---

type AccountRow struct {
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
	// Set when the account has a custom type; Nature is that type's normal side.
	CustomTypeID   string `json:"custom_type_id,omitempty"`
	CustomTypeName string `json:"custom_type_name,omitempty"`
	Nature         string `json:"nature,omitempty"`
}

type GeneralLedger struct {
	FiscalYearID   string       `json:"fiscal_year_id"`
	FiscalYearName string       `json:"fiscal_year_name"`
	Accounts       []AccountRow `json:"accounts"`
}

// --- Trial balance ---

// TrialRow is the turnover of one معین, optionally narrowed to one تفصیلی/شناور.
// Opening* is everything before the range; Debit/Credit is the turnover inside it.
type TrialRow struct {
	AccountID     string
	AccountType   string
	GroupID       string
	GroupCode     string
	GroupName     string
	LedgerCode    string // segment after the کل code
	LedgerName    string
	TafziliID     *string
	TafziliCode   string
	TafziliName   string
	TafziliKind   string // nested | floating
	OpeningDebit  int64
	OpeningCredit int64
	Debit         int64
	Credit        int64
}

type TrialBalanceLine struct {
	FullCode      string  `json:"full_code"`
	AccountID     string  `json:"account_id"`
	AccountType   string  `json:"account_type"`
	GroupID       string  `json:"group_id,omitempty"`
	GroupCode     string  `json:"group_code"`
	GroupName     string  `json:"group_name"`
	LedgerCode    string  `json:"ledger_code"`
	LedgerName    string  `json:"ledger_name"`
	TafziliID     *string `json:"tafzili_id,omitempty"`
	TafziliCode   string  `json:"tafzili_code"`
	TafziliName   string  `json:"tafzili_name"`
	TafziliKind   string  `json:"tafzili_kind,omitempty"`
	OpeningDebit  int64   `json:"opening_debit"`
	OpeningCredit int64   `json:"opening_credit"`
	PeriodDebit   int64   `json:"period_debit"`
	PeriodCredit  int64   `json:"period_credit"`
	Debit         int64   `json:"debit"`  // opening + period
	Credit        int64   `json:"credit"` // opening + period
	BalanceDebit  int64   `json:"balance_debit"`
	BalanceCredit int64   `json:"balance_credit"`
}

type TrialBalance struct {
	FiscalYearID       string             `json:"fiscal_year_id"`
	FiscalYearName     string             `json:"fiscal_year_name"`
	FromDate           string             `json:"from_date,omitempty"`
	ToDate             string             `json:"to_date,omitempty"`
	Lines              []TrialBalanceLine `json:"lines"`
	TotalOpeningDebit  int64              `json:"total_opening_debit"`
	TotalOpeningCredit int64              `json:"total_opening_credit"`
	TotalPeriodDebit   int64              `json:"total_period_debit"`
	TotalPeriodCredit  int64              `json:"total_period_credit"`
	TotalDebit         int64              `json:"total_debit"`
	TotalCredit        int64              `json:"total_credit"`
	TotalBalanceDebit  int64              `json:"total_balance_debit"`
	TotalBalanceCredit int64              `json:"total_balance_credit"`
	IsBalanced         bool               `json:"is_balanced"`
}

// BuildTrialBalance lists opening, period turnover and closing net balance (one side only)
// per معین/تفصیلی, sorted by full code; rows without any amount are skipped.
func BuildTrialBalance(fiscalYearID, fiscalYearName string, rows []TrialRow) TrialBalance {
	tb := TrialBalance{
		FiscalYearID:   fiscalYearID,
		FiscalYearName: fiscalYearName,
		Lines:          make([]TrialBalanceLine, 0, len(rows)),
	}
	for _, r := range rows {
		if r.OpeningDebit == 0 && r.OpeningCredit == 0 && r.Debit == 0 && r.Credit == 0 {
			continue
		}
		line := TrialBalanceLine{
			FullCode:      accounts.FullCode(r.GroupCode, r.LedgerCode, r.TafziliCode),
			AccountID:     r.AccountID,
			AccountType:   r.AccountType,
			GroupID:       r.GroupID,
			GroupCode:     r.GroupCode,
			GroupName:     r.GroupName,
			LedgerCode:    r.LedgerCode,
			LedgerName:    r.LedgerName,
			TafziliID:     r.TafziliID,
			TafziliCode:   r.TafziliCode,
			TafziliName:   r.TafziliName,
			TafziliKind:   r.TafziliKind,
			OpeningDebit:  r.OpeningDebit,
			OpeningCredit: r.OpeningCredit,
			PeriodDebit:   r.Debit,
			PeriodCredit:  r.Credit,
			Debit:         r.OpeningDebit + r.Debit,
			Credit:        r.OpeningCredit + r.Credit,
		}
		switch bal, side := Net(line.Debit, line.Credit); side {
		case SideDebit:
			line.BalanceDebit = bal
		case SideCredit:
			line.BalanceCredit = bal
		}
		tb.TotalOpeningDebit += line.OpeningDebit
		tb.TotalOpeningCredit += line.OpeningCredit
		tb.TotalPeriodDebit += line.PeriodDebit
		tb.TotalPeriodCredit += line.PeriodCredit
		tb.TotalDebit += line.Debit
		tb.TotalCredit += line.Credit
		tb.TotalBalanceDebit += line.BalanceDebit
		tb.TotalBalanceCredit += line.BalanceCredit
		tb.Lines = append(tb.Lines, line)
	}
	sort.SliceStable(tb.Lines, func(i, j int) bool {
		return CompareCodes(tb.Lines[i].FullCode, tb.Lines[j].FullCode) < 0
	})
	tb.IsBalanced = tb.TotalDebit == tb.TotalCredit && tb.TotalBalanceDebit == tb.TotalBalanceCredit
	return tb
}

// CompareCodes orders full codes segment by segment, numerically when both segments are digits.
func CompareCodes(a, b string) int {
	as, bs := codeSegments(a), codeSegments(b)
	for i := 0; i < len(as) && i < len(bs); i++ {
		if c := compareSegment(as[i], bs[i]); c != 0 {
			return c
		}
	}
	return len(as) - len(bs)
}

func codeSegments(code string) []string {
	return strings.FieldsFunc(code, func(r rune) bool {
		return r == ' ' || string(r) == accounts.CodeSep
	})
}

func compareSegment(a, b string) int {
	if isDigits(a) && isDigits(b) {
		ta, tb := strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
		if len(ta) != len(tb) {
			return len(ta) - len(tb)
		}
		if c := strings.Compare(ta, tb); c != 0 {
			return c
		}
	}
	return strings.Compare(a, b)
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// --- Income statement ---

type StatementLine struct {
	AccountID string `json:"account_id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Amount    int64  `json:"amount"`
}

type IncomeStatement struct {
	FiscalYearID   string          `json:"fiscal_year_id"`
	FiscalYearName string          `json:"fiscal_year_name"`
	Revenues       []StatementLine `json:"revenues"`
	TotalRevenue   int64           `json:"total_revenue"`
	Expenses       []StatementLine `json:"expenses"`
	TotalExpense   int64           `json:"total_expense"`
	NetIncome      int64           `json:"net_income"`
}

// BuildIncomeStatement uses period activity: revenue (credit-normal) − expense (debit-normal).
func BuildIncomeStatement(fiscalYearID, fiscalYearName string, rows []AccountRow) IncomeStatement {
	is := IncomeStatement{
		FiscalYearID:   fiscalYearID,
		FiscalYearName: fiscalYearName,
		Revenues:       []StatementLine{},
		Expenses:       []StatementLine{},
	}
	for _, r := range rows {
		switch r.AccountType {
		case "revenue":
			amt := SignedOnNormal("revenue", r.PeriodDebit, r.PeriodCredit)
			if amt == 0 {
				continue
			}
			is.Revenues = append(is.Revenues, StatementLine{
				AccountID: r.AccountID, Code: r.Code, Name: r.Name, Amount: amt,
			})
			is.TotalRevenue += amt
		case "expense":
			amt := SignedOnNormal("expense", r.PeriodDebit, r.PeriodCredit)
			if amt == 0 {
				continue
			}
			is.Expenses = append(is.Expenses, StatementLine{
				AccountID: r.AccountID, Code: r.Code, Name: r.Name, Amount: amt,
			})
			is.TotalExpense += amt
		}
	}
	is.NetIncome = is.TotalRevenue - is.TotalExpense
	return is
}

// --- Balance sheet ---

type BalanceSheet struct {
	FiscalYearID     string          `json:"fiscal_year_id"`
	FiscalYearName   string          `json:"fiscal_year_name"`
	Assets           []StatementLine `json:"assets"`
	TotalAssets      int64           `json:"total_assets"`
	Liabilities      []StatementLine `json:"liabilities"`
	TotalLiabilities int64           `json:"total_liabilities"`
	Equity           []StatementLine `json:"equity"`
	TotalEquity      int64           `json:"total_equity"`
	NetIncome        int64           `json:"net_income"`
	TotalLiabEquity  int64           `json:"total_liabilities_and_equity"`
	OtherGroups      []OtherGroup    `json:"other_groups"`
	OtherNetDebit    int64           `json:"other_net_debit"`
	IsBalanced       bool            `json:"is_balanced"`
}

// OtherGroup is an organization-defined group outside the six standard ones (account_type "custom").
type OtherGroup struct {
	CustomTypeID string          `json:"custom_type_id"`
	Name         string          `json:"name"`
	Nature       string          `json:"nature"`
	Lines        []StatementLine `json:"lines"` // amounts signed on the group's nature
	Total        int64           `json:"total"` // signed on the group's nature
	NetDebit     int64           `json:"net_debit"`
}

// SignedOnNature is +amount on the nature's side, -amount opposite; "none" reads as debit.
func SignedOnNature(nature string, debit, credit int64) int64 {
	if nature == "credit" {
		return credit - debit
	}
	return debit - credit
}

// BuildBalanceSheet: Assets + net debit of other groups = Liabilities + Equity + period Net Income.
func BuildBalanceSheet(fiscalYearID, fiscalYearName string, rows []AccountRow, netIncome int64) BalanceSheet {
	bs := BalanceSheet{
		FiscalYearID:   fiscalYearID,
		FiscalYearName: fiscalYearName,
		Assets:         []StatementLine{},
		Liabilities:    []StatementLine{},
		Equity:         []StatementLine{},
		OtherGroups:    []OtherGroup{},
		NetIncome:      netIncome,
	}
	groupIdx := map[string]int{}
	for _, r := range rows {
		switch r.AccountType {
		case "custom":
			net := r.ClosingDebit - r.ClosingCredit
			if net == 0 {
				continue
			}
			i, ok := groupIdx[r.CustomTypeID]
			if !ok {
				i = len(bs.OtherGroups)
				groupIdx[r.CustomTypeID] = i
				bs.OtherGroups = append(bs.OtherGroups, OtherGroup{
					CustomTypeID: r.CustomTypeID, Name: r.CustomTypeName, Nature: r.Nature, Lines: []StatementLine{},
				})
			}
			g := &bs.OtherGroups[i]
			amt := SignedOnNature(g.Nature, r.ClosingDebit, r.ClosingCredit)
			g.Lines = append(g.Lines, StatementLine{AccountID: r.AccountID, Code: r.Code, Name: r.Name, Amount: amt})
			g.Total += amt
			g.NetDebit += net
			bs.OtherNetDebit += net
		case "asset":
			amt := SignedOnNormal("asset", r.ClosingDebit, r.ClosingCredit)
			if amt == 0 {
				continue
			}
			bs.Assets = append(bs.Assets, StatementLine{
				AccountID: r.AccountID, Code: r.Code, Name: r.Name, Amount: amt,
			})
			bs.TotalAssets += amt
		case "liability":
			amt := SignedOnNormal("liability", r.ClosingDebit, r.ClosingCredit)
			if amt == 0 {
				continue
			}
			bs.Liabilities = append(bs.Liabilities, StatementLine{
				AccountID: r.AccountID, Code: r.Code, Name: r.Name, Amount: amt,
			})
			bs.TotalLiabilities += amt
		case "equity":
			amt := SignedOnNormal("equity", r.ClosingDebit, r.ClosingCredit)
			if amt == 0 {
				continue
			}
			bs.Equity = append(bs.Equity, StatementLine{
				AccountID: r.AccountID, Code: r.Code, Name: r.Name, Amount: amt,
			})
			bs.TotalEquity += amt
		}
	}
	sort.SliceStable(bs.OtherGroups, func(i, j int) bool { return bs.OtherGroups[i].Name < bs.OtherGroups[j].Name })
	bs.TotalLiabEquity = bs.TotalLiabilities + bs.TotalEquity + bs.NetIncome
	bs.IsBalanced = bs.TotalAssets+bs.OtherNetDebit == bs.TotalLiabEquity
	return bs
}

// ClosingFrom opening + period.
func ClosingFrom(opening, period Totals) Totals {
	return opening.Add(period)
}
