package tafzili

import (
	"net/http"
	"time"

	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/platform/apperr"
)

type Item struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	AccountID      *string   `json:"account_id,omitempty"` // set: nested under this معین; nil: floating catalog
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// LedgerLink records that a tafzili has been posted together with a ledger (معین) account.
type LedgerLink struct {
	AccountID string `json:"account_id"`
	TafziliID string `json:"tafzili_id"`
}

// LinePair is one journal line's (معین, تفصیلی) combination.
type LinePair struct {
	AccountID string
	TafziliID string
}

var (
	ErrInvalidInput  = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "invalid tafzili input", "اطلاعات تفصیلی نامعتبر است")
	ErrNotFound      = apperr.New(apperr.CodeTafziliNotFound, http.StatusNotFound, "tafzili not found", "تفصیلی یافت نشد")
	ErrNotActive     = apperr.New(apperr.CodeInvalidLine, http.StatusBadRequest, "tafzili is not active", "تفصیلی فعال نیست")
	ErrInvalidLedger = apperr.New(apperr.CodeInvalidParent, http.StatusBadRequest,
		"nested tafzili needs an active ledger account in nested mode",
		"تفصیلی زیرمجموعه فقط زیر معین فعال با نوع «زیرمجموعه» تعریف می‌شود")
	ErrNotAllowed = apperr.New(apperr.CodeTafziliNotAllowed, http.StatusBadRequest,
		"tafzili is not allowed on this ledger account",
		"این تفصیلی برای این معین مجاز نیست")
)

// AllowedOnLedger: a nested معین accepts only its own تفصیلی; a floating معین only floating ones.
func AllowedOnLedger(tafziliAccountID *string, ledgerID string, mode accounts.TafziliMode) bool {
	if mode == accounts.TafziliNested {
		return tafziliAccountID != nil && *tafziliAccountID == ledgerID
	}
	return tafziliAccountID == nil
}
