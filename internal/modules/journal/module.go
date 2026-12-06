package journal

import (
	"net/http"

	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	Handler *Handler
	Service *Service
}

func New(q *sqlc.Queries, pool *pgxpool.Pool, org OrgGate, acc AccountGate, taf TafziliGate, fy FiscalGate) *Module {
	svc := NewService(q, pool, org, acc, taf, fy)
	return &Module{
		Service: svc,
		Handler: &Handler{service: svc},
	}
}

func (m *Module) RegisterRoutes(r chi.Router, authMW func(http.Handler) http.Handler) {
	r.Route("/organizations/{orgID}/journal-entries", func(r chi.Router) {
		r.Use(authMW)
		r.Post("/", m.Handler.create)
		r.Get("/", m.Handler.list)
	})

	r.Route("/journal-entries", func(r chi.Router) {
		r.Use(authMW)
		r.Get("/{id}", m.Handler.get)
		r.Put("/{id}", m.Handler.update)
		r.Delete("/{id}", m.Handler.delete)
		r.Post("/{id}/post", m.Handler.post)
	})
}
