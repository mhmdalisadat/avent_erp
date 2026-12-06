package reports

import (
	"net/http"

	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/go-chi/chi/v5"
)

type Module struct {
	Handler *Handler
	Service *Service
}

func New(q *sqlc.Queries, org OrgGate) *Module {
	svc := NewService(q, org)
	return &Module{
		Service: svc,
		Handler: &Handler{service: svc},
	}
}

func (m *Module) RegisterRoutes(r chi.Router, authMW func(http.Handler) http.Handler) {
	r.Route("/organizations/{orgID}/reports", func(r chi.Router) {
		r.Use(authMW)
		r.Get("/journal-book", m.Handler.journalBook)
		r.Get("/general-ledger", m.Handler.generalLedger)
		r.Get("/trial-balance", m.Handler.trialBalance)
		r.Get("/income-statement", m.Handler.incomeStatement)
		r.Get("/balance-sheet", m.Handler.balanceSheet)
	})
}
