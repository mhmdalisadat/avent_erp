package identity

import "testing"

func TestNormalizePhone(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"09121234567", "09121234567", true},
		{"9121234567", "09121234567", true},
		{"989121234567", "09121234567", true},
		{" 0912-123-4567 ", "09121234567", true},
		{"123", "", false},
		{"", "", false},
		{"abcdefghij", "", false},
		{"۰۹۱۲۱۲۳۴۵۶۷", "09121234567", true},
	}
	for _, tc := range tests {
		got, ok := normalizePhone(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("normalizePhone(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}
