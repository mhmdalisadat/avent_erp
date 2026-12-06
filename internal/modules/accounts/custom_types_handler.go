package accounts

import (
	"net/http"

	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/httpx"
	"github.com/go-chi/chi/v5"
)

// CreateAccountCustomType godoc
// @Summary      Create custom account type
// @Description  Organization-defined type (e.g. «بانک») on top of a base nature; reports keep using the base.
// @Tags         accounts
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string           true  "Organization ID"
// @Param        body   body      CustomTypeInput  true  "Custom type payload"
// @Success      201    {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/account-types [post]
func (h *Handler) createCustomType(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in CustomTypeInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.CreateCustomType(r.Context(), uid, chi.URLParam(r, "orgID"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusCreated, out,
		"custom account type created",
		"نوع حساب ایجاد شد",
	)
}

// ListAccountCustomTypes godoc
// @Summary      List custom account types
// @Tags         accounts
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string  true  "Organization ID"
// @Success      200    {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/account-types [get]
func (h *Handler) listCustomTypes(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.ListCustomTypes(r.Context(), uid, chi.URLParam(r, "orgID"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"custom account types listed",
		"فهرست انواع حساب دریافت شد",
	)
}

// UpdateAccountCustomType godoc
// @Summary      Update custom account type
// @Description  The base type can only change while no account uses the type.
// @Tags         accounts
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id    path      string                 true  "Custom type ID"
// @Param        body  body      CustomTypeUpdateInput  true  "Patch payload"
// @Success      200   {object}  httpx.Envelope
// @Router       /api/v1/account-types/{id} [patch]
func (h *Handler) updateCustomType(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in CustomTypeUpdateInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.UpdateCustomType(r.Context(), uid, chi.URLParam(r, "id"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"custom account type updated",
		"نوع حساب به‌روزرسانی شد",
	)
}

// DeleteAccountCustomType godoc
// @Summary      Delete custom account type
// @Tags         accounts
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Custom type ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/account-types/{id} [delete]
func (h *Handler) deleteCustomType(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	if err := h.service.DeleteCustomType(r.Context(), uid, chi.URLParam(r, "id")); err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, nil,
		"custom account type deleted",
		"نوع حساب حذف شد",
	)
}
