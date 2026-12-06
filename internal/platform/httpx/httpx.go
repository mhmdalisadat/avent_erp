package httpx

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/avent_erp/internal/platform/apperr"
	"github.com/avent_erp/internal/platform/reqlog"
)

const maxJSONBody = 1 << 20 // 1 MiB

// Bilingual is a paired English/Persian user-facing message.
type Bilingual struct {
	EN string `json:"en" example:"OK"`
	FA string `json:"fa" example:"موفق"`
}

// Envelope is the standard API response for success and failure.
type Envelope struct {
	Success    bool      `json:"success" example:"true"`
	StatusCode int       `json:"status_code" example:"200"`
	Message    Bilingual `json:"message"`
	Data       any       `json:"data"`
	ErrorCode  string    `json:"error_code,omitempty" example:"INVALID_INPUT"`
}

// ErrorBody is kept as an alias for swagger backward-compat naming.
// Prefer Envelope in new annotations.
type ErrorBody = Envelope

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteSuccess writes a bilingual success envelope wrapping data.
func WriteSuccess(w http.ResponseWriter, status int, data any, en, fa string) {
	if en == "" {
		en, fa = defaultSuccessMessage(status)
	}
	WriteJSON(w, status, Envelope{
		Success:    true,
		StatusCode: status,
		Message:    Bilingual{EN: en, FA: fa},
		Data:       data,
	})
}

// WriteFail writes a bilingual failure envelope.
func WriteFail(w http.ResponseWriter, status int, code, en, fa string) {
	if en == "" {
		en, fa = defaultFailMessage(status)
	}
	WriteJSON(w, status, Envelope{
		Success:    false,
		StatusCode: status,
		Message:    Bilingual{EN: en, FA: fa},
		Data:       nil,
		ErrorCode:  code,
	})
}

// WriteError is a convenience failure without an explicit error_code.
func WriteError(w http.ResponseWriter, status int, en, fa string) {
	WriteFail(w, status, statusErrorCode(status), en, fa)
}

// WriteAppError maps *apperr.Error to the bilingual envelope; unknown errors become 500.
func WriteAppError(w http.ResponseWriter, r *http.Request, err error) {
	if err == nil {
		return
	}
	if ae, ok := apperr.As(err); ok {
		attrs := []any{
			"error_code", string(ae.Code),
			"http_status", ae.HTTPStatus,
			"err", err,
		}
		for k, v := range ae.Fields {
			attrs = append(attrs, k, v)
		}
		logger := reqlog.From(r.Context())
		if ae.HTTPStatus >= 500 {
			logger.Error("request failed", attrs...)
		} else {
			logger.Warn("request rejected", attrs...)
		}
		WriteFail(w, ae.HTTPStatus, string(ae.Code), ae.MessageEN, ae.MessageFA)
		return
	}
	WriteInternal(w, r, err)
}

// WriteInternal logs the unexpected error and returns a generic bilingual 500.
func WriteInternal(w http.ResponseWriter, r *http.Request, err error) {
	reqlog.From(r.Context()).Error("internal error",
		"err", err,
		"cause_chain", errorChain(err),
	)
	WriteFail(w, http.StatusInternalServerError, string(apperr.CodeInternal),
		"internal error",
		"خطای داخلی سرور",
	)
}

func errorChain(err error) []string {
	var out []string
	for err != nil {
		out = append(out, err.Error())
		err = errors.Unwrap(err)
	}
	return out
}

// DecodeJSON decodes a bounded JSON body into dst.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		WriteFail(w, http.StatusBadRequest, "INVALID_JSON",
			"invalid json",
			"بدنه درخواست JSON نامعتبر است",
		)
		return false
	}
	return true
}

func defaultSuccessMessage(status int) (en, fa string) {
	switch status {
	case http.StatusCreated:
		return "created successfully", "با موفقیت ایجاد شد"
	case http.StatusNoContent:
		return "completed successfully", "با موفقیت انجام شد"
	default:
		return "ok", "عملیات با موفقیت انجام شد"
	}
}

func defaultFailMessage(status int) (en, fa string) {
	switch status {
	case http.StatusBadRequest:
		return "bad request", "درخواست نامعتبر است"
	case http.StatusUnauthorized:
		return "unauthorized", "احراز هویت نشده‌اید"
	case http.StatusForbidden:
		return "forbidden", "دسترسی مجاز نیست"
	case http.StatusNotFound:
		return "not found", "مورد یافت نشد"
	case http.StatusConflict:
		return "conflict", "تداخل در داده‌ها"
	default:
		return "request failed", "عملیات ناموفق بود"
	}
}

func statusErrorCode(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "BAD_REQUEST"
	case http.StatusUnauthorized:
		return "UNAUTHORIZED"
	case http.StatusForbidden:
		return "FORBIDDEN"
	case http.StatusNotFound:
		return "NOT_FOUND"
	case http.StatusConflict:
		return "CONFLICT"
	case http.StatusInternalServerError:
		return "INTERNAL_ERROR"
	default:
		return "ERROR"
	}
}
