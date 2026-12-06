package invoicing

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/modules/journal"
	"github.com/avent_erp/internal/modules/organization"
	"github.com/avent_erp/internal/modules/tafzili"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/avent_erp/internal/platform/pgerr"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OrgGate interface {
	RequireMember(ctx context.Context, userID, orgID string) error
	RequireAdminister(ctx context.Context, userID, orgID string) error
}

type FiscalGate interface {
	RequireInOrg(ctx context.Context, orgID, fiscalYearID string) error
}

// JournalPoster writes an invoice's journal entry inside the invoice's transaction.
type JournalPoster interface {
	CreateTx(ctx context.Context, q *sqlc.Queries, userID, orgID string, in journal.UpsertInput) (*journal.Entry, error)
	ReplaceTx(ctx context.Context, q *sqlc.Queries, entryID string, in journal.UpsertInput) (*journal.Entry, error)
	DeleteTx(ctx context.Context, q *sqlc.Queries, entryID string) error
}

type Service struct {
	q    *sqlc.Queries
	pool *pgxpool.Pool
	org  OrgGate
	fy   FiscalGate
	je   JournalPoster
}

func NewService(q *sqlc.Queries, pool *pgxpool.Pool, org OrgGate, fy FiscalGate, je JournalPoster) *Service {
	return &Service{q: q, pool: pool, org: org, fy: fy, je: je}
}

type LineInput struct {
	ProductID string  `json:"product_id"`
	Quantity  float64 `json:"quantity" example:"2.5"`
	// Quantity2 is the amount in the product's second unit; omit (or 0) to use quantity × the
	// product's default ratio.
	Quantity2 float64 `json:"quantity2" example:"12.5"`
	UnitPrice int64   `json:"unit_price" example:"1500000"`
	// DiscountValue is a percent for kind "percent" and rials for kind "amount".
	DiscountKind  DiscountKind `json:"discount_kind" enums:"amount,percent"`
	DiscountValue float64      `json:"discount_value"`
	Description   string       `json:"description"`
}

type UpsertInput struct {
	FiscalYearID  string       `json:"fiscal_year_id"`
	Kind          Kind         `json:"kind" example:"sale" enums:"sale,purchase"`
	InvoiceDate   string       `json:"invoice_date" example:"2026-04-01"`
	PartyID       string       `json:"party_id"`
	Description   string       `json:"description"`
	DiscountKind  DiscountKind `json:"discount_kind" enums:"amount,percent"`
	DiscountValue float64      `json:"discount_value"`
	// TaxRate is the VAT percent of this invoice; omit to use the settings default.
	TaxRate *float64    `json:"tax_rate,omitempty" example:"10"`
	Lines   []LineInput `json:"lines"`
}

/* ——— Settings ——— */

func (s *Service) GetSettings(ctx context.Context, userID, orgID string) (*Settings, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	row, err := s.loadSettings(ctx, s.q, oid)
	if err != nil {
		return nil, err
	}
	out := mapSettings(row)
	return &out, nil
}

func (s *Service) UpdateSettings(ctx context.Context, userID, orgID string, in Settings) (*Settings, error) {
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	method := in.CostingMethod
	if method == "" {
		method = MethodAverage
	}
	if !ValidCostMethod(method) {
		return nil, ErrBadMethod
	}
	taxBP, ok := PercentToBP(in.TaxRate)
	if !ok {
		return nil, ErrBadTaxRate
	}
	units := in.UnitsCount
	if units == 0 {
		units = 1
	}
	if units != 1 && units != 2 {
		return nil, ErrBadUnitsCount
	}
	refs := []*string{
		in.ProductAccountID, in.CustomerAccountID, in.SupplierAccountID, in.SalesAccountID, in.CogsAccountID,
		in.SalesTaxAccountID, in.PurchaseTaxAccountID, in.SalesDiscountAccountID,
	}
	ids := make([]pgtype.UUID, len(refs))
	wanted := make([]uuid.UUID, 0, len(refs))
	for i, r := range refs {
		if r == nil || strings.TrimSpace(*r) == "" {
			continue
		}
		id, err := uuid.Parse(strings.TrimSpace(*r))
		if err != nil {
			return nil, ErrBadAccount
		}
		ids[i] = pgtype.UUID{Bytes: id, Valid: true}
		wanted = append(wanted, id)
	}
	if in.CogsEnabled && !ids[4].Valid {
		return nil, errSettingsIncomplete("معین بهای تمام‌شده کالای فروش‌رفته")
	}
	if len(wanted) > 0 {
		accs, err := s.ledgers(ctx, oid, wanted)
		if err != nil {
			return nil, err
		}
		for _, id := range wanted {
			if _, ok := accs[id]; !ok {
				return nil, ErrBadAccount
			}
		}
	}
	row, err := s.q.UpsertInvoiceSettings(ctx, sqlc.UpsertInvoiceSettingsParams{
		OrganizationID:         oid,
		ProductAccountID:       ids[0],
		CustomerAccountID:      ids[1],
		CustomerCodePrefix:     strings.TrimSpace(in.CustomerCodePrefix),
		SupplierAccountID:      ids[2],
		SupplierCodePrefix:     strings.TrimSpace(in.SupplierCodePrefix),
		SalesAccountID:         ids[3],
		CogsEnabled:            in.CogsEnabled,
		CogsAccountID:          ids[4],
		AllowNegativeStock:     in.AllowNegativeStock,
		CostingMethod:          string(method),
		TaxRateBp:              int32(taxBP),
		SalesTaxAccountID:      ids[5],
		PurchaseTaxAccountID:   ids[6],
		SalesDiscountAccountID: ids[7],
		UnitsCount:             int32(units),
	})
	if err != nil {
		return nil, fmt.Errorf("save invoice settings: %w", err)
	}
	out := mapSettings(row)
	return &out, nil
}

