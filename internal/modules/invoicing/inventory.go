package invoicing

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/google/uuid"
)

// StockRow summarizes one product over a date range. Quantities are in the product's unit (the
// *Qty2 fields in its second unit); amounts in rials. In covers purchases and conversion output,
// Out sales and conversion input.
type StockRow struct {
	ProductID    string  `json:"product_id"`
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	Group        string  `json:"group"`
	Unit         string  `json:"unit"`
	Unit2        string  `json:"unit2"`
	IsActive     bool    `json:"is_active"`
	OpeningQty   float64 `json:"opening_qty"`
	OpeningQty2  float64 `json:"opening_qty2"`
	OpeningValue int64   `json:"opening_value"`
	InQty        float64 `json:"in_qty"`
	InQty2       float64 `json:"in_qty2"`
	InValue      int64   `json:"in_value"`
	InRate       int64   `json:"in_rate"`
	OutQty       float64 `json:"out_qty"`
	OutQty2      float64 `json:"out_qty2"`
	OutCost      int64   `json:"out_cost"`
	SalesAmount  int64   `json:"sales_amount"`
	BalanceQty   float64 `json:"balance_qty"`
	BalanceQty2  float64 `json:"balance_qty2"`
	BalanceValue int64   `json:"balance_value"`
	AvgCost      int64   `json:"avg_cost"`
}

// KardexRow is one line of a product's kardex. Kind "opening" carries the balance before the
// range; for kind "conversion" InvoiceID/InvoiceNo are the conversion's.
type KardexRow struct {
	Kind         string  `json:"kind" enums:"opening,purchase,sale,conversion"`
	Date         string  `json:"date,omitempty"`
	InvoiceID    string  `json:"invoice_id,omitempty"`
	InvoiceNo    int32   `json:"invoice_no,omitempty"`
	PartyID      string  `json:"party_id,omitempty"`
	PartyName    string  `json:"party_name,omitempty"`
	InQty        float64 `json:"in_qty"`
	InQty2       float64 `json:"in_qty2"`
	InRate       int64   `json:"in_rate"`
	InValue      int64   `json:"in_value"`
	OutQty       float64 `json:"out_qty"`
	OutQty2      float64 `json:"out_qty2"`
	OutRate      int64   `json:"out_rate"`
	OutValue     int64   `json:"out_value"`
	SaleAmount   int64   `json:"sale_amount"`
	BalanceQty   float64 `json:"balance_qty"`
	BalanceQty2  float64 `json:"balance_qty2"`
	BalanceRate  int64   `json:"balance_rate"`
	BalanceValue int64   `json:"balance_value"`
}

type Kardex struct {
	ProductID string      `json:"product_id"`
	Code      string      `json:"code"`
	Name      string      `json:"name"`
	Unit      string      `json:"unit"`
	Unit2     string      `json:"unit2"`
	Method    CostMethod  `json:"costing_method"`
	Rows      []KardexRow `json:"rows"`
}

type dateRange struct {
	from, to *time.Time
}

func parseRange(from, to string) (dateRange, error) {
	var r dateRange
	for _, p := range []struct {
		raw string
		dst **time.Time
	}{{from, &r.from}, {to, &r.to}} {
		raw := strings.TrimSpace(p.raw)
		if raw == "" {
			continue
		}
		d, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return r, ErrInvalidInput
		}
		*p.dst = &d
	}
	if r.from != nil && r.to != nil && r.to.Before(*r.from) {
		return r, ErrInvalidInput
	}
	return r, nil
}

func (r dateRange) before(d time.Time) bool { return r.from != nil && d.Before(*r.from) }
func (r dateRange) after(d time.Time) bool  { return r.to != nil && d.After(*r.to) }

func rate(value, qtyMilli int64) int64 {
	if qtyMilli == 0 {
		return 0
	}
	v, _ := MulDiv(value, milli, qtyMilli)
	return v
}

