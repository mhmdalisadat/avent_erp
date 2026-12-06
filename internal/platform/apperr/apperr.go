// Package apperr defines the unified application error model.
// Services return *Error (or wrap with WithCause); HTTP maps via httpx.WriteAppError.
package apperr

import (
	"errors"
	"fmt"
	"net/http"
)

// Code is a stable machine-readable error identifier exposed as error_code.
type Code string

const (
	CodeInvalidInput       Code = "INVALID_INPUT"
	CodeUnauthorized       Code = "UNAUTHORIZED"
	CodeForbidden          Code = "FORBIDDEN"
	CodeNotFound           Code = "NOT_FOUND"
	CodeConflict           Code = "CONFLICT"
	CodeInternal           Code = "INTERNAL_ERROR"
	CodeInvalidCredentials Code = "INVALID_CREDENTIALS"
	CodePhoneTaken         Code = "PHONE_TAKEN"
	CodeUserNotFound       Code = "USER_NOT_FOUND"
	CodeOrgNotFound        Code = "ORG_NOT_FOUND"
	CodeInvalidRole        Code = "INVALID_ROLE"
	CodeInvalidUserID      Code = "INVALID_USER_ID"
	CodeInvalidName        Code = "INVALID_NAME"
	CodeAlreadyMember      Code = "ALREADY_MEMBER"
	CodeFiscalNotFound     Code = "FISCAL_YEAR_NOT_FOUND"
	CodeAlreadyOpenYear    Code = "ALREADY_OPEN_YEAR"
	CodeInvalidTransition  Code = "INVALID_TRANSITION"
	CodeFiscalNotOpen      Code = "FISCAL_NOT_OPEN"
	CodeFiscalNotDraft     Code = "FISCAL_NOT_DRAFT"
	CodeFiscalNotOpenClose Code = "FISCAL_NOT_OPEN_FOR_CLOSE"
	CodeDateOutOfRange     Code = "DATE_OUT_OF_RANGE"
	CodeFiscalDateOverlap  Code = "FISCAL_DATE_OVERLAP"
	CodeFiscalNotEditable  Code = "FISCAL_NOT_EDITABLE"
	CodeAccountNotFound    Code = "ACCOUNT_NOT_FOUND"
	CodeCodeTaken          Code = "CODE_TAKEN"
	CodeDetailCodeTaken    Code = "DETAIL_CODE_TAKEN"
	CodeLedgerCodeTaken    Code = "LEDGER_CODE_TAKEN"
	CodeHasChildren        Code = "HAS_CHILDREN"
	CodeNotPostable        Code = "NOT_POSTABLE"
	CodeAccountInUse       Code = "ACCOUNT_IN_USE"
	CodeInvalidType        Code = "INVALID_TYPE"
	CodeInvalidLevel       Code = "INVALID_LEVEL"
	CodeInvalidParent      Code = "INVALID_PARENT"
	CodeCustomTypeNotFound Code = "CUSTOM_TYPE_NOT_FOUND"
	CodeCustomTypeTaken    Code = "CUSTOM_TYPE_TAKEN"
	CodeCustomTypeInUse    Code = "CUSTOM_TYPE_IN_USE"
	CodeCustomTypeMismatch Code = "CUSTOM_TYPE_MISMATCH"
	CodeTafziliNotFound    Code = "TAFZILI_NOT_FOUND"
	CodeTafziliInUse       Code = "TAFZILI_IN_USE"
	CodeInvalidTafziliMode Code = "INVALID_TAFZILI_MODE"
	CodeTafziliModeLocked  Code = "TAFZILI_MODE_LOCKED"
	CodeTafziliNotAllowed  Code = "TAFZILI_NOT_ALLOWED"
	CodeJournalNotFound    Code = "JOURNAL_NOT_FOUND"
	CodeInvalidLine        Code = "INVALID_LINE"
	CodeUnbalanced         Code = "UNBALANCED"
	CodeTooFewLines        Code = "TOO_FEW_LINES"
	CodeNotDraft           Code = "NOT_DRAFT"
	CodeNotEditable        Code = "NOT_EDITABLE"
	CodeInvalidStatus      Code = "INVALID_STATUS"
	CodeFiscalYearMismatch Code = "FISCAL_YEAR_MISMATCH"
	CodeInvalidDateRange   Code = "INVALID_DATE_RANGE"
	CodeIssuedByInvoice    Code = "ISSUED_BY_INVOICE"
	CodeInvoiceNotFound    Code = "INVOICE_NOT_FOUND"
	CodeSettingsIncomplete Code = "SETTINGS_INCOMPLETE"
	CodeInvalidProduct     Code = "INVALID_PRODUCT"
	CodeInvalidParty       Code = "INVALID_PARTY"
	CodeInsufficientStock  Code = "INSUFFICIENT_STOCK"
	CodeProductNotFound    Code = "PRODUCT_NOT_FOUND"
	CodeProductCodeTaken   Code = "PRODUCT_CODE_TAKEN"
	CodeProductNotLinked   Code = "PRODUCT_NOT_LINKED"
	CodeTotalMismatch      Code = "TOTAL_MISMATCH"
	CodeFiscalYearNotOpen  Code = "FISCAL_YEAR_NOT_OPEN"
	CodeProductInUse       Code = "PRODUCT_IN_USE"
	CodeInvalidDiscount    Code = "INVALID_DISCOUNT"
	CodeUnitNotFound       Code = "UNIT_NOT_FOUND"
	CodeUnitNameTaken      Code = "UNIT_NAME_TAKEN"
	CodeUnitInUse          Code = "UNIT_IN_USE"
	CodeConversionNotFound Code = "CONVERSION_NOT_FOUND"
)

// Error is a bilingual, HTTP-aware application error.
type Error struct {
	Code       Code
	HTTPStatus int
	MessageEN  string
	MessageFA  string
	Cause      error
	Fields     map[string]any
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Code, e.Cause)
	}
	return string(e.Code) + ": " + e.MessageEN
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// Is matches sentinel identity or the same code (so WithCause copies still work).
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	if !ok || e == nil || t == nil {
		return false
	}
	return e == t || e.Code == t.Code
}

// New creates a sentinel-style application error.
func New(code Code, status int, en, fa string) *Error {
	return &Error{
		Code:       code,
		HTTPStatus: status,
		MessageEN:  en,
		MessageFA:  fa,
	}
}

// WithCause returns a shallow copy with Cause set (safe for sentinel vars).
func (e *Error) WithCause(cause error) *Error {
	if e == nil {
		return nil
	}
	cp := *e
	cp.Cause = cause
	return &cp
}

// WithFields returns a shallow copy with debug fields for structured logs.
func (e *Error) WithFields(fields map[string]any) *Error {
	if e == nil {
		return nil
	}
	cp := *e
	cp.Fields = fields
	return &cp
}

// As extracts *Error from an error chain.
func As(err error) (*Error, bool) {
	var ae *Error
	if errors.As(err, &ae) {
		return ae, true
	}
	return nil, false
}

// Shared cross-module errors.
var (
	Forbidden = New(CodeForbidden, http.StatusForbidden,
		"forbidden",
		"دسترسی مجاز نیست",
	)
	InvalidInput = New(CodeInvalidInput, http.StatusBadRequest,
		"invalid input",
		"ورودی نامعتبر است",
	)
	NotFound = New(CodeNotFound, http.StatusNotFound,
		"not found",
		"مورد یافت نشد",
	)
	Conflict = New(CodeConflict, http.StatusConflict,
		"conflict",
		"تداخل در داده‌ها",
	)
)
