package accounts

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
	r.Route("/organizations/{orgID}/accounts", func(r chi.Router) {
		r.Use(authMW)
		r.Post("/", m.Handler.create)
		r.Get("/", m.Handler.list)
	})

	r.Route("/organizations/{orgID}/account-types", func(r chi.Router) {
		r.Use(authMW)
		r.Post("/", m.Handler.createCustomType)
		r.Get("/", m.Handler.listCustomTypes)
	})

	r.Route("/account-types", func(r chi.Router) {
		r.Use(authMW)
		r.Patch("/{id}", m.Handler.updateCustomType)
		r.Delete("/{id}", m.Handler.deleteCustomType)
	})

	r.Route("/accounts", func(r chi.Router) {
		r.Use(authMW)
		r.Get("/{id}", m.Handler.get)
		r.Patch("/{id}", m.Handler.update)
		r.Delete("/{id}", m.Handler.delete)
	})
}
