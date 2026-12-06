package invoicing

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

func New(q *sqlc.Queries, pool *pgxpool.Pool, org OrgGate, fy FiscalGate, je JournalPoster) *Module {
	svc := NewService(q, pool, org, fy, je)
	return &Module{
		Service: svc,
		Handler: &Handler{service: svc},
	}
}

func (m *Module) RegisterRoutes(r chi.Router, authMW func(http.Handler) http.Handler) {
	r.Route("/organizations/{orgID}/invoice-settings", func(r chi.Router) {
		r.Use(authMW)
		r.Get("/", m.Handler.getSettings)
		r.Put("/", m.Handler.updateSettings)
	})

	r.Route("/organizations/{orgID}/invoices", func(r chi.Router) {
		r.Use(authMW)
		r.Post("/", m.Handler.create)
		r.Get("/", m.Handler.list)
	})

	r.Route("/organizations/{orgID}/inventory", func(r chi.Router) {
		r.Use(authMW)
		r.Get("/stock", m.Handler.stock)
		r.Get("/kardex", m.Handler.kardex)
	})

	r.Route("/invoices", func(r chi.Router) {
		r.Use(authMW)
		r.Get("/{id}", m.Handler.get)
		r.Put("/{id}", m.Handler.update)
		r.Delete("/{id}", m.Handler.delete)
	})

	r.Route("/organizations/{orgID}/products", func(r chi.Router) {
		r.Use(authMW)
		r.Get("/", m.Handler.listProducts)
		r.Post("/", m.Handler.createProduct)
	})

	r.Route("/products", func(r chi.Router) {
		r.Use(authMW)
		r.Put("/{id}", m.Handler.updateProduct)
		r.Delete("/{id}", m.Handler.deleteProduct)
	})

	r.Route("/organizations/{orgID}/units", func(r chi.Router) {
		r.Use(authMW)
		r.Get("/", m.Handler.listUnits)
		r.Post("/", m.Handler.createUnit)
	})

	r.Route("/units", func(r chi.Router) {
		r.Use(authMW)
		r.Put("/{id}", m.Handler.renameUnit)
		r.Delete("/{id}", m.Handler.deleteUnit)
	})

	r.Route("/organizations/{orgID}/stock-conversions", func(r chi.Router) {
		r.Use(authMW)
		r.Get("/", m.Handler.listConversions)
		r.Post("/", m.Handler.createConversion)
	})

	r.Route("/stock-conversions", func(r chi.Router) {
		r.Use(authMW)
		r.Get("/{id}", m.Handler.getConversion)
		r.Put("/{id}", m.Handler.updateConversion)
		r.Delete("/{id}", m.Handler.deleteConversion)
	})
}