func (s *Service) loadSettings(ctx context.Context, q *sqlc.Queries, oid uuid.UUID) (sqlc.InvoiceSetting, error) {
	row, err := q.GetInvoiceSettings(ctx, oid)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.InvoiceSetting{OrganizationID: oid, CostingMethod: string(MethodAverage), UnitsCount: 1}, nil
	}
	if err != nil {
		return sqlc.InvoiceSetting{}, fmt.Errorf("get invoice settings: %w", err)
	}
	return row, nil
}

func settingsMethod(st sqlc.InvoiceSetting) CostMethod {
	if m := CostMethod(st.CostingMethod); ValidCostMethod(m) {
		return m
	}
	return MethodAverage
}

// ledgers loads the given accounts that are active, postable معین of the organization.
func (s *Service) ledgers(ctx context.Context, oid uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]sqlc.Account, error) {
	rows, err := s.q.ListAccountsByIDs(ctx, sqlc.ListAccountsByIDsParams{OrganizationID: oid, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	out := make(map[uuid.UUID]sqlc.Account, len(rows))
	for _, r := range rows {
		if r.OrganizationID == oid && r.IsActive && r.IsPostable && r.Level == string(accounts.LevelLedger) {
			out[r.ID] = r
		}
	}
	return out, nil
}

// setup is the part of the settings one invoice kind needs, with its accounts loaded.
// Optional accounts are nil when not set.
type setup struct {
	kind           Kind
	party          sqlc.Account
	partyPrefix    string
	sales          sqlc.Account
	salesDiscount  *sqlc.Account
	cogs           *sqlc.Account
	tax            *sqlc.Account
	defaultProduct pgtype.UUID
	method         CostMethod
	taxBP          int64
	allowNegative  bool
}

func (s *Service) resolve(ctx context.Context, oid uuid.UUID, kind Kind) (*setup, error) {
	st, err := s.loadSettings(ctx, s.q, oid)
	if err != nil {
		return nil, err
	}
	type need struct {
		id       pgtype.UUID
		name     string
		optional bool
	}
	var needs []need
	if kind == KindSale {
		needs = append(needs,
			need{st.CustomerAccountID, "معین مشتریان", false},
			need{st.SalesAccountID, "معین فروش", false},
			need{st.SalesDiscountAccountID, "معین تخفیفات فروش", true},
			need{st.SalesTaxAccountID, "معین مالیات بر ارزش افزوده فروش", true},
		)
		if st.CogsEnabled {
			needs = append(needs, need{st.CogsAccountID, "معین بهای تمام‌شده کالای فروش‌رفته", false})
		}
	} else {
		needs = append(needs,
			need{st.SupplierAccountID, "معین تأمین‌کنندگان", false},
			need{st.PurchaseTaxAccountID, "معین مالیات بر ارزش افزوده خرید", true},
		)
	}
	ids := make([]uuid.UUID, 0, len(needs))
	for _, n := range needs {
		if !n.id.Valid {
			if n.optional {
				continue
			}
			return nil, errSettingsIncomplete(n.name)
		}
		ids = append(ids, n.id.Bytes)
	}
	accs, err := s.ledgers(ctx, oid, ids)
	if err != nil {
		return nil, err
	}
	for _, n := range needs {
		if !n.id.Valid {
			continue
		}
		if _, ok := accs[n.id.Bytes]; !ok {
			return nil, errSettingsIncomplete(n.name + " (معین انتخاب‌شده غیرفعال یا حذف شده است)")
		}
	}
	opt := func(id pgtype.UUID) *sqlc.Account {
		if !id.Valid {
			return nil
		}
		a := accs[id.Bytes]
		return &a
	}
	out := &setup{
		kind:           kind,
		defaultProduct: st.ProductAccountID,
		method:         settingsMethod(st),
		taxBP:          int64(st.TaxRateBp),
		allowNegative:  st.AllowNegativeStock,
	}
	if kind == KindSale {
		out.party = accs[st.CustomerAccountID.Bytes]
		out.partyPrefix = st.CustomerCodePrefix
		out.sales = accs[st.SalesAccountID.Bytes]
		out.salesDiscount = opt(st.SalesDiscountAccountID)
		out.tax = opt(st.SalesTaxAccountID)
		if st.CogsEnabled {
			out.cogs = opt(st.CogsAccountID)
		}
	} else {
		out.party = accs[st.SupplierAccountID.Bytes]
		out.partyPrefix = st.SupplierCodePrefix
		out.tax = opt(st.PurchaseTaxAccountID)
	}
	return out, nil
}

/* ——— Invoices ——— */

type preparedLine struct {
	product  sqlc.Product
	unit     string
	unit2    string
	ledger   sqlc.Account
	taf      *sqlc.Tafzili // the product's تفصیلی when usable on its inventory معین
	qty      int64
	qty2     int64
	price    int64
	discount Discount
	calc     CalcLineResult
	desc     string
}

type prepared struct {
	date     time.Time
	party    sqlc.Tafzili
	desc     string
	discount Discount
	taxBP    int64
	calc     *Calc
	lines    []preparedLine
}

func parseDiscount(kind DiscountKind, value float64) (Discount, error) {
	if math.IsNaN(value) || value < 0 {
		return Discount{}, ErrBadDiscount
	}
	switch kind {
	case DiscountPercent:
		bp, ok := PercentToBP(value)
		if !ok {
			return Discount{}, ErrBadDiscount
		}
		return Discount{Kind: DiscountPercent, Value: bp}, nil
	case DiscountAmount, "":
		if value != math.Trunc(value) || value > math.MaxInt64/2 {
			return Discount{}, ErrBadDiscount
		}
		return Discount{Kind: DiscountAmount, Value: int64(value)}, nil
	}
	return Discount{}, ErrBadDiscount
}

func (s *Service) prepare(ctx context.Context, oid uuid.UUID, st *setup, in UpsertInput) (*prepared, error) {
	date, err := time.Parse("2006-01-02", strings.TrimSpace(in.InvoiceDate))
	if err != nil {
		return nil, ErrInvalidInput
	}
	if len(in.Lines) == 0 {
		return nil, ErrNoLines
	}
	partyID, err := uuid.Parse(strings.TrimSpace(in.PartyID))
	if err != nil {
		return nil, ErrInvalidParty
	}
	invDiscount, err := parseDiscount(in.DiscountKind, in.DiscountValue)
	if err != nil {
		return nil, err
	}
	taxBP := st.taxBP
	if in.TaxRate != nil {
		bp, ok := PercentToBP(*in.TaxRate)
		if !ok {
			return nil, ErrBadTaxRate
		}
		taxBP = bp
	}

	productIDs := make([]uuid.UUID, len(in.Lines))
	for i, l := range in.Lines {
		pid, err := uuid.Parse(strings.TrimSpace(l.ProductID))
		if err != nil {
			return nil, ErrInvalidProduct
		}
		productIDs[i] = pid
	}
	prows, err := s.q.ListProductsByIDs(ctx, sqlc.ListProductsByIDsParams{OrganizationID: oid, Ids: productIDs})
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	products := make(map[uuid.UUID]sqlc.Product, len(prows))
	tafIDs := []uuid.UUID{partyID}
	ledgerIDs := []uuid.UUID{}
	for _, p := range prows {
		products[p.ID] = p
		if p.TafziliID.Valid {
			tafIDs = append(tafIDs, p.TafziliID.Bytes)
		}
		if p.AccountID.Valid {
			ledgerIDs = append(ledgerIDs, p.AccountID.Bytes)
		}
	}
	if st.defaultProduct.Valid {
		ledgerIDs = append(ledgerIDs, st.defaultProduct.Bytes)
	}
	ledgers, err := s.ledgers(ctx, oid, ledgerIDs)
	if err != nil {
		return nil, err
	}
	trows, err := s.q.ListTafziliByIDs(ctx, sqlc.ListTafziliByIDsParams{OrganizationID: oid, Ids: tafIDs})
	if err != nil {
		return nil, fmt.Errorf("list tafzili: %w", err)
	}
	taf := make(map[uuid.UUID]sqlc.Tafzili, len(trows))
	for _, r := range trows {
		taf[r.ID] = r
	}
	unitNames, err := s.unitNames(ctx, s.q, oid)
	if err != nil {
		return nil, err
	}

	party, ok := taf[partyID]
	if !ok || !usableOn(party, st.party, st.partyPrefix) {
		return nil, ErrInvalidParty
	}
	p := &prepared{date: date, party: party, desc: strings.TrimSpace(in.Description), discount: invDiscount, taxBP: taxBP}
	calcLines := make([]CalcLine, len(in.Lines))
	for i, l := range in.Lines {
		prod, ok := products[productIDs[i]]
		if !ok || !prod.IsActive {
			return nil, ErrInvalidProduct
		}
		ledgerID := prod.AccountID
		if !ledgerID.Valid {
			ledgerID = st.defaultProduct
		}
		ledger, ok := ledgers[ledgerID.Bytes]
		if !ledgerID.Valid || !ok {
			return nil, errProductNoLedger(prod.Name)
		}
		qty, ok := QtyToMilli(l.Quantity)
		if !ok {
			return nil, ErrBadQuantity
		}
		if l.UnitPrice < 0 {
			return nil, ErrBadPrice
		}
		disc, err := parseDiscount(l.DiscountKind, l.DiscountValue)
		if err != nil {
			return nil, err
		}
		qty2, ok := Qty2For(prod.Unit2ID.Valid, prod.Unit2RatioMilli, qty, l.Quantity2)
		if !ok {
			return nil, errQty2Required(prod.Name, unitNames[prod.Unit2ID.Bytes])
		}
		line := preparedLine{
			product: prod, unit: unitNames[prod.UnitID], unit2: unitNames[prod.Unit2ID.Bytes], ledger: ledger, qty: qty, qty2: qty2,
			price: l.UnitPrice, discount: disc, desc: strings.TrimSpace(l.Description),
		}
		if prod.TafziliID.Valid {
			if t, ok := taf[prod.TafziliID.Bytes]; ok && usableOn(t, ledger, "") {
				line.taf = &t
			}
		}
		p.lines = append(p.lines, line)
		calcLines[i] = CalcLine{QtyMilli: qty, UnitPrice: l.UnitPrice, Discount: disc}
	}
	calc, err := Calculate(calcLines, invDiscount, taxBP)
	if err != nil {
		return nil, err
	}
	p.calc = calc
	for i := range p.lines {
		p.lines[i].calc = calc.Lines[i]
	}
	if calc.Tax > 0 && st.tax == nil {
		if st.kind == KindSale {
			return nil, errSettingsIncomplete("معین مالیات بر ارزش افزوده فروش")
		}
		return nil, errSettingsIncomplete("معین مالیات بر ارزش افزوده خرید")
	}
	return p, nil
}

func errProductNoLedger(name string) error {
	return errSettingsIncomplete("معین موجودی کالای «" + name + "»")
}

// usableOn: an active تفصیلی allowed on the معین that also passes the settings prefix.
func usableOn(t sqlc.Tafzili, ledger sqlc.Account, prefix string) bool {
	return t.IsActive && t.OrganizationID == ledger.OrganizationID &&
		tafzili.AllowedOnLedger(pgUUIDString(t.AccountID), ledger.ID.String(), accounts.TafziliMode(ledger.TafziliMode)) &&
		HasPrefix(t.Code, prefix)
}

func (s *Service) Create(ctx context.Context, userID, orgID string, in UpsertInput) (*Invoice, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)
	out, err := s.CreateInTx(ctx, s.q.WithTx(tx), userID, orgID, in)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return out, nil
}

// CreateInTx posts an invoice and its journal entry on q, which must already be inside the
// caller's transaction. The caller commits. Used so an integration link can share that transaction.
func (s *Service) CreateInTx(ctx context.Context, q *sqlc.Queries, userID, orgID string, in UpsertInput) (*Invoice, error) {
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	uid, err := uuid.Parse(userID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	if !ValidKind(in.Kind) {
		return nil, ErrInvalidInput
	}
	fyID, err := uuid.Parse(strings.TrimSpace(in.FiscalYearID))
	if err != nil {
		return nil, ErrInvalidInput
	}
	if err := s.fy.RequireInOrg(ctx, orgID, fyID.String()); err != nil {
		return nil, err
	}
	st, err := s.resolve(ctx, oid, in.Kind)
	if err != nil {
		return nil, err
	}
	p, err := s.prepare(ctx, oid, st, in)
	if err != nil {
		return nil, err
	}
	if err := q.LockInvoicing(ctx, oid.String()); err != nil {
		return nil, fmt.Errorf("lock invoicing: %w", err)
	}
	no, err := q.NextInvoiceNo(ctx, sqlc.NextInvoiceNoParams{OrganizationID: oid, FiscalYearID: fyID, Kind: string(in.Kind)})
	if err != nil {
		return nil, fmt.Errorf("next invoice no: %w", err)
	}
	row, err := q.CreateInvoice(ctx, sqlc.CreateInvoiceParams{
		OrganizationID:  oid,
		FiscalYearID:    fyID,
		Kind:            string(in.Kind),
		InvoiceNo:       no,
		InvoiceDate:     p.date,
		PartyAccountID:  st.party.ID,
		PartyTafziliID:  p.party.ID,
		Description:     p.desc,
		SubtotalAmount:  p.calc.Subtotal,
		DiscountKind:    string(p.discount.Kind),
		DiscountValue:   p.discount.Value,
		DiscountAmount:  p.calc.InvoiceDiscount,
		TaxRateBp:       int32(p.taxBP),
		TaxAmount:       p.calc.Tax,
		TotalAmount:     p.calc.Total,
		CreatedByUserID: uid,
	})
	if err != nil {
		if pgerr.IsUniqueViolation(err) {
			return nil, journal.ErrConflict
		}
		return nil, fmt.Errorf("create invoice: %w", err)
	}
	return s.saveLinesAndPost(ctx, q, userID, row, st, p, nil)
}

func (s *Service) Update(ctx context.Context, userID, id string, in UpsertInput) (*Invoice, error) {
	row, err := s.getRow(ctx, s.q, id)
	if err != nil {
		return nil, err
	}
	orgID := row.OrganizationID.String()
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	if fy := strings.TrimSpace(in.FiscalYearID); fy != "" && fy != row.FiscalYearID.String() {
		return nil, journal.ErrFiscalYearMismatch
	}
	kind := Kind(row.Kind)
	st, err := s.resolve(ctx, row.OrganizationID, kind)
	if err != nil {
		return nil, err
	}
	in.Kind = kind
	p, err := s.prepare(ctx, row.OrganizationID, st, in)
	if err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)
	qtx := s.q.WithTx(tx)
	if err := qtx.LockInvoicing(ctx, orgID); err != nil {
		return nil, fmt.Errorf("lock invoicing: %w", err)
	}
	oldLines, err := qtx.ListInvoiceLinesByInvoiceIDs(ctx, []uuid.UUID{row.ID})
	if err != nil {
		return nil, fmt.Errorf("list invoice lines: %w", err)
	}
	updated, err := qtx.UpdateInvoice(ctx, sqlc.UpdateInvoiceParams{
		ID:             row.ID,
		InvoiceDate:    p.date,
		PartyAccountID: st.party.ID,
		PartyTafziliID: p.party.ID,
		Description:    p.desc,
		SubtotalAmount: p.calc.Subtotal,
		DiscountKind:   string(p.discount.Kind),
		DiscountValue:  p.discount.Value,
		DiscountAmount: p.calc.InvoiceDiscount,
		TaxRateBp:      int32(p.taxBP),
		TaxAmount:      p.calc.Tax,
		TotalAmount:    p.calc.Total,
	})
	if err != nil {
		return nil, fmt.Errorf("update invoice: %w", err)
	}
	if err := qtx.DeleteInvoiceLinesByInvoiceID(ctx, row.ID); err != nil {
		return nil, fmt.Errorf("clear invoice lines: %w", err)
	}
	touched := make([]uuid.UUID, 0, len(oldLines))
	for _, l := range oldLines {
		touched = append(touched, l.ProductID)
	}
	out, err := s.saveLinesAndPost(ctx, qtx, userID, updated, st, p, touched)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return out, nil
}

func (s *Service) Delete(ctx context.Context, userID, id string) error {
	row, err := s.getRow(ctx, s.q, id)
	if err != nil {
		return err
	}
	orgID := row.OrganizationID.String()
	if err := s.mapOrgErr(s.org.RequireAdminister(ctx, userID, orgID)); err != nil {
		return err
	}
	st, err := s.loadSettings(ctx, s.q, row.OrganizationID)
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)
	qtx := s.q.WithTx(tx)
	if err := qtx.LockInvoicing(ctx, orgID); err != nil {
		return fmt.Errorf("lock invoicing: %w", err)
	}
	lines, err := qtx.ListInvoiceLinesByInvoiceIDs(ctx, []uuid.UUID{row.ID})
	if err != nil {
		return fmt.Errorf("list invoice lines: %w", err)
	}
	if n, err := qtx.DeleteInvoice(ctx, row.ID); err != nil {
		return fmt.Errorf("delete invoice: %w", err)
	} else if n == 0 {
		return ErrNotFound
	}
	if row.JournalEntryID.Valid {
		if err := s.je.DeleteTx(ctx, qtx, uuid.UUID(row.JournalEntryID.Bytes).String()); err != nil {
			return err
		}
	}
	if !st.AllowNegativeStock && Kind(row.Kind) == KindPurchase {
		touched := make([]uuid.UUID, 0, len(lines))
		prods, err := s.productsByID(ctx, row.OrganizationID)
		if err != nil {
			return err
		}
		for _, l := range lines {
			if p, ok := prods[l.ProductID]; ok && p.IsService {
				continue
			}
			touched = append(touched, l.ProductID)
		}
		if _, err := s.walkStock(ctx, qtx, row.OrganizationID, settingsMethod(st), touched, true); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Service) List(ctx context.Context, userID, orgID, fiscalYearID string, kind Kind) ([]Invoice, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	fyID, err := uuid.Parse(fiscalYearID)
	if err != nil || !ValidKind(kind) {
		return nil, ErrInvalidInput
	}
	if err := s.fy.RequireInOrg(ctx, orgID, fiscalYearID); err != nil {
		return nil, err
	}
	rows, err := s.q.ListInvoicesByOrgFYKind(ctx, sqlc.ListInvoicesByOrgFYKindParams{
		OrganizationID: oid, FiscalYearID: fyID, Kind: string(kind),
	})
	if err != nil {
		return nil, fmt.Errorf("list invoices: %w", err)
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	lines, err := s.linesByInvoice(ctx, s.q, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Invoice, len(rows))
	for i, r := range rows {
		out[i] = mapInvoice(sqlc.Invoice{
			ID: r.ID, OrganizationID: r.OrganizationID, FiscalYearID: r.FiscalYearID, Kind: r.Kind,
			InvoiceNo: r.InvoiceNo, InvoiceDate: r.InvoiceDate, PartyAccountID: r.PartyAccountID,
			PartyTafziliID: r.PartyTafziliID, Description: r.Description, TotalAmount: r.TotalAmount,
			JournalEntryID: r.JournalEntryID, CreatedByUserID: r.CreatedByUserID,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
			SubtotalAmount: r.SubtotalAmount, DiscountKind: r.DiscountKind, DiscountValue: r.DiscountValue,
			DiscountAmount: r.DiscountAmount, TaxRateBp: r.TaxRateBp, TaxAmount: r.TaxAmount,
		}, r.JournalEntryNo, lines[r.ID])
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, userID, id string) (*Invoice, error) {
	row, err := s.getRow(ctx, s.q, id)
	if err != nil {
		return nil, err
	}
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}
	lines, err := s.linesByInvoice(ctx, s.q, []uuid.UUID{row.ID})
	if err != nil {
		return nil, err
	}
	var entryNo *int32
	if row.JournalEntryID.Valid {
		if je, err := s.q.GetJournalEntryByID(ctx, row.JournalEntryID.Bytes); err == nil {
			entryNo = &je.EntryNo
		}
	}
	out := mapInvoice(row, entryNo, lines[row.ID])
	return &out, nil
}

// saveLinesAndPost inserts the invoice lines, costs sales against the kardex, checks stock and
// writes (or rewrites) the invoice's journal entry. touched lists products of replaced lines.
func (s *Service) saveLinesAndPost(
	ctx context.Context,
	q *sqlc.Queries,
	userID string,
	inv sqlc.Invoice,
	st *setup,
	p *prepared,
	touched []uuid.UUID,
) (*Invoice, error) {
	saved := make([]sqlc.InvoiceLine, 0, len(p.lines))
	for i, l := range p.lines {
		if !l.product.IsService {
			touched = append(touched, l.product.ID)
		}
		row, err := q.CreateInvoiceLine(ctx, sqlc.CreateInvoiceLineParams{
			InvoiceID:            inv.ID,
			LineNo:               int32(i + 1),
			ProductID:            l.product.ID,
			QtyMilli:             l.qty,
			Qty2Milli:            l.qty2,
			UnitPrice:            l.price,
			GrossAmount:          l.calc.Gross,
			DiscountKind:         string(l.discount.Kind),
			DiscountValue:        l.discount.Value,
			DiscountAmount:       l.calc.Discount,
			InvoiceDiscountShare: l.calc.Share,
			Amount:               l.calc.Net,
			Description:          l.desc,
		})
		if err != nil {
			return nil, fmt.Errorf("create invoice line: %w", err)
		}
		saved = append(saved, row)
	}

	steps, err := s.walkStock(ctx, q, inv.OrganizationID, st.method, touched, !st.allowNegative)
	if err != nil {
		return nil, err
	}
	costs := make([]int64, len(saved))
	if inv.Kind == string(KindSale) {
		costByLine := make(map[uuid.UUID]int64, len(saved))
		for _, step := range steps {
			if step.DocID == inv.ID && step.Kind != KindConversion {
				costByLine[step.LineID] = step.Cost
			}
		}
		for i, l := range saved {
			costs[i] = LineCOGS(p.lines[i].product.IsService, costByLine[l.ID])
			if err := q.SetInvoiceLineCost(ctx, sqlc.SetInvoiceLineCostParams{ID: l.ID, CostAmount: costs[i]}); err != nil {
				return nil, fmt.Errorf("set line cost: %w", err)
			}
			saved[i].CostAmount = costs[i]
		}
	}

	entryIn := buildEntry(inv, st, p, costs)
	var entry *journal.Entry
	if inv.JournalEntryID.Valid {
		entry, err = s.je.ReplaceTx(ctx, q, uuid.UUID(inv.JournalEntryID.Bytes).String(), entryIn)
	} else {
		entry, err = s.je.CreateTx(ctx, q, userID, inv.OrganizationID.String(), entryIn)
	}
	if err != nil {
		return nil, err
	}
	entryID, err := uuid.Parse(entry.ID)
	if err != nil {
		return nil, fmt.Errorf("entry id: %w", err)
	}
	inv.JournalEntryID = pgtype.UUID{Bytes: entryID, Valid: true}
	if err := q.SetInvoiceJournalEntry(ctx, sqlc.SetInvoiceJournalEntryParams{ID: inv.ID, JournalEntryID: inv.JournalEntryID}); err != nil {
		return nil, fmt.Errorf("link journal entry: %w", err)
	}
	out := mapInvoice(inv, &entry.EntryNo, saved)
	return &out, nil
}

// walkStock runs the kardex over the organization's movements (as seen by q). With
// requirePositive it fails when any touched product's balance drops below zero.
func (s *Service) walkStock(ctx context.Context, q *sqlc.Queries, oid uuid.UUID, method CostMethod, touched []uuid.UUID, requirePositive bool) ([]Step, error) {
	moves, err := listMovements(ctx, q, oid)
	if err != nil {
		return nil, err
	}
	steps := RunKardex(moves, method)
	if !requirePositive {
		return steps, nil
	}
	check := make(map[uuid.UUID]bool, len(touched))
	for _, id := range touched {
		check[id] = true
	}
	for _, step := range steps {
		if step.BalanceQty < 0 && check[step.ProductID] {
			name := step.ProductID.String()
			if p, err := q.GetProductByID(ctx, step.ProductID); err == nil {
				name = p.Name
			}
			return nil, errInsufficientStock(name, step.Kind, step.DocNo)
		}
	}
	return steps, nil
}

// listMovements returns the invoice and conversion lines of the organization in kardex order.
func listMovements(ctx context.Context, q *sqlc.Queries, oid uuid.UUID) ([]Movement, error) {
	inv, err := q.ListInvoiceMovements(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list stock movements: %w", err)
	}
	conv, err := q.ListConversionMovements(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list conversion movements: %w", err)
	}
	type keyed struct {
		m   Movement
		key kardexKey
	}
	all := make([]keyed, 0, len(inv)+len(conv))
	for _, r := range inv {
		k := Kind(r.Kind)
		all = append(all, keyed{
			m: Movement{
				LineID: r.LineID, DocID: r.InvoiceID, ProductID: r.ProductID, PartyID: r.PartyTafziliID,
				Kind: k, DocNo: r.InvoiceNo, Date: r.InvoiceDate,
				QtyMilli: r.QtyMilli, Qty2Milli: r.Qty2Milli, Amount: r.Amount,
			},
			key: kardexKey{date: r.InvoiceDate, created: r.CreatedAt, kindOrder: kindOrder(k), doc: r.InvoiceID, line: int(r.LineNo)},
		})
	}
	for _, r := range conv {
		produced := r.Direction == string(DirIn)
		line := int(r.LineNo)
		if produced {
			line += 1 << 20
		}
		all = append(all, keyed{
			m: Movement{
				LineID: r.LineID, DocID: r.ConversionID, ProductID: r.ProductID,
				Kind: KindConversion, DocNo: r.ConversionNo, Date: r.ConversionDate, Produced: produced,
				QtyMilli: r.QtyMilli, Qty2Milli: r.Qty2Milli,
			},
			key: kardexKey{date: r.ConversionDate, created: r.CreatedAt, kindOrder: kindOrder(KindConversion), doc: r.ConversionID, line: line},
		})
	}
	sort.SliceStable(all, func(i, j int) bool { return kardexLess(all[i].key, all[j].key) })
	out := make([]Movement, len(all))
	for i, a := range all {
		out[i] = a.m
	}
	return out, nil
}

// unitNames maps the organization's unit ids to their names.
func (s *Service) unitNames(ctx context.Context, q *sqlc.Queries, oid uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := q.ListUnitsByOrg(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list units: %w", err)
	}
	out := make(map[uuid.UUID]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out, nil
}

// qtyLabel is "2.5 کیلوگرم" or, with a second unit, "2 عدد (10 گرم)".
func qtyLabel(qty int64, unit string, qty2 int64, unit2 string) string {
	s := strings.TrimSpace(strconv.FormatFloat(MilliToQty(qty), 'f', -1, 64) + " " + unit)
	if qty2 > 0 && unit2 != "" {
		s += " (" + strconv.FormatFloat(MilliToQty(qty2), 'f', -1, 64) + " " + unit2 + ")"
	}
	return s
}

// buildEntry turns an invoice into journal lines.
//
//	sale:     Dr customer = total · Cr sales = each line net (gross when a sales-discount معین is
//	          set, with Dr discounts) · Cr sales VAT · optional Dr COGS / Cr inventory at cost
//	purchase: Dr inventory معین (product تفصیلی) = each line net · Dr purchase VAT · Cr supplier = total
func buildEntry(inv sqlc.Invoice, st *setup, p *prepared, costs []int64) journal.UpsertInput {
	kind := Kind(inv.Kind)
	head := fmt.Sprintf("%s شماره %d — %s", kind.Label(), inv.InvoiceNo, p.party.Name)
	desc := head
	if p.desc != "" {
		desc += " — " + p.desc
	}
	var lines []journal.LineInput
	add := func(acc sqlc.Account, taf *sqlc.Tafzili, text string, debit, credit int64) {
		if debit <= 0 && credit <= 0 {
			return
		}
		l := journal.LineInput{AccountID: acc.ID.String(), Description: text, Debit: debit, Credit: credit}
		if taf != nil {
			id := taf.ID.String()
			l.TafziliID = &id
		}
		lines = append(lines, l)
	}
	itemText := func(l preparedLine) string {
		return fmt.Sprintf("%s × %s", l.product.Name, qtyLabel(l.qty, l.unit, l.qty2, l.unit2))
	}
	// perProduct posts one line per invoice line when the معین accepts the product تفصیلی,
	// otherwise a single aggregated line.
	perProduct := func(acc sqlc.Account, amounts []int64, debit bool) {
		var rest int64
		for i, l := range p.lines {
			if amounts[i] <= 0 {
				continue
			}
			if l.taf != nil && usableOn(*l.taf, acc, "") {
				if debit {
					add(acc, l.taf, itemText(l), amounts[i], 0)
				} else {
					add(acc, l.taf, itemText(l), 0, amounts[i])
				}
			} else {
				rest += amounts[i]
			}
		}
		if debit {
			add(acc, nil, head, rest, 0)
		} else {
			add(acc, nil, head, 0, rest)
		}
	}
	party := p.party
	c := p.calc
	taxText := fmt.Sprintf("مالیات بر ارزش افزوده %s٪ — %s", strconv.FormatFloat(BPToPercent(p.taxBP), 'f', -1, 64), head)

	if kind == KindSale {
		add(st.party, &party, head, c.Total, 0)
		amounts := make([]int64, len(p.lines))
		for i, l := range p.lines {
			amounts[i] = l.calc.Net
			if st.salesDiscount != nil {
				amounts[i] = l.calc.Gross
			}
		}
		perProduct(st.sales, amounts, false)
		if st.salesDiscount != nil {
			add(*st.salesDiscount, nil, "تخفیف "+head, c.LinesDiscount+c.InvoiceDiscount, 0)
		}
		if st.tax != nil {
			add(*st.tax, nil, taxText, 0, c.Tax)
		}
		if st.cogs != nil {
			perProduct(*st.cogs, costs, true)
			for i, l := range p.lines {
				add(l.ledger, l.taf, "بهای تمام‌شده "+itemText(l), 0, costs[i])
			}
		}
	} else {
		for _, l := range p.lines {
			add(l.ledger, l.taf, itemText(l), l.calc.Net, 0)
		}
		if st.tax != nil {
			add(*st.tax, nil, taxText, c.Tax, 0)
		}
		add(st.party, &party, head, 0, c.Total)
	}
	return journal.UpsertInput{
		FiscalYearID: inv.FiscalYearID.String(),
		EntryDate:    p.date.Format("2006-01-02"),
		Description:  desc,
		Lines:        lines,
	}
}

func (s *Service) linesByInvoice(ctx context.Context, q *sqlc.Queries, ids []uuid.UUID) (map[uuid.UUID][]sqlc.InvoiceLine, error) {
	out := make(map[uuid.UUID][]sqlc.InvoiceLine, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.ListInvoiceLinesByInvoiceIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list invoice lines: %w", err)
	}
	for _, r := range rows {
		out[r.InvoiceID] = append(out[r.InvoiceID], r)
	}
	return out, nil
}

func (s *Service) getRow(ctx context.Context, q *sqlc.Queries, id string) (sqlc.Invoice, error) {
	uid, err := uuid.Parse(strings.TrimSpace(id))
	if err != nil {
		return sqlc.Invoice{}, ErrNotFound
	}
	row, err := q.GetInvoiceByID(ctx, uid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Invoice{}, ErrNotFound
		}
		return sqlc.Invoice{}, fmt.Errorf("get invoice: %w", err)
	}
	return row, nil
}

func (s *Service) mapOrgErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, organization.ErrForbidden) {
		return ErrForbidden
	}
	return err
}

