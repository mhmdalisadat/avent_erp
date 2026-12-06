package fiscal

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/avent_erp/internal/platform/apperr"
)

type Status string


const (
	StatusDraft  Status = "draft"
	StatusOpen   Status = "open"
	StatusClosed Status = "closed"
)

// Date is a calendar date serialized as YYYY-MM-DD.
type Date struct {
	time.Time
}

func NewDate(t time.Time) Date {
	return Date{Time: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)}
}

func ParseDate(s string) (Date, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return Date{}, err
	}
	return NewDate(t), nil
}

func (d Date) MarshalJSON() ([]byte, error) {
	if d.Time.IsZero() {
		return []byte(`null`), nil
	}
	return []byte(`"` + d.Format("2006-01-02") + `"`), nil
}

func (d *Date) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	parsed, err := ParseDate(s)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

type FiscalYear struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	Name           string    `json:"name"`
	StartDate      Date      `json:"start_date"`
	EndDate        Date      `json:"end_date"`
	Status         Status    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

var (
	ErrInvalidDates = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "start_date must be before end_date", "تاریخ شروع باید قبل از تاریخ پایان باشد")
	ErrNotDraft     = apperr.New(apperr.CodeFiscalNotDraft, http.StatusConflict, "only draft or closed fiscal year can be opened", "فقط سال مالی پیش‌نویس یا بسته قابل باز شدن است")
	ErrNotOpen      = apperr.New(apperr.CodeFiscalNotOpenClose, http.StatusConflict, "only open fiscal year can be closed", "فقط سال مالی باز قابل بستن است")
	ErrDateOverlap  = apperr.New(apperr.CodeFiscalDateOverlap, http.StatusConflict, "fiscal year dates overlap or duplicate an existing year", "بازه تاریخ این سال مالی با سال مالی دیگری هم‌پوشانی دارد یا یکسان است")
	ErrNotEditable  = apperr.New(apperr.CodeFiscalNotEditable, http.StatusConflict, "dates can only be edited while fiscal year is draft", "ویرایش تاریخ فقط برای سال مالی پیش‌نویس مجاز است")
)

func (fy FiscalYear) ValidateDates() error {
	if !fy.StartDate.Before(fy.EndDate.Time) {
		return ErrInvalidDates
	}
	return nil
}

func (fy FiscalYear) CanOpen() error {
	switch fy.Status {
	case StatusDraft, StatusClosed:
		return nil
	default:
		return ErrNotDraft
	}
}

func (fy FiscalYear) CanClose() error {
	if fy.Status != StatusOpen {
		return ErrNotOpen
	}
	return nil
}

func (fy FiscalYear) String() string {
	return fmt.Sprintf("%s(%s)", fy.Name, fy.Status)
}
