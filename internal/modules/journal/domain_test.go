package journal

import (
	"errors"
	"testing"
)

func TestValidateLine(t *testing.T) {
	if err := ValidateLine(100, 0); err != nil {
		t.Fatal(err)
	}
	if err := ValidateLine(0, 50); err != nil {
		t.Fatal(err)
	}
	if err := ValidateLine(0, 0); !errors.Is(err, ErrInvalidLine) {
		t.Fatalf("got %v", err)
	}
	if err := ValidateLine(10, 10); !errors.Is(err, ErrInvalidLine) {
		t.Fatalf("got %v", err)
	}
	if err := ValidateLine(-1, 0); !errors.Is(err, ErrInvalidLine) {
		t.Fatalf("got %v", err)
	}
}

func TestValidateBalance(t *testing.T) {
	ok := []Line{
		{Debit: 10_000_000, Credit: 0},
		{Debit: 0, Credit: 10_000_000},
	}
	d, c, err := ValidateBalance(ok)
	if err != nil || d != c || d != 10_000_000 {
		t.Fatalf("d=%d c=%d err=%v", d, c, err)
	}

	tid := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	withTafzili := []Line{
		{AccountID: "ledger-a", TafziliID: &tid, Debit: 100, Credit: 0},
		{AccountID: "ledger-b", Debit: 0, Credit: 100},
	}
	if _, _, err := ValidateBalance(withTafzili); err != nil {
		t.Fatalf("optional tafzili_id must not affect balance: %v", err)
	}

	if _, _, err := ValidateBalance([]Line{{Debit: 1, Credit: 0}}); !errors.Is(err, ErrTooFewLines) {
		t.Fatalf("got %v", err)
	}
	if _, _, err := ValidateBalance([]Line{
		{Debit: 100, Credit: 0},
		{Debit: 0, Credit: 50},
	}); !errors.Is(err, ErrUnbalanced) {
		t.Fatalf("got %v", err)
	}
}

func TestTransitions(t *testing.T) {
	draft := Entry{Status: StatusDraft}
	if err := draft.CanPost(); err != nil {
		t.Fatal(err)
	}
	if err := draft.CanUpdate(); err != nil {
		t.Fatalf("draft should be editable: %v", err)
	}
	if err := draft.CanDelete(); err != nil {
		t.Fatalf("draft should be deletable: %v", err)
	}

	posted := Entry{Status: StatusPosted}
	if err := posted.CanUpdate(); err != nil {
		t.Fatalf("posted should be editable: %v", err)
	}
	if err := posted.CanDelete(); err != nil {
		t.Fatalf("posted should be deletable: %v", err)
	}
	if err := posted.CanPost(); !errors.Is(err, ErrNotDraft) {
		t.Fatalf("posted post: %v", err)
	}

	unknown := Entry{Status: "reversed"}
	if err := unknown.CanDelete(); !errors.Is(err, ErrNotEditable) {
		t.Fatalf("unknown status delete: %v", err)
	}
}

func TestRequireSameFiscalYear(t *testing.T) {
	e := Entry{FiscalYearID: "fy-1"}
	if err := e.RequireSameFiscalYear(""); err != nil {
		t.Fatalf("empty means unchanged: %v", err)
	}
	if err := e.RequireSameFiscalYear("fy-1"); err != nil {
		t.Fatal(err)
	}
	if err := e.RequireSameFiscalYear("fy-2"); !errors.Is(err, ErrFiscalYearMismatch) {
		t.Fatalf("got %v", err)
	}
}
