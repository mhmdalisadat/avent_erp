package invoicing

import (
	"math"
	"math/big"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/avent_erp/internal/platform/apperr"
	"github.com/google/uuid"
)

type Kind string

const (
	KindSale     Kind = "sale"
	KindPurchase Kind = "purchase"
	// KindConversion marks stock movements of a stock conversion; it is not an invoice kind.
	KindConversion Kind = "conversion"
)

// ValidKind reports whether k is an invoice kind.
func ValidKind(k Kind) bool {
	return k == KindSale || k == KindPurchase
}

func (k Kind) Label() string {
	switch k {
	case KindPurchase:
		return "فاکتور خرید"
	case KindConversion:
		return "سند تبدیل کالا"
	}
	return "فاکتور فروش"
}

// CostMethod is how the warehouse values goods leaving stock.
type CostMethod string

const (
	MethodAverage CostMethod = "average"
	MethodFIFO    CostMethod = "fifo"
	MethodLIFO    CostMethod = "lifo"
)

func ValidCostMethod(m CostMethod) bool {
	return m == MethodAverage || m == MethodFIFO || m == MethodLIFO
}

func (m CostMethod) Label() string {
	switch m {
	case MethodFIFO:
		return "اولین صادره از اولین وارده (FIFO)"
	case MethodLIFO:
		return "اولین صادره از آخرین وارده (LIFO)"
	}
	return "میانگین موزون متحرک"
}

// Settings links invoices to the chart of accounts. Customers and suppliers are the active
// تفصیلی usable on the chosen معین, optionally narrowed to codes with a prefix. Products come from
// the product catalog; ProductAccountID is the inventory معین of products that do not set their own.
type Settings struct {
	ProductAccountID   *string `json:"product_account_id"`
	CustomerAccountID  *string `json:"customer_account_id"`
	CustomerCodePrefix string  `json:"customer_code_prefix"`
	SupplierAccountID  *string `json:"supplier_account_id"`
	SupplierCodePrefix string  `json:"supplier_code_prefix"`
	// SalesAccountID is the revenue معین credited by a sale invoice.
	SalesAccountID *string `json:"sales_account_id"`
	// SalesDiscountAccountID, when set, receives sale discounts and sales are credited gross.
	SalesDiscountAccountID *string `json:"sales_discount_account_id"`
	// CogsEnabled also posts cost of goods sold (debit CogsAccountID, credit the product معین).
	CogsEnabled        bool       `json:"cogs_enabled"`
	CogsAccountID      *string    `json:"cogs_account_id"`
	AllowNegativeStock bool       `json:"allow_negative_stock"`
	CostingMethod      CostMethod `json:"costing_method" enums:"fifo,lifo,average"`
	// TaxRate is the default VAT percent of new invoices (e.g. 10).
	TaxRate              float64 `json:"tax_rate" example:"10"`
	SalesTaxAccountID    *string `json:"sales_tax_account_id"`
	PurchaseTaxAccountID *string `json:"purchase_tax_account_id"`
	// UnitsCount is 2 when products may carry a second unit (e.g. counted and weighed).
	UnitsCount int `json:"units_count" enums:"1,2" example:"2"`
}

type DiscountKind string

const (
	DiscountAmount  DiscountKind = "amount"
	DiscountPercent DiscountKind = "percent"
)

