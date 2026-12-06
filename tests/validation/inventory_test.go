package validation_test

import (
	"errors"
	"testing"

	"github.com/avent_erp/internal/modules/invoicing"
	"github.com/avent_erp/internal/modules/tafzili"
	"github.com/avent_erp/internal/platform/db/sqlc"
)

// TestUnitsAndConversion: products counted and weighed, bought, then one 10 g pellet
// converted into two 5 g pellets — stock in both units and cost follow the conversion.
func TestUnitsAndConversion(t *testing.T) {
	h := newHarness(t)
	inv := invoicing.NewService(sqlc.New(h.pool), h.pool, h.org, h.fy, h.je)

	if _, err := inv.UpdateSettings(h.ctx, h.userID, h.orgID, invoicing.Settings{
		ProductAccountID:  &h.inventory,
		SupplierAccountID: &h.payable,
		CostingMethod:     invoicing.MethodAverage,
		UnitsCount:        2,
	}); err != nil {
		t.Fatalf("settings: %v", err)
	}

	units, err := inv.ListUnits(h.ctx, h.userID, h.orgID)
	if err != nil {
		t.Fatalf("list units: %v", err)
	}
	unitID := map[string]string{}
	for _, u := range units {
		unitID[u.Name] = u.ID
	}
	count, gram := unitID["عدد"], unitID["گرم"]
	if count == "" || gram == "" {
		t.Fatalf("default units not seeded: %+v", units)
	}

	t.Run("unit_crud", func(t *testing.T) {
		u, err := inv.CreateUnit(h.ctx, h.userID, h.orgID, invoicing.UnitInput{Name: "  مثقال  "})
		if err != nil {
			t.Fatalf("create unit: %v", err)
		}
		if _, err := inv.CreateUnit(h.ctx, h.userID, h.orgID, invoicing.UnitInput{Name: "مثقال"}); !errors.Is(err, invoicing.ErrUnitNameTaken) {
			t.Fatalf("expected ErrUnitNameTaken, got %v", err)
		}
		if _, err := inv.RenameUnit(h.ctx, h.userID, u.ID, invoicing.UnitInput{Name: "سوت"}); err != nil {
			t.Fatalf("rename unit: %v", err)
		}
		if err := inv.DeleteUnit(h.ctx, h.userID, u.ID); err != nil {
			t.Fatalf("delete unit: %v", err)
		}
	})

	mkProduct := func(code, name string, ratio float64) *invoicing.Product {
		p, err := inv.CreateProduct(h.ctx, h.userID, h.orgID, invoicing.ProductInput{
			Code: code, Name: name, UnitID: count, Unit2ID: &gram, Unit2Ratio: ratio, Group: "ساچمه نقره",
		})
		if err != nil {
			t.Fatalf("create product %s: %v", code, err)
		}
		return p
	}
	p10 := mkProduct("1001", "ساچمه ۱۰ گرمی", 10)
	p5 := mkProduct("1002", "ساچمه ۵ گرمی", 5)

	if err := inv.DeleteUnit(h.ctx, h.userID, count); !errors.Is(err, invoicing.ErrUnitInUse) {
		t.Fatalf("expected ErrUnitInUse deleting a used unit, got %v", err)
	}

	supplier, err := h.taf.Create(h.ctx, h.userID, h.orgID, tafzili.CreateInput{Code: "2001", Name: "تأمین‌کننده نقره"})
	if err != nil {
		t.Fatalf("supplier: %v", err)
	}
	if _, err := inv.Create(h.ctx, h.userID, h.orgID, invoicing.UpsertInput{
		FiscalYearID: h.fyID, Kind: invoicing.KindPurchase, InvoiceDate: "2026-04-01", PartyID: supplier.ID,
		Lines: []invoicing.LineInput{{ProductID: p10.ID, Quantity: 3, UnitPrice: 1_000_000}},
	}); err != nil {
		t.Fatalf("purchase: %v", err)
	}

	stockOf := func() map[string]invoicing.StockRow {
		t.Helper()
		rows, err := inv.Stock(h.ctx, h.userID, h.orgID, "", "")
		if err != nil {
			t.Fatalf("stock: %v", err)
		}
		out := map[string]invoicing.StockRow{}
		for _, r := range rows {
			out[r.ProductID] = r
		}
		return out
	}
	expect := func(r invoicing.StockRow, qty, qty2 float64, value int64) {
		t.Helper()
		if r.BalanceQty != qty || r.BalanceQty2 != qty2 || r.BalanceValue != value {
			t.Fatalf("%s: want %v / %v g / %d, got %v / %v g / %d", r.Name, qty, qty2, value, r.BalanceQty, r.BalanceQty2, r.BalanceValue)
		}
	}
	expect(stockOf()[p10.ID], 3, 30, 3_000_000)

	conv, err := inv.CreateConversion(h.ctx, h.userID, h.orgID, invoicing.ConversionInput{
		FiscalYearID: h.fyID, ConversionDate: "2026-04-02", Description: "برش",
		Inputs:  []invoicing.ConversionLineInput{{ProductID: p10.ID, Quantity: 1}},
		Outputs: []invoicing.ConversionLineInput{{ProductID: p5.ID, Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("create conversion: %v", err)
	}
	if conv.ConversionNo != 1 || conv.TotalCost != 1_000_000 || conv.JournalEntryID == nil {
		t.Fatalf("unexpected conversion: %+v", conv)
	}
	if conv.Outputs[0].CostAmount != 1_000_000 || conv.Outputs[0].Quantity2 != 10 {
		t.Fatalf("output must take the whole consumed cost and 10 g: %+v", conv.Outputs[0])
	}
	s := stockOf()
	expect(s[p10.ID], 2, 20, 2_000_000)
	expect(s[p5.ID], 2, 10, 1_000_000)

	entries, err := h.je.List(h.ctx, h.userID, h.orgID, h.fyID)
	if err != nil {
		t.Fatal(err)
	}
	var convEntry bool
	for _, e := range entries {
		if e.ID == *conv.JournalEntryID {
			convEntry = true
			if e.Source == nil || e.Source.Kind != "conversion" {
				t.Fatalf("conversion entry must carry its source: %+v", e.Source)
			}
		}
	}
	if !convEntry {
		t.Fatal("conversion journal entry not listed")
	}

	t.Run("update_with_weight_loss", func(t *testing.T) {
		out, err := inv.UpdateConversion(h.ctx, h.userID, conv.ID, invoicing.ConversionInput{
			FiscalYearID: h.fyID, ConversionDate: "2026-04-02",
			Inputs:  []invoicing.ConversionLineInput{{ProductID: p10.ID, Quantity: 1}},
			Outputs: []invoicing.ConversionLineInput{{ProductID: p5.ID, Quantity: 2, Quantity2: 9.5}},
		})
		if err != nil {
			t.Fatalf("update conversion: %v", err)
		}
		if out.TotalCost != 1_000_000 {
			t.Fatalf("total cost changed: %d", out.TotalCost)
		}
		expect(stockOf()[p5.ID], 2, 9.5, 1_000_000)
	})

	t.Run("delete_restores_stock", func(t *testing.T) {
		if err := inv.DeleteConversion(h.ctx, h.userID, conv.ID); err != nil {
			t.Fatalf("delete conversion: %v", err)
		}
		s := stockOf()
		expect(s[p10.ID], 3, 30, 3_000_000)
		expect(s[p5.ID], 0, 0, 0)
		list, err := inv.ListConversions(h.ctx, h.userID, h.orgID, h.fyID)
		if err != nil || len(list) != 0 {
			t.Fatalf("conversions after delete: %v %+v", err, list)
		}
	})
}
