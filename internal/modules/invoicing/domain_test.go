package invoicing

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/avent_erp/internal/modules/journal"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestMulDiv(t *testing.T) {
	cases := []struct{ a, b, c, want int64 }{
		{2500, 1_000_000, 1000, 2_500_000},
		{1, 1, 3, 0},
		{2, 1, 3, 1},
		{-2, 1, 3, -1},
		{9_000_000_000_000_000, 1000, 1000, 9_000_000_000_000_000},
	}
	for _, c := range cases {
		got, ok := MulDiv(c.a, c.b, c.c)
		if !ok || got != c.want {
			t.Fatalf("MulDiv(%d,%d,%d)=%d,%v want %d", c.a, c.b, c.c, got, ok, c.want)
		}
	}
	if _, ok := MulDiv(math.MaxInt64, 2, 1); ok {
		t.Fatal("overflow must be reported")
	}
	if _, ok := MulDiv(1, 1, 0); ok {
		t.Fatal("division by zero must be reported")
	}
}

func TestQtyToMilli(t *testing.T) {
	if m, ok := QtyToMilli(2.5); !ok || m != 2500 {
		t.Fatalf("got %d %v", m, ok)
	}
	if m, ok := QtyToMilli(0.1 + 0.2); !ok || m != 300 {
		t.Fatalf("float noise must round: %d", m)
	}
	for _, bad := range []float64{0, -1, 0.0001} {
		if _, ok := QtyToMilli(bad); ok {
			t.Fatalf("%v must be rejected", bad)
		}
	}
}