type Invoice struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organization_id"`
	FiscalYearID   string `json:"fiscal_year_id"`
	Kind           Kind   `json:"kind"`
	InvoiceNo      int32  `json:"invoice_no"`
	InvoiceDate    string `json:"invoice_date"`
	PartyAccountID string `json:"party_account_id"`
	PartyID        string `json:"party_id"`
	Description    string `json:"description"`
	// SubtotalAmount is the sum of line gross amounts (quantity × unit price).
	SubtotalAmount int64 `json:"subtotal_amount"`
	// LinesDiscount is the sum of the lines' own discounts.
	LinesDiscount int64 `json:"lines_discount"`
	// Invoice-level discount: value is rials for "amount" and a percent for "percent".
	DiscountKind   DiscountKind `json:"discount_kind" enums:"amount,percent"`
	DiscountValue  float64      `json:"discount_value"`
	DiscountAmount int64        `json:"discount_amount"`
	TaxRate        float64      `json:"tax_rate"`
	TaxAmount      int64        `json:"tax_amount"`
	// TotalAmount is what the party owes: net of all discounts plus tax.
	TotalAmount    int64     `json:"total_amount"`
	JournalEntryID *string   `json:"journal_entry_id,omitempty"`
	JournalEntryNo *int32    `json:"journal_entry_no,omitempty"`
	Lines          []Line    `json:"lines"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Line struct {
	ID        string  `json:"id"`
	LineNo    int32   `json:"line_no"`
	ProductID string  `json:"product_id"`
	Quantity  float64 `json:"quantity"`
	// Quantity2 is the amount in the product's second unit (0 when it has none).
	Quantity2     float64      `json:"quantity2"`
	UnitPrice     int64        `json:"unit_price"`
	GrossAmount   int64        `json:"gross_amount"`
	DiscountKind  DiscountKind `json:"discount_kind" enums:"amount,percent"`
	DiscountValue float64      `json:"discount_value"`
	// DiscountAmount is the line's own discount; InvoiceDiscountShare its part of the invoice discount.
	DiscountAmount       int64 `json:"discount_amount"`
	InvoiceDiscountShare int64 `json:"invoice_discount_share"`
	// Amount is the net line amount before tax.
	Amount      int64  `json:"amount"`
	CostAmount  int64  `json:"cost_amount"`
	Description string `json:"description"`
}

// Unit is a unit of measure of the organization (عدد، گرم، …).
type Unit struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	InUse bool   `json:"in_use"`
}

// Product is a warehouse item. It posts to its inventory معین (AccountID, or the settings
// default) and, when TafziliID is set, to that تفصیلی so the accounts show it separately.
// With a second unit, stock is also tracked in that unit (e.g. pellets counted and weighed).
type Product struct {
	ID      string  `json:"id"`
	Code    string  `json:"code"`
	Name    string  `json:"name"`
	UnitID  string  `json:"unit_id"`
	Unit    string  `json:"unit"`
	Unit2ID *string `json:"unit2_id"`
	Unit2   string  `json:"unit2"`
	// Unit2Ratio is the default amount of the second unit in one main unit (5 g per pellet);
	// 0 means it is entered on every line.
	Unit2Ratio  float64 `json:"unit2_ratio"`
	Group       string  `json:"group"`
	AccountID   *string `json:"account_id"`
	TafziliID   *string `json:"tafzili_id"`
	Description string  `json:"description"`
	IsActive    bool    `json:"is_active"`
	// IsService marks a non-stock item (shipping, fees): it credits sales but never moves inventory.
	IsService bool      `json:"is_service"`
	InUse     bool      `json:"in_use"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

