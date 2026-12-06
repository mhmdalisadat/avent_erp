package accounts

import (
	"net/http"

	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/httpx"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	service *Service
}

// CreateAccount godoc
// @Summary      Create account
// @Tags         accounts
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string       true  "Organization ID"
// @Param        body   body      CreateInput  true  "Account payload"
// @Success      201    {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/accounts [post]
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in CreateInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.Create(r.Context(), uid, chi.URLParam(r, "orgID"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusCreated, out,
		"account created",
		"حساب ایجاد شد",
	)
}

// ListAccounts godoc
// @Summary      List accounts
// @Tags         accounts
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string  true  "Organization ID"
// @Success      200    {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/accounts [get]
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.List(r.Context(), uid, chi.URLParam(r, "orgID"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"accounts listed",
		"فهرست حساب‌ها دریافت شد",
	)
}

// GetAccount godoc
// @Summary      Get account
// @Tags         accounts
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Account ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/accounts/{id} [get]
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.Get(r.Context(), uid, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"account retrieved",
		"حساب دریافت شد",
	)
}

// UpdateAccount godoc
// @Summary      Update account
// @Tags         accounts
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id    path      string       true  "Account ID"
// @Param        body  body      UpdateInput  true  "Patch payload"
// @Success      200   {object}  httpx.Envelope
// @Router       /api/v1/accounts/{id} [patch]
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in UpdateInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.Update(r.Context(), uid, chi.URLParam(r, "id"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"account updated",
		"حساب به‌روزرسانی شد",
	)
}

// DeleteAccount godoc
// @Summary      Delete account
// @Tags         accounts
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Account ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/accounts/{id} [delete]
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	if err := h.service.Delete(r.Context(), uid, chi.URLParam(r, "id")); err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, nil,
		"account deleted",
		"حساب حذف شد",
	)
}
