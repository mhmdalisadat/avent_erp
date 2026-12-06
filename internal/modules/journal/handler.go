package journal

import (
	"net/http"

	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/httpx"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	service *Service
}

// CreateJournalEntry godoc
// @Summary      Create journal entry (posted)
// @Tags         journal
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        orgID  path      string       true  "Organization ID"
// @Param        body   body      UpsertInput  true  "Entry payload"
// @Success      201    {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/journal-entries [post]
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in UpsertInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.Create(r.Context(), uid, chi.URLParam(r, "orgID"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusCreated, out,
		"journal entry posted",
		"سند ثبت قطعی شد",
	)
}

// ListJournalEntries godoc
// @Summary      List journal entries
// @Tags         journal
// @Produce      json
// @Security     BearerAuth
// @Param        orgID           path   string  true  "Organization ID"
// @Param        fiscal_year_id  query  string  true  "Fiscal year ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/organizations/{orgID}/journal-entries [get]
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	fyID := r.URL.Query().Get("fiscal_year_id")
	if fyID == "" {
		httpx.WriteFail(w, http.StatusBadRequest, "MISSING_FISCAL_YEAR",
			"fiscal_year_id is required",
			"شناسه سال مالی الزامی است",
		)
		return
	}
	out, err := h.service.List(r.Context(), uid, chi.URLParam(r, "orgID"), fyID)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"journal entries listed",
		"فهرست اسناد دریافت شد",
	)
}

// GetJournalEntry godoc
// @Summary      Get journal entry
// @Tags         journal
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Entry ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/journal-entries/{id} [get]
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
		"journal entry retrieved",
		"سند دریافت شد",
	)
}

// UpdateJournalEntry godoc
// @Summary      Update journal entry
// @Tags         journal
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id    path      string       true  "Entry ID"
// @Param        body  body      UpsertInput  true  "Entry payload"
// @Success      200   {object}  httpx.Envelope
// @Router       /api/v1/journal-entries/{id} [put]
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in UpsertInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.Update(r.Context(), uid, chi.URLParam(r, "id"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"journal entry updated",
		"سند به‌روزرسانی شد",
	)
}

// DeleteJournalEntry godoc
// @Summary      Delete journal entry (fiscal year must be open)
// @Tags         journal
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Entry ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/journal-entries/{id} [delete]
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
		"journal entry deleted",
		"سند حذف شد",
	)
}

// PostJournalEntry godoc
// @Summary      Post journal entry
// @Tags         journal
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Entry ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/journal-entries/{id}/post [post]
func (h *Handler) post(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.Post(r.Context(), uid, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"journal entry posted",
		"سند قطعی شد",
	)
}