var (
	ErrForbidden    = apperr.Forbidden
	ErrInvalidInput = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "invalid invoice input", "اطلاعات فاکتور نامعتبر است")
	ErrNotFound     = apperr.New(apperr.CodeInvoiceNotFound, http.StatusNotFound, "invoice not found", "فاکتور یافت نشد")
	ErrNoLines      = apperr.New(apperr.CodeTooFewLines, http.StatusBadRequest, "invoice needs at least one line", "فاکتور باید حداقل یک ردیف کالا داشته باشد")
	ErrZeroTotal    = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "invoice total must be positive", "مبلغ فاکتور پس از تخفیف باید بیشتر از صفر باشد")
	ErrBadQuantity  = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "quantity must be positive", "تعداد هر ردیف باید بیشتر از صفر باشد")
	ErrBadPrice     = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "unit price must not be negative", "فی کالا نمی‌تواند منفی باشد")
	ErrAmountTooBig = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "amount is too large", "مبلغ بیش از حد بزرگ است")
	ErrBadDiscount  = apperr.New(apperr.CodeInvalidDiscount, http.StatusBadRequest,
		"discount must be a percent between 0 and 100 or an amount not above the line",
		"تخفیف باید درصدی بین ۰ تا ۱۰۰ یا مبلغی نه بیشتر از مبلغ همان ردیف/فاکتور باشد")
	ErrBadTaxRate = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "tax rate must be between 0 and 100", "نرخ مالیات باید بین ۰ تا ۱۰۰ درصد باشد")
	ErrBadMethod  = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "unknown costing method", "روش ارزیابی انبار نامعتبر است")
	ErrBadAccount = apperr.New(apperr.CodeInvalidParent, http.StatusBadRequest,
		"settings must point to active ledger accounts of this organization",
		"فقط معین فعال همین شرکت قابل انتخاب است")
	ErrInvalidProduct = apperr.New(apperr.CodeInvalidProduct, http.StatusBadRequest,
		"product is not an active product of this organization",
		"کالای انتخاب‌شده در فهرست کالاهای فعال انبار نیست")
	ErrInvalidParty = apperr.New(apperr.CodeInvalidParty, http.StatusBadRequest,
		"party is not in the customer/supplier list of the settings",
		"طرف حساب انتخاب‌شده در فهرست مشتریان/تأمین‌کنندگان تنظیمات نیست")
	ErrProductNotFound  = apperr.New(apperr.CodeProductNotFound, http.StatusNotFound, "product not found", "کالا یافت نشد")
	ErrProductCodeTaken = apperr.New(apperr.CodeProductCodeTaken, http.StatusConflict, "product code is taken", "این کد کالا قبلاً استفاده شده است")
	ErrProductInUse     = apperr.New(apperr.CodeProductInUse, http.StatusConflict,
		"product has invoice lines and cannot be deleted",
		"کالایی که در فاکتور آمده قابل حذف نیست؛ می‌توانید آن را غیرفعال کنید")
	ErrProductInput = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest,
		"product code, name and unit are required",
		"کد، نام و واحد کالا الزامی است")
	ErrProductTafzili = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest,
		"the تفصیلی is not usable on the product's inventory ledger",
		"تفصیلی انتخاب‌شده روی معین موجودی این کالا قابل استفاده نیست")
	ErrProductNoLedger = apperr.New(apperr.CodeSettingsIncomplete, http.StatusBadRequest,
		"product has no inventory ledger",
		"برای کالا معین موجودی مشخص نشده است؛ در تعریف کالا یا «تنظیمات فروش و فاکتور» معین کالاها را انتخاب کنید")
	ErrProductUnit = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest,
		"product units must be distinct units of this organization and the ratio non-negative",
		"واحد کالا باید از واحدهای تعریف‌شده باشد، واحد دوم با واحد اصلی فرق کند و نسبت آن منفی نباشد")
	ErrBadUnitsCount = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "units count must be 1 or 2", "تعداد واحدها باید ۱ یا ۲ باشد")
	ErrUnitNotFound  = apperr.New(apperr.CodeUnitNotFound, http.StatusNotFound, "unit not found", "واحد یافت نشد")
	ErrUnitInput     = apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest, "unit name is required (up to 30 characters)", "نام واحد الزامی است (حداکثر ۳۰ نویسه)")
	ErrUnitNameTaken = apperr.New(apperr.CodeUnitNameTaken, http.StatusConflict, "unit name is taken", "واحدی با این نام قبلاً تعریف شده است")
	ErrUnitInUse     = apperr.New(apperr.CodeUnitInUse, http.StatusConflict,
		"unit is used by products",
		"این واحد در تعریف کالا استفاده شده و قابل حذف نیست")
	ErrConversionNotFound = apperr.New(apperr.CodeConversionNotFound, http.StatusNotFound, "stock conversion not found", "سند تبدیل یافت نشد")
	ErrConversionLines    = apperr.New(apperr.CodeTooFewLines, http.StatusBadRequest,
		"a conversion needs at least one consumed and one produced line",
		"سند تبدیل باید حداقل یک کالای مصرفی و یک کالای تولیدی داشته باشد")
)

func errQty2Required(product, unit string) error {
	return apperr.New(apperr.CodeInvalidInput, http.StatusBadRequest,
		"second-unit quantity is required for "+product,
		"مقدار «"+unit+"» کالای «"+product+"» را وارد کنید (برای این کالا نسبت پیش‌فرض تعریف نشده است)")
}

