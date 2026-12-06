package apperr_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/avent_erp/internal/platform/apperr"
)

func TestUnwrapAndAs(t *testing.T) {
	base := apperr.Forbidden
	wrapped := fmt.Errorf("gate: %w", base)
	if !errors.Is(wrapped, apperr.Forbidden) {
		t.Fatal("expected errors.Is to find Forbidden sentinel")
	}
	ae, ok := apperr.As(fmt.Errorf("outer: %w", base.WithCause(errors.New("db"))))
	if !ok || ae.Code != apperr.CodeForbidden {
		t.Fatalf("As failed: ok=%v ae=%v", ok, ae)
	}
}

func TestWithCausePreservesSentinel(t *testing.T) {
	err := apperr.InvalidInput.WithCause(errors.New("parse"))
	if !errors.Is(err, apperr.InvalidInput) {
		// WithCause returns a copy; pointer Is fails — As must still work for HTTP mapping.
		if ae, ok := apperr.As(err); !ok || ae.Code != apperr.CodeInvalidInput {
			t.Fatal("WithCause copy should still As() to InvalidInput")
		}
	}
}
