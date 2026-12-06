package validation_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/modules/integrations"
	"github.com/avent_erp/internal/modules/invoicing"
	"github.com/avent_erp/internal/platform/apperr"
	"github.com/avent_erp/internal/platform/db/sqlc"
)

// TestShopIntegration: API key, product upsert, one invoice posted once, then delete, then 404.
func TestShopIntegration(t *testing.T) {
	h := newHarness(t)
	q := sqlc.New(h.pool)
	inv := invoicing.NewService(q, h.pool, h.org, h.fy, h.je)
	shop := integrations.NewService(q, h.pool, h.org, h.fy, h.acc, h.taf, inv)

	recv := h.mkPostable("1400", "حساب‌های دریافتنی", accounts.TypeAsset)
	prefix := "SH"
	if _, err := inv.UpdateSettings(h.ctx, h.userID, h.orgID, invoicing.Settings{
		ProductAccountID:   &h.inventory,
		CustomerAccountID:  &recv,
		CustomerCodePrefix: prefix,
		SalesAccountID:     &h.sales,
		UnitsCount:         2,
		AllowNegativeStock: true,
		CostingMethod:      invoicing.MethodAverage,
	}); err != nil {
		t.Fatalf("settings: %v", err)
	}

	key, err := shop.CreateKey(h.ctx, h.userID, h.orgID, integrations.CreateKeyInput{Name: "فروشگاه", Source: "shop"})
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	if key.Key == "" || key.KeyPrefix == "" {
		t.Fatalf("key not returned once: %+v", key)
	}
	orgID, userID, err := shop.Authenticate(h.ctx, key.Key)
	if err != nil || orgID != h.orgID || userID != h.userID {
		t.Fatalf("auth: %s %s %v", orgID, userID, err)
	}
	listed, err := shop.ListKeys(h.ctx, h.userID, h.orgID)
	if err != nil || len(listed) != 1 || listed[0].KeyPrefix != key.KeyPrefix {
		t.Fatalf("list keys: %+v %v", listed, err)
	}

	unit2 := "گرم"
	ratio := 4.2
	product, created, err := shop.UpsertProduct(h.ctx, h.userID, h.orgID, "5", integrations.ShopProduct{
		Code: "1010001", Name: "گردنبند نقره", Unit: "عدد", Unit2: &unit2, Unit2Ratio: &ratio,
		Group: "نقره - گردنبند", IsActive: true, Slug: "silver-necklace", Metal: "silver",
	})
	if err != nil || !created || product.ID == "" || product.Code != "1010001" {
		t.Fatalf("create product: %+v created=%v err=%v", product, created, err)
	}
	again, created, err := shop.UpsertProduct(h.ctx, h.userID, h.orgID, "5", integrations.ShopProduct{
		Code: "1010001", Name: "گردنبند نقره ویرایش", Unit: "عدد", Unit2: &unit2, Unit2Ratio: &ratio,
		Group: "نقره - گردنبند", IsActive: true,
	})
	if err != nil || created || again.ID != product.ID {
		t.Fatalf("update product: %+v created=%v err=%v", again, created, err)
	}

	missing, _, err := shop.PutInvoice(h.ctx, h.userID, h.orgID, "999", integrations.ShopInvoice{
		OrderID: 999, InvoiceDate: "2026-10-10",
		Customer: integrations.ShopCustomer{ExternalID: "7", Name: "علی رضایی"},
		Lines:    []integrations.ShopLine{{ProductExternalID: "missing", Quantity: 1, UnitPrice: 1000}},
	})
	if ae, ok := apperr.As(err); !ok || ae.Code != apperr.CodeProductNotLinked || missing != nil {
		t.Fatalf("unlinked product: %+v %v", missing, err)
	}
	closed, _, err := shop.PutInvoice(h.ctx, h.userID, h.orgID, "998", integrations.ShopInvoice{
		OrderID: 998, InvoiceDate: "2020-01-01",
		Customer: integrations.ShopCustomer{ExternalID: "7", Name: "علی رضایی"},
		Lines:    []integrations.ShopLine{{ProductExternalID: "5", Quantity: 1, UnitPrice: 1000}},
	})
	if ae, ok := apperr.As(err); !ok || ae.Code != apperr.CodeFiscalYearNotOpen || closed != nil {
		t.Fatalf("fiscal year: %+v %v", closed, err)
	}

	order := integrations.ShopInvoice{
		OrderID: 123, InvoiceDate: "2026-10-10", Description: "سفارش فروشگاه #123",
		Customer: integrations.ShopCustomer{
			ExternalID: "7", Name: "علی رضایی", Phone: "09140707704", NationalID: "0012345678",
		},
		Lines: []integrations.ShopLine{
			{ProductExternalID: "5", Name: "انگشتر", Quantity: 2, UnitPrice: 1_000_000},
			{ServiceCode: "shipping-tipax", Name: "هزینه ارسال - تیپاکس", Quantity: 1, UnitPrice: 800_000},
		},
		DiscountAmount: 300_000, CouponCode: "OFF10", TaxRate: 0, TotalAmount: 2_500_000,
	}
	mismatch := order
	mismatch.TotalAmount = 3_500_000
	if _, created, err := shop.PutInvoice(h.ctx, h.userID, h.orgID, "123", mismatch); err == nil || created {
		t.Fatalf("expected total mismatch, created=%v err=%v", created, err)
	} else if ae, ok := apperr.As(err); !ok || ae.Code != apperr.CodeTotalMismatch ||
		!strings.Contains(ae.MessageFA, "3500000") {
		t.Fatalf("total mismatch: %v", err)
	}
	if rows, err := inv.List(h.ctx, h.userID, h.orgID, h.fyID, invoicing.KindSale); err != nil || len(rows) != 0 {
		t.Fatalf("mismatch must roll the invoice back, count=%d err=%v", len(rows), err)
	}

	first, created, err := shop.PutInvoice(h.ctx, h.userID, h.orgID, "123", order)
	if err != nil || !created || first.ID == "" || first.TotalAmount != 2_500_000 {
		t.Fatalf("create invoice: %+v created=%v err=%v", first, created, err)
	}
	second, created, err := shop.PutInvoice(h.ctx, h.userID, h.orgID, "123", order)
	if err != nil || created || second.ID != first.ID || second.InvoiceNo != first.InvoiceNo {
		t.Fatalf("idempotent invoice: %+v created=%v err=%v", second, created, err)
	}
	rows, err := inv.List(h.ctx, h.userID, h.orgID, h.fyID, invoicing.KindSale)
	if err != nil || len(rows) != 1 {
		t.Fatalf("invoice count: %d %v", len(rows), err)
	}
	stock, err := inv.Stock(h.ctx, h.userID, h.orgID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range stock {
		if row.Code == "shipping-tipax" {
			t.Fatalf("service product must stay out of stock: %+v", row)
		}
	}

	if err := shop.DeleteInvoice(h.ctx, h.userID, h.orgID, "123"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	err = shop.DeleteInvoice(h.ctx, h.userID, h.orgID, "123")
	ae, ok := apperr.As(err)
	if !ok || ae.Code != apperr.CodeInvoiceNotFound || ae.HTTPStatus != 404 {
		t.Fatalf("second delete: %v", err)
	}
	if !errors.Is(err, invoicing.ErrNotFound) {
		t.Fatal("expected invoice not found")
	}
}
