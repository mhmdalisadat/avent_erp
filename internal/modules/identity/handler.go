package identity

import (
	"net/http"

	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/httpx"
)

type Handler struct {
	service *Service
}

// Register godoc
// @Summary      Register user
// @Description  Create a new user account and return JWT
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      RegisterInput  true  "Register payload"
// @Success      201   {object}  httpx.Envelope
// @Failure      400   {object}  httpx.Envelope
// @Failure      409   {object}  httpx.Envelope
// @Failure      500   {object}  httpx.Envelope
// @Router       /api/v1/auth/register [post]
func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var in RegisterInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}

	out, err := h.service.Register(r.Context(), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusCreated, out,
		"registered successfully",
		"ثبت‌نام با موفقیت انجام شد",
	)
}

// Login godoc
// @Summary      Login
// @Description  Authenticate and return JWT
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      LoginInput  true  "Login payload"
// @Success      200   {object}  httpx.Envelope
// @Failure      401   {object}  httpx.Envelope
// @Failure      500   {object}  httpx.Envelope
// @Router       /api/v1/auth/login [post]
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in LoginInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}

	out, err := h.service.Login(r.Context(), in)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, out,
		"logged in successfully",
		"ورود با موفقیت انجام شد",
	)
}

// Me godoc
// @Summary      Current user
// @Description  Return the authenticated user profile
// @Tags         auth
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  httpx.Envelope
// @Failure      401  {object}  httpx.Envelope
// @Failure      404  {object}  httpx.Envelope
// @Router       /api/v1/auth/me [get]
func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}

	u, err := h.service.Me(r.Context(), uid)
	if err != nil {
		httpx.WriteAppError(w, r, err)
		return
	}
	httpx.WriteSuccess(w, http.StatusOK, u,
		"current user retrieved",
		"اطلاعات کاربر دریافت شد",
	)
}
