package accounts

import (
	"net/http"
	"strings"
	"time"

	"github.com/avent_erp/internal/platform/apperr"
)

type AccountType string

const (
	TypeAsset      AccountType = "asset"
	TypeLiability  AccountType = "liability"
	TypeEquity     AccountType = "equity"
	TypeRevenue    AccountType = "revenue"
	TypeExpense    AccountType = "expense"
	TypeMemorandum AccountType = "memorandum" // انتظامی
	// TypeCustom marks an account in an organization-defined group beside the six above;
	// the group itself is the account's custom type.
	TypeCustom AccountType = "custom"
)

// Nature is the side an account's balance normally sits on.
type Nature string

const (
	NatureDebit  Nature = "debit"
	NatureCredit Nature = "credit"
	NatureNone   Nature = "none" // either side
)

func ValidNature(n Nature) bool {
	return n == NatureDebit || n == NatureCredit || n == NatureNone
}

// DefaultNature is the usual balance side of a base account type.
func DefaultNature(t AccountType) Nature {
	switch t {
	case TypeAsset, TypeExpense:
		return NatureDebit
	case TypeLiability, TypeEquity, TypeRevenue:
		return NatureCredit
	default:
		return NatureNone
	}
}

type Level string

const (
	LevelGroup  Level = "group"  // کل — کد یکتا در سازمان
	LevelLedger Level = "ledger" // معین — سندپذیر؛ کد یکتا زیر همان کل
)

// TafziliMode decides which تفصیلی a معین accepts on journal lines.
type TafziliMode string

const (
	TafziliFloating TafziliMode = "floating" // any تفصیلی from the shared catalog
	TafziliNested   TafziliMode = "nested"   // only تفصیلی defined under this معین
)

type Account struct {
	ID             string      `json:"id"`
	OrganizationID string      `json:"organization_id"`
	ParentID       *string     `json:"parent_id,omitempty"`
	Code           string      `json:"code"`
	Name           string      `json:"name"`
	AccountType    AccountType `json:"account_type"`
	Level          Level       `json:"level"`
	TafziliMode    TafziliMode `json:"tafzili_mode"`
	CustomTypeID   *string     `json:"custom_type_id,omitempty"`
	IsPostable     bool        `json:"is_postable"`
	IsActive       bool        `json:"is_active"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

// CustomType is an organization-defined account type (e.g. «بانک») on top of a base type.
// Accounts that use it keep BaseType as their account_type, so report grouping is unaffected;
// Nature is its own normal balance side and may differ from the base (contra accounts).
type CustomType struct {
	ID             string      `json:"id"`
	OrganizationID string      `json:"organization_id"`
	Name           string      `json:"name"`
	BaseType       AccountType `json:"base_type"`
	Nature         Nature      `json:"nature"`
	UsageCount     int64       `json:"usage_count"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

var (
	ErrCustomTypeNotFound = apperr.New(apperr.CodeCustomTypeNotFound, http.StatusNotFound, "custom account type not found", "نوع حساب سفارشی یافت نشد")
	ErrCustomTypeTaken    = apperr.New(apperr.CodeCustomTypeTaken, http.StatusConflict, "custom account type name already exists", "نوع حسابی با این نام قبلاً تعریف شده است")
	ErrCustomTypeInUse    = apperr.New(apperr.CodeCustomTypeInUse, http.StatusConflict,
		"custom account type is used by accounts; it cannot be deleted or change its base type",
		"این نوع حساب روی حساب‌هایی استفاده شده؛ حذف یا تغییر ماهیت آن ممکن نیست")
	ErrCustomTypeMismatch = apperr.New(apperr.CodeCustomTypeMismatch, http.StatusBadRequest,
		"custom account type base does not match the account type",
		"ماهیت نوع حساب سفارشی با ماهیت این حساب یکی نیست")
	ErrCustomGroupLocked = apperr.New(apperr.CodeCustomTypeMismatch, http.StatusBadRequest,
		"accounts in a custom group stay in that group; a ledger always follows its control account's group",
		"گروه حساب‌های یک گروه سفارشی قابل تغییر نیست و معین همیشه هم‌گروه کل خودش است")
	ErrInvalidNature      = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "nature must be debit, credit or none", "ماهیت باید بدهکار، بستانکار یا هر دو باشد")
	ErrInvalidType        = apperr.New(apperr.CodeInvalidType, http.StatusBadRequest, "invalid account type", "نوع حساب نامعتبر است")
	ErrInvalidLevel       = apperr.New(apperr.CodeInvalidLevel, http.StatusBadRequest, "invalid account level", "سطح حساب نامعتبر است")
	ErrInvalidParent      = apperr.New(apperr.CodeInvalidParent, http.StatusBadRequest, "invalid parent account", "حساب والد نامعتبر است")
	ErrInvalidInput       = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "invalid account input", "اطلاعات حساب نامعتبر است")
	ErrInvalidTafziliMode = apperr.New(apperr.CodeInvalidTafziliMode, http.StatusBadRequest, "tafzili mode must be floating or nested and only applies to ledger accounts", "نوع تفصیلی باید شناور یا زیرمجموعه باشد و فقط برای معین تعیین می‌شود")
)

// ResolveTafziliMode validates the requested mode for a level; empty means floating.
func ResolveTafziliMode(level Level, mode TafziliMode) (TafziliMode, error) {
	if mode == "" {
		return TafziliFloating, nil
	}
	if mode != TafziliFloating && mode != TafziliNested {
		return "", ErrInvalidTafziliMode
	}
	if level != LevelLedger && mode != TafziliFloating {
		return "", ErrInvalidTafziliMode
	}
	return mode, nil
}

func ValidType(t AccountType) bool {
	switch t {
	case TypeAsset, TypeLiability, TypeEquity, TypeRevenue, TypeExpense, TypeMemorandum, TypeCustom:
		return true
	default:
		return false
	}
}

func ValidLevel(l Level) bool {
	switch l {
	case LevelGroup, LevelLedger:
		return true
	default:
		return false
	}
}

func IsPostableLevel(l Level) bool {
	return l == LevelLedger
}

// LedgerSegment is the part of a معین code shown after its کل code:
// under کل "100", both "01" and "10001" are معین "01".
func LedgerSegment(parentCode, code string) string {
	if len(code) > len(parentCode) && strings.HasPrefix(code, parentCode) {
		return code[len(parentCode):]
	}
	return code
}

// CodeSep separates the کل, معین and تفصیلی segments of a full code.
const CodeSep = "-"

// FullCode joins the non-empty کل, معین and تفصیلی codes: "100-01-001".
func FullCode(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, CodeSep)
}

func ChildLevelOf(parent Level) (Level, bool) {
	if parent == LevelGroup {
		return LevelLedger, true
	}
	return "", false
}

// ValidateHierarchy checks root/child rules for create.
// parent is nil for root accounts.
func ValidateHierarchy(level Level, accountType AccountType, parent *Account) error {
	if !ValidLevel(level) {
		return ErrInvalidLevel
	}
	if !ValidType(accountType) {
		return ErrInvalidType
	}

	if parent == nil {
		if level != LevelGroup {
			return ErrInvalidParent
		}
		return nil
	}

	if !parent.IsActive {
		return ErrInvalidParent
	}
	if parent.AccountType != accountType {
		return ErrInvalidParent
	}
	expected, ok := ChildLevelOf(parent.Level)
	if !ok || expected != level {
		return ErrInvalidParent
	}
	return nil
}
