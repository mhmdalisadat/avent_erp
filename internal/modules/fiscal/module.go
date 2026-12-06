package fiscal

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
	r.Route("/organizations/{orgID}/fiscal-years", func(r chi.Router) {
		r.Use(authMW)
		r.Post("/", m.Handler.create)
		r.Get("/", m.Handler.list)
	})

	r.Route("/fiscal-years", func(r chi.Router) {
		r.Use(authMW)
		r.Get("/{id}", m.Handler.get)
		r.Patch("/{id}", m.Handler.update)
		r.Post("/{id}/open", m.Handler.open)
		r.Post("/{id}/close", m.Handler.close)
	})
}
