package invoicing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/avent_erp/internal/modules/journal"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/avent_erp/internal/platform/pgerr"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Direction says whether a conversion line consumes stock (out) or produces it (in).
type Direction string

const (
	DirOut Direction = "out"
	DirIn  Direction = "in"
)

type ConversionLineInput struct {
	ProductID string  `json:"product_id"`
	Quantity  float64 `json:"quantity" example:"1"`
	// Quantity2 is the amount in the product's second unit; omit to use its default ratio.
	Quantity2   float64 `json:"quantity2" example:"10"`
	Description string  `json:"description"`
}

// ConversionInput turns the Inputs into the Outputs (one 10 g pellet into two 5 g pellets). The
// cost of the inputs under the costing method moves to the outputs in proportion to their
// second-unit amounts when every output has one, otherwise to their quantities.
type ConversionInput struct {
	FiscalYearID   string                `json:"fiscal_year_id"`
	ConversionDate string                `json:"conversion_date" example:"2026-04-01"`
	Description    string                `json:"description"`
	Inputs         []ConversionLineInput `json:"inputs"`
	Outputs        []ConversionLineInput `json:"outputs"`
}

type ConversionLine struct {
	ID          string  `json:"id"`
	LineNo      int32   `json:"line_no"`
	ProductID   string  `json:"product_id"`
	Quantity    float64 `json:"quantity"`
	Quantity2   float64 `json:"quantity2"`
	CostAmount  int64   `json:"cost_amount"`
	Description string  `json:"description"`
}

