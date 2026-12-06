package integrations

import (
	"net/http"

	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/httpx"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	service *Service
}

func (h *Handler) shopAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		orgID, userID, err := h.service.Authenticate(r.Context(), r.Header.Get("X-Api-Key"))
		if err != nil {
			httpx.WriteAppError(w, r, err)
			return
		}
		ctx := auth.WithUserID(r.Context(), userID)
		ctx = withShopOrg(ctx, orgID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// CreateIntegrationKey godoc
// @Summary      Create a shop API key (the secret is returned only once)
// @Tags         integrations
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string          true  "Organization ID"
// @Param        body   body      CreateKeyInput  true  "Key"
// @Success      201    {object}  httpx.Envelope{data=APIKeyCreated}
// @Failure      400    {object}  httpx.Envelope
// @Failure      401    {object}  httpx.Envelope
// @Failure      403    {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/integration-keys [post]
func (h *Handler) createKey(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in CreateKeyInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.CreateKey(r.Context(), uid, chi.URLParam(r, "orgID"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusCreated, out, "api key created", "کلید اتصال ساخته شد؛ آن را همین حالا کپی کنید")
}

// ListIntegrationKeys godoc
// @Summary      List integration keys (without the secret)
// @Tags         integrations
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string  true  "Organization ID"
// @Success      200    {object}  httpx.Envelope{data=[]APIKey}
// @Router       /api/v1/organizations/{orgID}/integration-keys [get]
func (h *Handler) listKeys(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.ListKeys(r.Context(), uid, chi.URLParam(r, "orgID"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out, "api keys", "کلیدهای اتصال")
}

// RevokeIntegrationKey godoc
// @Summary      Revoke an integration key
// @Tags         integrations
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Key ID"
// @Success      200  {object}  httpx.Envelope{data=APIKey}
// @Failure      404  {object}  httpx.Envelope
// @Router       /api/v1/integration-keys/{id} [delete]
func (h *Handler) revokeKey(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.RevokeKey(r.Context(), uid, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out, "api key revoked", "کلید اتصال لغو شد")
}

// UpsertShopProduct godoc
// @Summary      Create or update a shop product
// @Tags         integrations
// @Accept       json
// @Produce      json
// @Security     ApiKeyAuth
// @Param        external_id  path      string       true  "Shop product id"
// @Param        body         body      ShopProduct  true  "Product"
// @Success      200          {object}  httpx.Envelope{data=IDCode}
// @Success      201          {object}  httpx.Envelope{data=IDCode}
// @Failure      401          {object}  httpx.Envelope
// @Failure      409          {object}  httpx.Envelope
// @Router       /api/v1/integrations/shop/products/{external_id} [put]
func (h *Handler) putProduct(w http.ResponseWriter, r *http.Request) {
	orgID, userID, ok := shopActor(w, r)
	if !ok {
		return
	}
	var in ShopProduct
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, created, err := h.service.UpsertProduct(r.Context(), userID, orgID, chi.URLParam(r, "external_id"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	status := http.StatusOK
	en, fa := "product updated", "کالا به‌روزرسانی شد"
	if created {
		status = http.StatusCreated
		en, fa = "product created", "کالا ساخته شد"
	}
	httpx.WriteSuccess(w, status, out, en, fa)
}

// PutShopInvoice godoc
// @Summary      Post a paid shop order as a sale invoice (idempotent)
// @Tags         integrations
// @Accept       json
// @Produce      json
// @Security     ApiKeyAuth
// @Param        order_id  path      string       true  "Shop order id"
// @Param        body      body      ShopInvoice  true  "Order"
// @Success      200       {object}  httpx.Envelope{data=InvoiceRef}
// @Success      201       {object}  httpx.Envelope{data=InvoiceRef}
// @Failure      401       {object}  httpx.Envelope
// @Failure      409       {object}  httpx.Envelope
// @Failure      422       {object}  httpx.Envelope
// @Router       /api/v1/integrations/shop/invoices/{order_id} [put]
func (h *Handler) putInvoice(w http.ResponseWriter, r *http.Request) {
	orgID, userID, ok := shopActor(w, r)
	if !ok {
		return
	}
	var in ShopInvoice
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, created, err := h.service.PutInvoice(r.Context(), userID, orgID, chi.URLParam(r, "order_id"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	status := http.StatusOK
	en, fa := "invoice already posted", "فاکتور این سفارش قبلاً ثبت شده است"
	if created {
		status = http.StatusCreated
		en, fa = "invoice created", "فاکتور فروش ثبت شد"
	}
	httpx.WriteSuccess(w, status, out, en, fa)
}

// DeleteShopInvoice godoc
// @Summary      Cancel a shop order invoice
// @Tags         integrations
// @Produce      json
// @Security     ApiKeyAuth
// @Param        order_id  path      string  true  "Shop order id"
// @Success      200       {object}  httpx.Envelope
// @Failure      401       {object}  httpx.Envelope
// @Failure      404       {object}  httpx.Envelope
// @Router       /api/v1/integrations/shop/invoices/{order_id} [delete]
func (h *Handler) deleteInvoice(w http.ResponseWriter, r *http.Request) {
	orgID, userID, ok := shopActor(w, r)
	if !ok {
		return
	}
	if err := h.service.DeleteInvoice(r.Context(), userID, orgID, chi.URLParam(r, "order_id")); err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, nil, "invoice deleted", "فاکتور و سند آن حذف شد")
}
