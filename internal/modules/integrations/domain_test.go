package integrations

import (
	"errors"
	"strings"
	"testing"

	"github.com/avent_erp/internal/modules/invoicing"
	"github.com/avent_erp/internal/platform/apperr"
)

func TestShopDescriptionKeepsContact(t *testing.T) {
	got := ShopDescription("سفارش فروشگاه #123", "OFF10", "09140707704", "0012345678")
	for _, part := range []string{"سفارش فروشگاه #123", "کد تخفیف: OFF10", "تلفن: 09140707704", "کد ملی: 0012345678"} {
		if !strings.Contains(got, part) {
			t.Fatalf("missing %q in %q", part, got)
		}
	}
	if ShopDescription("فقط شرح", "", "", "") != "فقط شرح" {
		t.Fatal("empty extras must not be appended")
	}
}

func TestCustomerCodeSuffix(t *testing.T) {
	if CustomerCode("SH", "7", 0) != "SH7" {
		t.Fatal(CustomerCode("SH", "7", 0))
	}
	if CustomerCode("SH", "7", 1) != "SH7-2" || CustomerCode("SH", "7", 2) != "SH7-3" {
		t.Fatal("suffix starts at -2")
	}
}

func TestLineKind(t *testing.T) {
	kind, err := LineKind(ShopLine{ProductExternalID: "5", Quantity: 2, UnitPrice: 1000})
	if err != nil || kind != EntityProduct {
		t.Fatalf("product: %s %v", kind, err)
	}
	kind, err = LineKind(ShopLine{ServiceCode: "shipping-tipax", Name: "ارسال", Quantity: 1, UnitPrice: 800})
	if err != nil || kind != EntityService {
		t.Fatalf("service: %s %v", kind, err)
	}
	if _, err := LineKind(ShopLine{ProductExternalID: "5", ServiceCode: "x", Quantity: 1, UnitPrice: 1}); err == nil {
		t.Fatal("a line cannot be both")
	}
	if _, err := LineKind(ShopLine{Quantity: 1, UnitPrice: 1}); err == nil {
		t.Fatal("a line needs a product or a service")
	}
}

func TestBuildSaleForcesExplicitTaxAndDiscount(t *testing.T) {
	in := ShopInvoice{
		InvoiceDate: "2026-10-10", Description: "سفارش", CouponCode: "OFF10",
		Customer:       ShopCustomer{Phone: "0914", NationalID: "001"},
		DiscountAmount: 300_000, TaxRate: 0, TotalAmount: 2_500_000,
	}
	lines := []invoicing.LineInput{
		{ProductID: "p", Quantity: 2, UnitPrice: 1_000_000},
		{ProductID: "s", Quantity: 1, UnitPrice: 800_000},
	}
	got := BuildSale(in, "fy", "party", lines)
	if got.Kind != invoicing.KindSale || got.DiscountKind != invoicing.DiscountAmount || got.DiscountValue != 300_000 {
		t.Fatalf("discount: %+v", got)
	}
	if got.TaxRate == nil || *got.TaxRate != 0 {
		t.Fatal("tax rate must be set explicitly to 0, not left to settings")
	}
	if got.PartyID != "party" || got.FiscalYearID != "fy" || len(got.Lines) != 2 {
		t.Fatalf("header: %+v", got)
	}
	if !strings.Contains(got.Description, "کد تخفیف: OFF10") || !strings.Contains(got.Description, "تلفن: 0914") {
		t.Fatalf("description: %s", got.Description)
	}
}

func TestTotalMismatchNamesBothAmounts(t *testing.T) {
	err := errTotalMismatch(2_500_000, 3_500_000)
	ae, ok := apperr.As(err)
	if !ok || ae.Code != apperr.CodeTotalMismatch || ae.HTTPStatus != 422 {
		t.Fatalf("%v", err)
	}
	if !strings.Contains(ae.MessageFA, "2500000") || !strings.Contains(ae.MessageFA, "3500000") {
		t.Fatal(ae.MessageFA)
	}
	if !errors.Is(err, ErrProductNotLinked) && apperr.CodeProductNotLinked != "PRODUCT_NOT_LINKED" {
		t.Fatal("product-not-linked code")
	}
}

func TestServiceProductIsSeparateFromStockProduct(t *testing.T) {
	product, err := LineKind(ShopLine{ProductExternalID: "5", Name: "انگشتر", Quantity: 2, UnitPrice: 1_000_000})
	service, err2 := LineKind(ShopLine{ServiceCode: "shipping-tipax", Name: "هزینه ارسال", Quantity: 1, UnitPrice: 800_000})
	if err != nil || err2 != nil || product != EntityProduct || service != EntityService {
		t.Fatalf("%s %s %v %v", product, service, err, err2)
	}
}