func TestCalculateDiscountsAndTax(t *testing.T) {
	c, err := Calculate([]CalcLine{
		{QtyMilli: 2_000, UnitPrice: 100_000, Discount: Discount{Kind: DiscountPercent, Value: 1000}}, // 200,000 − 10%
		{QtyMilli: 1_000, UnitPrice: 100_001, Discount: Discount{Kind: DiscountAmount, Value: 1}},     // 100,001 − 1
	}, Discount{Kind: DiscountAmount, Value: 10_000}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if c.Subtotal != 300_001 || c.LinesDiscount != 20_001 || c.InvoiceDiscount != 10_000 {
		t.Fatalf("totals: %+v", c)
	}
	// 10,000 spread over 180,000 and 100,000.
	if c.Lines[0].Share+c.Lines[1].Share != 10_000 || c.Lines[0].Share != 6_429 {
		t.Fatalf("shares: %+v", c.Lines)
	}
	if c.Net != 270_000 || c.Lines[0].Net+c.Lines[1].Net != c.Net {
		t.Fatalf("net: %+v", c)
	}
	if c.Tax != 27_000 || c.Total != 297_000 {
		t.Fatalf("tax: %+v", c)
	}
}

func TestCalculateRejectsBadDiscount(t *testing.T) {
	line := []CalcLine{{QtyMilli: 1_000, UnitPrice: 1_000}}
	if _, err := Calculate(line, Discount{Kind: DiscountAmount, Value: 1_001}, 0); !errors.Is(err, ErrBadDiscount) {
		t.Fatalf("discount above the total: %v", err)
	}
	if _, err := Calculate(line, Discount{Kind: DiscountPercent, Value: 10_000}, 0); !errors.Is(err, ErrZeroTotal) {
		t.Fatalf("100%% discount leaves nothing to invoice: %v", err)
	}
	if _, err := Calculate(line, Discount{}, 10_001); !errors.Is(err, ErrBadTaxRate) {
		t.Fatalf("tax above 100%%: %v", err)
	}
}

func day(d int) time.Time { return time.Date(2026, 4, d, 0, 0, 0, 0, time.UTC) }

func layeredMoves(p uuid.UUID) []Movement {
	return []Movement{
		{ProductID: p, Kind: KindPurchase, Date: day(1), QtyMilli: 10_000, Amount: 1_000_000}, // 10 @ 100,000
		{ProductID: p, Kind: KindPurchase, Date: day(2), QtyMilli: 10_000, Amount: 1_200_000}, // 10 @ 120,000
		{ProductID: p, Kind: KindSale, Date: day(3), QtyMilli: 5_000, Amount: 900_000},
		{ProductID: p, Kind: KindSale, Date: day(4), QtyMilli: 15_000, Amount: 2_700_000},
	}
}

func TestRunKardexMovingAverage(t *testing.T) {
	steps := RunKardex(layeredMoves(uuid.New()), MethodAverage)
	// average 110,000: 5 units cost 550,000, then the last 15 take the remaining 1,650,000.
	if steps[2].Cost != 550_000 || steps[2].BalanceQty != 15_000 || steps[2].BalanceValue != 1_650_000 {
		t.Fatalf("step 3: %+v", steps[2])
	}
	if steps[3].Cost != 1_650_000 || steps[3].BalanceQty != 0 || steps[3].BalanceValue != 0 {
		t.Fatalf("step 4: %+v", steps[3])
	}
}

func TestRunKardexFIFO(t *testing.T) {
	steps := RunKardex(layeredMoves(uuid.New()), MethodFIFO)
	if steps[2].Cost != 500_000 || steps[2].BalanceValue != 1_700_000 {
		t.Fatalf("FIFO takes the oldest layer first: %+v", steps[2])
	}
	if steps[3].Cost != 1_700_000 || steps[3].BalanceQty != 0 || steps[3].BalanceValue != 0 {
		t.Fatalf("step 4: %+v", steps[3])
	}
}

func TestRunKardexLIFO(t *testing.T) {
	steps := RunKardex(layeredMoves(uuid.New()), MethodLIFO)
	if steps[2].Cost != 600_000 || steps[2].BalanceValue != 1_600_000 {
		t.Fatalf("LIFO takes the newest layer first: %+v", steps[2])
	}
	// 5 left of the newest layer (600,000) and all 10 of the oldest (1,000,000).
	if steps[3].Cost != 1_600_000 || steps[3].BalanceQty != 0 {
		t.Fatalf("step 4: %+v", steps[3])
	}
}

func TestRunKardexShortStockUsesLastCost(t *testing.T) {
	for _, method := range []CostMethod{MethodAverage, MethodFIFO, MethodLIFO} {
		p, q := uuid.New(), uuid.New()
		steps := RunKardex([]Movement{
			{ProductID: p, Kind: KindPurchase, Date: day(1), QtyMilli: 2_000, Amount: 200_000},
			{ProductID: q, Kind: KindSale, Date: day(1), QtyMilli: 1_000, Amount: 50_000},
			{ProductID: p, Kind: KindSale, Date: day(2), QtyMilli: 3_000, Amount: 450_000},
			{ProductID: p, Kind: KindPurchase, Date: day(3), QtyMilli: 3_000, Amount: 330_000},
		}, method)
		if steps[1].Cost != 0 || steps[1].BalanceQty != -1_000 {
			t.Fatalf("%s product without history: %+v", method, steps[1])
		}
		// 2 units in stock at 100,000 plus 1 missing unit at the last cost.
		if steps[2].Cost != 300_000 || steps[2].BalanceQty != -1_000 || steps[2].BalanceValue != -100_000 {
			t.Fatalf("%s short sale: %+v", method, steps[2])
		}
		// The purchase fills the shortfall first: 2 units remain worth 330,000 − 100,000.
		if steps[3].BalanceQty != 2_000 || steps[3].BalanceValue != 230_000 {
			t.Fatalf("%s refill: %+v", method, steps[3])
		}
	}
}

func TestRunKardexConversionMovesCostByWeight(t *testing.T) {
	big, small, other := uuid.New(), uuid.New(), uuid.New()
	conv := uuid.New()
	for _, method := range []CostMethod{MethodAverage, MethodFIFO, MethodLIFO} {
		steps := RunKardex([]Movement{
			// 2 pellets of 10 g bought for 2,000,000.
			{ProductID: big, Kind: KindPurchase, Date: day(1), QtyMilli: 2_000, Qty2Milli: 20_000, Amount: 2_000_000},
			// One 10 g pellet becomes two 5 g pellets and 1 g of another product (all weighed).
			{ProductID: big, Kind: KindConversion, DocID: conv, Date: day(2), QtyMilli: 1_000, Qty2Milli: 10_000},
			{ProductID: small, Kind: KindConversion, DocID: conv, Produced: true, Date: day(2), QtyMilli: 2_000, Qty2Milli: 9_000},
			{ProductID: other, Kind: KindConversion, DocID: conv, Produced: true, Date: day(2), QtyMilli: 1_000, Qty2Milli: 1_000},
			{ProductID: small, Kind: KindSale, Date: day(3), QtyMilli: 1_000, Qty2Milli: 4_500, Amount: 700_000},
		}, method)
		if steps[1].Cost != 1_000_000 || steps[1].BalanceQty != 1_000 || steps[1].BalanceQty2 != 10_000 {
			t.Fatalf("%s consumed: %+v", method, steps[1])
		}
		// 9 g of the 10 g weight → 900,000; the last output takes the remaining 100,000.
		if steps[2].Cost != 900_000 || steps[2].BalanceValue != 900_000 || steps[2].BalanceQty2 != 9_000 {
			t.Fatalf("%s produced: %+v", method, steps[2])
		}
		if steps[3].Cost != 100_000 {
			t.Fatalf("%s last output: %+v", method, steps[3])
		}
		if steps[4].Cost != 450_000 || steps[4].BalanceQty != 1_000 || steps[4].BalanceQty2 != 4_500 {
			t.Fatalf("%s sale of converted stock: %+v", method, steps[4])
		}
	}
}

func TestRunKardexConversionByQuantityWithoutWeights(t *testing.T) {
	in, a, b := uuid.New(), uuid.New(), uuid.New()
	conv := uuid.New()
	steps := RunKardex([]Movement{
		{ProductID: in, Kind: KindPurchase, Date: day(1), QtyMilli: 1_000, Amount: 1_000},
		{ProductID: in, Kind: KindConversion, DocID: conv, Date: day(1), QtyMilli: 1_000},
		{ProductID: a, Kind: KindConversion, DocID: conv, Produced: true, Date: day(1), QtyMilli: 1_000, Qty2Milli: 5_000},
		{ProductID: b, Kind: KindConversion, DocID: conv, Produced: true, Date: day(1), QtyMilli: 2_000},
	}, MethodAverage)
	// Not every output is weighed, so the cost follows quantities: 1/3 and the remaining 2/3.
	if steps[2].Cost != 333 || steps[3].Cost != 667 {
		t.Fatalf("shares: %d, %d", steps[2].Cost, steps[3].Cost)
	}
}

func TestRunKardexSkipsServiceAndCOGS(t *testing.T) {
	p := uuid.New()
	steps := RunKardex([]Movement{
		{ProductID: p, Kind: KindPurchase, Date: day(1), QtyMilli: 10_000, Amount: 1_000_000},
		{ProductID: p, Kind: KindSale, Service: true, Date: day(2), QtyMilli: 4_000, Amount: 800_000},
		{ProductID: p, Kind: KindSale, Date: day(3), QtyMilli: 10_000, Amount: 2_000_000},
	}, MethodAverage)
	if steps[1].Cost != 0 || steps[1].BalanceQty != 10_000 || steps[1].BalanceValue != 1_000_000 {
		t.Fatalf("service line must not move stock or take cost: %+v", steps[1])
	}
	if steps[2].Cost != 1_000_000 || steps[2].BalanceQty != 0 || steps[2].BalanceValue != 0 {
		t.Fatalf("later sale still costs the untouched stock: %+v", steps[2])
	}
	if LineCOGS(true, steps[2].Cost) != 0 {
		t.Fatal("service COGS is zero even when the kardex has a cost")
	}
	if LineCOGS(false, steps[2].Cost) != 1_000_000 {
		t.Fatal("goods keep their kardex cost")
	}
	if LineCOGS(false, -5) != 0 {
		t.Fatal("negative cost is not posted")
	}
}

func TestKardexOrder(t *testing.T) {
	d := day(5)
	created := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)
	doc := uuid.New()
	sale := kardexKey{date: d, created: created, kindOrder: kindOrder(KindSale), doc: doc}
	conv := kardexKey{date: d, created: created.Add(time.Hour), kindOrder: kindOrder(KindConversion), doc: doc}
	purchase := kardexKey{date: d, created: created.Add(2 * time.Hour), kindOrder: kindOrder(KindPurchase), doc: doc}
	if !kardexLess(purchase, conv) || !kardexLess(conv, sale) {
		t.Fatal("same day: purchases, then conversions, then sales")
	}
	earlier := kardexKey{date: day(4), created: created.Add(5 * time.Hour), kindOrder: kindOrder(KindSale), doc: doc}
	if !kardexLess(earlier, purchase) {
		t.Fatal("dates come first")
	}
}

