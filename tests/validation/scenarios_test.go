package validation_test

import (
	"errors"
	"testing"

	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/modules/fiscal"
	"github.com/avent_erp/internal/modules/journal"
	"github.com/avent_erp/internal/modules/ledger"
	"github.com/avent_erp/internal/modules/tafzili"
)

const d = "2026-04-15"

// TestAccountingScenarios runs Phase 7 real-world paths on a live database.
func TestAccountingScenarios(t *testing.T) {
	h := newHarness(t)

	t.Run("01_opening", func(t *testing.T) {
		h.t = t
		h.postJE(d, "افتتاحیه", []journal.LineInput{
			h.line(h.cash, 50_000_000, 0),
			h.line(h.capital, 0, 50_000_000),
		})
		tb, err := h.rep.TrialBalance(h.ctx, h.userID, h.orgID, h.fyID, ledger.DateRange{})
		if err != nil {
			t.Fatal(err)
		}
		if !tb.IsBalanced {
			t.Fatalf("TB not balanced after opening: %+v", tb)
		}
		bs, err := h.rep.BalanceSheet(h.ctx, h.userID, h.orgID, h.fyID)
		if err != nil {
			t.Fatal(err)
		}
		if !bs.IsBalanced || bs.TotalAssets != 50_000_000 {
			t.Fatalf("BS after opening: assets=%d balanced=%v ni=%d", bs.TotalAssets, bs.IsBalanced, bs.NetIncome)
		}
	})

	t.Run("02_bank_capital", func(t *testing.T) {
		h.t = t
		h.postJE(d, "واریز سرمایه به بانک", []journal.LineInput{
			h.line(h.bank, 20_000_000, 0),
			h.line(h.capital, 0, 20_000_000),
		})
	})

	t.Run("03_purchase_credit", func(t *testing.T) {
		h.t = t
		h.postJE(d, "خرید نسیه کالا", []journal.LineInput{
			h.line(h.inventory, 20_000_000, 0),
			h.line(h.payable, 0, 20_000_000),
		})
	})

	var saleID string
	t.Run("04_cash_sale", func(t *testing.T) {
		h.t = t
		e := h.postJE(d, "فروش نقدی", []journal.LineInput{
			h.line(h.cash, 30_000_000, 0),
			h.line(h.sales, 0, 30_000_000),
		})
		saleID = e.ID
	})

	t.Run("05_receipt_from_payable", func(t *testing.T) {
		h.t = t
		// Receipt equivalent via journal: Dr cash / Cr payable
		h.postJE(d, "دریافت از بستانکار", []journal.LineInput{
			h.line(h.cash, 5_000_000, 0),
			h.line(h.payable, 0, 5_000_000),
		})
	})

	t.Run("06_payment_to_payable", func(t *testing.T) {
		h.t = t
		h.postJE(d, "پرداخت به بستانکار", []journal.LineInput{
			h.line(h.payable, 3_000_000, 0),
			h.line(h.bank, 0, 3_000_000),
		})
	})

	t.Run("07_expense", func(t *testing.T) {
		h.t = t
		h.postJE(d, "هزینه عملیاتی", []journal.LineInput{
			h.line(h.opex, 2_000_000, 0),
			h.line(h.bank, 0, 2_000_000),
		})
	})

	t.Run("08_transfer_bank_to_cash", func(t *testing.T) {
		h.t = t
		h.postJE(d, "انتقال بانک به صندوق", []journal.LineInput{
			h.line(h.cash, 4_000_000, 0),
			h.line(h.bank, 0, 4_000_000),
		})
	})

	t.Run("09_reports_before_delete", func(t *testing.T) {
		h.t = t
		tb, err := h.rep.TrialBalance(h.ctx, h.userID, h.orgID, h.fyID, ledger.DateRange{})
		if err != nil {
			t.Fatal(err)
		}
		if !tb.IsBalanced {
			t.Fatalf("TB unbalanced: dr=%d cr=%d", tb.TotalBalanceDebit, tb.TotalBalanceCredit)
		}

		is, err := h.rep.IncomeStatement(h.ctx, h.userID, h.orgID, h.fyID)
		if err != nil {
			t.Fatal(err)
		}
		if is.TotalRevenue != 30_000_000 || is.TotalExpense != 2_000_000 || is.NetIncome != 28_000_000 {
			t.Fatalf("P&L unexpected: %+v", is)
		}

		bs, err := h.rep.BalanceSheet(h.ctx, h.userID, h.orgID, h.fyID)
		if err != nil {
			t.Fatal(err)
		}
		if !bs.IsBalanced {
			t.Fatalf("BS unbalanced: assets=%d liab+eq+ni=%d", bs.TotalAssets, bs.TotalLiabEquity)
		}

		sum, err := h.led.Summary(h.ctx, h.userID, h.orgID, h.fyID)
		if err != nil {
			t.Fatal(err)
		}
		if len(sum) == 0 {
			t.Fatal("ledger summary empty")
		}

		book, err := h.rep.JournalBook(h.ctx, h.userID, h.orgID, h.fyID)
		if err != nil {
			t.Fatal(err)
		}
		if len(book.Entries) < 6 {
			t.Fatalf("journal book too short: %d", len(book.Entries))
		}
	})

	t.Run("10_delete_sale", func(t *testing.T) {
		h.t = t
		if saleID == "" {
			t.Fatal("missing sale id")
		}
		if err := h.je.Delete(h.ctx, h.userID, saleID); err != nil {
			t.Fatal(err)
		}
		if _, err := h.je.Get(h.ctx, h.userID, saleID); !errors.Is(err, journal.ErrNotFound) {
			t.Fatalf("deleted entry still readable: %v", err)
		}

		is, err := h.rep.IncomeStatement(h.ctx, h.userID, h.orgID, h.fyID)
		if err != nil {
			t.Fatal(err)
		}
		if is.TotalRevenue != 0 || is.TotalExpense != 2_000_000 || is.NetIncome != -2_000_000 {
			t.Fatalf("P&L after delete: %+v", is)
		}
		bs, err := h.rep.BalanceSheet(h.ctx, h.userID, h.orgID, h.fyID)
		if err != nil {
			t.Fatal(err)
		}
		if !bs.IsBalanced {
			t.Fatalf("BS after delete unbalanced: assets=%d = %d", bs.TotalAssets, bs.TotalLiabEquity)
		}
	})

	t.Run("10b_floating_tafzili", func(t *testing.T) {
		h.t = t
		item, err := h.taf.Create(h.ctx, h.userID, h.orgID, tafzili.CreateInput{
			Code: "P-1", Name: "شخص الف",
		})
		if err != nil {
			t.Fatal(err)
		}
		tid := item.ID
		e := h.postJE(d, "تفصیلی شناور روی دو معین", []journal.LineInput{
			{AccountID: h.cash, TafziliID: &tid, Debit: 1_000, Credit: 0},
			{AccountID: h.payable, TafziliID: &tid, Debit: 0, Credit: 1_000},
		})
		if len(e.Lines) != 2 || e.Lines[0].TafziliID == nil || *e.Lines[0].TafziliID != tid {
			t.Fatalf("floating tafzili not stored: %+v", e.Lines)
		}
		if e.Lines[1].TafziliID == nil || *e.Lines[1].TafziliID != tid {
			t.Fatalf("same tafzili on other ledger: %+v", e.Lines[1])
		}

		st, err := h.led.TafziliLedger(h.ctx, h.userID, h.orgID, tid, h.fyID, ledger.DateRange{})
		if err != nil {
			t.Fatal(err)
		}
		if len(st.Movements) != 2 || st.Kind != "floating" {
			t.Fatalf("tafzili statement should list both ledgers: %+v", st)
		}
		if st.Movements[0].AccountID == st.Movements[1].AccountID {
			t.Fatalf("movements should come from two ledgers: %+v", st.Movements)
		}
		if st.PeriodDebit != 1_000 || st.PeriodCredit != 1_000 || st.ClosingBalance != 0 {
			t.Fatalf("tafzili statement totals: %+v", st)
		}
	})

	t.Run("10c_nested_tafzili", func(t *testing.T) {
		h.t = t
		payable, err := h.acc.Get(h.ctx, h.userID, h.payable)
		if err != nil {
			t.Fatal(err)
		}
		suppliers, err := h.acc.Create(h.ctx, h.userID, h.orgID, accounts.CreateInput{
			Code: "2200", Name: "تأمین‌کنندگان", AccountType: accounts.TypeLiability,
			Level: accounts.LevelLedger, ParentID: payable.ParentID, TafziliMode: accounts.TafziliNested,
		})
		if err != nil {
			t.Fatal(err)
		}
		ledgerID := suppliers.ID
		nested, err := h.taf.Create(h.ctx, h.userID, h.orgID, tafzili.CreateInput{
			Code: "001", Name: "تأمین‌کننده الف", AccountID: &ledgerID,
		})
		if err != nil {
			t.Fatal(err)
		}
		nid := nested.ID

		takenCode := payable.Code
		if _, err := h.acc.Update(h.ctx, h.userID, ledgerID, accounts.UpdateInput{Code: &takenCode}); !errors.Is(err, accounts.ErrLedgerCodeTaken) {
			t.Fatalf("ledger code edit to a sibling's code: expected ErrLedgerCodeTaken, got %v", err)
		}
		newTafCode := "002"
		edited, err := h.taf.Update(h.ctx, h.userID, nid, tafzili.UpdateInput{Code: &newTafCode})
		if err != nil || edited.Code != "002" {
			t.Fatalf("nested tafzili code edit: %+v %v", edited, err)
		}

		h.postJE(d, "تفصیلی زیرمجموعه روی معین خودش", []journal.LineInput{
			{AccountID: h.cash, Debit: 500, Credit: 0},
			{AccountID: ledgerID, TafziliID: &nid, Debit: 0, Credit: 500},
		})

		floating, err := h.taf.Create(h.ctx, h.userID, h.orgID, tafzili.CreateInput{Code: "P-2", Name: "شخص ب"})
		if err != nil {
			t.Fatal(err)
		}
		fid := floating.ID
		reject := func(name string, lines []journal.LineInput) {
			_, err := h.je.Create(h.ctx, h.userID, h.orgID, journal.UpsertInput{
				FiscalYearID: h.fyID, EntryDate: d, Description: name, Lines: lines,
			})
			if !errors.Is(err, tafzili.ErrNotAllowed) {
				t.Fatalf("%s: expected ErrNotAllowed, got %v", name, err)
			}
		}
		reject("floating tafzili on nested ledger", []journal.LineInput{
			{AccountID: h.cash, Debit: 1, Credit: 0},
			{AccountID: ledgerID, TafziliID: &fid, Debit: 0, Credit: 1},
		})
		reject("nested tafzili on floating ledger", []journal.LineInput{
			{AccountID: h.cash, TafziliID: &nid, Debit: 1, Credit: 0},
			{AccountID: ledgerID, Debit: 0, Credit: 1},
		})

		floatingMode := accounts.TafziliFloating
		if _, err := h.acc.Update(h.ctx, h.userID, ledgerID, accounts.UpdateInput{TafziliMode: &floatingMode}); !errors.Is(err, accounts.ErrTafziliModeLocked) {
			t.Fatalf("mode change with nested tafzili: expected ErrTafziliModeLocked, got %v", err)
		}
	})

	t.Run("11_close_fiscal_year", func(t *testing.T) {
		h.t = t
		closed, err := h.fy.Close(h.ctx, h.userID, h.fyID)
		if err != nil {
			t.Fatal(err)
		}
		if closed.Status != fiscal.StatusClosed {
			t.Fatalf("status=%s", closed.Status)
		}

		_, err = h.je.Create(h.ctx, h.userID, h.orgID, journal.UpsertInput{
			FiscalYearID: h.fyID,
			EntryDate:    d,
			Description:  "باید رد شود",
			Lines: []journal.LineInput{
				h.line(h.cash, 1, 0),
				h.line(h.capital, 0, 1),
			},
		})
		if err == nil {
			t.Fatal("expected create on closed FY to fail")
		}
		if !errors.Is(err, fiscal.ErrFiscalNotOpen) {
			t.Fatalf("expected ErrFiscalNotOpen, got %v", err)
		}

		tb, err := h.rep.TrialBalance(h.ctx, h.userID, h.orgID, h.fyID, ledger.DateRange{})
		if err != nil {
			t.Fatal(err)
		}
		if !tb.IsBalanced {
			t.Fatal("TB should remain balanced after close")
		}
	})
}
