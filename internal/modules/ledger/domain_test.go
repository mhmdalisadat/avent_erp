package ledger

import (
	"errors"
	"testing"
	"time"
)

func TestDateRangeResolve(t *testing.T) {
	start := time.Date(2026, 3, 21, 0, 0, 0, 0, time.UTC)
	end := time.Date(2027, 3, 20, 0, 0, 0, 0, time.UTC)

	from, to, err := DateRange{}.Resolve(start, end)
	if err != nil || !from.Equal(start) || !to.Equal(end) {
		t.Fatalf("empty range should be the whole year: %v %v %v", from, to, err)
	}
	from, to, err = DateRange{From: "2026-05-01", To: "2026-06-30"}.Resolve(start, end)
	if err != nil || from.Format("2006-01-02") != "2026-05-01" || to.Format("2006-01-02") != "2026-06-30" {
		t.Fatalf("explicit range: %v %v %v", from, to, err)
	}
	if _, _, err := (DateRange{From: "2026-07-01", To: "2026-06-30"}).Resolve(start, end); !errors.Is(err, ErrRangeOrder) {
		t.Fatalf("reversed range: %v", err)
	}
	if _, _, err := (DateRange{From: "2026-03-01"}).Resolve(start, end); !errors.Is(err, ErrRangeOutsideYear) {
		t.Fatalf("outside year: %v", err)
	}
	if _, _, err := (DateRange{To: "bad"}).Resolve(start, end); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad date: %v", err)
	}
}

func TestNet(t *testing.T) {
	if a, s := Net(100, 30); a != 70 || s != SideDebit {
		t.Fatalf("got %d %s", a, s)
	}
	if a, s := Net(10, 40); a != 30 || s != SideCredit {
		t.Fatalf("got %d %s", a, s)
	}
	if a, s := Net(5, 5); a != 0 || s != SideZero {
		t.Fatalf("got %d %s", a, s)
	}
}

func TestClosingAndRunning(t *testing.T) {
	open := Totals{Debit: 100, Credit: 0}
	period := Totals{Debit: 50, Credit: 20}
	close := ClosingFrom(open, period)
	if close.Debit != 150 || close.Credit != 20 {
		t.Fatalf("%+v", close)
	}

	moves := []Movement{
		{Debit: 50, Credit: 0},
		{Debit: 0, Credit: 20},
	}
	withRun, end := BuildRunning(open, moves)
	if end.Debit != 150 || end.Credit != 20 {
		t.Fatalf("end %+v", end)
	}
	if withRun[0].RunningBalance != 150 || withRun[0].RunningSide != SideDebit {
		t.Fatalf("first %+v", withRun[0])
	}
	if withRun[1].RunningBalance != 130 || withRun[1].RunningSide != SideDebit {
		t.Fatalf("second %+v", withRun[1])
	}
}

func TestOppositeMovementsNetToZero(t *testing.T) {
	open := Totals{}
	moves := []Movement{
		{Debit: 10_000_000, Credit: 0, EntryStatus: "posted"},
		{Debit: 0, Credit: 10_000_000, EntryStatus: "posted"},
	}
	_, end := BuildRunning(open, moves)
	bal, side := Net(end.Debit, end.Credit)
	if bal != 0 || side != SideZero {
		t.Fatalf("expected zero, got %d %s", bal, side)
	}
}