func TestQty2For(t *testing.T) {
	if v, ok := Qty2For(false, 5_000, 2_000, 0); !ok || v != 0 {
		t.Fatalf("no second unit: %d %v", v, ok)
	}
	if v, ok := Qty2For(true, 5_000, 2_000, 0); !ok || v != 10_000 {
		t.Fatalf("from ratio: %d %v", v, ok)
	}
	if v, ok := Qty2For(true, 5_000, 2_000, 9.75); !ok || v != 9_750 {
		t.Fatalf("entered wins: %d %v", v, ok)
	}
	if _, ok := Qty2For(true, 0, 2_000, 0); ok {
		t.Fatal("required without a ratio")
	}
	if _, ok := Qty2For(true, 5_000, 2_000, -1); ok {
		t.Fatal("negative is invalid")
	}
}

func TestBuildConversionEntry(t *testing.T) {
	inventory := ledger("floating")
	bigTaf := taf("1001", "ساچمه ۱۰ گرمی", nil)
	smallTaf := taf("1002", "ساچمه ۵ گرمی", nil)
	p := &convPrepared{
		date: day(2),
		lines: []convLine{
			{dir: DirOut, product: product("ساچمه ۱۰ گرمی", &bigTaf), unit: "عدد", unit2: "گرم", ledger: inventory, taf: &bigTaf, qty: 1_000, qty2: 10_000},
			{dir: DirIn, product: product("ساچمه ۵ گرمی", &smallTaf), unit: "عدد", unit2: "گرم", ledger: inventory, taf: &smallTaf, qty: 2_000, qty2: 10_000},
		},
	}
	in := buildConversionEntry(sqlc.StockConversion{ConversionNo: 4, FiscalYearID: uuid.New()}, p, []int64{1_000_000, 1_000_000})
	if len(in.Lines) != 2 {
		t.Fatalf("lines: %+v", in.Lines)
	}
	if d, c := sums(in.Lines); d != 1_000_000 || c != 1_000_000 {
		t.Fatalf("unbalanced: %d / %d", d, c)
	}
	if in.Lines[0].Credit != 1_000_000 || *in.Lines[0].TafziliID != bigTaf.ID.String() {
		t.Fatalf("consumed line: %+v", in.Lines[0])
	}
	if in.Lines[1].Debit != 1_000_000 || *in.Lines[1].TafziliID != smallTaf.ID.String() {
		t.Fatalf("produced line: %+v", in.Lines[1])
	}
	if got := in.Lines[1].Description; got != "حاصل تبدیل: ساچمه ۵ گرمی × 2 عدد (10 گرم)" {
		t.Fatalf("description: %q", got)
	}
	if empty := buildConversionEntry(sqlc.StockConversion{}, p, []int64{0, 0}); len(empty.Lines) != 0 {
		t.Fatal("no cost, no lines")
	}
}