func errSettingsIncomplete(missing string) error {
	return apperr.New(apperr.CodeSettingsIncomplete, http.StatusBadRequest,
		"invoice settings are incomplete: "+missing,
		"تنظیمات فروش و فاکتور کامل نیست: «"+missing+"» را در زبانه تنظیمات مشخص کنید")
}

func errInsufficientStock(product string, kind Kind, no int32) error {
	return apperr.New(apperr.CodeInsufficientStock, http.StatusConflict,
		"insufficient stock for "+product,
		"موجودی کالای «"+product+"» کافی نیست؛ موجودی در "+kind.Label()+" شماره "+strconv.Itoa(int(no))+" منفی می‌شود")
}

// Qty2For is a line's amount in the product's second unit: the entered amount, else the
// quantity times the product's default ratio. ok is false when it is required but missing.
func Qty2For(hasUnit2 bool, ratioMilli, qtyMilli int64, entered float64) (int64, bool) {
	if !hasUnit2 {
		return 0, true
	}
	if entered > 0 {
		return QtyToMilli(entered)
	}
	if math.IsNaN(entered) || entered < 0 || ratioMilli <= 0 {
		return 0, false
	}
	v, ok := MulDiv(qtyMilli, ratioMilli, milli)
	return v, ok && v > 0
}

// HasPrefix reports whether a code passes an optional settings prefix filter.
func HasPrefix(code, prefix string) bool {
	return strings.HasPrefix(strings.TrimSpace(code), strings.TrimSpace(prefix))
}

const (
	milli = 1000
	// Percents and tax rates are stored in hundredths of a percent.
	basisPoints = 10000
)

// QtyToMilli converts a quantity to thousandths of a unit.
func QtyToMilli(q float64) (int64, bool) {
	if math.IsNaN(q) || q <= 0 || q > 1e12 {
		return 0, false
	}
	m := int64(math.Round(q * milli))
	return m, m > 0
}

func MilliToQty(m int64) float64 {
	return float64(m) / milli
}

// PercentToBP converts a percent (12.5) to hundredths of a percent (1250).
func PercentToBP(p float64) (int64, bool) {
	if math.IsNaN(p) || p < 0 || p > 100 {
		return 0, false
	}
	return int64(math.Round(p * 100)), true
}

func BPToPercent(bp int64) float64 {
	return float64(bp) / 100
}

// MulDiv returns round(a*b/c) (half away from zero) without intermediate overflow.
func MulDiv(a, b, c int64) (int64, bool) {
	if c == 0 {
		return 0, false
	}
	num := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	den := big.NewInt(c)
	if den.Sign() < 0 {
		num.Neg(num)
		den.Neg(den)
	}
	half := new(big.Int).Quo(den, big.NewInt(2))
	if num.Sign() >= 0 {
		num.Add(num, half)
	} else {
		num.Sub(num, half)
	}
	q := num.Quo(num, den)
	if !q.IsInt64() {
		return 0, false
	}
	return q.Int64(), true
}

// mulDivFloor returns floor(a*b/c) for non-negative a, b and positive c.
func mulDivFloor(a, b, c int64) int64 {
	q := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	q.Quo(q, big.NewInt(c))
	return q.Int64()
}

// LineAmount is quantity (in thousandths) × unit price, rounded to a whole rial.
func LineAmount(qtyMilli, unitPrice int64) (int64, bool) {
	return MulDiv(qtyMilli, unitPrice, milli)
}

func addChecked(a, b int64) (int64, bool) {
	s := a + b
	if (b > 0 && s < a) || (b < 0 && s > a) {
		return 0, false
	}
	return s, true
}

// Discount is a percent (Value in hundredths of a percent) or a fixed amount in rials.
type Discount struct {
	Kind  DiscountKind
	Value int64
}

