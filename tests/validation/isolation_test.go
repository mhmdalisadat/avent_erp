package validation_test

import (
	"errors"
	"testing"
	"time"

	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/modules/fiscal"
	"github.com/avent_erp/internal/modules/journal"
	"github.com/avent_erp/internal/modules/ledger"
	"github.com/avent_erp/internal/modules/organization"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/avent_erp/internal/platform/pgerr"
	"github.com/google/uuid"
)

// TestCompanyFiscalYearIsolation: each company has its own fiscal years and each
// fiscal year its own journal entries; nothing crosses those boundaries.
func TestCompanyFiscalYearIsolation(t *testing.T) {
	h := newHarness(t)
	orgA, fyA := h.orgID, h.fyID
	cashA, capA := h.cash, h.capital

	orgBOut, err := h.org.Create(h.ctx, h.userID, organization.CreateOrgInput{Name: "Isolation Org B"})
	if err != nil {
		t.Fatalf("create org B: %v", err)
	}
	orgB := orgBOut.ID
	fyBOut, err := h.fy.Create(h.ctx, h.userID, orgB, fiscal.CreateInput{
		Name: "1405-B", StartDate: "2026-03-21", EndDate: "2027-03-20",
	})
	if err != nil {
		t.Fatalf("create fy B (same dates as A must be allowed): %v", err)
	}
	if _, err := h.fy.Open(h.ctx, h.userID, fyBOut.ID); err != nil {
		t.Fatalf("open fy B: %v", err)
	}
	fyB := fyBOut.ID

	h.orgID = orgB
	cashB := h.mkPostable("1100", "صندوق B", accounts.TypeAsset)
	capB := h.mkPostable("3100", "سرمایه B", accounts.TypeEquity)
	h.orgID = orgA

	create := func(org, fy, debitAcc, creditAcc string) (*journal.Entry, error) {
		return h.je.Create(h.ctx, h.userID, org, journal.UpsertInput{
			FiscalYearID: fy, EntryDate: d, Description: "isolation",
			Lines: []journal.LineInput{h.line(debitAcc, 1_000, 0), h.line(creditAcc, 0, 1_000)},
		})
	}

	entryA, err := create(orgA, fyA, cashA, capA)
	if err != nil {
		t.Fatalf("create A: %v", err)
	}
	entryB, err := create(orgB, fyB, cashB, capB)
	if err != nil {
		t.Fatalf("create B: %v", err)
	}
	if entryA.EntryNo != 1 || entryB.EntryNo != 1 {
		t.Fatalf("entry numbering must be per company+year: A=%d B=%d", entryA.EntryNo, entryB.EntryNo)
	}

	t.Run("create_with_other_company_fiscal_year", func(t *testing.T) {
		if _, err := create(orgA, fyB, cashA, capA); !errors.Is(err, fiscal.ErrNotFound) {
			t.Fatalf("expected fiscal.ErrNotFound, got %v", err)
		}
	})

	t.Run("create_with_other_company_accounts", func(t *testing.T) {
		if _, err := create(orgA, fyA, cashB, capB); !errors.Is(err, journal.ErrInvalidLine) {
			t.Fatalf("expected ErrInvalidLine, got %v", err)
		}
	})

	t.Run("list_scoped_to_company_and_year", func(t *testing.T) {
		list, err := h.je.List(h.ctx, h.userID, orgA, fyA)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 1 || list[0].ID != entryA.ID {
			t.Fatalf("org A list leaked entries: %+v", list)
		}
		if _, err := h.je.List(h.ctx, h.userID, orgA, fyB); !errors.Is(err, fiscal.ErrNotFound) {
			t.Fatalf("expected fiscal.ErrNotFound listing A with B's year, got %v", err)
		}
	})

	t.Run("reports_reject_other_company_year", func(t *testing.T) {
		if _, err := h.rep.TrialBalance(h.ctx, h.userID, orgA, fyB, ledger.DateRange{}); err == nil {
			t.Fatal("expected trial balance with other company's year to fail")
		}
		if _, err := h.led.Summary(h.ctx, h.userID, orgA, fyB); err == nil {
			t.Fatal("expected ledger summary with other company's year to fail")
		}
	})

	t.Run("update_cannot_move_entry_to_another_year", func(t *testing.T) {
		fyA2, err := h.fy.Create(h.ctx, h.userID, orgA, fiscal.CreateInput{
			Name: "1406-A", StartDate: "2027-03-21", EndDate: "2028-03-19",
		})
		if err != nil {
			t.Fatalf("create fy A2: %v", err)
		}
		_, err = h.je.Update(h.ctx, h.userID, entryA.ID, journal.UpsertInput{
			FiscalYearID: fyA2.ID, EntryDate: d, Description: "move",
			Lines: []journal.LineInput{h.line(cashA, 1_000, 0), h.line(capA, 0, 1_000)},
		})
		if !errors.Is(err, journal.ErrFiscalYearMismatch) {
			t.Fatalf("expected ErrFiscalYearMismatch, got %v", err)
		}
		list, err := h.je.List(h.ctx, h.userID, orgA, fyA2.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 0 {
			t.Fatalf("new year must start with no entries, got %d", len(list))
		}
	})

	t.Run("database_rejects_cross_company_year", func(t *testing.T) {
		q := sqlc.New(h.pool)
		_, err := q.CreateJournalEntry(h.ctx, sqlc.CreateJournalEntryParams{
			OrganizationID:  uuid.MustParse(orgA),
			FiscalYearID:    uuid.MustParse(fyB),
			EntryNo:         999,
			EntryDate:       time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC),
			Status:          string(journal.StatusDraft),
			CreatedByUserID: uuid.MustParse(h.userID),
		})
		if !pgerr.IsForeignKeyViolation(err) {
			t.Fatalf("expected FK violation, got %v", err)
		}
	})
}