func ledger(mode string) sqlc.Account {
	return sqlc.Account{ID: uuid.New(), OrganizationID: orgID, Level: "ledger", IsActive: true, IsPostable: true, TafziliMode: mode}
}

var orgID = uuid.New()

func taf(code, name string, under *sqlc.Account) sqlc.Tafzili {
	t := sqlc.Tafzili{ID: uuid.New(), OrganizationID: orgID, Code: code, Name: name, IsActive: true}
	if under != nil {
		t.AccountID = pgtype.UUID{Bytes: under.ID, Valid: true}
	}
	return t
}

func product(name string, t *sqlc.Tafzili) sqlc.Product {
	p := sqlc.Product{ID: uuid.New(), OrganizationID: orgID, Code: name, Name: name, UnitID: uuid.New(), IsActive: true}
	if t != nil {
		p.TafziliID = pgtype.UUID{Bytes: t.ID, Valid: true}
	}
	return p
}

func sums(lines []journal.LineInput) (debit, credit int64) {
	for _, l := range lines {
		debit += l.Debit
		credit += l.Credit
	}
	return
}

func calcFor(t *testing.T, lines []CalcLine, disc Discount, taxBP int64) *Calc {
	t.Helper()
	c, err := Calculate(lines, disc, taxBP)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestBuildEntrySale(t *testing.T) {
	products := ledger("nested")
	customers := ledger("nested")
	sales := ledger("floating")
	cogs := ledger("floating")
	st := &setup{kind: KindSale, party: customers, sales: sales, cogs: &cogs}
	t1, t2 := taf("001", "کالا ۱", &products), taf("002", "کالا ۲", &products)
	c := calcFor(t, []CalcLine{{QtyMilli: 2_000, UnitPrice: 150_000}, {QtyMilli: 1_000, UnitPrice: 200_000}}, Discount{}, 0)
	p := &prepared{
		date:  day(5),
		party: taf("001", "مشتری", &customers),
		calc:  c,
		lines: []preparedLine{
			{product: product("کالا ۱", &t1), ledger: products, taf: &t1, qty: 2_000, calc: c.Lines[0]},
			{product: product("کالا ۲", &t2), ledger: products, taf: &t2, qty: 1_000, calc: c.Lines[1]},
		},
	}
	inv := sqlc.Invoice{Kind: string(KindSale), InvoiceNo: 7, FiscalYearID: uuid.New()}
	in := buildEntry(inv, st, p, []int64{180_000, 0})

	d, cr := sums(in.Lines)
	if d != cr || d != 500_000+180_000 {
		t.Fatalf("unbalanced: debit %d credit %d", d, cr)
	}
	// Customer, one aggregated sales line (nested products are not allowed on a floating
	// sales معین), one cost-of-sales line and the inventory credit for the costed line.
	if len(in.Lines) != 4 {
		t.Fatalf("lines: %+v", in.Lines)
	}
	if in.Lines[0].AccountID != customers.ID.String() || in.Lines[0].TafziliID == nil || in.Lines[0].Debit != 500_000 {
		t.Fatalf("customer line: %+v", in.Lines[0])
	}
	if in.Lines[1].AccountID != sales.ID.String() || in.Lines[1].TafziliID != nil || in.Lines[1].Credit != 500_000 {
		t.Fatalf("sales line: %+v", in.Lines[1])
	}
	if in.Lines[3].AccountID != products.ID.String() || in.Lines[3].TafziliID == nil || in.Lines[3].Credit != 180_000 {
		t.Fatalf("inventory line: %+v", in.Lines[3])
	}
}

func TestBuildEntrySaleWithDiscountAndTax(t *testing.T) {
	customers := ledger("nested")
	sales := ledger("floating")
	discounts := ledger("floating")
	vat := ledger("floating")
	inventory := ledger("floating")
	st := &setup{kind: KindSale, party: customers, sales: sales, salesDiscount: &discounts, tax: &vat}
	c := calcFor(t, []CalcLine{
		{QtyMilli: 1_000, UnitPrice: 1_000_000, Discount: Discount{Kind: DiscountPercent, Value: 1000}},
	}, Discount{Kind: DiscountAmount, Value: 100_000}, 1000)
	p := &prepared{
		date: day(5), party: taf("001", "مشتری", &customers), calc: c, taxBP: 1000,
		lines: []preparedLine{{product: product("کالا", nil), ledger: inventory, qty: 1_000, calc: c.Lines[0]}},
	}
	in := buildEntry(sqlc.Invoice{Kind: string(KindSale), InvoiceNo: 3}, st, p, []int64{0})
	d, cr := sums(in.Lines)
	// net 800,000 + 10% tax = 880,000 owed; sales gross 1,000,000; discounts 200,000.
	if d != cr || d != 1_080_000 {
		t.Fatalf("unbalanced: debit %d credit %d %+v", d, cr, in.Lines)
	}
	want := map[string][2]int64{
		customers.ID.String(): {880_000, 0},
		sales.ID.String():     {0, 1_000_000},
		discounts.ID.String(): {200_000, 0},
		vat.ID.String():       {0, 80_000},
	}
	for _, l := range in.Lines {
		if w := want[l.AccountID]; w[0] != l.Debit || w[1] != l.Credit {
			t.Fatalf("line %+v want %v", l, w)
		}
	}
}

func TestBuildEntryPurchase(t *testing.T) {
	products := ledger("floating")
	suppliers := ledger("nested")
	vat := ledger("floating")
	st := &setup{kind: KindPurchase, party: suppliers, tax: &vat}
	t1, t2 := taf("5001", "کالا ۱", nil), taf("5002", "کالا ۲", nil)
	c := calcFor(t, []CalcLine{{QtyMilli: 2_000, UnitPrice: 150_000}, {QtyMilli: 1_000, UnitPrice: 200_000}},
		Discount{Kind: DiscountPercent, Value: 1000}, 900)
	p := &prepared{
		date: day(5), party: taf("001", "تأمین‌کننده", &suppliers), calc: c, taxBP: 900,
		lines: []preparedLine{
			{product: product("کالا ۱", &t1), ledger: products, taf: &t1, qty: 2_000, calc: c.Lines[0]},
			{product: product("کالا ۲", &t2), ledger: products, taf: &t2, qty: 1_000, calc: c.Lines[1]},
		},
	}
	in := buildEntry(sqlc.Invoice{Kind: string(KindPurchase), InvoiceNo: 1}, st, p, []int64{0, 0})
	d, cr := sums(in.Lines)
	// 500,000 − 10% = 450,000 into inventory, 9% VAT 40,500, supplier owed 490,500.
	if d != 490_500 || cr != 490_500 || len(in.Lines) != 4 {
		t.Fatalf("lines: %+v", in.Lines)
	}
	if in.Lines[0].Debit+in.Lines[1].Debit != 450_000 {
		t.Fatalf("inventory is debited net of discount: %+v", in.Lines)
	}
	for _, l := range in.Lines[:2] {
		if l.AccountID != products.ID.String() || l.TafziliID == nil {
			t.Fatalf("inventory line: %+v", l)
		}
	}
	if in.Lines[2].AccountID != vat.ID.String() || in.Lines[2].Debit != 40_500 {
		t.Fatalf("vat line: %+v", in.Lines[2])
	}
}

func TestUsableOnPrefix(t *testing.T) {
	products := ledger("floating")
	if !usableOn(taf("5001", "x", nil), products, "5") {
		t.Fatal("prefix match must be usable")
	}
	if usableOn(taf("6001", "x", nil), products, "5") {
		t.Fatal("other prefix must be rejected")
	}
	nested := ledger("nested")
	if usableOn(taf("001", "x", &nested), products, "") {
		t.Fatal("nested تفصیلی is not usable on a floating معین")
	}
}

func TestParseDiscount(t *testing.T) {
	if d, err := parseDiscount(DiscountPercent, 12.5); err != nil || d.Value != 1250 {
		t.Fatalf("12.5%%: %+v %v", d, err)
	}
	if _, err := parseDiscount(DiscountAmount, 10.5); !errors.Is(err, ErrBadDiscount) {
		t.Fatal("fractional rials must be rejected")
	}
	if _, err := parseDiscount("other", 1); !errors.Is(err, ErrBadDiscount) {
		t.Fatal("unknown kind must be rejected")
	}
}
