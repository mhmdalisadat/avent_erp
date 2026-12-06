package fiscal

import (
	"testing"
	"time"
)

func TestValidateDates(t *testing.T) {
	fy := FiscalYear{
		StartDate: NewDate(time.Date(2026, 3, 21, 0, 0, 0, 0, time.UTC)),
		EndDate:   NewDate(time.Date(2027, 3, 20, 0, 0, 0, 0, time.UTC)),
	}
	if err := fy.ValidateDates(); err != nil {
		t.Fatalf("expected valid range: %v", err)
	}
	fy.EndDate = fy.StartDate
	if err := fy.ValidateDates(); err == nil {
		t.Fatal("expected invalid equal dates")
	}
}

func TestCanOpenClose(t *testing.T) {
	fy := FiscalYear{Status: StatusDraft}
	if err := fy.CanOpen(); err != nil {
		t.Fatalf("draft should open: %v", err)
	}
	if err := fy.CanClose(); err == nil {
		t.Fatal("draft should not close")
	}
	fy.Status = StatusOpen
	if err := fy.CanClose(); err != nil {
		t.Fatalf("open should close: %v", err)
	}
	if err := fy.CanOpen(); err == nil {
		t.Fatal("open should not open again")
	}
	fy.Status = StatusClosed
	if err := fy.CanOpen(); err != nil {
		t.Fatalf("closed should reopen: %v", err)
	}
	if err := fy.CanClose(); err == nil {
		t.Fatal("closed should not close again")
	}
}