type Conversion struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organization_id"`
	FiscalYearID   string `json:"fiscal_year_id"`
	ConversionNo   int32  `json:"conversion_no"`
	ConversionDate string `json:"conversion_date"`
	Description    string `json:"description"`
	// TotalCost is the cost consumed by the inputs and handed to the outputs.
	TotalCost      int64            `json:"total_cost"`
	JournalEntryID *string          `json:"journal_entry_id,omitempty"`
	JournalEntryNo *int32           `json:"journal_entry_no,omitempty"`
	Inputs         []ConversionLine `json:"inputs"`
	Outputs        []ConversionLine `json:"outputs"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
}

type convLine struct {
	dir         Direction
	product     sqlc.Product
	unit, unit2 string
	ledger      sqlc.Account
	taf         *sqlc.Tafzili
	qty, qty2   int64
	desc        string
}

type convPrepared struct {
	date  time.Time
	desc  string
	lines []convLine // consumed lines first
}

func (s *Service) prepareConversion(ctx context.Context, oid uuid.UUID, in ConversionInput) (*convPrepared, error) {
	date, err := time.Parse("2006-01-02", strings.TrimSpace(in.ConversionDate))
	if err != nil {
		return nil, ErrInvalidInput
	}
	if len(in.Inputs) == 0 || len(in.Outputs) == 0 {
		return nil, ErrConversionLines
	}
	st, err := s.loadSettings(ctx, s.q, oid)
	if err != nil {
		return nil, err
	}
	type raw struct {
		dir Direction
		in  ConversionLineInput
		id  uuid.UUID
	}
	all := make([]raw, 0, len(in.Inputs)+len(in.Outputs))
	ids := make([]uuid.UUID, 0, cap(all))
	for _, group := range []struct {
		dir   Direction
		lines []ConversionLineInput
	}{{DirOut, in.Inputs}, {DirIn, in.Outputs}} {
		for _, l := range group.lines {
			id, err := uuid.Parse(strings.TrimSpace(l.ProductID))
			if err != nil {
				return nil, ErrInvalidProduct
			}
			all = append(all, raw{group.dir, l, id})
			ids = append(ids, id)
		}
	}
	prows, err := s.q.ListProductsByIDs(ctx, sqlc.ListProductsByIDsParams{OrganizationID: oid, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	products := make(map[uuid.UUID]sqlc.Product, len(prows))
	ledgerIDs := []uuid.UUID{}
	tafIDs := []uuid.UUID{}
	for _, p := range prows {
		products[p.ID] = p
		if p.AccountID.Valid {
			ledgerIDs = append(ledgerIDs, p.AccountID.Bytes)
		}
		if p.TafziliID.Valid {
			tafIDs = append(tafIDs, p.TafziliID.Bytes)
		}
	}
	if st.ProductAccountID.Valid {
		ledgerIDs = append(ledgerIDs, st.ProductAccountID.Bytes)
	}
	ledgers, err := s.ledgers(ctx, oid, ledgerIDs)
	if err != nil {
		return nil, err
	}
	taf := map[uuid.UUID]sqlc.Tafzili{}
	if len(tafIDs) > 0 {
		trows, err := s.q.ListTafziliByIDs(ctx, sqlc.ListTafziliByIDsParams{OrganizationID: oid, Ids: tafIDs})
		if err != nil {
			return nil, fmt.Errorf("list tafzili: %w", err)
		}
		for _, r := range trows {
			taf[r.ID] = r
		}
	}
	units, err := s.unitNames(ctx, s.q, oid)
	if err != nil {
		return nil, err
	}

	p := &convPrepared{date: date, desc: strings.TrimSpace(in.Description)}
	for _, r := range all {
		prod, ok := products[r.id]
		if !ok || !prod.IsActive || prod.IsService {
			return nil, ErrInvalidProduct
		}
		ledgerID := prod.AccountID
		if !ledgerID.Valid {
			ledgerID = st.ProductAccountID
		}
		ledger, ok := ledgers[ledgerID.Bytes]
		if !ledgerID.Valid || !ok {
			return nil, errProductNoLedger(prod.Name)
		}
		qty, ok := QtyToMilli(r.in.Quantity)
		if !ok {
			return nil, ErrBadQuantity
		}
		qty2, ok := Qty2For(prod.Unit2ID.Valid, prod.Unit2RatioMilli, qty, r.in.Quantity2)
		if !ok {
			return nil, errQty2Required(prod.Name, units[prod.Unit2ID.Bytes])
		}
		line := convLine{
			dir: r.dir, product: prod, unit: units[prod.UnitID], unit2: units[prod.Unit2ID.Bytes],
			ledger: ledger, qty: qty, qty2: qty2, desc: strings.TrimSpace(r.in.Description),
		}
		if prod.TafziliID.Valid {
			if t, ok := taf[prod.TafziliID.Bytes]; ok && usableOn(t, ledger, "") {
				line.taf = &t
			}
		}
		p.lines = append(p.lines, line)
	}
	return p, nil
}

func (s *Service) CreateConversion(ctx context.Context, userID, orgID string, in ConversionInput) (*Conversion, error) {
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
	fyID, err := uuid.Parse(strings.TrimSpace(in.FiscalYearID))
	if err != nil {
		return nil, ErrInvalidInput
	}
	if err := s.fy.RequireInOrg(ctx, orgID, fyID.String()); err != nil {
		return nil, err
	}
	p, err := s.prepareConversion(ctx, oid, in)
	if err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)
	qtx := s.q.WithTx(tx)
	if err := qtx.LockInvoicing(ctx, oid.String()); err != nil {
		return nil, fmt.Errorf("lock invoicing: %w", err)
	}
	no, err := qtx.NextConversionNo(ctx, sqlc.NextConversionNoParams{OrganizationID: oid, FiscalYearID: fyID})
	if err != nil {
		return nil, fmt.Errorf("next conversion no: %w", err)
	}
	row, err := qtx.CreateConversion(ctx, sqlc.CreateConversionParams{
		OrganizationID: oid, FiscalYearID: fyID, ConversionNo: no,
		ConversionDate: p.date, Description: p.desc, CreatedByUserID: uid,
	})
	if err != nil {
		if pgerr.IsUniqueViolation(err) {
			return nil, journal.ErrConflict
		}
		return nil, fmt.Errorf("create conversion: %w", err)
	}
	out, err := s.saveConversionLines(ctx, qtx, userID, row, p, nil)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return out, nil
}

func (s *Service) UpdateConversion(ctx context.Context, userID, id string, in ConversionInput) (*Conversion, error) {
	row, err := s.getConversionRow(ctx, id)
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
	p, err := s.prepareConversion(ctx, row.OrganizationID, in)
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
	old, err := qtx.ListConversionLinesByIDs(ctx, []uuid.UUID{row.ID})
	if err != nil {
		return nil, fmt.Errorf("list conversion lines: %w", err)
	}
	updated, err := qtx.UpdateConversion(ctx, sqlc.UpdateConversionParams{ID: row.ID, ConversionDate: p.date, Description: p.desc})
	if err != nil {
		return nil, fmt.Errorf("update conversion: %w", err)
	}
	if err := qtx.DeleteConversionLines(ctx, row.ID); err != nil {
		return nil, fmt.Errorf("clear conversion lines: %w", err)
	}
	touched := make([]uuid.UUID, 0, len(old))
	for _, l := range old {
		touched = append(touched, l.ProductID)
	}
	out, err := s.saveConversionLines(ctx, qtx, userID, updated, p, touched)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return out, nil
}

func (s *Service) DeleteConversion(ctx context.Context, userID, id string) error {
	row, err := s.getConversionRow(ctx, id)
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
	lines, err := qtx.ListConversionLinesByIDs(ctx, []uuid.UUID{row.ID})
	if err != nil {
		return fmt.Errorf("list conversion lines: %w", err)
	}
	if n, err := qtx.DeleteConversion(ctx, row.ID); err != nil {
		return fmt.Errorf("delete conversion: %w", err)
	} else if n == 0 {
		return ErrConversionNotFound
	}
	if row.JournalEntryID.Valid {
		if err := s.je.DeleteTx(ctx, qtx, uuid.UUID(row.JournalEntryID.Bytes).String()); err != nil {
			return err
		}
	}
	if !st.AllowNegativeStock {
		touched := make([]uuid.UUID, 0, len(lines))
		for _, l := range lines {
			if l.Direction == string(DirIn) {
				touched = append(touched, l.ProductID)
			}
		}
		if _, err := s.walkStock(ctx, qtx, row.OrganizationID, settingsMethod(st), touched, true); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Service) ListConversions(ctx context.Context, userID, orgID, fiscalYearID string) ([]Conversion, error) {
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, orgID)); err != nil {
		return nil, err
	}
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	fyID, err := uuid.Parse(fiscalYearID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	if err := s.fy.RequireInOrg(ctx, orgID, fiscalYearID); err != nil {
		return nil, err
	}
	rows, err := s.q.ListConversionsByOrgFY(ctx, sqlc.ListConversionsByOrgFYParams{OrganizationID: oid, FiscalYearID: fyID})
	if err != nil {
		return nil, fmt.Errorf("list conversions: %w", err)
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	lines, err := s.conversionLines(ctx, s.q, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Conversion, len(rows))
	for i, r := range rows {
		out[i] = mapConversion(sqlc.StockConversion{
			ID: r.ID, OrganizationID: r.OrganizationID, FiscalYearID: r.FiscalYearID,
			ConversionNo: r.ConversionNo, ConversionDate: r.ConversionDate, Description: r.Description,
			JournalEntryID: r.JournalEntryID, CreatedByUserID: r.CreatedByUserID,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}, r.JournalEntryNo, lines[r.ID])
	}
	return out, nil
}

func (s *Service) GetConversion(ctx context.Context, userID, id string) (*Conversion, error) {
	row, err := s.getConversionRow(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.mapOrgErr(s.org.RequireMember(ctx, userID, row.OrganizationID.String())); err != nil {
		return nil, err
	}
	lines, err := s.conversionLines(ctx, s.q, []uuid.UUID{row.ID})
	if err != nil {
		return nil, err
	}
	var entryNo *int32
	if row.JournalEntryID.Valid {
		if je, err := s.q.GetJournalEntryByID(ctx, row.JournalEntryID.Bytes); err == nil {
			entryNo = &je.EntryNo
		}
	}
	out := mapConversion(row, entryNo, lines[row.ID])
	return &out, nil
}

// saveConversionLines inserts the lines, costs them against the kardex, checks stock and writes
// (or rewrites, or removes when nothing is moved) the conversion's journal entry.
func (s *Service) saveConversionLines(
	ctx context.Context,
	q *sqlc.Queries,
	userID string,
	row sqlc.StockConversion,
	p *convPrepared,
	touched []uuid.UUID,
) (*Conversion, error) {
	st, err := s.loadSettings(ctx, q, row.OrganizationID)
	if err != nil {
		return nil, err
	}
	saved := make([]sqlc.StockConversionLine, 0, len(p.lines))
	counters := map[Direction]int32{}
	for _, l := range p.lines {
		counters[l.dir]++
		r, err := q.CreateConversionLine(ctx, sqlc.CreateConversionLineParams{
			ConversionID: row.ID, Direction: string(l.dir), LineNo: counters[l.dir],
			ProductID: l.product.ID, QtyMilli: l.qty, Qty2Milli: l.qty2, Description: l.desc,
		})
		if err != nil {
			return nil, fmt.Errorf("create conversion line: %w", err)
		}
		saved = append(saved, r)
		touched = append(touched, l.product.ID)
	}

	steps, err := s.walkStock(ctx, q, row.OrganizationID, settingsMethod(st), touched, !st.AllowNegativeStock)
	if err != nil {
		return nil, err
	}
	costByLine := map[uuid.UUID]int64{}
	for _, step := range steps {
		if step.Kind == KindConversion && step.DocID == row.ID {
			costByLine[step.LineID] = step.Cost
		}
	}
	costs := make([]int64, len(saved))
	for i, l := range saved {
		costs[i] = costByLine[l.ID]
		if err := q.SetConversionLineCost(ctx, sqlc.SetConversionLineCostParams{ID: l.ID, CostAmount: costs[i]}); err != nil {
			return nil, fmt.Errorf("set conversion line cost: %w", err)
		}
		saved[i].CostAmount = costs[i]
	}

	entryIn := buildConversionEntry(row, p, costs)
	var entryNo *int32
	switch {
	case len(entryIn.Lines) == 0 && row.JournalEntryID.Valid:
		old := uuid.UUID(row.JournalEntryID.Bytes).String()
		row.JournalEntryID = pgtype.UUID{}
		if err := q.SetConversionJournalEntry(ctx, sqlc.SetConversionJournalEntryParams{ID: row.ID}); err != nil {
			return nil, fmt.Errorf("unlink journal entry: %w", err)
		}
		if err := s.je.DeleteTx(ctx, q, old); err != nil {
			return nil, err
		}
	case len(entryIn.Lines) > 0:
		var entry *journal.Entry
		if row.JournalEntryID.Valid {
			entry, err = s.je.ReplaceTx(ctx, q, uuid.UUID(row.JournalEntryID.Bytes).String(), entryIn)
		} else {
			entry, err = s.je.CreateTx(ctx, q, userID, row.OrganizationID.String(), entryIn)
		}
		if err != nil {
			return nil, err
		}
		entryID, err := uuid.Parse(entry.ID)
		if err != nil {
			return nil, fmt.Errorf("entry id: %w", err)
		}
		row.JournalEntryID = pgtype.UUID{Bytes: entryID, Valid: true}
		if err := q.SetConversionJournalEntry(ctx, sqlc.SetConversionJournalEntryParams{ID: row.ID, JournalEntryID: row.JournalEntryID}); err != nil {
			return nil, fmt.Errorf("link journal entry: %w", err)
		}
		entryNo = &entry.EntryNo
	}
	out := mapConversion(row, entryNo, saved)
	return &out, nil
}

// buildConversionEntry moves the consumed cost between inventory accounts:
//
//	Dr each produced product's معین (and تفصیلی) = its share · Cr each consumed product's = its cost
//
// It has no lines when no cost moved (e.g. the inputs had no value).
func buildConversionEntry(row sqlc.StockConversion, p *convPrepared, costs []int64) journal.UpsertInput {
	head := fmt.Sprintf("%s شماره %d", KindConversion.Label(), row.ConversionNo)
	desc := head
	if p.desc != "" {
		desc += " — " + p.desc
	}
	var lines []journal.LineInput
	for i, l := range p.lines {
		if costs[i] <= 0 {
			continue
		}
		text := "مصرف در تبدیل: "
		if l.dir == DirIn {
			text = "حاصل تبدیل: "
		}
		line := journal.LineInput{
			AccountID:   l.ledger.ID.String(),
			Description: text + l.product.Name + " × " + qtyLabel(l.qty, l.unit, l.qty2, l.unit2),
		}
		if l.dir == DirIn {
			line.Debit = costs[i]
		} else {
			line.Credit = costs[i]
		}
		if l.taf != nil {
			id := l.taf.ID.String()
			line.TafziliID = &id
		}
		lines = append(lines, line)
	}
	return journal.UpsertInput{
		FiscalYearID: row.FiscalYearID.String(),
		EntryDate:    p.date.Format("2006-01-02"),
		Description:  desc,
		Lines:        lines,
	}
}

func (s *Service) conversionLines(ctx context.Context, q *sqlc.Queries, ids []uuid.UUID) (map[uuid.UUID][]sqlc.StockConversionLine, error) {
	out := make(map[uuid.UUID][]sqlc.StockConversionLine, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.ListConversionLinesByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list conversion lines: %w", err)
	}
	for _, r := range rows {
		out[r.ConversionID] = append(out[r.ConversionID], r)
	}
	return out, nil
}

func (s *Service) getConversionRow(ctx context.Context, id string) (sqlc.StockConversion, error) {
	cid, err := uuid.Parse(strings.TrimSpace(id))
	if err != nil {
		return sqlc.StockConversion{}, ErrConversionNotFound
	}
	row, err := s.q.GetConversionByID(ctx, cid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.StockConversion{}, ErrConversionNotFound
		}
		return sqlc.StockConversion{}, fmt.Errorf("get conversion: %w", err)
	}
	return row, nil
}

func mapConversion(row sqlc.StockConversion, entryNo *int32, lines []sqlc.StockConversionLine) Conversion {
	out := Conversion{
		ID:             row.ID.String(),
		OrganizationID: row.OrganizationID.String(),
		FiscalYearID:   row.FiscalYearID.String(),
		ConversionNo:   row.ConversionNo,
		ConversionDate: row.ConversionDate.Format("2006-01-02"),
		Description:    row.Description,
		JournalEntryID: pgUUIDString(row.JournalEntryID),
		JournalEntryNo: entryNo,
		Inputs:         []ConversionLine{},
		Outputs:        []ConversionLine{},
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
	for _, l := range lines {
		cl := ConversionLine{
			ID:          l.ID.String(),
			LineNo:      l.LineNo,
			ProductID:   l.ProductID.String(),
			Quantity:    MilliToQty(l.QtyMilli),
			Quantity2:   MilliToQty(l.Qty2Milli),
			CostAmount:  l.CostAmount,
			Description: l.Description,
		}
		if l.Direction == string(DirIn) {
			out.Outputs = append(out.Outputs, cl)
		} else {
			out.Inputs = append(out.Inputs, cl)
			out.TotalCost += l.CostAmount
		}
	}
	return out
}
