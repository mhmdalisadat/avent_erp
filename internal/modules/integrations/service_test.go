package integrations

import (
	"strings"
	"testing"

	"github.com/avent_erp/internal/modules/invoicing"
)

func TestNewAPIKeyOnce(t *testing.T) {
	full, prefix, hash, err := newAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(full, "aerp_") || len(full) < 20 {
		t.Fatalf("key %q", full)
	}
	if prefix != full[:keyPrefixLen] || strings.Contains(hash, full) {
		t.Fatalf("prefix %q hash stored the secret", prefix)
	}
	if hashKey(full) != hash {
		t.Fatal("hash must be sha256 of the full key")
	}
	again, _, hash2, err := newAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if again == full || hash2 == hash {
		t.Fatal("keys must be random")
	}
}

func TestAssembleShopInvoice(t *testing.T) {
	order := ShopInvoice{
		OrderID: 123, InvoiceDate: "2026-10-10", Description: "سفارش فروشگاه #123",
		Customer:       ShopCustomer{ExternalID: "7", Name: "علی رضایی", Phone: "09140707704", NationalID: "0012345678"},
		DiscountAmount: 300_000, CouponCode: "OFF10", TaxRate: 0, TotalAmount: 2_500_000,
		Lines: []ShopLine{
			{ProductExternalID: "5", Name: "انگشتر", Quantity: 2, UnitPrice: 1_000_000},
			{ServiceCode: "shipping-tipax", Name: "هزینه ارسال - تیپاکس", Quantity: 1, UnitPrice: 800_000},
		},
	}
	lines := []invoicing.LineInput{
		{ProductID: "goods", Quantity: 2, UnitPrice: 1_000_000},
		{ProductID: "ship", Quantity: 1, UnitPrice: 800_000},
	}
	in := BuildSale(order, "fy-1", "taf-7", lines)
	if in.Kind != invoicing.KindSale || in.PartyID != "taf-7" || *in.TaxRate != 0 {
		t.Fatalf("%+v", in)
	}
	if in.DiscountKind != invoicing.DiscountAmount || in.DiscountValue != 300_000 {
		t.Fatalf("discount %+v", in)
	}
	if len(in.Lines) != 2 || in.Lines[1].ProductID != "ship" {
		t.Fatalf("service line must be a product line: %+v", in.Lines)
	}
	// Idempotent replay keeps the same plan; the service returns the stored invoice instead of posting again.
	if again := BuildSale(order, "fy-1", "taf-7", lines); again.Description != in.Description {
		t.Fatal("rebuilding the same order must be stable")
	}
}

func TestServiceLineRejectsBlankName(t *testing.T) {
	if _, err := LineKind(ShopLine{ServiceCode: "shipping-tipax", Quantity: 1, UnitPrice: 1}); err == nil {
		t.Fatal("service name is required to create the service product")
	}
}
