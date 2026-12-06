package organization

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

func New(q *sqlc.Queries, pool *pgxpool.Pool) *Module {
	svc := NewService(q, pool)
	return &Module{
		Service: svc,
		Handler: &Handler{service: svc},
	}
}

func (m *Module) RegisterRoutes(r chi.Router, authMW func(http.Handler) http.Handler) {
	r.Route("/organizations", func(r chi.Router) {
		r.Use(authMW)
		r.Post("/", m.Handler.create)
		r.Get("/", m.Handler.listMine)
		r.Get("/{id}", m.Handler.get)
		r.Patch("/{id}", m.Handler.update)
		r.Post("/{id}/members", m.Handler.addMember)
		r.Get("/{id}/members", m.Handler.listMembers)
	})
}
