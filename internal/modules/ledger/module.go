package ledger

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
	r.Route("/organizations/{orgID}/ledger", func(r chi.Router) {
		r.Use(authMW)
		r.Get("/summary", m.Handler.summary)
		r.Get("/accounts/{accountID}", m.Handler.accountLedger)
		r.Get("/tafzili/{tafziliID}", m.Handler.tafziliLedger)
	})
}