// Of returns the discount on base; an amount above base or a percent above 100 is invalid.
func (d Discount) Of(base int64) (int64, error) {
	if d.Value == 0 {
		return 0, nil
	}
	if d.Value < 0 {
		return 0, ErrBadDiscount
	}
	if d.Kind == DiscountPercent {
		if d.Value > basisPoints {
			return 0, ErrBadDiscount
		}
		v, ok := MulDiv(base, d.Value, basisPoints)
		if !ok {
			return 0, ErrAmountTooBig
		}
		return v, nil
	}
	if d.Value > base {
		return 0, ErrBadDiscount
	}
	return d.Value, nil
}

type CalcLine struct {
	QtyMilli  int64
	UnitPrice int64
	Discount  Discount
}

type CalcLineResult struct {
	Gross    int64
	Discount int64
	Share    int64
	Net      int64
}

// Calc is an invoice's arithmetic: line discounts first, then the invoice discount spread over
// the lines in proportion to their discounted amounts, then tax on the net total.
type Calc struct {
	Lines           []CalcLineResult
	Subtotal        int64
	LinesDiscount   int64
	InvoiceDiscount int64
	Net             int64
	Tax             int64
	Total           int64
}

func Calculate(lines []CalcLine, invoiceDiscount Discount, taxBP int64) (*Calc, error) {
	if taxBP < 0 || taxBP > basisPoints {
		return nil, ErrBadTaxRate
	}
	c := &Calc{Lines: make([]CalcLineResult, len(lines))}
	var after int64
	var ok bool
	for i, l := range lines {
		gross, okAmt := LineAmount(l.QtyMilli, l.UnitPrice)
		if !okAmt {
			return nil, ErrAmountTooBig
		}
		disc, err := l.Discount.Of(gross)
		if err != nil {
			return nil, err
		}
		c.Lines[i] = CalcLineResult{Gross: gross, Discount: disc, Net: gross - disc}
		if c.Subtotal, ok = addChecked(c.Subtotal, gross); !ok {
			return nil, ErrAmountTooBig
		}
		c.LinesDiscount += disc
		after += gross - disc
	}
	inv, err := invoiceDiscount.Of(after)
	if err != nil {
		return nil, err
	}
	c.InvoiceDiscount = inv
	if inv > 0 {
		var given int64
		for i := range c.Lines {
			share := mulDivFloor(inv, c.Lines[i].Net, after)
			c.Lines[i].Share = share
			given += share
		}
		order := make([]int, len(c.Lines))
		for i := range order {
			order[i] = i
		}
		sort.SliceStable(order, func(a, b int) bool { return c.Lines[order[a]].Net > c.Lines[order[b]].Net })
		for rest := inv - given; rest > 0; {
			moved := false
			for _, i := range order {
				if rest == 0 {
					break
				}
				if c.Lines[i].Share < c.Lines[i].Net {
					c.Lines[i].Share++
					rest--
					moved = true
				}
			}
			if !moved {
				break
			}
		}
		for i := range c.Lines {
			c.Lines[i].Net -= c.Lines[i].Share
		}
	}
	c.Net = after - inv
	if c.Net <= 0 {
		return nil, ErrZeroTotal
	}
	if c.Tax, ok = MulDiv(c.Net, taxBP, basisPoints); !ok {
		return nil, ErrAmountTooBig
	}
	if c.Total, ok = addChecked(c.Net, c.Tax); !ok {
		return nil, ErrAmountTooBig
	}
	return c, nil
}

// Movement is one stock line: an invoice line (purchases add stock, sales remove it) or a
// conversion line (consumed lines remove stock, produced lines add it).
type Movement struct {
	LineID uuid.UUID
	// DocID and DocNo are the invoice's or the conversion's.
	DocID     uuid.UUID
	ProductID uuid.UUID
	PartyID   uuid.UUID
	Kind      Kind
	DocNo     int32
	Date      time.Time
	// Produced marks a conversion line that adds stock.
	Produced  bool
	QtyMilli  int64
	Qty2Milli int64
	// Amount is the net purchase cost for purchases and the net sale price for sales.
	Amount int64
	// Service goods do not move stock and carry no cost.
	Service bool
}