func mapSettings(row sqlc.InvoiceSetting) Settings {
	return Settings{
		ProductAccountID:       pgUUIDString(row.ProductAccountID),
		CustomerAccountID:      pgUUIDString(row.CustomerAccountID),
		CustomerCodePrefix:     row.CustomerCodePrefix,
		SupplierAccountID:      pgUUIDString(row.SupplierAccountID),
		SupplierCodePrefix:     row.SupplierCodePrefix,
		SalesAccountID:         pgUUIDString(row.SalesAccountID),
		SalesDiscountAccountID: pgUUIDString(row.SalesDiscountAccountID),
		CogsEnabled:            row.CogsEnabled,
		CogsAccountID:          pgUUIDString(row.CogsAccountID),
		AllowNegativeStock:     row.AllowNegativeStock,
		CostingMethod:          settingsMethod(row),
		TaxRate:                BPToPercent(int64(row.TaxRateBp)),
		SalesTaxAccountID:      pgUUIDString(row.SalesTaxAccountID),
		PurchaseTaxAccountID:   pgUUIDString(row.PurchaseTaxAccountID),
		UnitsCount:             unitsCount(row),
	}
}

func unitsCount(row sqlc.InvoiceSetting) int {
	if row.UnitsCount == 2 {
		return 2
	}
	return 1
}

