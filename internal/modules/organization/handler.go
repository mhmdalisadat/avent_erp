package organization

import (
	"net/http"

	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/httpx"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	service *Service
}

// CreateOrganization godoc
// @Summary      Create organization
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body  body      CreateOrgInput  true  "Organization payload"
// @Success      201   {object}  httpx.Envelope
// @Failure      400   {object}  httpx.Envelope
// @Failure      401   {object}  httpx.Envelope
// @Router       /api/v1/organizations [post]
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in CreateOrgInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.Create(r.Context(), uid, in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusCreated, out,
		"organization created",
		"سازمان ایجاد شد",
	)
}

// ListMyOrganizations godoc
// @Summary      List my organizations
// @Tags         organizations
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  httpx.Envelope
// @Failure      401  {object}  httpx.Envelope
// @Router       /api/v1/organizations [get]
func (h *Handler) listMine(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.ListMine(r.Context(), uid)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"organizations listed",
		"فهرست سازمان‌ها دریافت شد",
	)
}

// GetOrganization godoc
// @Summary      Get organization
// @Tags         organizations
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Organization ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/organizations/{id} [get]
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
		"organization retrieved",
		"سازمان دریافت شد",
	)
}

// UpdateOrganization godoc
// @Summary      Update organization
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id    path      string          true  "Organization ID"
// @Param        body  body      UpdateOrgInput  true  "Organization payload"
// @Success      200   {object}  httpx.Envelope
// @Failure      400   {object}  httpx.Envelope
// @Failure      403   {object}  httpx.Envelope
// @Router       /api/v1/organizations/{id} [patch]
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in UpdateOrgInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.Update(r.Context(), uid, chi.URLParam(r, "id"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"organization updated",
		"سازمان به‌روزرسانی شد",
	)
}

// AddMember godoc
// @Summary      Add organization member
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id    path      string          true  "Organization ID"
// @Param        body  body      AddMemberInput  true  "Member payload"
// @Success      201   {object}  httpx.Envelope
// @Router       /api/v1/organizations/{id}/members [post]
func (h *Handler) addMember(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	var in AddMemberInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	out, err := h.service.AddMember(r.Context(), uid, chi.URLParam(r, "id"), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusCreated, out,
		"member added",
		"عضو به سازمان اضافه شد",
	)
}

// ListMembers godoc
// @Summary      List organization members
// @Tags         organizations
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "Organization ID"
// @Success      200  {object}  httpx.Envelope
// @Router       /api/v1/organizations/{id}/members [get]
func (h *Handler) listMembers(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	out, err := h.service.ListMembers(r.Context(), uid, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"members listed",
		"فهرست اعضا دریافت شد",
	)
}