func (m Movement) Incoming() bool {
	if m.Kind == KindConversion {
		return m.Produced
	}
	return m.Kind == KindPurchase
}

// Step is a movement with the cost it carried and the product balance after it.
type Step struct {
	Movement
	// Cost is the purchase amount, the cost of stock leaving under the costing method, or a
	// produced conversion line's share of the consumed cost.
	Cost         int64
	BalanceQty   int64 // thousandths of the main unit
	BalanceQty2  int64 // thousandths of the second unit
	BalanceValue int64
}

type layer struct{ qty, value int64 }

type stockBalance struct {
	qty, value int64
	qty2       int64
	// unitCost (per unit) prices stock sold beyond the balance: the moving average, or the
	// last purchase rate for FIFO/LIFO.
	unitCost int64
	layers   []layer
}

// conversionPool collects the cost consumed by one conversion and hands it to the produced
// lines by weight: their second-unit amounts when all have one, else their quantities.
type conversionPool struct {
	cost, weight int64
	byQty2       bool
}

func conversionPools(moves []Movement) map[uuid.UUID]*conversionPool {
	pools := map[uuid.UUID]*conversionPool{}
	for _, m := range moves {
		if m.Kind != KindConversion || !m.Produced {
			continue
		}
		p := pools[m.DocID]
		if p == nil {
			p = &conversionPool{byQty2: true}
			pools[m.DocID] = p
		}
		if m.Qty2Milli <= 0 {
			p.byQty2 = false
		}
	}
	for _, m := range moves {
		if m.Kind == KindConversion && m.Produced {
			p := pools[m.DocID]
			p.weight += p.weightOf(m)
		}
	}
	return pools
}

func (p *conversionPool) weightOf(m Movement) int64 {
	if p.byQty2 {
		return m.Qty2Milli
	}
	return m.QtyMilli
}

// take gives a produced line its share; the last line gets whatever remains.
func (p *conversionPool) take(m Movement) int64 {
	w := p.weightOf(m)
	if p.weight <= 0 || w <= 0 {
		return 0
	}
	share := p.cost
	if w < p.weight {
		share, _ = MulDiv(p.cost, w, p.weight)
	}
	p.cost -= share
	p.weight -= w
	return share
}

// RunKardex walks movements (already in kardex order, a conversion's consumed lines before its
// produced lines) per product under the costing method. Stock leaving beyond the balance is
// costed at the last known unit cost; the next receipt first fills that shortfall.
func RunKardex(moves []Movement, method CostMethod) []Step {
	balances := map[uuid.UUID]*stockBalance{}
	pools := conversionPools(moves)
	out := make([]Step, 0, len(moves))
	for _, m := range moves {
		b := balances[m.ProductID]
		if b == nil {
			b = &stockBalance{}
			balances[m.ProductID] = b
		}
		if m.Service {
			out = append(out, Step{Movement: m, Cost: 0, BalanceQty: b.qty, BalanceQty2: b.qty2, BalanceValue: b.value})
			continue
		}
		var cost int64
		switch {
		case m.Kind == KindConversion && m.Produced:
			if p := pools[m.DocID]; p != nil {
				cost = p.take(m)
			}
			b.receive(m.QtyMilli, cost, method)
		case m.Incoming():
			cost = m.Amount
			b.receive(m.QtyMilli, cost, method)
		default:
			cost = b.issue(m.QtyMilli, method)
			if p := pools[m.DocID]; p != nil && m.Kind == KindConversion {
				p.cost += cost
			}
		}
		if m.Incoming() {
			b.qty2 += m.Qty2Milli
		} else {
			b.qty2 -= m.Qty2Milli
		}
		out = append(out, Step{Movement: m, Cost: cost, BalanceQty: b.qty, BalanceQty2: b.qty2, BalanceValue: b.value})
	}
	return out
}

func (b *stockBalance) receive(qty, amount int64, method CostMethod) {
	if method == MethodAverage {
		b.purchaseAverage(qty, amount)
	} else {
		b.purchaseLayered(qty, amount)
	}
}

