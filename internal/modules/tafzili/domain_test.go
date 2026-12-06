package tafzili

import (
	"testing"

	"github.com/avent_erp/internal/modules/accounts"
)

func TestAllowedOnLedger(t *testing.T) {
	ledger := "ledger-a"
	other := "ledger-b"
	cases := []struct {
		name   string
		owner  *string
		mode   accounts.TafziliMode
		expect bool
	}{
		{"floating tafzili on floating ledger", nil, accounts.TafziliFloating, true},
		{"nested tafzili on floating ledger", &ledger, accounts.TafziliFloating, false},
		{"own nested tafzili on nested ledger", &ledger, accounts.TafziliNested, true},
		{"other ledger's tafzili on nested ledger", &other, accounts.TafziliNested, false},
		{"floating tafzili on nested ledger", nil, accounts.TafziliNested, false},
	}
	for _, c := range cases {
		if got := AllowedOnLedger(c.owner, ledger, c.mode); got != c.expect {
			t.Fatalf("%s: got %v want %v", c.name, got, c.expect)
		}
	}
}
