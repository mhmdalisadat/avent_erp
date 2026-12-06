package accounts

import (
	"errors"
	"testing"
)

func TestValidTypeLevel(t *testing.T) {
	if !ValidType(TypeAsset) || !ValidType(TypeMemorandum) || ValidType("foo") {
		t.Fatal("ValidType")
	}
	if !ValidLevel(LevelGroup) || ValidLevel("detail") {
		t.Fatal("ValidLevel")
	}
	if !IsPostableLevel(LevelLedger) || IsPostableLevel(LevelGroup) {
		t.Fatal("IsPostableLevel")
	}
}

func TestNature(t *testing.T) {
	want := map[AccountType]Nature{
		TypeAsset: NatureDebit, TypeExpense: NatureDebit,
		TypeLiability: NatureCredit, TypeEquity: NatureCredit, TypeRevenue: NatureCredit,
		TypeMemorandum: NatureNone,
	}
	for typ, n := range want {
		if got := DefaultNature(typ); got != n {
			t.Fatalf("DefaultNature(%s) = %s, want %s", typ, got, n)
		}
	}
	if !ValidNature(NatureNone) || ValidNature("") || ValidNature("both") {
		t.Fatal("ValidNature")
	}
}

func TestChildLevelOf(t *testing.T) {
	if l, ok := ChildLevelOf(LevelGroup); !ok || l != LevelLedger {
		t.Fatal("group -> ledger")
	}
	if _, ok := ChildLevelOf(LevelLedger); ok {
		t.Fatal("ledger has no child")
	}
}

func TestLedgerSegment(t *testing.T) {
	cases := []struct{ parent, code, want string }{
		{"100", "01", "01"},
		{"100", "10001", "01"},
		{"1000", "1100", "1100"},
		{"100", "100", "100"},
	}
	for _, c := range cases {
		if got := LedgerSegment(c.parent, c.code); got != c.want {
			t.Fatalf("LedgerSegment(%q, %q) = %q, want %q", c.parent, c.code, got, c.want)
		}
	}
}

func TestResolveTafziliMode(t *testing.T) {
	if m, err := ResolveTafziliMode(LevelLedger, ""); err != nil || m != TafziliFloating {
		t.Fatalf("empty -> floating: %v %v", m, err)
	}
	if m, err := ResolveTafziliMode(LevelLedger, TafziliNested); err != nil || m != TafziliNested {
		t.Fatalf("ledger nested: %v %v", m, err)
	}
	if _, err := ResolveTafziliMode(LevelGroup, TafziliNested); !errors.Is(err, ErrInvalidTafziliMode) {
		t.Fatalf("group nested: %v", err)
	}
	if _, err := ResolveTafziliMode(LevelLedger, "foo"); !errors.Is(err, ErrInvalidTafziliMode) {
		t.Fatalf("unknown mode: %v", err)
	}
}

func TestValidateHierarchyRoot(t *testing.T) {
	if err := ValidateHierarchy(LevelGroup, TypeAsset, nil); err != nil {
		t.Fatal(err)
	}
	if err := ValidateHierarchy(LevelLedger, TypeAsset, nil); !errors.Is(err, ErrInvalidParent) {
		t.Fatalf("root must be group: %v", err)
	}
}

func TestValidateHierarchyChild(t *testing.T) {
	parent := &Account{Level: LevelGroup, AccountType: TypeAsset, IsActive: true}
	if err := ValidateHierarchy(LevelLedger, TypeAsset, parent); err != nil {
		t.Fatal(err)
	}
	if err := ValidateHierarchy(LevelGroup, TypeAsset, parent); !errors.Is(err, ErrInvalidParent) {
		t.Fatalf("skip level: %v", err)
	}
	if err := ValidateHierarchy(LevelLedger, TypeLiability, parent); !errors.Is(err, ErrInvalidParent) {
		t.Fatalf("type mismatch: %v", err)
	}
	parent.IsActive = false
	if err := ValidateHierarchy(LevelLedger, TypeAsset, parent); !errors.Is(err, ErrInvalidParent) {
		t.Fatalf("inactive parent: %v", err)
	}
}
