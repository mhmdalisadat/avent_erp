package integrations

import (
	"context"
	"net/http"

	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/modules/fiscal"
	"github.com/avent_erp/internal/modules/invoicing"
	"github.com/avent_erp/internal/modules/organization"
	"github.com/avent_erp/internal/modules/tafzili"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	Handler *Handler
	Service *Service
}

func New(
	q *sqlc.Queries,
	pool *pgxpool.Pool,
	org *organization.Service,
	fy *fiscal.Service,
	acc *accounts.Service,
	taf *tafzili.Service,
	inv *invoicing.Service,
) *Module {
	svc := NewService(q, pool, org, fy, acc, taf, inv)
	return &Module{Service: svc, Handler: &Handler{service: svc}}
}

func (m *Module) RegisterRoutes(r chi.Router, authMW func(http.Handler) http.Handler) {
	r.Route("/organizations/{orgID}/integration-keys", func(r chi.Router) {
		r.Use(authMW)
		r.Post("/", m.Handler.createKey)
		r.Get("/", m.Handler.listKeys)
	})
	r.With(authMW).Delete("/integration-keys/{id}", m.Handler.revokeKey)

	r.Route("/integrations/shop", func(r chi.Router) {
		r.Use(m.Handler.shopAuth)
		r.Put("/products/{external_id}", m.Handler.putProduct)
		r.Put("/invoices/{order_id}", m.Handler.putInvoice)
		r.Delete("/invoices/{order_id}", m.Handler.deleteInvoice)
	})
}

type shopOrgKey struct{}

func withShopOrg(ctx context.Context, orgID string) context.Context {
	return context.WithValue(ctx, shopOrgKey{}, orgID)
}

func shopOrgID(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(shopOrgKey{}).(string)
	return v, ok && v != ""
}
