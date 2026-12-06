package fiscal

import (
	"net/http"

	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/httpx"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	service *Service
}

// CreateFiscalYear godoc
// @Summary      Create fiscal year
// @Tags         fiscal-years
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string       true  "Organization ID"
// @Param        body   body      CreateInput  true  "Fiscal year payload"
// @Success      201    {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/fiscal-years [post]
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
		"fiscal year created",
		"سال مالی ایجاد شد",
	)
}

// ListFiscalYears godoc
// @Summary      List fiscal years
// @Tags         fiscal-years
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string  true  "Organization ID"
// @Success      200    {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/fiscal-years [get]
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
		"fiscal years listed",
		"فهرست سال‌های مالی دریافت شد",
	)
}

// GetFiscalYear godoc
// @Summary      Get fiscal year
// @Tags         fiscal-years
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Fiscal year ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/fiscal-years/{id} [get]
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
		"fiscal year retrieved",
		"سال مالی دریافت شد",
	)
}

// OpenFiscalYear godoc
// @Summary      Open fiscal year
// @Tags         fiscal-years
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Fiscal year ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/fiscal-years/{id}/open [post]
func (h *Handler) open(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.Open(r.Context(), uid, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"fiscal year opened",
		"سال مالی باز شد",
	)
}

// CloseFiscalYear godoc
// @Summary      Close fiscal year
// @Tags         fiscal-years
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Fiscal year ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/fiscal-years/{id}/close [post]
func (h *Handler) close(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.Close(r.Context(), uid, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"fiscal year closed",
		"سال مالی بسته شد",
	)
}

// UpdateFiscalYear godoc
// @Summary      Update fiscal year
// @Tags         fiscal-years
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id    path      string       true  "Fiscal year ID"
// @Param        body  body      UpdateInput  true  "Fiscal year payload"
// @Success      200   {object}  httpx.Envelope
// @Router       /api/v1/fiscal-years/{id} [patch]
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
		"fiscal year updated",
		"سال مالی به‌روزرسانی شد",
	)
}

