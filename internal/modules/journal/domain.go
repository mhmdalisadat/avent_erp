package journal

import (
	"net/http"
	"time"

	"github.com/avent_erp/internal/platform/apperr"
)

type Status string

const (
	StatusDraft  Status = "draft"
	StatusPosted Status = "posted"
)

type Entry struct {
	ID              string     `json:"id"`
	OrganizationID  string     `json:"organization_id"`
	FiscalYearID    string     `json:"fiscal_year_id"`
	EntryNo         int32      `json:"entry_no"`
	EntryDate       string     `json:"entry_date"`
	Description     string     `json:"description"`
	Status          Status     `json:"status"`
	CreatedByUserID string     `json:"created_by_user_id"`
	PostedAt        *time.Time `json:"posted_at,omitempty"`
	PostedByUserID  *string    `json:"posted_by_user_id,omitempty"`
	TotalDebit      int64      `json:"total_debit"`
	TotalCredit     int64      `json:"total_credit"`
	Source          *Source    `json:"source,omitempty"`
	Lines           []Line     `json:"lines,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// Source is the invoice or stock conversion that issued an entry; such an entry changes only
// through that document.
type Source struct {
	Kind string `json:"kind" example:"sale" enums:"sale,purchase,conversion"`
	ID   string `json:"id"`
	No   int32  `json:"no"`
}

type Line struct {
	ID          string  `json:"id"`
	EntryID     string  `json:"entry_id"`
	LineNo      int32   `json:"line_no"`
	AccountID   string  `json:"account_id"`
	TafziliID   *string `json:"tafzili_id,omitempty"`
	Description string  `json:"description"`
	Debit       int64   `json:"debit"`
	Credit      int64   `json:"credit"`
}

var (
	ErrUnbalanced         = apperr.New(apperr.CodeUnbalanced, http.StatusBadRequest, "journal entry is not balanced", "سند متوازن نیست (جمع بدهکار و بستانکار برابر نیست)")
	ErrInvalidLine        = apperr.New(apperr.CodeInvalidLine, http.StatusBadRequest, "invalid journal line", "سطر سند نامعتبر است")
	ErrTooFewLines        = apperr.New(apperr.CodeTooFewLines, http.StatusBadRequest, "journal entry needs at least two lines", "سند باید حداقل دو سطر داشته باشد")
	ErrNotDraft           = apperr.New(apperr.CodeNotDraft, http.StatusConflict, "only draft journal entry allowed", "فقط سند پیش‌نویس قابل این عملیات است")
	ErrNotEditable        = apperr.New(apperr.CodeNotEditable, http.StatusConflict, "journal entry is not editable", "این سند قابل ویرایش نیست")
	ErrInvalidStatus      = apperr.New(apperr.CodeInvalidStatus, http.StatusConflict, "invalid journal status transition", "تغییر وضعیت سند مجاز نیست")
	ErrFiscalYearMismatch = apperr.New(apperr.CodeFiscalYearMismatch, http.StatusBadRequest, "journal entry cannot move to another fiscal year", "سند به سال مالی دیگری منتقل نمی‌شود")
	ErrIssuedByInvoice    = apperr.New(apperr.CodeIssuedByInvoice, http.StatusConflict,
		"journal entry was issued by an invoice or a stock conversion; edit or delete that document instead",
		"این سند از فاکتور یا سند تبدیل کالا صادر شده است؛ برای تغییر یا حذف، خود آن را ویرایش یا حذف کنید")
)

// RequireSameFiscalYear rejects moving an entry across fiscal years; empty means unchanged.
func (e Entry) RequireSameFiscalYear(fiscalYearID string) error {
	if fiscalYearID != "" && fiscalYearID != e.FiscalYearID {
		return ErrFiscalYearMismatch
	}
	return nil
}

func ValidateLine(debit, credit int64) error {
	if debit < 0 || credit < 0 {
		return ErrInvalidLine
	}
	if (debit > 0 && credit == 0) || (credit > 0 && debit == 0) {
		return nil
	}
	return ErrInvalidLine
}

func ValidateBalance(lines []Line) (debitSum, creditSum int64, err error) {
	if len(lines) < 2 {
		return 0, 0, ErrTooFewLines
	}
	for _, l := range lines {
		if err := ValidateLine(l.Debit, l.Credit); err != nil {
			return 0, 0, err
		}
		debitSum += l.Debit
		creditSum += l.Credit
	}
	if debitSum == 0 || debitSum != creditSum {
		return debitSum, creditSum, ErrUnbalanced
	}
	return debitSum, creditSum, nil
}

func (e Entry) CanUpdate() error {
	if e.Status == StatusDraft || e.Status == StatusPosted {
		return nil
	}
	return ErrNotEditable
}

func (e Entry) CanDelete() error {
	if e.Status == StatusDraft || e.Status == StatusPosted {
		return nil
	}
	return ErrNotEditable
}

func (e Entry) CanPost() error {
	if e.Status != StatusDraft {
		return ErrNotDraft
	}
	return nil
}