func discountValue(kind string, v int64) float64 {
	if DiscountKind(kind) == DiscountPercent {
		return BPToPercent(v)
	}
	return float64(v)
}

func discountKind(kind string) DiscountKind {
	if DiscountKind(kind) == DiscountPercent {
		return DiscountPercent
	}
	return DiscountAmount
}

func mapInvoice(row sqlc.Invoice, entryNo *int32, lines []sqlc.InvoiceLine) Invoice {
	out := Invoice{
		ID:             row.ID.String(),
		OrganizationID: row.OrganizationID.String(),
		FiscalYearID:   row.FiscalYearID.String(),
		Kind:           Kind(row.Kind),
		InvoiceNo:      row.InvoiceNo,
		InvoiceDate:    row.InvoiceDate.Format("2006-01-02"),
		PartyAccountID: row.PartyAccountID.String(),
		PartyID:        row.PartyTafziliID.String(),
		Description:    row.Description,
		SubtotalAmount: row.SubtotalAmount,
		DiscountKind:   discountKind(row.DiscountKind),
		DiscountValue:  discountValue(row.DiscountKind, row.DiscountValue),
		DiscountAmount: row.DiscountAmount,
		TaxRate:        BPToPercent(int64(row.TaxRateBp)),
		TaxAmount:      row.TaxAmount,
		TotalAmount:    row.TotalAmount,
		JournalEntryID: pgUUIDString(row.JournalEntryID),
		JournalEntryNo: entryNo,
		Lines:          make([]Line, len(lines)),
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
	for i, l := range lines {
		out.LinesDiscount += l.DiscountAmount
		out.Lines[i] = Line{
			ID:                   l.ID.String(),
			LineNo:               l.LineNo,
			ProductID:            l.ProductID.String(),
			Quantity:             MilliToQty(l.QtyMilli),
			Quantity2:            MilliToQty(l.Qty2Milli),
			UnitPrice:            l.UnitPrice,
			GrossAmount:          l.GrossAmount,
			DiscountKind:         discountKind(l.DiscountKind),
			DiscountValue:        discountValue(l.DiscountKind, l.DiscountValue),
			DiscountAmount:       l.DiscountAmount,
			InvoiceDiscountShare: l.InvoiceDiscountShare,
			Amount:               l.Amount,
			CostAmount:           l.CostAmount,
			Description:          l.Description,
		}
	}
	return out
}

func pgUUIDString(id pgtype.UUID) *string {
	if !id.Valid {
		return nil
	}
	s := uuid.UUID(id.Bytes).String()
	return &s
}