func (b *stockBalance) issue(qty int64, method CostMethod) int64 {
	if method == MethodAverage {
		return b.saleAverage(qty)
	}
	return b.saleLayered(qty, method == MethodLIFO)
}

// kardexLess orders movements: by date; on one day purchases, then conversions, then sales;
// then in the order the documents were entered, a conversion's consumed lines first.
func kardexLess(a, b kardexKey) bool {
	if !a.date.Equal(b.date) {
		return a.date.Before(b.date)
	}
	if a.kindOrder != b.kindOrder {
		return a.kindOrder < b.kindOrder
	}
	if !a.created.Equal(b.created) {
		return a.created.Before(b.created)
	}
	if a.doc != b.doc {
		return a.doc.String() < b.doc.String()
	}
	return a.line < b.line
}

type kardexKey struct {
	date, created time.Time
	kindOrder     int
	doc           uuid.UUID
	line          int
}

func kindOrder(k Kind) int {
	switch k {
	case KindPurchase:
		return 0
	case KindConversion:
		return 1
	}
	return 2
}

func (b *stockBalance) purchaseAverage(qty, amount int64) {
	b.qty += qty
	b.value += amount
	b.settle()
	if b.qty > 0 {
		if uc, ok := MulDiv(b.value, milli, b.qty); ok && uc >= 0 {
			b.unitCost = uc
		}
	}
}

func (b *stockBalance) saleAverage(qty int64) int64 {
	cost := clampCost(saleCost(b.qty, b.value, qty, b.unitCost))
	b.qty -= qty
	b.value -= cost
	b.settle()
	return cost
}

func (b *stockBalance) purchaseLayered(qty, amount int64) {
	if uc, ok := MulDiv(amount, milli, qty); ok && uc >= 0 {
		b.unitCost = uc
	}
	if b.qty >= 0 {
		b.layers = append(b.layers, layer{qty, amount})
		b.qty += qty
		b.value += amount
		return
	}
	// Fill the shortfall first; the gap between its estimated and real cost stays with the rest.
	b.qty += qty
	b.value += amount
	if b.qty > 0 {
		b.layers = []layer{{b.qty, b.value}}
	}
	b.settle()
}

func (b *stockBalance) saleLayered(qty int64, lifo bool) int64 {
	var cost int64
	rest := qty
	for rest > 0 && len(b.layers) > 0 {
		idx := 0
		if lifo {
			idx = len(b.layers) - 1
		}
		l := &b.layers[idx]
		take := min(rest, l.qty)
		part := l.value
		if take < l.qty {
			part, _ = MulDiv(l.value, take, l.qty)
		}
		l.qty -= take
		l.value -= part
		cost += part
		rest -= take
		if l.qty == 0 {
			if lifo {
				b.layers = b.layers[:idx]
			} else {
				b.layers = b.layers[1:]
			}
		}
	}
	if rest > 0 {
		short, _ := MulDiv(b.unitCost, rest, milli)
		cost += short
	}
	cost = clampCost(cost)
	b.qty -= qty
	b.value -= cost
	if b.qty > 0 {
		var sum int64
		for _, l := range b.layers {
			sum += l.value
		}
		b.value = sum
	}
	b.settle()
	return cost
}

// settle clears the value once the product is out of stock.
func (b *stockBalance) settle() {
	if b.qty == 0 {
		b.value = 0
		b.layers = nil
	}
	if b.qty < 0 {
		b.layers = nil
	}
}

// LineCOGS is the inventory cost posted for a sale line. Service goods contribute nothing.
func LineCOGS(service bool, kardexCost int64) int64 {
	if service || kardexCost < 0 {
		return 0
	}
	return kardexCost
}

func clampCost(c int64) int64 {
	if c < 0 {
		return 0
	}
	return c
}

func saleCost(balQty, balValue, qty, unitCost int64) int64 {
	short := func(q int64) int64 {
		c, _ := MulDiv(unitCost, q, milli)
		return c
	}
	switch {
	case balQty <= 0:
		return short(qty)
	case qty >= balQty:
		return balValue + short(qty-balQty)
	default:
		c, _ := MulDiv(balValue, qty, balQty)
		return c
	}
}
