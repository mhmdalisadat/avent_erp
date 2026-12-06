package integrations

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"

	"github.com/avent_erp/internal/modules/invoicing"
	"github.com/avent_erp/internal/platform/apperr"
)

const (
	SourceShop = "shop"

	EntityProduct  = "product"
	EntityCustomer = "customer"
	EntityService  = "service"
	EntityInvoice  = "invoice"

	keyPrefixLen = 12
)

var (
	ErrFiscalYearNotOpen = apperr.New(apperr.CodeFiscalYearNotOpen, http.StatusConflict,
		"no open fiscal year covers the invoice date",
		"سال مالی بازی که تاریخ فاکتور در آن باشد پیدا نشد")
	ErrProductNotLinked = apperr.New(apperr.CodeProductNotLinked, http.StatusUnprocessableEntity,
		"product is not linked yet",
		"کالای فروشگاه هنوز به کالا وصل نشده است")
)

func errProductNotLinked(externalID string) error {
	return apperr.New(apperr.CodeProductNotLinked, http.StatusUnprocessableEntity,
		"product is not linked: "+externalID,
		"کالای فروشگاه با شناسه «"+externalID+"» هنوز به کالا وصل نشده است")
}

func errTotalMismatch(got, want int64) error {
	return apperr.New(apperr.CodeTotalMismatch, http.StatusUnprocessableEntity,
		fmt.Sprintf("invoice total %d does not match submitted total %d", got, want),
		fmt.Sprintf("جمع فاکتور %d با مبلغ ارسالی %d یکسان نیست", got, want))
}

func errSettings(missing string) error {
	return apperr.New(apperr.CodeSettingsIncomplete, http.StatusBadRequest,
		"invoice settings are incomplete: "+missing,
		"تنظیمات فروش و فاکتور کامل نیست: «"+missing+"» را در زبانه تنظیمات مشخص کنید")
}

// ShopProduct is the shop catalog upsert. Slug, metal, kind, purity and weight are accepted and ignored.
type ShopProduct struct {
	Code       string   `json:"code"`
	Name       string   `json:"name"`
	Unit       string   `json:"unit"`
	Unit2      *string  `json:"unit2"`
	Unit2Ratio *float64 `json:"unit2_ratio"`
	Group      string   `json:"group"`
	IsActive   bool     `json:"is_active"`
	Slug       string   `json:"slug"`
	Metal      string   `json:"metal"`
	Kind       string   `json:"kind"`
	Purity     string   `json:"purity"`
	WeightGram *float64 `json:"weight_gram"`
}

type ShopCustomer struct {
	ExternalID string `json:"external_id"`
	Name       string `json:"name"`
	Phone      string `json:"phone"`
	NationalID string `json:"national_id"`
}

type ShopLine struct {
	ProductExternalID string  `json:"product_external_id"`
	ServiceCode       string  `json:"service_code"`
	Name              string  `json:"name"`
	Quantity          float64 `json:"quantity"`
	UnitPrice         int64   `json:"unit_price"`
}

type ShopInvoice struct {
	OrderID        int64        `json:"order_id"`
	InvoiceDate    string       `json:"invoice_date"`
	Description    string       `json:"description"`
	Customer       ShopCustomer `json:"customer"`
	Lines          []ShopLine   `json:"lines"`
	DiscountAmount int64        `json:"discount_amount"`
	CouponCode     string       `json:"coupon_code"`
	TaxRate        float64      `json:"tax_rate"`
	TotalAmount    int64        `json:"total_amount"`
}

type IDCode struct {
	ID   string `json:"id"`
	Code string `json:"code"`
}

type InvoiceRef struct {
	ID          string `json:"id"`
	InvoiceNo   int32  `json:"invoice_no"`
	TotalAmount int64  `json:"total_amount"`
}

// ShopDescription keeps coupon, phone and national id on the invoice. تفصیلی has no fields for the last two.
func ShopDescription(desc, coupon, phone, nationalID string) string {
	var parts []string
	if d := strings.TrimSpace(desc); d != "" {
		parts = append(parts, d)
	}
	if c := strings.TrimSpace(coupon); c != "" {
		parts = append(parts, "کد تخفیف: "+c)
	}
	if p := strings.TrimSpace(phone); p != "" {
		parts = append(parts, "تلفن: "+p)
	}
	if n := strings.TrimSpace(nationalID); n != "" {
		parts = append(parts, "کد ملی: "+n)
	}
	return strings.Join(parts, " — ")
}

// CustomerCode is prefix+external id, then prefix+external id-2, -3, … when the previous code is taken.
func CustomerCode(prefix, externalID string, attempt int) string {
	base := strings.TrimSpace(prefix) + strings.TrimSpace(externalID)
	if attempt <= 0 {
		return base
	}
	return fmt.Sprintf("%s-%d", base, attempt+1)
}

// LineKind is "product" or "service".
func LineKind(l ShopLine) (string, error) {
	hasProduct := strings.TrimSpace(l.ProductExternalID) != ""
	hasService := strings.TrimSpace(l.ServiceCode) != ""
	if hasProduct == hasService {
		return "", invoicing.ErrInvalidInput
	}
	if l.Quantity <= 0 {
		return "", invoicing.ErrBadQuantity
	}
	if l.UnitPrice < 0 {
		return "", invoicing.ErrBadPrice
	}
	if hasService {
		if strings.TrimSpace(l.Name) == "" {
			return "", invoicing.ErrProductInput
		}
		return EntityService, nil
	}
	return EntityProduct, nil
}

// BuildSale turns a shop order into an invoicing upsert. TaxRate is set explicitly (zero stays zero).
func BuildSale(in ShopInvoice, fiscalYearID, partyID string, lines []invoicing.LineInput) invoicing.UpsertInput {
	rate := in.TaxRate
	return invoicing.UpsertInput{
		FiscalYearID:  fiscalYearID,
		Kind:          invoicing.KindSale,
		InvoiceDate:   strings.TrimSpace(in.InvoiceDate),
		PartyID:       partyID,
		Description:   ShopDescription(in.Description, in.CouponCode, in.Customer.Phone, in.Customer.NationalID),
		DiscountKind:  invoicing.DiscountAmount,
		DiscountValue: float64(in.DiscountAmount),
		TaxRate:       &rate,
		Lines:         lines,
	}
}

func newAPIKey() (full, prefix, hash string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", err
	}
	full = "aerp_" + base64.RawURLEncoding.EncodeToString(buf)
	prefix = full
	if len(prefix) > keyPrefixLen {
		prefix = prefix[:keyPrefixLen]
	}
	return full, prefix, hashKey(full), nil
}

func hashKey(full string) string {
	sum := sha256.Sum256([]byte(full))
	return hex.EncodeToString(sum[:])
}

func lockKey(orgID, entity, externalID string) string {
	return orgID + ":" + entity + ":" + externalID
}
