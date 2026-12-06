package reports

import "testing"

func TestSignedOnNormal(t *testing.T) {
	if got := SignedOnNormal("asset", 100, 30); got != 70 {
		t.Fatalf("asset debit net: %d", got)
	}
	if got := SignedOnNormal("asset", 10, 40); got != -30 {
		t.Fatalf("asset credit net (contra): %d", got)
	}
	if got := SignedOnNormal("revenue", 0, 500); got != 500 {
		t.Fatalf("revenue: %d", got)
	}
	if got := SignedOnNormal("expense", 200, 0); got != 200 {
		t.Fatalf("expense: %d", got)
	}
	if got := SignedOnNormal("equity", 0, 0); got != 0 {
		t.Fatalf("zero: %d", got)
	}
}

func TestBuildTrialBalanceBalanced(t *testing.T) {
	rows := []TrialRow{
		{
			AccountID: "2", GroupCode: "400", GroupName: "درآمد", LedgerCode: "01", LedgerName: "فروش",
			AccountType: "revenue", Credit: 10_000_000,
		},
		{
			AccountID: "1", GroupCode: "100", GroupName: "دارایی جاری", LedgerCode: "01", LedgerName: "صندوق",
			AccountType: "asset", TafziliCode: "001", TafziliName: "صندوق مرکزی",
			Debit: 12_000_000, Credit: 2_000_000,
		},
		{AccountID: "3", GroupCode: "100", LedgerCode: "02", LedgerName: "بانک", AccountType: "asset"},
	}
	tb := BuildTrialBalance("fy", "1405", rows)
	if !tb.IsBalanced {
		t.Fatalf("expected balanced: %+v", tb)
	}
	if len(tb.Lines) != 2 {
		t.Fatalf("zero-turnover row should be skipped, got %d lines", len(tb.Lines))
	}
	first := tb.Lines[0]
	if first.FullCode != "100-01-001" || first.BalanceDebit != 10_000_000 || first.BalanceCredit != 0 {
		t.Fatalf("first line %+v", first)
	}
	if tb.TotalDebit != 12_000_000 || tb.TotalCredit != 12_000_000 {
		t.Fatalf("turnover dr=%d cr=%d", tb.TotalDebit, tb.TotalCredit)
	}
	if tb.TotalBalanceDebit != 10_000_000 || tb.TotalBalanceCredit != 10_000_000 {
		t.Fatalf("balance dr=%d cr=%d", tb.TotalBalanceDebit, tb.TotalBalanceCredit)
	}
}

func TestTrialBalanceOpeningAndPeriod(t *testing.T) {
	rows := []TrialRow{
		{AccountID: "1", GroupCode: "100", LedgerCode: "01", AccountType: "asset",
			OpeningDebit: 5_000_000, Debit: 1_000_000, Credit: 2_000_000},
		{AccountID: "2", GroupCode: "300", LedgerCode: "01", AccountType: "equity",
			OpeningCredit: 5_000_000, Credit: 0},
		{AccountID: "3", GroupCode: "400", LedgerCode: "01", AccountType: "revenue",
			Debit: 2_000_000, Credit: 1_000_000},
	}
	tb := BuildTrialBalance("fy", "1405", rows)
	if len(tb.Lines) != 3 {
		t.Fatalf("opening-only row must stay, got %d lines", len(tb.Lines))
	}
	if !tb.IsBalanced {
		t.Fatalf("expected balanced: %+v", tb)
	}
	cash := tb.Lines[0]
	if cash.OpeningDebit != 5_000_000 || cash.PeriodDebit != 1_000_000 || cash.PeriodCredit != 2_000_000 ||
		cash.Debit != 6_000_000 || cash.BalanceDebit != 4_000_000 {
		t.Fatalf("cash line %+v", cash)
	}
	if tb.TotalOpeningDebit != 5_000_000 || tb.TotalOpeningCredit != 5_000_000 ||
		tb.TotalPeriodDebit != 3_000_000 || tb.TotalPeriodCredit != 3_000_000 {
		t.Fatalf("totals %+v", tb)
	}
}

