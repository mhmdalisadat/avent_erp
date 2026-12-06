package validation_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/modules/fiscal"
	"github.com/avent_erp/internal/modules/identity"
	"github.com/avent_erp/internal/modules/journal"
	"github.com/avent_erp/internal/modules/ledger"
	"github.com/avent_erp/internal/modules/organization"
	"github.com/avent_erp/internal/modules/reports"
	"github.com/avent_erp/internal/modules/tafzili"
	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/db"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/jackc/pgx/v5/pgxpool"
)

type harness struct {
	t    *testing.T
	ctx  context.Context
	pool *pgxpool.Pool

	userID string
	orgID  string
	fyID   string

	id  *identity.Service
	org *organization.Service
	fy  *fiscal.Service
	acc *accounts.Service
	taf *tafzili.Service
	je  *journal.Service
	led *ledger.Service
	rep *reports.Service

	cash, bank, inventory, payable, capital, sales, opex string
}

func openPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("set INTEGRATION=1 to run validation scenarios against PostgreSQL")
	}
	url := os.Getenv("DATABASE_URL_TEST")
	if url == "" {
		url = os.Getenv("DATABASE_URL")
	}
	if url == "" {
		t.Fatal("DATABASE_URL_TEST or DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatalf("db connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	pool := openPool(t)
	q := sqlc.New(pool)
	tm := auth.NewTokenManager("validation-test-secret-at-least-32chars", 24*time.Hour)

	orgSvc := organization.NewService(q, pool)
	idSvc := identity.NewService(q, tm)
	fySvc := fiscal.NewService(q, orgSvc)
	accSvc := accounts.NewService(q, orgSvc)
	tafSvc := tafzili.NewService(q, orgSvc)
	jeSvc := journal.NewService(q, pool, orgSvc, accSvc, tafSvc, fySvc)
	ledSvc := ledger.NewService(q, orgSvc)
	repSvc := reports.NewService(q, orgSvc)

	h := &harness{
		t: t, ctx: context.Background(), pool: pool,
		id: idSvc, org: orgSvc, fy: fySvc, acc: accSvc, taf: tafSvc,
		je: jeSvc, led: ledSvc, rep: repSvc,
	}
	h.seed()
	return h
}

func (h *harness) seed() {
	h.t.Helper()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	phone := "0912" + suffix[len(suffix)-7:]

	authOut, err := h.id.Register(h.ctx, identity.RegisterInput{
		Phone: phone, Password: "password123", FullName: "Validation Tester",
	})
	if err != nil {
		h.t.Fatalf("register: %v", err)
	}
	h.userID = authOut.User.ID

	org, err := h.org.Create(h.ctx, h.userID, organization.CreateOrgInput{
		Name: "Validation Org " + suffix,
	})
	if err != nil {
		h.t.Fatalf("create org: %v", err)
	}
	h.orgID = org.ID

	fy, err := h.fy.Create(h.ctx, h.userID, h.orgID, fiscal.CreateInput{
		Name: "1405-" + suffix, StartDate: "2026-03-21", EndDate: "2027-03-20",
	})
	if err != nil {
		h.t.Fatalf("create fy: %v", err)
	}
	opened, err := h.fy.Open(h.ctx, h.userID, fy.ID)
	if err != nil {
		h.t.Fatalf("open fy: %v", err)
	}
	h.fyID = opened.ID

	h.cash = h.mkPostable("1100", "صندوق", accounts.TypeAsset)
	h.bank = h.mkPostable("1200", "بانک", accounts.TypeAsset)
	h.inventory = h.mkPostable("1300", "موجودی کالا", accounts.TypeAsset)
	h.payable = h.mkPostable("2100", "بستانکاران", accounts.TypeLiability)
	h.capital = h.mkPostable("3100", "سرمایه", accounts.TypeEquity)
	h.sales = h.mkPostable("4100", "فروش", accounts.TypeRevenue)
	h.opex = h.mkPostable("5100", "هزینه عملیاتی", accounts.TypeExpense)
}

func (h *harness) mkPostable(code, name string, typ accounts.AccountType) string {
	h.t.Helper()
	groupCode := code[:1] + "000"
	group, err := h.acc.Create(h.ctx, h.userID, h.orgID, accounts.CreateInput{
		Code: groupCode, Name: "گروه-" + code[:1], AccountType: typ, Level: accounts.LevelGroup,
	})
	if err != nil {
		list, lerr := h.acc.List(h.ctx, h.userID, h.orgID)
		if lerr != nil {
			h.t.Fatalf("list accounts after group fail: %v / %v", err, lerr)
		}
		for _, a := range list {
			if a.Code == groupCode && a.Level == accounts.LevelGroup {
				group = &a
				break
			}
		}
		if group == nil {
			h.t.Fatalf("create group %s: %v", groupCode, err)
		}
	}

	parentID := group.ID
	ledger, err := h.acc.Create(h.ctx, h.userID, h.orgID, accounts.CreateInput{
		Code: code, Name: name, AccountType: typ, Level: accounts.LevelLedger,
		ParentID: &parentID,
	})
	if err != nil {
		list, lerr := h.acc.List(h.ctx, h.userID, h.orgID)
		if lerr != nil {
			h.t.Fatalf("list after ledger fail: %v / %v", err, lerr)
		}
		for _, a := range list {
			if a.Code == code && a.Level == accounts.LevelLedger {
				ledger = &a
				break
			}
		}
		if ledger == nil {
			h.t.Fatalf("create ledger %s: %v", code, err)
		}
	}
	return ledger.ID
}

func (h *harness) postJE(date, desc string, lines []journal.LineInput) *journal.Entry {
	h.t.Helper()
	e, err := h.je.Create(h.ctx, h.userID, h.orgID, journal.UpsertInput{
		FiscalYearID: h.fyID, EntryDate: date, Description: desc, Lines: lines,
	})
	if err != nil {
		h.t.Fatalf("create je %s: %v", desc, err)
	}
	return e
}

func (h *harness) line(accountID string, debit, credit int64) journal.LineInput {
	return journal.LineInput{AccountID: accountID, Debit: debit, Credit: credit}
}