// Stock lists every product of the catalog with its movements in the range.
func (s *Service) Stock(ctx context.Context, userID, orgID, from, to string) ([]StockRow, error) {
	oid, rng, err := s.reportScope(ctx, userID, orgID, from, to)
	if err != nil {
		return nil, err
	}
	method, err := s.orgMethod(ctx, oid)
	if err != nil {
		return nil, err
	}
	moves, err := listMovements(ctx, s.q, oid)
	if err != nil {
		return nil, err
	}
	products, err := s.productsByID(ctx, oid)
	if err != nil {
		return nil, err
	}
	units, err := s.unitNames(ctx, s.q, oid)
	if err != nil {
		return nil, err
	}

	type acc struct {
		row                        StockRow
		openQty, openQty2, openVal int64
		inQty, inQty2              int64
		outQty, outQty2            int64
		balQty, balQty2, balVal    int64
	}
	byProduct := map[uuid.UUID]*acc{}
	get := func(id uuid.UUID) *acc {
		a := byProduct[id]
		if a == nil {
			p := products[id]
			a = &acc{row: StockRow{
				ProductID: id.String(), Code: p.Code, Name: p.Name, Group: p.GroupName,
				Unit: units[p.UnitID], Unit2: units[p.Unit2ID.Bytes], IsActive: p.IsActive,
			}}
			byProduct[id] = a
		}
		return a
	}
	for id, p := range products {
		if p.IsService {
			continue
		}
		get(id)
	}

	for _, step := range RunKardex(moves, method) {
		if rng.after(step.Date) {
			continue
		}
		a := get(step.ProductID)
		a.balQty, a.balQty2, a.balVal = step.BalanceQty, step.BalanceQty2, step.BalanceValue
		if rng.before(step.Date) {
			a.openQty, a.openQty2, a.openVal = step.BalanceQty, step.BalanceQty2, step.BalanceValue
			continue
		}
		if step.Incoming() {
			a.inQty += step.QtyMilli
			a.inQty2 += step.Qty2Milli
			a.row.InValue += step.Cost
		} else {
			a.outQty += step.QtyMilli
			a.outQty2 += step.Qty2Milli
			a.row.OutCost += step.Cost
			a.row.SalesAmount += step.Amount
		}
	}

	out := make([]StockRow, 0, len(byProduct))
	for _, a := range byProduct {
		r := a.row
		r.OpeningQty, r.OpeningQty2, r.OpeningValue = MilliToQty(a.openQty), MilliToQty(a.openQty2), a.openVal
		r.InQty, r.InQty2, r.InRate = MilliToQty(a.inQty), MilliToQty(a.inQty2), rate(r.InValue, a.inQty)
		r.OutQty, r.OutQty2 = MilliToQty(a.outQty), MilliToQty(a.outQty2)
		r.BalanceQty, r.BalanceQty2, r.BalanceValue = MilliToQty(a.balQty), MilliToQty(a.balQty2), a.balVal
		if a.balQty > 0 {
			r.AvgCost = rate(a.balVal, a.balQty)
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			if out[i].Group == "" || out[j].Group == "" {
				return out[j].Group == ""
			}
			return out[i].Group < out[j].Group
		}
		if out[i].Code != out[j].Code {
			return codeLess(out[i].Code, out[j].Code)
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (s *Service) Kardex(ctx context.Context, userID, orgID, productID, from, to string) (*Kardex, error) {
	oid, rng, err := s.reportScope(ctx, userID, orgID, from, to)
	if err != nil {
		return nil, err
	}
	pid, err := uuid.Parse(strings.TrimSpace(productID))
	if err != nil {
		return nil, ErrInvalidProduct
	}
	product, err := s.q.GetProductByID(ctx, pid)
	if err != nil || product.OrganizationID != oid {
		return nil, ErrProductNotFound
	}
	method, err := s.orgMethod(ctx, oid)
	if err != nil {
		return nil, err
	}
	taf, err := s.tafziliByID(ctx, oid)
	if err != nil {
		return nil, err
	}
	moves, err := listMovements(ctx, s.q, oid)
	if err != nil {
		return nil, err
	}
	units, err := s.unitNames(ctx, s.q, oid)
	if err != nil {
		return nil, err
	}

	out := &Kardex{
		ProductID: pid.String(), Code: product.Code, Name: product.Name,
		Unit: units[product.UnitID], Unit2: units[product.Unit2ID.Bytes],
		Method: method, Rows: []KardexRow{},
	}
	var openQty, openQty2, openVal int64
	hasOpening := rng.from != nil
	for _, step := range RunKardex(moves, method) {
		if step.ProductID != pid || rng.after(step.Date) {
			continue
		}
		if rng.before(step.Date) {
			openQty, openQty2, openVal = step.BalanceQty, step.BalanceQty2, step.BalanceValue
			continue
		}
		row := KardexRow{
			Kind:         string(step.Kind),
			Date:         step.Date.Format("2006-01-02"),
			InvoiceID:    step.DocID.String(),
			InvoiceNo:    step.DocNo,
			BalanceQty:   MilliToQty(step.BalanceQty),
			BalanceQty2:  MilliToQty(step.BalanceQty2),
			BalanceValue: step.BalanceValue,
			BalanceRate:  rate(step.BalanceValue, step.BalanceQty),
		}
		if step.Kind != KindConversion {
			row.PartyID = step.PartyID.String()
			row.PartyName = taf[step.PartyID].Name
		}
		if step.Incoming() {
			row.InQty, row.InQty2 = MilliToQty(step.QtyMilli), MilliToQty(step.Qty2Milli)
			row.InValue, row.InRate = step.Cost, rate(step.Cost, step.QtyMilli)
		} else {
			row.OutQty, row.OutQty2 = MilliToQty(step.QtyMilli), MilliToQty(step.Qty2Milli)
			row.OutValue, row.OutRate = step.Cost, rate(step.Cost, step.QtyMilli)
			row.SaleAmount = step.Amount
		}
		out.Rows = append(out.Rows, row)
	}
	if hasOpening {
		opening := KardexRow{
			Kind:         "opening",
			Date:         rng.from.Format("2006-01-02"),
			BalanceQty:   MilliToQty(openQty),
			BalanceQty2:  MilliToQty(openQty2),
			BalanceValue: openVal,
			BalanceRate:  rate(openVal, openQty),
		}
		out.Rows = append([]KardexRow{opening}, out.Rows...)
	}
	return out, nil
}

func (s *Service) orgMethod(ctx context.Context, oid uuid.UUID) (CostMethod, error) {
	st, err := s.loadSettings(ctx, s.q, oid)
	if err != nil {
		return "", err
	}
	return settingsMethod(st), nil
}

func (s *Service) reportScope(ctx context.Context, userID, orgID, from, to string) (uuid.UUID, dateRange, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return uuid.UUID{}, dateRange{}, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return uuid.UUID{}, dateRange{}, ErrInvalidInput
	}
	rng, err := parseRange(from, to)
	return oid, rng, err
}

func (s *Service) productsByID(ctx context.Context, oid uuid.UUID) (map[uuid.UUID]sqlc.Product, error) {
	rows, err := s.q.ListProductsByOrg(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	out := make(map[uuid.UUID]sqlc.Product, len(rows))
	for _, r := range rows {
		out[r.ID] = r
	}
	return out, nil
}

func (s *Service) tafziliByID(ctx context.Context, oid uuid.UUID) (map[uuid.UUID]sqlc.Tafzili, error) {
	rows, err := s.q.ListTafziliByOrgID(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list tafzili: %w", err)
	}
	out := make(map[uuid.UUID]sqlc.Tafzili, len(rows))
	for _, r := range rows {
		out[r.ID] = r
	}
	return out, nil
}

// codeLess orders codes numerically when both are numbers ("9" before "10").
func codeLess(a, b string) bool {
	if len(a) != len(b) && isDigits(a) && isDigits(b) {
		return len(a) < len(b)
	}
	return a < b
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}