func TestCompareCodes(t *testing.T) {
	ordered := []string{"2-01", "100-01", "100-01-001", "100-01-002", "100-01-P-1", "100-02", "100-10"}
	for i := 1; i < len(ordered); i++ {
		if CompareCodes(ordered[i-1], ordered[i]) >= 0 {
			t.Fatalf("%q should sort before %q", ordered[i-1], ordered[i])
		}
	}
}

func TestIncomeAndBalanceSheet(t *testing.T) {
	rows := []AccountRow{
		{
			AccountID: "a", Code: "1101", Name: "صندوق", AccountType: "asset",
			PeriodDebit: 8_000_000, ClosingDebit: 8_000_000,
		},
		{
			AccountID: "e", Code: "3101", Name: "سرمایه", AccountType: "equity",
			PeriodCredit: 5_000_000, ClosingCredit: 5_000_000,
		},
		{
			AccountID: "r", Code: "4101", Name: "فروش", AccountType: "revenue",
			PeriodDebit: 0, PeriodCredit: 10_000_000,
			ClosingDebit: 0, ClosingCredit: 10_000_000,
		},
		{
			AccountID: "x", Code: "5101", Name: "اجاره", AccountType: "expense",
			PeriodDebit: 7_000_000, PeriodCredit: 0,
			ClosingDebit: 7_000_000, ClosingCredit: 0,
		},
	}
	// Cash: +8M from ops; but wait — double entry:
	// Sale: Dr Cash 10M, Cr Revenue 10M
	// Expense: Dr Expense 7M, Cr Cash 7M
	// Capital: Dr Cash 5M, Cr Equity 5M
	// Net cash = 10 - 7 + 5 = 8 ✓
	// NI = 10 - 7 = 3
	// BS: Assets 8 = Equity 5 + NI 3 ✓

	is := BuildIncomeStatement("fy", "1405", rows)
	if is.TotalRevenue != 10_000_000 || is.TotalExpense != 7_000_000 || is.NetIncome != 3_000_000 {
		t.Fatalf("P&L %+v", is)
	}

	bs := BuildBalanceSheet("fy", "1405", rows, is.NetIncome)
	if !bs.IsBalanced {
		t.Fatalf("BS not balanced: assets=%d liabEq=%d ni=%d", bs.TotalAssets, bs.TotalLiabEquity, bs.NetIncome)
	}
	if bs.TotalAssets != 8_000_000 {
		t.Fatalf("assets %d", bs.TotalAssets)
	}
}

func TestBalanceSheetWithCustomGroup(t *testing.T) {
	// Unidentified deposit: Dr Bank 2M, Cr «واریزی نامشخص» 2M (an independent custom group).
	rows := []AccountRow{
		{AccountID: "b", Code: "1102", Name: "بانک", AccountType: "asset", ClosingDebit: 2_000_000},
		{
			AccountID: "u", Code: "9001", Name: "واریزی نامشخص", AccountType: "custom",
			ClosingCredit: 2_000_000, CustomTypeID: "g", CustomTypeName: "نامشخص", Nature: "credit",
		},
	}
	bs := BuildBalanceSheet("fy", "1405", rows, 0)
	if !bs.IsBalanced {
		t.Fatalf("BS not balanced: assets=%d other=%d liabEq=%d", bs.TotalAssets, bs.OtherNetDebit, bs.TotalLiabEquity)
	}
	if len(bs.OtherGroups) != 1 || bs.OtherGroups[0].Total != 2_000_000 || bs.OtherNetDebit != -2_000_000 {
		t.Fatalf("other groups %+v net=%d", bs.OtherGroups, bs.OtherNetDebit)
	}
}

func TestPresentAmount(t *testing.T) {
	a, s := PresentAmount("liability", 0, 100)
	if a != 100 || s != SideCredit {
		t.Fatalf("%d %s", a, s)
	}
}
