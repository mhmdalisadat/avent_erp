package tafzili

import (
	"net/http"

	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/httpx"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	service *Service
}

// CreateTafzili godoc
// @Summary      Create tafzili
// @Tags         tafzili
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string       true  "Organization ID"
// @Param        body   body      CreateInput  true  "Tafzili payload"
// @Success      201    {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/tafzili [post]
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
		"tafzili created",
		"تفصیلی ایجاد شد",
	)
}

// ListTafziliLedgerLinks godoc
// @Summary      List (ledger, tafzili) pairs used in journal lines
// @Tags         tafzili
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string  true  "Organization ID"
// @Success      200    {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/tafzili/ledger-links [get]
func (h *Handler) ledgerLinks(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.LedgerLinks(r.Context(), uid, chi.URLParam(r, "orgID"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"tafzili ledger links listed",
		"ارتباط معین و تفصیلی دریافت شد",
	)
}

// ListTafzili godoc
// @Summary      List tafzili
// @Tags         tafzili
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string  true  "Organization ID"
// @Success      200    {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/tafzili [get]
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
		"tafzili listed",
		"فهرست تفصیلی دریافت شد",
	)
}

// GetTafzili godoc
// @Summary      Get tafzili
// @Tags         tafzili
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Tafzili ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/tafzili/{id} [get]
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
		"tafzili retrieved",
		"تفصیلی دریافت شد",
	)
}

// UpdateTafzili godoc
// @Summary      Update tafzili
// @Tags         tafzili
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id    path      string       true  "Tafzili ID"
// @Param        body  body      UpdateInput  true  "Patch payload"
// @Success      200   {object}  httpx.Envelope
// @Router       /api/v1/tafzili/{id} [patch]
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
		"tafzili updated",
		"تفصیلی به‌روزرسانی شد",
	)
}

// DeleteTafzili godoc
// @Summary      Delete tafzili
// @Tags         tafzili
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Tafzili ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/tafzili/{id} [delete]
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
		"tafzili deleted",
		"تفصیلی حذف شد",
	)
}
